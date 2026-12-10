package main

import (
	"embed"
	"encoding/json"
	"strings"
	"sync"
	"time"
)

// The welcome screen's logo is a broom sweeping dust toward a pile, made with
// ohmyascii from logo/sweep.ascii.json and baked into frames of colored text
// by logo/bake.ts. Each size has a dark and a light bake. The TUI ticks every
// 100ms while busy, which matches the bake's 10 frames per second.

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

// logoAnimation returns the "full" or "compact" bake for the theme.
func logoAnimation(size string, dark bool) *logoBake {
	logoOnce.Do(func() {
		logoBakes = map[string]*logoBake{}
		for _, s := range []string{"full", "compact"} {
			for _, theme := range []string{"dark", "light"} {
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
	theme := "light"
	if dark {
		theme = "dark"
	}
	return logoBakes[size+"-"+theme]
}

// frame returns the lines of a frame, wrapping past the last one.
func (b *logoBake) frame(i int) []string {
	return strings.Split(b.Frames[max(0, i)%len(b.Frames)], "\n")
}

func logoFrame(since, now time.Time) int {
	return int(max(0, now.Sub(since)) / logoFrameTime)
}
