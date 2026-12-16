package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type agentTestReport struct {
	Version          int    `json:"version"`
	Mode             string `json:"mode"`
	Source           string `json:"source"`
	Root             string `json:"root"`
	DirectoryDepth   int    `json:"directory_depth"`
	CandidateNote    string `json:"candidate_note"`
	ApprovalRequired bool   `json:"approval_required"`
	ApprovalQuestion string `json:"approval_question"`
	Handoff          string `json:"handoff"`
	Candidates       []struct {
		item
		Review string `json:"review"`
	} `json:"candidates"`
	Files  []item           `json:"largest_files"`
	Issues map[string]int64 `json:"issue_counts"`
}

func readAgentReport(t *testing.T, args ...string) agentTestReport {
	t.Helper()
	var out, stderr bytes.Buffer
	if err := run(t.Context(), append([]string{"agent"}, args...), &out, &stderr); err != nil {
		t.Fatalf("agent: %v\n%s", err, stderr.String())
	}
	var report agentTestReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("decode agent report: %v\n%s", err, out.String())
	}
	return report
}

func TestAgentLiveScanIsReadOnly(t *testing.T) {
	root, err := canonicalDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", root)
	cache := filepath.Join(root, "workspace", "project", "node_modules")
	file := filepath.Join(cache, "pkg.bin")
	writeTestFile(t, file, 50_000)
	report := readAgentReport(t, "--root", root, "--min-mb", "0", "--days", "0")
	if report.Version != 1 || report.Mode != "dry-run" || report.Source != "live_scan" ||
		report.Root != root || report.DirectoryDepth != 5 ||
		!report.ApprovalRequired || !strings.Contains(report.ApprovalQuestion, "Broomstick Queue") ||
		!strings.Contains(report.Handoff, "Ask the user") {
		t.Fatalf("unexpected report header: %+v", report)
	}
	if len(report.Candidates) != 1 || report.Candidates[0].Path != cache || report.Candidates[0].Review == "" {
		t.Fatalf("unexpected cleanup candidates: %+v", report.Candidates)
	}
	if len(report.Files) != 1 || report.Files[0].Path != file {
		t.Fatalf("unexpected largest files: %+v", report.Files)
	}
	contents, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(contents, make([]byte, 50_000)) {
		t.Fatalf("agent changed %s: bytes=%d err=%v", file, len(contents), err)
	}
	entries, err := os.ReadDir(filepath.Dir(cache))
	if err != nil || len(entries) != 1 || entries[0].Name() != "node_modules" {
		t.Fatalf("unexpected files next to candidate: %v, %v", entries, err)
	}
}

func TestAgentSavedRecommendations(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := filepath.Join(t.TempDir(), "offline")
	started := time.Unix(1_700_000_000, 0)
	old := started.AddDate(0, 0, -8).Unix()
	generated := childPath(root, "node_modules")
	cargo := childPath(root, "target")
	vm := childPath(root, "vm.img")
	candidates := []item{
		{Path: vm, Action: "vm-storage", Modified: old, Size: bytesUsed{Allocated: 200, Private: 150}},
		{Path: generated, Action: "build", Modified: old, Size: bytesUsed{Allocated: 110}},
		{Path: childPath(generated, "duplicate"), Action: "build", Modified: old, Size: bytesUsed{Allocated: 55}},
		{Path: cargo, Action: "cargo-build", Modified: old, Size: bytesUsed{Allocated: 100, Private: 90}},
		{Path: childPath(root, "recent"), Action: "build", Modified: started.Unix(), Size: bytesUsed{Allocated: 300}},
		{Path: childPath(root, "partial"), Action: "build", Modified: old, Incomplete: true, Size: bytesUsed{Allocated: 400}},
		{Path: childPath(root, "unknown-age"), Action: "build", Size: bytesUsed{Allocated: 500}},
		{Path: childPath(root, "below-threshold"), Action: "build", Modified: old, Size: bytesUsed{Allocated: 9}},
		{Path: childPath(root, "unknown-action"), Action: "unknown", Modified: old, Size: bytesUsed{Allocated: 600}},
		{Path: childPath(root, "../outside"), Action: "build", Modified: old, Size: bytesUsed{Allocated: 700}},
		{Path: "unclean/relative/path", Action: "build", Modified: old, Size: bytesUsed{Allocated: 800}},
	}
	snapshot := &scanReport{
		Version: schemaVersion, Root: root, Started: started, VolumeID: "fixture", MinBytes: 10,
		Candidates: candidates, Files: candidates[:1], Issues: map[string]int64{"permission": 1},
	}
	path := filepath.Join(t.TempDir(), "scan.json.gz")
	if err := saveScan(path, snapshot); err != nil {
		t.Fatal(err)
	}
	report := readAgentReport(t, "--from", path, "--min-mb", "0")
	if report.Source != "saved_scan" || report.Root != root || report.Issues["permission"] != 1 {
		t.Fatalf("unexpected saved scan context: %+v", report)
	}
	var got []string
	for _, candidate := range report.Candidates {
		got = append(got, candidate.Path)
		if candidate.Review == "" || strings.Contains(candidate.Review, "cargo clean") {
			t.Fatalf("expected read-only review guidance: %+v", candidate)
		}
	}
	if want := []string{cargo, generated, vm}; !slices.Equal(got, want) {
		t.Fatalf("candidates = %v, want %v", got, want)
	}
	if len(report.Files) != 1 || report.Files[0].Path != vm || report.Files[0].Action != "" {
		t.Fatalf("unexpected usage data: %+v", report.Files)
	}
	report = readAgentReport(t, "--from", path)
	if report.Candidates == nil || len(report.Candidates) != 0 {
		t.Fatalf("expected an empty candidates array at the default size threshold: %+v", report.Candidates)
	}
}

