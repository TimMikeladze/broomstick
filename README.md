<h1 align="center"><img src="logo/broomstick.svg" width="420" alt="Broomstick"></h1>

Broomstick shows what's taking up space on your Mac and what's grown since your last scan. Browse folders in the terminal or ask [Claude Code or Codex](#use-claude-code-or-codex) to suggest files to remove.

## Get started

Install with [Homebrew](https://brew.sh/) on macOS 13 or newer.

```sh
brew install timmikeladze/broomstick/broomstick
broomstick
```

Press `2` to browse folders, then `t` to switch to the treemap. Larger boxes use more disk space. Press Enter to open a folder and Backspace to go up.

[![Treemap of a home folder in Broomstick](docs/screenshots/treemap.png)](docs/screenshots/treemap.png)

The first scan covers your Mac's writable Data volume. When the scan finishes, the header shows free space and total capacity. On later launches, Broomstick opens the latest saved scan while a new one runs. Use `broomstick --no-scan` to skip the background scan.

If Broomstick can't read a folder, press `F` to open Full Disk Access in System Settings. Allow your terminal, reopen it and run `broomstick` again.

## Browse a scan

| Key | Action |
| --- | --- |
| `1` | See [disk usage by category](docs/screenshots/overview.png). |
| `3` | List the largest files. |
| `5` | See what's grown. Press `b` to choose an earlier scan. |
| `6` | Chart disk usage and free space over time. |
| `7` | Check APFS snapshots, unreadable paths and deleted files still held open. |
| `8` | See [how much space coding agents use](docs/agents-tab.md). |
| `f` | Search the scan by path or category. |
| `O` | Reveal the selected path in Finder. |

Press `r` to rescan, `?` for all shortcuts or `q` to quit.

## Review cleanup

1. Press `4` to see cleanup candidates last modified at least seven days ago. Press `o` to include newer items.
2. Press Space to add a path to the [Queue](docs/screenshots/queue.png). The Queue carries over between sessions.
3. Press `9` to review the Queue. Here, Space selects rows for deletion. Press `x` to remove rows from the Queue without deleting files.
4. Press `d` to preview the selected paths. **If nothing is selected, the preview includes every path matching the current filter, even rows off screen.**
5. Check the full paths. To delete them permanently, type `delete` and press Enter.

Broomstick updates the saved totals using each deleted item's last recorded size. Press `r` for exact totals. See [bulk cleanup](docs/bulk-cleanup.md) for filtering, marking folders and stopping a deletion.

<a id="let-claude-code-or-codex-pick-what-to-delete"></a>

## Use Claude Code or Codex

```sh
broomstick skill install
```

Start a new session and try this prompt.

> Use Broomstick to find 10 GB I can free on my Mac. Check for active builds, show me each path and its size, and ask before adding anything to the Queue.

The [skill](skills/broomstick/SKILL.md) tells the agent to queue only paths you approve. Run `broomstick` and press `9` to [review them](#review-cleanup). Approving a path for the Queue doesn't delete it.

After `brew upgrade broomstick`, rerun `broomstick skill install` to update both copies of the skill.

## Command line

```sh
broomstick scan --root .    # Show disk usage in the current folder
broomstick plan --root .    # Rank cleanup candidates in this folder
broomstick agent --root .   # Print a read-only JSON report
broomstick agent            # Use the latest saved scan
broomstick queue            # List queued paths
broomstick delete PATH      # Preview deletion of one path
broomstick version          # Print the version and check for a newer release
broomstick --help           # List all commands
```

See [agent integrations](docs/agent-mode.md) for the JSON fields, Queue commands and more prompts.

## Build from source

Requires macOS, [Go 1.26 or newer](https://go.dev/dl/) and Xcode or the Apple Command Line Tools (`xcode-select --install`).

```sh
git clone https://github.com/TimMikeladze/broomstick.git
cd broomstick
go test ./...
go build -o broomstick .
./broomstick
```

See [Releasing](docs/releasing.md) to update the Homebrew package.

## Update

```sh
brew upgrade broomstick
```

Once a day, Broomstick asks GitHub for the latest release and shows `v0.4.13 available · brew upgrade broomstick` in the header when there's a newer one. `broomstick version` checks right away. Set `BROOMSTICK_NO_UPDATE_CHECK=1` to turn the check off. Builds from source report `dev` and never check. See [Update check](docs/update-check.md) for the request it sends.

## Uninstall

```sh
brew uninstall broomstick
```

To remove [saved scans and the Queue](docs/files-on-disk.md), delete `~/Library/Application Support/broomstick`. If you installed the skill, remove `~/.claude/skills/broomstick` and `~/.agents/skills/broomstick`. Scans you saved with `--save` stay at the paths you chose.

## License

[MIT](LICENSE)
