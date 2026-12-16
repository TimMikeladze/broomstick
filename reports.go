package main

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type change struct {
	Name       string `json:"name"`
	Before     int64  `json:"before_bytes"`
	After      int64  `json:"after_bytes"`
	Change     int64  `json:"change_bytes"`
	Incomplete bool   `json:"incomplete,omitempty"`
}

type scanDelta struct {
	OldScan             time.Time `json:"old_scan"`
	NewScan             time.Time `json:"new_scan"`
	Allocated           change    `json:"allocated"`
	Available           change    `json:"available"`
	Partial             bool      `json:"partial"`
	DifferentBoundaries bool      `json:"different_boundaries"`
	DifferentRules      bool      `json:"different_classification_rules"`
	Categories          []change  `json:"categories"`
	Dirs                []change  `json:"directories"`
}

func compatibleScans(a, b *scanReport) bool {
	return a.Version == b.Version && a.Root == b.Root && a.Home == b.Home &&
		a.VolumeID == b.VolumeID && a.Depth == b.Depth
}

func compareScans(before, after *scanReport) (*scanDelta, error) {
	if !compatibleScans(before, after) {
		return nil, errors.New("scans must use the same version, root, home, volume and directory depth")
	}
	if after.Started.Before(before.Started) {
		return nil, errors.New("give the older scan first")
	}
	changedBoundaries := before.Issues["boundary"] != after.Issues["boundary"]
	partial := changedBoundaries
	for _, r := range []*scanReport{before, after} {
		for key, value := range r.Issues {
			partial = partial || key != "boundary" && value > 0
		}
	}
	delta := &scanDelta{
		OldScan: before.Started, NewScan: after.Started, Partial: partial, DifferentBoundaries: changedBoundaries,
		Allocated: diff("Scanned allocation", before.Total.Allocated, after.Total.Allocated, partial),
		Available: diff("Filesystem free", before.Space.Available, after.Space.Available, false),
	}
	delta.DifferentRules = before.RulesVersion != after.RulesVersion
	if !delta.DifferentRules {
		categories := make(map[string]item, len(before.Categories))
		newCategories := make(map[string]item, len(after.Categories))
		for name, size := range before.Categories {
			categories[name] = item{Size: size}
		}
		for name, size := range after.Categories {
			newCategories[name] = item{Size: size}
		}
		delta.Categories = changes(categories, newCategories, partial, partial)
	}
	dirs := make(map[string]item, len(before.Dirs))
	newDirs := make(map[string]item, len(after.Dirs))
	for _, it := range before.Dirs {
		dirs[it.Path] = it
	}
	for _, it := range after.Dirs {
		newDirs[it.Path] = it
	}
	delta.Dirs = changes(dirs, newDirs, partial, changedBoundaries)
	return delta, nil
}

func diff(name string, before, after int64, incomplete bool) change {
	return change{name, before, after, after - before, incomplete}
}

func changes(before, after map[string]item, partial, allIncomplete bool) []change {
	var result []change
	for name, a := range before {
		b, ok := after[name]
		if (!ok && partial) || a.Size.Allocated == b.Size.Allocated {
			continue
		}
		result = append(result, diff(name, a.Size.Allocated, b.Size.Allocated, allIncomplete || a.Incomplete || b.Incomplete))
	}
	if !partial {
		for name, b := range after {
			if _, ok := before[name]; !ok && b.Size.Allocated != 0 {
				result = append(result, diff(name, 0, b.Size.Allocated, b.Incomplete))
			}
		}
	}
	slices.SortFunc(result, func(a, b change) int {
		aa := max(a.Change, -a.Change)
		bb := max(b.Change, -b.Change)
		if aa == bb {
			return strings.Compare(a.Name, b.Name)
		}
		if aa > bb {
			return -1
		}
		return 1
	})
	return result
}

