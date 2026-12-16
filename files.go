package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// deletingName records the staging folder of the deletion in progress, so a
// killed process can put the item back on the next run.
const deletingName = "deleting.json"

type deletionJournal struct {
	Path  string `json:"path"`
	Stage string `json:"stage"`
}

func writeDeletionJournal(history, path, stage string) error {
	if history == "" {
		return nil
	}
	if err := os.MkdirAll(history, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(deletionJournal{path, stage})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(history, deletingName), data, 0o600)
}

func clearDeletionJournal(history string) {
	if history != "" {
		_ = os.Remove(filepath.Join(history, deletingName))
	}
}

// recoverDeletion finishes after a deletion whose process was killed: what is
// left of the item moves back to its original name and the staging folder
// goes. When the original name is taken again the remainder stays staged and
// the error names it.
func recoverDeletion(history string) error {
	data, err := os.ReadFile(filepath.Join(history, deletingName))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var j deletionJournal
	if json.Unmarshal(data, &j) != nil || j.Path == "" || filepath.Dir(j.Stage) != filepath.Dir(j.Path) ||
		!strings.HasPrefix(filepath.Base(j.Stage), stagePrefix) {
		clearDeletionJournal(history)
		return nil
	}
	remainder := filepath.Join(j.Stage, stagedName)
	if _, err := os.Lstat(remainder); err == nil {
		if _, err := os.Lstat(j.Path); !errors.Is(err, os.ErrNotExist) {
			return errors.New("an interrupted deletion left its remainder at " + remainder)
		}
		if err := os.Rename(remainder, j.Path); err != nil {
			return err
		}
	}
	_ = os.Remove(j.Stage)
	clearDeletionJournal(history)
	return nil
}

// sweepTemp removes temporary files a crashed write left in the history
// folder. Files younger than an hour may belong to a write in progress.
func sweepTemp(history string, now time.Time) {
	entries, _ := os.ReadDir(history)
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || !strings.HasSuffix(name, ".json") ||
			!strings.HasPrefix(name, ".broomstick-") && !strings.HasPrefix(name, ".queue-") {
			continue
		}
		if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > time.Hour {
			_ = os.Remove(filepath.Join(history, name))
		}
	}
}

const (
	keepNewestScans = 10
	keepMonthlyFor  = 12
)

// pruneScans keeps the newest scans and the oldest scan of each of the last
// 12 months, so Growth still has long-range baselines. Only files the TUI
// names scan-*.json.gz are removed; scans saved elsewhere or under other
// names stay.
func pruneScans(history string, now time.Time) {
	scans, err := savedScans(history)
	if err != nil {
		return
	}
	scans = slices.DeleteFunc(scans, func(s savedScan) bool {
		name := filepath.Base(s.path)
		return !strings.HasPrefix(name, "scan-") || !strings.HasSuffix(name, ".json.gz")
	})
	slices.SortStableFunc(scans, func(a, b savedScan) int { return b.mod.Compare(a.mod) })
	keep := make(map[string]bool)
	for _, s := range scans[:min(keepNewestScans, len(scans))] {
		keep[s.path] = true
	}
	oldest := now.AddDate(0, -keepMonthlyFor, 0)
	monthly := make(map[string]string)
	for _, s := range scans {
		if s.mod.After(oldest) {
			// Newest first, so the last write per month is its oldest scan.
			monthly[s.mod.Format("2006-01")] = s.path
		}
	}
	for _, path := range monthly {
		keep[path] = true
	}
	for _, s := range scans {
		if !keep[s.path] {
			_ = os.Remove(s.path)
		}
	}
}
