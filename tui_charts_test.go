package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestHbarScalesInEighths(t *testing.T) {
	for _, c := range []struct {
		share float64
		width int
		want  string
	}{{0, 4, ""}, {.5, 4, "██"}, {.5625, 4, "██▎"}, {1, 4, "████"}, {.001, 4, "▏"}, {2, 2, "██"}} {
		if got := hbar(c.share, c.width); got != c.want {
			t.Errorf("hbar(%v, %d) = %q, want %q", c.share, c.width, got, c.want)
		}
	}
}

func TestTUIChartsTab(t *testing.T) {
	history := t.TempDir()
	now := time.Now().Truncate(time.Second)
	report := scanReport{Version: schemaVersion, Root: "/example", Home: "/example", VolumeID: "volume", Depth: 3,
		Started: now, Space: space{Total: 10_000_000_000, Available: 4_000_000_000},
		Total: bytesUsed{Allocated: 1_000_000_000},
		Categories: map[string]bytesUsed{
			"Projects": {Allocated: 600_000_000}, "Developer caches": {Allocated: 400_000_000}},
		Dirs: []item{
			{Path: "/example/dev", Size: bytesUsed{Allocated: 700_000_000}},
			{Path: "/example/docs", Size: bytesUsed{Allocated: 200_000_000}},
			{Path: "/example/dev/build", Size: bytesUsed{Allocated: 500_000_000}},
		},
		Files: []item{{Path: "/example/dev/disk.img", Size: bytesUsed{Allocated: 300_000_000}}},
		Candidates: []item{
			{Path: "/example/dev/build", Action: "build", Size: bytesUsed{Allocated: 500_000_000, Private: 450_000_000}},
			{Path: "/example/dev/build/cache", Action: "build", Size: bytesUsed{Allocated: 50_000_000, Private: 50_000_000}},
		},
	}
	old := report
	old.Started, old.Space.Available = now.Add(-time.Hour), 5_000_000_000
	old.Categories = map[string]bytesUsed{"Projects": {Allocated: 800_000_000}, "Developer caches": {Allocated: 100_000_000}}
	if err := saveScan(filepath.Join(history, "old.json.gz"), &old); err != nil {
		t.Fatal(err)
	}

	m := newTUI(context.Background(), report.Root, "", history)
	m.Update(tuiLoaded{report: &report})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	load := press(m, '0', "0")
	if m.tab != chartsTab || load == nil {
		t.Fatalf("0 opened %s and scheduled history %v", tuiTabs[m.tab], load != nil)
	}
	m.Update(load())
	text := ansi.Strip(strings.Join(m.chartLines(), "\n"))
	for _, want := range []string{
		"60% used", "4.00 GB free of 10.00 GB",
		"Projects", "600.00 MB   60%",
		"Folders in /example", "dev/", "Files and small folders", "100.00 MB   10%",
		"~/dev/disk.img",
		// The nested build/cache candidate is covered by its parent.
		"build", "450.00 MB     1",
		"Category change since", "+300.00 MB", "-200.00 MB",
		"Free space · 2 scans · 4.00 GB now", "5.00 GB ┤",
		// Equal values label the row their dots sit on.
		"1.00 GB ┤   ●      ●",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("charts missing %q:\n%s", want, text)
		}
	}
	for _, line := range strings.Split(m.render(), "\n") {
		if w := ansi.StringWidth(line); w >= m.width {
			t.Fatalf("line is %d cells wide in a %d-cell terminal: %q", w, m.width, ansi.Strip(line))
		}
	}

	press(m, tea.KeyEnd, "")
	if m.textOffset == 0 || !strings.Contains(ansi.Strip(m.render()), "Scanned allocation") {
		t.Fatalf("End did not scroll to the history charts: offset %d", m.textOffset)
	}

	// The folder chart follows the folder open in Browse.
	m.direct["/example"], m.direct["/example/dev"] = nil, nil
	press(m, '2', "2")
	press(m, tea.KeyEnter, "")
	press(m, '0', "0")
	if m.textOffset != 0 || !strings.Contains(ansi.Strip(strings.Join(m.chartLines(), "\n")), "Folders in ~/dev") {
		t.Fatalf("folder chart did not follow Browse to %s", m.path)
	}

	m.Update(tea.WindowSizeMsg{Width: 44, Height: 20})
	for _, line := range m.chartLines() {
		if w := ansi.StringWidth(line); w >= m.width {
			t.Fatalf("narrow line is %d cells wide: %q", w, ansi.Strip(line))
		}
	}
}