func planItems(report *scanReport, days, top int, now time.Time, action, rank string) []item {
	cutoff := now.AddDate(0, 0, -days).Unix()
	var items []item
	for _, candidate := range report.Candidates {
		if action != "" && candidate.Action != action ||
			candidate.Size.Allocated == 0 || candidate.Incomplete || (days > 0 && candidate.Modified > cutoff) {
			continue
		}
		items = append(items, candidate)
	}
	// Sort ancestors first so that a child with the same size cannot hide a
	// parent. Preserve distinct actions, such as pruning a project inside a worktree.
	slices.SortFunc(items, func(a, b item) int { return strings.Compare(a.Path, b.Path) })
	selected := make(map[string]string)
	kept := items[:0]
	for _, candidate := range items {
		covered := false
		for parent := filepath.Dir(candidate.Path); parent != "/"; parent = filepath.Dir(parent) {
			if selected[parent] == candidate.Action {
				covered = true
				break
			}
		}
		if !covered {
			selected[candidate.Path] = candidate.Action
			kept = append(kept, candidate)
		}
	}
	sortItems(kept)
	if rank == "private" {
		sortPrivate(kept)
	}
	return kept[:min(top, len(kept))]
}

func saveScan(path string, report *scanReport) error {
	return storeScan(path, report, false)
}

// replaceScan overwrites a saved scan, as after a deletion updates it.
func replaceScan(path string, report *scanReport) error {
	return storeScan(path, report, true)
}

func storeScan(path string, report *scanReport, replace bool) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".broomstick-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	var writer io.Writer = f
	var compressed *gzip.Writer
	if strings.HasSuffix(path, ".gz") {
		compressed = gzip.NewWriter(f)
		writer = compressed
	}
	encodeErr := json.NewEncoder(writer).Encode(report)
	if compressed != nil {
		encodeErr = errors.Join(encodeErr, compressed.Close())
	}
	if encodeErr == nil {
		encodeErr = f.Sync()
	}
	closeErr := f.Close()
	if err := errors.Join(encodeErr, closeErr); err != nil {
		return err
	}
	if replace {
		return os.Rename(f.Name(), path)
	}
	return os.Link(f.Name(), path)
}

// withoutDeleted returns a copy of report with deleted items gone: their
// sizes come off the total, their category and each listed ancestor folder,
// and every list drops paths at or below one in gone. available, when set,
// replaces the measured free space.
func withoutDeleted(report *scanReport, deleted []item, gone map[string]struct{}, available *int64) *scanReport {
	next := *report
	next.Categories = maps.Clone(report.Categories)
	root := localRemovalPath(report.Root)
	for _, it := range deleted {
		path := localRemovalPath(it.Path)
		if _, ok := relativeWithin(root, path); ok {
			next.Total.subtract(it.Size)
		}
		if size, ok := next.Categories[it.Category]; ok {
			size.subtract(it.Size)
			next.Categories[it.Category] = size
		}
	}
	keep := func(list []item) []item {
		out := make([]item, 0, len(list))
		for _, it := range list {
			if coveringPath(gone, localRemovalPath(it.Path)) == "" {
				out = append(out, it)
			}
		}
		return out
	}
	next.Dirs = keep(report.Dirs)
	for i := range next.Dirs {
		for _, it := range deleted {
			if _, ok := relativeWithin(localRemovalPath(next.Dirs[i].Path), localRemovalPath(it.Path)); ok {
				next.Dirs[i].Size.subtract(it.Size)
			}
		}
	}
	next.Files, next.LogicalFiles, next.Candidates = keep(report.Files), keep(report.LogicalFiles), keep(report.Candidates)
	if available != nil {
		next.Space.Available = *available
	}
	return &next
}

