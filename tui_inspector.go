package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// inspector describes the selected row in the right-hand pane on wide
// terminals: where it is, how big, how old, what to do with it, and what is
// inside.
func (m *tuiModel) inspector(width, height int) []string {
	row, ok := m.selected()
	if !ok {
		return nil
	}
	var lines []string
	add := func(line string) { lines = append(lines, ansi.Truncate(line, width, "…")) }
	wrap := func(text string, style func(...string) string) {
		for _, line := range strings.Split(ansi.Wordwrap(display(text), width, " /"), "\n") {
			for _, part := range strings.Split(ansi.Hardwrap(line, width, true), "\n") {
				add(style(part))
			}
		}
	}
	field := func(label, value string) {
		add(mutedStyle.Render(padRight(label, 10)) + value)
	}
	note := func(text string, style func(...string) string) {
		for _, line := range strings.Split(ansi.Wordwrap(display(text), max(1, width-10), " "), "\n") {
			add(strings.Repeat(" ", 10) + style(line))
		}
	}
	section := func(title string) {
		lines = append(lines, "", headStyle.Render(title))
	}
	home := m.report.Home

	switch m.tab {
	case overviewTab:
		add(titleStyle.Render(row.name))
		lines = append(lines, "")
		field("Allocated", humanBytes(row.item.Size.Allocated))
		field("Private", privateLabel(row.item.Size))
		field("Logical", humanBytes(row.item.Size.Logical))
		field("Share", sharePercent(row.item.Size.Allocated, m.report.Total.Allocated)+" of the scan")
		if paths := m.categoryPaths(row.name, 8); len(paths) > 0 {
			section("Largest saved paths")
			m.miniBars(&lines, paths, width)
		}
		lines = append(lines, "", mutedStyle.Render(ansi.Truncate("Enter lists every saved path", width, "…")))
		return lines
	case diskTab:
		add(titleStyle.Render(row.item.Category))
		wrap(shortPath(row.item.Path, home), mutedStyle.Render)
		lines = append(lines, "")
		wrap(row.note, plainStyle.Render)
		lines = append(lines, "")
		switch row.item.Action {
		case "permission":
			wrap("macOS blocked this folder. Press F to open Full Disk Access, allow your terminal, reopen it and press r.", warnStyle.Render)
		case "boundary":
			wrap("Another volume or a firmlink is mounted here. Its contents are not counted in this scan.", mutedStyle.Render)
		case "changed":
			wrap("The folder changed while it was being read. Scan again for a complete count.", mutedStyle.Render)
		default:
			wrap("Some entries could not be read. Scan again to retry.", mutedStyle.Render)
		}
		return lines
	case growthTab:
		add(titleStyle.Render(filepath.Base(row.item.Path) + "/"))
		wrap(shortPath(row.item.Path, home), mutedStyle.Render)
		lines = append(lines, "")
		style := growStyle
		if row.change < 0 {
			style = goodStyle
		}
		field("Change", style.Render(signedSize(row.change)))
		field("Before", humanBytes(row.item.Size.Allocated-row.change))
		field("Now", humanBytes(row.item.Size.Allocated))
		if row.item.Incomplete {
			lines = append(lines, "")
			wrap("One of the scans skipped entries here, so the change can be off.", warnStyle.Render)
		}
		lines = append(lines, "", mutedStyle.Render(ansi.Truncate("Enter opens the folder in Browse", width, "…")))
		return lines
	}

	it := row.item
	dir := row.dir || m.index[it.Path] != nil ||
		slices.ContainsFunc(m.report.Dirs, func(d item) bool { return d.Path == it.Path })
	name := row.name
	if m.tab == agentsTab {
		name, _, _ = strings.Cut(row.name, " · ")
	} else if m.tab != browseTab {
		name = filepath.Base(it.Path)
		if dir {
			name += "/"
		}
	}
	add(titleStyle.Render(display(name)))
	wrap(shortPath(it.Path, home), mutedStyle.Render)
	lines = append(lines, "")

	largest := max(it.Size.Allocated, it.Size.Logical, it.Size.Private, 1)
	barWidth := max(0, min(16, width-22))
	sizeLine := func(label, value string, bytes int64, highlight bool) {
		style := faintStyle
		if highlight {
			style = accentStyle
		}
		text := padRight(value, 11)
		if barWidth > 0 {
			text += style.Render(hbar(float64(bytes)/float64(largest), barWidth))
		}
		field(label, text)
	}
	metric := m.sort
	if m.tab == markedTab {
		metric = 1
	}
	sizeLine("Private", privateLabel(it.Size), it.Size.Private, metric == 0)
	sizeLine("Allocated", humanBytes(it.Size.Allocated), it.Size.Allocated, metric == 1)
	sizeLine("Logical", humanBytes(it.Size.Logical), it.Size.Logical, metric == 2)
	if m.tab == browseTab && m.browseTotal > 0 {
		field("Share", sharePercent(it.Size.Allocated, m.browseTotal)+" of "+shortPath(m.path, home))
	}
	if it.Modified > 0 {
		modified := time.Unix(it.Modified, 0)
		field("Modified", modified.Format("Jan 2, 2006")+" · "+ago(modified, time.Now()))
	}
	if it.Category != "" {
		field("Category", it.Category)
	}
	if m.tab == agentsTab && row.note != "" {
		lines = append(lines, "")
		wrap(row.note, mutedStyle.Render)
	}
	if it.Action != "" {
		field("Action", it.Action)
		if advice := actionAdvice[it.Action]; advice != "" {
			note(advice, mutedStyle.Render)
		}
	}
	if it.Incomplete {
		lines = append(lines, "")
		wrap("Partial: "+m.coverageReason(it.Path), warnStyle.Render)
	}

	itemPath := localRemovalPath(it.Path)
	switch covering := coveringPath(m.marked, itemPath); {
	case m.tab == markedTab && row.note != "":
		lines = append(lines, "")
		wrap("Last deletion failed: "+row.note, badStyle.Render)
	case m.tab == markedTab:
		field("Queue", "Marked · Space selects · x unqueues")
	case m.tab == agentsTab && covering != "":
		field("Queue", warnStyle.Render("Marked in Queue"))
	case covering == itemPath:
		field("Queue", badStyle.Render("Marked")+mutedStyle.Render(" · Space unmarks"))
	case covering != "":
		field("Queue", warnStyle.Render("Inside "+shortPath(covering, home)))
	case m.canMark():
		field("Queue", mutedStyle.Render("Not marked · Space marks"))
	}

	if dir {
		var children []item
		for _, c := range m.index[it.Path] {
			if coveringPath(m.removed, localRemovalPath(c.Path)) == "" {
				children = append(children, c)
			}
		}
		if len(children) > 0 {
			sortItems(children)
			section("Largest inside")
			m.miniBars(&lines, children[:min(len(children), 8)], width)
		}
	}
	return lines[:min(len(lines), height)]
}

