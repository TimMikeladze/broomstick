package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func agentsFixture(t *testing.T) (*tuiModel, string) {
	t.Helper()
	home := "/example"
	claude, codex := filepath.Join(home, ".claude"), filepath.Join(home, ".codex")
	m := newTUI(context.Background(), home, "", t.TempDir())
	m.Update(tuiLoaded{report: &scanReport{Root: home, Home: home, Depth: 3, Total: bytesUsed{Allocated: 10_000},
		Dirs: []item{
			{Path: codex, Category: "Agent data", Size: bytesUsed{Allocated: 3_000, Private: 2_000}},
			{Path: claude, Category: "Agent data", Size: bytesUsed{Allocated: 2_000, Private: 2_000}},
			{Path: filepath.Join(claude, "projects"), Category: "Agent data", Size: bytesUsed{Allocated: 1_500}},
			{Path: filepath.Join(home, "Library", "Application Support", "Claude"), Size: bytesUsed{Allocated: 500}},
			{Path: filepath.Join(home, "workspace"), Category: "Projects", Size: bytesUsed{Allocated: 4_000}},
		}}})
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 30})
	return m, claude
}

func TestTUIAgentsListsAgentFolders(t *testing.T) {
	m, claude := agentsFixture(t)
	press(m, '9', "9")
	if m.tab != agentsTab {
		t.Fatalf("9 opened %s", tuiTabs[m.tab])
	}
	var names []string
	for _, row := range m.rows {
		names = append(names, row.name)
	}
	want := []string{"Codex · ~/.codex", "Claude Code · ~/.claude", "Claude app · ~/Library/Application Support/Claude"}
	if strings.Join(names, "|") != strings.Join(want, "|") {
		t.Fatalf("rows = %q, want %q", names, want)
	}
	got := ansi.Strip(m.render())
	for _, text := range []string{"Coding agent folders", "3 folders · 5.50 kB allocated", "cleanupPeriodDays"} {
		if text == "cleanupPeriodDays" {
			press(m, 'j', "j")
			got = ansi.Strip(m.render())
		}
		if !strings.Contains(got, text) {
			t.Errorf("agents view missing %q:\n%s", text, got)
		}
	}
	if m.canMark() {
		t.Error("agent folders can be marked")
	}
	m.marked = map[string]tuiRemovalTarget{claude: {path: claude}}
	if got := ansi.Strip(m.render()); !strings.Contains(got, "Marked in Queue") || strings.Contains(got, "Space unmarks") {
		t.Errorf("inspector queue state on Agents:\n%s", got)
	}
	m.marked = nil
	press(m, '/', "/")
	for _, r := range "codex" {
		press(m, r, string(r))
	}
	if len(m.rows) != 1 || m.rows[0].name != "Codex · ~/.codex" {
		t.Fatalf("filter kept %d rows", len(m.rows))
	}
	press(m, tea.KeyEsc, "")
	press(m, tea.KeyEsc, "")
	m.cursor = 1
	m.direct[claude] = nil
	press(m, tea.KeyEnter, "")
	if m.tab != browseTab || m.path != claude {
		t.Fatalf("Enter opened %s at %q, want Browse at %q", tuiTabs[m.tab], m.path, claude)
	}
}

func TestAgentRowsMatchDataVolumePaths(t *testing.T) {
	report := &scanReport{Root: dataRoot, Home: "/Users/someone", Dirs: []item{
		{Path: dataRoot + "/Users/someone/.claude", Size: bytesUsed{Allocated: 1}},
		{Path: dataRoot + "/Users/someone/.claude/projects", Size: bytesUsed{Allocated: 1}},
	}}
	rows := agentRows(report, nil)
	if len(rows) != 1 || rows[0].name != "Claude Code · ~/.claude" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestTUITabBarFitsNineLabels(t *testing.T) {
	m, _ := agentsFixture(t)
	// At 80 columns the Queue label drops its count; from 82 it shows it.
	for _, tc := range []struct {
		queued, width int
		label         string
	}{{0, 80, "5 Queue"}, {3, 80, "5 Queue"}, {3, 82, "5 Queue 3"}, {99, 83, "5 Queue 99"}} {
		m.Update(tea.WindowSizeMsg{Width: tc.width, Height: 24})
		m.marked = make(map[string]tuiRemovalTarget)
		for i := range tc.queued {
			path := filepath.Join("/example", "q", string(rune('a'+i%26)), strings.Repeat("x", i/26+1))
			m.marked[path] = tuiRemovalTarget{path: path, size: bytesUsed{Allocated: 1}}
		}
		bar := ansi.Strip(strings.Split(m.render(), "\n")[1])
		if !strings.Contains(bar, "1 Overview") || !strings.Contains(bar, "9 Agents") || !strings.Contains(bar, tc.label) {
			t.Errorf("%d queued at %d columns: bar dropped labels: %q", tc.queued, tc.width, bar)
		}
		if ansi.StringWidth(bar) >= tc.width {
			t.Errorf("%d queued: bar is %d wide", tc.queued, ansi.StringWidth(bar))
		}
	}
}
