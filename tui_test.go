package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestTUIBrowseAndFilter(t *testing.T) {
	m := newTUI(context.Background(), "/example", "", t.TempDir())
	_, _ = m.Update(tuiLoaded{report: &scanReport{Root: "/example", Dirs: []item{
		{Path: "/example/dev", Size: bytesUsed{Allocated: 800, Private: 500}},
		{Path: "/example/docs", Size: bytesUsed{Allocated: 300, Private: 300}},
		{Path: "/example/dev/build", Size: bytesUsed{Allocated: 700, Private: 400}},
	}}})
	m.key(tea.KeyPressMsg{Code: '2', Text: "2"})
	if len(m.rows) != 2 || m.rows[0].name != "dev/" {
		t.Fatalf("browse rows %+v", m.rows)
	}
	m.key(tea.KeyPressMsg{Code: '/', Text: "/"})
	m.key(tea.KeyPressMsg{Code: 'd', Text: "docs"})
	m.key(tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.rows) != 1 || m.rows[0].name != "docs/" {
		t.Fatalf("filter rows %+v", m.rows)
	}
	m.key(tea.KeyPressMsg{Code: tea.KeyEscape})
	if len(m.rows) != 2 || !strings.Contains(m.render(), "Broomstick") {
		t.Fatal("escape did not clear the filter")
	}
}

func press(m *tuiModel, code rune, value string) tea.Cmd {
	_, cmd := m.Update(tea.KeyPressMsg{Code: code, Text: value})
	return cmd
}

func TestTUIIgnoresHorizontalArrows(t *testing.T) {
	root, folder := "/example", "/example/dev"
	m := newTUI(context.Background(), root, "", t.TempDir())
	m.Update(tuiLoaded{report: &scanReport{Root: root, Dirs: []item{{Path: folder}}}})
	m.direct[root], m.direct[folder] = nil, nil
	press(m, '2', "2")
	m.status = "1 marked"
	if cmd := press(m, tea.KeyRight, ""); cmd != nil || m.path != root || m.status != "1 marked" {
		t.Errorf("Right acted on Browse: path %q, status %q", m.path, m.status)
	}
	press(m, tea.KeyEnter, "")
	if m.path != folder {
		t.Fatalf("Enter opened %q, want %q", m.path, folder)
	}
	if cmd := press(m, tea.KeyLeft, ""); cmd != nil || m.path != folder {
		t.Errorf("Left acted on Browse: path %q", m.path)
	}
	press(m, tea.KeyBackspace, "")
	if m.path != root {
		t.Fatalf("Backspace opened %q, want %q", m.path, root)
	}
}

func TestTUITabOrderMatchesShortcuts(t *testing.T) {
	m := newTUI(context.Background(), "/example", "", t.TempDir())
	m.Update(tuiLoaded{report: &scanReport{Root: "/example"}})
	m.Update(tea.WindowSizeMsg{Width: 132, Height: 25})
	if got := ansi.Strip(strings.Split(m.render(), "\n")[1]); !strings.Contains(got,
		"1 Overview  2 Browse  3 Files  4 Cleanup  5 Growth  6 Charts  7 Disk  8 Agents  9 Queue (0)") {
		t.Fatalf("tab order: %q", got)
	}
	for i, tab := range []tuiTab{overviewTab, browseTab, filesTab, cleanupTab, growthTab, chartsTab, diskTab, agentsTab, markedTab} {
		key := rune('1' + i)
		press(m, key, string(key))
		if m.tab != tab {
			t.Fatalf("key %c opened %s, want %s", key, tuiTabs[m.tab], tuiTabs[tab])
		}
	}
	press(m, tea.KeyTab, "")
	if m.tab != overviewTab {
		t.Fatalf("Tab after Queue opened %s", tuiTabs[m.tab])
	}
	// Find is a mode of Browse: it takes the Browse slot, and Tab moves on to Files.
	press(m, 'f', "f")
	if got := ansi.Strip(strings.Split(m.render(), "\n")[1]); m.tab != findTab || !strings.Contains(got, "2 Find") {
		t.Fatalf("f opened %s with tabs %q", tuiTabs[m.tab], got)
	}
	press(m, tea.KeyEscape, "")
	press(m, tea.KeyTab, "")
	if m.tab != filesTab {
		t.Fatalf("Tab after Find opened %s", tuiTabs[m.tab])
	}
	// At 80 columns every label still fits; narrower terminals keep digits.
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if got := ansi.Strip(strings.Split(m.render(), "\n")[1]); !strings.Contains(got, "7 Disk") {
		t.Fatalf("80-column tabs: %q", got)
	}
	m.Update(tea.WindowSizeMsg{Width: 50, Height: 24})
	if got := ansi.Strip(strings.Split(m.render(), "\n")[1]); !strings.Contains(got, "3 Files") || strings.Contains(got, "Disk") {
		t.Fatalf("narrow tabs: %q", got)
	}
}

