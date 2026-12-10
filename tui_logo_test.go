package main

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestLogoFramesKeepTheirWidth(t *testing.T) {
	check := func(name string, frame int, c *logoCanvas, width int) {
		for i, line := range c.plain() {
			if n := ansi.StringWidth(line); n != width {
				t.Fatalf("%s frame %d row %d is %d wide, want %d: %q", name, frame, i, n, width, line)
			}
		}
		for i, line := range c.styled() {
			if n := ansi.StringWidth(line); n > width {
				t.Fatalf("%s frame %d styled row %d is %d wide", name, frame, i, n)
			}
		}
	}
	for f := range sweepCycle {
		check("sweep", f, logoSweep(f), logoWidth)
	}
	for f := range 12 {
		check("swish", f, logoSwish(f), swishWidth)
	}
	if word := logoWordLines(); len(word[0]) != logoWidth {
		t.Fatalf("wordmark is %d wide, want %d", len(word[0]), logoWidth)
	}
}

func TestLogoSweepClearsTheFloor(t *testing.T) {
	floor := func(f int) string { return logoSweep(f).plain()[9] }
	dusty := strings.Count(floor(0), ".")
	if dusty == 0 || logoSweep(0).plain()[5] != strings.Repeat(" ", logoWidth) {
		t.Fatalf("frame 0 should be a dusty floor with no broom:\n%s", strings.Join(logoSweep(0).plain(), "\n"))
	}
	mid := logoSweep(30).plain()
	if !strings.Contains(mid[5], "o") || !strings.Contains(mid[9], "/") {
		t.Fatalf("frame 30 should show the broom:\n%s", strings.Join(mid, "\n"))
	}
	if left := strings.TrimSpace(floor(30)[:20]); left != "" {
		t.Fatalf("floor behind the broom should be clean, got %q", left)
	}
	if floor(sweepCycle-1) != floor(0) || logoSweep(sweepCycle).plain()[9] != floor(0) {
		t.Fatal("the dust should settle back to the starting floor before the cycle repeats")
	}
}

func welcomeModel(t *testing.T, width, height int) *tuiModel {
	t.Helper()
	m := newTUI(context.Background(), "/example", "", t.TempDir())
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return m
}

func TestWelcomeLogoFitsTheTerminal(t *testing.T) {
	wordmark := logoWordLines()[3]
	for _, tc := range []struct {
		width, height  int
		scanning, word bool
		loading        string
		broom          bool
	}{
		{width: 120, height: 32, scanning: true, word: true, broom: true},
		{width: 120, height: 32, word: true},
		{width: 120, height: 32, loading: "Opening the latest saved scan", broom: true},
		{width: 46, height: 20, scanning: true, broom: true},
		{width: 42, height: 11, scanning: true},
	} {
		m := welcomeModel(t, tc.width, tc.height)
		m.scanning, m.scanStarted, m.loading = tc.scanning, time.Now().Add(-3*time.Second), tc.loading
		lines := strings.Split(ansi.Strip(m.render()), "\n")
		if len(lines) > tc.height {
			t.Errorf("%dx%d renders %d lines", tc.width, tc.height, len(lines))
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > tc.width {
				t.Errorf("%dx%d line is too wide: %q", tc.width, tc.height, line)
			}
		}
		got := strings.Join(lines, "\n")
		if has := strings.Contains(got, wordmark); has != tc.word {
			t.Errorf("%dx%d scanning=%v wordmark shown=%v:\n%s", tc.width, tc.height, tc.scanning, has, got)
		}
		if tc.scanning && !strings.Contains(got, "Scanning /example") {
			t.Errorf("%dx%d lost the scan progress:\n%s", tc.width, tc.height, got)
		}
		broom := slices.ContainsFunc(lines, func(l string) bool {
			// Bristles in every pose; the wordmark has none of these.
			return strings.Contains(l, `/|||\`) || strings.Contains(l, "////") || strings.Contains(l, "//'//") ||
				strings.Contains(l, `\\\\`)
		})
		if broom != tc.broom {
			t.Errorf("%dx%d broom shown=%v:\n%s", tc.width, tc.height, broom, got)
		}
	}
}
