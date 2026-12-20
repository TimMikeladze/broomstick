package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func (m *tuiModel) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	// Mouse reporting only on the treemap, so other views keep text
	// selection. All motion, so hovering a box names it.
	if m.mapView() && !m.help && !m.pickingBaseline && m.pendingRemoval == nil && m.palette == nil {
		view.MouseMode = tea.MouseModeAllMotion
	}
	view.WindowTitle = "Broomstick"
	return view
}

// tuiLayout is the one source for where the body starts and how tall it is.
// Paging, scrolling and treemap clicks all read it.
type tuiLayout struct {
	header, footer []string
	body           int
	inspector      int
}

func (m *tuiModel) inspectorWidth() int {
	if m.width < 100 || m.report == nil || m.mapView() {
		return 0
	}
	return min(56, max(34, (m.width-1)/3))
}

func (m *tuiModel) tableWidth() int {
	width := m.width - 1
	if inspector := m.inspectorWidth(); inspector > 0 {
		width -= inspector + 3
	}
	return max(1, width)
}

func (m *tuiModel) layout() tuiLayout {
	l := tuiLayout{inspector: m.inspectorWidth()}
	l.header = []string{m.titleBar(), m.tabBar()}
	if m.height >= 24 {
		l.header = append(l.header, "")
	}
	l.footer = m.footer(l.inspector > 0)
	room := m.height - len(l.header) - len(l.footer) - 3 // reserve three rows for the table
	heading := append([]string{m.viewTitle()}, m.summary(room-1)...)
	if m.tab == overviewTab && m.report != nil {
		heading = m.overviewLogo(heading, room)
	}
	l.header = append(l.header, heading...)
	l.body = max(1, m.height-len(l.header)-len(l.footer))
	return l
}

func (m *tuiModel) render() string {
	if m.width < 42 || m.height < 11 {
		return m.fit("Broomstick · enlarge the terminal")
	}
	switch {
	case m.pendingRemoval != nil:
		return m.removalView()
	case m.palette != nil:
		return m.paletteView()
	case m.help:
		return m.helpView()
	case m.pickingBaseline:
		return m.baselineView()
	}
	l := m.layout()
	lines := slices.Clone(l.header)
	var body []string
	switch {
	case m.report == nil:
		body = m.welcome(l.body)
	case m.mapView():
		all := m.textLines()
		if len(all) > 0 {
			start := min(m.textOffset, len(all))
			body = all[start:min(len(all), start+l.body)]
		}
	default:
		body = m.table(l.body)
		if l.inspector > 0 {
			width := m.tableWidth()
			side := m.inspector(l.inspector, l.body)
			rule := faintStyle.Render("│")
			joined := make([]string, l.body)
			for i := range joined {
				left, right := "", ""
				if i < len(body) {
					left = body[i]
				}
				if i < len(side) {
					right = side[i]
				}
				joined[i] = padRight(left, width) + " " + rule + " " + right
			}
			body = joined
		}
	}
	body = body[:min(len(body), l.body)]
	for len(body) < l.body {
		body = append(body, "")
	}
	lines = append(lines, body...)
	return strings.Join(append(lines, l.footer...), "\n")
}

func (m *tuiModel) available() int64 {
	return m.report.Space.Available
}

// titleBar shows the app, the scan root and either scan progress or how full
// the volume is and how old the scan is.
func (m *tuiModel) titleBar() string {
	left := accentStyle.Bold(true).Render("Broomstick")
	var right string
	now := time.Now()
	switch {
	case m.scanning && m.report != nil:
		right = m.scanProgress(m.width >= 90)
		pulse := sweepSpark(now) + " "
		if ansi.StringWidth(left+pulse+right)+3 <= m.width {
			right = pulse + right
		}
	case m.report != nil:
		var parts []string
		var meter string
		if m.report.Space.Total > 0 && m.width >= 72 {
			used := max(0, min(1, 1-float64(m.available())/float64(m.report.Space.Total)))
			fill := barStyle
			if used >= .9 {
				fill = badStyle
			} else if used >= .75 {
				fill = warnStyle
			}
			meter = meterBar(used, 10, fill) + " "
			parts = append(parts, fmt.Sprintf("%s free of %s", humanBytes(m.available()), humanBytes(m.report.Space.Total)))
		}
		if !m.report.Started.IsZero() {
			label := "scanned " + ago(m.report.Started, now)
			if m.width >= 110 {
				label = "scan " + m.report.Started.Local().Format("Jan 2, 2006 15:04")
			}
			parts = append(parts, mutedStyle.Render(label))
		}
		right = strings.Join(parts, mutedStyle.Render("  ·  "))
		if ansi.StringWidth(left+meter+right)+3 <= m.width {
			right = meter + right
		}
	}
	if m.update != "" {
		room := m.width - 1 - ansi.StringWidth(left) - ansi.StringWidth(right) - 4
		for _, note := range []string{m.update + " available · " + upgradeCommand, m.update + " available"} {
			if ansi.StringWidth(note) <= room {
				left += "  " + warnStyle.Render(note)
				break
			}
		}
	}
	if room := m.width - 1 - ansi.StringWidth(left) - ansi.StringWidth(right) - 4; room >= 12 && m.tab != overviewTab && m.update == "" {
		root := m.root
		if m.report != nil {
			root = shortPath(m.root, m.report.Home)
		}
		left += "  " + mutedStyle.Render(tailFit(display(root), room))
	}
	gap := m.width - 1 - ansi.StringWidth(left) - ansi.StringWidth(right)
	if gap < 2 {
		return m.fitStyled(left + "  " + right)
	}
	return left + strings.Repeat(" ", gap) + right
}

// scanProgress reads the counters the scanner updates about once a second.
func (m *tuiModel) scanProgress(long bool) string {
	count := m.scanCount.Load()
	elapsed := time.Since(m.scanStarted)
	text := "Scanning"
	if m.scanBaseline > 0 {
		text += fmt.Sprintf(" %d%%", min(99, count*100/m.scanBaseline))
	}
	if long || m.scanBaseline == 0 {
		text += " · " + thousands(count) + " entries"
	}
	if long {
		text += " · " + clock(elapsed)
	}
	return text
}

func (m *tuiModel) queueTotals() (count int, size bytesUsed) {
	for _, target := range m.marked {
		size.add(target.size)
	}
	return len(m.marked), size
}

