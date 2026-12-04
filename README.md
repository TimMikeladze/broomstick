# Disk Audit

Find which files and folders use space on macOS, compare scans over time, and preview items you want to remove.

## Get started

You need macOS, [Go 1.26 or later](https://go.dev/dl/), and Xcode or the Apple Command Line Tools. If you need the command line tools, run `xcode-select --install`.

```sh
git clone https://github.com/TimMikeladze/disk-audit.git
cd disk-audit
go build -o disk-audit .
./disk-audit tui --root "$HOME/Downloads"
```

This opens a terminal view of your Downloads folder. Run `./disk-audit` to audit the Mac's writable Data volume. The terminal app saves scan reports locally. File removal requires a separate confirmation.

## Find what uses space

| Key | Action |
| --- | --- |
| `2` | Browse folders. Use the arrows to select a row, Enter to open a folder, and Left to go back. |
| `3` | List the largest files in the scan. |
| `f` | Search saved paths and categories. Press Enter to finish typing, then Enter on a result to open it in Browse. |
| `8` | See why paths were skipped, with examples, in Coverage. |
| `?` / `q` | Show all shortcuts or quit. |

In Browse, press `/` to filter the current folder or `s` to change the size used for sorting. Find searches directories and ranked files saved in the report. Open a folder in Browse to see its current contents.

If Coverage shows access errors for folders you need, give your terminal app Full Disk Access in **System Settings → Privacy & Security → Full Disk Access**, reopen the terminal, and scan again. File permissions and macOS system protections still apply.

For a text report, run `./disk-audit scan --root "$HOME/Downloads"`. Omit `--root` to scan the Data volume. Use `./disk-audit doctor` to see APFS volume and container sizes, snapshots, and visible open unlinked files.

## Compare scans

The terminal app saves scans in `~/Library/Application Support/disk-audit` and loads the latest saved scan for the selected folder. Press `r` to scan again, then `5` for Growth. Growth compares the current scan with the newest compatible earlier scan. Press `b` to choose an older baseline.

To save and compare reports from the command line, run the first scan now and the second after the period you want to measure.

```sh
# Save a baseline.
./disk-audit scan --root "$HOME/Downloads" --save before.json.gz

# Scan the same folder again later and compare.
./disk-audit scan --root "$HOME/Downloads" --save after.json.gz
./disk-audit compare before.json.gz after.json.gz
```

`--save` creates a new file. Use a fresh filename for each scan. Saved reports contain local paths and use owner-only file permissions. `compare` requires matching roots, volumes, home directories, and report depths. To open a saved report in the terminal app, run `./disk-audit tui --from after.json.gz`.

## Review cleanup

Press `4` to see cleanup candidates whose most recent modification was at least seven days ago. Press `o` to include newer items. Review the path and any advice about the tool that owns it, especially for Git worktrees, VMs, and simulators.

1. Select an item in Browse, Files, or Cleanup and press `t` to preview moving it to Finder Trash. For several items, press Space on each row and `9` to review the set before pressing `t`.
2. Check the paths and press `y` to confirm or Esc to cancel. Items in Finder Trash can keep using space until you empty it.
3. Press `r` to refresh folder totals after cleanup.

For permanent deletion, press `d` to preview, then type `delete` and press Enter to confirm. If deletion is interrupted after staging, Disk Audit reports where the remaining files are. See [bulk cleanup](docs/bulk-cleanup.md) for marking a whole filtered list.

From the command line, `plan` lists candidates and `trash` previews one item. Replace `old-installer.dmg` with the name of a file you want to review.

```sh
./disk-audit plan --root "$HOME/Downloads"
./disk-audit trash "$HOME/Downloads/old-installer.dmg"
```

`plan --days 0` includes candidates of any age. Add `--rank allocated` to rank by total allocated bytes. The default is private bytes.

`trash` and `delete` apply only with `--apply` and confirmation in an interactive terminal. They accept eligible files or folders you own on your home volume, inside your home directory or directly inside `/private/tmp`. Use the resolved path if a parent folder is a symlink. Use `--measure` to scan a folder during the preview for a fresh size estimate.

## Read the sizes

| Column | Meaning |
| --- | --- |
| Allocated | Blocks assigned to an item. APFS clones can share blocks, and hard-linked files count once per scan. |
| Private | Blocks APFS reports as exclusive to a file. A `+` marks rows with incomplete private measurements. |
| Logical | The apparent file size. A sparse VM image can have a much larger logical size than its allocated size. |

Overview shows free space for the whole volume and allocation under the selected scan root. Shared blocks, APFS snapshots, open unlinked files, and skipped paths can account for differences. A directory marked `[partial]` has an unreadable or changed entry somewhere inside it.

Run `./disk-audit --help` for commands or `./disk-audit scan --help` for scan options. `--depth` sets how many folder levels appear in the report. The scan still traverses deeper folders on the same filesystem. `scan`, `doctor`, `plan`, and `compare` support `--json`.

## Development

```sh
go test ./...
go vet ./...
```
