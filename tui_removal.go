package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
)

type tuiRemovalTarget struct {
	path      string
	info      os.FileInfo
	size      bytesUsed
	category  string
	action    string
	modified  int64
	vmStorage bool
	failure   string
	// note and added come from queue.json; an agent's queue add sets note.
	note  string
	added time.Time
}

type tuiRemoval struct {
	targets []tuiRemovalTarget
	typed   string
	lines   []string
	offset  int
	// selected is set when the preview holds only the rows picked in Queue.
	selected bool
}

type tuiMarkMode uint8

const (
	markAll tuiMarkMode = iota
	markOne
	markAndReview
)

type tuiMarked struct {
	targets []tuiRemovalTarget
	skipped int
	first   error
	review  bool
}

type tuiRemovalResult struct {
	target tuiRemovalTarget
	err    error
}

type tuiRemoved struct {
	results   []tuiRemovalResult
	available *int64
	stopped   bool
}

func (m *tuiModel) canMark() bool {
	return m.report != nil && (m.tab >= browseTab && m.tab <= cleanupTab || m.tab == findTab)
}

func removalTarget(it item, home string, explicit bool) (tuiRemovalTarget, error) {
	switch it.Action {
	case "worktree", "simulator-devices", "simulator-runtimes":
		return tuiRemovalTarget{}, errors.New(actionAdvice[it.Action])
	case "vm-storage":
		if !explicit {
			return tuiRemovalTarget{}, errors.New("use Space for VM items")
		}
	}
	if it.Incomplete {
		return tuiRemovalTarget{}, errors.New("this item has partial coverage")
	}
	path, info, err := deletionTarget(it.Path, home)
	return tuiRemovalTarget{path: path, info: info, size: it.Size, category: it.Category,
		action: it.Action, modified: it.Modified, vmStorage: it.Action == "vm-storage"}, err
}

func coveringPath[V any](paths map[string]V, path string) string {
	if len(paths) == 0 {
		return ""
	}
	for {
		if _, ok := paths[path]; ok {
			return path
		}
		parent := filepath.Dir(path)
		if parent == path {
			return ""
		}
		path = parent
	}
}

func (m *tuiModel) markSelected(mode tuiMarkMode) tea.Cmd {
	row, ok := m.selected()
	if !ok || !m.canMark() && m.tab != markedTab {
		return nil
	}
	path := localRemovalPath(row.item.Path)
	switch markedPath := coveringPath(m.marked, path); {
	case markedPath == "":
		return m.markRows(m.rows[m.cursor:m.cursor+1], mode)
	case mode == markAndReview:
		m.reviewMarked(markedPath)
	case markedPath == path:
		delete(m.marked, path)
		m.persistQueue()
		m.setStatus(statusInfo, fmt.Sprintf("Unmarked · %d marked", len(m.marked)))
		if m.tab == markedTab {
			m.rebuild()
		}
	default:
		m.setStatus(statusInfo, "Marked folder · "+shortPath(markedPath, m.report.Home))
	}
	return nil
}

func (m *tuiModel) markRows(rows []tuiRow, mode tuiMarkMode) tea.Cmd {
	var items []item
	for _, row := range rows {
		if coveringPath(m.marked, localRemovalPath(row.item.Path)) == "" {
			items = append(items, row.item)
		}
	}
	if len(items) == 0 {
		if len(rows) != 0 {
			m.setStatus(statusInfo, "Already marked or included in a marked folder")
		}
		return nil
	}
	m.loading = "Checking paths to mark"
	ctx, home := m.ctx, m.report.Home
	return func() tea.Msg {
		result := tuiMarked{review: mode == markAndReview}
		for _, it := range items {
			if ctx.Err() != nil {
				break
			}
			target, err := removalTarget(it, home, mode != markAll)
			if err != nil {
				result.skipped++
				if result.first == nil {
					result.first = err
				}
				continue
			}
			result.targets = append(result.targets, target)
		}
		return result
	}
}

func (m *tuiModel) applyMarks(msg tuiMarked) {
	m.loading = ""
	if m.marked == nil {
		m.marked = make(map[string]tuiRemovalTarget)
	}
	added := time.Now().UTC().Truncate(time.Second)
	for _, target := range msg.targets {
		target.added = added
		m.marked[target.path] = target
	}
	for path := range m.marked {
		if coveringPath(m.marked, filepath.Dir(path)) != "" {
			delete(m.marked, path)
		}
	}
	if len(msg.targets) != 0 {
		m.persistQueue()
	}
	count, size := m.queueTotals()
	status, kind := fmt.Sprintf("%d marked · %s queued", count, humanBytes(size.Allocated)), statusGood
	if msg.skipped > 0 {
		status += fmt.Sprintf(" · %d skipped", msg.skipped)
		if len(msg.targets) == 0 {
			status, kind = status+" · "+msg.first.Error(), statusBad
		}
	}
	m.setStatus(kind, status)
	if msg.review && len(msg.targets) != 0 {
		m.reviewMarked(msg.targets[0].path)
	}
}

