package main

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var eighthBlock = []rune(" ▏▎▍▌▋▊▉")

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
	if width <= 0 {
		return ""
	}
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
			style.Render(bar) + strings.Repeat(" ", max(0, barWidth-ansi.StringWidth(bar))) +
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
			left = strings.Repeat(" ", max(0, half-ansi.StringWidth(cells))) + barStyle.Render(cells)
		} else if b.value > 0 {
			right = growStyle.Render(bar) + strings.Repeat(" ", max(0, half-ansi.StringWidth(bar)))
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
			m.fitStyled("  "+barStyle.Render(bar)+mutedStyle.Render(strings.Repeat("░", max(0, width-ansi.StringWidth(bar))))+
				fmt.Sprintf(" %.0f%% used", used*100)),
			m.fit(fmt.Sprintf("  %s free of %s", humanBytes(m.available()), humanBytes(r.Space.Total))), "")
	}
	m.chartMap, m.chartNodes = nil, nil
	folder := m.folderChart()
	if m.chartMap != nil {
		m.chartMapLine += len(lines)
		m.chartLegendLine += len(lines)
	}
	lines = append(lines, folder...)
	lines = append(lines, m.categoryChart()...)
	var files []chartBar
	for _, f := range r.Files {
		if len(files) < 10 && !m.chartRemoved(f.Path) {
			files = append(files, chartBar{label: shortPath(f.Path, r.Home), value: f.Size.Allocated, path: true})
		}
	}
	if bars := files; len(bars) > 0 {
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

// folderChart draws the Browse folder as a treemap with a size list below
// it. Folder totals include their children, so the remainder is files and
// folders below the saved scan's size floor.
func (m *tuiModel) folderChart() []string {
	lines := m.folderMap(0)
	if len(lines) == 0 {
		return nil
	}
	return append(lines, "")
}

// browseMapLines is the treemap mode of Browse: the map fills the body and
// the size list shows below it when the body has room for both.
func (m *tuiModel) browseMapLines() []string {
	if m.report == nil {
		return nil
	}
	lines := m.folderMap(m.bodyHeight())
	if len(lines) == 0 {
		return []string{"  " + mutedStyle.Render(m.fit("No saved subfolders here. Press t for the list."))}
	}
	return lines
}

// folderMap draws the open folder as a treemap. With fill zero it is the
// Charts section: a title, a fixed-height map and the size list. With fill
// set it is Browse's treemap mode, which sizes the map to fill rows.
func (m *tuiModel) folderMap(fill int) []string {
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
	nodes := m.treemapNodes(m.path, total, len(treemapFills), true)
	if fill > 0 {
		nodes = m.withFileBoxes(nodes, total)
	}
	if len(nodes) == 0 || total <= 0 {
		return nil
	}
	// Deleted folders leave the total, so shares add up to what is shown.
	total = 0
	for _, n := range nodes {
		total += n.value
	}
	m.chartTotal = total
	_, barWidth := m.chartWidths()
	var lines []string
	if fill == 0 {
		lines = append(lines, m.chartTitle("Folders in "+shortPath(m.path, r.Home)))
	}
	// The map's height depends on whether the size list fits below it, and
	// the list shrinks as boxes too thin for a label fold into "Other".
	height, legend := 0, true
	for {
		if fill > 0 {
			legend = fill-len(nodes) >= 10
			height = fill
			if legend {
				height -= len(nodes)
			}
		}
		width, h := m.mapSize(height)
		thin := thinTop(nodes, width, h)
		if thin < 0 || width < 12 {
			break
		}
		nodes = foldTop(nodes, thin)
	}
	m.chartSel = max(0, min(m.chartSel, len(nodes)-1))
	m.chartNodes = nodes
	grid, rows := m.treemap(nodes, m.chartSel, height, total)
	m.chartMap, m.chartMapLine, m.chartLegendLine = grid, len(lines), len(lines)+len(rows)
	lines = append(lines, rows...)
	if !legend {
		return lines
	}
	barWidth = min(barWidth, 24)
	nameWidth := max(10, m.width-1-barWidth-22)
	for i, n := range nodes {
		key := m.nodeStyle(n).Render("█")
		if n.tone == toneFiles {
			key = mutedStyle.Render("░")
		}
		name := padRight(tailFit(display(n.name), nameWidth), nameWidth)
		share := 0.0
		if total > 0 {
			share = float64(n.value) / float64(total)
		}
		bar := ""
		if barWidth >= 4 {
			bar = meterBar(share, barWidth, m.nodeStyle(n)) + " "
		}
		values := fmt.Sprintf("%10s %5s", humanBytes(n.value), sharePercent(n.value, total))
		if i == m.chartSel {
			lines = append(lines, m.fitStyled("› "+key+activeStyle.Render(" "+name)+" "+bar+activeStyle.Render(values)))
			continue
		}
		lines = append(lines, m.fitStyled("  "+key+" "+name+" "+bar+values))
	}
	return lines
}

func (m *tuiModel) cleanupChart() []string {
	byAction := map[string]*chartBar{}
	counts := map[string]int{}
	for _, it := range planItems(m.report, m.days, len(m.report.Candidates), time.Now(), "", "private") {
		if m.chartRemoved(it.Path) {
			continue
		}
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

// chartRemoved reports a path deleted since the scan. Deletion skips the
// rescan, so charts drop these paths the way the tables do.
func (m *tuiModel) chartRemoved(path string) bool {
	return coveringPath(m.removed, localRemovalPath(path)) != ""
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

// chartKey handles treemap keys on Charts. ↑↓ move between top-level boxes
// and keep the size list row in view; Enter and Backspace move the treemap,
// and Browse with it, into and out of folders.
func (m *tuiModel) chartKey(key string) (tea.Cmd, bool) {
	m.textLines()
	switch key {
	case "up", "k", "down", "j":
		if len(m.chartNodes) == 0 {
			return nil, false
		}
		if key == "up" || key == "k" {
			m.chartSel = max(0, m.chartSel-1)
		} else {
			m.chartSel = min(len(m.chartNodes)-1, m.chartSel+1)
		}
		m.revealChart()
		return nil, true
	case "enter":
		if m.chartSel >= len(m.chartNodes) {
			return nil, true
		}
		node := m.chartNodes[m.chartSel]
		if node.path == "" {
			where := "open " + shortPath(m.path, m.report.Home) + " in Browse"
			if m.tab == browseTab {
				where = "press t for the list"
			}
			m.setStatus(statusInfo, node.name+" spans several folders · "+where)
			return nil, true
		}
		return m.chartOpen(node.path), true
	case "backspace":
		if m.path == m.root || m.report == nil {
			return nil, true
		}
		from := m.path
		m.path, m.chartSel = filepath.Dir(m.path), 0
		m.syncBrowse()
		m.textLines()
		for i, n := range m.chartNodes {
			if n.path == from || strings.HasPrefix(from, n.path+"/") {
				m.chartSel = i
				break
			}
		}
		m.revealChart()
		return nil, true
	}
	return nil, false
}

// chartOpen shows path in the treemap. Folders below the saved depth are
// read with a scoped scan, as in Browse.
func (m *tuiModel) chartOpen(path string) tea.Cmd {
	if m.report == nil || path == "" {
		return nil
	}
	m.chartSel = 0
	if m.isBrowseFile(path) {
		m.setStatus(statusInfo, "A file · Space marks it, O reveals it in Finder")
		return nil
	}
	_, indexed := m.index[path]
	if _, read := m.direct[path]; indexed || read {
		m.path = path
		m.syncBrowse()
		m.revealChart()
		return nil
	}
	return m.openFolder(path, "")
}

// revealChart scrolls so the treemap title and the selected size row show,
// preferring the size row when both do not fit.
func (m *tuiModel) revealChart() {
	m.textLines()
	if m.chartMap == nil {
		return
	}
	row := m.chartLegendLine + m.chartSel
	m.textOffset = min(m.textOffset, max(0, m.chartMapLine-1))
	if row >= m.textOffset+m.bodyHeight() {
		m.textOffset = row - m.bodyHeight() + 1
	}
	m.clampScroll()
}

// chartCell maps a screen position to a treemap cell.
func (m *tuiModel) chartCell(mouse tea.Mouse) (treemapCell, bool) {
	if !m.mapView() || m.report == nil || m.help || m.pickingBaseline || m.pendingRemoval != nil || m.palette != nil {
		return treemapCell{}, false
	}
	line := mouse.Y - len(m.layout().header) + m.textOffset
	if line < m.textOffset || line >= m.textOffset+m.bodyHeight() {
		return treemapCell{}, false
	}
	m.textLines()
	return m.chartMap.at(mouse.X-1, line-m.chartMapLine)
}

// chartClick opens the deepest folder under a left click. A box without a
// folder of its own only becomes selected. A right click goes up a level.
func (m *tuiModel) chartClick(mouse tea.Mouse) tea.Cmd {
	if m.loading != "" {
		return nil
	}
	if mouse.Button == tea.MouseRight && m.mapView() {
		cmd, _ := m.chartKey("backspace")
		return cmd
	}
	cell, ok := m.chartCell(mouse)
	if !ok || mouse.Button != tea.MouseLeft || cell.top < 0 {
		return nil
	}
	m.status = ""
	m.chartSel = cell.top
	return m.chartOpen(cell.path)
}

// chartHover tracks the pointer over the treemap. The box under it is
// lightened and named in the detail line.
func (m *tuiModel) chartHover(mouse tea.Mouse) {
	cell, ok := m.chartCell(mouse)
	if !ok || cell.box < 0 {
		m.hovering = false
		return
	}
	line := mouse.Y - len(m.layout().header) + m.textOffset
	m.hoverX, m.hoverY, m.hovering = mouse.X-1, line-m.chartMapLine, true
}

func (m *tuiModel) chartWheel(mouse tea.Mouse) {
	if !m.mapView() {
		return
	}
	switch mouse.Button {
	case tea.MouseWheelUp:
		m.textOffset -= 3
	case tea.MouseWheelDown:
		m.textOffset += 3
	}
	m.clampScroll()
}

func (m *tuiModel) chartDetail() (string, string) {
	if b, ok := m.hoveredBox(); ok {
		name := b.name
		if b.own {
			name = shortPath(b.path, m.report.Home)
			if !m.isBrowseFile(b.path) {
				name += "/"
			}
		}
		first := name + " · " + humanBytes(b.value) + " · " + sharePercent(b.value, m.chartTotal)
		hint := "Click open · right click up"
		if !b.own || m.isBrowseFile(b.path) {
			hint = "Click select · right click up"
		}
		return m.fit(first), m.fit(hint)
	}
	if m.chartSel >= len(m.chartNodes) {
		return "", ""
	}
	n := m.chartNodes[m.chartSel]
	first := n.name + " · " + humanBytes(n.value) + " · " + sharePercent(n.value, m.chartTotal)
	if n.path != "" && m.isBrowseFile(n.path) {
		first = shortPath(n.path, m.report.Home) + " · " + humanBytes(n.value) + " · " + sharePercent(n.value, m.chartTotal)
	} else if n.path != "" {
		first = shortPath(n.path, m.report.Home) + "/ · " + humanBytes(n.value) + " · " + sharePercent(n.value, m.chartTotal)
	}
	second := "Enter open · Backspace up"
	if n.path == "" {
		second = "Not one folder · Backspace up"
	}
	if m.tab == browseTab {
		second += " · t list"
	}
	return m.fit(first), m.fit(second)
}

// hoveredBox is the drawn box under the pointer.
func (m *tuiModel) hoveredBox() (treemapBox, bool) {
	g := m.chartMap
	if !m.hovering || g == nil || g.hover < 0 || g.hover >= len(g.boxes) {
		return treemapBox{}, false
	}
	return g.boxes[g.hover], true
}

// mapView reports whether the body is a treemap: Charts, or Browse in
// treemap mode. Both share the selection, keys and mouse handling.
func (m *tuiModel) mapView() bool {
	return m.tab == chartsTab || m.tab == browseTab && m.browseMap
}

// syncBrowse rebuilds Browse's rows after the treemap moves to another
// folder, so the list matches when t switches back.
func (m *tuiModel) syncBrowse() {
	if m.tab == browseTab {
		m.cursor, m.offset = 0, 0
		m.rebuild()
	}
}

// toggleBrowseMap switches Browse between the list and the treemap, keeping
// the selected folder selected.
func (m *tuiModel) toggleBrowseMap() {
	m.browseMap = !m.browseMap
	m.textOffset = 0
	if m.browseMap {
		row, _ := m.selected()
		m.chartSel = 0
		m.textLines()
		for i, n := range m.chartNodes {
			if row.item.Path != "" && (n.path == row.item.Path || strings.HasPrefix(n.path, row.item.Path+"/")) {
				m.chartSel = i
				break
			}
		}
		return
	}
	if m.chartSel < len(m.chartNodes) {
		m.reveal(m.chartNodes[m.chartSel].path)
	}
}

// selectMapRow points the list cursor at the selected box so marking acts
// on it. A box that is not a row of this folder reports why.
func (m *tuiModel) selectMapRow() bool {
	m.textLines()
	if m.chartSel >= len(m.chartNodes) {
		return false
	}
	n := m.chartNodes[m.chartSel]
	if i := slices.IndexFunc(m.rows, func(r tuiRow) bool { return r.item.Path == n.path }); i >= 0 && n.path != "" {
		m.cursor = i
		m.clamp()
		return true
	}
	m.setStatus(statusInfo, n.name+" is not one folder here · Enter opens it to mark inside")
	return false
}

// withFileBoxes gives Browse's treemap a box for each file in the folder
// that holds at least 1% of it, taken out of "Files and small folders".
func (m *tuiModel) withFileBoxes(nodes []treemapNode, total int64) []treemapNode {
	files := slices.Clone(m.direct[m.path])
	sortItems(files)
	rest := slices.IndexFunc(nodes, func(n treemapNode) bool { return n.tone == toneFiles })
	if rest < 0 {
		return nodes
	}
	var boxes []treemapNode
	for _, f := range files {
		if len(boxes) == 6 || f.Size.Allocated*100 < total || f.Size.Allocated > nodes[rest].value || m.chartRemoved(f.Path) {
			continue
		}
		nodes[rest].value -= f.Size.Allocated
		boxes = append(boxes, treemapNode{name: filepath.Base(f.Path), path: f.Path, value: f.Size.Allocated,
			tone: (len(nodes) + len(boxes)) % len(treemapFills)})
	}
	if nodes[rest].value <= 0 {
		nodes = slices.Delete(nodes, rest, rest+1)
	}
	nodes = append(nodes, boxes...)
	slices.SortStableFunc(nodes, func(a, b treemapNode) int {
		if (a.tone < 0) != (b.tone < 0) {
			if a.tone < 0 {
				return 1
			}
			return -1
		}
		return cmp.Compare(b.value, a.value)
	})
	return nodes
}

func (m *tuiModel) isBrowseFile(path string) bool {
	return m.tab == browseTab && slices.ContainsFunc(m.direct[m.path], func(f item) bool { return f.Path == path })
}