// miniBars lists items with a bar scaled to the first, which is the largest.
func (m *tuiModel) miniBars(lines *[]string, items []item, width int) {
	if len(items) == 0 {
		return
	}
	top := max(1, items[0].Size.Allocated)
	nameWidth := max(8, width-22)
	for _, it := range items {
		name := filepath.Base(it.Path) + "/"
		if m.tab == overviewTab {
			name = shortPath(it.Path, m.report.Home)
		}
		label := padRight(tailFit(display(name), nameWidth), nameWidth)
		bar := padRight(hbar(float64(it.Size.Allocated)/float64(top), 10), 10)
		*lines = append(*lines, ansi.Truncate(label+" "+accentStyle.Render(bar)+" "+fmt.Sprintf("%9s", humanBytes(it.Size.Allocated)), width, "…"))
	}
}

// categoryPaths returns the largest saved folders and files in a category,
// skipping paths inside one already listed.
func (m *tuiModel) categoryPaths(category string, limit int) []item {
	var all []item
	for _, d := range m.report.Dirs {
		if d.Category == category {
			all = append(all, d)
		}
	}
	for _, f := range m.report.Files {
		if f.Category == category {
			all = append(all, f)
		}
	}
	sortItems(all)
	var picked []item
	listed := map[string]struct{}{}
	for _, it := range all {
		if len(picked) == limit {
			break
		}
		if coveringPath(listed, it.Path) != "" || coveringPath(m.removed, localRemovalPath(it.Path)) != "" {
			continue
		}
		if slices.ContainsFunc(picked, func(p item) bool { return strings.HasPrefix(p.Path, it.Path+"/") }) {
			continue
		}
		listed[it.Path] = struct{}{}
		picked = append(picked, it)
	}
	return picked
}
