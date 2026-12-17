package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeleteTreeKeepsSymlinkTarget(t *testing.T) {
	home, err := canonicalDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tree, outside := filepath.Join(home, "tree"), filepath.Join(home, "outside")
	writeTestFile(t, filepath.Join(tree, "nested", "payload"), 1<<20)
	writeTestFile(t, filepath.Join(outside, "keep"), 128)
	if err := os.Symlink(outside, filepath.Join(tree, "link")); err != nil {
		t.Fatal(err)
	}
	history := t.TempDir()
	_, info, err := deletionTarget(tree, home)
	if err != nil {
		t.Fatal(err)
	}
	if err := deleteConfirmed(context.Background(), tree, home, history, info); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tree); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted tree still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "keep")); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(home)
	if err != nil || len(entries) != 1 {
		t.Fatalf("staging left beside the item: %v, %v", entries, err)
	}
	if entries, _ := os.ReadDir(filepath.Join(history, stagingDir)); len(entries) != 0 {
		t.Fatalf("stage left in history: %v", entries)
	}
}

func TestDeleteChecksConfirmedIdentity(t *testing.T) {
	home, err := canonicalDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "item")
	writeTestFile(t, path, 4096)
	_, info, err := deletionTarget(path, home)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+"-old"); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, path, 4096)
	err = deleteConfirmed(context.Background(), path, home, "", info)
	if err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("replacement deletion produced %v", err)
	}
	for _, target := range []string{path, path + "-old"} {
		if _, err := os.Stat(target); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, current, _ := deletionTarget(path, home)
	if err := deleteConfirmed(ctx, path, home, "", current); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled delete produced %v", err)
	}
}