// tabBar fits nine full labels in 80 columns by shortening the Queue label
// last, down to no count at all.
// Narrower terminals show the active label and digits for the rest. Find
// highlights the Browse slot.
func (m *tuiModel) tabBar() string {
	active := m.tab
	if active == findTab {
		active = browseTab
	}
	count, size := m.queueTotals()
	labels := func(queue string) []string {
		names := make([]string, barTabs)
		for i := range barTabs {
			names[i] = tuiTabs[i]
		}
		names[markedTab] = queue
		if m.tab == findTab {
			names[browseTab] = "Find"
		}
		return names
	}
	// Roomy tabs pad every label. Tight tabs pad only the active one and
	// separate the rest with one space. Bare tabs pad none.
	render := func(names []string, tight, bare bool) (string, int) {
		var b strings.Builder
		width := 0
		for i, name := range names {
			if tuiTab(i) == active && bare {
				if i > 0 {
					b.WriteString(" ")
					width++
				}
				label := fmt.Sprintf("%d %s", i+1, name)
				width += ansi.StringWidth(label)
				b.WriteString(tabActiveStyle.Render(label))
				continue
			}
			if tuiTab(i) == active {
				label := fmt.Sprintf(" %d %s ", i+1, name)
				width += ansi.StringWidth(label)
				b.WriteString(tabActiveStyle.Render(label))
				continue
			}
			digit := accentStyle.Render(fmt.Sprintf("%d", i+1)) + " " + tabStyle.Render(name)
			plain := fmt.Sprintf("%d %s", i+1, name)
			if tight {
				if i > 0 && (bare || tuiTab(i-1) != active) {
					b.WriteString(" ")
					width++
				}
				b.WriteString(digit)
				width += ansi.StringWidth(plain)
				continue
			}
			b.WriteString(" " + digit + " ")
			width += ansi.StringWidth(plain) + 2
		}
		return b.String(), width
	}
	queue := fmt.Sprintf("Queue (%d)", count)
	for _, tight := range []bool{false, true} {
		for _, name := range []string{fmt.Sprintf("Queue (%d · %s)", count, humanBytes(size.Allocated)), queue} {
			if count == 0 && name != queue {
				continue
			}
			if bar, width := render(labels(name), tight, false); width < m.width {
				return bar
			}
		}
	}
	short := "Queue"
	if count > 0 {
		short = fmt.Sprintf("Queue %d", count)
	}
	if bar, width := render(labels(short), true, true); width < m.width {
		return bar
	}
	// The Queue title and toasts still show the count.
	if bar, width := render(labels("Queue"), true, true); width < m.width {
		return bar
	}
	names := labels(queue)
	var b strings.Builder
	for i := range barTabs {
		if tuiTab(i) == active {
			b.WriteString(tabActiveStyle.Render(fmt.Sprintf(" %d %s ", i+1, names[i])))
			continue
		}
		digit := fmt.Sprintf(" %d", i+1)
		if tuiTab(i) == markedTab && count > 0 {
			digit += fmt.Sprintf("(%d)", count)
		}
		b.WriteString(tabStyle.Render(digit + " "))
	}
	return m.fitStyled(b.String())
}

// viewTitle names what the table shows, with totals on the right.
func (m *tuiModel) viewTitle() string {
	left, right := m.subtitle(), m.subtitleStats()
	left = titleStyle.Render(m.fit(left))
	if right == "" {
		return left
	}
	right = mutedStyle.Render(right)
	gap := m.width - 1 - ansi.StringWidth(left) - ansi.StringWidth(right)
	if gap < 2 {
		return left
	}
	return left + strings.Repeat(" ", gap) + right
}

func (m *tuiModel) subtitleStats() string {
	if m.report == nil {
		return ""
	}
	switch m.tab {
	case browseTab:
		return humanBytes(m.browseTotal) + " · " + plural(int64(len(m.rows)), "item")
	case filesTab:
		if len(m.rows) > 0 {
			return plural(int64(len(m.rows)), "item") + " · sorted by " + strings.ToLower(tuiSorts[m.sort])
		}
	case findTab:
		if len(m.findRows) > 0 {
			return plural(int64(len(m.findRows)), "item") + " · sorted by " + strings.ToLower(tuiSorts[m.sort])
		}
	case cleanupTab:
		var private int64
		for _, row := range m.rows {
			private += row.item.Size.Private
		}
		return plural(int64(len(m.rows)), "item") + " · " + humanBytes(private) + " private"
	case growthTab:
		if m.delta != nil {
			return "scanned " + signedSize(m.delta.Allocated.Change)
		}
	case agentsTab:
		if len(m.rows) > 0 {
			return plural(int64(len(m.rows)), "folder") + " · " + humanBytes(m.agentsTotal()) + " allocated"
		}
	}
	return ""
}

func (m *tuiModel) bodyHeight() int  { return m.layout().body }
func (m *tuiModel) page() int        { return max(1, m.bodyHeight()-1) }
func (m *tuiModel) overlayPage() int { return max(1, m.height-6) }

func (m *tuiModel) clampScroll() {
	m.helpOffset = max(0, min(m.helpOffset, len(tuiHelp)-m.overlayPage()))
	if m.mapView() {
		m.textOffset = max(0, min(m.textOffset, len(m.textLines())-m.bodyHeight()))
	}
}

// footer is the status line and key bar, plus two detail lines for the
// selected row when no inspector is shown.
func (m *tuiModel) footer(inspector bool) []string {
	first, second := m.detail()
	keys := m.keyBar()
	if inspector || m.mapView() && m.width >= 100 {
		if !m.filtering && m.removalDone == nil && m.loading == "" && !m.statusVisible() && !m.mapView() {
			first = ""
		}
		return []string{first, keys}
	}
	return []string{first, second, keys}
}

func (m *tuiModel) statusVisible() bool {
	return m.status != "" && (m.report == nil || m.statusAt.IsZero() || time.Since(m.statusAt) <= 6*time.Second)
}

func plural(n int64, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	if strings.HasSuffix(noun, "y") {
		return thousands(n) + " " + strings.TrimSuffix(noun, "y") + "ies"
	}
	return thousands(n) + " " + noun + "s"
}

func (m *tuiModel) statusStyle() lipgloss.Style {
	switch m.statusKind {
	case statusGood:
		return goodStyle.Bold(true)
	case statusBad:
		return badStyle.Bold(true)
	}
	return titleStyle
}