func TestTitleBarCapacity(t *testing.T) {
	m := newTUI(context.Background(), "/example", "", t.TempDir())
	m.report = &scanReport{
		Started: time.Now().Add(-15 * time.Minute),
		Space:   space{Available: 159_850_000_000, Total: 994_610_000_000},
	}
	for _, width := range []int{72, 80, 120} {
		m.width = width
		line := ansi.Strip(m.titleBar())
		if !strings.Contains(line, "159.85 GB free of 994.61 GB") || ansi.StringWidth(line) >= width ||
			(width < 110 && !strings.HasSuffix(line, "minutes ago")) {
			t.Errorf("title at %d columns: %q", width, line)
		}
	}
}

func TestTUIOverviewAndFind(t *testing.T) {
	m := newTUI(context.Background(), "/example", "", t.TempDir())
	archive := item{Path: "/example/downloads/Atlas archive.dmg", Category: "Disk images"}
	m.Update(tuiLoaded{report: &scanReport{
		Root: "/example", Space: space{Total: 1000, Available: 100}, Total: bytesUsed{Allocated: 800},
		Categories: map[string]bytesUsed{"Disk images": {Allocated: 600}, "Other": {Allocated: 200}},
		Dirs:       []item{{Path: "/example/downloads", Category: "Other"}},
		Files:      []item{archive}, LogicalFiles: []item{archive},
		Issues: map[string]int64{"permission": 7}, Problems: []problem{{"/example/locked", "permission", "operation not permitted"}},
	}})
	if got := m.render(); !strings.Contains(got, "100 B free of 1.00 kB") || !strings.Contains(got, "75%") ||
		!strings.Contains(got, "7 scan issues") {
		t.Fatalf("overview missing capacity, category share or coverage: %s", got)
	}
	press(m, tea.KeyEnter, "")
	if len(m.rows) != 1 || m.rows[0].item.Path != archive.Path {
		t.Fatalf("category matches: %+v", m.rows)
	}
	press(m, 'f', "f")
	m.Update(tea.PasteMsg{Content: "atlas downloads"})
	press(m, tea.KeyEnter, "")
	if len(m.rows) != 1 || m.rows[0].item.Path != archive.Path {
		t.Fatalf("find results: %+v", m.rows)
	}
	m.direct["/example/downloads"] = []item{{Path: "/example/downloads/another.txt"}, archive}
	press(m, tea.KeyEnter, "")
	if row, ok := m.selected(); !ok || m.path != "/example/downloads" || row.item.Path != archive.Path {
		t.Fatalf("find did not reveal file: %s %+v", m.path, row)
	}
	press(m, 'i', "i")
	if got := m.render(); !strings.Contains(got, "7 issues") || !strings.Contains(got, "1 sampled") ||
		!strings.Contains(got, "operation not permitted") {
		t.Fatalf("coverage inspector: %s", got)
	}
}

