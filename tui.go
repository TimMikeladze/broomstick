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
	"github.com/charmbracelet/colorprofile"
)

type tuiTab int

// The first barTabs tabs appear in the tab bar in this order and open with
// keys 1 to 9. Find has no slot of its own: it is a search mode of Browse.
const (
	overviewTab tuiTab = iota
	browseTab
	filesTab
	cleanupTab
	growthTab
	chartsTab
	diskTab
	agentsTab
	markedTab
	findTab
)

const barTabs = 9

var tuiTabs = [...]string{"Overview", "Browse", "Files", "Cleanup", "Growth", "Charts", "Disk", "Agents", "Queue", "Find"}
var tuiSorts = []string{"Private", "Allocated", "Logical"}

type tuiRow struct {
	item       item
	name, note string
	dir        bool
	change     int64
	// Find nests results: depth below the top-level row, and how many
	// results sit directly inside this one.
	depth, kids int
}

type statusKind uint8

const (
	statusInfo statusKind = iota
	statusGood
	statusBad
)

type tuiModel struct {
	ctx                                       context.Context
	root, from, history                       string
	noScan                                    bool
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
	statusKind                                statusKind
	statusAt                                  time.Time
	scanCount                                 *atomic.Int64
	scanPath                                  *atomic.Pointer[string]
	scanning                                  bool
	scanStarted                               time.Time
	scanBaseline                              int64
	marked                                    map[string]tuiRemovalTarget
	// picked holds the Queue rows selected with Space, for d and x.
	picked         map[string]struct{}
	queueMod       time.Time
	pendingRemoval *tuiRemoval
	cancelRemoval  context.CancelFunc
	removalDone    *atomic.Int64
	// removing holds the running deletion's targets in the order they are
	// deleted. They leave the Queue list and show as one progress block.
	removing []tuiRemovalTarget
	removed  map[string]struct{}
	// reportAt is when the loaded report arrived and removalStarted when the
	// running deletion began. A report that arrived first cannot have seen
	// the deletion, so its sizes come off exactly.
	reportAt, removalStarted time.Time
	// removedDuringScan holds deletions that finished while a scan ran. The
	// scan may have counted them, so they are taken off its report too.
	removedDuringScan []tuiRemovalTarget
	// reportPath is the saved scan the loaded report came from, rewritten
	// after a deletion. Empty for --from, which is never rewritten.
	reportPath                     string
	delta                          *scanDelta
	diagnostics                    *doctorReport
	diskLoading, historyLoading    bool
	growthLoaded                   bool
	baselines                      []tuiBaseline
	baselinePath                   string
	pickingBaseline                bool
	baselineCursor, baselineOffset int
	help                           bool
	helpOffset, textOffset         int
	palette                        *tuiPalette
	// findRows holds every Find result in tree order, collapsed or not.
	// findOpen holds the expanded results.
	findRows []tuiRow
	findOpen map[string]bool
	// browseMap shows Browse as a treemap instead of a list.
	browseMap bool
	// browseTotal is the allocation of the folder open in Browse, the
	// denominator of the share column.
	browseTotal int64
	// Charts treemap: the selected top-level box, the drawn grid and the
	// chart lines where the grid and its size list start.
	chartSel, chartMapLine, chartLegendLine int
	chartMap                                *treemapGrid
	chartNodes                              []treemapNode
	chartTotal                              int64
	// The pointer's cell in the treemap grid while it hovers over the map.
	hoverX, hoverY int
	hovering       bool
	// plainColor is set when the terminal shows no color, so treemap
	// gutters fall back to box-drawing rules.
	plainColor bool
	// cubeColor is set on a 256-color terminal, so treemap shades are
	// picked from the colors it can show.
	cubeColor bool
	// update is a newer release tag, shown in the title bar.
	update string
}

type tuiLoaded struct {
	report *scanReport
	err    error
	// thenScan starts a fresh scan once the saved report is on screen.
	thenScan bool
	// path is the history file the report was read from or saved to.
	path string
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
	current   *scanReport
	baselines []tuiBaseline
	growth    tuiGrowth
}
type tuiTick time.Time
type tuiUpdate string

func newTUI(ctx context.Context, root, from, history string) *tuiModel {
	return &tuiModel{
		ctx: ctx, root: root, from: from, history: history, width: 88, height: 25,
		path: root, tab: overviewTab, loading: "Opening the latest saved scan", days: 7,
		scanCount: &atomic.Int64{}, scanPath: &atomic.Pointer[string]{},
	}
}

