package main

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Treemap fills, the dark steps of the chart palette so white labels stay
// readable. The order matches chartPalette, so the size list doubles as a key.
var treemapFills = []string{"#338ced", "#e76624", "#00a888", "#d28e05", "#e24d8b", "#0aac23", "#9887ef"}

const (
	toneOther = -1
	toneFiles = -2
	toneRest  = -3
)

type treemapNode struct {
	name, path string
	value      int64
	tone       int
	children   []treemapNode
}

func (n treemapNode) fill() string {
	switch n.tone {
	case toneOther:
		return "#5c5c5c"
	case toneFiles, toneRest:
		return "#383838"
	}
	return treemapFills[n.tone]
}

func (n treemapNode) style() lipgloss.Style {
	if n.tone >= 0 {
		return chartPalette[n.tone]
	}
	return mutedStyle
}

// treemapNodes lists the subfolders of path, largest first, folding folders
// past limit into one "Other" node and adding the bytes no listed folder
// holds. With nested set, each folder also gets its own subfolders.
func (m *tuiModel) treemapNodes(path string, total int64, limit int, nested bool) []treemapNode {
	var children []item
	for _, c := range m.index[path] {
		if !m.chartRemoved(c.Path) {
			children = append(children, c)
		} else {
			total -= c.Size.Allocated
		}
	}
	sortItems(children)
	var nodes []treemapNode
	var listed, other int64
	for i, c := range children {
		listed += c.Size.Allocated
		if i >= limit || c.Size.Allocated*100 < total {
			other += c.Size.Allocated
			continue
		}
		node := treemapNode{name: filepath.Base(c.Path) + "/", path: c.Path, value: c.Size.Allocated, tone: i % len(treemapFills)}
		if nested {
			// A folder that is 90% one subfolder, such as Users/tim,
			// shows the subfolder's contents instead of one box inside another.
			inner := c.Path
			for {
				var largest item
				for _, k := range m.index[inner] {
					if !m.chartRemoved(k.Path) && k.Size.Allocated > largest.Size.Allocated {
						largest = k
					}
				}
				if largest.Path == "" || largest.Size.Allocated*10 < c.Size.Allocated*9 {
					break
				}
				inner = largest.Path
				node.name += filepath.Base(inner) + "/"
			}
			node.path = inner
			node.children = m.treemapNodes(inner, c.Size.Allocated, 12, false)
			if !slices.ContainsFunc(node.children, func(n treemapNode) bool { return n.tone >= 0 }) {
				node.children = nil
			}
			for j := range node.children {
				if node.children[j].tone >= 0 {
					node.children[j].tone = node.tone
				} else {
					node.children[j].tone = toneRest
				}
			}
		}
		nodes = append(nodes, node)
	}
	if other > 0 {
		nodes = append(nodes, treemapNode{name: fmt.Sprintf("Other %d folders", len(children)-len(nodes)), value: other, tone: toneOther})
	}
	if rest := total - listed; rest > 0 {
		name := "Files and small folders"
		if !nested {
			name = "Rest"
		}
		nodes = append(nodes, treemapNode{name: name, value: rest, tone: toneFiles})
	}
	return nodes
}

// foldSmall merges nodes that would cover fewer than minimum cells of area
// into one unlabeled-color "Rest" box, so nested boxes stay readable.
func foldSmall(nodes []treemapNode, area, minimum float64) []treemapNode {
	var total int64
	for _, n := range nodes {
		total += n.value
	}
	if total <= 0 {
		return nodes
	}
	var kept []treemapNode
	rest := treemapNode{name: "Rest", tone: toneRest}
	for _, n := range nodes {
		if n.tone < 0 || float64(n.value)/float64(total)*area < minimum {
			rest.value += n.value
		} else {
			kept = append(kept, n)
		}
	}
	if rest.value > 0 {
		kept = append(kept, rest)
	}
	return kept
}

type frect struct{ x, y, w, h float64 }