func TestTUIGrowthBaselinePicker(t *testing.T) {
	history := t.TempDir()
	now := time.Now().Truncate(time.Second)
	report := scanReport{Version: schemaVersion, Root: "/example", Home: "/home", VolumeID: "volume",
		Depth: 3, Started: now, Total: bytesUsed{Allocated: 500}}
	save := func(name string, age time.Duration, volume string, size int64) {
		t.Helper()
		old := report
		old.Started, old.VolumeID, old.Total.Allocated = now.Add(-age), volume, size
		if err := saveScan(filepath.Join(history, name), &old); err != nil {
			t.Fatal(err)
		}
	}
	save("newest.json.gz", time.Hour, "volume", 400)
	save("older.json", 2*time.Hour, "volume", 100)
	save("different-volume.json", time.Minute, "different", 400)
	save("future.json", -time.Hour, "volume", 700)
	if err := os.WriteFile(filepath.Join(history, "corrupt.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	m := newTUI(context.Background(), report.Root, "", history)
	m.Update(tuiLoaded{report: &report})
	load := press(m, '5', "5")
	m.Update(load())
	if m.delta == nil || m.delta.Allocated.Change != 100 {
		t.Fatalf("default comparison: %+v", m.delta)
	}
	press(m, 'b', "b")
	press(m, tea.KeyDown, "")
	selectBaseline := press(m, tea.KeyEnter, "")
	if selectBaseline == nil {
		t.Fatal("picker did not schedule comparison")
	}
	m.Update(selectBaseline())
	if m.delta == nil || m.delta.Allocated.Change != 400 {
		t.Fatalf("selected comparison: %+v", m.delta)
	}
	press(m, 'b', "b")
	press(m, tea.KeyEscape, "")
	if m.delta.Allocated.Change != 400 || strings.Contains(m.render(), "Choose a baseline") {
		t.Fatal("cancelling the picker changed the active comparison")
	}
}

func TestTUICompactNavigation(t *testing.T) {
	m := newTUI(context.Background(), "/example", "", t.TempDir())
	m.Update(tuiLoaded{report: &scanReport{Root: "/example", Dirs: []item{
		{Path: "/example/資料の長い名前フォルダの長い名前", Size: bytesUsed{Allocated: 800}},
	}}})
	m.Update(tea.WindowSizeMsg{Width: 42, Height: 11})
	press(m, '2', "2")
	press(m, '?', "?")
	if got := m.render(); !strings.Contains(got, "Keyboard shortcuts") {
		t.Fatalf("help screen: %s", got)
	}
	press(m, tea.KeyEscape, "")
	got := m.render()
	if !strings.Contains(got, "フォルダ") {
		t.Fatalf("compact browse hid the folder name: %s", got)
	}
	rows := strings.Split(got, "\n")
	if len(rows) > m.height {
		t.Fatalf("compact screen used %d rows", len(rows))
	}
	for _, row := range rows {
		if ansi.StringWidth(row) >= m.width {
			t.Fatalf("compact screen overflow: %q", row)
		}
	}
	press(m, '1', "1")
	if got := strings.Split(m.render(), "\n"); len(got) > m.height {
		t.Fatalf("compact overview used %d rows", len(got))
	}
}

func TestPartialRowExplainsReadFailure(t *testing.T) {
	m := newTUI(context.Background(), "/example", "", t.TempDir())
	_, _ = m.Update(tuiLoaded{report: &scanReport{Root: "/example", Dirs: []item{{
		Path: "/example/Library", Incomplete: true,
	}}, Problems: []problem{{
		Path: "/example/Library/TextEdit/Data", Kind: "read", Error: "interrupted system call",
	}}}})
	press(m, '2', "2")
	render := m.render()
	if !strings.Contains(render, "TextEdit/Data") || !strings.Contains(render, "interrupted system call") {
		t.Fatalf("missing selected path's cause: %s", render)
	}
}

func TestTUIMarkIndicatorsAndPendingCount(t *testing.T) {
	home, err := canonicalDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(home, "bundle")
	child := filepath.Join(folder, "archive")
	keep := filepath.Join(home, "keep")
	writeTestFile(t, child, 1)
	writeTestFile(t, keep, 1)
	m := newTUI(context.Background(), home, "", t.TempDir())
	m.Update(tuiLoaded{report: &scanReport{Root: home, Home: home,
		Dirs: []item{{Path: folder}}, Files: []item{{Path: child}, {Path: keep}},
	}})
	m.Update(tea.WindowSizeMsg{Width: 132, Height: 25})

	press(m, '2', "2")
	finishTUICommand(m, press(m, tea.KeySpace, " "))
	if got := ansi.Strip(m.render()); !strings.Contains(got, "[x] bundle/") ||
		!strings.Contains(strings.Split(got, "\n")[1], "9 Queue (1") {
		t.Errorf("marked folder or tab count missing:\n%s", got)
	}

	m.Update(tea.WindowSizeMsg{Width: 42, Height: 11})
	press(m, '3', "3")
	if got := ansi.Strip(m.render()); !strings.Contains(got, "[~] ~/bundle/archive") ||
		!strings.Contains(got, "[ ] ~/keep") || !strings.Contains(got, "9(1)") {
		t.Errorf("compact Files lost mark states or the count:\n%s", got)
	}
	if cmd := press(m, tea.KeySpace, ""); cmd != nil || !strings.Contains(m.status, "~/bundle") {
		t.Errorf("attempt to unmark a covered file did not name its marked folder: %q", m.status)
	}

	press(m, '9', "9")
	if got := ansi.Strip(strings.Split(m.render(), "\n")[1]); !strings.Contains(got, "9 Queue (1") {
		t.Errorf("compact Pending Deletion tab hid the count: %q", got)
	}
	press(m, 'x', "x")
	if got := ansi.Strip(strings.Split(m.render(), "\n")[1]); !strings.Contains(got, "9 Queue (0)") {
		t.Errorf("tab count did not update after unmarking: %q", got)
	}
	press(m, '3', "3")
	if got := ansi.Strip(m.render()); !strings.Contains(got, "[ ] ~/bundle/archive") {
		t.Errorf("unmarking the parent left its child marked:\n%s", got)
	}
}

func TestTUIMarksAcrossFilteredViews(t *testing.T) {
	home, err := canonicalDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(home, "bundle")
	files := []item{{Path: filepath.Join(folder, "archive-inner")}, {Path: filepath.Join(home, "keep")}}
	for _, name := range []string{"archive-a", "archive-b", "archive-c", "archive-d", "archive-e"} {
		files = append(files, item{Path: filepath.Join(home, name)})
	}
	files = append(files, item{Path: filepath.Join(home, "archive-partial"), Incomplete: true})
	for _, file := range files {
		writeTestFile(t, file.Path, 1)
	}
	report := &scanReport{Root: home, Home: home, Dirs: []item{{Path: folder}}, Files: files}
	m := newTUI(context.Background(), home, "", t.TempDir())
	m.Update(tuiLoaded{report: report})
	m.Update(tea.WindowSizeMsg{Width: 42, Height: 11})
	press(m, '3', "3")
	press(m, '/', "/")
	m.Update(tea.PasteMsg{Content: "archive"})
	press(m, tea.KeyEnter, "")
	finishTUICommand(m, press(m, 'a', "a"))
	if !strings.Contains(m.render(), "1 skipped") {
		t.Fatal("bulk mark did not report the partial row")
	}
	press(m, '2', "2")
	finishTUICommand(m, press(m, tea.KeySpace, " "))
	m.Update(tuiLoaded{report: report})
	press(m, '9', "9")
	if len(m.rows) != 6 {
		t.Fatalf("marked rows: %+v", m.rows)
	}
	for _, row := range m.rows {
		if row.item.Path == files[0].Path || row.item.Path == files[1].Path || row.item.Incomplete {
			t.Fatalf("unexpected mark: %+v", row)
		}
	}
	press(m, 'x', "x")
	if len(m.rows) != 5 {
		t.Fatalf("unmark left %d rows", len(m.rows))
	}
}

func TestTUIVMStorageCanBeRemovedWhenExplicitlySelected(t *testing.T) {
	home, err := canonicalDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	disk := filepath.Join(home, "Library", "Group Containers", "HUAQ24HBR6.dev.orbstack", "data", "data.img.raw")
	ordinary := filepath.Join(home, "ordinary")
	writeTestFile(t, disk, 1)
	writeTestFile(t, ordinary, 1)
	m := newTUI(context.Background(), home, "", t.TempDir())
	m.Update(tuiLoaded{report: &scanReport{Root: home, Home: home, Files: []item{
		{Path: disk, Action: "vm-storage"}, {Path: ordinary},
	}}})
	m.Update(tea.WindowSizeMsg{Width: 220, Height: 25})
	press(m, '3', "3")
	finishTUICommand(m, press(m, 'a', "a"))
	if _, ok := m.marked[ordinary]; !ok || len(m.marked) != 1 {
		t.Fatalf("bulk marking should queue only the ordinary file: %+v", m.marked)
	}

	if cmd := press(m, 't', "t"); cmd != nil || m.pendingRemoval != nil {
		t.Error("the old Trash shortcut started a removal")
		press(m, tea.KeyEscape, "")
	}
	finishTUICommand(m, press(m, 'd', "d"))
	if _, marked := m.marked[disk]; m.tab != markedTab || !marked || len(m.marked) != 2 || m.pendingRemoval != nil {
		t.Fatalf("d should queue the disk and open Pending Deletion: tab %s, marks %+v", tuiTabs[m.tab], m.marked)
	}
	press(m, 'd', "d")
	if got := m.render(); !strings.Contains(got, "Permanently delete") ||
		!strings.Contains(got, disk) || !strings.Contains(got, "VM or container data") {
		t.Errorf("explicit deletion did not preview the disk and its warning:\n%s", got)
	}
	if press(m, tea.KeyEnter, "") != nil {
		t.Fatal("deletion started without the confirmation phrase")
	}
	press(m, tea.KeyEscape, "")

	press(m, 'x', "x")
	press(m, '3', "3")
	finishTUICommand(m, press(m, 'p', "p"))
	finishTUICommand(m, press(m, 'a', "a"))
	if _, ok := m.marked[disk]; ok {
		t.Fatal("bulk marking in Browse queued VM storage")
	}
	finishTUICommand(m, press(m, tea.KeySpace, " "))
	if _, ok := m.marked[disk]; !ok {
		t.Fatal("Space did not queue the selected VM disk")
	}

	press(m, '9', "9")
	m.Update(tea.WindowSizeMsg{Width: 42, Height: 11})
	press(m, 'd', "d")
	if got := m.render(); !strings.Contains(got, "2 marked items") || !strings.Contains(got, "VM or container data") {
		t.Errorf("compact deletion preview lost the VM warning:\n%s", got)
	}
	for _, r := range "delete" {
		press(m, r, string(r))
	}
	batch := press(m, tea.KeyEnter, "")
	if batch == nil {
		t.Fatal("confirmation did not start VM storage deletion")
	}
	finishTUICommand(m, batch)
	if _, err := os.Stat(disk); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("confirmed fixture disk still exists: %v", err)
	}
}

func TestTUIBulkDeleteKeepsFailedMarks(t *testing.T) {
	home, err := canonicalDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(home, "remove-a")
	changed := filepath.Join(home, "remove-b")
	last := filepath.Join(home, "remove-c")
	keep := filepath.Join(home, "keep")
	for _, path := range []string{first, changed, last, keep} {
		writeTestFile(t, path, 1)
	}
	m := newTUI(context.Background(), home, "", t.TempDir())
	size := bytesUsed{Allocated: 100, Private: 100}
	report := &scanReport{
		Root: home, Home: home, Depth: 2,
		Total:      bytesUsed{Allocated: 1000, Private: 1000},
		Categories: map[string]bytesUsed{"Home": {Allocated: 1000, Private: 1000}},
		Dirs:       []item{{Path: home, Size: bytesUsed{Allocated: 1000, Private: 1000}}},
		Files: []item{
			{Path: first, Size: size, Category: "Home"}, {Path: changed, Size: size, Category: "Home"},
			{Path: last, Size: size, Category: "Home"}, {Path: keep, Size: size, Category: "Home"},
		},
	}
	m.Update(tuiLoaded{report: report})
	m.Update(tea.WindowSizeMsg{Width: 132, Height: 25})
	press(m, '3', "3")
	finishTUICommand(m, press(m, 'a', "a"))
	press(m, '9', "9")
	press(m, '/', "/")
	m.Update(tea.PasteMsg{Content: "~/REMOVE-"})
	press(m, tea.KeyEnter, "")
	if got := ansi.Strip(m.render()); !strings.Contains(got, "9 Queue (4") ||
		!strings.Contains(got, "3 of 4 marked") || strings.Contains(got, "~/keep") {
		t.Errorf("pending filter did not narrow the list while preserving the total:\n%s", got)
	}
	press(m, 'd', "d")
	if got := m.render(); !strings.Contains(got, "Permanently delete 3 marked items") ||
		!strings.Contains(got, last) || strings.Contains(got, keep) {
		t.Errorf("deletion should preview only the matching items:\n%s", got)
	}
	if _, err := os.Stat(first); err != nil {
		t.Fatalf("preview changed the filesystem: %v", err)
	}
	if press(m, tea.KeyEnter, "") != nil {
		t.Fatal("deletion started without the confirmation phrase")
	}
	if err := os.Rename(changed, changed+"-original"); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, changed, 1)
	for _, r := range "delete" {
		press(m, r, string(r))
	}
	batch := press(m, tea.KeyEnter, "")
	if batch == nil {
		t.Fatal("confirmation did not start the batch")
	}
	if got := ansi.Strip(m.render()); !strings.Contains(got, "Deleting 1 of 3") ||
		!strings.Contains(got, "0 of 3 · 0 B of 300 B freed") || !strings.Contains(got, "Now       ~/remove-a") || len(m.rows) != 0 {
		t.Errorf("running deletion should collapse its rows into one progress block:\n%s", got)
	}
	// Clearing the filter shows the rows still waiting; the ones being
	// deleted stay collapsed.
	press(m, tea.KeyEscape, "")
	if len(m.rows) != 1 || m.rows[0].item.Path != keep {
		t.Errorf("the Queue list should hold only the waiting item while deleting: %+v", m.rows)
	}
	press(m, '/', "/")
	m.Update(tea.PasteMsg{Content: "~/REMOVE-"})
	press(m, tea.KeyEnter, "")
	if press(m, 'd', "d") != nil || m.pendingRemoval != nil {
		t.Error("a second deletion started while deleting")
	}
	_, refresh := m.Update(batch())
	for _, path := range []string{first, last} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s still present: %v", path, err)
		}
	}
	for _, path := range []string{changed, changed + "-original", keep} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	if len(m.rows) != 1 || m.rows[0].item.Path != changed || !strings.Contains(m.rows[0].note, "changed") {
		t.Fatalf("failed item and its reason were not kept: %+v", m.rows)
	}
	if got := ansi.Strip(strings.Split(m.render(), "\n")[1]); !strings.Contains(got, "9 Queue (2") {
		t.Fatalf("Pending Deletion should count the failed and filtered-out marks: %q", got)
	}
	if refresh != nil || m.loading != "" {
		t.Fatalf("removal started a rescan: loading %q", m.loading)
	}
	if m.report.Total.Allocated != 800 || m.report.Categories["Home"].Private != 800 ||
		m.report.Dirs[0].Size.Allocated != 800 || m.index[filepath.Dir(home)][0].Size.Allocated != 800 {
		t.Fatalf("removed sizes were not subtracted: total %+v, dirs %+v", m.report.Total, m.report.Dirs)
	}
	if report.Total.Allocated != 1000 || report.Dirs[0].Size.Allocated != 1000 {
		t.Fatal("subtracting removed sizes changed the previous report")
	}
	if m.tab != markedTab || len(m.rows) != 1 || m.rows[0].item.Path != changed ||
		!strings.Contains(m.status, "Deleted 2 · 200 B · 1 failed") {
		t.Fatalf("removal lost the failed mark or status: %q, %+v", m.status, m.rows)
	}
	press(m, tea.KeyEscape, "")
	if _, ok := m.marked[keep]; !ok || len(m.rows) != 2 {
		t.Fatalf("clearing the filter should reveal the remaining queued item: %+v", m.rows)
	}
}

