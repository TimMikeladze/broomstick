package main

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func redesignFixture(t *testing.T) (*tuiModel, string) {
	t.Helper()
	home, err := canonicalDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().AddDate(0, -3, 0).Unix()
	build := filepath.Join(home, "app", "node_modules")
	writeTestFile(t, filepath.Join(build, "lib"), 1)
	report := &scanReport{Root: home, Home: home, Depth: 3, Started: time.Now(), Entries: 1200,
		Space: space{Total: 10_000, Available: 1_000}, Total: bytesUsed{Allocated: 1_000},
		Categories: map[string]bytesUsed{"Projects": {Allocated: 1_000}},
		Issues:     map[string]int64{"permission": 2},
		Dirs: []item{
			{Path: filepath.Join(home, "app"), Size: bytesUsed{Allocated: 900, Private: 900}, Category: "Projects", Modified: old},
			{Path: build, Size: bytesUsed{Allocated: 600, Private: 500}, Category: "Projects", Action: "build", Modified: old},
		},
		Candidates: []item{{Path: build, Size: bytesUsed{Allocated: 600, Private: 500}, Category: "Projects", Action: "build", Modified: old}},
	}
	m := newTUI(context.Background(), home, "", t.TempDir())
	m.Update(tuiLoaded{report: report})
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 30})
	return m, build
}

func TestTUIOverviewAnswersWhatCanGo(t *testing.T) {
	m, _ := redesignFixture(t)
	got := ansi.Strip(m.render())
	for _, want := range []string{"90% used", "500 B in 1 cleanup candidate 7+ days old", "2 paths could not be read",
		"Largest saved paths", "~/app"} {
		if !strings.Contains(got, want) {
			t.Errorf("overview missing %q:\n%s", want, got)
		}
	}
}

func TestTUIInspectorExplainsSelection(t *testing.T) {
	m, build := redesignFixture(t)
	press(m, '4', "4")
	got := ansi.Strip(m.render())
	for _, want := range []string{"node_modules/", "Verify the project can", "3 months ago", "Not marked"} {
		if !strings.Contains(got, want) {
			t.Errorf("inspector missing %q:\n%s", want, got)
		}
	}
	finishTUICommand(m, press(m, tea.KeySpace, " "))
	if _, ok := m.marked[build]; !ok {
		t.Fatal("Space did not mark the candidate")
	}
	got = ansi.Strip(m.render())
	if !strings.Contains(got, "5 Queue (1 · 600 B)") || !strings.Contains(got, "1 marked · 600 B queued") {
		t.Errorf("queue size missing from the tab or toast:\n%s", got)
	}
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	if got := ansi.Strip(m.render()); strings.Contains(got, "│ Verify") {
		t.Errorf("narrow terminal kept the inspector:\n%s", got)
	}
}

func TestTUICommandPaletteRunsKeys(t *testing.T) {
	m, _ := redesignFixture(t)
	press(m, ':', ":")
	for _, r := range "go to files" {
		press(m, r, string(r))
	}
	if got := ansi.Strip(m.render()); !strings.Contains(got, "Go to Files") || strings.Contains(got, "Go to Disk") {
		t.Fatalf("palette did not filter:\n%s", got)
	}
	press(m, tea.KeyEnter, "")
	if m.palette != nil || m.tab != filesTab {
		t.Fatalf("palette ran into %s", tuiTabs[m.tab])
	}
}

func TestTUIRescanKeepsPlaceAndKeyboard(t *testing.T) {
	m, build := redesignFixture(t)
	app := filepath.Dir(build)
	m.direct[app], m.direct[m.root] = nil, nil
	press(m, '2', "2")
	press(m, tea.KeyEnter, "")
	if m.path != app {
		t.Fatalf("Enter opened %s", m.path)
	}
	if cmd := press(m, 'r', "r"); cmd == nil || !m.scanning {
		t.Fatal("r did not start a scan")
	}
	// Browsing keeps working while the scan runs; deletion waits for it.
	press(m, tea.KeyBackspace, "")
	if m.path != m.root {
		t.Fatalf("Backspace was blocked during the scan: %s", m.path)
	}
	press(m, tea.KeyEnter, "")
	press(m, '5', "5")
	press(m, 'd', "d")
	if m.pendingRemoval != nil {
		t.Fatal("deletion preview opened during a scan")
	}
	press(m, '2', "2")
	m.showFolder(app, "")
	report := *m.report
	report.Started = report.Started.Add(time.Minute)
	m.Update(tuiLoaded{report: &report})
	if m.scanning || m.tab != browseTab || m.path != app {
		t.Fatalf("rescan moved Browse to %s on %s", m.path, tuiTabs[m.tab])
	}
	if !strings.Contains(m.status, "Scan saved") {
		t.Errorf("status %q", m.status)
	}
}

