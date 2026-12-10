package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
)

type tuiTab int

const (
	overviewTab tuiTab = iota
	browseTab
	filesTab
	cleanupTab
	growthTab
	apfsTab
	findTab
	coverageTab
	markedTab
	chartsTab
)

var tuiTabs = [...]string{"Overview", "Browse", "Files", "Cleanup", "Growth", "APFS", "Find", "Coverage", "Pending Deletion", "Charts"}
var tuiSorts = []string{"Private", "Allocated", "Logical"}

type tuiRow struct {
	item       item
	name, note string
	dir        bool
	change     int64
}

type tuiModel struct {
	ctx                                       context.Context
	root, from, history                       string
	report                                    *scanReport
	problems                                  []problem
	index                                     map[string][]item
	direct                                    map[string][]item
	path                                      string
	tab                                       tuiTab
	width, height, cursor, offset, sort, days int
	filter                                    string
	findCategory                              string
	filtering                                 bool
	rows                                      []tuiRow
	loading, status                           string
	scanCount                                 *atomic.Int64
	marked                                    map[string]tuiRemovalTarget
	pendingRemoval                            *tuiRemoval
	cancelRemoval                             context.CancelFunc
	removalDone                               *atomic.Int64
	removalTotal                              int
	removed                                   map[string]struct{}
	freeAfterRemoval                          *int64
	delta                                     *scanDelta
	diagnostics                               *doctorReport
	growthLoaded                              bool
	baselines                                 []tuiBaseline
	baselinePath                              string
	pickingBaseline                           bool
	baselineCursor, baselineOffset            int
	help                                      bool
	helpOffset, textOffset                    int
	// Charts treemap: the selected top-level box, the drawn grid and the
	// chart lines where the grid and its size list start.
	chartSel, chartMapLine, chartLegendLine int
	chartMap                                *treemapGrid
	chartNodes                              []treemapNode
	chartTotal                              int64
}

type tuiLoaded struct {
	report *scanReport
	err    error
}
type tuiFolder struct {
	path, reveal string
	dirs, files  []item
	problems     []problem
	err          error
}
type tuiRootFiles struct {
	report *scanReport
	files  []item
}
type tuiDoctor struct {
	report *doctorReport
	err    error
}
type tuiGrowth struct {
	report *scanDelta
	path   string
	err    error
}
type tuiHistoryLoaded struct {
	baselines []tuiBaseline
	growth    tuiGrowth
}
type tuiTick time.Time

func newTUI(ctx context.Context, root, from, history string) *tuiModel {
	return &tuiModel{
		ctx: ctx, root: root, from: from, history: history, width: 88, height: 25,
		path: root, tab: overviewTab, loading: "Loading scan", scanCount: &atomic.Int64{},
	}
}

func runTUI(ctx context.Context, args []string, out, stderr io.Writer) error {
	flags := newFlags("tui", "disk-audit tui [options]", stderr)
	root := flags.String("root", defaultRoot(), "directory for fresh scans")
	from := flags.String("from", "", "start from a saved scan")
	if err := parseFlags(flags, args, 0); err != nil {
		return err
	}
	output, ok := out.(*os.File)
	if !ok || !terminal(output) || !terminal(os.Stdin) {
		return errors.New("the TUI requires an interactive terminal. Use disk-audit scan for text output")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	canonical, err := canonicalDir(*root)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	model := newTUI(ctx, canonical, *from, filepath.Join(home, "Library", "Application Support", "disk-audit"))
	_, err = tea.NewProgram(model, tea.WithInput(os.Stdin),
		tea.WithOutput(output), tea.WithContext(ctx)).Run()
	return err
}

func interactive(out io.Writer) bool {
	f, ok := out.(*os.File)
	return ok && terminal(f) && terminal(os.Stdin) && os.Getenv("TERM") != "dumb"
}

func (m *tuiModel) Init() tea.Cmd {
	ctx, root, from, history, count := m.ctx, m.root, m.from, m.history, m.scanCount
	return tea.Batch(tickTUI(), func() tea.Msg {
		if from != "" {
			report, err := loadScan(from)
			return tuiLoaded{report: report, err: err}
		}
		if previous := latestScan(history, root); previous != nil {
			return tuiLoaded{report: previous}
		}
		return refreshReport(ctx, history, tuiScanOptions(root, count))
	})
}

func tickTUI() tea.Cmd {
	return tea.Tick(400*time.Millisecond, func(t time.Time) tea.Msg { return tuiTick(t) })
}

func tuiScanOptions(root string, count *atomic.Int64) scanOptions {
	return scanOptions{Root: root, Depth: 7, Top: 50, MinBytes: 32_000_000,
		Progress: func(entries int64, _ string) { count.Store(entries) }}
}

func refreshReport(ctx context.Context, history string, opts scanOptions) tuiLoaded {
	if opts.Home == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return tuiLoaded{err: err}
		}
		opts.Home = home
	}
	if info, err := inspectDisk(ctx, opts.Root); err == nil {
		opts.VolumeID = info.VolumeUUID
	}
	report, err := scan(ctx, opts)
	if err != nil {
		return tuiLoaded{err: err}
	}
	if err := os.MkdirAll(history, 0700); err != nil {
		return tuiLoaded{report: report, err: err}
	}
	path := filepath.Join(history, "scan-"+report.Started.Format("2006-01-02-150405.000")+".json.gz")
	return tuiLoaded{report: report, err: saveScan(path, report)}
}