func runTUI(ctx context.Context, args []string, out, stderr io.Writer) error {
	flags := newFlags("tui", "broomstick tui [options]", stderr)
	root := flags.String("root", defaultRoot(), "directory for fresh scans")
	from := flags.String("from", "", "start from a saved scan")
	noScan := flags.Bool("no-scan", false, "open the latest saved scan without scanning again")
	if err := parseFlags(flags, args, 0); err != nil {
		return err
	}
	output, ok := out.(*os.File)
	if !ok || !terminal(output) || !terminal(os.Stdin) {
		return errors.New("the TUI requires an interactive terminal. Use broomstick scan for text output")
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
	history := historyDir(home)
	model := newTUI(ctx, canonical, *from, history)
	model.noScan = *noScan
	sweepTemp(history, time.Now())
	if err := recoverDeletion(history); err != nil {
		model.setStatus(statusBad, err.Error())
	}
	_, err = tea.NewProgram(model, tea.WithInput(os.Stdin),
		tea.WithOutput(output), tea.WithContext(ctx)).Run()
	return err
}

// historyDir is where the TUI saves scans. Scans saved before the rename to
// Broomstick are moved over from the old disk-audit folder on first use.
func historyDir(home string) string {
	support := filepath.Join(home, "Library", "Application Support")
	history := filepath.Join(support, "broomstick")
	if _, err := os.Lstat(history); errors.Is(err, os.ErrNotExist) {
		_ = os.Rename(filepath.Join(support, "disk-audit"), history)
	}
	return history
}

func interactive(out io.Writer) bool {
	f, ok := out.(*os.File)
	return ok && terminal(f) && terminal(os.Stdin) && os.Getenv("TERM") != "dumb"
}

func (m *tuiModel) Init() tea.Cmd {
	return tea.Batch(tickTUI(logoFrameTime), tea.RequestBackgroundColor, m.openReport, m.checkUpdate)
}

func (m *tuiModel) checkUpdate() tea.Msg {
	if !updateChecksEnabled() || m.history == "" {
		return nil
	}
	return tuiUpdate(latestRelease(m.ctx, m.history, time.Now()))
}

// openReport loads --from or the latest saved scan for the root. A saved scan
// is shown at once and, unless --no-scan is set, replaced by a fresh scan.
func (m *tuiModel) openReport() tea.Msg {
	if m.from != "" {
		report, err := loadScan(m.from)
		return tuiLoaded{report: report, err: err}
	}
	if path, previous := latestScan(m.history, m.root); previous != nil {
		return tuiLoaded{report: previous, thenScan: !m.noScan, path: path}
	}
	return tuiFirstScan{}
}

// tuiFirstScan starts the first scan when no saved scan matches the root.
type tuiFirstScan struct{}

// The tick redraws the broom and scan figures. It runs fast while work is
// in progress and slowly otherwise, which also ages out toasts.
func tickTUI(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(t time.Time) tea.Msg { return tuiTick(t) })
}

func (m *tuiModel) busy() bool {
	return m.scanning || m.loading != "" || m.removalDone != nil || m.historyLoading || m.diskLoading
}

func tuiScanOptions(root string, count *atomic.Int64, current *atomic.Pointer[string]) scanOptions {
	return scanOptions{Root: root, Depth: 7, Top: 50, MinBytes: 32_000_000,
		Progress: func(entries int64, path string) {
			count.Store(entries)
			current.Store(&path)
		}}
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
	err = saveScan(path, report)
	if err != nil {
		return tuiLoaded{report: report, err: err}
	}
	pruneScans(history, time.Now())
	return tuiLoaded{report: report, path: path}
}

// refreshScan scans in the background. With a report loaded, every view
// keeps working until the new report replaces it.
func (m *tuiModel) refreshScan() tea.Cmd {
	m.scanning, m.scanStarted = true, time.Now()
	m.scanCount, m.scanPath = &atomic.Int64{}, &atomic.Pointer[string]{}
	m.scanBaseline = 0
	ctx, history, opts := m.ctx, m.history, tuiScanOptions(m.root, m.scanCount, m.scanPath)
	if m.report != nil {
		opts.Depth = m.report.Depth
		m.scanBaseline = m.report.Entries
	}
	return func() tea.Msg { return refreshReport(ctx, history, opts) }
}