func TestTUIDeleteWhileScanning(t *testing.T) {
	home, err := canonicalDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, b := filepath.Join(home, "a"), filepath.Join(home, "b")
	writeTestFile(t, a, 1)
	writeTestFile(t, b, 1)
	size := bytesUsed{Allocated: 100, Private: 100}
	load := func(total int64, files ...item) tuiLoaded {
		return tuiLoaded{report: &scanReport{Root: home, Home: home,
			Total: bytesUsed{Allocated: total, Private: total}, Files: files}}
	}
	m := newTUI(context.Background(), home, "", t.TempDir())
	m.Update(load(1000, item{Path: a, Size: size}, item{Path: b, Size: size}))
	m.Update(tea.WindowSizeMsg{Width: 132, Height: 25})
	press(m, '3', "3")
	finishTUICommand(m, press(m, 'a', "a"))
	press(m, '9', "9")
	m.scanning = true

	press(m, 'D', "D")
	for _, r := range "delete" {
		press(m, r, string(r))
	}
	batch := press(m, tea.KeyEnter, "")
	if batch == nil {
		t.Fatalf("deletion did not start during a scan: %q", m.status)
	}
	if got := ansi.Strip(m.render()); !strings.Contains(got, "Deleting 2 queued items") ||
		!strings.Contains(got, "Nothing else is queued") {
		t.Errorf("a deletion of the whole Queue should leave only its progress block:\n%s", got)
	}
	m.Update(batch())
	if _, err := os.Stat(a); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a still present: %v", err)
	}
	// The loaded report predates the deletion, so both sizes come off.
	if m.report.Total.Allocated != 800 || len(m.marked) != 0 {
		t.Fatalf("total %d, %d marked", m.report.Total.Allocated, len(m.marked))
	}

	// The scan listed a, so it counted it; b may or may not have been counted.
	m.Update(load(900, item{Path: a, Size: size}))
	if m.report.Total.Allocated != 800 || coveringPath(m.removed, a) == "" || coveringPath(m.removed, b) == "" {
		t.Fatalf("scan that overlapped the deletion: total %d, removed %v", m.report.Total.Allocated, m.removed)
	}
	if !strings.Contains(m.status, "r rescans") || len(m.removedDuringScan) != 0 {
		t.Fatalf("status %q, pending %d", m.status, len(m.removedDuringScan))
	}
	press(m, '3', "3")
	if strings.Contains(ansi.Strip(m.render()), "~/a") {
		t.Fatal("deleted file came back with the scan")
	}
}

