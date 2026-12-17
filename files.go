package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// deletingName is the journal older versions kept for the one deletion in
// progress, with its staging folder beside the item.
const deletingName = "deleting.json"

type deletionJournal struct {
	Path  string `json:"path"`
	Stage string `json:"stage"`
}

// recoverDeletion finishes deletions whose process was killed: what is left
// of each item moves back to its original name and its staging folder goes.
// Stages still locked by a running deletion are left alone. When the
// original name is taken again the remainder stays staged and the error
// names it.
func recoverDeletion(history string) error {
	errs := []error{recoverLegacyDeletion(history)}
	root := filepath.Join(history, stagingDir)
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if e.IsDir() {
			errs = append(errs, recoverStage(filepath.Join(root, e.Name())))
		}
	}
	_ = os.Remove(root)
	return errors.Join(errs...)
}

func recoverStage(stagePath string) error {
	remainder := filepath.Join(stagePath, stagedName)
	journal, err := os.OpenFile(filepath.Join(stagePath, stageJournal), os.O_RDWR, 0)
	if errors.Is(err, os.ErrNotExist) {
		// Killed before the journal was written, so the item never moved.
		if _, statErr := os.Lstat(remainder); errors.Is(statErr, os.ErrNotExist) {
			_ = os.Remove(stagePath)
			return nil
		}
		return errors.New("an interrupted deletion left an item with no recorded path at " + remainder)
	}
	if err != nil {
		return err
	}
	defer journal.Close()
	if err := syscall.Flock(int(journal.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil
	}
	data, err := io.ReadAll(journal)
	if err != nil {
		return err
	}
	path := string(data)
	if _, err := os.Lstat(remainder); err == nil {
		if !filepath.IsAbs(path) {
			return errors.New("an interrupted deletion left an item with no recorded path at " + remainder)
		}
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			return errors.New("an interrupted deletion left its remainder at " + remainder)
		}
		if err := os.Rename(remainder, path); err != nil {
			return err
		}
	}
	dropStage(stagePath)
	return nil
}

func recoverLegacyDeletion(history string) error {
	journalPath := filepath.Join(history, deletingName)
	data, err := os.ReadFile(journalPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var j deletionJournal
	if json.Unmarshal(data, &j) != nil || j.Path == "" || filepath.Dir(j.Stage) != filepath.Dir(j.Path) ||
		!strings.HasPrefix(filepath.Base(j.Stage), stagePrefix) {
		_ = os.Remove(journalPath)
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
	_ = os.Remove(journalPath)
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