func (m *tuiModel) reviewMarked(path string) {
	m.openTab(markedTab)
	m.reveal(path)
}

func (m *tuiModel) markedRows(terms []string) []tuiRow {
	rows := m.rows
	for path := range m.picked {
		if _, ok := m.marked[path]; !ok {
			delete(m.picked, path)
		}
	}
	removing := make(map[string]bool, len(m.removing))
	for _, target := range m.removing {
		removing[target.path] = true
	}
	for _, path := range slices.Sorted(maps.Keys(m.marked)) {
		if removing[path] {
			continue
		}
		name := shortPath(path, m.report.Home)
		if len(terms) != 0 && !matchesTerms(name+" "+path, terms) {
			continue
		}
		target := m.marked[path]
		rows = append(rows, tuiRow{
			item: item{Path: path, Size: target.size, Category: target.category, Action: target.action, Modified: target.modified},
			name: name, note: cmp.Or(target.failure, target.note), dir: target.info != nil && target.info.IsDir(),
		})
	}
	// Largest first, so the items worth checking twice lead the list.
	slices.SortStableFunc(rows, func(a, b tuiRow) int {
		if a.item.Size.Allocated != b.item.Size.Allocated {
			return cmp.Compare(b.item.Size.Allocated, a.item.Size.Allocated)
		}
		return strings.Compare(a.name, b.name)
	})
	return rows
}

// confirmDeletion previews deletion of the Queue rows on screen. With
// selected set and rows picked, only the picked rows; otherwise every row
// that matches the filter.
func (m *tuiModel) confirmDeletion(selected bool) {
	rows := m.rows
	if selected && m.pickedCount() > 0 {
		rows = slices.DeleteFunc(slices.Clone(rows), func(row tuiRow) bool { return !m.isPicked(row.item.Path) })
	} else {
		selected = false
	}
	if len(rows) == 0 {
		return
	}
	pending := &tuiRemoval{targets: make([]tuiRemovalTarget, 0, len(rows)), selected: selected}
	for _, row := range rows {
		pending.targets = append(pending.targets, m.marked[row.item.Path])
	}
	m.pendingRemoval = pending
	m.layoutRemoval()
}

func (m *tuiModel) isPicked(path string) bool {
	_, ok := m.picked[path]
	return ok
}

// pickedCount counts the picked rows the filter shows.
func (m *tuiModel) pickedCount() (count int) {
	for _, row := range m.rows {
		if m.isPicked(row.item.Path) {
			count++
		}
	}
	return count
}

func (m *tuiModel) togglePick() {
	row, ok := m.selected()
	if !ok {
		return
	}
	if m.picked == nil {
		m.picked = make(map[string]struct{})
	}
	if m.isPicked(row.item.Path) {
		delete(m.picked, row.item.Path)
	} else {
		m.picked[row.item.Path] = struct{}{}
	}
	m.cursor = min(m.cursor+1, len(m.rows)-1)
	m.clamp()
}

// pickAll selects every row the filter shows, or clears them when all are
// already selected.
func (m *tuiModel) pickAll() {
	if len(m.rows) == 0 {
		return
	}
	all := m.pickedCount() == len(m.rows)
	if m.picked == nil {
		m.picked = make(map[string]struct{})
	}
	for _, row := range m.rows {
		if all {
			delete(m.picked, row.item.Path)
		} else {
			m.picked[row.item.Path] = struct{}{}
		}
	}
}

// unqueuePicked takes the picked rows out of the Queue, or the row under the
// cursor when none are picked. Nothing is deleted.
func (m *tuiModel) unqueuePicked() {
	var paths []string
	for _, row := range m.rows {
		if m.isPicked(row.item.Path) {
			paths = append(paths, row.item.Path)
		}
	}
	if len(paths) == 0 {
		row, ok := m.selected()
		if !ok {
			return
		}
		paths = []string{row.item.Path}
	}
	for _, path := range paths {
		delete(m.marked, path)
		delete(m.picked, path)
	}
	m.persistQueue()
	m.rebuild()
	m.clamp()
	count, size := m.queueTotals()
	m.setStatus(statusInfo, fmt.Sprintf("Removed %d from Queue · %d marked · %s queued", len(paths), count, humanBytes(size.Allocated)))
}