func (m *tuiModel) setStatus(kind statusKind, text string) {
	m.status, m.statusKind, m.statusAt = text, kind, time.Now()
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
	case tea.BackgroundColorMsg:
		applyTheme(msg.IsDark())
	case tuiUpdate:
		if newerVersion(string(msg), version) {
			m.update = string(msg)
		}
	case tuiTick:
		m.syncQueue()
		// Toasts last six seconds once the screen is idle.
		// Before the first report the status is the reason there is none.
		if m.report != nil && m.status != "" && !m.statusAt.IsZero() && time.Since(m.statusAt) > 6*time.Second {
			m.status = ""
		}
		if m.busy() {
			return m, tickTUI(logoFrameTime)
		}
		return m, tickTUI(time.Second)
	case tuiFirstScan:
		m.loading = ""
		return m, m.refreshScan()
	case tea.KeyPressMsg:
		// Keys move the selection, so the detail line goes back to it.
		m.hovering = false
		return m, m.key(msg)
	case tea.MouseClickMsg:
		return m, m.chartClick(tea.Mouse(msg))
	case tea.MouseWheelMsg:
		m.chartWheel(tea.Mouse(msg))
	case tea.MouseMotionMsg:
		m.chartHover(tea.Mouse(msg))
	case tea.ColorProfileMsg:
		m.plainColor = msg.Profile <= colorprofile.Ascii
		m.cubeColor = msg.Profile == colorprofile.ANSI256 || msg.Profile == colorprofile.ANSI
	case tea.PasteMsg:
		switch {
		case m.palette != nil:
			m.palette.query += strings.TrimSpace(msg.Content)
			m.palette.cursor = 0
		case m.filtering:
			m.setFilter(m.filter + strings.TrimSpace(msg.Content))
		}
	case tuiLoaded:
		cmd := m.applyLoaded(msg)
		m.syncQueue()
		if msg.thenScan && msg.err == nil && !m.scanning {
			cmd = tea.Batch(cmd, m.refreshScan())
		}
		return m, cmd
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
			m.setStatus(statusBad, msg.err.Error())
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
		m.diskLoading = false
		m.diagnostics = msg.report
		if msg.err != nil {
			m.setStatus(statusBad, msg.err.Error())
		}
		m.clamp()
	case tuiHistoryLoaded:
		if msg.current != nil && (m.report == nil || !msg.current.Started.Equal(m.report.Started)) {
			break
		}
		m.historyLoading = false
		m.baselines, m.growthLoaded = msg.baselines, msg.growth.err == nil
		m.applyGrowth(msg.growth)
	case tuiGrowth:
		m.loading = ""
		m.applyGrowth(msg)
	case tuiMarked:
		m.applyMarks(msg)
	case tuiRemoved:
		return m, m.applyRemovals(msg)
	case tuiReportSaved:
		if msg.err != nil {
			m.setStatus(statusBad, "Saved scan not updated · "+msg.err.Error())
		}
	case tuiActionDone:
		m.applyAction(msg)
		if msg.fallback != "" {
			return m, tea.SetClipboard(msg.fallback)
		}
	}
	return m, nil
}

