package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestDeleteFailureRestoresItem(t *testing.T) {
	home, err := canonicalDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	history := t.TempDir()
	tree := filepath.Join(home, "tree")
	locked := filepath.Join(tree, "locked")
	writeTestFile(t, filepath.Join(locked, "file"), 128)
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(filepath.Join(home, "tree", "locked"), 0o700) })
	_, info, err := deletionTarget(tree, home)
	if err != nil {
		t.Fatal(err)
	}
	if err := deleteConfirmed(context.Background(), tree, home, history, info); err == nil {
		t.Fatal("deleting a tree with a read-only folder succeeded")
	}
	if _, err := os.Stat(filepath.Join(locked, "file")); err != nil {
		t.Fatalf("remainder was not moved back: %v", err)
	}
	if entries, _ := os.ReadDir(home); len(entries) != 1 {
		t.Fatalf("staging left behind: %v", entries)
	}
	if entries, _ := os.ReadDir(filepath.Join(history, stagingDir)); len(entries) != 0 {
		t.Fatalf("stage left behind: %v", entries)
	}
}

func TestRecoverDeletionAfterKill(t *testing.T) {
	home, history := t.TempDir(), t.TempDir()
	path := filepath.Join(home, "cache")
	stage := filepath.Join(history, stagingDir, "123")
	writeTestFile(t, filepath.Join(stage, stagedName, "left"), 1)
	if err := os.WriteFile(filepath.Join(stage, stageJournal), []byte(path), 0o600); err != nil {
		t.Fatal(err)
	}
	// A deletion still running in this process holds its journal lock.
	busy, journal, err := newStage(history, filepath.Join(home, "busy"))
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	writeTestFile(t, filepath.Join(busy, stagedName, "file"), 1)
	if err := recoverDeletion(history); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(path, "left")); err != nil {
		t.Fatalf("remainder not restored: %v", err)
	}
	if _, err := os.Stat(stage); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stage left behind: %v", err)
	}
	if _, err := os.Stat(filepath.Join(busy, stagedName, "file")); err != nil {
		t.Fatalf("recovery touched a running deletion: %v", err)
	}
}

func TestRecoverLegacyDeletionBesideItem(t *testing.T) {
	home, history := t.TempDir(), t.TempDir()
	path := filepath.Join(home, "cache")
	stage := filepath.Join(home, stagePrefix+"123")
	writeTestFile(t, filepath.Join(stage, stagedName, "left"), 1)
	data, _ := json.Marshal(deletionJournal{path, stage})
	if err := os.WriteFile(filepath.Join(history, deletingName), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := recoverDeletion(history); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(path, "left")); err != nil {
		t.Fatalf("remainder not restored: %v", err)
	}
	for _, gone := range []string{stage, filepath.Join(history, deletingName)} {
		if _, err := os.Stat(gone); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s left behind: %v", gone, err)
		}
	}
}

func TestPruneScansKeepsNewestAndMonthly(t *testing.T) {
	history := t.TempDir()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)
	touch := func(name string, at time.Time) string {
		path := filepath.Join(history, name)
		writeTestFile(t, path, 1)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
		return path
	}
	var recent []string
	for i := range 12 {
		recent = append(recent, touch("scan-recent-"+string(rune('a'+i))+".json.gz", now.Add(-time.Duration(i)*time.Hour)))
	}
	octOld := touch("scan-oct-1.json.gz", time.Date(2026, 10, 2, 0, 0, 0, 0, time.Local))
	octNew := touch("scan-oct-2.json.gz", time.Date(2026, 10, 20, 0, 0, 0, 0, time.Local))
	ancient := touch("scan-2024.json.gz", time.Date(2024, 5, 1, 0, 0, 0, 0, time.Local))
	other := touch("baseline-2024.json.gz", time.Date(2024, 5, 1, 0, 0, 0, 0, time.Local))

	pruneScans(history, now)
	exists := func(path string) bool { _, err := os.Stat(path); return err == nil }
	for _, path := range slices.Concat(recent[:10], []string{octOld, other}) {
		if !exists(path) {
			t.Errorf("%s was removed", filepath.Base(path))
		}
	}
	// recent[11] is the oldest December scan, kept as December's baseline.
	if !exists(recent[11]) || exists(recent[10]) || exists(octNew) || exists(ancient) {
		t.Errorf("kept the wrong scans: %v %v %v %v", exists(recent[11]), exists(recent[10]), exists(octNew), exists(ancient))
	}
}

func TestSweepTempRemovesOnlyStaleTempFiles(t *testing.T) {
	history := t.TempDir()
	now := time.Now()
	files := map[string]time.Time{
		".broomstick-1.json": now.Add(-2 * time.Hour), ".queue-1.json": now.Add(-2 * time.Hour),
		".broomstick-2.json": now, "queue.json": now.Add(-2 * time.Hour),
	}
	for name, at := range files {
		path := filepath.Join(history, name)
		writeTestFile(t, path, 1)
		os.Chtimes(path, at, at)
	}
	sweepTemp(history, now)
	entries, _ := os.ReadDir(history)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != 2 || names[0] != ".broomstick-2.json" || names[1] != "queue.json" {
		t.Fatalf("left %v", names)
	}
}
