package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func writeTestFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestScanAccounting(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, ".hidden", "data")
	writeTestFile(t, file, 51000)
	if err := os.Link(file, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "outside")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".", filepath.Join(root, "cycle")); err != nil {
		t.Fatal(err)
	}
	sparse := filepath.Join(root, "sparse")
	writeTestFile(t, sparse, 0)
	if err := os.Truncate(sparse, 1<<30); err != nil {
		t.Fatal(err)
	}

	opts := scanOptions{Root: root, Home: root, Depth: 2, Top: 5, MinBytes: 1}
	report, err := scan(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("/usr/bin/du", "-skx", root).Output()
	if err != nil {
		t.Fatal(err)
	}
	kib, err := strconv.ParseInt(strings.Fields(string(out))[0], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total.Allocated != kib*1024 || report.Total.Logical < 1<<30 || report.HardLinks != 1 || report.Symlinks != 2 {
		t.Fatalf("report total %+v, hard links %d, symlinks %d, du %d KiB", report.Total, report.HardLinks, report.Symlinks, kib)
	}
	if report.BulkEntries == 0 || report.FallbackEntries != 0 || len(report.Problems) > 0 {
		t.Fatalf("bulk %d, fallback %d, problems %+v", report.BulkEntries, report.FallbackEntries, report.Problems)
	}
	if len(report.Files) != 1 || report.Files[0].Size.Allocated != kib*1024 {
		t.Fatalf("allocated ranking %+v", report.Files)
	}
	if report.LogicalFiles[0].Path != filepath.Join(report.Root, "sparse") {
		t.Fatalf("logical ranking %+v", report.LogicalFiles)
	}
	var categorized bytesUsed
	for _, value := range report.Categories {
		categorized.add(value)
	}
	if categorized != report.Total {
		t.Fatalf("categories sum to %+v, total is %+v", categorized, report.Total)
	}
}

func TestScanCandidatesAndCoverage(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, "Library", "Caches", "example")
	build := filepath.Join(root, "workspace", "project", "node_modules")
	tree := filepath.Join(root, "workspace", "tree")
	cargo := filepath.Join(root, "workspace", "project", "custom-target")
	for _, dir := range []string{cache, build, tree, cargo} {
		writeTestFile(t, filepath.Join(dir, "contents"), 4096)
	}
	writeTestFile(t, filepath.Join(cargo, ".rustc_info.json"), 10)
	if err := os.WriteFile(filepath.Join(cargo, "CACHEDIR.TAG"), []byte("Signature: 8a477f597d28d172789f06886806bc55\n"), 0600); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(tree, ".git"), 0)
	if err := os.WriteFile(filepath.Join(tree, ".git"), []byte("gitdir: ../../main/.git/worktrees/tree\n"), 0600); err != nil {
		t.Fatal(err)
	}
	blocked := filepath.Join(root, "blocked")
	writeTestFile(t, filepath.Join(blocked, "contents"), 4096)
	if err := os.Chmod(blocked, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(blocked, 0700) })

	report, err := scan(context.Background(), scanOptions{Root: root, Home: root, Depth: 3, Top: 5, MinBytes: 1})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"app-cache": false, "build": false, "worktree": false, "cargo-build": false}
	for _, entry := range report.Candidates {
		if _, ok := want[entry.Action]; ok {
			want[entry.Action] = true
		}
	}
	for action, got := range want {
		if !got {
			t.Errorf("missing %s candidate: %+v", action, report.Candidates)
		}
	}
	if os.Geteuid() != 0 && report.Issues["permission"] != 1 {
		t.Fatalf("permission coverage %+v", report.Issues)
	}
	if report.Categories["Git worktrees"].Allocated == 0 {
		t.Fatal("linked checkout was not classified")
	}
}

func TestCompareAndPlan(t *testing.T) {
	before := &scanReport{Version: 1, Root: "/test", VolumeID: "disk", Home: "/test", Depth: 2,
		Dirs: []item{{Path: "/test/alpha", Size: bytesUsed{Allocated: 10}}}}
	after := &scanReport{Version: 1, Root: "/test", VolumeID: "disk", Home: "/test", Depth: 2,
		Dirs: []item{{Path: "/test/alpha", Size: bytesUsed{Allocated: 2}}, {Path: "/test/beta", Size: bytesUsed{Allocated: 7}}}}
	delta, err := compareScans(before, after)
	if err != nil || len(delta.Dirs) != 2 || delta.Dirs[0].Change != -8 || delta.Dirs[1].Change != 7 {
		t.Fatalf("delta %+v, error %v", delta, err)
	}
	after.Issues = map[string]int64{"permission": 1}
	delta, err = compareScans(before, after)
	if err != nil || !delta.Partial || len(delta.Dirs) != 1 {
		t.Fatalf("partial delta %+v, error %v", delta, err)
	}
	now := time.Now()
	after.Candidates = []item{
		{Path: "/test/cache", Action: "cache", Modified: now.Unix(), Size: bytesUsed{Allocated: 4 << 20}},
		{Path: "/test/cache/old", Action: "cache", Modified: now.AddDate(0, 0, -8).Unix(), Size: bytesUsed{Allocated: 2 << 20}},
		{Path: "/test/cache/old/nested", Action: "cache", Modified: now.AddDate(0, 0, -8).Unix(), Size: bytesUsed{Allocated: 1 << 20}},
	}
	plan := planItems(after, 7, 10, now, "", "allocated")
	if len(plan) != 1 || plan[0].Path != "/test/cache/old" {
		t.Fatalf("plan %+v", plan)
	}
}

