package main

import (
	"container/heap"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

const (
	dataRoot      = "/System/Volumes/Data"
	schemaVersion = 1
	rulesVersion  = 3
)

type bytesUsed struct {
	Allocated       int64 `json:"allocated_bytes"`
	Logical         int64 `json:"logical_bytes"`
	Private         int64 `json:"private_bytes"`
	PrivateCoverage int64 `json:"allocated_bytes_with_private_measurement"`
}

func (b *bytesUsed) add(other bytesUsed) {
	b.Allocated += other.Allocated
	b.Logical += other.Logical
	b.Private += other.Private
	b.PrivateCoverage += other.PrivateCoverage
}

func (b *bytesUsed) subtract(other bytesUsed) {
	b.Allocated = max(0, b.Allocated-other.Allocated)
	b.Logical = max(0, b.Logical-other.Logical)
	b.Private = max(0, b.Private-other.Private)
	b.PrivateCoverage = max(0, b.PrivateCoverage-other.PrivateCoverage)
}

type item struct {
	Path       string    `json:"path"`
	Size       bytesUsed `json:"size"`
	Modified   int64     `json:"newest_mtime_unix"`
	Category   string    `json:"category"`
	Action     string    `json:"action,omitempty"`
	Incomplete bool      `json:"incomplete,omitempty"`
}

type space struct {
	Total     int64 `json:"total_bytes"`
	Available int64 `json:"available_bytes"`
}

type problem struct {
	Path  string `json:"path"`
	Kind  string `json:"kind"`
	Error string `json:"error"`
}

type scanReport struct {
	Version         int                  `json:"version"`
	RulesVersion    int                  `json:"rules_version,omitempty"`
	Root            string               `json:"root"`
	Home            string               `json:"home"`
	VolumeID        string               `json:"volume_id"`
	Started         time.Time            `json:"started"`
	ElapsedMillis   int64                `json:"elapsed_ms"`
	Depth           int                  `json:"depth"`
	MinBytes        int64                `json:"candidate_min_bytes"`
	Space           space                `json:"space"`
	Total           bytesUsed            `json:"total"`
	Entries         int64                `json:"entries"`
	Directories     int64                `json:"directories"`
	Symlinks        int64                `json:"symlinks"`
	HardLinks       int64                `json:"duplicate_hard_links"`
	BulkEntries     int64                `json:"bulk_entries"`
	FallbackEntries int64                `json:"fallback_entries"`
	Categories      map[string]bytesUsed `json:"categories"`
	Dirs            []item               `json:"directories_by_size"`
	Files           []item               `json:"largest_files"`
	LogicalFiles    []item               `json:"largest_logical_files"`
	Candidates      []item               `json:"candidates"`
	Issues          map[string]int64     `json:"issue_counts"`
	Problems        []problem            `json:"problem_samples"`
}

type scanOptions struct {
	Root, Home           string
	VolumeID             string
	Depth, Top           int
	MinBytes             int64
	BoundaryIsIncomplete bool
	Progress             func(entries int64, path string)
}

type scanner struct {
	ctx                 context.Context
	opts                scanOptions
	report              *scanReport
	rules               map[string]rule
	device              int32
	seenLinks           map[uint64]struct{}
	buffer              []byte
	entries             []entry
	children            [][]entry
	files, logicalFiles rankedItems
	lastUpdate          time.Time
}

type rankedItems struct {
	items   []item
	limit   int
	logical bool
}

func (r *rankedItems) weight(size bytesUsed) int64 {
	if r.logical {
		return size.Logical
	}
	return size.Allocated
}

func (r *rankedItems) Len() int { return len(r.items) }
func (r *rankedItems) Less(i, j int) bool {
	a, b := r.items[i], r.items[j]
	if r.weight(a.Size) == r.weight(b.Size) {
		return a.Path > b.Path
	}
	return r.weight(a.Size) < r.weight(b.Size)
}
func (r *rankedItems) Swap(i, j int) { r.items[i], r.items[j] = r.items[j], r.items[i] }
func (r *rankedItems) Push(x any)    { r.items = append(r.items, x.(item)) }
func (r *rankedItems) Pop() any {
	n := len(r.items) - 1
	x := r.items[n]
	r.items[n] = item{}
	r.items = r.items[:n]
	return x
}
func (r *rankedItems) accepts(size bytesUsed, min int64) bool {
	return r.limit > 0 && r.weight(size) >= min &&
		(len(r.items) < r.limit || r.weight(size) >= r.weight(r.items[0].Size))
}
func (r *rankedItems) add(it item) {
	if len(r.items) < r.limit {
		heap.Push(r, it)
		return
	}
	if r.weight(it.Size) == r.weight(r.items[0].Size) && it.Path >= r.items[0].Path {
		return
	}
	r.items[0] = it
	heap.Fix(r, 0)
}
func (r *rankedItems) sorted() []item {
	out := make([]item, r.Len())
	for i := len(out) - 1; i >= 0; i-- {
		out[i] = heap.Pop(r).(item)
	}
	return out
}

func alias(path string) string {
	if path == dataRoot {
		return "/"
	}
	if strings.HasPrefix(path, dataRoot+"/") {
		return path[len(dataRoot):]
	}
	return path
}

func canonicalDir(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

func scan(ctx context.Context, opts scanOptions) (*scanReport, error) {
	root, err := canonicalDir(opts.Root)
	if err != nil {
		return nil, err
	}
	home, err := canonicalDir(opts.Home)
	if err != nil {
		return nil, err
	}
	home = alias(home)
	rootDir, err := openDir(atCurrent, root)
	if err != nil {
		return nil, err
	}
	defer rootDir.Close()
	var st syscall.Stat_t
	if err := statOpenDirectory(rootDir, &st); err != nil {
		return nil, err
	}
	report := &scanReport{
		Version: schemaVersion, RulesVersion: rulesVersion, Root: root, Home: home, VolumeID: opts.VolumeID, Started: time.Now(),
		Depth: opts.Depth, MinBytes: opts.MinBytes, Categories: make(map[string]bytesUsed), Issues: make(map[string]int64),
	}
	if report.VolumeID == "" {
		report.VolumeID = fmt.Sprintf("dev:%d", st.Dev)
	}
	if report.Space, err = fsSpace(root); err != nil {
		return nil, err
	}
	s := scanner{
		ctx: ctx, opts: opts, report: report, rules: makeRules(home),
		device: st.Dev, seenLinks: make(map[uint64]struct{}), buffer: make([]byte, 64<<10),
		files: rankedItems{limit: opts.Top}, logicalFiles: rankedItems{limit: opts.Top, logical: true},
	}
	category := rootCategory(s.rules, alias(root), home)
	initial := entry{size: bytesUsed{Allocated: st.Blocks * 512, Logical: st.Size}, modified: st.Mtimespec.Sec}
	total, err := s.walk(rootDir, atCurrent, root, root, 0, category, initial)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	report.Total = total.Size
	report.Files, report.LogicalFiles = s.files.sorted(), s.logicalFiles.sorted()
	sortItems(report.Dirs)
	sortItems(report.Candidates)
	report.ElapsedMillis = time.Since(report.Started).Milliseconds()
	return report, nil
}

func statOpenDirectory(dir *os.File, st *syscall.Stat_t) error {
	for {
		err := syscall.Fstat(int(dir.Fd()), st)
		if err != syscall.EINTR {
			return err
		}
	}
}

func sortItems(items []item) {
	slices.SortFunc(items, func(a, b item) int {
		if a.Size.Allocated > b.Size.Allocated {
			return -1
		}
		if a.Size.Allocated < b.Size.Allocated {
			return 1
		}
		return strings.Compare(a.Path, b.Path)
	})
}

func (s *scanner) note(path string, err error) {
	kind := "read"
	switch {
	case errors.Is(err, os.ErrPermission):
		kind = "permission"
	case errors.Is(err, os.ErrNotExist), errors.Is(err, syscall.ENOTDIR), errors.Is(err, syscall.ELOOP), errors.Is(err, syscall.ESTALE):
		kind = "changed"
	}
	s.record(path, kind, err.Error())
}

func (s *scanner) record(path, kind, message string) {
	s.report.Issues[kind]++
	if len(s.report.Problems) < 60 || (kind != "permission" && s.report.Issues[kind] <= 15) {
		s.report.Problems = append(s.report.Problems, problem{path, kind, message})
	}
}

func (s *scanner) account(category string, size bytesUsed) {
	total := s.report.Categories[category]
	total.add(size)
	s.report.Categories[category] = total
}

func (s *scanner) walk(dir *os.File, parent int, name, path string, depth int, inherited string, initial entry) (item, error) {
	if err := s.ctx.Err(); err != nil {
		return item{}, err
	}
	r := selectRule(s.rules, alias(path), name, inherited)
	current := item{Path: path, Size: initial.size, Modified: initial.modified, Category: r.category, Action: r.action}
	var bulkErr error
	s.entries, bulkErr = readBulk(s.ctx, dir, s.buffer, s.entries[:0])
	if bulkErr != nil && (errors.Is(bulkErr, syscall.ENOTSUP) || errors.Is(bulkErr, syscall.EINVAL)) {
		s.entries, bulkErr = s.fallback(parent, name)
		s.report.FallbackEntries += int64(len(s.entries))
	} else {
		s.report.BulkEntries += int64(len(s.entries))
	}
	if bulkErr != nil {
		if depth == 0 {
			return item{}, fmt.Errorf("read root %s: %w", path, bulkErr)
		}
		s.note(path, bulkErr)
		current.Incomplete = true
	}

	s.classifyMarkers(dir, &current)
	s.report.Directories++
	s.account(current.Category, initial.size)
	if s.opts.Progress != nil && time.Since(s.lastUpdate) >= time.Second {
		s.opts.Progress(s.report.Entries, path)
		s.lastUpdate = time.Now()
	}
	if depth == len(s.children) {
		s.children = append(s.children, nil)
	}
	dirs := s.children[depth][:0]
	fd := int(dir.Fd())
	slices.SortFunc(s.entries, func(a, b entry) int { return strings.Compare(a.name, b.name) })
	for _, e := range s.entries {
		s.report.Entries++
		if e.mount || e.firmlink {
			s.record(childPath(path, e.name), "boundary", "mount point or firmlink")
			current.Incomplete = current.Incomplete || s.opts.BoundaryIsIncomplete
			continue
		}
		if e.errno != 0 || e.statNeeded {
			e = statEntry(fd, e.name)
			s.report.FallbackEntries++
			if e.errno != 0 {
				s.note(childPath(path, e.name), e.errno)
				current.Incomplete = true
				continue
			}
		}
		if e.kind == kindDir {
			dirs = append(dirs, e)
			continue
		}
		current.Modified = max(current.Modified, e.modified)
		fileCategory := current.Category
		if e.kind == kindLink {
			s.report.Symlinks++
		}
		if e.links > 1 && e.inode != 0 {
			if _, ok := s.seenLinks[e.inode]; ok {
				s.report.HardLinks++
				continue
			}
			s.seenLinks[e.inode] = struct{}{}
			// A link outside the scanned tree can keep all blocks alive.
			e.size.Private, e.size.PrivateCoverage = 0, 0
		}
		if e.kind == kindFile {
			fileCategory = fileRule(e.name, fileCategory)
			s.rankFile(path, e, fileCategory)
		}
		current.Size.add(e.size)
		s.account(fileCategory, e.size)
	}
	clear(s.entries)
	s.children[depth] = dirs
	for _, e := range dirs {
		child := childPath(path, e.name)
		next, err := openDir(fd, e.name)
		if err != nil {
			s.note(child, err)
			current.Incomplete = true
			continue
		}
		st := syscall.Stat_t{}
		err = statOpenDirectory(next, &st)
		if err != nil || st.Dev == s.device && e.inode != 0 && st.Ino != e.inode {
			next.Close()
			if err == nil {
				err = syscall.ESTALE
			}
			s.note(child, err)
			current.Incomplete = true
			continue
		}
		if st.Dev != s.device {
			next.Close()
			s.record(child, "boundary", "different filesystem")
			current.Incomplete = current.Incomplete || s.opts.BoundaryIsIncomplete
			continue
		}
		e.size = bytesUsed{Allocated: st.Blocks * 512, Logical: st.Size}
		e.modified = st.Mtimespec.Sec
		sum, err := s.walk(next, fd, e.name, child, depth+1, current.Category, e)
		next.Close()
		if err != nil {
			return item{}, err
		}
		current.Size.add(sum.Size)
		current.Modified = max(current.Modified, sum.Modified)
		current.Incomplete = current.Incomplete || sum.Incomplete
	}
	clear(dirs)
	if depth > 0 && depth <= s.opts.Depth {
		s.report.Dirs = append(s.report.Dirs, current)
	}
	if current.Action != "" && current.Size.Allocated >= s.opts.MinBytes {
		s.report.Candidates = append(s.report.Candidates, current)
	}
	return current, nil
}

func (s *scanner) classifyMarkers(dir *os.File, current *item) {
	var cacheTag, rustc bool
	for _, e := range s.entries {
		if e.kind != kindFile {
			continue
		}
		switch e.name {
		case ".git":
			if linkedCheckout(dir) {
				current.Category, current.Action = "Git worktrees", "worktree"
			}
		case "CACHEDIR.TAG":
			cacheTag = true
		case ".rustc_info.json":
			rustc = true
		}
	}
	if cacheTag && current.Action == "" && (current.Category == "Projects" ||
		current.Category == "Git worktrees" || current.Category == "Home files") && taggedCache(dir) {
		current.Category, current.Action = "Project builds and dependencies", "build"
		if rustc {
			current.Category, current.Action = "Cargo build outputs", "cargo-build"
		}
	}
}

func (s *scanner) fallback(parent int, name string) ([]entry, error) {
	dir, err := openDir(parent, name)
	if err != nil {
		return s.entries, err
	}
	defer dir.Close()
	clear(s.entries)
	return readFallback(s.ctx, dir, s.entries[:0])
}

func childPath(parent, name string) string {
	if parent == "/" {
		return "/" + name
	}
	return parent + "/" + name
}

func (s *scanner) rankFile(parent string, e entry, category string) {
	allocated := s.files.accepts(e.size, s.opts.MinBytes)
	logical := s.logicalFiles.accepts(e.size, s.opts.MinBytes)
	action := fileAction(e.name, category)
	candidate := action != "" && e.size.Allocated >= s.opts.MinBytes
	if !allocated && !logical && !candidate {
		return
	}
	it := item{Path: childPath(parent, e.name), Size: e.size, Modified: e.modified, Category: category, Action: action}
	if allocated {
		s.files.add(it)
	}
	if logical {
		s.logicalFiles.add(it)
	}
	if candidate {
		s.report.Candidates = append(s.report.Candidates, it)
	}
}