func (m *tuiModel) refreshScan() tea.Cmd {
	m.loading, m.scanCount = "Scanning", &atomic.Int64{}
	m.diagnostics = nil
	ctx, history, opts := m.ctx, m.history, tuiScanOptions(m.root, m.scanCount)
	if m.report != nil {
		opts.Depth = m.report.Depth
	}
	return func() tea.Msg { return refreshReport(ctx, history, opts) }
}

func (m *tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.clamp()
		m.clampBaseline()
		m.clampScroll()
		if m.pendingRemoval != nil {
			m.layoutRemoval()
		}
	case tuiTick:
		return m, tickTUI()
	case tea.KeyPressMsg:
		return m, m.key(msg)
	case tea.MouseClickMsg:
		return m, m.chartClick(tea.Mouse(msg))
	case tea.MouseWheelMsg:
		m.chartWheel(tea.Mouse(msg))
	case tea.PasteMsg:
		if m.filtering {
			m.setFilter(m.filter + strings.TrimSpace(msg.Content))
		}
	case tuiLoaded:
		m.loading, m.status = "", ""
		if msg.err != nil {
			m.status = msg.err.Error()
		}
		if msg.report != nil {
			m.report, m.root, m.path = msg.report, msg.report.Root, msg.report.Root
			m.problems = slices.Clone(msg.report.Problems)
			m.index, m.direct = make(map[string][]item), make(map[string][]item)
			for _, d := range msg.report.Dirs {
				parent := filepath.Dir(d.Path)
				m.index[parent] = append(m.index[parent], d)
			}
			m.delta, m.growthLoaded, m.baselines, m.baselinePath = nil, false, nil, ""
			m.removed, m.freeAfterRemoval = nil, nil
			m.cursor, m.offset, m.textOffset = 0, 0, 0
			m.rebuild()
			ctx, report := m.ctx, msg.report
			return m, tea.Batch(m.loadTab(), func() tea.Msg {
				files, err := immediateFiles(ctx, report.Root, report.Home)
				if err != nil {
					return nil
				}
				return tuiRootFiles{report, files}
			})
		}
	case tuiRootFiles:
		if m.report != nil && m.report.Root == msg.report.Root && m.report.Started.Equal(msg.report.Started) && m.direct != nil {
			m.direct[msg.report.Root] = msg.files
			if m.tab == browseTab && m.path == m.root {
				row, _ := m.selected()
				m.rebuild()
				m.reveal(row.item.Path)
			}
		}
	case tuiFolder:
		m.loading = ""
		if msg.err != nil {
			m.status = msg.err.Error()
			break
		}
		if msg.dirs != nil {
			m.index[msg.path] = msg.dirs
		}
		m.problems = append(m.problems, msg.problems...)
		m.direct[msg.path] = msg.files
		if m.tab == browseTab && m.path == msg.path {
			m.rebuild()
			m.reveal(msg.reveal)
		} else if m.tab == chartsTab {
			m.path, m.chartSel = msg.path, 0
		} else {
			m.showFolder(msg.path, msg.reveal)
		}
	case tuiDoctor:
		m.loading = ""
		m.diagnostics = msg.report
		if msg.err != nil {
			m.status = msg.err.Error()
		}
		m.clampScroll()
	case tuiHistoryLoaded:
		m.baselines, m.growthLoaded = msg.baselines, msg.growth.err == nil
		m.applyGrowth(msg.growth)
	case tuiGrowth:
		m.applyGrowth(msg)
	case tuiMarked:
		m.applyMarks(msg)
	case tuiRemoved:
		m.applyRemovals(msg)
	}
	return m, nil
}

