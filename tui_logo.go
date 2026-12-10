package main

import (
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// The logo animations draw on the welcome screen before the first report.
// Frames are pure functions of the frame number, so a screen picks one from
// elapsed time and tests can pin it. The TUI ticks every 100ms while busy,
// which sets the frame rate.

const logoFrameTime = 100 * time.Millisecond

func logoFrame(since time.Time, now time.Time) int {
	return int(max(0, now.Sub(since)) / logoFrameTime)
}

// Ink classes for logo cells, mapped to theme styles when rendered.
const (
	inkNone byte = iota
	inkWord
	inkBroom
	inkDust
	inkFloor
)

func inkStyle(ink byte) lipgloss.Style {
	switch ink {
	case inkWord:
		return accentStyle.Bold(true)
	case inkBroom:
		return warnStyle
	case inkDust:
		return mutedStyle
	case inkFloor:
		return faintStyle
	}
	return plainStyle
}

type logoCanvas struct {
	cells [][]rune
	ink   [][]byte
}

func newLogoCanvas(height, width int) *logoCanvas {
	c := &logoCanvas{cells: make([][]rune, height), ink: make([][]byte, height)}
	for i := range height {
		c.cells[i] = []rune(strings.Repeat(" ", width))
		c.ink[i] = make([]byte, width)
	}
	return c
}

// put draws text at a row and column. Spaces are transparent and cells past
// the edges are clipped, so sprites can slide in and out.
func (c *logoCanvas) put(row, col int, text string, ink byte) {
	if row < 0 || row >= len(c.cells) {
		return
	}
	for i, r := range []rune(text) {
		if x := col + i; x >= 0 && x < len(c.cells[row]) && r != ' ' {
			c.cells[row][x], c.ink[row][x] = r, ink
		}
	}
}

// plain returns the frame without color, for tests and measuring.
func (c *logoCanvas) plain() []string {
	out := make([]string, len(c.cells))
	for i, row := range c.cells {
		out[i] = string(row)
	}
	return out
}

// styled renders each run of same-ink cells with its style. Trailing blanks
// are dropped so the lines don't pad past the content.
func (c *logoCanvas) styled() []string {
	out := make([]string, len(c.cells))
	for i, row := range c.cells {
		end := len(row)
		for end > 0 && row[end-1] == ' ' {
			end--
		}
		var b strings.Builder
		for start := 0; start < end; {
			stop := start
			for stop < end && c.ink[i][stop] == c.ink[i][start] {
				stop++
			}
			b.WriteString(inkStyle(c.ink[i][start]).Render(string(row[start:stop])))
			start = stop
		}
		out[i] = b.String()
	}
	return out
}

// logoWord is "broomstick" in the FIGlet small font, one slice per letter.
var logoWord = [][4]string{
	{" _    ", "| |__ ", "| '_ \\", "|_.__/"},
	{"     ", " _ _ ", "| '_|", "|_|  "},
	{"     ", " ___ ", "/ _ \\", "\\___/"},
	{"     ", " ___ ", "/ _ \\", "\\___/"},
	{"       ", " _ __  ", "| '  \\ ", "|_|_|_|"},
	{"    ", " ___", "(_-<", "/__/"},
	{" _   ", "| |_ ", "|  _|", " \\__|"},
	{" _ ", "(_)", "| |", "|_|"},
	{"    ", " __ ", "/ _|", "\\__|"},
	{" _   ", "| |__", "| / /", "|_\\_\\"},
}

// logoWidth is the width of the wordmark and the sweep below it.
const logoWidth = 49

func logoWordLines() [4]string {
	var rows [4]string
	for _, letter := range logoWord {
		for i := range rows {
			rows[i] += letter[i]
		}
	}
	return rows
}

// logoDust is the clutter on the floor at a column, or 0 for bare floor.
func logoDust(col int) rune {
	if col*7%5 == 0 || col%9 == 3 {
		return rune(".,:'.`,.:'"[col%10])
	}
	return 0
}

// Sweep timing in frames: the broom crosses the floor and its dust pile
// puffs off the right edge, then the dust settles again.
const (
	sweepTravel = logoWidth + 6
	sweepSettle = 12
	sweepCycle  = sweepTravel + sweepSettle
)

var sweepPuff = [][4]string{
	{"", "", "", ".:;"},
	{"", "", "' .", ".:"},
	{"", "' .", ". '", ""},
	{" .  '", "' .", "", ""},
	{"'  .", "", "", ""},
	{" .", "", "", ""},
}

// logoSweep is the full logo: the wordmark over a broom that sweeps the
// floor clean, pushing the dust into a pile.
func logoSweep(frame int) *logoCanvas {
	c := newLogoCanvas(11, logoWidth)
	for i, row := range logoWordLines() {
		c.put(i, 0, row, inkWord)
	}
	const top = 5
	c.put(top+5, 0, strings.Repeat("─", logoWidth), inkFloor)
	frame %= sweepCycle
	if frame >= sweepTravel {
		// Dust settles back one speck at a time.
		k := frame - sweepTravel
		for col := range logoWidth {
			if d := logoDust(col); d != 0 && col*13%sweepSettle <= k {
				c.put(top+4, col, string(d), inkDust)
			}
		}
		return c
	}
	x := frame - 5 // left edge of the bristles
	collected := 0
	for col := range logoWidth {
		if d := logoDust(col); d != 0 {
			if col >= x+5 {
				c.put(top+4, col, string(d), inkDust)
			} else {
				collected++
			}
		}
	}
	if k := x + 5 - (logoWidth - 3); k < 0 {
		piles := []string{"", ".", ".:", ".:;", ":;:", ".:;:"}
		c.put(top+4, x+5, piles[min(len(piles)-1, collected/3)], inkDust)
	} else if k < len(sweepPuff) {
		for r, puff := range sweepPuff[k] {
			c.put(top+r+1, logoWidth-len(puff), puff, inkDust)
		}
	}
	// The broom draws last so the puff passes behind it.
	bristles := "/////"
	if frame%2 == 1 {
		bristles = "//'//"
	}
	c.put(top, x, "o", inkBroom)
	c.put(top+1, x+1, `\`, inkBroom)
	c.put(top+2, x+2, `\`, inkBroom)
	c.put(top+3, x+2, `_\_`, inkBroom)
	c.put(top+4, x, bristles, inkBroom)
	return c
}

// swishWidth leaves room for dust flicked to either side of the broom.
const swishWidth = 22

// logoSwish is the compact logo: a broom rocking in place and flicking dust
// to each side. The handle's top stays put while the bristles swing.
func logoSwish(frame int) *logoCanvas {
	c := newLogoCanvas(4, swishWidth)
	const o = 10 // column of the handle's top
	center := func() {
		c.put(0, o, "|", inkBroom)
		c.put(1, o, "|", inkBroom)
		c.put(2, o-1, "_|_", inkBroom)
		c.put(3, o-2, `/|||\`, inkBroom)
	}
	right := func(bristles string) {
		c.put(0, o, `\`, inkBroom)
		c.put(1, o+1, `\`, inkBroom)
		c.put(2, o+1, `_\_`, inkBroom)
		c.put(3, o, bristles, inkBroom)
	}
	left := func(bristles string) {
		c.put(0, o, "/", inkBroom)
		c.put(1, o-1, "/", inkBroom)
		c.put(2, o-3, "_/_", inkBroom)
		c.put(3, o-4, bristles, inkBroom)
	}
	switch frame % 12 {
	case 0, 6:
		center()
	case 1, 3:
		right("/////")
	case 2:
		right("////,")
	case 4:
		center()
		c.put(2, o+5, ".'", inkDust)
	case 5:
		center()
		c.put(1, o+6, "'  .", inkDust)
	case 7, 9:
		left(`\\\\\`)
	case 8:
		left(`,\\\\`)
	case 10:
		center()
		c.put(2, o-6, "'.", inkDust)
	case 11:
		center()
		c.put(1, o-9, ".  '", inkDust)
	}
	return c
}
