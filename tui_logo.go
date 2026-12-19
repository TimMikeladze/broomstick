package main

import (
	"embed"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// Run bun logo/bake.ts to regenerate the terminal frames and README logo.
//go:generate bun logo/bake.ts

//go:embed logo/sweep-*.json
var logoFiles embed.FS

const logoFrameTime = 100 * time.Millisecond

type logoBake struct {
	FPS    int      `json:"fps"`
	Cols   int      `json:"cols"`
	Rows   int      `json:"rows"`
	Frames []string `json:"frames"`
}

var (
	logoOnce  sync.Once
	logoBakes map[string]*logoBake
)

func logoAnimation(size string, dark bool) *logoBake {
	if dark {
		return logoForTheme(size, "dark")
	}
	return logoForTheme(size, "light")
}

func (m *tuiModel) broom(size string) *logoBake {
	if m.plainColor {
		return logoForTheme(size, "plain")
	}
	return logoAnimation(size, themeDark)
}

func logoForTheme(size, theme string) *logoBake {
	logoOnce.Do(func() {
		logoBakes = map[string]*logoBake{}
		for _, s := range []string{"full", "compact", "inline"} {
			themes := []string{"dark", "light"}
			if s != "inline" {
				themes = append(themes, "plain")
			}
			for _, theme := range themes {
				data, err := logoFiles.ReadFile("logo/sweep-" + s + "-" + theme + ".json")
				if err != nil {
					panic(err)
				}
				var b logoBake
				if err := json.Unmarshal(data, &b); err != nil {
					panic(err)
				}
				logoBakes[s+"-"+theme] = &b
			}
		}
	})
	return logoBakes[size+"-"+theme]
}

// frame returns the lines of a frame, wrapping past the last one.
func (b *logoBake) frame(i int) []string {
	return strings.Split(b.Frames[max(0, i)%len(b.Frames)], "\n")
}

func logoFrame(since, now time.Time) int {
	return int(max(0, now.Sub(since)) / logoFrameTime)
}

// A single line only has room for the sparks from the sweep.
func sweepSpark(now time.Time) string {
	frame := int(now.UnixMilli() / logoFrameTime.Milliseconds())
	return logoAnimation("inline", themeDark).frame(frame)[0]
}

// Keep the scan details together. When the drawing would shorten a line
// or crowd the category table, use the original full-width summary.
func (m *tuiModel) overviewLogo(lines []string, room int) []string {
	broom := m.broom("compact")
	if room < broom.Rows+1 || m.height < 24 || len(lines) > broom.Rows+1 {
		return lines
	}
	for _, line := range lines {
		if broom.Cols+2+ansi.StringWidth(line) >= m.width {
			return lines
		}
	}
	frame := 0
	if m.scanning {
		frame = logoFrame(m.scanStarted, time.Now())
	}
	out := broom.frame(frame)
	// The summary already ends with an empty row above the table.
	details := lines[:len(lines)-1]
	top := (broom.Rows - len(details)) / 2
	for i, line := range details {
		out[top+i] += "  " + line
	}
	return append(out, "")
}