func (m *tuiModel) key(msg tea.KeyPressMsg) tea.Cmd {
	if msg.Code == tea.KeyLeft || msg.Code == tea.KeyRight {
		return nil
	}
	key := msg.String()
	if key == "ctrl+c" {
		if m.cancelRemoval != nil {
			m.cancelRemoval()
			m.status = "Stopping deletion"
			return nil
		}
		return tea.Quit
	}
	if m.pendingRemoval != nil {
		return m.removalKey(msg)
	}
	if m.help {
		switch key {
		case "?", "esc":
			m.help = false
		case "q":
			if m.cancelRemoval == nil {
				return tea.Quit
			}
		default:
			moveCursor(key, &m.helpOffset, len(tuiHelp), m.overlayPage())
			m.clampScroll()
		}
		return nil
	}
	if m.pickingBaseline {
		return m.baselineKey(key)
	}
	if m.filtering {
		switch key {
		case "enter":
			m.filtering = false
		case "esc":
			m.filtering = false
			m.setFilter("")
		case "backspace":
			runes := []rune(m.filter)
			m.setFilter(string(runes[:max(0, len(runes)-1)]))
		default:
			if msg.Text != "" {
				m.setFilter(m.filter + msg.Text)
			}
		}
		return nil
	}
	if key == "q" && m.cancelRemoval == nil {
		return tea.Quit
	}
	if key == "?" {
		m.help, m.helpOffset = true, 0
		return nil
	}
	if m.loading != "" {
		return nil
	}
	m.status = ""
	if m.tab == chartsTab {
		if cmd, ok := m.chartKey(key); ok {
			return cmd
		}
	}
	if m.tab == apfsTab || m.tab == chartsTab {
		if moveCursor(key, &m.textOffset, len(m.textLines())-m.bodyHeight()+1, m.bodyHeight()) {
			m.clampScroll()
			return nil
		}
	} else if moveCursor(key, &m.cursor, len(m.rows), m.page()) {
		m.clamp()
		return nil
	}
	switch key {
	case "tab", "shift+tab":
		step := 1
		if key == "shift+tab" {
			step = -1
		}
		return m.openTab(tuiTab((int(m.tab) + step + len(tuiTabs)) % len(tuiTabs)))
	case "1", "2", "3", "4", "5", "6":
		return m.openTab(tuiTab(key[0] - '1'))
	case "i", "8":
		return m.openTab(coverageTab)
	case "9":
		return m.openTab(markedTab)
	case "0", "c":
		return m.openTab(chartsTab)
	case "f", "7":
		if m.report != nil {
			m.openTab(findTab)
			m.filtering = true
		}
	case "b":
		if m.tab == growthTab && len(m.baselines) > 0 {
			m.openBaselinePicker()
		}
	case "r":
		if m.cancelRemoval != nil {
			m.status = "Deletion in progress · Ctrl+C stops"
			return nil
		}
		return m.refreshScan()
	case "s":
		if m.tab >= browseTab && m.tab <= cleanupTab || m.tab == findTab {
			row, _ := m.selected()
			m.sort = (m.sort + 1) % len(tuiSorts)
			m.rebuild()
			m.reveal(row.item.Path)
		}
	case "/":
		m.filtering = m.tab >= browseTab && m.tab <= growthTab || m.tab == findTab || m.tab == coverageTab || m.tab == markedTab
	case "esc":
		m.findCategory = ""
		m.setFilter("")
	case "o":
		if m.tab == cleanupTab || m.tab == chartsTab {
			m.days = 7 - m.days
			m.rebuild()
		}
	case "backspace":
		if m.tab == browseTab && m.path != m.root {
			return m.openFolder(filepath.Dir(m.path), m.path)
		}
	case "enter", "p":
		if row, ok := m.selected(); ok {
			if m.tab == overviewTab && key != "p" {
				m.openTab(findTab)
				m.findCategory = row.name
				m.rebuild()
				return nil
			}
			if row.dir && (m.tab == browseTab || m.tab == findTab) && key != "p" {
				return m.openFolder(row.item.Path, "")
			}
			if m.tab == findTab || key == "p" && (m.tab == filesTab || m.tab == cleanupTab) {
				return m.openFolder(filepath.Dir(row.item.Path), row.item.Path)
			}
		}
	case "d":
		if m.tab == markedTab && m.cancelRemoval != nil {
			m.status = "Deletion in progress · Ctrl+C stops"
		} else if m.tab == markedTab {
			m.confirmDeletion()
		} else if m.canMark() {
			return m.markSelected(markAndReview)
		}
	case " ", "space":
		return m.markSelected(markOne)
	case "a":
		if m.canMark() {
			return m.markRows(m.rows, markAll)
		}
	}
	m.clamp()
	return nil
}

