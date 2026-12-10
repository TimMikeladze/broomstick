# Terminal workflows

Broomstick opens on an overview of the current scan. Show volume free space separately from the allocation measured under the scan root. Summarize the reclaimable private bytes in cleanup candidates, the queue, the change since the newest compatible scan, and unreadable paths with the key that opens Full Disk Access. Rank categories by measured allocation and show each category's share. Enter on a category opens matching saved paths.

Number the nine tabs from left to right: Overview, Browse, Files, Cleanup, Queue, Growth, Charts and Disk in the order of a cleanup session, then Agents. At 80 columns every label fits, with the Queue count dropped from its label; narrower terminals show the active label and the other digits. Find is a search mode of Browse and takes the Browse slot while it is open.

Enter opens the selected folder in Browse and Backspace returns to its parent. Use Tab or Shift+Tab to switch views. Left and Right are ignored.

1. Use `1` to `9` for the tabs, `f` for Find, `c` for Charts, `i` for Disk, `:` or Ctrl+K for the command palette, and `?` for key help. Find matches path and category words across saved directories and ranked files. Deduplicate paths, nest each result under the closest matching folder and start collapsed (see [Find as a tree](find-tree.md)). Enter expands a result with nested results and otherwise opens a directory or reveals a file in its parent. Keep `/` as a filter for the current table. Use category bars and narrow layouts that keep filenames visible.
2. In Growth, pick the newest compatible earlier scan by scan time. Add a baseline picker on `b` and keep the active comparison while the picker is open. Reuse the CLI's compatibility rules. Load reports one at a time and keep only the newest compatible report plus the filenames and summaries for the picker. History loads in the background after a report opens, so Overview can show the change without blocking keys.
3. Update the usage guide and verify the workflow on a fixture in both compact and wide terminals. Cover saved scans missing ranked data, duplicate Find results, incompatible or corrupt history, returning to the selected path, and resize behavior.

Find uses saved paths, so it can miss files outside the rankings and directories below the report depth. Going to a folder reads the live filesystem. Permanent deletion in the terminal starts in the Queue and requires confirmation. See [Bulk cleanup](bulk-cleanup.md) for marking and filtering.

## Browse as a treemap

`t` in Browse switches between the list and a treemap of the open folder. The treemap fills the screen and lists the boxes below it when there is room for both. It works like the Charts treemap: ↑↓ select a box, Enter or a click opens it, and Backspace or a right click goes up. Files holding at least 1% of the folder get their own box, up to six, taken out of "Files and small folders". Space and `d` mark the selected folder or file, and `y` and `O` copy or reveal it. A box that spans folders, such as `Users/tim/`, can't be marked from here; open it first. The mode stays on as you move between folders, and `t` returns to the list with the same item selected. Browse turns on mouse reporting only while the treemap shows.

## Scanning

`r` scans in the background. With a report loaded, every view keeps working and the title bar shows progress against the previous scan's entry count. The first scan fills the screen with the entry count, rate, elapsed time and the folder being read. When the scan finishes, the open tab, folder and selected row stay put if the new report still has them.

## Inspector

At 100 columns and wider, the right third of the screen describes the selected row: full path, private, allocated and logical bytes, share of the open folder, modification date and age, category, cleanup action and advice, queue state, partial-coverage reason, and the largest saved subfolders. Overview rows list the largest saved paths in the category. Disk rows explain the error and how to fix access errors. Narrower terminals show the path and one detail line above the key bar.

## Disk

`8` or `i` opens Disk. The top lists the APFS container, each volume's allocation and snapshot count, and deleted files that are still held open, read in the background with `diskutil` and `lsof`. Below them, the table lists the scan issues recorded in the report. `F` opens the Full Disk Access pane in System Settings.

## Agents

`9` lists the folders coding agents keep in the home folder, such as `~/.claude`, `~/.codex` and the Claude app's support folder, largest first, with the total in the title. Enter opens a folder in Browse, where its subfolders can be marked. Rows in Agents can't be marked. See [Agents tab](agents-tab.md) for the folders it looks for.

## Item actions

`y` copies the selected path with `pbcopy`, falling back to the terminal clipboard (OSC 52). `O` reveals it in Finder with `open -R`. Both work on table rows and on the selected treemap box.

## Charts

`7` or `c` opens Charts, a scrollable page of bar charts drawn from the current scan. It shows volume use, a treemap of the folder open in Browse, categories by allocation, the largest files, cleanup candidates grouped by action in private bytes, category change since the Growth baseline, and free space and scanned allocation across compatible saved scans. The treemap draws each subfolder as a box whose area follows its allocation, with that folder's own subfolders nested inside when the box has room. A folder that is at least 90% one subfolder shows as one box, such as `Users/tim/`. Up to thirteen folders get their own color; folders under 1%, past the thirteenth or too thin for a label fold into "Other". Nested boxes smaller than 16 cells, or too thin to label, fold into "Rest". Folder sizes include their children, so the treemap adds a box for files and folders below the scan's size floor. Paths deleted from the Queue drop out of the charts the same way they drop out of the tables.

Boxes are separated by gutters rather than rules: the terminal background between top-level boxes and a dark shade of the folder's hue inside them. A folder with nested boxes gets a header row with its name, size and share of the open folder. Nested boxes shift the folder's hue a little each, so neighbors differ, and "Rest" is the hue faded toward gray. Every fill keeps white text at WCAG AA contrast. On a 256-color terminal the shades are picked from the colors it can show, so touching boxes never round to the same color. A size that doesn't fit shortens to `3.5 GB` or `3.5G`. The selected box gets a solid header and a frame. In a terminal without color (`NO_COLOR`), gutters fall back to box-drawing rules and the selected header shows in reverse video.

The treemap is the Charts cursor. ↑↓ select a box and highlight its row in the size list, Enter opens the selected folder, and Backspace goes up a level. Hovering a box lightens it and names it, with its size and share, in the detail line. Clicking a box opens the deepest folder under the pointer, a right click goes up, and the wheel scrolls the page. PgUp, PgDn, Home and End scroll the page from the keyboard. The treemap and Browse share the open folder. A folder below the saved scan's depth is read with a scoped scan, as in Browse, and shows one level of boxes. Charts is the only view that turns on mouse reporting, so the other views keep the terminal's text selection. `o` switches the cleanup chart between all ages and seven days or older, the same setting as Cleanup. History plots each scan as a dot between the smallest and largest value instead of from zero, so a change of a few gigabytes on a terabyte volume stays visible; the axis labels show that range.
