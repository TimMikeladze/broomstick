package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Fixed categorical order, so a folder keeps its color while its rank changes
// only when the data does. Past eight slots, folders fold into "Other".
var chartPalette = []lipgloss.Style{
	lipgloss.NewStyle().Foreground(lipgloss.Color("#338ced")),
	lipgloss.NewStyle().Foreground(lipgloss.Color("#e76624")),
	lipgloss.NewStyle().Foreground(lipgloss.Color("#00a888")),
	lipgloss.NewStyle().Foreground(lipgloss.Color("#d28e05")),
	lipgloss.NewStyle().Foreground(lipgloss.Color("#e24d8b")),
	lipgloss.NewStyle().Foreground(lipgloss.Color("#0aac23")),
	lipgloss.NewStyle().Foreground(lipgloss.Color("#9887ef")),
}

var (
	barStyle    = chartPalette[0]
	growStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#eb6263"))
	mutedStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#9c9c9c"))
	eighthBlock = []rune(" ▏▎▍▌▋▊▉")
)

type chartBar struct {
	label string
	value int64
	note  string
	path  bool
}

// chartLabel keeps the end of a path and the start of a name.
func chartLabel(b chartBar, width int) string {
	if b.path {
		return padRight(tailFit(display(b.label), width), width)
	}
	return padRight(ansi.Truncate(display(b.label), width, "…"), width)
}

// hbar draws share of width in eighth-cell steps. A nonzero share always
// shows at least one eighth so small rows stay visible.
func hbar(share float64, width int) string {
	eighths := int(max(0, min(1, share))*float64(width)*8 + .5)
	if share > 0 && eighths == 0 {
		eighths = 1
	}
	bar := strings.Repeat("█", eighths/8)
	if eighths%8 > 0 {
		bar += string(eighthBlock[eighths%8])
	}
	return bar
}

func (m *tuiModel) chartWidths() (label, bar int) {
	width := m.width - 1
	label = max(10, min(36, width/3))
	// Two-cell indent, a space after the label, then "%10s %5s" for values.
	return label, max(0, width-label-3-16)
}

// barChart draws one row per bar: label, bar scaled to the largest value,
// size and the note (a share or a count).
func (m *tuiModel) barChart(bars []chartBar, style lipgloss.Style) []string {
	labelWidth, barWidth := m.chartWidths()
	var largest int64
	for _, b := range bars {
		largest = max(largest, b.value)
	}
	var lines []string
	for _, b := range bars {
		share := 0.0
		if largest > 0 {
			share = float64(b.value) / float64(largest)
		}
		bar := hbar(share, barWidth)
		line := "  " + chartLabel(b, labelWidth) + " " +
			style.Render(bar) + strings.Repeat(" ", barWidth-ansi.StringWidth(bar)) +
			fmt.Sprintf("%10s %5s", humanBytes(b.value), b.note)
		lines = append(lines, m.fitStyled(line))
	}
	return lines
}

// divergingChart puts shrinking rows left of the axis and growing rows right
// of it, both scaled to the largest absolute change.
func (m *tuiModel) divergingChart(bars []chartBar) []string {
	labelWidth, barWidth := m.chartWidths()
	half := max(1, (barWidth-2)/2)
	var largest int64
	for _, b := range bars {
		largest = max(largest, b.value, -b.value)
	}
	var lines []string
	for _, b := range bars {
		share := 0.0
		if largest > 0 {
			share = float64(max(b.value, -b.value)) / float64(largest)
		}
		bar := hbar(share, half)
		left, right := strings.Repeat(" ", half), strings.Repeat(" ", half)
		if b.value < 0 {
			// Eighth blocks fill from the left, so a shrinking bar is drawn
			// from whole cells only to keep it flush with the axis.
			cells := strings.Repeat("█", max(1, ansi.StringWidth(bar)))
			left = strings.Repeat(" ", half-ansi.StringWidth(cells)) + barStyle.Render(cells)
		} else if b.value > 0 {
			right = growStyle.Render(bar) + strings.Repeat(" ", half-ansi.StringWidth(bar))
		}
		line := "  " + chartLabel(b, labelWidth) + " " +
			left + mutedStyle.Render("│") + right + strings.Repeat(" ", max(1, barWidth-2*half-1)) +
			fmt.Sprintf("%10s", signedSize(b.value))
		lines = append(lines, m.fitStyled(line))
	}
	return lines
}