func (m *tuiModel) detail() (string, string) {
	if m.filtering {
		label := "Filter  "
		if m.tab == findTab {
			label = "Find  "
		}
		query := tailFit(display(m.filter)+"▌", m.width-1-len(label))
		return accentStyle.Bold(true).Render(label) + query, mutedStyle.Render(m.fit("Enter keep · ↑↓ move · Esc clear"))
	}
	if m.removalDone != nil {
		done, share, _, _ := m.removalProgress()
		text := fmt.Sprintf("Deleting %d of %d… · Ctrl+C stops", min(done+1, len(m.removing)), len(m.removing))
		mark := sweepSpark(time.Now()) + " "
		if ansi.StringWidth(mark+text) >= m.width {
			text = fmt.Sprintf("Deleting %d/%d · Ctrl+C stops", min(done+1, len(m.removing)), len(m.removing))
		}
		line := mark + badStyle.Bold(true).Render(text)
		if room := m.width - 3 - ansi.StringWidth(line); room >= 4 {
			line += "  " + meterBar(share, min(12, room), badStyle)
		}
		return m.fitStyled(line), m.fit(m.status)
	}
	if m.loading != "" && m.report != nil {
		return m.fitStyled(sweepSpark(time.Now()) + " " + titleStyle.Render(m.loading+"…")), m.fit(m.status)
	}
	if m.statusVisible() {
		note := ""
		if row, ok := m.selected(); ok && m.tab == markedTab {
			note = row.note
		}
		return m.statusStyle().Render(m.fit(m.status)), m.fit(note)
	}
	if m.mapView() {
		return m.chartDetail()
	}
	row, ok := m.selected()
	if !ok || m.report == nil {
		return "", ""
	}
	switch m.tab {
	case overviewTab:
		return m.fit(row.name), mutedStyle.Render(m.fit("Enter lists saved paths in this category"))
	case diskTab:
		return m.fit(shortPath(row.item.Path, m.report.Home)), mutedStyle.Render(m.fit(row.note))
	case growthTab:
		return m.fit(shortPath(row.item.Path, m.report.Home)), mutedStyle.Render(m.fit(row.note))
	}
	detail := row.note
	if row.item.Incomplete {
		detail = m.coverageReason(row.item.Path)
	} else if detail == "" && m.canMark() {
		if folder := coveringPath(m.marked, filepath.Dir(localRemovalPath(row.item.Path))); folder != "" {
			detail = "Marked folder · " + shortPath(folder, m.report.Home)
		}
	}
	if detail == "" && !row.item.Incomplete {
		detail = row.item.Category
		if row.item.Modified > 0 {
			if detail != "" {
				detail += " · "
			}
			detail += time.Unix(row.item.Modified, 0).Format("Modified Jan 2, 2006 15:04")
		}
	}
	return m.fit(shortPath(row.item.Path, m.report.Home)), mutedStyle.Render(m.fit(detail))
}

// keyBar lists the keys for the open view, then the global ones, and drops
// whatever does not fit.
func (m *tuiModel) keyBar() string {
	var pairs []string
	switch {
	case m.report == nil:
		pairs = []string{"r", "scan", "q", "quit"}
		return keyHints(pairs...)
	}
	switch m.tab {
	case overviewTab:
		pairs = []string{"enter", "paths in category", "4", "cleanup", "r", "scan again"}
	case browseTab:
		pairs = []string{"enter", "open", "⌫", "up", "space", "mark", "d", "queue", "t", "treemap", "f", "find", "/", "filter", "s", "size"}
		if m.browseMap {
			pairs = []string{"↑↓", "select", "enter", "open", "⌫", "up", "space", "mark", "d", "queue", "t", "list", "click", "open"}
		}
	case filesTab:
		pairs = []string{"space", "mark", "d", "queue", "p", "show in folder", "/", "filter", "s", "size"}
	case cleanupTab:
		pairs = []string{"space", "mark", "a", "mark all", "d", "queue", "o", "age", "p", "show in folder"}
	case markedTab:
		pairs = []string{"space", "select", "a", "select all", "d", "delete all…", "x", "unqueue", "/", "filter", "p", "show in folder"}
		if m.pickedCount() > 0 {
			pairs = []string{"space", "select", "a", "select all", "d", "delete selected…", "D", "delete all…", "x", "unqueue", "/", "filter"}
		}
	case growthTab:
		pairs = []string{"enter", "open", "b", "baseline", "/", "filter"}
	case chartsTab:
		pairs = []string{"↑↓", "select", "enter", "open", "⌫", "up", "click", "open", "o", "age"}
	case diskTab:
		pairs = []string{"F", "full disk access", "/", "filter", "r", "scan again"}
	case agentsTab:
		pairs = []string{"enter", "open in browse", "/", "filter", "r", "scan again"}
	case findTab:
		pairs = []string{"enter", "expand or open", "⌫", "parent", "p", "show in folder", "space", "mark", "/", "edit"}
	}
	if m.report != nil && m.tab != overviewTab && m.tab != chartsTab {
		pairs = append(pairs, "y", "copy", "O", "finder")
	}
	pairs = append(pairs, ":", "commands")
	// Help and quit always show; view keys fill the space before them.
	global := keyHints("?", "help", "q", "quit")
	limit := m.width - 1 - ansi.StringWidth(global) - 2
	var out string
	for i := 0; i+1 < len(pairs); i += 2 {
		next := keyHints(pairs[i], pairs[i+1])
		if out != "" {
			next = out + "  " + next
		}
		if ansi.StringWidth(next) > limit {
			break
		}
		out = next
	}
	if out == "" {
		return global
	}
	return out + "  " + global
}

func (m *tuiModel) subtitle() string {
	filter := ""
	if m.filter != "" && !m.filtering {
		filter = " · " + m.filter
	}
	if m.report == nil {
		if m.loading == "" && !m.scanning {
			return "Press r to scan " + m.root
		}
		return m.root
	}
	switch m.tab {
	case overviewTab:
		return shortPath(m.root, m.report.Home)
	case browseTab:
		return shortPath(m.path, m.report.Home) + filter
	case filesTab:
		return "Largest saved files" + filter
	case cleanupTab:
		age := "all ages"
		if m.days > 0 {
			age = fmt.Sprintf("at least %d days old", m.days)
		}
		return "Cleanup candidates · " + age + filter
	case growthTab:
		if m.delta != nil {
			text := "Since " + m.delta.OldScan.Local().Format("Jan 2 15:04") +
				" · Free " + signedSize(m.delta.Available.Change)
			if m.delta.Partial {
				text += " · Partial"
			}
			return text + filter
		}
		return "Growth between scans" + filter
	case diskTab:
		return "Volumes and snapshots"
	case chartsTab:
		return "Charts · " + shortPath(m.root, m.report.Home)
	case agentsTab:
		return "Coding agent folders" + filter
	case findTab:
		if m.findCategory != "" {
			return "Find · " + m.findCategory + filter
		}
		return "Find in saved scan" + filter
	case markedTab:
		count, size := m.queueTotals()
		for _, target := range m.removing {
			if _, ok := m.marked[target.path]; ok {
				count--
				size.subtract(target.size)
			}
		}
		if len(m.removing) > 0 && count == 0 {
			return fmt.Sprintf("Deleting %s", plural(int64(len(m.removing)), "queued item"))
		}
		totals := fmt.Sprintf("%s allocated · %s private", humanBytes(size.Allocated), humanBytes(size.Private))
		if picked := m.pickedCount(); picked > 0 {
			var sel bytesUsed
			for _, row := range m.rows {
				if m.isPicked(row.item.Path) {
					sel.add(row.item.Size)
				}
			}
			totals += fmt.Sprintf(" · %d selected, %s", picked, humanBytes(sel.Allocated))
		}
		if m.filter != "" {
			return fmt.Sprintf("%d of %d marked · %s%s", len(m.rows), count, totals, filter)
		}
		if count == 0 {
			return "Queue is empty"
		}
		if len(m.removing) > 0 {
			return fmt.Sprintf("%d waiting · %s", count, totals)
		}
		return fmt.Sprintf("%d marked · %s", count, totals)
	default:
		return ""
	}
}