// squarify lays values (largest first) into r, keeping each rectangle close
// to square. See Bruls, Huizing and van Wijk, "Squarified Treemaps" (2000).
func squarify(values []int64, r frect) []frect {
	out := make([]frect, len(values))
	var total float64
	for _, v := range values {
		total += float64(v)
	}
	if total <= 0 || r.w <= 0 || r.h <= 0 {
		return out
	}
	scaled := make([]float64, len(values))
	for i, v := range values {
		scaled[i] = float64(v) * r.w * r.h / total
	}
	worst := func(row []float64, sum, side float64) float64 {
		w := 0.0
		for _, v := range row {
			if v > 0 {
				w = max(w, side*side*v/(sum*sum), sum*sum/(side*side*v))
			}
		}
		return w
	}
	for i := 0; i < len(scaled); {
		side := min(r.w, r.h)
		j, sum, best := i, 0.0, math.Inf(1)
		for j < len(scaled) {
			next := worst(scaled[i:j+1], sum+scaled[j], side)
			if j > i && next > best {
				break
			}
			best, sum = next, sum+scaled[j]
			j++
		}
		if sum <= 0 {
			break
		}
		if r.w >= r.h {
			thick, y := sum/r.h, r.y
			for k := i; k < j; k++ {
				out[k] = frect{r.x, y, thick, scaled[k] / thick}
				y += scaled[k] / thick
			}
			r.x, r.w = r.x+thick, r.w-thick
		} else {
			thick, x := sum/r.w, r.x
			for k := i; k < j; k++ {
				out[k] = frect{x, r.y, scaled[k] / thick, thick}
				x += scaled[k] / thick
			}
			r.y, r.h = r.y+thick, r.h-thick
		}
		i = j
	}
	return out
}

type treemapCell struct {
	text                  string
	bg                    string
	bold, title, selected bool
	line, h, v            bool
	top                   int
	path                  string
}

type treemapGrid struct {
	cells         [][]treemapCell
	width, height int
}

// box fills a rectangle and draws its right and bottom edges, so adjacent
// boxes share one rule. Returns the interior.
func (g *treemapGrid) box(x0, y0, x1, y1 int, bg string, top int, path string, selected bool) (int, int, int, int) {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			g.cells[y][x] = treemapCell{text: " ", bg: bg, top: top, path: path, selected: selected}
		}
	}
	if x1-x0 >= 2 {
		for y := y0; y < y1; y++ {
			c := &g.cells[y][x1-1]
			c.line, c.v = true, true
		}
		x1--
	}
	if y1-y0 >= 2 {
		for x := x0; x < x1+1 && x < g.width; x++ {
			c := &g.cells[y1-1][x]
			c.line, c.h = true, true
		}
		y1--
	}
	return x0, y0, x1, y1
}

func (g *treemapGrid) label(x0, y, x1 int, text string, bold, title bool) {
	if y < 0 || y >= g.height || x1-x0 < 3 {
		return
	}
	text = ansi.Truncate(text, x1-x0, "…")
	x := x0
	for _, r := range text {
		if x >= x1 {
			break
		}
		g.cells[y][x].text, g.cells[y][x].bold, g.cells[y][x].title = string(r), bold, title
		x++
	}
}

// place maps a float rectangle in layout units, where one row is two units
// tall to offset the terminal cell's aspect, to whole cells. Rounding edges
// rather than sizes keeps neighbors flush.
func place(r frect) (int, int, int, int) {
	return int(math.Round(r.x)), int(math.Round(r.y / 2)), int(math.Round(r.x + r.w)), int(math.Round((r.y + r.h) / 2))
}

// draw lays out nodes in the rectangle. At the top level top is -1 and each
// node is its own top-level box; nested nodes inherit their parent's index
// and, without a folder of their own, its path.
func (g *treemapGrid) draw(nodes []treemapNode, x0, y0, x1, y1, top, selected int, parent string) {
	values := make([]int64, len(nodes))
	for i, n := range nodes {
		values[i] = n.value
	}
	for i, r := range squarify(values, frect{float64(x0), float64(y0 * 2), float64(x1 - x0), float64((y1 - y0) * 2)}) {
		n := nodes[i]
		a, b, c, d := place(r)
		a, b, c, d = max(a, x0), max(b, y0), min(c, x1), min(d, y1)
		if c <= a || d <= b {
			continue
		}
		index, path := top, n.path
		if top < 0 {
			index = i
		}
		if path == "" {
			path = parent
		}
		ix0, iy0, ix1, iy1 := g.box(a, b, c, d, n.fill(), index, path, index == selected)
		size := humanBytes(n.value)
		title := top < 0
		if len(n.children) > 0 && iy1-iy0 >= 4 && ix1-ix0 >= 12 {
			g.label(ix0, iy0, ix1, n.name+" "+size, true, title)
			g.draw(foldSmall(n.children, float64((c-a)*(d-b-1)), 16), a, b+1, c, d, index, selected, n.path)
			continue
		}
		if d-b < 2 || c-a < 2 {
			continue
		}
		if iy1-iy0 >= 2 {
			g.label(ix0, iy0, ix1, n.name, n.tone >= 0 && len(n.children) > 0, title)
			g.label(ix0, iy0+1, ix1, size, false, false)
		} else {
			g.label(ix0, iy0, ix1, n.name+" "+size, false, title)
		}
	}
}

