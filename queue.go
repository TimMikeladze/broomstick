package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// The Queue lives in queue.json next to the saved scans. The TUI reads and
// writes it, and broomstick queue add lets an agent fill it. Only the TUI
// deletes, after the user types delete.
const queueName = "queue.json"

type queueEntry struct {
	item
	Note    string    `json:"note,omitempty"`
	AddedAt time.Time `json:"added_at"`
}

type queueFile struct {
	Version int          `json:"version"`
	Items   []queueEntry `json:"items"`
}

func loadQueue(history string) ([]queueEntry, error) {
	data, err := os.ReadFile(filepath.Join(history, queueName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var q queueFile
	if err := json.Unmarshal(data, &q); err != nil {
		return nil, fmt.Errorf("read %s: %w", queueName, err)
	}
	return q.Items, nil
}

// saveQueue writes through a temporary file and a rename, so the TUI never
// reads a half-written queue.
func saveQueue(history string, entries []queueEntry) error {
	if err := os.MkdirAll(history, 0o700); err != nil {
		return err
	}
	slices.SortFunc(entries, func(a, b queueEntry) int { return strings.Compare(a.Path, b.Path) })
	data, err := json.MarshalIndent(queueFile{Version: 1, Items: entries}, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(history, ".queue-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(history, queueName))
}

// newestSavedScan returns the most recent scan in the history folder that
// loads, skipping damaged files.
func newestSavedScan(history string) (string, *scanReport, error) {
	scans, err := savedScans(history)
	if err != nil {
		return "", nil, err
	}
	slices.SortStableFunc(scans, func(a, b savedScan) int { return b.mod.Compare(a.mod) })
	for _, s := range scans {
		if report, err := loadScan(s.path); err == nil {
			return s.path, report, nil
		}
	}
	return "", nil, fmt.Errorf("no saved scan in %s. Run broomstick to scan, or pass --root DIR", history)
}

func findScanItem(report *scanReport, path string) (item, bool) {
	if report == nil {
		return item{}, false
	}
	for _, list := range [][]item{report.Candidates, report.Dirs, report.Files} {
		for _, it := range list {
			if localRemovalPath(it.Path) == path {
				it.Path = path
				return it, true
			}
		}
	}
	return item{}, false
}

// measureItem sizes a path the saved scan doesn't list. A directory gets a
// one-level scan so cleanup rules and boundaries still apply.
func measureItem(ctx context.Context, path, home string, info os.FileInfo) (item, error) {
	if !info.IsDir() {
		size := bytesUsed{Logical: info.Size()}
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			size.Allocated = st.Blocks * 512
		}
		return item{Path: path, Size: size, Modified: info.ModTime().Unix()}, nil
	}
	report, err := scan(ctx, scanOptions{Root: path, Home: home, Depth: 0, Top: 1, BoundaryIsIncomplete: true})
	if err != nil {
		return item{}, err
	}
	it := item{Path: path, Size: report.Total, Incomplete: report.Issues["boundary"] > 0}
	if found, ok := findScanItem(report, path); ok {
		it = found
	} else {
		// A scan root has no parent to match name rules such as node_modules
		// against, so classify it as its parent's scan would.
		rules := makeRules(report.Home)
		parent := alias(filepath.Dir(path))
		r := selectRule(rules, alias(path), filepath.Base(path), rootCategory(rules, parent, report.Home))
		it.Category, it.Action = r.category, r.action
	}
	for _, f := range report.Files {
		it.Modified = max(it.Modified, f.Modified)
	}
	return it, nil
}

func runQueue(ctx context.Context, args []string, out, stderr io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	history := historyDir(home)
	command := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command, args = args[0], args[1:]
	}
	flags := newFlags("queue", "broomstick queue [list | add [--note TEXT] PATH... | remove PATH... | clear]", stderr)
	note := flags.String("note", "", "why the items are queued (add)")
	jsonOutput := flags.Bool("json", false, "write JSON (list)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	entries, err := loadQueue(history)
	if err != nil {
		return err
	}
	switch command {
	case "list":
		if flags.NArg() != 0 {
			return errors.New("queue list takes no paths")
		}
		if *jsonOutput {
			return json.NewEncoder(out).Encode(queueFile{Version: 1, Items: slices.Concat([]queueEntry{}, entries)})
		}
		writeQueue(out, entries, home)
		return nil
	case "clear":
		if err := saveQueue(history, nil); err != nil {
			return err
		}
		fmt.Fprintf(out, "Cleared %d queued item(s)\n", len(entries))
		return nil
	case "remove":
		if flags.NArg() == 0 {
			return errors.New("queue remove needs at least one PATH")
		}
		for _, arg := range flags.Args() {
			path, _ := filepath.Abs(arg)
			path = localRemovalPath(path)
			before := len(entries)
			entries = slices.DeleteFunc(entries, func(e queueEntry) bool { return e.Path == path })
			if len(entries) == before {
				fmt.Fprintln(out, "Not queued:", path)
			} else {
				fmt.Fprintln(out, "Removed:", path)
			}
		}
		return saveQueue(history, entries)
	case "add":
		if flags.NArg() == 0 {
			return errors.New("queue add needs at least one PATH")
		}
		_, report, _ := newestSavedScan(history)
		var added int
		for _, arg := range flags.Args() {
			entry, err := queueTarget(ctx, arg, home, report)
			if err != nil {
				fmt.Fprintf(out, "Skipped %s: %v\n", arg, err)
				continue
			}
			if covering := slices.IndexFunc(entries, func(e queueEntry) bool {
				_, inside := relativeWithin(e.Path, entry.Path)
				return e.Path == entry.Path || inside
			}); covering >= 0 {
				fmt.Fprintf(out, "Already queued: %s\n", entries[covering].Path)
				continue
			}
			// A queued parent replaces queued items inside it.
			entries = slices.DeleteFunc(entries, func(e queueEntry) bool {
				_, inside := relativeWithin(entry.Path, e.Path)
				return inside
			})
			entry.Note, entry.AddedAt = *note, time.Now().UTC().Truncate(time.Second)
			entries = append(entries, entry)
			added++
			fmt.Fprintf(out, "Queued %s (%s)\n", entry.Path, humanBytes(entry.Size.Allocated))
		}
		if added > 0 {
			if err := saveQueue(history, entries); err != nil {
				return err
			}
		}
		total := queueTotal(entries)
		fmt.Fprintf(out, "Queue: %d item(s), %s. Run broomstick, press 5, then d, and type delete to remove them.\n", len(entries), humanBytes(total))
		if added == 0 {
			return errors.New("nothing was queued")
		}
		return nil
	default:
		return fmt.Errorf("unknown queue command %q", command)
	}
}

// queueTarget applies the same checks as marking in the TUI: protected
// paths, symlinks, worktrees, simulator items and partial coverage are
// refused.
func queueTarget(ctx context.Context, arg, home string, report *scanReport) (queueEntry, error) {
	path, info, err := deletionTarget(arg, home)
	if err != nil {
		return queueEntry{}, err
	}
	it, ok := findScanItem(report, path)
	if !ok {
		if it, err = measureItem(ctx, path, home, info); err != nil {
			return queueEntry{}, err
		}
	}
	target, err := removalTarget(it, home, true)
	if err != nil {
		return queueEntry{}, err
	}
	it.Path = target.path
	return queueEntry{item: it}, nil
}

func queueTotal(entries []queueEntry) int64 {
	var total int64
	for _, e := range entries {
		total += e.Size.Allocated
	}
	return total
}

func writeQueue(out io.Writer, entries []queueEntry, home string) {
	if len(entries) == 0 {
		fmt.Fprintln(out, "The queue is empty.")
		return
	}
	for _, e := range entries {
		line := fmt.Sprintf("%10s  %s", humanBytes(e.Size.Allocated), shortPath(e.Path, home))
		if e.Note != "" {
			line += "  · " + e.Note
		}
		fmt.Fprintln(out, line)
	}
	fmt.Fprintf(out, "%10s  total, %d item(s)\n", humanBytes(queueTotal(entries)), len(entries))
}
