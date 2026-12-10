# Disk Audit

Find what takes up space on your Mac, compare scans, and preview cleanup from your terminal.

![Disk Audit Overview showing free space and disk usage by category](docs/screenshots/overview.png)

## Get started

Requires macOS and [Go 1.26 or newer](https://go.dev/dl/). If you don't have Xcode or the Apple Command Line Tools, run `xcode-select --install`.

```sh
git clone https://github.com/TimMikeladze/disk-audit.git
cd disk-audit
go build -o disk-audit .
./disk-audit
```

The first launch scans your Mac's writable Data volume and opens Overview. Later launches open the latest saved scan. Press `r` to scan again.

## Browse your disk

| Key | Action |
| --- | --- |
| `2` | Browse folders. Press Enter to open a folder and Backspace to go back. |
| `3` | See the largest files in the scan. |
| `f` | Search saved paths. |
| `5` | Compare with an earlier scan. Press `b` to choose a baseline. |
| `8` | See skipped paths and access errors. |
| `0` | See charts: volume use, a treemap you can open folders in with Enter or a click, categories, largest files, cleanup by action, category change, and free space across saved scans. |

Press `?` for all shortcuts or `q` to quit. Scans are saved in `~/Library/Application Support/disk-audit` and contain local paths.

If you see access errors for folders you need, grant your terminal Full Disk Access in **System Settings → Privacy & Security → Full Disk Access**. Reopen the terminal, launch Disk Audit, and press `r`.

## Review cleanup

Press `4` for cleanup candidates last modified at least seven days ago. Press `o` there to include newer items. Press Space to mark items and `9` to review Pending Deletion, or press `d` on an item to queue it and open the list. Press `/` to filter the list. In Pending Deletion, press `d` to preview the matching items, then type `delete` and press Enter to remove them permanently. See the [bulk cleanup guide](docs/bulk-cleanup.md) for batch marking.

![Pending Deletion showing marked paths, their sizes, and the preview shortcut](docs/screenshots/pending-deletion.png)

## Command line

```sh
./disk-audit scan     # Print a disk usage report
./disk-audit doctor   # Show APFS volumes, snapshots, and open unlinked files
./disk-audit agent --root "$HOME/Library/Developer"  # Produce a read-only JSON report
./disk-audit --help   # List all commands, including compare and plan
```

Run `./disk-audit scan --help` for scan options. For tests, run `go test ./...`.

Use [agent mode](docs/agent-mode.md) to give Codex or Claude a cleanup shortlist with sizes, coverage, and review instructions. The agent asks which items you approve and hands cleanup back to you.
