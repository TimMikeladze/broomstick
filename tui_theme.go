package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// Styles shared by every view. applyTheme swaps them when the terminal
// reports its background, so the same code serves light and dark terminals.
var (
	titleStyle     lipgloss.Style
	activeStyle    lipgloss.Style
	tabStyle       lipgloss.Style
	tabActiveStyle lipgloss.Style
	accentStyle    lipgloss.Style
	mutedStyle     lipgloss.Style
	faintStyle     lipgloss.Style
	goodStyle      lipgloss.Style
	badStyle       lipgloss.Style
	warnStyle      lipgloss.Style
	keyStyle       lipgloss.Style
	headStyle      lipgloss.Style
	barStyle       lipgloss.Style
	growStyle      lipgloss.Style
	plainStyle     = lipgloss.NewStyle()
	themeDark      = true
)

// Fixed categorical order, so a folder keeps its color while its rank changes
// only when the data does. Past eight slots, folders fold into "Other".
var chartPalette = []lipgloss.Style{
	lipgloss.NewStyle().Foreground(lipgloss.Color("#338ced")),
	lipgloss.NewStyle().Foreground(lipgloss.Color("#e76624")),
	lipgloss.NewStyle().Foreground(lipgloss.Color("#00a888")),
	lipgloss.NewStyle().Foreground(lipgloss.Color("#d28e05")),
	lipgloss.NewStyle().Foreground(lipgloss.Color("#e24d8b")),
	lipgloss.NewStyle().Foreground(lipgloss.Color("#0aac23")),
	lipgloss.NewStyle().Foreground(lipgloss.Color("#9887ef")),
}

func init() { applyTheme(true) }

func applyTheme(dark bool) {
	themeDark = dark
	pick := lipgloss.LightDark(dark)
	accent := pick(lipgloss.Color("#2f5fd0"), lipgloss.Color("#7aa2f7"))
	onAccent := pick(lipgloss.Color("#ffffff"), lipgloss.Color("#16161e"))
	muted := pick(lipgloss.Color("#646a7c"), lipgloss.Color("#8b90a5"))
	faint := pick(lipgloss.Color("#c3c8d6"), lipgloss.Color("#3a3f52"))
	selected := pick(lipgloss.Color("#d8e3fc"), lipgloss.Color("#2c3a5c"))
	onSelected := pick(lipgloss.Color("#10131c"), lipgloss.Color("#ffffff"))
	good := pick(lipgloss.Color("#17804a"), lipgloss.Color("#5fd38d"))
	bad := pick(lipgloss.Color("#c42c48"), lipgloss.Color("#f7768e"))
	warn := pick(lipgloss.Color("#946200"), lipgloss.Color("#e0af68"))

	titleStyle = lipgloss.NewStyle().Bold(true)
	activeStyle = lipgloss.NewStyle().Bold(true).Background(selected).Foreground(onSelected)
	tabStyle = lipgloss.NewStyle().Foreground(muted)
	tabActiveStyle = lipgloss.NewStyle().Bold(true).Background(accent).Foreground(onAccent)
	accentStyle = lipgloss.NewStyle().Foreground(accent)
	mutedStyle = lipgloss.NewStyle().Foreground(muted)
	faintStyle = lipgloss.NewStyle().Foreground(faint)
	goodStyle = lipgloss.NewStyle().Foreground(good)
	badStyle = lipgloss.NewStyle().Foreground(bad)
	warnStyle = lipgloss.NewStyle().Foreground(warn)
	keyStyle = lipgloss.NewStyle().Bold(true).Foreground(accent)
	headStyle = lipgloss.NewStyle().Bold(true).Foreground(muted)
	barStyle = chartPalette[0]
	growStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#eb6263"))
}

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func spinner(now time.Time) string {
	return spinnerFrames[now.UnixMilli()/100%int64(len(spinnerFrames))]
}

// keyHints renders "key label" pairs for the key bar.
func keyHints(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, keyStyle.Render(pairs[i])+" "+mutedStyle.Render(pairs[i+1]))
	}
	return strings.Join(parts, "  ")
}

// meterBar draws share of width as a filled run on a faint track.
func meterBar(share float64, width int, fill lipgloss.Style) string {
	if width <= 0 {
		return ""
	}
	bar := hbar(share, width)
	return fill.Render(bar) + faintStyle.Render(strings.Repeat("░", max(0, width-len([]rune(bar)))))
}

func thousands(n int64) string {
	s := fmt.Sprintf("%d", max(n, -n))
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if n < 0 {
		return "-" + s
	}
	return s
}

// ageShort is a compact age for table columns: 5m, 3h, 2d, 4mo, 2y.
func ageShort(unix int64, now time.Time) string {
	if unix <= 0 {
		return ""
	}
	d := now.Sub(time.Unix(unix, 0))
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	case d < 730*24*time.Hour:
		return fmt.Sprintf("%dmo", int(math.Round(d.Hours()/24/30.44)))
	}
	return fmt.Sprintf("%dy", int(math.Round(d.Hours()/24/365.25)))
}

// ago describes how long before now t was, for the title bar and inspector.
func ago(t, now time.Time) string {
	d := now.Sub(t)
	unit := func(n int, name string) string {
		if n == 1 {
			return "1 " + name + " ago"
		}
		return fmt.Sprintf("%d %ss ago", n, name)
	}
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return unit(int(d.Minutes()), "minute")
	case d < 24*time.Hour:
		return unit(int(d.Hours()), "hour")
	case d < 60*24*time.Hour:
		return unit(int(d.Hours()/24), "day")
	case d < 730*24*time.Hour:
		return unit(int(math.Round(d.Hours()/24/30.44)), "month")
	}
	return unit(int(math.Round(d.Hours()/24/365.25)), "year")
}

func clock(d time.Duration) string {
	s := int(d.Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