func (m *tuiModel) issueCount() int64 {
	var count int64
	for _, n := range m.report.Issues {
		count += n
	}
	return count
}

func issueLabel(kind string) string {
	switch kind {
	case "boundary":
		return "Boundary"
	case "permission":
		return "Access denied"
	case "changed":
		return "Changed"
	case "read":
		return "Read error"
	default:
		return kind
	}
}

func privateLabel(b bytesUsed) string {
	if b.PrivateCoverage == 0 && b.Private == 0 {
		return "—"
	}
	private := humanBytes(b.Private)
	if b.PrivateCoverage > 0 && b.PrivateCoverage < b.Allocated {
		private += "+"
	}
	return private
}

func signedSize(bytes int64) string {
	n := humanBytes(bytes)
	if bytes >= 0 {
		return "+" + n
	}
	return n
}

func (m *tuiModel) emptyTable() string {
	switch m.tab {
	case overviewTab:
		return "No allocated bytes by category."
	case growthTab:
		if m.historyLoading {
			return sweepSpark(time.Now()) + " Reading scan history…"
		}
		if m.delta == nil {
			return "No earlier scan of this root. Press r to scan again and compare."
		}
		if m.filter == "" {
			return "No directory allocation changes recorded."
		}
	case findTab:
		if m.findCategory == "" && strings.TrimSpace(m.filter) == "" {
			if m.filtering {
				return "Type words from a path or category."
			}
			return "Press / to search saved paths."
		}
		return "No saved paths match."
	case diskTab:
		if m.filter == "" {
			if m.issueCount() == 0 {
				return "No scan issues recorded. Every folder was read."
			}
			return "No example paths recorded for these issues."
		}
	case cleanupTab:
		if m.filter == "" && m.days > 0 {
			return "No candidates at least 7 days old. Press o to include all ages."
		}
		if m.filter == "" {
			return "No cleanup candidates in this scan."
		}
	case markedTab:
		if m.filter != "" {
			return "No marked paths match."
		}
		if len(m.removing) > 0 {
			return "Nothing else is queued. Items you mark now wait here for the next deletion."
		}
		return "Mark items with Space in Browse, Files, Cleanup or Find. They wait here until you delete them."
	case browseTab:
		if m.filter == "" {
			return "Nothing above the size floor in this folder."
		}
	case agentsTab:
		if m.filter == "" {
			return "No coding agent folders in this scan."
		}
	}
	return "No matching entries."
}

func (m *tuiModel) table(height int) []string {
	width := m.tableWidth()
	if len(m.rows) == 0 {
		if m.loading != "" || m.report == nil {
			return nil
		}
		text := ansi.Wrap(m.emptyTable(), max(1, width-2), "")
		var lines []string
		for _, line := range strings.Split(text, "\n") {
			lines = append(lines, "  "+mutedStyle.Render(line))
		}
		return lines
	}
	lines := []string{m.tableRow(tuiRow{}, -1, width)}
	end := min(len(m.rows), m.offset+max(1, height-1))
	for i := m.offset; i < end; i++ {
		lines = append(lines, m.tableRow(m.rows[i], i, width))
	}
	return lines
}

type tuiCell struct {
	text  string
	width int
	left  bool
	style lipgloss.Style
	// prefix leads the name cell and survives the left truncation of a long
	// path. Find puts the tree indent and marker here.
	prefix string
}

func sizeCell(text string) tuiCell { return tuiCell{text: text, width: 10, style: plainStyle} }