func TestTUIEveryViewFitsTheTerminal(t *testing.T) {
	m, _ := redesignFixture(t)
	for _, size := range [][2]int{{42, 11}, {80, 24}, {120, 40}, {200, 50}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for tab := range tuiTab(len(tuiTabs)) {
			m.openTab(tab)
			for _, overlay := range []func(){func() {}, func() { m.help = true }, func() { m.palette = &tuiPalette{} }} {
				overlay()
				lines := strings.Split(m.render(), "\n")
				if len(lines) > m.height {
					t.Errorf("%s at %dx%d used %d rows", tuiTabs[tab], m.width, m.height, len(lines))
				}
				for _, line := range lines {
					if w := ansi.StringWidth(line); w >= m.width {
						t.Errorf("%s at %dx%d: %d-cell line %q", tuiTabs[tab], m.width, m.height, w, ansi.Strip(line))
					}
				}
				m.help, m.palette = false, nil
			}
		}
	}
}

func TestTUIDiskKeepsCoverageWhenShort(t *testing.T) {
	m, _ := redesignFixture(t)
	m.diagnostics = &doctorReport{Container: &apfsContainer{ContainerReference: "disk3",
		Volumes: []apfsVolume{{Name: "Data"}, {Name: "System"}, {Name: "Preboot"}, {Name: "VM"}}}}
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 16})
	press(m, '8', "8")
	if got := ansi.Strip(m.render()); !strings.Contains(got, "Scan coverage · 2 issues") || !strings.Contains(got, "Full Disk Access") {
		t.Fatalf("Disk dropped the coverage heading:\n%s", got)
	}
}

func TestTUIBrowseTreemapMode(t *testing.T) {
	m, build := redesignFixture(t)
	app := filepath.Dir(build)
	video := filepath.Join(app, "render.mov")
	m.direct[m.root], m.direct[app] = nil, []item{{Path: video, Size: bytesUsed{Allocated: 250}}}
	press(m, '2', "2")
	press(m, 't', "t")
	if !m.mapView() || m.View().MouseMode != tea.MouseModeCellMotion {
		t.Fatal("t did not switch Browse to the treemap with mouse reporting")
	}
	got := ansi.Strip(m.render())
	if !strings.Contains(got, "app/") || !strings.Contains(got, "node_modules/") || !strings.Contains(got, "t list") {
		t.Fatalf("treemap missing boxes or keys:\n%s", got)
	}
	for _, line := range strings.Split(m.render(), "\n") {
		if w := ansi.StringWidth(line); w >= m.width {
			t.Fatalf("treemap line is %d cells: %q", w, ansi.Strip(line))
		}
	}
	// Space marks the folder of the selected box.
	finishTUICommand(m, press(m, tea.KeySpace, " "))
	if _, ok := m.marked[app]; !ok {
		t.Fatalf("Space in the treemap marked %+v", m.marked)
	}
	press(m, tea.KeyEnter, "")
	if m.path != app || !m.browseMap {
		t.Fatalf("Enter opened %s, treemap %v", m.path, m.browseMap)
	}
	// Files large enough get their own box, and Enter on one stays put.
	if got := ansi.Strip(m.render()); !strings.Contains(got, "render.mov") {
		t.Fatalf("file box missing:\n%s", got)
	}
	m.chartSel = slices.IndexFunc(m.chartNodes, func(n treemapNode) bool { return n.path == video })
	press(m, tea.KeyEnter, "")
	if m.path != app || !strings.Contains(m.status, "A file") {
		t.Fatalf("Enter on a file box went to %s: %q", m.path, m.status)
	}
	press(m, tea.KeyBackspace, "")
	press(m, 't', "t")
	if m.browseMap || m.path != m.root {
		t.Fatalf("t did not return to the list at %s", m.path)
	}
	if row, ok := m.selected(); !ok || row.item.Path != app {
		t.Fatalf("list did not keep the selected folder: %+v", row)
	}
}
