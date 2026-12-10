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

var (
	titleStyle  = lipgloss.NewStyle().Bold(true)
	activeStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("235")).Background(lipgloss.Color("87"))
)

func (m *tuiModel) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	// Mouse reporting only on Charts, so other views keep text selection.
	if m.tab == chartsTab && !m.help && !m.pickingBaseline && m.pendingRemoval == nil {
		view.MouseMode = tea.MouseModeCellMotion
	}
	view.WindowTitle = "Disk Audit"
	return view
}

func (m *tuiModel) render() string {
	if m.width < 42 || m.height < 11 {
		return m.fit("Disk Audit · enlarge the terminal")
	}
	if m.pendingRemoval != nil {
		return m.removalView()
	}
	if m.help {
		start := m.helpOffset
		return m.overlay("Keyboard shortcuts", tuiHelp[start:min(len(tuiHelp), start+m.overlayPage())],
			"↑↓ scroll · Esc close")
	}
	if m.pickingBaseline {
		return m.baselineView()
	}

	navigation, compact := m.navigation()
	lines := m.screenHeader(navigation)
	var body []string
	if m.tab == apfsTab || m.tab == chartsTab {
		all := m.textLines()
		if len(all) > 0 {
			end := min(len(all), m.textOffset+m.bodyHeight())
			body = all[m.textOffset:end]
		}
	} else {
		body = m.table()
	}
	lines = append(lines, body...)
	for len(lines) < m.height-4 {
		lines = append(lines, "")
	}
	first, second := m.detail()
	keys := "↑↓ move · ? help · q quit"
	if compact && m.tab != markedTab {
		keys = "9 " + m.pendingDeletionLabel() + " · ? help · q quit"
	}
	keys = m.fit(keys)
	if m.removalDone != nil {
		keys = titleStyle.Render(m.fit(fmt.Sprintf("Deleting %d of %d… · Ctrl+C stops",
			min(m.removalDone.Load()+1, int64(m.removalTotal)), m.removalTotal)))
	}
	return strings.Join(append(lines, first, second, keys, m.fit(m.contextKeys())), "\n")
}

func (m *tuiModel) available() int64 {
	if m.freeAfterRemoval != nil {
		return *m.freeAfterRemoval
	}
	return m.report.Space.Available
}

func (m *tuiModel) screenHeader(navigation string) []string {
	header := "Disk Audit"
	if m.report != nil && !m.report.Started.IsZero() && m.width >= 58 {
		date := "Scan " + m.report.Started.Local().Format("Jan 2, 2006 15:04")
		header = padRight(header, m.width-1-ansi.StringWidth(date)) + date
	}
	lines := []string{titleStyle.Render(header), navigation}
	if m.height >= 15 {
		lines = append(lines, "")
	}
	lines = append(lines, titleStyle.Render(m.fit(m.subtitle())))
	if m.tab == overviewTab && m.report != nil {
		if m.report.Space.Total > 0 {
			capacity := fmt.Sprintf("%s free of %s", humanBytes(m.available()), humanBytes(m.report.Space.Total))
			if m.width >= 66 {
				used := max(0, min(1, 1-float64(m.available())/float64(m.report.Space.Total)))
				capacity += fmt.Sprintf("   %s %.0f%% used", meter(used, 16), used*100)
			}
			lines = append(lines, m.fit(capacity))
		}
		summary := fmt.Sprintf("%s scanned · %d scan issues", humanBytes(m.report.Total.Allocated), m.issueCount())
		if m.width >= 65 {
			summary = fmt.Sprintf("%s scanned · %d entries · %d scan issues",
				humanBytes(m.report.Total.Allocated), m.report.Entries, m.issueCount())
		}
		lines = append(lines, m.fit(summary))
	}
	if m.tab == coverageTab && m.report != nil && m.height >= 13 && m.issueCount() > 0 {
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
		lines = append(lines, m.fit(strings.Join(counts, " · ")))
	}
	return lines
}

func (m *tuiModel) pendingDeletionLabel() string {
	return fmt.Sprintf("%s (%d)", tuiTabs[markedTab], len(m.marked))
}

func (m *tuiModel) navigation() (string, bool) {
	names := tuiTabs
	names[markedTab] = m.pendingDeletionLabel()
	width := 0
	for _, name := range names {
		width += len(name) + 4
	}
	padding := " "
	if width >= m.width {
		padding = ""
	}
	var labels []string
	length := 0
	for i, name := range names {
		label := fmt.Sprintf(" %d %s%s", (i+1)%10, name, padding)
		length += len(label)
		if tuiTab(i) == m.tab {
			label = activeStyle.Render(label)
		}
		labels = append(labels, label)
	}
	if length >= m.width {
		label := activeStyle.Render(fmt.Sprintf(" %d %s ", (m.tab+1)%10, names[m.tab]))
		return ansi.Truncate(label+"  Tab next view", m.width-1, "…"), true
	}
	return strings.Join(labels, ""), false
}

