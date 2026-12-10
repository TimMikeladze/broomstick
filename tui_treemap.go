package main

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Treemap fills, the chart palette's hues darkened until white text on them
// clears WCAG AA (4.5:1), then six more hues so up to thirteen folders get
// their own color before the rest fold into "Other". The first seven keep
// the chart palette's order. The legend swatches use the same fills.
var treemapFills = []string{
	"#1373dc", "#c55116", "#00846b", "#9e6b04", "#dc2671", "#08881c", "#755eea",
	"#cf2e3e", "#0b7a96", "#a33dc2", "#6e7d0c", "#8f5a3c", "#56688a",
}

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
	// count is how many folders "Other" holds; files says some are files.
	count int
	files bool
}

func (n treemapNode) fill() string {
	switch n.tone {
	case toneOther:
		return treemapOther
	case toneFiles, toneRest:
		return treemapFiles
	}
	return treemapFills[n.tone]
}

func (n treemapNode) style() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(n.fill()))
}

// treemapFills256 stand in for treemapFills on a 256-color terminal. Each is
// a color-cube entry picked by hand, because the nearest entry to two fills
// can be the same (pink and red both land on #d7005f) or fail 4.5:1.
var treemapFills256 = []string{
	"#005fd7", "#af5f00", "#00875f", "#875f00", "#d7005f", "#008700", "#875fd7",
	"#d70000", "#005f87", "#8700af", "#5f5f00", "#875f5f", "#5f5f87",
}

var cubeLevels = []float64{0, 95, 135, 175, 215, 255}

// cubeColor is the nearest of the 216 colors in the xterm color cube. A
// terminal limited to 256 colors shows that color, so the treemap picks
// with it in mind instead of letting two shades round to one.
func cubeColor(c string) string {
	if c == "" {
		return c
	}
	var out [3]int
	for i, v := range hexRGB(c) {
		best := 0
		for j, l := range cubeLevels {
			if math.Abs(l-v) < math.Abs(cubeLevels[best]-v) {
				best = j
			}
		}
		out[i] = int(cubeLevels[best])
	}
	return fmt.Sprintf("#%02x%02x%02x", out[0], out[1], out[2])
}

// cubeShade is the cube color for a hue, saturation and lightness, darkened
// until white text on it clears 4.5:1. It returns "" when that leaves a
// near-black color, which would read as a hole in the map.
func cubeShade(h, s, l float64) string {
	for ; l > .1; l -= .03 {
		c := cubeColor(hslToHex(math.Mod(h+360, 360), s, l))
		if 1.05/(luminance(c)+.05) >= 4.5 {
			if luminance(c) < .02 {
				return ""
			}
			return c
		}
	}
	return ""
}

// Neutral fills on a 256-color terminal, from its gray ramp, since the
// nearest cube color to a tinted gray can land on another hue.
const (
	cubeOther = "#585858"
	cubeRest  = "#444444"
	cubeFiles = "#3a3a3a"
)

// childShifts turn a folder's hue a little for each nested box in size
// order, so neighbors differ while staying in the parent's family.
var childShifts = []float64{0, 14, -14, 26, -26, 7, -7, 20, -20}

// childFill is the fill of the rank-th nested box in a folder of color
// parent: the hue shifted, then darkened until white text clears 4.5:1.
func childFill(parent string, rank int) string {
	h, s, l := rgbToHSL(hexRGB(parent))
	h = math.Mod(h+childShifts[rank%len(childShifts)]+360, 360)
	// Capped saturation keeps shifted blues from turning electric.
	s, l = min(s, .62), min(l+.03*float64(rank%3), .7)
	for {
		c := hslToHex(h, s, l)
		if 1.05/(luminance(c)+.05) >= 4.5 || l <= .15 {
			return c
		}
		l -= .01
	}
}