func (m *tuiModel) removalKey(msg tea.KeyPressMsg) tea.Cmd {
	pending := m.pendingRemoval
	key := msg.String()
	if key == "esc" {
		m.pendingRemoval = nil
		return nil
	}
	page := m.removalPage()
	last := max(0, len(pending.lines)-page)
	if moveCursor(key, &pending.offset, last+1, page) {
		pending.offset = max(0, min(pending.offset, last))
		return nil
	}
	switch key {
	case "backspace":
		runes := []rune(pending.typed)
		pending.typed = string(runes[:max(0, len(runes)-1)])
		return nil
	case "enter":
		if pending.typed != "delete" {
			return nil
		}
	default:
		if len(pending.typed)+len(msg.Text) <= len("delete") {
			pending.typed += msg.Text
		}
		return nil
	}
	if m.width < 42 || m.height < 11 {
		return nil
	}
	m.pendingRemoval = nil
	// Deletion runs in the background, alongside a scan when one is running.
	// Browsing and marking keep working; a second deletion waits until this
	// one reports back.
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancelRemoval, m.removalStarted = cancel, time.Now()
	m.removalDone, m.removing = &atomic.Int64{}, pending.targets
	for _, target := range pending.targets {
		delete(m.picked, target.path)
	}
	m.rebuild()
	m.clamp()
	home, root, history, done := m.report.Home, m.root, m.history, m.removalDone
	return func() tea.Msg { return removeTargets(ctx, pending, home, root, history, done) }
}

func removeTargets(ctx context.Context, pending *tuiRemoval, home, root, history string, done *atomic.Int64) tuiRemoved {
	var result tuiRemoved
	var changed bool
	for _, target := range pending.targets {
		if ctx.Err() != nil {
			break
		}
		entry := tuiRemovalResult{target: target, err: deleteConfirmed(ctx, target.path, home, history, target.info)}
		result.results = append(result.results, entry)
		changed = changed || entry.err == nil
		done.Add(1)
	}
	result.stopped = ctx.Err() != nil
	if changed {
		if capacity, err := fsSpace(root); err == nil {
			result.available = &capacity.Available
		}
	}
	return result
}

// applyRemovals updates the loaded report in place instead of scanning again:
// removed paths leave every view and their saved sizes come off each ancestor
// folder, the category and the scan total. Press r for a fresh scan.
func (m *tuiModel) applyRemovals(msg tuiRemoved) tea.Cmd {
	m.cancelRemoval()
	m.cancelRemoval, m.removalDone, m.removing = nil, nil, nil
	var succeeded, failed int
	var freed int64
	var removed []tuiRemovalTarget
	for _, entry := range msg.results {
		path := entry.target.path
		if entry.err != nil {
			failed++
			if target, ok := m.marked[path]; ok {
				target.failure = entry.err.Error()
				m.marked[path] = target
			}
		} else {
			succeeded++
			freed += entry.target.size.Allocated
			removed = append(removed, entry.target)
		}
	}
	// A report that arrived after this deletion began came from a scan that
	// overlapped it.
	unsure := m.hideRemoved(removed, !m.reportAt.Before(m.removalStarted), msg.available)
	if m.scanning {
		m.removedDuringScan = append(m.removedDuringScan, removed...)
	}
	for path := range m.marked {
		if coveringPath(m.removed, path) != "" {
			delete(m.marked, path)
		}
	}
	m.persistQueue()
	m.rebuild()
	status, kind := fmt.Sprintf("Deleted %d · %s", succeeded, humanBytes(freed)), statusGood
	if failed != 0 {
		status, kind = status+fmt.Sprintf(" · %d failed", failed), statusBad
	}
	if msg.stopped {
		status += " · stopped"
	}
	if unsure {
		status += " · r rescans for exact totals"
	}
	m.setStatus(kind, status)
	if len(removed) == 0 {
		return nil
	}
	return m.afterDeletion()
}

// tuiReportSaved reports the rewrite of the loaded scan after a deletion.
type tuiReportSaved struct{ err error }

// afterDeletion keeps what was measured before the deletion in step with it:
// the loaded scan is saved again with the deleted items gone and the new free
// space, so the next launch, broomstick scan --from and an agent's queue add
// see it, and Disk and Growth read their figures again.
func (m *tuiModel) afterDeletion() tea.Cmd {
	var cmds []tea.Cmd
	if m.reportPath != "" && m.report != nil {
		path, report := m.reportPath, m.report
		cmds = append(cmds, func() tea.Msg { return tuiReportSaved{replaceScan(path, report)} })
	}
	m.diagnostics = nil
	if m.tab == diskTab {
		cmds = append(cmds, m.loadTab())
	}
	if m.growthLoaded {
		m.growthLoaded = false
		cmds = append(cmds, m.loadHistory())
	}
	return tea.Batch(cmds...)
}

