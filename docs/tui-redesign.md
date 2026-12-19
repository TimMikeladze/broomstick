# Terminal redesign

The terminal answers three questions in order: how full the disk is, what can go, and how to remove it safely. The redesign keeps the scan engine, the removal guards and the typed `delete` confirmation. It changes layout, navigation, scan feedback and the details shown for each row.

## Views

Nine tabs, the first eight in the order of a cleanup session. The bar fits 80 columns with full labels; the Queue label drops its count to fit. Narrower terminals show the active label and the digits of the others.

| Key | View | Contents |
| --- | --- | --- |
| `1` | Overview | Capacity, scanned total, reclaimable total, change since the last scan, access hint, categories |
| `2` | Browse | Folders with a share-of-parent bar, or a treemap with `t`. `f` searches every saved path from here (Find), shown as a collapsed tree |
| `3` | Files | Largest files with age |
| `4` | Cleanup | Candidates with action and age columns, reclaimable total in the title |
| `5` | Growth | Directory changes since a baseline, colored by direction |
| `6` | Charts | Unchanged charts; the treemap is restyled in [Treemap polish](treemap-polish.md) |
| `7` | Disk | APFS volumes, snapshots and open unlinked files above the scan issues table |
| `8` | Agents | Folders kept by coding agents, largest first (see [Agents tab](agents-tab.md)) |
| `9` | Queue | Paths marked for deletion with count and size in the title, tab label and confirmation |

`f` opens Find, `c` Charts and `i` Disk. Find is highlighted under Browse in the tab bar. Tab and Shift+Tab cycle the nine tabs. Left and Right stay ignored (see 89dd640).

## Layout

One `layout()` call returns the header lines, the body height and the footer lines. `bodyHeight()`, paging and treemap hit testing all read it.

- Title bar: name, scan root, capacity meter and scan age.
- Tab bar.
- View title, then view summary lines (Overview, Disk).
- Body: the table. At 100 columns and wider an inspector pane takes the right third. Charts always use the full width.
- Footer: a status line (toast, filter input, progress) and a key bar. Without the inspector, two detail lines for the selected row sit above them.

## Inspector

The selected row's full path, allocated, private and logical sizes with bars, modification date and age, category, cleanup action and advice, queue state, partial-coverage reason, and its five largest saved subfolders. Overview rows list the largest saved paths in that category. Disk rows show the error and, for access errors, the Full Disk Access shortcut.

## Scan feedback

Scans no longer block the keyboard when a report is already loaded. The broom sweeps beside the Overview summary while a scan runs. The title bar shows progress against the previous scan's entry count, the entry count and elapsed time. The first scan fills the body with the entry count, entries per second, elapsed time and the path being read. Above that, a broom sweeps dust across the floor when the terminal has room (see [Logo animation](logo.md)). A rescan keeps the open tab, folder and selection when they still exist. Deletion and scans can run at the same time.

## Item actions

- `y` copies the selected path with `pbcopy`, falling back to OSC 52.
- `O` reveals the selected path in Finder with `open -R`.
- `F` on Disk opens the Full Disk Access pane in System Settings.
- `:` or Ctrl+K opens a command palette listing every action with its key, filtered as you type.

## Look

A theme picks light or dark colors from the terminal's reported background. Selection is a full-row background plus `›`. Mark state keeps `[x]`, `[~]` and `[ ]`, so nothing depends on color alone. Toasts are colored by outcome and expire after six seconds. Help, the palette, the baseline picker and the deletion confirmation draw as centered boxes on wide terminals and full screens on narrow ones.

## Checklist

- Done: spec, theme and layout, tab set, inspector, Overview and Disk summaries, scan feedback, Queue totals and size order, table columns, palette, item actions, help, tests, docs and screenshots, live check at 80x24, 120x40 and 42x11 on a sandboxed fixture home.
- Left: nothing in scope. The light theme was checked as rendered output, not in a terminal with a light background.