func rgbToHSL(c [3]float64) (h, s, l float64) {
	r, g, b := c[0]/255, c[1]/255, c[2]/255
	hi, lo := max(r, g, b), min(r, g, b)
	l = (hi + lo) / 2
	if hi == lo {
		return 0, 0, l
	}
	d := hi - lo
	if l > .5 {
		s = d / (2 - hi - lo)
	} else {
		s = d / (hi + lo)
	}
	switch hi {
	case r:
		h = math.Mod((g-b)/d+6, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h * 60, s, l
}

func hslToHex(h, s, l float64) string {
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - c/2
	var r, g, b float64
	switch {
	case h < 60:
		r, g = c, x
	case h < 120:
		r, g = x, c
	case h < 180:
		g, b = c, x
	case h < 240:
		g, b = x, c
	case h < 300:
		r, b = x, c
	default:
		r, b = c, x
	}
	return fmt.Sprintf("#%02x%02x%02x", int(math.Round((r+m)*255)), int(math.Round((g+m)*255)), int(math.Round((b+m)*255)))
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
		n := treemapNode{value: other, tone: toneOther, count: len(children) - len(nodes)}
		n.name = n.otherName()
		nodes = append(nodes, n)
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

func (n treemapNode) otherName() string {
	noun := "folder"
	if n.files {
		noun = "item"
	}
	if n.count != 1 {
		noun += "s"
	}
	return fmt.Sprintf("Other %d %s", n.count, noun)
}

// nodeStyle colors a legend swatch or share bar like the node's box.
func (m *tuiModel) nodeStyle(n treemapNode) lipgloss.Style {
	if m.cubeColor && n.tone >= 0 {
		return lipgloss.NewStyle().Foreground(lipgloss.Color(treemapFills256[n.tone]))
	}
	return n.style()
}

// mapSize is the treemap grid for a requested height: zero picks a height
// from the width, as on Charts.
func (m *tuiModel) mapSize(height int) (int, int) {
	width := m.width - 2
	if height <= 0 {
		height = max(6, min(22, width/5))
	}
	return width, height
}

// thinTop returns the first top-level box that a width by height map would
// draw too thin for a label: under four columns or one row inside its
// gutters. It returns -1 when every box fits.
func thinTop(nodes []treemapNode, width, height int) int {
	if len(nodes) < 2 {
		return -1
	}
	rects := layoutNodes(nodes, frect{1, 0, float64(width - 1), float64(height * 2)}, 1, 0, width, height)
	for i, n := range nodes {
		r := rects[i]
		if n.tone >= 0 && (r[2]-r[0] < 5 || r[3]-r[1] < 2) {
			return i
		}
	}
	return -1
}

// foldTop moves top-level node i into "Other", which stays ahead of
// "Files and small folders".
func foldTop(nodes []treemapNode, i int) []treemapNode {
	n := nodes[i]
	nodes = slices.Delete(slices.Clone(nodes), i, i+1)
	files := !strings.HasSuffix(n.name, "/")
	if j := slices.IndexFunc(nodes, func(o treemapNode) bool { return o.tone == toneOther }); j >= 0 {
		nodes[j].value += n.value
		nodes[j].count++
		nodes[j].files = nodes[j].files || files
		nodes[j].name = nodes[j].otherName()
		return nodes
	}
	other := treemapNode{value: n.value, tone: toneOther, count: 1, files: files}
	other.name = other.otherName()
	at := slices.IndexFunc(nodes, func(o treemapNode) bool { return o.tone < 0 })
	if at < 0 {
		at = len(nodes)
	}
	return slices.Insert(nodes, at, other)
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
	text          string
	bg, fg        string
	bold, reverse bool
	// gutter marks the right column and bottom row each box gives up to
	// separate it from its neighbors. h and v say which way the gutter runs,
	// for the box-drawing fallback without color.
	gutter, h, v bool
	top          int
	path         string
	box          int
}

// treemapBox is one drawn box, for hover details.
type treemapBox struct {
	name, path string
	value      int64
	top        int
	// own is false for "Rest" and "Other", whose path is their parent's.
	own bool
}

type treemapGrid struct {
	cells         [][]treemapCell
	width, height int
	boxes         []treemapBox
	// tops holds each top-level box's outer rectangle, gutters included.
	tops  map[int][4]int
	total int64
	hover int
	// cube limits colors to the 256-color cube.
	cube bool
}

// shades returns the gutter and header colors inside a top-level box. On
// the color cube a tinted dark rounds to another hue, so the gutter is a
// gray from the 256-color ramp and the header a darker cube step of the
// same hue.
func (g *treemapGrid) shades(n treemapNode) (gutter, header string) {
	fill := g.topFill(n)
	if !g.cube {
		return mixColor(fill, treemapDark, .55), mixColor(fill, treemapDark, .32)
	}
	h, s, l := rgbToHSL(hexRGB(fill))
	for step := .7; step > .3; step -= .1 {
		if c := cubeShade(h, s, l*step); c != "" && c != fill {
			return "#262626", c
		}
	}
	return "#262626", cubeColor(mixColor(fill, treemapDark, .32))
}

// q is c as the terminal will show it.
func (g *treemapGrid) q(c string) string {
	if g.cube {
		return cubeColor(c)
	}
	return c
}

// topFill is a top-level node's fill.
func (g *treemapGrid) topFill(n treemapNode) string {
	switch {
	case !g.cube:
		return n.fill()
	case n.tone >= 0:
		return treemapFills256[n.tone]
	case n.tone == toneOther:
		return cubeOther
	}
	return cubeFiles
}

// childFill is the fill of the rank-th nested box of parent. On a 256-color
// terminal it walks small hue and lightness steps until it finds a cube
// color that used, the colors of the header, the gutter and the boxes
// touching this one, doesn't hold.
func (g *treemapGrid) childFill(parent treemapNode, rank int, used map[string]bool) string {
	if !g.cube {
		return childFill(parent.fill(), rank)
	}
	h, s, l := rgbToHSL(hexRGB(parent.fill()))
	s = min(s, .62)
	first := ""
	for _, shift := range []float64{0, 14, -14, 26, -26, 40, -40} {
		for _, dl := range []float64{0, .1, -.08, .18, -.15} {
			c := cubeShade(h+shift, s, min(l+dl, .7))
			if c == "" {
				continue
			}
			if first == "" {
				first = c
			}
			if !used[c] {
				return c
			}
		}
	}
	return first
}

// Colors for boxes that are not one folder, and for gutters drawn on a
// colored fill.
const (
	treemapOther = "#4a4e5a"
	treemapFiles = "#363943"
	treemapDark  = "#16171d"
)

// treemapSelect is the frame and header of the selected box, chosen to stand
// out against the terminal background.
func treemapSelect() string {
	if themeDark {
		return "#eef0f6"
	}
	return "#1d2130"
}

// box fills a rectangle and gives up its right column and bottom row as a
// gutter. right or bottom is false on a side shared with the container, so
// nested gutters never double up with the parent's. Returns the interior.
func (g *treemapGrid) box(x0, y0, x1, y1 int, right, bottom bool, bg, gutter string, cell treemapCell) (int, int, int, int) {
	cell.text, cell.bg = " ", bg
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			g.cells[y][x] = cell
		}
	}
	edge := cell
	edge.bg, edge.gutter = gutter, true
	end := x1
	if right && x1-x0 >= 2 {
		for y := y0; y < y1; y++ {
			c := edge
			c.v = true
			g.cells[y][x1-1] = c
		}
		x1--
	}
	if bottom && y1-y0 >= 2 {
		for x := x0; x < end; x++ {
			c := edge
			c.h, c.v = true, g.cells[y1-1][x].v
			g.cells[y1-1][x] = c
		}
		y1--
	}
	return x0, y0, x1, y1
}

// label writes text from x0, leaving it out when fewer than three cells fit.
func (g *treemapGrid) label(x0, y, x1 int, text, fg string, bold bool) {
	if y < 0 || y >= g.height || x1-x0 < 3 || text == "" {
		return
	}
	text = ansi.Truncate(text, x1-x0, "…")
	x := x0
	for _, r := range text {
		if x >= x1 {
			break
		}
		g.cells[y][x].text, g.cells[y][x].fg, g.cells[y][x].bold = string(r), fg, bold
		x++
	}
}

// place maps a float rectangle in layout units, where one row is two units
// tall to offset the terminal cell's aspect, to whole cells. Rounding edges
// rather than sizes keeps neighbors flush.
func place(r frect) (int, int, int, int) {
	return int(math.Round(r.x)), int(math.Round(r.y / 2)), int(math.Round(r.x + r.w)), int(math.Round((r.y + r.h) / 2))
}

// fitSize shortens a size until it fits width: 3.50 GB, 3.5 GB, 3.5G, 4G.
func fitSize(n int64, width int) string {
	full := humanBytes(n)
	value, unit, ok := strings.Cut(full, " ")
	options := []string{full}
	if ok && unit != "B" {
		f, _ := strconv.ParseFloat(value, 64)
		short := strings.ToUpper(unit[:1])
		options = append(options, strconv.FormatFloat(f, 'f', 1, 64)+" "+unit,
			strconv.FormatFloat(f, 'f', 1, 64)+short, strconv.FormatFloat(f, 'f', 0, 64)+short)
	}
	for _, o := range options {
		if len(o) <= width {
			return o
		}
	}
	return ""
}

// draw lays out nodes in the container rectangle. At the top level top is -1,
// each node is its own top-level box and every box keeps its gutters, so the
// selection frame has edges on all sides. Nested nodes inherit their
// parent's index, its hue for "Rest" and, without a folder of their own,
// its path.
func (g *treemapGrid) draw(nodes []treemapNode, x0, y0, x1, y1, top int, parent treemapNode) {
	nested := top >= 0
	gutter := ""
	var header string
	if nested {
		gutter, header = g.shades(parent)
	}
	placed := map[int]string{}
	rects := layoutNodes(nodes, frect{float64(x0), float64(y0 * 2), float64(x1 - x0), float64((y1 - y0) * 2)}, x0, y0, x1, y1)
	for i, n := range nodes {
		a, b, c, d := rects[i][0], rects[i][1], rects[i][2], rects[i][3]
		if c <= a || d <= b {
			continue
		}
		index, path := top, n.path
		if !nested {
			index = i
		}
		if path == "" {
			path = parent.path
		}
		fill := g.topFill(n)
		if nested && n.tone >= 0 {
			used := map[string]bool{gutter: true, header: true}
			for j, f := range placed {
				if touching(rects[i], rects[j]) {
					used[f] = true
				}
			}
			fill = g.childFill(parent, i, used)
			placed[i] = fill
		}
		if n.tone == toneRest {
			fill = mixColor(parent.fill(), treemapFiles, .72)
			if g.cube {
				fill = cubeRest
			}
		}
		g.boxes = append(g.boxes, treemapBox{name: n.name, path: path, value: n.value, top: index, own: n.path != ""})
		cell := treemapCell{top: index, path: path, box: len(g.boxes) - 1}
		ix0, iy0, ix1, iy1 := g.box(a, b, c, d, !nested || c < x1, !nested || d < y1, fill, gutter, cell)
		if !nested {
			g.tops[index] = [4]int{a, b, c, d}
		}
		fg := textOn(fill)
		dim := mixColor(fg, fill, .22)
		if n.tone < 0 {
			fg, dim = mixColor(fg, fill, .15), mixColor(fg, fill, .35)
		}
		pad := 0
		if ix1-ix0 >= 6 {
			pad = 1
		}
		share := ""
		if !nested && g.total > 0 {
			share = sharePercent(n.value, g.total)
		}
		var children []treemapNode
		if len(n.children) > 0 && iy1-iy0 >= 4 && ix1-ix0 >= 12 {
			children = fitChildren(foldSmall(n.children, float64((ix1-ix0)*(iy1-iy0-1)), 16), ix0, iy0+1, ix1, iy1)
		}
		// A folder whose boxes all folded into "Rest" draws as one box.
		if slices.ContainsFunc(children, func(c treemapNode) bool { return c.tone >= 0 }) {
			_, header := g.shades(n)
			g.header(ix0, iy0, ix1, header, n.name, n.value, share, pad)
			g.draw(children, ix0, iy0+1, ix1, iy1, index, n)
			continue
		}
		w := ix1 - ix0 - pad
		bold := n.tone >= 0
		switch {
		case iy1-iy0 >= 2:
			g.label(ix0+pad, iy0, ix1, n.name, fg, bold)
			size := fitSize(n.value, w)
			if share != "" && len(size+" · "+share) <= w {
				size += " · " + share
			}
			g.label(ix0+pad, iy0+1, ix1, size, dim, false)
		case iy1-iy0 == 1:
			text := n.name
			if size := fitSize(n.value, w-ansi.StringWidth(n.name)-1); size != "" {
				text += " " + size
			}
			g.label(ix0+pad, iy0, ix1, text, fg, bold)
		}
	}
}

// touching reports whether two boxes share part of an edge.
func touching(a, b [4]int) bool {
	overlapX := a[0] < b[2] && b[0] < a[2]
	overlapY := a[1] < b[3] && b[1] < a[3]
	return overlapY && (a[2] == b[0] || b[2] == a[0]) || overlapX && (a[3] == b[1] || b[3] == a[1])
}

// fitChildren folds nested folders too thin for a label into "Rest", one
// at a time, laying the folder out again after each, since a thin box reads
// as a glitch.
func fitChildren(nodes []treemapNode, x0, y0, x1, y1 int) []treemapNode {
	area := frect{float64(x0), float64(y0 * 2), float64(x1 - x0), float64((y1 - y0) * 2)}
	for {
		rects := layoutNodes(nodes, area, x0, y0, x1, y1)
		thin := -1
		for i, n := range nodes {
			if r := rects[i]; n.tone >= 0 && (r[2]-r[0] < 5 || r[3]-r[1] < 2) {
				thin = i
				break
			}
		}
		if thin < 0 {
			return nodes
		}
		nodes = foldInto(nodes, thin)
	}
}

// layoutNodes squarifies nodes into area and snaps each rectangle to whole
// cells inside the container.
func layoutNodes(nodes []treemapNode, area frect, x0, y0, x1, y1 int) [][4]int {
	values := make([]int64, len(nodes))
	for i, n := range nodes {
		values[i] = n.value
	}
	var out [][4]int
	for _, r := range squarify(values, area) {
		a, b, c, d := place(r)
		out = append(out, [4]int{max(a, x0), max(b, y0), min(c, x1), min(d, y1)})
	}
	return out
}

// foldInto moves node i into the trailing "Rest", adding one if missing.
func foldInto(nodes []treemapNode, i int) []treemapNode {
	n := nodes[i]
	nodes = slices.Delete(slices.Clone(nodes), i, i+1)
	if last := len(nodes) - 1; last >= 0 && nodes[last].tone == toneRest {
		nodes[last].value += n.value
		return nodes
	}
	return append(nodes, treemapNode{name: "Rest", value: n.value, tone: toneRest})
}

// header draws the title row of a box that holds nested boxes: the name on
// the left, size and share on the right, both dropped piece by piece when
// the row is narrow.
func (g *treemapGrid) header(x0, y, x1 int, bg, name string, value int64, share string, pad int) {
	for x := x0; x < x1; x++ {
		g.cells[y][x].bg = bg
	}
	fg := textOn(bg)
	room := x1 - x0 - 2*pad
	nameWidth := ansi.StringWidth(name)
	stats := strings.TrimSpace(humanBytes(value) + "  " + share)
	if nameWidth+2+len(stats) > room {
		stats = humanBytes(value)
	}
	if nameWidth+2+len(stats) > room {
		stats = fitSize(value, max(0, room-nameWidth-2))
	}
	if stats == "" && room >= 12 {
		// Keep a short size and truncate the name instead.
		stats = fitSize(value, 5)
	}
	if stats == "" {
		g.label(x0+pad, y, x1-pad, name, fg, true)
		return
	}
	g.label(x0+pad, y, x1-pad-len(stats)-1, name, fg, true)
	g.label(x1-pad-len(stats), y, x1-pad, stats, mixColor(fg, bg, .15), false)
}

// frame paints the selected top-level box's gutters, the left neighbor's
// gutter that borders it and its header row in the selection color.
func (g *treemapGrid) frame(selected int, plain bool) {
	r, ok := g.tops[selected]
	if !ok {
		return
	}
	a, b, c, d := r[0], r[1], r[2], r[3]
	if plain {
		// Without color the header row is shown in reverse video.
		for x := a; x < c-1; x++ {
			if !g.cells[b][x].gutter {
				g.cells[b][x].reverse, g.cells[b][x].bold = true, true
			}
		}
		return
	}
	sel := g.q(treemapSelect())
	for y := b; y < d; y++ {
		for _, x := range []int{a - 1, c - 1} {
			if x >= 0 && g.cells[y][x].gutter {
				g.cells[y][x].bg = sel
			}
		}
	}
	for x := max(0, a-1); x < c; x++ {
		if g.cells[d-1][x].gutter {
			g.cells[d-1][x].bg = sel
		}
	}
	// The header row, or the label row of a box without one, turns into a
	// solid bar in the selection color.
	for x := a; x < c-1; x++ {
		cell := &g.cells[b][x]
		if cell.gutter {
			continue
		}
		cell.bg, cell.fg, cell.bold = sel, textOn(sel), true
	}
}

// joins picks box-drawing glyphs for gutters when the terminal has no color,
// so rules meet as ┬ ┴ ├ ┤ ┼ instead of overlapping.
func (g *treemapGrid) joins() {
	for y := range g.height {
		for x := range g.width {
			c := &g.cells[y][x]
			if !c.gutter {
				continue
			}
			up := y > 0 && g.cells[y-1][x].gutter && (c.v || g.cells[y-1][x].v)
			down := y+1 < g.height && g.cells[y+1][x].gutter && (c.v || g.cells[y+1][x].v)
			left := x > 0 && g.cells[y][x-1].gutter && (c.h || g.cells[y][x-1].h)
			right := x+1 < g.width && g.cells[y][x+1].gutter && (c.h || g.cells[y][x+1].h)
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

// treemap draws nodes as nested boxes whose areas follow allocation, with
// total as the base for shares. Folder boxes tall enough hold their own
// subfolders under a header row. Boxes are separated by gutters: the
// terminal background between top-level boxes and a dark shade of the hue
// inside them. A bottom gutter is the lower half of its row, so it is about
// as thick as a one-column side gutter. Column 0 is a gutter too, so the
// selected box is framed on every side. Without color, gutters fall back to
// box-drawing rules. The grid is returned for mouse hit testing.
func (m *tuiModel) treemap(nodes []treemapNode, selected, height int, total int64) (*treemapGrid, []string) {
	width, height := m.mapSize(height)
	if width < 12 {
		return nil, nil
	}
	g := &treemapGrid{width: width, height: height, cells: make([][]treemapCell, height), tops: map[int][4]int{}, total: total, hover: -1, cube: m.cubeColor}
	for y := range g.cells {
		g.cells[y] = make([]treemapCell, width)
		for x := range g.cells[y] {
			g.cells[y][x] = treemapCell{text: " ", top: -1, box: -1}
		}
		g.cells[y][0].gutter, g.cells[y][0].v = true, true
	}
	g.draw(nodes, 1, 0, width, height, -1, treemapNode{})
	if m.hovering && m.hoverY >= 0 && m.hoverY < height && m.hoverX >= 0 && m.hoverX < width {
		g.hover = g.cells[m.hoverY][m.hoverX].box
	}
	plain := m.plainColor
	g.frame(selected, plain)
	if plain {
		g.joins()
	}
	lines := make([]string, 0, height)
	for y, row := range g.cells {
		var b strings.Builder
		b.WriteString(" ")
		styles := make([]cellStyle, len(row))
		texts := make([]string, len(row))
		for x, c := range row {
			bg, fg, text := g.shown(x, y), c.fg, c.text
			if fg == "" || bg != c.bg {
				fg = textOn(bg)
			}
			if c.gutter && !plain {
				text = " "
				// A bottom gutter keeps the upper half of the cell in the
				// color above it.
				if c.h && !c.v && y > 0 {
					if above := g.shown(x, y-1); above != bg {
						text, fg = "▀", above
						if above == "" {
							text, fg = "▄", bg
							bg = ""
						}
					}
				}
			}
			styles[x], texts[x] = cellStyle{bg: bg, fg: fg, bold: c.bold, reverse: c.reverse, rule: plain && c.gutter}, text
		}
		for x := 0; x < len(row); {
			end := x
			var run strings.Builder
			for end < len(row) && styles[end] == styles[x] {
				run.WriteString(texts[end])
				end++
			}
			b.WriteString(styles[x].style(plain).Render(run.String()))
			x = end
		}
		lines = append(lines, b.String())
	}
	return g, lines
}

// cellStyle is what a cell is drawn with. Runs of equal cellStyle render
// as one styled string.
type cellStyle struct {
	bg, fg              string
	bold, reverse, rule bool
}

func (c cellStyle) style(plain bool) lipgloss.Style {
	if plain {
		if c.rule {
			return mutedStyle
		}
		return lipgloss.NewStyle().Bold(c.bold).Reverse(c.reverse)
	}
	style := lipgloss.NewStyle().Bold(c.bold)
	if c.bg != "" {
		style = style.Background(lipgloss.Color(c.bg))
	}
	if c.fg != "" {
		style = style.Foreground(lipgloss.Color(c.fg))
	}
	return style
}

// shown is the background a cell is drawn with, after hover.
func (g *treemapGrid) shown(x, y int) string {
	c := g.cells[y][x]
	if g.hover >= 0 && c.box == g.hover && !c.gutter {
		// On the color cube a light tint can round back to the fill, so
		// it grows until the color changes.
		for t := .14; t < 1; t += .08 {
			if lit := g.q(mixColor(c.bg, "#ffffff", t)); lit != c.bg {
				return lit
			}
		}
	}
	return c.bg
}

// mixColor blends two #rrggbb colors, t of the way from a to b. An empty
// color is the terminal's own and is returned unchanged.
func mixColor(a, b string, t float64) string {
	if a == "" || b == "" {
		return a
	}
	pa, pb := hexRGB(a), hexRGB(b)
	var out [3]int
	for i := range out {
		out[i] = int(math.Round(pa[i] + (pb[i]-pa[i])*t))
	}
	return fmt.Sprintf("#%02x%02x%02x", out[0], out[1], out[2])
}

func hexRGB(c string) [3]float64 {
	v, _ := strconv.ParseUint(strings.TrimPrefix(c, "#"), 16, 32)
	return [3]float64{float64(v >> 16 & 0xff), float64(v >> 8 & 0xff), float64(v & 0xff)}
}

// luminance is WCAG relative luminance.
func luminance(c string) float64 {
	var l float64
	for i, v := range hexRGB(c) {
		v /= 255
		if v <= .03928 {
			v /= 12.92
		} else {
			v = math.Pow((v+.055)/1.055, 2.4)
		}
		l += []float64{.2126, .7152, .0722}[i] * v
	}
	return l
}

// textOns caches textOn, which the renderer calls for every cell.
var textOns = map[string]string{}

// textOn picks white or near-black text, whichever contrasts more with bg.
func textOn(bg string) string {
	if bg == "" {
		return ""
	}
	if fg, ok := textOns[bg]; ok {
		return fg
	}
	fg := treemapDark
	l := luminance(bg)
	if (1.05)/(l+.05) >= (l+.05)/(luminance(treemapDark)+.05) {
		fg = "#ffffff"
	}
	textOns[bg] = fg
	return fg
}

// at returns the cell at a column and row of the drawn treemap.
func (g *treemapGrid) at(x, y int) (treemapCell, bool) {
	if g == nil || y < 0 || y >= g.height || x < 0 || x >= g.width {
		return treemapCell{}, false
	}
	return g.cells[y][x], true
}
