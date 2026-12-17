package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

const (
	// stagingDir sits in the history folder. Each deletion gets its own
	// folder there holding the item and a journal with its original path.
	stagingDir   = "deleting"
	stagedName   = "item"
	stageJournal = "path"
	// stagePrefix names the staging folders older versions created beside
	// the item; recoverDeletion still cleans those up.
	stagePrefix = ".broomstick-delete-"
)

// deleteConfirmed moves the item into a staging folder in the history folder
// and removes it there, so nothing is written next to the item. When removal
// stops or fails, the remainder moves back to its original name. Without a
// history folder, or when the item is on another volume, it is removed in
// place and an interrupted removal leaves what was not deleted yet.
func deleteConfirmed(ctx context.Context, path, home, history string, confirmed os.FileInfo) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, identity, err := deletionTarget(path, home)
	if err != nil {
		return err
	}
	if !os.SameFile(confirmed, identity) {
		return errors.New("path changed during confirmation")
	}
	st := identity.Sys().(*syscall.Stat_t)
	parent, err := openDir(atCurrent, filepath.Dir(path))
	if err != nil {
		return err
	}
	defer parent.Close()
	name := filepath.Base(path)
	if history == "" {
		return removeInPlace(ctx, parent, name, st)
	}
	stagePath, journal, err := newStage(history, path)
	if err != nil {
		return fmt.Errorf("create deletion staging directory: %w", err)
	}
	// Closing the journal releases its lock, so recovery may then take over.
	defer journal.Close()
	stage, err := openDir(atCurrent, stagePath)
	if err != nil {
		dropStage(stagePath)
		return err
	}
	defer stage.Close()
	if err := verifyEntry(parent, name, st); err != nil {
		dropStage(stagePath)
		return fmt.Errorf("confirmed path changed: %w", err)
	}
	if err := ctx.Err(); err != nil {
		dropStage(stagePath)
		return err
	}
	if err := renameEntry(parent, name, stage, stagedName); err != nil {
		dropStage(stagePath)
		if errors.Is(err, syscall.EXDEV) {
			return removeInPlace(ctx, parent, name, st)
		}
		return fmt.Errorf("stage deletion: %w", err)
	}
	remainder := filepath.Join(stagePath, stagedName)
	if err := verifyEntry(stage, stagedName, st); err != nil {
		if restoreErr := renameEntry(stage, stagedName, parent, name); restoreErr != nil {
			return fmt.Errorf("path changed and could not be restored, item at %s: %w", remainder, restoreErr)
		}
		dropStage(stagePath)
		return fmt.Errorf("path changed and was restored: %w", err)
	}
	if err := removeTree(ctx, stage, stagedName); err != nil {
		if _, statErr := os.Lstat(remainder); errors.Is(statErr, os.ErrNotExist) {
			dropStage(stagePath)
			return err
		}
		if restoreErr := renameEntry(stage, stagedName, parent, name); restoreErr != nil {
			return fmt.Errorf("deletion interrupted or incomplete, remainder at %s: %w", remainder, err)
		}
		dropStage(stagePath)
		return fmt.Errorf("deletion interrupted or incomplete, the rest is back at %s: %w", path, err)
	}
	if _, err := os.Lstat(remainder); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("deletion incomplete, check %s", remainder)
	}
	dropStage(stagePath)
	return nil
}

func removeInPlace(ctx context.Context, parent *os.File, name string, st *syscall.Stat_t) error {
	if err := verifyEntry(parent, name, st); err != nil {
		return fmt.Errorf("confirmed path changed: %w", err)
	}
	return removeTree(ctx, parent, name)
}

// newStage creates a staging folder in the history folder and its journal,
// locked for as long as this process holds it open.
func newStage(history, path string) (string, *os.File, error) {
	root := filepath.Join(history, stagingDir)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", nil, err
	}
	stagePath, err := os.MkdirTemp(root, "")
	if err != nil {
		return "", nil, err
	}
	journal, err := os.OpenFile(filepath.Join(stagePath, stageJournal), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		_ = os.Remove(stagePath)
		return "", nil, err
	}
	if err := syscall.Flock(int(journal.Fd()), syscall.LOCK_EX); err == nil {
		_, err = journal.WriteString(path)
	}
	if err != nil {
		journal.Close()
		dropStage(stagePath)
		return "", nil, err
	}
	return stagePath, journal, nil
}

// dropStage removes a staging folder that no longer holds the item. Neither
// call is recursive, so a remainder is never removed by accident.
func dropStage(stagePath string) {
	_ = os.Remove(filepath.Join(stagePath, stageJournal))
	_ = os.Remove(stagePath)
}