// joins picks box-drawing glyphs so rules meet as ┬ ┴ ├ ┤ ┼ instead of
// overlapping. Rules never sit side by side, because every box keeps at
// least one interior cell before its edge.
func (g *treemapGrid) joins() {
	for y := range g.height {
		for x := range g.width {
			c := &g.cells[y][x]
			if !c.line {
				continue
			}
			up := y > 0 && g.cells[y-1][x].line && (c.v || g.cells[y-1][x].v)
			down := y+1 < g.height && g.cells[y+1][x].line && (c.v || g.cells[y+1][x].v)
			left := x > 0 && g.cells[y][x-1].line && (c.h || g.cells[y][x-1].h)
			right := x+1 < g.width && g.cells[y][x+1].line && (c.h || g.cells[y][x+1].h)
			c.text = boxGlyph(up, down, left, right, c.v)
		}
	}
}

func boxGlyph(up, down, left, right, vertical bool) string {
	switch {
	case up && down && left && right:
		return "┼"
	case up && down && right:
		return "├"
	case up && down && left:
		return "┤"
	case left && right && down:
		return "┬"
	case left && right && up:
		return "┴"
	case up && left:
		return "┘"
	case up && right:
		return "└"
	case down && left:
		return "┐"
	case down && right:
		return "┌"
	case up || down:
		return "│"
	case left || right:
		return "─"
	case vertical:
		return "│"
	}
	return "─"
}

// treemap draws nodes as nested boxes whose areas follow allocation. Folder
// boxes tall enough hold their own subfolders under a header row. The
// selected top-level box gets white rules and an inverted title. The grid is
// returned for mouse hit testing.
func (m *tuiModel) treemap(nodes []treemapNode, selected, height int) (*treemapGrid, []string) {
	width := m.width - 3
	if height <= 0 {
		height = max(6, min(22, width/5))
	}
	if width < 12 {
		return nil, nil
	}
	g := &treemapGrid{width: width, height: height, cells: make([][]treemapCell, height)}
	for y := range g.cells {
		g.cells[y] = make([]treemapCell, width)
		for x := range g.cells[y] {
			g.cells[y][x] = treemapCell{text: " ", top: -1}
		}
	}
	g.draw(nodes, 0, 0, width, height, -1, selected, "")
	g.joins()
	lines := make([]string, 0, height)
	for _, row := range g.cells {
		var b strings.Builder
		b.WriteString("  ")
		for x := 0; x < len(row); {
			end := x
			var run strings.Builder
			same := func(a, b treemapCell) bool {
				return a.bg == b.bg && a.bold == b.bold && a.line == b.line && a.selected == b.selected && a.title == b.title
			}
			for end < len(row) && same(row[end], row[x]) {
				run.WriteString(row[end].text)
				end++
			}
			style := lipgloss.NewStyle()
			if row[x].bg != "" {
				fg := "#ffffff"
				if row[x].bg == treemapFills[3] {
					fg = "#0b0b0b"
				}
				if row[x].line {
					fg = "#0b0b0b"
				}
				if row[x].selected && row[x].line {
					fg = "#ffffff"
				}
				style = style.Background(lipgloss.Color(row[x].bg)).Foreground(lipgloss.Color(fg)).Bold(row[x].bold || row[x].selected)
				if row[x].selected && row[x].title {
					style = style.Reverse(true)
				}
			}
			b.WriteString(style.Render(run.String()))
			x = end
		}
		lines = append(lines, b.String())
	}
	return g, lines
}

// at returns the cell at a column and row of the drawn treemap.
func (g *treemapGrid) at(x, y int) (treemapCell, bool) {
	if g == nil || y < 0 || y >= g.height || x < 0 || x >= g.width {
		return treemapCell{}, false
	}
	return g.cells[y][x], true
}
