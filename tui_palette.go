package main

import (
	"os/exec"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type tuiPalette struct {
	query  string
	cursor int
}

type tuiCommand struct {
	label, key string
}

// commands lists what the palette can run. Each entry replays its key, so
// the palette and the keyboard share one code path.
func (m *tuiModel) commands() []tuiCommand {
	list := []tuiCommand{
		{"Go to Overview", "1"}, {"Go to Browse", "2"}, {"Go to Files", "3"}, {"Go to Cleanup", "4"},
		{"Go to Growth", "5"}, {"Go to Charts", "6"}, {"Go to Disk", "7"}, {"Go to Agents", "8"},
		{"Go to Queue", "9"},
		{"Find saved paths", "f"},
		{"Scan again and save", "r"},
	}
	if _, ok := m.selected(); ok && m.selectedPath() != "" {
		list = append(list, tuiCommand{"Copy path of the selected row", "y"}, tuiCommand{"Reveal the selected row in Finder", "O"})
	}
	if m.canMark() {
		list = append(list, tuiCommand{"Mark or unmark the selected row", "space"}, tuiCommand{"Mark every matching row", "a"},
			tuiCommand{"Mark the selected row and open Queue", "d"})
	}
	if m.tab == markedTab && len(m.rows) > 0 {
		list = append(list, tuiCommand{"Select or unselect the queued row", "space"}, tuiCommand{"Select every matching queued row", "a"})
		if m.pickedCount() > 0 {
			list = append(list, tuiCommand{"Preview deletion of the selected queued paths", "d"})
		}
		list = append(list, tuiCommand{"Preview deletion of all matching queued paths", "D"},
			tuiCommand{"Unqueue the selected rows or this row", "x"})
	}
	if m.tab >= browseTab && m.tab <= cleanupTab || m.tab == findTab {
		list = append(list, tuiCommand{"Change size metric", "s"})
	}
	if m.tab == browseTab {
		list = append(list, tuiCommand{"Switch Browse between list and treemap", "t"})
	}
	if m.tab == cleanupTab || m.tab == chartsTab {
		list = append(list, tuiCommand{"Switch cleanup age filter", "o"})
	}
	if m.tab == growthTab && len(m.baselines) > 0 {
		list = append(list, tuiCommand{"Choose Growth baseline", "b"})
	}
	switch m.tab {
	case browseTab, filesTab, cleanupTab, markedTab, growthTab, findTab, diskTab, agentsTab:
		list = append(list, tuiCommand{"Filter this table", "/"})
	}
	return append(list, tuiCommand{"Open Full Disk Access settings", "F"},
		tuiCommand{"Keyboard shortcuts", "?"}, tuiCommand{"Quit", "q"})
}

func (m *tuiModel) paletteMatches() []tuiCommand {
	terms := strings.Fields(strings.ToLower(m.palette.query))
	var out []tuiCommand
	for _, c := range m.commands() {
		if matchesTerms(c.label, terms) {
			out = append(out, c)
		}
	}
	return out
}

func (m *tuiModel) paletteKey(msg tea.KeyPressMsg) tea.Cmd {
	p := m.palette
	matches := m.paletteMatches()
	switch key := msg.String(); key {
	case "esc", "ctrl+k":
		m.palette = nil
	case "up", "ctrl+p":
		p.cursor = max(0, p.cursor-1)
	case "down", "ctrl+n", "tab":
		p.cursor = min(max(0, len(matches)-1), p.cursor+1)
	case "backspace":
		runes := []rune(p.query)
		p.query, p.cursor = string(runes[:max(0, len(runes)-1)]), 0
	case "enter":
		m.palette = nil
		if p.cursor < len(matches) {
			return m.key(keyPress(matches[p.cursor].key))
		}
	default:
		if msg.Text != "" {
			p.query += msg.Text
			p.cursor = 0
		}
	}
	return nil
}

func keyPress(key string) tea.KeyPressMsg {
	if key == "space" {
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	r := []rune(key)[0]
	return tea.KeyPressMsg{Code: r, Text: key}
}

func (m *tuiModel) paletteView() string {
	matches := m.paletteMatches()
	inner := 60
	width := min(m.width-1, inner)
	if m.width >= 64 && m.height >= 16 {
		width = min(m.width-5, inner)
	}
	rows := []string{accentStyle.Render("› ") + m.palette.query + "▌", ""}
	page := max(1, m.overlayPage()-4)
	start := max(0, m.palette.cursor-page+1)
	for i := start; i < min(len(matches), start+page); i++ {
		c := matches[i]
		key := c.key
		if key == "space" {
			key = "Space"
		}
		rows = append(rows, m.rowLine(width, i == m.palette.cursor, tuiCell{},
			tuiCell{text: c.label, left: true, style: plainStyle}, false, []tuiCell{{text: key, width: 6, style: keyStyle}}))
	}
	if len(matches) == 0 {
		rows = append(rows, mutedStyle.Render("No commands match"))
	}
	return m.overlay("Commands", rows, keyHints("enter", "run", "↑↓", "move", "esc", "close"), inner, false)
}

// selectedPath is the filesystem path behind the selected row or treemap box.
func (m *tuiModel) selectedPath() string {
	if m.report == nil {
		return ""
	}
	if m.mapView() {
		if m.chartSel < len(m.chartNodes) {
			return m.chartNodes[m.chartSel].path
		}
		return ""
	}
	if m.tab == overviewTab {
		return ""
	}
	row, ok := m.selected()
	if !ok {
		return ""
	}
	return row.item.Path
}

type tuiActionDone struct {
	done, path, fallback string
	err                  error
}

func (m *tuiModel) copySelected() tea.Cmd {
	path := m.selectedPath()
	if path == "" {
		return nil
	}
	return func() tea.Msg {
		cmd := exec.Command("pbcopy")
		cmd.Stdin = strings.NewReader(path)
		if err := cmd.Run(); err != nil {
			// OSC 52 reaches the clipboard in terminals that allow it.
			return tuiActionDone{done: "Copied ", path: path, fallback: path}
		}
		return tuiActionDone{done: "Copied ", path: path}
	}
}

func (m *tuiModel) revealSelected() tea.Cmd {
	path := m.selectedPath()
	if path == "" {
		return nil
	}
	return func() tea.Msg {
		if out, err := exec.Command("open", "-R", path).CombinedOutput(); err != nil {
			return tuiActionDone{err: commandError(err, out)}
		}
		return tuiActionDone{done: "Revealed in Finder · ", path: path}
	}
}

func (m *tuiModel) openFullDiskAccess() tea.Cmd {
	return func() tea.Msg {
		const pane = "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles"
		if out, err := exec.Command("open", pane).CombinedOutput(); err != nil {
			return tuiActionDone{err: commandError(err, out)}
		}
		return tuiActionDone{done: "Allow your terminal in Full Disk Access, reopen it and press r"}
	}
}

func commandError(err error, out []byte) error {
	if text := strings.TrimSpace(string(out)); text != "" {
		return errorString(ansi.Strip(text))
	}
	return err
}

type errorString string

func (e errorString) Error() string { return string(e) }

func (m *tuiModel) applyAction(msg tuiActionDone) {
	if msg.err != nil {
		m.setStatus(statusBad, msg.err.Error())
		return
	}
	text := msg.done + msg.path
	if msg.path != "" && m.report != nil {
		text = msg.done + shortPath(msg.path, m.report.Home)
	}
	m.setStatus(statusGood, text)
}