func loadScan(path string) (*scanReport, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var reader io.Reader = f
	if strings.HasSuffix(path, ".gz") {
		compressed, err := gzip.NewReader(f)
		if err != nil {
			return nil, err
		}
		defer compressed.Close()
		reader = compressed
	}
	var report scanReport
	decoder := json.NewDecoder(reader)
	if err := decoder.Decode(&report); err != nil {
		return nil, err
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("%s contains trailing data or an invalid checksum", path)
	}
	if report.Version != schemaVersion || !filepath.IsAbs(report.Root) || report.VolumeID == "" {
		return nil, fmt.Errorf("%s is not a supported broomstick scan", path)
	}
	if size, ok := report.Categories["Trash"]; ok {
		home := report.Categories["Home files"]
		home.add(size)
		report.Categories["Home files"] = home
		delete(report.Categories, "Trash")
	}
	report.Candidates = slices.DeleteFunc(report.Candidates, func(it item) bool { return it.Action == "trash" })
	for _, items := range [][]item{report.Dirs, report.Files, report.LogicalFiles, report.Candidates} {
		for i := range items {
			if items[i].Category == "Trash" {
				items[i].Category = "Home files"
			}
			if items[i].Action == "trash" {
				items[i].Action = ""
			}
		}
	}
	return &report, nil
}

func humanBytes(n int64) string {
	const unit = 1000
	if n > -unit && n < unit {
		return fmt.Sprintf("%d B", n)
	}
	value := float64(n)
	for _, label := range []string{"kB", "MB", "GB", "TB", "PB", "EB"} {
		value /= unit
		if value < unit && value > -unit {
			return fmt.Sprintf("%.2f %s", value, label)
		}
	}
	return fmt.Sprintf("%d B", n)
}

func display(path string) string {
	if strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return strconv.QuoteToGraphic(path)
	}
	return path
}

func writeScan(w io.Writer, r *scanReport, top int) {
	fmt.Fprintf(w, "%s scanned in %.2fs\n", display(r.Root), float64(r.ElapsedMillis)/1000)
	fmt.Fprintf(w, "Filesystem available %s of %s\n", humanBytes(r.Space.Available), humanBytes(r.Space.Total))
	fmt.Fprintf(w, "Scanned %s allocated, %s logical across %d entries (%d directories)\n",
		humanBytes(r.Total.Allocated), humanBytes(r.Total.Logical), r.Entries, r.Directories)
	if r.Total.PrivateCoverage > 0 {
		fmt.Fprintf(w, "APFS private %s across %s of measured allocation\n",
			humanBytes(r.Total.Private), humanBytes(r.Total.PrivateCoverage))
	}
	fmt.Fprintf(w, "Bulk %d, fallback stats %d, repeated hard links %d, symlinks %d\n",
		r.BulkEntries, r.FallbackEntries, r.HardLinks, r.Symlinks)

	categories := make([]item, 0, len(r.Categories))
	for name, size := range r.Categories {
		categories = append(categories, item{Path: name, Size: size})
	}
	sortItems(categories)
	writeItems(w, "Categories", categories, top, false)
	writeItems(w, "Directories by allocated size", r.Dirs, top, false)
	if r.Total.PrivateCoverage > 0 {
		privateDirs := slices.Clone(r.Dirs)
		sortPrivate(privateDirs)
		writeItems(w, "Directories by private size", privateDirs, top, false)
	}
	writeItems(w, "Files by allocated size", r.Files, top, false)
	writeItems(w, "Files by logical size", r.LogicalFiles, top, false)
	fmt.Fprintln(w, "\n* Private bytes are measured for individual files. + indicates some allocation has no private measurement.")
	if len(r.Issues) > 0 {
		fmt.Fprintf(w, "\nCoverage   %d access denied, %d changed, %d read errors, %d mount or firmlink boundaries\n",
			r.Issues["permission"], r.Issues["changed"], r.Issues["read"], r.Issues["boundary"])
		for _, p := range r.Problems[:min(5, len(r.Problems))] {
			fmt.Fprintf(w, "  %-10s %s (%s)\n", p.Kind, display(p.Path), display(p.Error))
		}
	}
}

func sortPrivate(items []item) {
	slices.SortStableFunc(items, func(a, b item) int {
		if a.Size.Private > b.Size.Private {
			return -1
		}
		if a.Size.Private < b.Size.Private {
			return 1
		}
		return 0
	})
}