func finishTUICommand(m *tuiModel, cmd tea.Cmd) {
	if cmd != nil {
		m.Update(cmd())
	}
}

func TestTUIFindTree(t *testing.T) {
	m := newTUI(context.Background(), "/example", "", t.TempDir())
	big := item{Path: "/example/tmp/a/big.bin", Category: "Caches", Size: bytesUsed{Allocated: 100, Private: 100}}
	m.Update(tuiLoaded{report: &scanReport{Root: "/example",
		Categories: map[string]bytesUsed{"Caches": {Allocated: 1200}},
		Dirs: []item{
			{Path: "/example/tmp", Category: "Caches", Size: bytesUsed{Allocated: 1000, Private: 1000}},
			{Path: "/example/tmp/a", Category: "Caches", Size: bytesUsed{Allocated: 600, Private: 600}},
			{Path: "/example/tmp/a/b", Category: "Caches", Size: bytesUsed{Allocated: 500, Private: 500}},
			{Path: "/example/tmp/c", Category: "Caches", Size: bytesUsed{Allocated: 300, Private: 300}},
			{Path: "/example/var", Category: "Caches", Size: bytesUsed{Allocated: 200, Private: 200}},
		},
		Files: []item{big}, LogicalFiles: []item{big},
	}})
	m.Update(tea.WindowSizeMsg{Width: 90, Height: 25})
	names := func() []string {
		var out []string
		for _, row := range m.rows {
			out = append(out, strings.Repeat(" ", row.depth)+row.name)
		}
		return out
	}
	want := func(step string, expected ...string) {
		t.Helper()
		if got := names(); strings.Join(got, "|") != strings.Join(expected, "|") {
			t.Fatalf("%s: rows %q, want %q", step, got, expected)
		}
	}
	// Overview Enter opens the category in Find, collapsed to top-level results.
	press(m, tea.KeyEnter, "")
	want("collapsed", "/example/tmp/", "/example/var/")
	if got := m.render(); !strings.Contains(got, "▸ /example/tmp/") || !strings.Contains(got, "6 items") {
		t.Fatalf("collapsed render missing marker or full count:\n%s", got)
	}
	press(m, tea.KeyEnter, "")
	want("expanded tmp", "/example/tmp/", " a/", " c/", "/example/var/")
	press(m, 'j', "j")
	press(m, tea.KeyEnter, "")
	want("expanded a", "/example/tmp/", " a/", "  b/", "  big.bin", " c/", "/example/var/")
	if row, _ := m.selected(); row.item.Path != "/example/tmp/a" {
		t.Fatalf("toggle moved the cursor to %s", row.item.Path)
	}
	// Backspace selects the parent row.
	press(m, 'j', "j")
	press(m, tea.KeyBackspace, "")
	if row, _ := m.selected(); row.item.Path != "/example/tmp/a" {
		t.Fatalf("backspace selected %s", row.item.Path)
	}
	// Narrow terminals keep every line inside the width.
	m.Update(tea.WindowSizeMsg{Width: 42, Height: 14})
	for _, line := range strings.Split(m.render(), "\n") {
		if w := ansi.StringWidth(line); w > 42 {
			t.Fatalf("line is %d cells wide: %q", w, ansi.Strip(line))
		}
	}
	m.Update(tea.WindowSizeMsg{Width: 90, Height: 25})
	press(m, 'g', "g")
	press(m, tea.KeyEnter, "")
	want("collapsed tmp", "/example/tmp/", "/example/var/")
	// A result whose folders do not match is a top-level row with its full path.
	press(m, '/', "/")
	m.Update(tea.PasteMsg{Content: "/a/b"})
	want("filtered", "/example/tmp/a/b/", "/example/tmp/a/big.bin")
	// Opening Find again starts collapsed.
	press(m, tea.KeyEscape, "")
	press(m, tea.KeyEscape, "")
	press(m, '1', "1")
	press(m, tea.KeyEnter, "")
	want("reopened", "/example/tmp/", "/example/var/")
	// A result without nested results still opens in Browse.
	m.direct["/example/var"] = nil
	press(m, 'j', "j")
	press(m, tea.KeyEnter, "")
	if m.tab != browseTab || m.path != "/example/var" {
		t.Fatalf("enter on a leaf opened %s %s", tuiTabs[m.tab], m.path)
	}
}