// tableRow lays out one row. Optional columns appear as the table widens:
// a share bar in Browse, action and age in Cleanup, age in Files and Find.
func (m *tuiModel) tableRow(row tuiRow, i, width int) string {
	header := i < 0
	name := row.name
	if row.item.Incomplete {
		name += " [partial]"
	}
	var cells []tuiCell
	path := true
	now := time.Now()
	head := func(text string, w int, left bool) tuiCell {
		return tuiCell{text: text, width: w, left: left, style: headStyle}
	}
	switch m.tab {
	case overviewTab:
		path = false
		share := 0.0
		if m.report.Total.Allocated > 0 {
			share = float64(row.item.Size.Allocated) / float64(m.report.Total.Allocated)
		}
		if header {
			name = "Category"
			if width >= 60 {
				cells = append(cells, head("", 16, true))
			}
			cells = append(cells, head("Allocated", 10, false), head("Share", 5, false))
			break
		}
		if width >= 60 {
			cells = append(cells, tuiCell{text: meterBar(share, 16, chartPalette[i%len(chartPalette)]), width: 16, left: true, style: plainStyle})
		}
		part := sharePercent(row.item.Size.Allocated, m.report.Total.Allocated)
		cells = append(cells, sizeCell(humanBytes(row.item.Size.Allocated)), tuiCell{text: part, width: 5, style: mutedStyle})
	case growthTab:
		if header {
			name = "Directory"
			cells = append(cells, head("Change", 11, false))
			if width >= 64 {
				cells = append(cells, head("Now", 10, false))
			}
			break
		}
		style := growStyle
		if row.change < 0 {
			style = goodStyle
		}
		cells = append(cells, tuiCell{text: signedSize(row.change), width: 11, style: style})
		if width >= 64 {
			cells = append(cells, tuiCell{text: humanBytes(row.item.Size.Allocated), width: 10, style: mutedStyle})
		}
	case diskTab:
		if header {
			name = "Path"
			cells = append(cells, head("Issue", 14, false))
			break
		}
		cells = append(cells, tuiCell{text: row.item.Category, width: 14, style: warnStyle})
	default:
		size := row.item.Size
		labels := [...]string{privateLabel(size), humanBytes(size.Allocated), humanBytes(size.Logical)}
		titles := [...]string{"Private", "Allocated", "Logical"}
		metric := m.sort
		if m.tab == markedTab || m.tab == agentsTab {
			metric = 1
		}
		second := 1
		if metric == 1 {
			second = 0
		}
		if header {
			name = "Name"
			switch m.tab {
			case agentsTab:
				name = "Agent"
			case browseTab:
			default:
				name = "Path"
			}
		}
		if m.tab == browseTab && width >= 60 {
			if header {
				cells = append(cells, head("Share", 13, true))
			} else {
				share := 0.0
				if m.browseTotal > 0 {
					share = float64(size.Allocated) / float64(m.browseTotal)
				}
				cells = append(cells, tuiCell{text: meterBar(share, 8, accentStyle) + " " +
					fmt.Sprintf("%4s", sharePercent(size.Allocated, m.browseTotal)), width: 13, left: true, style: plainStyle})
			}
		}
		if m.tab == cleanupTab && width >= 84 {
			if header {
				cells = append(cells, head("Action", 13, true))
			} else {
				cells = append(cells, tuiCell{text: row.item.Action, width: 13, left: true, style: mutedStyle})
			}
		}
		if (m.tab == cleanupTab || m.tab == filesTab || m.tab == findTab || m.tab == browseTab || m.tab == agentsTab) && width >= 66 {
			if header {
				cells = append(cells, head("Age", 4, false))
			} else {
				cells = append(cells, tuiCell{text: ageShort(row.item.Modified, now), width: 4, style: mutedStyle})
			}
		}
		if header {
			cells = append(cells, head(titles[metric], 10, false))
		} else {
			cells = append(cells, sizeCell(labels[metric]))
		}
		if width >= 72 {
			if header {
				cells = append(cells, head(titles[second], 10, false))
			} else {
				cells = append(cells, tuiCell{text: labels[second], width: 10, style: mutedStyle})
			}
		}
	}
	var mark tuiCell
	if m.canMark() {
		mark = tuiCell{text: "   ", width: 3, left: true, style: plainStyle}
		if !header {
			itemPath := localRemovalPath(row.item.Path)
			switch markedPath := coveringPath(m.marked, itemPath); markedPath {
			case "":
				mark = tuiCell{text: "[ ]", width: 3, left: true, style: faintStyle}
			case itemPath:
				mark = tuiCell{text: "[x]", width: 3, left: true, style: badStyle.Bold(true)}
			default:
				mark = tuiCell{text: "[~]", width: 3, left: true, style: warnStyle}
			}
		}
	} else if m.tab == markedTab {
		// A checkbox for selection, then ! when the last deletion failed.
		mark = tuiCell{text: "    ", width: 4, left: true, style: plainStyle}
		if !header {
			box, style := "[ ]", faintStyle
			if m.isPicked(row.item.Path) {
				box, style = "[x]", accentStyle.Bold(true)
			}
			mark = tuiCell{text: style.Render(box), width: 4, left: true, style: plainStyle}
			if m.marked[row.item.Path].failure != "" {
				mark.text += badStyle.Bold(true).Render("!")
			}
		}
	}
	nameStyle := plainStyle
	if header {
		nameStyle = headStyle
	} else if row.dir {
		nameStyle = titleStyle
	}
	nameCell := tuiCell{text: name, left: true, style: nameStyle}
	if m.tab == findTab {
		switch {
		case header:
			nameCell.prefix = "  "
		case row.kids > 0 && m.findOpen[row.item.Path]:
			nameCell.prefix = strings.Repeat("  ", row.depth) + "▾ "
		case row.kids > 0:
			nameCell.prefix = strings.Repeat("  ", row.depth) + "▸ "
		default:
			nameCell.prefix = strings.Repeat("  ", row.depth+1)
		}
	}
	return m.rowLine(width, !header && i == m.cursor, mark, nameCell, path, cells)
}

// rowLine joins a cursor, an optional mark, the name and the value cells
// into exactly width cells. A selected row drops per-cell colors so its
// background runs unbroken.
func (m *tuiModel) rowLine(width int, selected bool, mark, name tuiCell, path bool, cells []tuiCell) string {
	cursor := tuiCell{text: " ", width: 1, left: true, style: plainStyle}
	if selected {
		cursor.text = "›"
	}
	parts := []tuiCell{cursor}
	if mark.width > 0 {
		parts = append(parts, mark)
	}
	used := len(parts) + len(cells) // one space after each part before the name and before each cell
	for _, c := range parts {
		used += c.width
	}
	for _, c := range cells {
		used += c.width
	}
	name.width = max(1, width-used)
	name.text = display(name.text)
	prefix := name.prefix
	// Deep rows give up indent before the name drops under half the column.
	if extra := ansi.StringWidth(prefix) - name.width/2; extra > 0 {
		prefix = ansi.TruncateLeft(prefix, extra, "")
	}
	room := max(1, name.width-ansi.StringWidth(prefix))
	if path {
		name.text = prefix + tailFit(name.text, room)
	} else {
		name.text = prefix + ansi.Truncate(name.text, room, "…")
	}
	parts = append(append(parts, name), cells...)
	var b strings.Builder
	for i, c := range parts {
		if i > 0 {
			b.WriteByte(' ')
		}
		text := c.text
		if selected {
			text = ansi.Strip(text)
		}
		if ansi.StringWidth(text) > c.width {
			text = ansi.Truncate(text, c.width, "…")
		}
		pad := strings.Repeat(" ", max(0, c.width-ansi.StringWidth(text)))
		if !selected {
			text = c.style.Render(text)
		}
		if c.left {
			b.WriteString(text + pad)
		} else {
			b.WriteString(pad + text)
		}
	}
	line := b.String()
	if ansi.StringWidth(line) > width {
		line = ansi.Truncate(line, width, "")
	}
	if selected {
		return activeStyle.Render(line)
	}
	return line
}

func tailFit(s string, width int) string {
	if extra := ansi.StringWidth(s) - width; extra > 0 {
		return ansi.TruncateLeft(s, extra+2, "…")
	}
	return s
}

func padRight(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}

// summary is the dashboard above the Overview and Disk tables, cut to room
// lines so the table keeps at least three.
func (m *tuiModel) summary(room int) []string {
	if m.report == nil || room <= 0 {
		return nil
	}
	var lines []string
	switch m.tab {
	case overviewTab:
		lines = m.overviewSummary()
	case diskTab:
		lines = m.diskSummary(room)
	case markedTab:
		lines = m.removalSummary()
	default:
		return nil
	}
	if len(lines) > room {
		lines = lines[:room]
	}
	return lines
}

