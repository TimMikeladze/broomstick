# Terminal workflows

Disk Audit opens on an overview of the current scan. Show volume free space separately from the allocation measured under the scan root. Rank categories by measured allocation and show each category's share. Enter on a category opens matching saved paths. Coverage shows issue counts and recorded path samples, including mount boundaries.

Number terminal tabs from left to right. Overview opens first, and Browse is available in one keystroke.

Enter opens the selected folder in Browse and Backspace returns to its parent. Use Tab or Shift+Tab to switch views. Left and Right are ignored.

1. Use `1` for Overview, `7` or `f` for Find, `8` or `i` for Coverage, and `?` for key help. Find matches path and category words across saved directories and ranked files. Deduplicate paths and open a directory or reveal a file in its parent. Keep `/` as a filter for the current table. Use category bars and narrow layouts that keep filenames visible.
2. In Growth, pick the newest compatible earlier scan by scan time. Add a baseline picker on `b` and keep the active comparison while the picker is open. Reuse the CLI's compatibility rules. Load reports one at a time and keep only the newest compatible report plus the filenames and summaries for the picker.
3. Update the usage guide and verify the workflow on a fixture in both compact and wide terminals. Cover saved scans missing ranked data, duplicate Find results, incompatible or corrupt history, returning to the selected path, and resize behavior.

Find uses saved paths, so it can miss files outside the rankings and directories below the report depth. Going to a folder reads the live filesystem. Permanent deletion in the terminal starts in Pending Deletion and requires confirmation. See [Bulk cleanup](bulk-cleanup.md) for marking and filtering.

## Charts

`0` or `c` opens Charts, a scrollable page of bar charts drawn from the current scan. It shows volume use, a treemap of the folder open in Browse, categories by allocation, the largest files, cleanup candidates grouped by action in private bytes, category change since the Growth baseline, and free space and scanned allocation across compatible saved scans. The treemap draws each subfolder as a box whose area follows its allocation, with that folder's own subfolders nested inside when the box has room. A folder that is at least 90% one subfolder shows as one box, such as `Users/tim/`. Folders under 1% fold into "Other", and nested boxes smaller than 16 cells fold into "Rest". Folder sizes include their children, so the treemap adds a box for files and folders below the scan's size floor. Paths deleted from Pending Deletion drop out of the charts the same way they drop out of the tables.

The treemap is the Charts cursor. ↑↓ select a box and highlight its row in the size list, Enter opens the selected folder, and Backspace goes up a level. Clicking a box opens the deepest folder under the pointer, a right click goes up, and the wheel scrolls the page. PgUp, PgDn, Home and End scroll the page from the keyboard. The treemap and Browse share the open folder. A folder below the saved scan's depth is read with a scoped scan, as in Browse, and shows one level of boxes. Charts is the only view that turns on mouse reporting, so the other views keep the terminal's text selection. `o` switches the cleanup chart between all ages and seven days or older, the same setting as Cleanup. History plots each scan as a dot between the smallest and largest value instead of from zero, so a change of a few gigabytes on a terabyte volume stays visible; the axis labels show that range.
