package main

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestLogoBakesMatchTheirSize(t *testing.T) {
	for _, size := range []string{"full", "compact"} {
		for _, dark := range []bool{true, false} {
			b := logoAnimation(size, dark)
			if b.FPS != 10 || len(b.Frames) < 2 {
				t.Fatalf("%s dark=%v: %d fps, %d frames", size, dark, b.FPS, len(b.Frames))
			}
			for i := range b.Frames {
				lines := b.frame(i)
				if len(lines) != b.Rows {
					t.Fatalf("%s frame %d has %d rows, want %d", size, i, len(lines), b.Rows)
				}
				for _, line := range lines {
					if n := ansi.StringWidth(line); n != b.Cols {
						t.Fatalf("%s frame %d row is %d wide, want %d: %q", size, i, n, b.Cols, line)
					}
				}
			}
			if strings.Join(b.frame(0), "") == strings.Join(b.frame(len(b.Frames)/2), "") {
				t.Fatalf("%s frames don't move", size)
			}
			if strings.Join(b.frame(len(b.Frames)), "") != strings.Join(b.frame(0), "") {
				t.Fatalf("%s frames should wrap", size)
			}
		}
	}
}

func welcomeModel(t *testing.T, width, height int) *tuiModel {
	t.Helper()
	m := newTUI(context.Background(), "/example", "", t.TempDir())
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return m
}

func TestWelcomeLogoFitsTheTerminal(t *testing.T) {
	full, compact := logoAnimation("full", true), logoAnimation("compact", true)
	for _, tc := range []struct {
		width, height int
		scanning      bool
		loading       string
		want          *logoBake
	}{
		{width: 120, height: 32, scanning: true, want: full},
		{width: 120, height: 32, want: full},
		{width: 120, height: 32, loading: "Opening the latest saved scan", want: compact},
		{width: 80, height: 24, scanning: true, want: compact},
		{width: 42, height: 11, scanning: true},
	} {
		m := welcomeModel(t, tc.width, tc.height)
		m.scanning, m.scanStarted, m.loading = tc.scanning, time.Now().Add(-1500*time.Millisecond), tc.loading
		out := m.render()
		lines := strings.Split(ansi.Strip(out), "\n")
		if len(lines) > tc.height {
			t.Errorf("%dx%d renders %d lines", tc.width, tc.height, len(lines))
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > tc.width {
				t.Errorf("%dx%d line is too wide: %q", tc.width, tc.height, line)
			}
		}
		got := strings.Join(lines, "\n")
		if tc.scanning && !strings.Contains(got, "Scanning /example") {
			t.Errorf("%dx%d lost the scan progress:\n%s", tc.width, tc.height, got)
		}
		if drawn := drawnLogo(lines, full, compact); drawn != tc.want {
			t.Errorf("%dx%d drew the wrong logo:\n%s", tc.width, tc.height, got)
		}
	}
}

// drawnLogo reports which bake's floor row, from any frame, is on screen.
func drawnLogo(lines []string, bakes ...*logoBake) *logoBake {
	for _, b := range bakes {
		for i := range b.Frames {
			floor := strings.TrimSpace(ansi.Strip(b.frame(i)[b.Rows-1]))
			for _, line := range lines {
				if strings.TrimSpace(line) == floor {
					return b
				}
			}
		}
	}
	return nil
}
