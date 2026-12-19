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
	for _, size := range []string{"full", "compact", "inline"} {
		for _, dark := range []bool{true, false} {
			b := logoAnimation(size, dark)
			if time.Duration(b.FPS)*logoFrameTime != time.Second || len(b.Frames) < 2 {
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
	inline := logoAnimation("inline", true)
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
		{width: 42, height: 11, scanning: true, want: inline},
		{width: 42, height: 11, loading: "Opening the latest saved scan", want: inline},
	} {
		m := welcomeModel(t, tc.width, tc.height)
		m.scanning, m.scanStarted, m.loading = tc.scanning, time.Now().Add(-1500*time.Millisecond), tc.loading
		m.scanCount.Store(1234567)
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
		if tc.scanning && (!strings.Contains(got, "Scanning /example") || !strings.Contains(got, "1,234,567 entries · 0:")) {
			t.Errorf("%dx%d lost the scan progress:\n%s", tc.width, tc.height, got)
		}
		if tc.loading != "" && strings.Count(got, tc.loading) != 1 {
			t.Errorf("expected one load message:\n%s", got)
		}
		if !containsLogo(got, tc.want) {
			t.Errorf("%dx%d drew the wrong logo:\n%s", tc.width, tc.height, got)
		}
	}
}

func containsLogo(screen string, b *logoBake) bool {
	for _, frame := range b.Frames {
		if strings.Contains(screen, strings.ReplaceAll(ansi.Strip(frame), "\n", "\n  ")) {
			return true
		}
	}
	return false
}

func TestSweepKeepsProgressVisible(t *testing.T) {
	m, _ := redesignFixture(t)
	b := logoAnimation("inline", true)
	if line := ansi.Strip(m.titleBar()); !strings.HasPrefix(line, "Broomstick ") || containsLogo(line, b) {
		t.Fatalf("idle title has a progress indicator: %q", line)
	}
	m.refreshScan()
	m.scanCount.Store(600)
	m.loading = "Reading folder"
	for _, width := range []int{42, 80, 120} {
		m.width = width
		detail, _ := m.detail()
		for label, line := range map[string]string{"Scanning 50%": m.titleBar(), "Reading folder": detail} {
			plain := ansi.Strip(line)
			if !containsLogo(plain, b) || !strings.Contains(plain, label) || ansi.StringWidth(line) >= width {
				t.Errorf("bad progress at %d columns: %q", width, plain)
			}
		}
	}
}

func TestOverviewBroomFitsAlongsideSummary(t *testing.T) {
	m, _ := redesignFixture(t)
	for _, tc := range []struct {
		width, height int
		plain, want   bool
	}{
		{196, 36, false, true},
		{120, 24, true, true},
		{80, 24, false, false},
		{120, 15, false, false},
	} {
		m.width, m.height, m.plainColor = tc.width, tc.height, tc.plain
		b := m.broom("compact")
		screen := ansi.Strip(m.render())
		for _, row := range b.frame(0) {
			if strings.Contains(screen, ansi.Strip(row)) != tc.want {
				t.Fatalf("wrong broom at %dx%d:\n%s", tc.width, tc.height, screen)
			}
		}
		for _, line := range strings.Split(screen, "\n") {
			if ansi.StringWidth(line) >= tc.width {
				t.Fatalf("line overflows %d columns: %q", tc.width, line)
			}
		}
		if !strings.Contains(screen, "cleanup candidate") || !strings.Contains(screen, "Projects") {
			t.Fatal("lost summary or categories", screen)
		}
	}
}