// hideRemoved takes deleted paths out of every view and their sizes off the
// report. With overlapped set the report came from a scan that ran during the
// deletion, so only paths the report lists are subtracted: a listed path was
// counted, an unlisted one may or may not have been. It reports whether any
// size was left in place.
func (m *tuiModel) hideRemoved(removed []tuiRemovalTarget, overlapped bool, available *int64) (unsure bool) {
	if m.removed == nil {
		m.removed = make(map[string]struct{})
	}
	// A path deleted earlier in this session was recreated after the report
	// was made, so the report never counted it.
	removed = slices.DeleteFunc(slices.Clone(removed), func(target tuiRemovalTarget) bool {
		return coveringPath(m.removed, target.path) != ""
	})
	for _, target := range removed {
		m.removed[target.path] = struct{}{}
	}
	if overlapped && m.report != nil {
		listed := make(map[string]bool)
		for _, list := range [][]item{m.report.Dirs, m.report.Files, m.report.LogicalFiles} {
			for _, it := range list {
				listed[localRemovalPath(it.Path)] = true
			}
		}
		removed = slices.DeleteFunc(slices.Clone(removed), func(target tuiRemovalTarget) bool {
			unsure = unsure || !listed[target.path]
			return !listed[target.path]
		})
	}
	m.subtractRemoved(removed, available)
	return unsure
}

func (m *tuiModel) subtractRemoved(removed []tuiRemovalTarget, available *int64) {
	if m.report == nil {
		return
	}
	// Copy on write: background history and growth loads may still read the
	// previous report.
	deleted := make([]item, 0, len(removed))
	for _, target := range removed {
		deleted = append(deleted, item{Path: target.path, Size: target.size, Category: target.category})
		for _, dirs := range m.index {
			subtractFromAncestors(dirs, target)
		}
	}
	m.report = withoutDeleted(m.report, deleted, m.removed, available)
}

func subtractFromAncestors(dirs []item, target tuiRemovalTarget) {
	for i := range dirs {
		if _, ok := relativeWithin(localRemovalPath(dirs[i].Path), target.path); ok {
			dirs[i].Size.subtract(target.size)
		}
	}
}

// syncQueue loads queue.json when it changed since the TUI last read or wrote
// it, which is how items an agent queues with broomstick queue add show up
// in an open TUI. Entries that no longer pass the marking checks are dropped.
func (m *tuiModel) syncQueue() {
	if m.history == "" || m.report == nil {
		return
	}
	var mod time.Time
	if info, err := os.Stat(filepath.Join(m.history, queueName)); err == nil {
		mod = info.ModTime()
	}
	if mod.Equal(m.queueMod) {
		return
	}
	m.queueMod = mod
	entries, err := loadQueue(m.history)
	if err != nil {
		m.setStatus(statusBad, err.Error())
		return
	}
	next := make(map[string]tuiRemovalTarget, len(entries))
	var added int
	for _, e := range entries {
		if target, ok := m.marked[e.Path]; ok {
			target.note = e.Note
			next[e.Path] = target
			continue
		}
		target, err := removalTarget(e.item, m.report.Home, true)
		if err != nil {
			continue
		}
		target.note, target.added = e.Note, e.AddedAt
		next[target.path] = target
		added++
	}
	m.marked = next
	if len(next) != len(entries) {
		m.persistQueue()
	}
	if added > 0 {
		count, size := m.queueTotals()
		m.setStatus(statusGood, fmt.Sprintf("Queue updated · %d marked · %s queued", count, humanBytes(size.Allocated)))
	}
	if m.tab == markedTab {
		m.rebuild()
	}
}

// persistQueue writes the marked paths to queue.json, so the Queue survives
// a restart and broomstick queue list sees what the TUI marked.
func (m *tuiModel) persistQueue() {
	if m.history == "" {
		return
	}
	entries := make([]queueEntry, 0, len(m.marked))
	for _, t := range m.marked {
		entries = append(entries, queueEntry{
			item: item{Path: t.path, Size: t.size, Category: t.category, Action: t.action, Modified: t.modified},
			Note: t.note, AddedAt: t.added,
		})
	}
	if err := saveQueue(m.history, entries); err != nil {
		m.setStatus(statusBad, "Queue not saved · "+err.Error())
		return
	}
	if info, err := os.Stat(filepath.Join(m.history, queueName)); err == nil {
		m.queueMod = info.ModTime()
	}
}