// removalProgress reads the running deletion: how many targets are done,
// the share of bytes they held, the bytes freed so far, and the target being
// deleted now. Targets go one at a time in m.removing order.
func (m *tuiModel) removalProgress() (done int, share float64, freed int64, current *tuiRemovalTarget) {
	if m.removalDone == nil || len(m.removing) == 0 {
		return 0, 0, 0, nil
	}
	done = min(int(m.removalDone.Load()), len(m.removing))
	var total int64
	for i, target := range m.removing {
		total += target.size.Allocated
		if i < done {
			freed += target.size.Allocated
		}
	}
	share = float64(done) / float64(len(m.removing))
	if total > 0 {
		share = float64(freed) / float64(total)
	}
	if done < len(m.removing) {
		current = &m.removing[done]
	}
	return done, share, freed, current
}

// removalSummary collapses the running deletion into a block above the
// Queue rows that are still waiting.
func (m *tuiModel) removalSummary() []string {
	done, share, freed, current := m.removalProgress()
	if m.removalDone == nil {
		return nil
	}
	var total int64
	for _, target := range m.removing {
		total += target.size.Allocated
	}
	progress := fmt.Sprintf("%d of %d · %s of %s freed · Ctrl+C stops", done, len(m.removing), humanBytes(freed), humanBytes(total))
	if m.width >= 66 {
		progress = meterBar(share, min(28, m.width/4), badStyle) + fmt.Sprintf(" %3.0f%%  ", share*100) + progress
	}
	lines := []string{m.summaryLine("Deleting", progress)}
	if current != nil {
		size := humanBytes(current.size.Allocated)
		room := max(8, m.tableWidth()-12-len(size))
		if m.width < 60 {
			room = max(8, m.tableWidth()-2-len(size))
		}
		lines = append(lines, m.summaryLine("Now", titleStyle.Render(tailFit(display(shortPath(current.path, m.report.Home)), room))+"  "+mutedStyle.Render(size)))
	}
	return append(lines, "")
}

func (m *tuiModel) summaryLine(label, text string) string {
	if m.width < 60 {
		return m.fitStyled(text)
	}
	return m.fitStyled(mutedStyle.Render(padRight(label, 10)) + text)
}

func (m *tuiModel) overviewSummary() []string {
	r := m.report
	var lines []string
	if r.Space.Total > 0 {
		used := max(0, min(1, 1-float64(m.available())/float64(r.Space.Total)))
		fill := barStyle
		if used >= .9 {
			fill = badStyle
		} else if used >= .75 {
			fill = warnStyle
		}
		capacity := fmt.Sprintf("%s free of %s", humanBytes(m.available()), humanBytes(r.Space.Total))
		if m.width >= 66 {
			capacity = meterBar(used, min(28, m.width/4), fill) + fmt.Sprintf(" %.0f%% used · ", used*100) + capacity
		}
		lines = append(lines, m.summaryLine("Capacity", capacity))
	}
	issues := plural(m.issueCount(), "scan issue")
	scanned := fmt.Sprintf("%s · %s", humanBytes(r.Total.Allocated), issues)
	if m.width >= 65 {
		scanned = fmt.Sprintf("%s in %s · %s", humanBytes(r.Total.Allocated), plural(r.Entries, "entry"), issues)
	}
	lines = append(lines, m.summaryLine("Scanned", scanned))
	var reclaim int64
	var candidates int
	for _, it := range planItems(r, m.days, len(r.Candidates), time.Now(), "", "private") {
		if coveringPath(m.removed, localRemovalPath(it.Path)) == "" {
			reclaim += it.Size.Private
			candidates++
		}
	}
	if candidates > 0 {
		age := "of any age"
		if m.days > 0 {
			age = fmt.Sprintf("%d+ days old", m.days)
		}
		lines = append(lines, m.summaryLine("Reclaim", goodStyle.Bold(true).Render(humanBytes(reclaim))+
			fmt.Sprintf(" in %s %s · ", plural(int64(candidates), "cleanup candidate"), age)+keyStyle.Render("4")+" to review"))
	}
	if count, size := m.queueTotals(); count > 0 {
		lines = append(lines, m.summaryLine("Queue", fmt.Sprintf("%d marked · %s allocated · ", count, humanBytes(size.Allocated))+
			keyStyle.Render("9")+" to review"))
	}
	if d := m.delta; d != nil {
		style := growStyle
		if d.Allocated.Change < 0 {
			style = goodStyle
		}
		lines = append(lines, m.summaryLine("Growth", style.Render(signedSize(d.Allocated.Change))+" since "+
			d.OldScan.Local().Format("Jan 2 15:04")+" · free "+signedSize(d.Available.Change)+" · "+keyStyle.Render("5")+" to compare"))
	}
	if denied := r.Issues["permission"]; denied > 0 {
		lines = append(lines, m.summaryLine("Access", warnStyle.Render(plural(denied, "path")+" could not be read")+
			" · "+keyStyle.Render("F")+" opens Full Disk Access"))
	}
	return append(lines, "")
}

// diskSummary keeps the coverage heading and counts, and drops APFS volume
// lines first when room is short.
func (m *tuiModel) diskSummary(room int) []string {
	var lines []string
	d := m.diagnostics
	switch {
	case m.diskLoading:
		mark := sweepSpark(time.Now()) + " "
		label := "Reading APFS volumes and snapshots"
		if ansi.StringWidth(mark+label) >= m.width {
			label = "Reading APFS data"
		}
		lines = append(lines, mark+mutedStyle.Render(label))
	case d != nil:
		if c := d.Container; c != nil {
			lines = append(lines, m.summaryLine("Container", fmt.Sprintf("%s · %s used · %s free", c.ContainerReference,
				humanBytes(c.CapacityCeiling-c.CapacityFree), humanBytes(c.CapacityFree))))
			for _, vol := range c.Volumes {
				role := strings.Join(vol.Roles, ", ")
				if role == "" {
					role = vol.Name
				}
				snaps := fmt.Sprintf("%d snapshots", len(vol.Snapshots))
				if len(vol.Snapshots) == 1 {
					snaps = "1 snapshot"
				}
				if vol.SnapshotError != "" {
					snaps = "snapshots unavailable"
				}
				lines = append(lines, m.summaryLine("", fmt.Sprintf("%-14s %10s  ", role, humanBytes(vol.CapacityInUse))+mutedStyle.Render(snaps)))
			}
		}
		lines = append(lines, m.summaryLine("Unlinked", fmt.Sprintf("%s held open · %s logical",
			plural(int64(d.Unlinked.Count), "deleted file"), humanBytes(d.Unlinked.LogicalBytes))))
		if d.Unlinked.Error != "" {
			lines = append(lines, m.summaryLine("", warnStyle.Render(d.Unlinked.Error)))
		}
		for _, e := range d.Errors {
			lines = append(lines, m.summaryLine("", warnStyle.Render(e)))
		}
	}
	coverage := []string{"", titleStyle.Render(m.fit(fmt.Sprintf("Scan coverage · %s · %d sampled", plural(m.issueCount(), "issue"), len(m.report.Problems))))}
	if m.issueCount() > 0 {
		names := make([]string, 0, len(m.report.Issues))
		for kind, count := range m.report.Issues {
			if count > 0 {
				names = append(names, kind)
			}
		}
		slices.Sort(names)
		var counts []string
		for _, kind := range names {
			counts = append(counts, fmt.Sprintf("%s %d", issueLabel(kind), m.report.Issues[kind]))
		}
		text := mutedStyle.Render(strings.Join(counts, " · "))
		if m.report.Issues["permission"] > 0 {
			text += mutedStyle.Render(" · ") + keyStyle.Render("F") + mutedStyle.Render(" Full Disk Access, then r")
		}
		coverage = append(coverage, m.fitStyled(text))
	}
	if keep := room - len(coverage); len(lines) > keep {
		lines = lines[:max(0, keep)]
	}
	if len(lines) == 0 {
		coverage = coverage[1:]
	}
	return append(lines, coverage...)
}

