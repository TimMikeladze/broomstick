package main

import (
	"context"
	"math"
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

func chartsFixture(t *testing.T) *tuiModel {
	t.Helper()
	report := scanReport{Version: schemaVersion, Root: "/example", Home: "/example", Depth: 3, Started: time.Now(),
		Space: space{Total: 10_000, Available: 4_000}, Total: bytesUsed{Allocated: 1_000},
		Categories: map[string]bytesUsed{"Projects": {Allocated: 1_000}},
		Dirs: []item{
			{Path: "/example/dev", Size: bytesUsed{Allocated: 600}},
			{Path: "/example/dev/app", Size: bytesUsed{Allocated: 580}},
			{Path: "/example/dev/app/src", Size: bytesUsed{Allocated: 300}},
			{Path: "/example/dev/app/vendor", Size: bytesUsed{Allocated: 200}},
			{Path: "/example/old", Size: bytesUsed{Allocated: 300}},
		},
		Files:      []item{{Path: "/example/old/disk.img", Size: bytesUsed{Allocated: 250}}},
		Candidates: []item{{Path: "/example/old", Action: "build", Size: bytesUsed{Allocated: 300, Private: 300}}},
	}
	m := newTUI(context.Background(), report.Root, "", t.TempDir())
	m.Update(tuiLoaded{report: &report})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	if load := m.openTab(chartsTab); load != nil {
		m.Update(load())
	}
	return m
}

func TestTUIChartsSurviveTinyTerminal(t *testing.T) {
	m := chartsFixture(t)
	m.Update(tea.WindowSizeMsg{Width: 20, Height: 8})
	press(m, 'j', "j")
	m.render()
	m.Update(tea.WindowSizeMsg{Width: 1, Height: 1})
	press(m, tea.KeyEnd, "")
}

func TestTUIChartsDropDeletedPaths(t *testing.T) {
	m := chartsFixture(t)
	before := ansi.Strip(strings.Join(m.chartLines(), "\n"))
	if !strings.Contains(before, "~/old/disk.img") || !strings.Contains(before, "old/") {
		t.Fatalf("fixture charts missing old/:\n%s", before)
	}
	m.removed = map[string]struct{}{"/example/old": {}}
	after := ansi.Strip(strings.Join(m.chartLines(), "\n"))
	for _, gone := range []string{"~/old/disk.img", "old/", "build"} {
		if strings.Contains(after, gone) {
			t.Errorf("charts still show deleted %q:\n%s", gone, after)
		}
	}
	// The deleted folder's bytes leave the folder total instead of turning
	// into "Files and small folders".
	if !strings.Contains(after, "600 B   86%") {
		t.Errorf("dev/ share should exclude the deleted folder:\n%s", after)
	}
}

func TestTreemapNestsAndCollapsesFolders(t *testing.T) {
	m := chartsFixture(t)
	nodes := m.treemapNodes("/example", 1_000, len(chartPalette), true)
	if len(nodes) != 3 || nodes[0].name != "dev/app/" || nodes[1].name != "old/" || nodes[2].tone != toneFiles {
		t.Fatalf("nodes %+v", nodes)
	}
	// dev/ is 97% app/, so the box shows app/'s folders plus the rest of dev/.
	var names []string
	var sum int64
	for _, c := range nodes[0].children {
		names = append(names, c.name)
		sum += c.value
	}
	if strings.Join(names, ",") != "src/,vendor/,Rest" || sum != 600 {
		t.Fatalf("dev/app/ children %v sum %d", names, sum)
	}
	_, lines := m.treemap(nodes, 0)
	text := ansi.Strip(strings.Join(lines, "\n"))
	for _, want := range []string{"dev/app/ 600 B", "src/", "old/", "┴"} {
		if !strings.Contains(text, want) {
			t.Errorf("treemap missing %q:\n%s", want, text)
		}
	}
	for _, line := range lines {
		if w := ansi.StringWidth(line); w != m.width-1 {
			t.Fatalf("treemap row is %d cells, want %d", w, m.width-1)
		}
	}
}

func TestSquarifyCoversTheRectangle(t *testing.T) {
	values := []int64{600, 300, 60, 30, 10}
	var area float64
	for _, r := range squarify(values, frect{0, 0, 40, 20}) {
		area += r.w * r.h
		if r.x < -1e-9 || r.y < -1e-9 || r.x+r.w > 40+1e-9 || r.y+r.h > 20+1e-9 {
			t.Fatalf("rectangle %+v leaves the bounds", r)
		}
	}
	if math.Abs(area-800) > 1e-6 {
		t.Fatalf("area %v, want 800", area)
	}
}

func TestTUIChartsTreemapIsExplorable(t *testing.T) {
	m := chartsFixture(t)
	if v := m.View(); v.MouseMode != tea.MouseModeCellMotion {
		t.Fatal("Charts should report mouse clicks")
	}
	press(m, 'j', "j")
	if m.chartSel != 1 || m.chartNodes[1].path != "/example/old" {
		t.Fatalf("j selected %d", m.chartSel)
	}
	if first, _ := m.chartDetail(); !strings.Contains(ansi.Strip(first), "~/old/ · 300 B · 30%") {
		t.Fatalf("detail %q", first)
	}
	// old/ has no saved subfolders, so opening it reads the folder.
	m.direct["/example/old"] = nil
	press(m, tea.KeyEnter, "")
	if m.tab != chartsTab || m.path != "/example/old" {
		t.Fatalf("Enter opened %s on %s", m.path, tuiTabs[m.tab])
	}
	press(m, tea.KeyBackspace, "")
	if m.path != "/example" || m.chartSel != 1 {
		t.Fatalf("Backspace returned to %s with %d selected", m.path, m.chartSel)
	}

	// A click opens the deepest folder under the pointer. The treemap's
	// first row sits below the screen header and the chart lines above it.
	m.textLines()
	navigation, _ := m.navigation()
	y := len(m.screenHeader(navigation)) + m.chartMapLine - m.textOffset + 1
	cell, _ := m.chartMap.at(0, 1)
	if cell.path != "/example/dev/app/src" {
		t.Fatalf("cell under the first nested box is %q", cell.path)
	}
	m.direct["/example/dev/app/src"] = nil
	m.Update(tea.MouseClickMsg{X: 2, Y: y, Button: tea.MouseLeft})
	if m.path != "/example/dev/app/src" || m.tab != chartsTab {
		t.Fatalf("click opened %s", m.path)
	}
	m.Update(tea.MouseClickMsg{X: 2, Y: y, Button: tea.MouseRight})
	if m.path != "/example/dev/app" {
		t.Fatalf("right click went to %s", m.path)
	}

	press(m, '1', "1")
	if v := m.View(); v.MouseMode != tea.MouseModeNone {
		t.Fatal("other views should leave the mouse to the terminal")
	}
}
