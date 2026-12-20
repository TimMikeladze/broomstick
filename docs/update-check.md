# Update check

Broomstick tells you when a newer release is out, so people who never open GitHub still hear about fixes.

## What it does

- The release build stamps the tag into the binary with `-ldflags "-X main.version=$tag"`. A plain `go build` reports `dev` and never checks.
- `broomstick version` prints the version, asks GitHub for the latest release (5 second timeout) and prints `brew upgrade broomstick` when a newer one exists.
- The TUI checks at most once a day. It reads `~/Library/Application Support/broomstick/update.json` and only asks GitHub when the last check is more than 24 hours old. A newer release shows as `v0.4.13 available · brew upgrade broomstick` in the title bar, where the root path normally sits.
- The request is `GET https://api.github.com/repos/TimMikeladze/broomstick/releases/latest` with `User-Agent: broomstick/<version>` and nothing else. `/releases/latest` skips drafts and prereleases.
- A failed request is silent. Its time is still saved, so a machine offline for a week makes one request a day, not one per launch.
- `BROOMSTICK_NO_UPDATE_CHECK=1` turns off every network request, in the TUI and in `broomstick version`.

## Pieces

- `update.go`: `version`, `newerVersion`, the cache file, `fetchLatest` and `latestRelease`, which combines them.
- `tui.go`: `Init` runs the check as a command. The result arrives as `tuiUpdate`.
- `tui_view.go`: `titleBar` shows the notice.
- `main.go`: `version`, `--version` and `-v`.
- `docs/releasing.md`: the build step passes the tag through `-ldflags`.

## Status

Done: spec, code, tests, docs. Shipped in v0.4.13; earlier builds have no version and never check.