func (m *tuiModel) openTab(tab tuiTab) tea.Cmd {
	m.tab, m.cursor, m.offset, m.filter, m.findCategory, m.textOffset = tab, 0, 0, "", "", 0
	m.rebuild()
	m.clampScroll()
	return m.loadTab()
}

func (m *tuiModel) setFilter(value string) {
	m.filter = value
	m.cursor, m.offset = 0, 0
	m.rebuild()
}

func (m *tuiModel) loadTab() tea.Cmd {
	tab := m.tab
	if tab == apfsTab && m.diagnostics == nil {
		m.loading = "Reading APFS diagnostics"
		ctx, root := m.ctx, m.root
		return func() tea.Msg { report, err := doctor(ctx, root); return tuiDoctor{report, err} }
	}
	if (tab == growthTab || tab == chartsTab) && !m.growthLoaded && m.report != nil {
		m.loading = "Reading scan history"
		ctx, history, report := m.ctx, m.history, m.report
		return func() tea.Msg { return loadTUIHistory(ctx, history, report) }
	}
	return nil
}

func (m *tuiModel) openFolder(path, reveal string) tea.Cmd {
	if m.report == nil || path != m.root && !strings.HasPrefix(path, childPath(m.root, "")) {
		return nil
	}
	if _, ok := m.direct[path]; ok {
		m.showFolder(path, reveal)
		return nil
	}
	m.loading = "Reading folder"
	ctx, home := m.ctx, m.report.Home
	indexed := m.index[path] != nil
	return func() tea.Msg {
		files, err := immediateFiles(ctx, path, home)
		if err != nil || indexed {
			return tuiFolder{path: path, reveal: reveal, files: files, err: err}
		}
		scoped, err := scan(ctx, scanOptions{Root: path, Home: home, Depth: 1, MinBytes: 32_000_000})
		if err != nil {
			return tuiFolder{err: err}
		}
		return tuiFolder{path: path, reveal: reveal, dirs: scoped.Dirs, files: files, problems: scoped.Problems}
	}
}

func (m *tuiModel) showFolder(path, reveal string) {
	m.path, m.tab, m.cursor, m.offset, m.filter, m.findCategory = path, browseTab, 0, 0, "", ""
	m.rebuild()
	m.reveal(reveal)
}

func (m *tuiModel) reveal(path string) {
	if path == "" {
		return
	}
	if i := slices.IndexFunc(m.rows, func(row tuiRow) bool { return row.item.Path == path }); i >= 0 {
		m.cursor = i
		m.clamp()
	}
}

func immediateFiles(ctx context.Context, path, home string) ([]item, error) {
	dir, err := openDir(atCurrent, path)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := readBulk(ctx, dir, make([]byte, 64<<10), nil)
	if errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EINVAL) {
		next, openErr := openDir(atCurrent, path)
		if openErr != nil {
			return nil, openErr
		}
		defer next.Close()
		entries, err = readFallback(ctx, next, nil)
	}
	if err != nil {
		return nil, err
	}
	category := rootCategory(makeRules(home), alias(path), home)
	var files []item
	for _, e := range entries {
		if e.statNeeded || e.errno != 0 {
			e = statEntry(int(dir.Fd()), e.name)
		}
		if e.kind != kindFile || e.errno != 0 {
			continue
		}
		file := item{Path: childPath(path, e.name), Size: e.size, Modified: e.modified}
		if fileAction(e.name, fileRule(e.name, category)) == "vm-storage" {
			file.Action = "vm-storage"
		}
		files = append(files, file)
	}
	return files, nil
}

func (m *tuiModel) selected() (tuiRow, bool) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return tuiRow{}, false
	}
	return m.rows[m.cursor], true
}