// welcome fills the body before the first report: scan progress, or the
// error that stopped it.
func (m *tuiModel) welcome(height int) []string {
	now := time.Now()
	var lines []string
	var rate string
	switch {
	case m.scanning:
		count := m.scanCount.Load()
		elapsed := now.Sub(m.scanStarted)
		if elapsed > time.Second && count > 0 {
			rate = " · " + thousands(int64(float64(count)/elapsed.Seconds())) + " per second"
		}
		lines = append(lines,
			titleStyle.Render(m.fit("Scanning "+display(m.root))),
			thousands(count)+" entries · "+clock(elapsed))
		if p := m.scanPath.Load(); p != nil {
			lines = append(lines, mutedStyle.Render(tailFit(display(*p), m.width-3)))
		} else {
			lines = append(lines, "")
		}
		lines = append(lines, "",
			mutedStyle.Render(m.fit("Broomstick reads sizes only. Nothing is deleted until you confirm in Queue.")),
			mutedStyle.Render(m.fit("The scan is saved to ~/Library/Application Support/broomstick.")))
	case m.loading != "":
		lines = append(lines, titleStyle.Render(m.fit(m.loading+"…")))
	default:
		lines = append(lines, titleStyle.Render(m.fit("No scan loaded")))
		if m.status != "" {
			lines = append(lines, badStyle.Render(m.fit(m.status)))
		}
		lines = append(lines, "", keyHints("r", "scan "+display(m.root), "q", "quit"))
	}
	logo := m.welcomeLogo(height-len(lines), now)
	if len(logo) == 0 {
		if m.scanning {
			lines[1] = sweepSpark(now) + " " + lines[1]
		} else if m.loading != "" {
			lines[0] = sweepSpark(now) + " " + lines[0]
		}
	}
	// The rate is optional. Keep the count and elapsed time on short screens.
	if rate != "" && ansi.StringWidth(lines[1]+rate) <= m.width-3 {
		lines[1] += rate
	}
	lines = append(logo, lines...)
	top := max(0, (height-len(lines))/3)
	out := make([]string, 0, height)
	for range top {
		out = append(out, "")
	}
	for _, line := range lines {
		out = append(out, "  "+line)
	}
	for i := range out {
		out[i] = m.fitStyled(out[i])
	}
	return out
}

// Leave one blank row between the broom and the scan details.
func (m *tuiModel) welcomeLogo(room int, now time.Time) []string {
	frame := 0
	if m.scanning {
		frame = logoFrame(m.scanStarted, now)
	} else if m.loading != "" {
		frame = int(now.UnixMilli() / logoFrameTime.Milliseconds())
	}
	fits := func(b *logoBake) bool { return room > b.Rows && m.width >= b.Cols+3 }
	if b := m.broom("full"); m.loading == "" && fits(b) {
		return append(b.frame(frame), "")
	}
	if b := m.broom("compact"); fits(b) {
		return append(b.frame(frame), "")
	}
	return nil
}

var tuiHelp = []string{
	"# Views",
	"1 to 9            Views in tab order, from Overview to Agents",
	"f                 Find saved paths",
	"c  i              Charts, Disk",
	"Tab  Shift+Tab    Next or previous view",
	"# Move",
	"↑ ↓  j k          Move",
	"PgUp PgDn         Page (also Ctrl+U, Ctrl+D)",
	"Home End  g G     First or last row",
	"Enter             Open a folder, category, result or treemap box",
	"                  In Find, expand or collapse a result marked ▸",
	"Backspace         Parent folder; in Find, the parent result",
	"t                 Browse as a list or a treemap",
	"                  In the treemap, hover names a box, click opens it",
	"p                 Show a file in its folder",
	"# Mark and delete",
	"Space             Mark or unmark; in Queue, select",
	"a                 Mark every matching row; in Queue, select all",
	"d                 Mark and open Queue; in Queue, preview deletion",
	"                  of the selected rows, or all rows if none",
	"D                 In Queue, preview deletion of all rows",
	"x                 In Queue, unqueue the selected rows or this row",
	"[x] [~] [ ]       Marked, inside a marked folder, not marked",
	"# Selected item",
	"y                 Copy the path",
	"O                 Reveal in Finder",
	"# Tables",
	"/                 Filter the table",
	"s                 Size metric: private, allocated, logical",
	"o                 Cleanup age: 7 days or older, or any age",
	"b                 Growth baseline",
	"# Scan",
	"r                 Scan again and save",
	"F                 Full Disk Access settings",
	"# App",
	":  Ctrl+K         Commands",
	"?                 This help",
	"q                 Quit",
}

func (m *tuiModel) helpView() string {
	start := m.helpOffset
	var rows []string
	for _, line := range tuiHelp[start:min(len(tuiHelp), start+m.overlayPage())] {
		if title, ok := strings.CutPrefix(line, "# "); ok {
			rows = append(rows, accentStyle.Bold(true).Render(title))
			continue
		}
		runes := []rune(line)
		split := min(len(runes), 18)
		key := strings.TrimRight(string(runes[:split]), " ")
		rows = append(rows, "  "+keyStyle.Render(key)+strings.Repeat(" ", 18-ansi.StringWidth(key))+string(runes[split:]))
	}
	return m.overlay("Keyboard shortcuts", rows, keyHints("↑↓", "scroll", "esc", "close"), 72, false)
}

