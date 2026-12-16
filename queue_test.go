package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func runQueueCommand(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out, stderr bytes.Buffer
	err := run(t.Context(), append([]string{"queue"}, args...), &out, &stderr)
	return out.String(), err
}

func TestQueueAddRefusesProtectedAndKeepsParents(t *testing.T) {
	home, err := canonicalDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	modules := filepath.Join(home, "app", "node_modules")
	nested := filepath.Join(modules, "pkg")
	writeTestFile(t, filepath.Join(nested, "lib.js"), 20_000)
	writeTestFile(t, filepath.Join(home, ".ssh", "id_ed25519"), 10)

	out, err := runQueueCommand(t, "add", "--note", "rebuildable", nested, filepath.Join(home, ".ssh"))
	if err != nil || !strings.Contains(out, "Queued "+nested) || !strings.Contains(out, "Skipped "+filepath.Join(home, ".ssh")) {
		t.Fatalf("add: %v\n%s", err, out)
	}
	if out, err = runQueueCommand(t, "add", modules); err != nil {
		t.Fatalf("add parent: %v\n%s", err, out)
	}
	entries, err := loadQueue(historyDir(home))
	if err != nil || len(entries) != 1 || entries[0].Path != modules || entries[0].Action != "build" || entries[0].Size.Allocated == 0 {
		t.Fatalf("queue = %+v, %v; want only the measured parent", entries, err)
	}
	if out, err = runQueueCommand(t, "add", nested); err == nil || !strings.Contains(out, "Already queued: "+modules) {
		t.Fatalf("re-add inside a queued folder: %v\n%s", err, out)
	}
	if out, _ = runQueueCommand(t); !strings.Contains(out, "app/node_modules") || !strings.Contains(out, "1 item(s)") {
		t.Fatalf("list:\n%s", out)
	}
	if out, err = runQueueCommand(t, "remove", modules); err != nil || !strings.Contains(out, "Removed") {
		t.Fatalf("remove: %v\n%s", err, out)
	}
	if entries, _ := loadQueue(historyDir(home)); len(entries) != 0 {
		t.Fatalf("queue after remove = %+v", entries)
	}
	if _, err := os.Stat(nested); err != nil {
		t.Fatalf("queue commands touched the queued files: %v", err)
	}
}

func TestTUIQueueFollowsQueueFile(t *testing.T) {
	m, build := redesignFixture(t)
	entry := queueEntry{item: item{Path: build, Size: bytesUsed{Allocated: 600}, Action: "build"}, Note: "agent: rebuildable"}
	if err := saveQueue(m.history, []queueEntry{entry, {item: item{Path: filepath.Join(build, "missing")}}}); err != nil {
		t.Fatal(err)
	}
	m.Update(tuiTick{})
	if target, ok := m.marked[build]; !ok || target.note != "agent: rebuildable" || len(m.marked) != 1 {
		t.Fatalf("marked = %+v, want the queued build folder only", m.marked)
	}
	if entries, _ := loadQueue(m.history); len(entries) != 1 {
		t.Fatalf("missing path stayed in queue.json: %+v", entries)
	}
	press(m, '9', "9")
	if got := ansi.Strip(m.render()); !strings.Contains(got, "agent: rebuildable") {
		t.Errorf("Queue tab missing the queue note:\n%s", got)
	}
	press(m, 'x', "x")
	if entries, _ := loadQueue(m.history); len(m.marked) != 0 || len(entries) != 0 {
		t.Fatalf("unmark did not reach queue.json: marked=%v entries=%+v", m.marked, entries)
	}
}