func TestHistoryDirMovesScansFromOldName(t *testing.T) {
	home := t.TempDir()
	old := filepath.Join(home, "Library", "Application Support", "disk-audit")
	if err := os.MkdirAll(old, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "scan.json.gz"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	dir := historyDir(home)
	if filepath.Base(dir) != "broomstick" {
		t.Fatalf("history dir %s", dir)
	}
	if _, err := os.Stat(filepath.Join(dir, "scan.json.gz")); err != nil {
		t.Fatalf("old scan not moved: %v", err)
	}
	// A second call leaves the folder alone.
	if again := historyDir(home); again != dir {
		t.Fatalf("second call returned %s", again)
	}
}

func TestTUIRescansSavedReportUnlessNoScan(t *testing.T) {
	history := t.TempDir()
	report := scanReport{Version: schemaVersion, Root: "/example", VolumeID: "volume", Started: time.Now()}
	if err := saveScan(filepath.Join(history, "scan.json.gz"), &report); err != nil {
		t.Fatal(err)
	}
	for _, noScan := range []bool{false, true} {
		m := newTUI(context.Background(), report.Root, "", history)
		m.noScan = noScan
		msg, ok := m.openReport().(tuiLoaded)
		if !ok || msg.report == nil || msg.thenScan == noScan {
			t.Fatalf("noScan %v: openReport returned %#v", noScan, msg)
		}
		m.Update(msg)
		if m.report == nil || m.scanning == noScan {
			t.Errorf("noScan %v: report loaded %v, scanning %v", noScan, m.report != nil, m.scanning)
		}
	}
}

func TestTUIQueueSelectsRowsToDeleteOrUnqueue(t *testing.T) {
	home, err := canonicalDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var files []item
	for i, name := range []string{"a", "b", "c", "d"} {
		path := filepath.Join(home, name)
		writeTestFile(t, path, 1)
		files = append(files, item{Path: path, Size: bytesUsed{Allocated: int64(400 - i*100), Private: 1}})
	}
	m := newTUI(context.Background(), home, "", t.TempDir())
	m.Update(tuiLoaded{report: &scanReport{Root: home, Home: home, Files: files}})
	m.Update(tea.WindowSizeMsg{Width: 132, Height: 25})
	press(m, '3', "3")
	finishTUICommand(m, press(m, 'a', "a"))
	press(m, '9', "9")

	// Space selects and moves down; rows are largest first: a, b, c, d.
	press(m, tea.KeySpace, " ")
	press(m, tea.KeySpace, " ")
	if got := ansi.Strip(m.render()); !strings.Contains(got, "[x]  ~/a") || !strings.Contains(got, "[ ]  ~/c") ||
		!strings.Contains(got, "2 selected, 700 B") {
		t.Fatalf("selection not shown:\n%s", got)
	}
	press(m, 'd', "d")
	if got := m.render(); !strings.Contains(got, "Permanently delete 2 selected items") || strings.Contains(got, files[2].Path) {
		t.Fatalf("d should preview only the selected rows:\n%s", got)
	}
	press(m, tea.KeyEscape, "")
	press(m, 'D', "D")
	if got := m.render(); !strings.Contains(got, "Permanently delete 4 marked items") {
		t.Fatalf("D should preview every row:\n%s", got)
	}
	press(m, tea.KeyEscape, "")

	// x takes the selected rows out of the Queue without deleting them.
	press(m, 'x', "x")
	if len(m.marked) != 2 || len(m.picked) != 0 {
		t.Fatalf("x should unqueue the 2 selected rows: %d marked, %d picked", len(m.marked), len(m.picked))
	}
	if _, err := os.Stat(files[0].Path); err != nil {
		t.Fatal(err)
	}
	// a selects all, a again clears.
	press(m, 'a', "a")
	if m.pickedCount() != 2 {
		t.Fatalf("a selected %d of 2", m.pickedCount())
	}
	press(m, 'a', "a")
	if m.pickedCount() != 0 {
		t.Fatal("a did not clear the selection")
	}
}

// runCmd runs cmd and every command a batch holds, feeding results to m.
func runCmd(m *tuiModel, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			runCmd(m, c)
		}
	case nil:
	default:
		_, next := m.Update(msg)
		if _, ok := msg.(tuiReportSaved); !ok {
			return
		}
		runCmd(m, next)
	}
}