// overlay draws a box centered on the screen when there is room, or a plain
// full screen in small terminals.
func (m *tuiModel) overlay(title string, body []string, keys string, inner int, danger bool) string {
	border := faintStyle
	if danger {
		border = badStyle
	}
	if m.width < 64 || m.height < 16 {
		lines := []string{accentStyle.Bold(true).Render("Broomstick"), "", titleStyle.Render(m.fit(title))}
		for _, row := range body {
			lines = append(lines, m.fitStyled(row))
		}
		for len(lines) < m.height-1 {
			lines = append(lines, "")
		}
		return strings.Join(append(lines[:min(len(lines), m.height-1)], m.fitStyled(keys)), "\n")
	}
	boxWidth := min(m.width-1, inner+4)
	inside := boxWidth - 4
	left := strings.Repeat(" ", max(0, (m.width-1-boxWidth)/2))
	head := "╭─ " + title + " "
	head = ansi.Truncate(head, boxWidth-1, "…")
	var box []string
	box = append(box, left+border.Render("╭─ ")+titleStyle.Render(strings.TrimPrefix(head, "╭─ "))+
		border.Render(strings.Repeat("─", max(0, boxWidth-1-ansi.StringWidth(head)))+"╮"))
	row := func(text string) string {
		text = ansi.Truncate(text, inside, "…")
		return left + border.Render("│") + " " + padRight(text, inside) + " " + border.Render("│")
	}
	for _, line := range body {
		box = append(box, row(line))
	}
	box = append(box, row(""), row(keys), left+border.Render("╰"+strings.Repeat("─", boxWidth-2)+"╯"))
	top := max(0, (m.height-len(box))/2)
	lines := make([]string, 0, m.height)
	for range top {
		lines = append(lines, "")
	}
	lines = append(lines, box...)
	for len(lines) < m.height {
		lines = append(lines, "")
	}
	return strings.Join(lines[:m.height], "\n")
}

func (m *tuiModel) baselineView() string {
	var rows []string
	inner := 60
	for i := m.baselineOffset; i < min(len(m.baselines), m.baselineOffset+m.overlayPage()-3); i++ {
		b := m.baselines[i]
		name := b.started.Local().Format("Jan 2, 2006 15:04:05")
		if m.width < 51 {
			name = b.started.Local().Format("06-01-02 15:04:05")
		}
		if b.path == m.baselinePath {
			name += " · active"
		}
		name += " · " + ago(b.started, time.Now())
		cells := []tuiCell{sizeCell(humanBytes(b.allocated))}
		width := min(m.width-1, inner)
		if m.width < 64 {
			width = m.width - 1
		}
		rows = append(rows, m.rowLine(width, i == m.baselineCursor, tuiCell{}, tuiCell{text: name, left: true, style: plainStyle}, false, cells))
	}
	return m.overlay("Choose a baseline", rows, keyHints("↑↓", "move", "enter", "compare", "esc", "close"), inner, false)
}

func (m *tuiModel) coverageReason(root string) string {
	root = alias(root)
	for _, p := range m.problems {
		if p.Kind == "boundary" {
			continue
		}
		path := alias(p.Path)
		if path == root {
			return "Skipped here · " + p.Error
		}
		if relative, ok := relativeWithin(root, path); ok {
			return "Skipped " + relative + " · " + p.Error
		}
	}
	return "Some entries were skipped. Press r to retry the scan."
}

func (m *tuiModel) textLines() []string {
	switch {
	case m.tab == chartsTab:
		return m.chartLines()
	case m.mapView():
		return m.browseMapLines()
	}
	return nil
}

func (m *tuiModel) fit(text string) string {
	return ansi.Truncate(display(text), max(0, m.width-1), "…")
}

// removalBoxed reports whether the deletion preview draws as a box.
func (m *tuiModel) removalBoxed() bool { return m.width >= 64 && m.height >= 16 }

func (m *tuiModel) removalPage() int {
	if m.removalBoxed() {
		return max(1, m.height-11)
	}
	return max(1, m.height-7)
}

func (m *tuiModel) removalInner() int {
	if !m.removalBoxed() {
		return max(1, m.width-1)
	}
	longest := 0
	for _, target := range m.pendingRemoval.targets {
		longest = max(longest, ansi.StringWidth(display(target.path)))
	}
	return min(m.width-5, max(60, longest))
}

func (m *tuiModel) layoutRemoval() {
	pending := m.pendingRemoval
	pending.lines = pending.lines[:0]
	inner := m.removalInner()
	for _, target := range pending.targets {
		path := ansi.Hardwrap(display(target.path), max(1, inner), true)
		pending.lines = append(pending.lines, strings.Split(path, "\n")...)
	}
	pending.offset = min(pending.offset, max(0, len(pending.lines)-m.removalPage()))
}

func (m *tuiModel) removalView() string {
	pending := m.pendingRemoval
	page := m.removalPage()
	kind := "marked"
	if pending.selected {
		kind = "selected"
	}
	prompt := fmt.Sprintf("Permanently delete %d %s items?", len(pending.targets), kind)
	if len(pending.targets) == 1 {
		prompt = "Permanently delete 1 " + kind + " item?"
	}
	var size bytesUsed
	for _, target := range pending.targets {
		size.add(target.size)
	}
	end := min(len(pending.lines), pending.offset+page)
	summary := humanBytes(size.Allocated) + " allocated · " + humanBytes(size.Private) + " private · not moved to the Trash"
	if len(pending.lines) > page {
		summary += fmt.Sprintf(" · lines %d–%d of %d", pending.offset+1, end, len(pending.lines))
	}
	warning := ""
	if slices.ContainsFunc(pending.targets, func(target tuiRemovalTarget) bool { return target.vmStorage }) {
		warning = warnStyle.Bold(true).Render("Removal can erase VM or container data.")
	}
	input := pending.typed + "▌"
	if pending.typed == "delete" {
		input = badStyle.Bold(true).Render(pending.typed) + "▌"
	}
	if !m.removalBoxed() {
		lines := []string{accentStyle.Bold(true).Render("Broomstick"), "", badStyle.Bold(true).Render(m.fit(prompt)), mutedStyle.Render(m.fit(summary))}
		lines = append(lines, pending.lines[pending.offset:end]...)
		lines = append(lines, m.fitStyled(warning), m.fit("Type delete and press Enter · Esc cancel"), m.fitStyled(input))
		return strings.Join(lines, "\n")
	}
	body := []string{badStyle.Bold(true).Render(prompt), mutedStyle.Render(summary), ""}
	body = append(body, pending.lines[pending.offset:end]...)
	body = append(body, "")
	if warning != "" {
		body = append(body, warning)
	}
	body = append(body, "Type "+badStyle.Bold(true).Render("delete")+" and press Enter", input)
	return m.overlay("Delete", body, keyHints("esc", "cancel", "↑↓", "scroll"), m.removalInner(), true)
}
