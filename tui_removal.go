package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	tea "charm.land/bubbletea/v2"
)

type tuiRemovalTarget struct {
	path      string
	info      os.FileInfo
	size      bytesUsed
	vmStorage bool
	failure   string
}

type tuiRemoval struct {
	targets          []tuiRemovalTarget
	permanent, batch bool
	typed            string
	lines            []string
	offset           int
}

type tuiMarked struct {
	targets []tuiRemovalTarget
	skipped int
	first   error
}

type tuiRemovalResult struct {
	path, destination string
	err               error
}

type tuiRemoved struct {
	results                   []tuiRemovalResult
	available                 *int64
	permanent, batch, stopped bool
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
	path, info, err := trashTarget(it.Path, home)
	return tuiRemovalTarget{path: path, info: info, size: it.Size, vmStorage: it.Action == "vm-storage"}, err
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

func (m *tuiModel) toggleMark() tea.Cmd {
	row, ok := m.selected()
	if !ok || !m.canMark() && m.tab != markedTab {
		return nil
	}
	path := localRemovalPath(row.item.Path)
	if _, marked := m.marked[path]; marked {
		delete(m.marked, path)
		m.status = fmt.Sprintf("%d marked", len(m.marked))
		if m.tab == markedTab {
			m.rebuild()
		}
		return nil
	}
	if folder := coveringPath(m.marked, filepath.Dir(path)); folder != "" {
		m.status = "Marked folder · " + shortPath(folder, m.report.Home)
		return nil
	}
	return m.markRows(m.rows[m.cursor:m.cursor+1], true)
}

func (m *tuiModel) markRows(rows []tuiRow, explicit bool) tea.Cmd {
	var items []item
	for _, row := range rows {
		if coveringPath(m.marked, localRemovalPath(row.item.Path)) == "" {
			items = append(items, row.item)
		}
	}
	if len(items) == 0 {
		if len(rows) != 0 {
			m.status = "Already marked or included in a marked folder"
		}
		return nil
	}
	m.loading = "Checking paths to mark"
	ctx, home := m.ctx, m.report.Home
	return func() tea.Msg {
		var result tuiMarked
		for _, it := range items {
			if ctx.Err() != nil {
				break
			}
			target, err := removalTarget(it, home, explicit)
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
	for _, target := range msg.targets {
		m.marked[target.path] = target
	}
	for path := range m.marked {
		if coveringPath(m.marked, filepath.Dir(path)) != "" {
			delete(m.marked, path)
		}
	}
	m.status = fmt.Sprintf("%d marked", len(m.marked))
	if msg.skipped > 0 {
		m.status += fmt.Sprintf(" · %d skipped", msg.skipped)
		if len(msg.targets) == 0 {
			m.status += " · " + msg.first.Error()
		}
	}
}

func (m *tuiModel) markedRows() []tuiRow {
	rows := m.rows
	for _, path := range slices.Sorted(maps.Keys(m.marked)) {
		target := m.marked[path]
		rows = append(rows, tuiRow{
			item: item{Path: path, Size: target.size},
			name: shortPath(path, m.report.Home), note: target.failure,
		})
	}
	return rows
}

func (m *tuiModel) confirmSelection(permanent bool) {
	if m.report == nil {
		return
	}
	pending := &tuiRemoval{permanent: permanent, batch: m.tab == markedTab}
	if pending.batch {
		for _, row := range m.rows {
			pending.targets = append(pending.targets, m.marked[row.item.Path])
		}
	} else if m.tab >= browseTab && m.tab <= cleanupTab {
		row, ok := m.selected()
		if !ok {
			return
		}
		target, err := removalTarget(row.item, m.report.Home, true)
		if err != nil {
			m.status = err.Error()
			return
		}
		pending.targets = []tuiRemovalTarget{target}
	}
	if len(pending.targets) != 0 {
		m.pendingRemoval = pending
		m.layoutRemoval()
	}
}

func (m *tuiModel) removalKey(msg tea.KeyPressMsg) tea.Cmd {
	pending := m.pendingRemoval
	key := msg.String()
	if key == "esc" || !pending.permanent && key == "n" {
		m.pendingRemoval = nil
		return nil
	}
	page := m.removalPage()
	last := max(0, len(pending.lines)-page)
	if moveCursor(key, &pending.offset, last+1, page) {
		pending.offset = max(0, min(pending.offset, last))
		return nil
	}
	if pending.permanent {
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
	} else if key != "y" {
		return nil
	}
	if m.width < 42 || m.height < 11 || !pending.batch && len(pending.lines) > page {
		return nil
	}
	m.pendingRemoval = nil
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancelRemoval = cancel
	m.loading = "Moving to Trash"
	if pending.permanent {
		m.loading = "Deleting"
	}
	if pending.batch {
		m.loading += fmt.Sprintf(" · %d items", len(pending.targets))
	}
	home, root := m.report.Home, m.root
	return func() tea.Msg { return removeTargets(ctx, pending, home, root) }
}

func removeTargets(ctx context.Context, pending *tuiRemoval, home, root string) tuiRemoved {
	result := tuiRemoved{permanent: pending.permanent, batch: pending.batch}
	var changed bool
	for _, target := range pending.targets {
		if ctx.Err() != nil {
			break
		}
		entry := tuiRemovalResult{path: target.path}
		if pending.permanent {
			entry.err = deleteConfirmed(ctx, target.path, home, target.info)
		} else {
			path, current, err := trashTarget(target.path, home)
			if err == nil && !os.SameFile(current, target.info) {
				err = errors.New("path changed since it was selected")
			}
			if err == nil {
				err = ctx.Err()
			}
			if err == nil {
				entry.destination, err = moveToTrash(path)
			}
			entry.err = err
		}
		result.results = append(result.results, entry)
		changed = changed || entry.err == nil
	}
	result.stopped = ctx.Err() != nil
	if changed {
		if capacity, err := fsSpace(root); err == nil {
			result.available = &capacity.Available
		}
	}
	return result
}

func (m *tuiModel) applyRemovals(msg tuiRemoved) tea.Cmd {
	m.loading = ""
	m.cancelRemoval()
	m.cancelRemoval = nil
	if m.removed == nil {
		m.removed = make(map[string]struct{})
	}
	var succeeded, failed int
	for _, entry := range msg.results {
		if entry.err != nil {
			failed++
			if target, ok := m.marked[entry.path]; ok {
				target.failure = entry.err.Error()
				m.marked[entry.path] = target
			}
		} else {
			succeeded++
			m.removed[entry.path] = struct{}{}
		}
	}
	for path := range m.marked {
		if coveringPath(m.removed, path) != "" {
			delete(m.marked, path)
		}
	}
	if msg.available != nil {
		m.freeAfterRemoval = msg.available
	}
	m.rebuild()
	if !msg.batch && len(msg.results) != 0 {
		entry := msg.results[0]
		switch {
		case entry.err != nil:
			m.status = entry.err.Error()
		case msg.permanent:
			m.status = "Deleted " + entry.path
		default:
			m.status = "Moved to " + entry.destination
		}
	} else {
		verb := "Moved to Trash"
		if msg.permanent {
			verb = "Deleted"
		}
		m.status = fmt.Sprintf("%s %d", verb, succeeded)
		if failed != 0 {
			m.status += fmt.Sprintf(" · %d failed", failed)
		}
		if msg.stopped {
			m.status += " · stopped"
		}
	}
	if succeeded != 0 {
		return m.refreshScan(true)
	}
	return nil
}
