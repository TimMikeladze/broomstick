package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// version is stamped by the release build with -ldflags "-X main.version=$tag".
// A plain go build reports dev and never checks for updates.
var version = "dev"

var releaseURL = "https://api.github.com/repos/TimMikeladze/broomstick/releases/latest"

const (
	updateEvery    = 24 * time.Hour
	updateTimeout  = 5 * time.Second
	upgradeCommand = "brew upgrade broomstick"
)

type updateCache struct {
	Checked time.Time `json:"checked"`
	Latest  string    `json:"latest,omitempty"`
}

func updateChecksEnabled() bool {
	return version != "dev" && os.Getenv("BROOMSTICK_NO_UPDATE_CHECK") == ""
}

// newerVersion reports whether tag a is a later release than b. Both are
// vMAJOR.MINOR.PATCH; anything else is never newer.
func newerVersion(a, b string) bool {
	pa, okA := parseVersion(a)
	pb, okB := parseVersion(b)
	if !okA || !okB {
		return false
	}
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func parseVersion(tag string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(tag, "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func fetchLatest(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "broomstick/"+version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("release check: %s", resp.Status)
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&release); err != nil {
		return "", err
	}
	if _, ok := parseVersion(release.Tag); !ok {
		return "", fmt.Errorf("release check: unexpected tag %q", release.Tag)
	}
	return release.Tag, nil
}

// latestRelease returns the newest release tag, from the cache in dir when it
// is under a day old and from GitHub otherwise. A failed request still records
// the time, so an offline machine asks once a day rather than on every launch.
func latestRelease(ctx context.Context, dir string, now time.Time) string {
	path := filepath.Join(dir, "update.json")
	var cache updateCache
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &cache)
	}
	if !cache.Checked.IsZero() && now.Sub(cache.Checked) < updateEvery && !cache.Checked.After(now) {
		return cache.Latest
	}
	latest, err := fetchLatest(ctx)
	if errors.Is(ctx.Err(), context.Canceled) {
		return cache.Latest
	}
	if err == nil {
		cache.Latest = latest
	}
	cache.Checked = now
	if data, err := json.Marshal(cache); err == nil && os.MkdirAll(dir, 0o755) == nil {
		_ = os.WriteFile(path, data, 0o644)
	}
	return cache.Latest
}

func runVersion(ctx context.Context, out io.Writer) error {
	fmt.Fprintln(out, "broomstick", version)
	if !updateChecksEnabled() {
		return nil
	}
	latest, err := fetchLatest(ctx)
	if err != nil {
		return nil
	}
	if newerVersion(latest, version) {
		fmt.Fprintf(out, "%s is available. Run %s\n", latest, upgradeCommand)
	}
	return nil
}
