package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

type savedScan struct {
	path string
	mod  time.Time
}

func savedScans(dir string) ([]savedScan, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var paths []savedScan
	for _, e := range entries {
		if !e.Type().IsRegular() || strings.HasPrefix(e.Name(), ".") || e.Name() == queueName || !strings.HasSuffix(e.Name(), ".json.gz") && !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if info, err := e.Info(); err == nil {
			paths = append(paths, savedScan{filepath.Join(dir, e.Name()), info.ModTime()})
		}
	}
	return paths, nil
}

func latestScan(history, root string) (string, *scanReport) {
	paths, _ := savedScans(history)
	slices.SortStableFunc(paths, func(a, b savedScan) int { return b.mod.Compare(a.mod) })
	for _, s := range paths {
		if report, err := loadScan(s.path); err == nil && report.Root == root {
			return s.path, report
		}
	}
	return "", nil
}

type tuiBaseline struct {
	path      string
	started   time.Time
	allocated int64
	available int64
}

func loadTUIHistory(ctx context.Context, dir string, current *scanReport) tuiHistoryLoaded {
	scans, err := savedScans(dir)
	if err != nil {
		return tuiHistoryLoaded{growth: tuiGrowth{err: fmt.Errorf("read scan history: %w", err)}}
	}
	var baselines []tuiBaseline
	var newest *scanReport
	var newestPath string
	for _, entry := range scans {
		if err := ctx.Err(); err != nil {
			return tuiHistoryLoaded{growth: tuiGrowth{err: err}}
		}
		report, err := loadScan(entry.path)
		if err != nil || !compatibleScans(report, current) || !report.Started.Before(current.Started) {
			continue
		}
		baselines = append(baselines, tuiBaseline{entry.path, report.Started, report.Total.Allocated, report.Space.Available})
		if newest == nil || report.Started.After(newest.Started) {
			newest, newestPath = report, entry.path
		}
	}
	slices.SortStableFunc(baselines, func(a, b tuiBaseline) int { return b.started.Compare(a.started) })
	result := tuiHistoryLoaded{baselines: baselines}
	if newest != nil {
		result.growth.report, result.growth.err = compareScans(newest, current)
		result.growth.path = newestPath
	}
	return result
}

func (m *tuiModel) applyGrowth(msg tuiGrowth) {
	if msg.err != nil {
		m.setStatus(statusBad, msg.err.Error())
		return
	}
	m.delta, m.baselinePath = msg.report, msg.path
	if m.tab == growthTab {
		m.cursor, m.offset = 0, 0
		m.rebuild()
	}
}

func (m *tuiModel) openBaselinePicker() {
	m.pickingBaseline = true
	m.baselineCursor, m.baselineOffset = 0, 0
	for i, b := range m.baselines {
		if b.path == m.baselinePath {
			m.baselineCursor = i
			break
		}
	}
	m.clampBaseline()
}

func (m *tuiModel) baselineKey(key string) tea.Cmd {
	switch key {
	case "esc", "b":
		m.pickingBaseline = false
	case "q":
		return tea.Quit
	case "enter":
		path := m.baselines[m.baselineCursor].path
		m.pickingBaseline = false
		if path == m.baselinePath {
			return nil
		}
		m.loading = "Reading baseline"
		current := m.report
		return func() tea.Msg {
			before, err := loadScan(path)
			if err != nil {
				return tuiGrowth{err: fmt.Errorf("read baseline: %w", err)}
			}
			if !before.Started.Before(current.Started) {
				return tuiGrowth{err: errors.New("baseline must be older than the current scan")}
			}
			delta, err := compareScans(before, current)
			return tuiGrowth{report: delta, path: path, err: err}
		}
	default:
		moveCursor(key, &m.baselineCursor, len(m.baselines), m.overlayPage())
		m.clampBaseline()
	}
	return nil
}

func (m *tuiModel) clampBaseline() {
	clampViewport(&m.baselineCursor, &m.baselineOffset, len(m.baselines), m.overlayPage())
}