// timeline plots one dot per scan between the smallest and largest value,
// so changes of a few percent stay visible. The newest scan is in the accent
// color and the axis shows the range, not zero.
func (m *tuiModel) timeline(values []int64, times []time.Time, height int) []string {
	const gutter, column = 11, 7
	count := max(1, min(len(values), (m.width-1-gutter)/column))
	values, times = values[len(values)-count:], times[len(times)-count:]
	low, high := slices.Min(values), slices.Max(values)
	rowOf := func(v int64) int {
		if high == low {
			return height / 2
		}
		return int(float64(v-low)/float64(high-low)*float64(height-1) + .5)
	}
	var lines []string
	for row := height - 1; row >= 0; row-- {
		axis := strings.Repeat(" ", gutter-1) + "│"
		if high == low && row == rowOf(high) || high != low && row == height-1 {
			axis = fmt.Sprintf("%9s ┤", humanBytes(high))
		} else if high != low && row == 0 {
			axis = fmt.Sprintf("%9s ┤", humanBytes(low))
		}
		line := axis
		for i, v := range values {
			cell := strings.Repeat(" ", column)
			if rowOf(v) == row {
				style := mutedStyle
				if i == len(values)-1 {
					style = barStyle
				}
				cell = "   " + style.Render("●") + "   "
			}
			line += cell
		}
		lines = append(lines, m.fitStyled(line))
	}
	dates, clock := strings.Repeat(" ", gutter), strings.Repeat(" ", gutter)
	for _, t := range times {
		dates += fmt.Sprintf("%-7s", " "+t.Local().Format("Jan 2"))
		clock += fmt.Sprintf("%-7s", " "+t.Local().Format("15:04"))
	}
	return append(lines, m.fit(dates), m.fit(clock))
}

func (m *tuiModel) fitStyled(line string) string {
	return ansi.Truncate(line, max(0, m.width-1), "…")
}

func (m *tuiModel) chartTitle(text string) string {
	return titleStyle.Render(m.fit(text))
}