func TestTUIDeletionUpdatesSavedScan(t *testing.T) {
	home, err := canonicalDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gone, keep := filepath.Join(home, "gone"), filepath.Join(home, "keep")
	writeTestFile(t, gone, 1)
	writeTestFile(t, keep, 1)
	size := bytesUsed{Allocated: 100, Private: 100}
	history := t.TempDir()
	saved := filepath.Join(history, "scan.json.gz")
	if err := saveScan(saved, &scanReport{Version: schemaVersion, Root: home, Home: home, VolumeID: "volume", Started: time.Now(),
		Space: space{Total: 1 << 40, Available: 1}, Total: bytesUsed{Allocated: 1000},
		Categories: map[string]bytesUsed{"Home": {Allocated: 1000}},
		Files:      []item{{Path: gone, Size: size, Category: "Home"}, {Path: keep, Size: size, Category: "Home"}},
		Candidates: []item{{Path: gone, Size: size, Category: "Home"}},
	}); err != nil {
		t.Fatal(err)
	}
	m := newTUI(context.Background(), home, "", history)
	m.noScan = true
	m.Update(m.openReport())
	m.Update(tea.WindowSizeMsg{Width: 132, Height: 25})
	m.diagnostics = &doctorReport{}
	m.marked = map[string]tuiRemovalTarget{}
	target, err := removalTarget(item{Path: gone, Size: size, Category: "Home"}, home, true)
	if err != nil {
		t.Fatal(err)
	}
	m.marked[gone] = target
	press(m, '9', "9")
	press(m, 'D', "D")
	for _, r := range "delete" {
		press(m, r, string(r))
	}
	batch := press(m, tea.KeyEnter, "")
	if batch == nil {
		t.Fatalf("deletion did not start: loading %q, status %q, rows %d, pending %v", m.loading, m.status, len(m.rows), m.pendingRemoval != nil)
	}
	_, after := m.Update(batch())
	if m.report.Space.Available <= 1 || m.diagnostics != nil {
		t.Fatalf("free space %d, diagnostics kept %v", m.report.Space.Available, m.diagnostics != nil)
	}
	runCmd(m, after)
	if m.statusKind == statusBad {
		t.Fatalf("status %q", m.status)
	}
	// Deleting a recreated copy of the same path takes nothing more off.
	m.hideRemoved([]tuiRemovalTarget{target}, false, nil)
	if m.report.Total.Allocated != 900 {
		t.Fatalf("a second deletion of %s subtracted again: total %d", gone, m.report.Total.Allocated)
	}
	path, report := latestScan(history, home)
	if path != saved || report == nil {
		t.Fatalf("saved scan %q not found", path)
	}
	if report.Total.Allocated != 900 || report.Categories["Home"].Allocated != 900 ||
		report.Space.Available != m.report.Space.Available || len(report.Files) != 1 ||
		report.Files[0].Path != keep || len(report.Candidates) != 0 {
		t.Fatalf("saved scan still has the deletion: total %d, space %d, files %+v, candidates %+v",
			report.Total.Allocated, report.Space.Available, report.Files, report.Candidates)
	}
}

func TestDeleteCommandUpdatesSavedScan(t *testing.T) {
	home, err := canonicalDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, "cache")
	writeTestFile(t, filepath.Join(dir, "blob"), 1)
	history := t.TempDir()
	saved := filepath.Join(history, "scan.json.gz")
	size := bytesUsed{Allocated: 300}
	if err := saveScan(saved, &scanReport{Version: schemaVersion, Root: home, Home: home, VolumeID: "volume",
		Total: bytesUsed{Allocated: 1000}, Dirs: []item{{Path: home, Size: bytesUsed{Allocated: 1000}}, {Path: dir, Size: size}},
		Files: []item{{Path: filepath.Join(dir, "blob"), Size: size}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := forgetInSavedScan(history, dir); err != nil {
		t.Fatal(err)
	}
	report, err := loadScan(saved)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total.Allocated != 700 || len(report.Dirs) != 1 || report.Dirs[0].Size.Allocated != 700 ||
		len(report.Files) != 0 || report.Space.Available == 0 {
		t.Fatalf("saved scan: total %d, dirs %+v, files %+v, space %d",
			report.Total.Allocated, report.Dirs, report.Files, report.Space.Available)
	}
}