func TestOpenUnlinked(t *testing.T) {
	output := "p10\x00\nftxt\x00tREG\x00D0xa\x00i71\x00k0\x00s1000\x00nfoo\nbar\x00\np11\x00\nf9\x00tREG\x00D0xa\x00i71\x00k0\x00s1000\x00nfoo\x00\nf8\x00tREG\x00D0xa\x00i73\x00k1\x00s9000\x00\nf7\x00tREG\x00D0xb\x00i71\x00k0\x00s2000\x00nother\x00\n"
	report := parseUnlinked([]byte(output))
	if report.Count != 2 || report.LogicalBytes != 3000 || report.Largest[0].Path != "other" {
		t.Fatalf("unlinked %+v", report)
	}
}

func TestClonePrivateBytes(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "base")
	copy := filepath.Join(root, "clone")
	writeTestFile(t, base, 1<<20)
	opts := scanOptions{Root: root, Home: root, Top: 5, MinBytes: 1}
	alone, err := scan(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if alone.Total.PrivateCoverage == 0 {
		t.Skip("filesystem does not supply private APFS bytes")
	}
	if alone.Total.Private != alone.Total.Allocated {
		t.Fatalf("uncloned allocation %+v", alone.Total)
	}
	if out, err := exec.Command("/bin/cp", "-c", base, copy).CombinedOutput(); err != nil {
		t.Fatalf("clone copy: %v %s", err, out)
	}
	cloned, err := scan(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if cloned.Total.Allocated != alone.Total.Allocated*2 || cloned.Total.Private != 0 {
		t.Fatalf("cloned allocation %+v", cloned.Total)
	}
}

func TestSnapshotAndDeletionTarget(t *testing.T) {
	home, err := canonicalDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "report.json.gz")
	stored := item{Path: filepath.Join(home, ".Trash", "old"), Category: "Trash", Action: "trash"}
	want := &scanReport{Version: schemaVersion, Root: home, VolumeID: "volume", Total: bytesUsed{Allocated: 20},
		Categories: map[string]bytesUsed{"Home files": {Allocated: 4}, "Trash": {Allocated: 16}},
		Files:      []item{stored}, LogicalFiles: []item{stored}, Candidates: []item{stored},
	}
	if err := saveScan(path, want); err != nil {
		t.Fatal(err)
	}
	if err := saveScan(path, want); !os.IsExist(err) {
		t.Fatalf("should refuse overwrite, got %v", err)
	}
	got, err := loadScan(path)
	if err != nil || got.Total != want.Total {
		t.Fatalf("loaded %+v, error %v", got, err)
	}
	if len(got.Categories) != 1 || got.Categories["Home files"].Allocated != 20 ||
		got.Files[0].Category != "Home files" || got.LogicalFiles[0].Action != "" || len(got.Candidates) != 0 {
		t.Fatalf("legacy scan still exposed its retired category or action: %+v", got)
	}
	resolved, info, err := deletionTarget(path, home)
	if err != nil || resolved != path || info.Mode().Perm() != 0600 {
		t.Fatalf("deletion target %q (%v), error %v", resolved, info, err)
	}
	link := filepath.Join(home, "symlink")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	trash := filepath.Join(home, ".TrAsH")
	if err := os.Mkdir(trash, 0700); err != nil {
		t.Fatal(err)
	}
	trashedItem := filepath.Join(trash, "report.json")
	writeTestFile(t, trashedItem, 1)
	for _, invalid := range []string{link, home, trash, trashedItem, filepath.Dir(home)} {
		if _, _, err := deletionTarget(invalid, home); err == nil {
			t.Fatalf("accepted protected target %s", invalid)
		}
	}
}

func TestBulkScanRetriesInterruptedRead(t *testing.T) {
	calls := 0
	got, err := readBulkPages(context.Background(), make([]byte, 64<<10), nil, func() (int, error) {
		calls++
		if calls == 1 {
			return -1, syscall.EINTR
		}
		return 0, nil
	})
	if err != nil || len(got) != 0 || calls != 2 {
		t.Fatalf("interrupted read gave %d entries, %v after %d calls", len(got), err, calls)
	}
}