func (m *tuiModel) bodyHeight() int {
	rows := 3
	if m.height >= 15 {
		rows++
	}
	if m.report != nil && m.tab == overviewTab {
		rows++
		if m.report.Space.Total > 0 {
			rows++
		}
	}
	if m.report != nil && m.tab == coverageTab && m.height >= 13 && m.issueCount() > 0 {
		rows++
	}
	return max(1, m.height-4-rows)
}
func (m *tuiModel) page() int        { return max(1, m.bodyHeight()-1) }
func (m *tuiModel) overlayPage() int { return max(1, m.height-5) }

func (m *tuiModel) clampScroll() {
	m.helpOffset = max(0, min(m.helpOffset, len(tuiHelp)-m.overlayPage()))
	if m.tab == apfsTab || m.tab == chartsTab {
		m.textOffset = max(0, min(m.textOffset, len(m.textLines())-m.bodyHeight()))
	}
}

func (m *tuiModel) detail() (string, string) {
	if m.filtering {
		label := "Filter  "
		if m.tab == findTab {
			label = "Find  "
		}
		query := tailFit(display(m.filter)+"▌", m.width-1-len(label))
		return titleStyle.Render(label + query), m.fit("Enter keep · Esc clear")
	}
	if m.loading != "" {
		progress := ""
		if count := m.scanCount.Load(); count > 0 && (m.loading == "Scanning" || m.loading == "Loading scan") {
			progress = fmt.Sprintf(" · %d entries", count)
		}
		return titleStyle.Render(m.fit(m.loading + "…" + progress)), m.fit(m.status)
	}
	if m.status != "" {
		note := ""
		if row, ok := m.selected(); ok && m.tab == markedTab {
			note = row.note
		}
		return titleStyle.Render(m.fit(m.status)), m.fit(note)
	}
	if m.tab == chartsTab {
		return m.chartDetail()
	}
	row, ok := m.selected()
	if !ok {
		return "", ""
	}
	switch m.tab {
	case overviewTab:
		return m.fit(row.name), m.fit("Enter to find saved paths in this category")
	case coverageTab:
		return m.fit(row.item.Path), m.fit(row.note)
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
	if m.report != nil {
		return m.fit(shortPath(row.item.Path, m.report.Home)), m.fit(detail)
	}
	return m.fit(row.item.Path), m.fit(detail)
}

func (m *tuiModel) contextKeys() string {
	const mark = "Space mark · a mark all · "
	switch m.tab {
	case overviewTab:
		return "2 browse · 8 coverage · r scan"
	case browseTab:
		return "Enter open · Backspace parent · " + mark + "d review · / filter · s size"
	case filesTab:
		return mark + "d review · p reveal"
	case cleanupTab:
		return mark + "d review · o age"
	case growthTab:
		if len(m.baselines) > 0 {
			return "b choose baseline · / filter"
		}
		return "r save a scan · / filter"
	case apfsTab:
		return "↑↓ scroll · PgUp/PgDn page"
	case chartsTab:
		return "↑↓ select · Enter open · Backspace up · click a box · PgUp/PgDn scroll · o age"
	case findTab:
		return mark + "d review · Enter open/reveal · / edit"
	case coverageTab:
		return "/ filter · 1 overview"
	case markedTab:
		return "Space unmark · / filter · d preview"
	default:
		return ""
	}
}

func (m *tuiModel) subtitle() string {
	filter := ""
	if m.filter != "" && !m.filtering {
		filter = " · " + m.filter
	}
	if m.report == nil {
		if m.loading == "" {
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
	case apfsTab:
		return "APFS volumes and snapshots"
	case chartsTab:
		return "Charts · " + shortPath(m.root, m.report.Home)
	case findTab:
		if m.findCategory != "" {
			return "Find · " + m.findCategory + filter
		}
		return "Find in saved scan" + filter
	case coverageTab:
		return fmt.Sprintf("Coverage · %d issues · %d sampled", m.issueCount(), len(m.report.Problems)) + filter
	case markedTab:
		if m.filter != "" {
			return fmt.Sprintf("%d of %d marked%s", len(m.rows), len(m.marked), filter)
		}
		return "Review marked items"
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
		if m.delta == nil {
			return "Press r to scan again and compare."
		}
		if m.filter == "" {
			return "No directory allocation changes recorded."
		}
	case findTab:
		if m.findCategory == "" && strings.TrimSpace(m.filter) == "" {
			if m.filtering {
				return "Type a path or category."
			}
			return "Press / to search saved paths."
		}
		return "No saved paths match."
	case coverageTab:
		if m.filter == "" {
			if m.issueCount() == 0 {
				return "No scan issues recorded."
			}
			return "No example paths recorded for these issues."
		}
	case cleanupTab:
		if m.filter == "" && m.days > 0 {
			return "No candidates. Press o to include all ages."
		}
	case markedTab:
		if m.filter != "" {
			return "No marked paths match."
		}
		return "Mark items with Space or a."
	}
	return "No matching entries."
}

func (m *tuiModel) table() []string {
	if len(m.rows) == 0 {
		if m.loading != "" || m.report == nil {
			return nil
		}
		return []string{m.fit(m.emptyTable())}
	}
	lines := []string{titleStyle.Render(m.tableRow(tuiRow{}, -1))}
	end := min(len(m.rows), m.offset+m.page())
	for i := m.offset; i < end; i++ {
		lines = append(lines, m.tableRow(m.rows[i], i))
	}
	return lines
}

func (m *tuiModel) tableRow(row tuiRow, i int) string {
	name := row.name
	if row.item.Incomplete {
		name += " [partial]"
	}
	var cells []string
	path := true
	switch m.tab {
	case overviewTab:
		path = false
		share := 0.0
		if m.report.Total.Allocated > 0 {
			share = float64(row.item.Size.Allocated) / float64(m.report.Total.Allocated)
		}
		if i < 0 {
			name, cells = "Category", []string{"Allocated", "Share"}
		} else {
			part := fmt.Sprintf("%.0f%%", share*100)
			if share > 0 && share < .01 {
				part = "<1%"
			}
			cells = []string{humanBytes(row.item.Size.Allocated), part}
		}
		values := fmt.Sprintf("%12s %6s", cells[0], cells[1])
		if m.width >= 69 {
			bar := strings.Repeat(" ", 16)
			if i >= 0 {
				bar = meter(share, 16)
			}
			values = bar + " " + values
		}
		return m.rowLine(name, values, path, i == m.cursor, "")
	case growthTab:
		if i < 0 {
			name, cells = "Directory", []string{"Change"}
		} else {
			cells = []string{signedSize(row.change)}
		}
	case coverageTab:
		if i < 0 {
			name, cells = "Path", []string{"Issue"}
		} else {
			cells = []string{row.item.Category}
		}
	default:
		size := row.item.Size
		labels := [...]string{privateLabel(size), humanBytes(size.Allocated), humanBytes(size.Logical)}
		metric := m.sort
		if m.tab == markedTab {
			metric = 1
		}
		if i < 0 {
			name = "Path"
			labels = [...]string{"Private", "Allocated", "Logical"}
		}
		cells = append(cells, labels[metric])
		if m.width >= 70 {
			second := 1
			if metric == 1 {
				second = 0
			}
			cells = append(cells, labels[second])
		}
	}
	for j, cell := range cells {
		cells[j] = fmt.Sprintf("%12s", ansi.Truncate(display(cell), 12, "…"))
	}
	mark := ""
	if m.canMark() {
		mark = "   "
		if i >= 0 {
			itemPath := localRemovalPath(row.item.Path)
			switch markedPath := coveringPath(m.marked, itemPath); markedPath {
			case "":
				mark = "[ ]"
			case itemPath:
				mark = "[x]"
			default:
				mark = "[~]"
			}
		}
	} else if m.tab == markedTab {
		mark = " "
		if row.note != "" {
			mark = "!"
		}
	}
	return m.rowLine(name, strings.Join(cells, " "), path, i == m.cursor, mark)
}

func (m *tuiModel) rowLine(name, values string, path, selected bool, mark string) string {
	marker := " "
	if selected {
		marker = "›"
	}
	marker += mark + " "
	width := m.width - 4 - len(mark) - ansi.StringWidth(values)
	name = display(name)
	if path {
		name = tailFit(name, width)
	} else {
		name = ansi.Truncate(name, width, "…")
	}
	line := marker + padRight(name, width) + " " + values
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

func meter(share float64, width int) string {
	filled := int(max(0, min(1, share))*float64(width) + .5)
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

var tuiHelp = []string{
	"1 Overview           2 Browse",
	"3 Files              4 Cleanup",
	"5 Growth             6 APFS",
	"7 / f Find           8 / i Coverage",
	"9                   Pending Deletion",
	"0 / c               Charts",
	"Charts ↑↓ / Enter   Select / open a box",
	"Charts click        Open the folder clicked",
	"Tab / Shift+Tab     Switch views",
	"↑ ↓ / j k           Move",
	"PgUp / PgDn         Page",
	"Enter / Backspace   Open / parent",
	"p                   Reveal in folder",
	"/                   Filter table",
	"s                   Change size metric",
	"r                   Scan and save",
	"b                   Growth baseline",
	"o                   Cleanup age",
	"Space               Mark / unmark item",
	"[x] marked          [~] in marked folder",
	"a                   Mark matching rows",
	"d                   Queue / preview deletion",
	"q                   Quit",
}

func (m *tuiModel) overlay(title string, body []string, keys string) string {
	lines := []string{titleStyle.Render("Disk Audit"), "", titleStyle.Render(title)}
	for _, row := range body {
		lines = append(lines, row)
	}
	for len(lines) < m.height-1 {
		lines = append(lines, "")
	}
	return strings.Join(append(lines, m.fit(keys)), "\n")
}

func (m *tuiModel) baselineView() string {
	var rows []string
	for i := m.baselineOffset; i < min(len(m.baselines), m.baselineOffset+m.overlayPage()); i++ {
		b := m.baselines[i]
		name := b.started.Local().Format("Jan 2, 2006 15:04:05")
		if m.width < 51 {
			name = b.started.Local().Format("06-01-02 15:04:05")
		}
		if b.path == m.baselinePath {
			name += " · active"
		}
		if m.width >= 84 {
			name += " · " + filepath.Base(b.path)
		}
		values := fmt.Sprintf("%12s", humanBytes(b.allocated))
		rows = append(rows, m.rowLine(name, values, false, i == m.baselineCursor, ""))
	}
	return m.overlay("Choose a baseline", rows, "↑↓ move · Enter compare · Esc close")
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
	if m.tab == chartsTab {
		return m.chartLines()
	}
	return m.apfsLines()
}

func (m *tuiModel) apfsLines() []string {
	d := m.diagnostics
	if d == nil {
		return nil
	}
	var lines []string
	if c := d.Container; c != nil {
		lines = append(lines, fmt.Sprintf("%s   %s used   %s free", c.ContainerReference,
			humanBytes(c.CapacityCeiling-c.CapacityFree), humanBytes(c.CapacityFree)))
		for _, vol := range c.Volumes {
			role := strings.Join(vol.Roles, ", ")
			if role == "" {
				role = vol.Name
			}
			snaps := fmt.Sprintf("%d snapshots", len(vol.Snapshots))
			if vol.SnapshotError != "" {
				snaps = "snapshots unavailable"
			}
			lines = append(lines, fmt.Sprintf("  %-14s %-11s %s", role, humanBytes(vol.CapacityInUse), snaps))
		}
	}
	lines = append(lines, fmt.Sprintf("Open unlinked  %d visible files · %s logical",
		d.Unlinked.Count, humanBytes(d.Unlinked.LogicalBytes)))
	if d.Unlinked.Error != "" {
		lines = append(lines, d.Unlinked.Error)
	}
	lines = append(lines, d.Errors...)
	for i := range lines {
		lines[i] = m.fit(lines[i])
	}
	return lines
}

func (m *tuiModel) fit(text string) string {
	return ansi.Truncate(display(text), max(0, m.width-1), "…")
}

func (m *tuiModel) removalPage() int {
	return max(1, m.height-7)
}

func (m *tuiModel) layoutRemoval() {
	pending := m.pendingRemoval
	pending.lines = pending.lines[:0]
	for _, target := range pending.targets {
		path := ansi.Hardwrap(display(target.path), max(1, m.width-1), true)
		pending.lines = append(pending.lines, strings.Split(path, "\n")...)
	}
	pending.offset = min(pending.offset, max(0, len(pending.lines)-m.removalPage()))
}

func (m *tuiModel) removalView() string {
	header := titleStyle.Render("Disk Audit")
	pending := m.pendingRemoval
	page := m.removalPage()
	prompt := fmt.Sprintf("Permanently delete %d marked items?", len(pending.targets))
	if len(pending.targets) == 1 {
		prompt = "Permanently delete 1 marked item?"
	}
	end := min(len(pending.lines), pending.offset+page)
	summary := ""
	if len(pending.lines) > page {
		summary = fmt.Sprintf("↑↓ scroll · lines %d–%d of %d", pending.offset+1, end, len(pending.lines))
	}
	lines := []string{header, "", titleStyle.Render(m.fit(prompt)), m.fit(summary)}
	lines = append(lines, pending.lines[pending.offset:end]...)
	warning := ""
	if slices.ContainsFunc(pending.targets, func(target tuiRemovalTarget) bool { return target.vmStorage }) {
		warning = "Removal can erase VM or container data."
	}
	lines = append(lines, m.fit(warning), m.fit("Type delete and press Enter · Esc cancel"), m.fit(pending.typed+"▌"))
	return strings.Join(lines, "\n")
}
