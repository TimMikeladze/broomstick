<h1 align="center"><img src="logo/broomstick.svg" width="420" alt="Broomstick"></h1>

<p align="center">See what's taking up space on your Mac. Compare scans in the terminal or ask your agents to find files to delete and queue them for your approval.</p>

<p align="center">
  <a href="#get-started">Install</a> ·
  <a href="#use-claude-code-or-codex">Claude Code &amp; Codex</a> ·
  <a href="docs/agent-mode.md#use-the-json-report-from-another-agent">JSON report</a>
</p>

[![Broomstick treemap showing which folders take up the most space in a home directory](docs/screenshots/treemap.png)](docs/screenshots/treemap.png)

<p align="center">
  <a href="docs/screenshots/overview.png"><img src="docs/screenshots/overview.png" width="32%" alt="Overview of disk usage and reclaimable space" title="Overview"></a>
  <a href="docs/screenshots/agents.png"><img src="docs/screenshots/agents.png" width="32%" alt="Disk space used by Claude Code, Cursor and Codex" title="Agent storage"></a>
  <a href="docs/screenshots/queue.png"><img src="docs/screenshots/queue.png" width="32%" alt="Cleanup Queue with two of five paths selected for review" title="Cleanup Queue"></a>
</p>

## Get started

Install on macOS 13 or newer with [Homebrew](https://brew.sh/). Homebrew selects the Apple silicon or Intel build.

```sh
brew install timmikeladze/tap/broomstick
```

Run `broomstick`, press `2` for Browse, then `t` to open the treemap above. Update Broomstick with `brew upgrade timmikeladze/tap/broomstick`.

<details>
<summary>Build from source</summary>

Requires macOS, [Go 1.26 or newer](https://go.dev/dl/), and Xcode or the Apple Command Line Tools (`xcode-select --install`).

```sh
git clone https://github.com/TimMikeladze/broomstick.git
cd broomstick
go build -o broomstick .
./broomstick
```

Use `./broomstick` from the checkout for the commands below.

</details>

<a id="let-claude-code-or-codex-pick-what-to-delete"></a>

## Use Claude Code or Codex

Install the [skill](skills/broomstick/SKILL.md) bundled with Broomstick. Run the same command after upgrading to refresh the installed skill.

```sh
broomstick skill install
```

Start a new Claude Code or Codex session and try this prompt.

> Use Broomstick to find 10 GB I can free on my Mac. Check for active builds, show me the paths and estimated savings, and ask before queueing anything.

The agent reads a saved scan or scans your home folder if there's no saved scan. It checks which caches and build outputs you can regenerate and adds only the paths you approve to the Queue, with a note for each.

Run `broomstick` and press `9` to review the Queue. Press `d` to preview deletion. With no rows selected, the preview covers every matching path, including anything already queued. Type `delete` and press Enter to confirm permanent deletion.

You can also install the skill from GitHub for agents detected by [skills.sh](https://skills.sh). The skill tells the agent to install Broomstick with Homebrew if it's missing.

```sh
npx skills add TimMikeladze/broomstick -g -y
```

For other tools, `broomstick agent --root .` returns a read-only JSON report for the current directory. See [agent integrations](docs/agent-mode.md) for example prompts, the report fields and Queue permissions.

## Browse your disk

The first launch scans your Mac's writable Data volume and shows its progress. Later launches open the latest saved scan and start a fresh scan in the background; you can keep browsing while it runs. Pass `--no-scan` to open the saved scan without scanning. Press `r` to scan again. The broom beside the Overview summary sweeps during the scan. In smaller terminals, a moving sparkle beside `Scanning` shows that the scan is running.

Overview shows how full the volume is, how much the cleanup candidates hold, what's in the Queue, what changed since the last scan, and allocation by category. Press Enter on a category to list its saved paths in Find.

| Key | Action |
| --- | --- |
| `2` | Browse folders with each one's share of its parent. Enter opens a folder and Backspace goes back. Press `t` to switch Browse to a treemap of the open folder, and back to the list. |
| `f` | Find saved paths by words from the path or category. Results nest under the closest matching folder and start collapsed: Enter expands or collapses a row marked `▸`, and opens any other row. Backspace selects the parent row. |
| `3` | See the largest files in the scan. |
| `5` | Compare with an earlier scan. Press `b` to choose a baseline. |
| `6` | See charts: volume use, a treemap you can open folders in with Enter or a click, categories, largest files, cleanup by action, category change, and free space across saved scans. |
| `7` | See APFS volumes and snapshots, deleted files still held open, and the paths the scan couldn't read. |
| `8` | See how much space coding agents use: `~/.claude`, `~/.codex`, the Claude app, Cursor, Gemini CLI and others. Enter opens a folder in Browse. |
| `y` / `O` | Copy the selected path, or reveal it in Finder. |
| `:` | Search every command by name. |

In a terminal 100 columns or wider, a pane on the right describes the selected row: its sizes, age, category, cleanup advice, mark state and largest subfolders. Press `?` for all shortcuts or `q` to quit. Scans are saved in `~/Library/Application Support/broomstick` and contain local paths. Broomstick keeps the 10 newest plus the oldest scan of each of the last 12 months, for Growth baselines. Scans saved under the old name, `disk-audit`, move there on the first launch.

The treemap draws each folder as a box sized by its allocation, with its own subfolders nested inside when there's room. ↑↓ select a top-level box, Enter or a click opens it, and Backspace or a right click goes up. Hovering a box shows its path, size and share below the map. Folders too small to label fold into "Other", and Space marks the selected folder for the Queue.

Press `8` to see [how much disk space your coding agents use](docs/agents-tab.md). This works without installing the skill. The pane on the right says what each agent cleans up on its own, such as Claude Code removing transcripts older than `cleanupPeriodDays`.

If you see access errors for folders you need, press `F` to open **System Settings → Privacy & Security → Full Disk Access** and allow your terminal. Reopen the terminal, launch Broomstick, and press `r`.

## Review cleanup

Press `4` for cleanup candidates last modified at least seven days ago, with their cleanup action and age. Press `o` there to include newer items. Press Space to mark items and `9` to review the Queue, or press `d` on an item to queue it and open the list. The Queue tab shows the number of marked paths and their size. Press `/` to filter the list. In the Queue, Space selects rows and `a` selects all of them. `d` previews deleting the selected rows, or every matching row when none are selected; `D` previews every matching row whatever is selected. Type `delete` and press Enter to remove them permanently. `x` takes the selected rows, or the one under the cursor, out of the Queue without deleting anything.

Deletion runs in the background, and you can keep browsing, marking and scanning while it runs. The items being deleted collapse into one block at the top of the Queue with the bytes freed so far and the path being deleted now. Ctrl+C stops before the next item; a half-deleted folder moves back to its original name.

![Queue while deleting: 2 of 3 items done, 241.17 MB of 298.84 MB freed, node_modules being deleted now](docs/screenshots/deleting.png)

When it finishes, Broomstick doesn't scan again. It takes the deleted sizes off their folders, categories and the scan total, reads the volume's free space, and saves the adjusted scan, so the next launch and `broomstick agent` see the deletion too. Press `r` when you want exact totals. See the [bulk cleanup guide](docs/bulk-cleanup.md) for batch marking.

## Command line

```sh
broomstick scan     # Print a disk usage report
broomstick doctor   # Show APFS volumes, snapshots, and open unlinked files
broomstick skill    # Read the bundled Claude Code and Codex skill
broomstick agent    # Generate a JSON cleanup report from the newest saved scan
broomstick agent --root .  # Scan this folder and print a JSON cleanup report
broomstick queue    # List the Queue; queue add PATH adds to it
broomstick delete PATH   # Preview deleting one path; --apply deletes it after you type delete
broomstick --help   # List all commands, including compare and plan
```

Run `broomstick scan --help` for scan options. For tests, run `go test ./...`. See [Releasing](docs/releasing.md) to update the Homebrew package.

## Uninstall

Broomstick writes only to `~/Library/Application Support/broomstick` (scans, `queue.json`), plus the skill files if you installed them and any `scan --save` path you chose. See [Files Broomstick writes](docs/files-on-disk.md).

```sh
brew uninstall broomstick
rm -rf ~/Library/Application\ Support/broomstick
rm -rf ~/.claude/skills/broomstick ~/.agents/skills/broomstick
```

## License

MIT. See [LICENSE](LICENSE).