func (m *tuiModel) rebuild() {
	clear(m.rows)
	m.rows = m.rows[:0]
	if m.report == nil {
		return
	}
	query := strings.ToLower(m.filter)
	terms := strings.Fields(query)
	appendItem := func(it item, name string, dir bool) {
		if coveringPath(m.removed, localRemovalPath(it.Path)) != "" {
			return
		}
		advice := actionAdvice[it.Action]
		if m.tab == findTab {
			if (m.findCategory != "" && it.Category != m.findCategory) ||
				!matchesTerms(name+" "+it.Path+" "+it.Category, terms) {
				return
			}
		} else if query != "" && !strings.Contains(strings.ToLower(it.Path+" "+it.Category+" "+it.Action), query) {
			return
		}
		m.rows = append(m.rows, tuiRow{item: it, name: name, note: advice, dir: dir})
	}
	switch m.tab {
	case browseTab:
		for _, d := range m.index[m.path] {
			appendItem(d, filepath.Base(d.Path)+"/", true)
		}
		for _, f := range m.direct[m.path] {
			appendItem(f, filepath.Base(f.Path), false)
		}
	case filesTab:
		files := m.report.Files
		if m.sort == 2 {
			files = m.report.LogicalFiles
		}
		for _, f := range files {
			appendItem(f, shortPath(f.Path, m.report.Home), false)
		}
	case cleanupTab:
		for _, it := range planItems(m.report, m.days, len(m.report.Candidates), time.Now(), "", "private") {
			appendItem(it, shortPath(it.Path, m.report.Home), false)
		}
	case growthTab:
		if m.delta != nil {
			for _, c := range m.delta.Dirs {
				if query == "" || strings.Contains(strings.ToLower(c.Name), query) {
					m.rows = append(m.rows, tuiRow{name: shortPath(c.Name, m.report.Home),
						item: item{Path: c.Name, Incomplete: c.Incomplete}, change: c.Change,
						note: humanBytes(c.Before) + " → " + humanBytes(c.After) + " allocated"})
				}
			}
		}
	case overviewTab:
		for category, size := range m.report.Categories {
			if size.Allocated > 0 {
				m.rows = append(m.rows, tuiRow{name: category, item: item{Size: size}})
			}
		}
	case findTab:
		if len(terms) > 0 || m.findCategory != "" {
			for _, d := range m.report.Dirs {
				appendItem(d, shortPath(d.Path, m.report.Home)+"/", true)
			}
			seen := make(map[string]struct{}, len(m.report.Files)+len(m.report.LogicalFiles))
			for _, files := range [][]item{m.report.Files, m.report.LogicalFiles} {
				for _, f := range files {
					if _, ok := seen[f.Path]; !ok {
						seen[f.Path] = struct{}{}
						appendItem(f, shortPath(f.Path, m.report.Home), false)
					}
				}
			}
		}
	case coverageTab:
		for _, p := range m.report.Problems {
			kind := issueLabel(p.Kind)
			if query == "" || strings.Contains(strings.ToLower(p.Path+" "+kind+" "+p.Error), query) {
				m.rows = append(m.rows, tuiRow{name: shortPath(p.Path, m.report.Home), note: p.Error,
					item: item{Path: p.Path, Category: kind}})
			}
		}
	case markedTab:
		m.rows = m.markedRows(terms)
	}
	if m.tab <= cleanupTab || m.tab == findTab {
		sortBy := m.sort
		if m.tab == overviewTab {
			sortBy = 1
		}
		slices.SortStableFunc(m.rows, func(a, b tuiRow) int {
			weights := func(row tuiRow) [3]int64 {
				s := row.item.Size
				return [3]int64{s.Private, s.Allocated, s.Logical}
			}
			aw, bw := weights(a)[sortBy], weights(b)[sortBy]
			if aw == bw {
				return strings.Compare(a.name, b.name)
			}
			if aw > bw {
				return -1
			}
			return 1
		})
	}
	m.clamp()
}

func matchesTerms(text string, terms []string) bool {
	text = strings.ToLower(text)
	for _, term := range terms {
		if !strings.Contains(text, term) {
			return false
		}
	}
	return true
}

func moveCursor(key string, cursor *int, count, page int) bool {
	switch key {
	case "up", "k":
		*cursor--
	case "down", "j":
		*cursor++
	case "pgup":
		*cursor -= page
	case "pgdown":
		*cursor += page
	case "home":
		*cursor = 0
	case "end":
		*cursor = count - 1
	default:
		return false
	}
	return true
}

func clampViewport(cursor, offset *int, count, page int) {
	*cursor = max(0, min(*cursor, count-1))
	*offset = max(0, min(*offset, *cursor, count-page))
	if *cursor >= *offset+page {
		*offset = *cursor - page + 1
	}
}

func (m *tuiModel) clamp() {
	clampViewport(&m.cursor, &m.offset, len(m.rows), m.page())
}

func shortPath(path, home string) string {
	path = alias(path)
	if home != "" {
		if tail, ok := relativeWithin(home, path); ok {
			return "~/" + tail
		}
	}
	return path
}
