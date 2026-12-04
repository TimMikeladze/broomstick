# Bulk cleanup in the terminal

Mark items in Browse, Files, Cleanup, and Find. `Space` toggles the current row. `a` adds eligible rows from the entire filtered table, including rows below the current page. Marks belong to the terminal session and survive navigation, filter changes, and rescans. A marked folder replaces any marks inside it. The status line reports skipped rows.

`[x]` marks an item you can unmark with Space. `[~]` marks an item included in a marked folder. Select that row to see which folder to unmark. `[ ]` indicates an unmarked row. The table reads these states from the same paths used by the removal queue.

Press `9` for Pending Deletion. The tab shows the number of queued paths, including zero. When the full tab bar is hidden, the count is in the footer or on the active Pending Deletion tab. The list shows each queued path and its saved allocation. Space removes the selected mark. Press `t` to preview moving every marked item to Finder Trash or `d` to preview permanent deletion. The confirmation shows the count and scrollable full paths. Press `y` for Trash or type `delete` and press Enter for permanent deletion. The same keys operate on one item in Browse, Files, and Cleanup.

Reuse the single-item path and identity checks when adding marks and immediately before each action. Process the batch in one background command. Remove successful items from the views, keep failures marked with their errors, and check free space once after the batch. Ctrl+C stops before the next item and can interrupt a permanent deletion in progress.

Verify mark indicators and the count after marking a folder, unmarking it, and processing a batch with a failure. Run the terminal on a disposable scan at narrow and wide widths and check both confirmation screens.