func TestAgentRejectsCleanupFlagsAndAmbiguousScope(t *testing.T) {
	for _, tt := range []struct {
		args []string
		err  string
	}{
		{nil, "no saved scan"},
		{[]string{"--root", ".", "--from", "scan.json"}, "choose one of"},
		{[]string{"--root", ".", "--apply"}, "flag provided but not defined"},
		{[]string{"--root", ".", "--save", "scan.json"}, "flag provided but not defined"},
		{[]string{"delete", "."}, "expected 0 positional"},
	} {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			var out, stderr bytes.Buffer
			err := run(t.Context(), append([]string{"agent"}, tt.args...), &out, &stderr)
			if err == nil || !strings.Contains(err.Error(), tt.err) || out.Len() != 0 {
				t.Fatalf("err = %v, want %q; stdout = %q", err, tt.err, out.String())
			}
		})
	}
}

func TestAgentSavedBoundaryCoverage(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := filepath.Join(t.TempDir(), "offline")
	cache := childPath(root, "cache")
	other := childPath(root, "other")
	snapshot := &scanReport{
		Version: schemaVersion, Root: root, VolumeID: "fixture", Depth: 2,
		Candidates: []item{
			{Path: root, Action: "build", Size: bytesUsed{Allocated: 300}},
			{Path: cache, Action: "app-cache", Size: bytesUsed{Allocated: 200}},
			{Path: other, Action: "tool-cache", Size: bytesUsed{Allocated: 100}},
		},
		Issues:   map[string]int64{"boundary": 1},
		Problems: []problem{{Path: childPath(cache, "mount"), Kind: "boundary"}},
	}
	path := filepath.Join(t.TempDir(), "complete.json")
	if err := saveScan(path, snapshot); err != nil {
		t.Fatal(err)
	}
	report := readAgentReport(t, "--from", path, "--min-mb", "0", "--days", "0")
	if report.DirectoryDepth != 2 || len(report.Candidates) != 1 || report.Candidates[0].Path != other {
		t.Fatalf("unexpected directory depth or candidates: %+v", report)
	}

	snapshot.Issues["boundary"] = 2
	path = filepath.Join(t.TempDir(), "truncated.json")
	if err := saveScan(path, snapshot); err != nil {
		t.Fatal(err)
	}
	report = readAgentReport(t, "--from", path, "--min-mb", "0", "--days", "0")
	if report.Candidates == nil || len(report.Candidates) != 0 || report.CandidateNote == "" {
		t.Fatalf("unexpected candidates with missing boundary samples: %+v", report)
	}
}

func TestAgentDefaultsToNewestSavedScan(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	history := historyDir(home)
	if err := os.MkdirAll(history, 0o700); err != nil {
		t.Fatal(err)
	}
	older, newer := filepath.Join(history, "scan-a.json.gz"), filepath.Join(history, "scan-b.json.gz")
	for i, path := range []string{older, newer} {
		snapshot := &scanReport{Version: schemaVersion, Root: filepath.Join(home, []string{"old", "new"}[i]), VolumeID: "fixture"}
		if err := saveScan(path, snapshot); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(older, past, past); err != nil {
		t.Fatal(err)
	}
	queued := queueEntry{item: item{Path: filepath.Join(home, "cache"), Size: bytesUsed{Allocated: 5}}, Note: "approved"}
	if err := saveQueue(history, []queueEntry{queued}); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if err := run(t.Context(), []string{"agent"}, &out, &stderr); err != nil {
		t.Fatalf("agent: %v", err)
	}
	var report struct {
		Source string       `json:"source"`
		Root   string       `json:"root"`
		Queued []queueEntry `json:"queued"`
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Source != "saved_scan" || report.Root != filepath.Join(home, "new") {
		t.Fatalf("agent read %s %s, want the newest saved scan", report.Source, report.Root)
	}
	if len(report.Queued) != 1 || report.Queued[0].Path != queued.Path || report.Queued[0].Note != "approved" {
		t.Fatalf("queued = %+v", report.Queued)
	}
}
