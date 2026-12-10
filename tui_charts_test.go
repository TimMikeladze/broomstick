package main

import (
	"context"
	"math"
	"path/filepath"
	"regexp"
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
	load := press(m, '7', "7")
	if m.tab != chartsTab || load == nil {
		t.Fatalf("0 opened %s and scheduled history %v", tuiTabs[m.tab], load != nil)
	}
	m.Update(load())
	text := ansi.Strip(strings.Join(m.chartLines(), "\n"))
	for _, want := range []string{
		"60% used", "4.00 GB free of 10.00 GB",
		"Projects", "600.00 MB   60%",
		"Folders in ~", "dev/", "Files and small folders", "100.00 MB   10%",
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
	press(m, '7', "7")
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
	nodes := m.treemapNodes("/example", 1_000, len(treemapFills), true)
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
	g, lines := m.treemap(nodes, 0, 0, 1_000)
	text := ansi.Strip(strings.Join(lines, "\n"))
	// dev/app/ holds nested boxes, so it gets a header row with its size and
	// share. Gutters are half blocks, not box-drawing rules.
	if !regexp.MustCompile(`dev/app/ +600 B  60%`).MatchString(text) {
		t.Errorf("treemap missing the dev/app/ header:\n%s", text)
	}
	for _, want := range []string{"src/", "old/", "▀"} {
		if !strings.Contains(text, want) {
			t.Errorf("treemap missing %q:\n%s", want, text)
		}
	}
	if strings.ContainsAny(text, "┴┬┼│─") {
		t.Errorf("colored treemap drew box rules:\n%s", text)
	}
	for _, line := range lines {
		if w := ansi.StringWidth(line); w != m.width-1 {
			t.Fatalf("treemap row is %d cells, want %d", w, m.width-1)
		}
	}
	// Nested boxes stop at their container, so two gutters never sit side
	// by side, and every cell is a gutter or part of a box.
	for y, row := range g.cells {
		for x, c := range row {
			if !c.gutter && c.box < 0 {
				t.Fatalf("cell %d,%d belongs to no box", x, y)
			}
			if x > 0 && c.gutter && c.v && !c.h && row[x-1].gutter && row[x-1].v && !row[x-1].h {
				t.Fatalf("double gutter at %d,%d", x, y)
			}
		}
	}

	// Without color, gutters fall back to rules that join.
	m.plainColor = true
	_, lines = m.treemap(nodes, 0, 0, 1_000)
	if text := ansi.Strip(strings.Join(lines, "\n")); !strings.Contains(text, "┴") {
		t.Errorf("plain treemap missing joined rules:\n%s", text)
	}
}

func TestTreemapFoldsThinTopLevelBoxes(t *testing.T) {
	nodes := []treemapNode{
		{name: "big/", value: 9_000, tone: 0},
		{name: "small/", value: 60, tone: 1},
		{name: "Files and small folders", value: 40, tone: toneFiles},
	}
	thin := thinTop(nodes, 40, 8)
	if thin != 1 {
		t.Fatalf("thinTop = %d, want the small folder", thin)
	}
	nodes = foldTop(nodes, thin)
	if len(nodes) != 3 || nodes[1].name != "Other 1 folder" || nodes[1].value != 60 || nodes[2].tone != toneFiles {
		t.Fatalf("folded nodes %+v", nodes)
	}
	if thinTop(nodes, 40, 8) != -1 {
		t.Fatal("folded map still has a thin folder")
	}
	nodes = foldTop(append(nodes[:1:1], treemapNode{name: "clip.mov", value: 5, tone: 2}, nodes[1], nodes[2]), 1)
	if nodes[1].name != "Other 2 items" || nodes[1].value != 65 {
		t.Fatalf("folding a file gave %+v", nodes[1])
	}
}

func TestTreemapShadesStayDistinctIn256Colors(t *testing.T) {
	m := chartsFixture(t)
	m.cubeColor = true
	nodes := m.treemapNodes("/example", 1_000, len(treemapFills), true)
	g, _ := m.treemap(nodes, 0, 0, 1_000)
	fills := map[string]string{}
	for _, row := range g.cells {
		for _, c := range row {
			if c.gutter || c.top != 0 || c.bg == "" {
				continue
			}
			if c.bg != cubeColor(c.bg) && c.bg != cubeRest {
				t.Fatalf("%s is not a color-cube entry", c.bg)
			}
			if luminance(c.bg) < .02 {
				t.Fatalf("%s is near black", c.bg)
			}
			if prev, ok := fills[c.bg]; ok && prev != c.path && c.path != "/example/dev/app" && prev != "/example/dev/app" {
				t.Fatalf("%s and %s share %s", prev, c.path, c.bg)
			}
			fills[c.bg] = c.path
		}
	}
	if len(fills) < 3 {
		t.Fatalf("dev/app/ drew %d colors, want header, src/ and vendor/ apart: %v", len(fills), fills)
	}
	seen := map[string]bool{}
	for _, c := range treemapFills256 {
		if seen[c] || cubeColor(c) != c || 1.05/(luminance(c)+.05) < 4.5 {
			t.Errorf("256-color fill %s repeats, is off the cube or is too light", c)
		}
		seen[c] = true
	}
}

func TestTreemapFolderOfOnlyRestIsOneBox(t *testing.T) {
	m := chartsFixture(t)
	nodes := []treemapNode{
		{name: "Downloads/", path: "/example/Downloads", value: 900, tone: 0, children: []treemapNode{
			{name: "tiny/", path: "/example/Downloads/tiny", value: 2, tone: 0},
			{name: "Rest", value: 898, tone: toneRest},
		}},
		{name: "old/", path: "/example/old", value: 100, tone: 1},
	}
	_, lines := m.treemap(nodes, 1, 0, 1_000)
	text := ansi.Strip(strings.Join(lines, "\n"))
	if !strings.Contains(text, "Downloads/") || strings.Contains(text, "Rest") || strings.Contains(text, "tiny/") {
		t.Fatalf("Downloads/ should draw as one box after tiny/ folds:\n%s", text)
	}
}

func TestTreemapLabelsFit(t *testing.T) {
	for _, c := range []struct {
		width int
		want  string
	}{{9, "3.50 GB"}, {6, "3.5 GB"}, {4, "3.5G"}, {2, "4G"}, {1, ""}} {
		if got := fitSize(3_504_000_000, c.width); got != c.want {
			t.Errorf("fitSize(3.5 GB, %d) = %q, want %q", c.width, got, c.want)
		}
	}
	// Every fill, and every shade a nested box gets, keeps white text at
	// WCAG AA.
	for _, fill := range treemapFills {
		for rank := range 9 {
			c := childFill(fill, rank)
			if ratio := 1.05 / (luminance(c) + .05); ratio < 4.5 || textOn(c) != "#ffffff" {
				t.Errorf("%s rank %d is %s with contrast %.2f", fill, rank, c, ratio)
			}
		}
		if ratio := 1.05 / (luminance(fill) + .05); ratio < 4.5 {
			t.Errorf("fill %s contrast %.2f", fill, ratio)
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
	if v := m.View(); v.MouseMode != tea.MouseModeAllMotion {
		t.Fatal("Charts should report mouse clicks and motion")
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
	y := len(m.layout().header) + m.chartMapLine - m.textOffset + 1
	// Column 0 is the map's left gutter.
	if cell, _ := m.chartMap.at(0, 1); !cell.gutter || cell.top >= 0 {
		t.Fatalf("column 0 is %+v, want the left gutter", cell)
	}
	cell, _ := m.chartMap.at(1, 1)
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

	// Hovering names the box under the pointer in the detail line, not the
	// selected one, and leaving the map goes back to the selection.
	m.textLines()
	hx, hy := -1, -1
	for y, row := range m.chartMap.cells {
		for x, c := range row {
			if hx < 0 && c.path == "/example/dev/app/vendor" && !c.gutter {
				hx, hy = x, y
			}
		}
	}
	top := len(m.layout().header) + m.chartMapLine - m.textOffset
	m.Update(tea.MouseMotionMsg{X: hx + 1, Y: top + hy})
	m.render()
	if first, _ := m.chartDetail(); !strings.Contains(first, "~/dev/app/vendor/ · 200 B") {
		t.Fatalf("hover detail %q", first)
	}
	m.Update(tea.MouseMotionMsg{X: 2, Y: 0})
	m.render()
	if first, _ := m.chartDetail(); m.hovering || strings.Contains(first, "vendor/") {
		t.Fatalf("detail kept the hover after leaving the map: %q", first)
	}
	// A key moves the selection, so the detail line follows it even with
	// the pointer resting on another box.
	m.Update(tea.MouseMotionMsg{X: hx + 1, Y: top + hy})
	press(m, 'k', "k")
	if first, _ := m.chartDetail(); strings.Contains(first, "vendor/") {
		t.Fatalf("detail kept the hover after a key: %q", first)
	}

	press(m, '1', "1")
	if v := m.View(); v.MouseMode != tea.MouseModeNone {
		t.Fatal("other views should leave the mouse to the terminal")
	}
}