// applyLoaded installs a new report. After a rescan the open view, folder and
// selected row stay put when the new report still has them.
func (m *tuiModel) applyLoaded(msg tuiLoaded) tea.Cmd {
	m.loading, m.scanning = "", false
	if msg.err != nil {
		m.setStatus(statusBad, msg.err.Error())
	}
	if msg.report == nil {
		return nil
	}
	rescan := m.report != nil && m.report.Root == msg.report.Root
	keepPath, keepRow := m.path, ""
	if row, ok := m.selected(); ok {
		keepRow = row.item.Path
	}
	m.report, m.root, m.path = msg.report, msg.report.Root, msg.report.Root
	m.problems = slices.Clone(msg.report.Problems)
	m.index, m.direct = make(map[string][]item), make(map[string][]item)
	for _, d := range msg.report.Dirs {
		parent := filepath.Dir(d.Path)
		m.index[parent] = append(m.index[parent], d)
	}
	m.delta, m.growthLoaded, m.baselines, m.baselinePath = nil, false, nil, ""
	m.removed, m.reportPath = nil, msg.path
	m.reportAt = time.Now()
	m.cursor, m.offset, m.textOffset = 0, 0, 0
	if rescan && msg.err == nil {
		m.setStatus(statusGood, "Scan saved · "+humanBytes(msg.report.Total.Allocated)+" in "+thousands(msg.report.Entries)+" entries")
	}
	var saveAdjusted tea.Cmd
	if len(m.removedDuringScan) > 0 {
		var available *int64
		if capacity, err := fsSpace(m.root); err == nil {
			available = &capacity.Available
		}
		if m.hideRemoved(m.removedDuringScan, true, available) {
			m.setStatus(statusInfo, "Scan saved · it ran during a deletion · r rescans for exact totals")
		}
		m.removedDuringScan = nil
		saveAdjusted = m.afterDeletion()
	}
	var reopen tea.Cmd
	if rescan && keepPath != m.root && m.index[filepath.Dir(keepPath)] != nil &&
		slices.ContainsFunc(m.index[filepath.Dir(keepPath)], func(d item) bool { return d.Path == keepPath }) {
		m.path = keepPath
		if m.tab == browseTab {
			reopen = m.openFolder(keepPath, keepRow)
		}
	}
	if rescan {
		m.diagnostics = nil
	}
	m.rebuild()
	m.reveal(keepRow)
	ctx, report := m.ctx, msg.report
	return tea.Batch(saveAdjusted, m.loadTab(), m.loadHistory(), reopen, func() tea.Msg {
		files, err := immediateFiles(ctx, report.Root, report.Home)
		if err != nil {
			return nil
		}
		return tuiRootFiles{report, files}
	})
}