func writeItems(w io.Writer, title string, items []item, top int, showAdvice bool) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(w, "\n%s\n%12s %12s %12s  %s\n", title, "Allocated", "Private*", "Logical", "Path")
	for _, it := range items[:min(top, len(items))] {
		private := "—"
		if it.Size.PrivateCoverage > 0 {
			private = humanBytes(it.Size.Private)
			if it.Size.PrivateCoverage < it.Size.Allocated {
				private += "+"
			}
		}
		suffix := ""
		if it.Incomplete {
			suffix = " [partial]"
		}
		fmt.Fprintf(w, "%12s %12s %12s  %s%s\n", humanBytes(it.Size.Allocated), private,
			humanBytes(it.Size.Logical), display(it.Path), suffix)
		if showAdvice {
			fmt.Fprintf(w, "                                         %s\n", actionAdvice[it.Action])
		}
	}
}

func writeDelta(w io.Writer, delta *scanDelta, top int) {
	fmt.Fprintf(w, "%s to %s\n", delta.OldScan.Format(time.RFC3339), delta.NewScan.Format(time.RFC3339))
	writeChange(w, delta.Available)
	writeChange(w, delta.Allocated)
	if delta.Partial {
		fmt.Fprintln(w, "Coverage is partial. Changes in access or mount boundaries can affect these deltas. Missing paths were omitted.")
	}
	for _, section := range []struct {
		title string
		rows  []change
	}{{"Category changes", delta.Categories}, {"Directory changes", delta.Dirs}} {
		fmt.Fprintln(w, "\n"+section.title)
		if section.title == "Category changes" && delta.DifferentRules {
			fmt.Fprintln(w, "Scans used different classification rules.")
		}
		for _, row := range section.rows[:min(top, len(section.rows))] {
			writeChange(w, row)
		}
	}
}

func writeChange(w io.Writer, d change) {
	value := humanBytes(d.Change)
	if d.Change >= 0 {
		value = "+" + value
	}
	suffix := ""
	if d.Incomplete {
		suffix = " [partial]"
	}
	fmt.Fprintf(w, "%12s  %s%s\n", value, display(d.Name), suffix)
}

func writeDoctor(w io.Writer, r *doctorReport) {
	fmt.Fprintf(w, "%s (%s), available %s of %s\n", display(r.Root),
		r.Filesystem, humanBytes(r.Space.Available), humanBytes(r.Space.Total))
	if c := r.Container; c != nil {
		fmt.Fprintf(w, "\nAPFS %s   %s used / %s total, %s free\n", c.ContainerReference,
			humanBytes(c.CapacityCeiling-c.CapacityFree), humanBytes(c.CapacityCeiling), humanBytes(c.CapacityFree))
		for _, v := range c.Volumes {
			role := strings.Join(v.Roles, ", ")
			if role == "" {
				role = v.Name
			}
			fmt.Fprintf(w, "%10s  %-14s  %-10s", humanBytes(v.CapacityInUse), display(role), v.DeviceIdentifier)
			if v.SnapshotError != "" {
				fmt.Fprintf(w, "  snapshots unavailable (%s)\n", display(v.SnapshotError))
				continue
			}
			fmt.Fprintf(w, "  %d snapshots\n", len(v.Snapshots))
			for _, s := range v.Snapshots {
				fmt.Fprintf(w, "              %s (purgeable %t, limits shrink %t)\n", display(s.SnapshotName), s.Purgeable, s.LimitingContainerShrink)
			}
		}
	}
	fmt.Fprintf(w, "\nOpen unlinked files visible to lsof   %d files, %s logical across mounted volumes\n",
		r.Unlinked.Count, humanBytes(r.Unlinked.LogicalBytes))
	if r.Unlinked.Error != "" {
		fmt.Fprintf(w, "  %s\n", display(r.Unlinked.Error))
	}
	for _, f := range r.Unlinked.Largest[:min(5, len(r.Unlinked.Largest))] {
		fmt.Fprintf(w, "%12s  PID %-7d %s\n", humanBytes(f.LogicalBytes), f.PID, display(f.Path))
	}
	for _, err := range r.Errors {
		fmt.Fprintln(w, display(err))
	}
}
