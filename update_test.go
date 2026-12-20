package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestNewerVersion(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"v0.4.13", "v0.4.12", true},
		{"v0.10.0", "v0.9.9", true},
		{"v1.0.0", "v0.99.99", true},
		{"v0.4.12", "v0.4.12", false},
		{"v0.4.11", "v0.4.12", false},
		{"v0.5.0", "dev", false},
		{"v0.5.0-rc1", "v0.4.12", false},
	} {
		if got := newerVersion(tc.a, tc.b); got != tc.want {
			t.Errorf("newerVersion(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestLatestReleaseAsksOnceADay(t *testing.T) {
	var hits atomic.Int32
	var fail atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if fail.Load() {
			http.Error(w, "rate limited", http.StatusForbidden)
			return
		}
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "broomstick/") {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}
		w.Write([]byte(`{"tag_name":"v0.5.0","name":"Broomstick v0.5.0"}`))
	}))
	defer server.Close()
	old := releaseURL
	releaseURL = server.URL
	defer func() { releaseURL = old }()

	dir, now, ctx := t.TempDir(), time.Now(), context.Background()
	if got := latestRelease(ctx, dir, now); got != "v0.5.0" || hits.Load() != 1 {
		t.Fatalf("first check: %q after %d requests", got, hits.Load())
	}
	if got := latestRelease(ctx, dir, now.Add(23*time.Hour)); got != "v0.5.0" || hits.Load() != 1 {
		t.Fatalf("same day: %q after %d requests", got, hits.Load())
	}
	// A failed request keeps the last known release and waits another day.
	fail.Store(true)
	if got := latestRelease(ctx, dir, now.Add(25*time.Hour)); got != "v0.5.0" || hits.Load() != 2 {
		t.Fatalf("failed check: %q after %d requests", got, hits.Load())
	}
	if latestRelease(ctx, dir, now.Add(26*time.Hour)); hits.Load() != 2 {
		t.Fatalf("retried within a day of a failure: %d requests", hits.Load())
	}
}

func TestTitleBarShowsUpdate(t *testing.T) {
	m := newTUI(context.Background(), t.TempDir(), "", t.TempDir())
	m.width = 100
	m.update = "v9.0.0"
	if line := ansi.Strip(m.titleBar()); !strings.Contains(line, "v9.0.0 available · brew upgrade broomstick") {
		t.Fatalf("title bar %q has no update notice", line)
	}
	m.width = 40
	if line := ansi.Strip(m.titleBar()); !strings.Contains(line, "v9.0.0 available") || ansi.StringWidth(line) >= 40 {
		t.Fatalf("narrow title bar %q", line)
	}
}
