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
	stagePrefix = ".broomstick-delete-"
	stagedName  = "item"
)

// deleteConfirmed moves the item into a hidden staging folder beside it and
// removes it there. When removal stops or fails, the remainder moves back to
// its original name. history, when set, records the staging folder for
// recoverDeletion.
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
	stagePath, err := os.MkdirTemp(filepath.Dir(path), stagePrefix)
	if err != nil {
		return fmt.Errorf("create deletion staging directory: %w", err)
	}
	defer os.Remove(stagePath)
	stage, err := openDir(int(parent.Fd()), filepath.Base(stagePath))
	if err != nil {
		return err
	}
	defer stage.Close()
	if err := writeDeletionJournal(history, path, stagePath); err != nil {
		return fmt.Errorf("record deletion: %w", err)
	}
	defer clearDeletionJournal(history)
	name := filepath.Base(path)
	if err := verifyEntry(parent, name, st); err != nil {
		return fmt.Errorf("confirmed path changed: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := renameEntry(parent, name, stage, stagedName); err != nil {
		return fmt.Errorf("stage deletion: %w", err)
	}
	remainder := filepath.Join(stagePath, stagedName)
	if err := verifyEntry(stage, stagedName, st); err != nil {
		if restoreErr := renameEntry(stage, stagedName, parent, name); restoreErr != nil {
			return fmt.Errorf("path changed and could not be restored, item at %s: %w", remainder, restoreErr)
		}
		return fmt.Errorf("path changed and was restored: %w", err)
	}
	if err := removeTree(ctx, stage, stagedName); err != nil {
		if _, statErr := os.Lstat(remainder); errors.Is(statErr, os.ErrNotExist) {
			return err
		}
		if restoreErr := renameEntry(stage, stagedName, parent, name); restoreErr != nil {
			return fmt.Errorf("deletion interrupted or incomplete, remainder at %s: %w", remainder, err)
		}
		return fmt.Errorf("deletion interrupted or incomplete, the rest is back at %s: %w", path, err)
	}
	if _, err := os.Lstat(remainder); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("deletion incomplete, check %s", remainder)
	}
	return nil
}