func (m *tuiModel) key(msg tea.KeyPressMsg) tea.Cmd {
	if msg.Code == tea.KeyLeft || msg.Code == tea.KeyRight {
		return nil
	}
	key := msg.String()
	if key == "ctrl+c" {
		if m.cancelRemoval != nil {
			m.cancelRemoval()
			m.setStatus(statusInfo, "Stopping deletion")
			return nil
		}
		return tea.Quit
	}
	if m.pendingRemoval != nil {
		return m.removalKey(msg)
	}
	if m.palette != nil {
		return m.paletteKey(msg)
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
		case "enter", "down", "up":
			m.filtering = false
			if key != "enter" {
				return m.key(msg)
			}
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
	switch key {
	case "?":
		m.help, m.helpOffset = true, 0
		return nil
	case ":", "ctrl+k":
		m.palette = &tuiPalette{}
		return nil
	}
	if m.loading != "" {
		return nil
	}
	if m.mapView() {
		if m.tab == browseTab {
			switch key {
			case " ", "space", "d":
				if !m.selectMapRow() {
					return nil
				}
			case "t":
				m.toggleBrowseMap()
				return nil
			}
		}
		if cmd, ok := m.chartKey(key); ok {
			return cmd
		}
		if moveCursor(key, &m.textOffset, len(m.textLines())-m.bodyHeight()+1, m.bodyHeight()) {
			m.clampScroll()
			return nil
		}
	} else if moveCursor(key, &m.cursor, len(m.rows), m.page()) {
		m.clamp()
		return nil
	}
	m.status = ""
	switch key {
	case "tab", "shift+tab":
		step, current := 1, int(m.tab)
		if key == "shift+tab" {
			step = -1
		}
		if m.tab == findTab {
			current = int(browseTab)
		}
		return m.openTab(tuiTab((current + step + barTabs) % barTabs))
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		return m.openTab(tuiTab(key[0] - '1'))
	case "c":
		return m.openTab(chartsTab)
	case "t":
		if m.tab == browseTab {
			m.toggleBrowseMap()
		}
	case "i":
		return m.openTab(diskTab)
	case "f":
		if m.report != nil {
			m.openTab(findTab)
			m.filtering = true
		}
	case "b":
		if m.tab == growthTab && len(m.baselines) > 0 {
			m.openBaselinePicker()
		}
	case "r":
		switch {
		case m.scanning:
			m.setStatus(statusInfo, "A scan is already running")
			return nil
		}
		return m.refreshScan()
	case "s":
		if m.tab >= browseTab && m.tab <= cleanupTab || m.tab == findTab {
			row, _ := m.selected()
			m.sort = (m.sort + 1) % len(tuiSorts)
			m.rebuild()
			m.reveal(row.item.Path)
			m.setStatus(statusInfo, "Sorted by "+strings.ToLower(tuiSorts[m.sort])+" size")
		}
	case "/":
		switch m.tab {
		case browseTab, filesTab, cleanupTab, markedTab, growthTab, findTab, diskTab, agentsTab:
			m.filtering = true
		}
	case "esc":
		m.findCategory = ""
		m.setFilter("")
	case "o":
		if m.tab == cleanupTab || m.tab == chartsTab {
			row, _ := m.selected()
			m.days = 7 - m.days
			m.rebuild()
			m.reveal(row.item.Path)
		}
	case "y":
		return m.copySelected()
	case "O":
		return m.revealSelected()
	case "F":
		return m.openFullDiskAccess()
	case "backspace":
		if m.tab == browseTab && m.path != m.root {
			return m.openFolder(filepath.Dir(m.path), m.path)
		}
		if row, ok := m.selected(); ok && m.tab == findTab && row.depth > 0 {
			for i := m.cursor - 1; i >= 0; i-- {
				if m.rows[i].depth < row.depth {
					m.cursor = i
					break
				}
			}
		}
	case "enter", "p":
		if row, ok := m.selected(); ok {
			if m.tab == overviewTab && key != "p" {
				m.openTab(findTab)
				m.findCategory = row.name
				m.rebuild()
				return nil
			}
			if m.tab == findTab && row.kids > 0 && key != "p" {
				if m.findOpen == nil {
					m.findOpen = make(map[string]bool)
				}
				m.findOpen[row.item.Path] = !m.findOpen[row.item.Path]
				m.rebuild()
				m.reveal(row.item.Path)
				return nil
			}
			if row.dir && (m.tab == browseTab || m.tab == findTab) && key != "p" {
				return m.openFolder(row.item.Path, "")
			}
			if (m.tab == growthTab || m.tab == agentsTab) && key == "enter" {
				return m.openFolder(row.item.Path, "")
			}
			if m.tab == findTab || key == "p" && (m.tab == filesTab || m.tab == cleanupTab || m.tab == markedTab) {
				return m.openFolder(filepath.Dir(row.item.Path), row.item.Path)
			}
		}
	case "d":
		switch {
		case m.tab == markedTab && m.cancelRemoval != nil:
			m.setStatus(statusInfo, "Deletion in progress · Ctrl+C stops")
		case m.tab == markedTab:
			m.confirmDeletion(true)
		case m.canMark():
			return m.markSelected(markAndReview)
		}
	case "D":
		switch {
		case m.tab != markedTab:
		case m.cancelRemoval != nil:
			m.setStatus(statusInfo, "Deletion in progress · Ctrl+C stops")
		default:
			m.confirmDeletion(false)
		}
	case "x":
		if m.tab == markedTab {
			m.unqueuePicked()
		}
	case " ", "space":
		if m.tab == markedTab {
			m.togglePick()
			return nil
		}
		return m.markSelected(markOne)
	case "a":
		if m.tab == markedTab {
			m.pickAll()
			return nil
		}
		if m.tab == findTab {
			// Collapsed results count too.
			return m.markRows(m.findRows, markAll)
		}
		if m.canMark() {
			return m.markRows(m.rows, markAll)
		}
	}
	m.clamp()
	return nil
}

func (m *tuiModel) openTab(tab tuiTab) tea.Cmd {
	m.tab, m.cursor, m.offset, m.filter, m.findCategory, m.textOffset = tab, 0, 0, "", "", 0
	m.filtering, m.findOpen = false, nil
	m.rebuild()
	m.clampScroll()
	return m.loadTab()
}

func (m *tuiModel) setFilter(value string) {
	m.filter = value
	m.cursor, m.offset = 0, 0
	m.rebuild()
}

// loadTab starts the reads a view needs. Neither blocks the keyboard: the
// view shows its own progress until the result arrives.
func (m *tuiModel) loadTab() tea.Cmd {
	tab := m.tab
	if tab == diskTab && m.diagnostics == nil && !m.diskLoading {
		m.diskLoading = true
		ctx, root := m.ctx, m.root
		return func() tea.Msg { report, err := doctor(ctx, root); return tuiDoctor{report, err} }
	}
	if (tab == growthTab || tab == chartsTab) && !m.growthLoaded && m.report != nil {
		return m.loadHistory()
	}
	return nil
}

// loadHistory reads compatible saved scans for Growth, Charts and the
// Overview change line. A result for a replaced report is dropped.
func (m *tuiModel) loadHistory() tea.Cmd {
	if m.report == nil || m.growthLoaded {
		return nil
	}
	m.historyLoading = true
	ctx, history, report := m.ctx, m.history, m.report
	return func() tea.Msg {
		loaded := loadTUIHistory(ctx, history, report)
		loaded.current = report
		return loaded
	}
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
	m.chartSel, m.textOffset = 0, 0
	m.filtering = false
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
		file := item{Path: childPath(path, e.name), Size: e.size, Modified: e.modified, Category: fileRule(e.name, category)}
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

// folderSize is a folder's saved allocation, or the scan total at the root.
func (m *tuiModel) folderSize(path string) int64 {
	if m.report == nil {
		return 0
	}
	if path == m.root {
		return m.report.Total.Allocated
	}
	for _, d := range m.index[filepath.Dir(path)] {
		if d.Path == path {
			return d.Size.Allocated
		}
	}
	return 0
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
		m.browseTotal = m.folderSize(m.path)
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
					m.rows = append(m.rows, tuiRow{name: shortPath(c.Name, m.report.Home), dir: true,
						item: item{Path: c.Name, Incomplete: c.Incomplete, Size: bytesUsed{Allocated: c.After}}, change: c.Change,
						note: humanBytes(c.Before) + " → " + humanBytes(c.After) + " allocated"})
				}
			}
		}
	case overviewTab:
		for category, size := range m.report.Categories {
			if size.Allocated > 0 {
				m.rows = append(m.rows, tuiRow{name: category, item: item{Size: size, Category: category}})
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
	case diskTab:
		for _, p := range m.report.Problems {
			kind := issueLabel(p.Kind)
			if query == "" || strings.Contains(strings.ToLower(p.Path+" "+kind+" "+p.Error), query) {
				m.rows = append(m.rows, tuiRow{name: shortPath(p.Path, m.report.Home), note: p.Error,
					item: item{Path: p.Path, Category: kind, Action: p.Kind}})
			}
		}
	case markedTab:
		m.rows = m.markedRows(terms)
	case agentsTab:
		for _, row := range agentRows(m.report, terms) {
			if coveringPath(m.removed, localRemovalPath(row.item.Path)) == "" {
				m.rows = append(m.rows, row)
			}
		}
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
	if m.tab == findTab {
		m.nestFind()
	} else {
		m.findRows = nil
	}
	m.clamp()
}

// nestFind puts each Find result under the closest result folder above it,
// keeps the size order among siblings and shows only expanded branches.
func (m *tuiModel) nestFind() {
	folders := make(map[string]int)
	for i, row := range m.rows {
		if row.dir {
			folders[row.item.Path] = i
		}
	}
	children := make(map[int][]int)
	for i, row := range m.rows {
		parent := -1
		for p := filepath.Dir(row.item.Path); ; p = filepath.Dir(p) {
			if j, ok := folders[p]; ok && j != i {
				parent = j
				break
			}
			if p == filepath.Dir(p) {
				break
			}
		}
		children[parent] = append(children[parent], i)
	}
	all := make([]tuiRow, 0, len(m.rows))
	visible := make([]tuiRow, 0, len(m.rows))
	var walk func(parent, depth int, shown bool)
	walk = func(parent, depth int, shown bool) {
		for _, i := range children[parent] {
			row := m.rows[i]
			row.depth, row.kids = depth, len(children[i])
			if parent >= 0 {
				name := strings.TrimPrefix(row.item.Path, m.rows[parent].item.Path)
				row.name = strings.TrimPrefix(name, string(filepath.Separator))
				if row.dir {
					row.name += "/"
				}
			}
			all = append(all, row)
			if shown {
				visible = append(visible, row)
			}
			walk(i, depth+1, shown && m.findOpen[row.item.Path])
		}
	}
	walk(-1, 0, true)
	m.findRows, m.rows = all, visible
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
	case "pgup", "ctrl+u":
		*cursor -= page
	case "pgdown", "ctrl+d":
		*cursor += page
	case "home", "g":
		*cursor = 0
	case "end", "G":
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
	if home != "" && path == alias(home) {
		return "~"
	}
	if home != "" {
		if tail, ok := relativeWithin(home, path); ok {
			return "~/" + tail
		}
	}
	return path
}