func (m *tuiModel) chartLines() []string {
	r := m.report
	if r == nil {
		return nil
	}
	var lines []string
	if r.Space.Total > 0 {
		used := max(0, min(1, 1-float64(m.available())/float64(r.Space.Total)))
		_, width := m.chartWidths()
		width += 12
		bar := hbar(used, width)
		lines = append(lines, m.chartTitle("Volume"),
			m.fitStyled("  "+barStyle.Render(bar)+mutedStyle.Render(strings.Repeat("░", width-ansi.StringWidth(bar)))+
				fmt.Sprintf(" %.0f%% used", used*100)),
			m.fit(fmt.Sprintf("  %s free of %s", humanBytes(m.available()), humanBytes(r.Space.Total))), "")
	}
	lines = append(lines, m.categoryChart()...)
	lines = append(lines, m.folderChart()...)
	if len(r.Files) > 0 {
		var bars []chartBar
		for _, f := range r.Files[:min(10, len(r.Files))] {
			bars = append(bars, chartBar{label: shortPath(f.Path, r.Home), value: f.Size.Allocated, path: true})
		}
		lines = append(lines, m.chartTitle("Largest files · allocated"))
		lines = append(append(lines, m.barChart(bars, barStyle)...), "")
	}
	lines = append(lines, m.cleanupChart()...)
	lines = append(lines, m.growthChart()...)
	lines = append(lines, m.historyChart()...)
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func (m *tuiModel) categoryChart() []string {
	r := m.report
	var bars []chartBar
	for name, size := range r.Categories {
		if size.Allocated > 0 {
			bars = append(bars, chartBar{label: name, value: size.Allocated})
		}
	}
	if len(bars) == 0 {
		return nil
	}
	slices.SortFunc(bars, func(a, b chartBar) int {
		if a.value != b.value {
			return int(min(1, max(-1, b.value-a.value)))
		}
		return strings.Compare(a.label, b.label)
	})
	if len(bars) > 10 {
		other := chartBar{label: fmt.Sprintf("Other %d categories", len(bars)-9)}
		for _, b := range bars[9:] {
			other.value += b.value
		}
		bars = append(bars[:9], other)
	}
	for i := range bars {
		bars[i].note = sharePercent(bars[i].value, r.Total.Allocated)
	}
	lines := []string{m.chartTitle("Categories · allocated · share of scan")}
	return append(append(lines, m.barChart(bars, barStyle)...), "")
}

// folderChart splits the Browse folder into its largest subfolders. Folder
// totals include their children, so the remainder is files and folders below
// the saved scan's size floor.
func (m *tuiModel) folderChart() []string {
	r := m.report
	total := r.Total.Allocated
	if m.path != r.Root {
		siblings := m.index[filepath.Dir(m.path)]
		i := slices.IndexFunc(siblings, func(d item) bool { return d.Path == m.path })
		if i < 0 {
			return nil
		}
		total = siblings[i].Size.Allocated
	}
	children := slices.Clone(m.index[m.path])
	if len(children) == 0 || total <= 0 {
		return nil
	}
	sortItems(children)
	type segment struct {
		name  string
		value int64
		style lipgloss.Style
		fill  string
	}
	var segments []segment
	var listed int64
	var other int64
	for i, c := range children {
		listed += c.Size.Allocated
		if i < len(chartPalette) {
			segments = append(segments, segment{filepath.Base(c.Path) + "/", c.Size.Allocated, chartPalette[i], "█"})
		} else {
			other += c.Size.Allocated
		}
	}
	if other > 0 {
		segments = append(segments, segment{fmt.Sprintf("Other %d folders", len(children)-len(chartPalette)), other, mutedStyle, "█"})
	}
	if rest := total - listed; rest > 0 {
		segments = append(segments, segment{"Files and small folders", rest, mutedStyle, "░"})
	}
	labelWidth, barWidth := m.chartWidths()
	width := labelWidth + barWidth + 1
	strip, used := "  ", 0
	for i, s := range segments {
		cells := int(float64(s.value)/float64(total)*float64(width) + .5)
		if i == len(segments)-1 {
			cells = width - used
		}
		cells = max(0, min(cells, width-used))
		used += cells
		strip += s.style.Render(strings.Repeat(s.fill, cells))
	}
	lines := []string{m.chartTitle("Folders in " + shortPath(m.path, r.Home) + " · follows Browse"), m.fitStyled(strip)}
	for _, s := range segments {
		line := "  " + s.style.Render(s.fill) + " " + padRight(tailFit(display(s.name), labelWidth+barWidth-2), labelWidth+barWidth-2) +
			fmt.Sprintf("%10s %5s", humanBytes(s.value), sharePercent(s.value, total))
		lines = append(lines, m.fitStyled(line))
	}
	return append(lines, "")
}

func (m *tuiModel) cleanupChart() []string {
	byAction := map[string]*chartBar{}
	counts := map[string]int{}
	for _, it := range planItems(m.report, m.days, len(m.report.Candidates), time.Now(), "", "private") {
		b := byAction[it.Action]
		if b == nil {
			b = &chartBar{label: it.Action}
			byAction[it.Action] = b
		}
		b.value += it.Size.Private
		counts[it.Action]++
	}
	if len(byAction) == 0 {
		return nil
	}
	var bars []chartBar
	for action, b := range byAction {
		b.note = fmt.Sprintf("%d", counts[action])
		bars = append(bars, *b)
	}
	slices.SortFunc(bars, func(a, b chartBar) int {
		if a.value != b.value {
			return int(min(1, max(-1, b.value-a.value)))
		}
		return strings.Compare(a.label, b.label)
	})
	age := "all ages"
	if m.days > 0 {
		age = fmt.Sprintf("at least %d days old", m.days)
	}
	lines := []string{m.chartTitle("Cleanup candidates by action · private · count · " + age)}
	return append(append(lines, m.barChart(bars, barStyle)...), "")
}

func (m *tuiModel) growthChart() []string {
	if m.delta == nil || len(m.delta.Categories) == 0 {
		return nil
	}
	var bars []chartBar
	for _, c := range m.delta.Categories[:min(10, len(m.delta.Categories))] {
		bars = append(bars, chartBar{label: c.Name, value: c.Change})
	}
	title := "Category change since " + m.delta.OldScan.Local().Format("Jan 2 15:04") + " · red grew, blue shrank"
	if m.delta.Partial {
		title += " · partial"
	}
	lines := []string{m.chartTitle(title)}
	return append(append(lines, m.divergingChart(bars)...), "")
}

func (m *tuiModel) historyChart() []string {
	if !m.growthLoaded || len(m.baselines) == 0 {
		return nil
	}
	scans := slices.Clone(m.baselines)
	slices.Reverse(scans)
	scans = append(scans, tuiBaseline{started: m.report.Started, allocated: m.report.Total.Allocated,
		available: m.available()})
	var free, scanned []int64
	var times []time.Time
	for _, s := range scans {
		free = append(free, s.available)
		scanned = append(scanned, s.allocated)
		times = append(times, s.started)
	}
	newest := scans[len(scans)-1]
	lines := []string{m.chartTitle(fmt.Sprintf("Free space · %d scans · %s now", len(scans), humanBytes(newest.available)))}
	lines = append(lines, m.timeline(free, times, 6)...)
	lines = append(lines, "", m.chartTitle(fmt.Sprintf("Scanned allocation · %d scans · %s now",
		len(scans), humanBytes(newest.allocated))))
	return append(lines, m.timeline(scanned, times, 6)...)
}

func sharePercent(part, total int64) string {
	if total <= 0 {
		return ""
	}
	share := float64(part) / float64(total)
	if share > 0 && share < .01 {
		return "<1%"
	}
	return fmt.Sprintf("%.0f%%", share*100)
}
