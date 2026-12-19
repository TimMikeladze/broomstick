package main

import (
	"embed"
	"encoding/json"
	"strings"
	"sync"
	"time"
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
	logoOnce.Do(func() {
		logoBakes = map[string]*logoBake{}
		for _, s := range []string{"full", "compact", "inline"} {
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

// The inline broom occupies the same columns at rest and during a sweep.
func inlineLogo(now time.Time, moving bool) string {
	frame := 0
	if moving {
		frame = int(now.UnixMilli() / logoFrameTime.Milliseconds())
	}
	return logoAnimation("inline", themeDark).frame(frame)[0]
}
