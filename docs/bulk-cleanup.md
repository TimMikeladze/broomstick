# Bulk cleanup in the terminal

Mark items in Browse, Files, Cleanup, and Find. `Space` toggles the current row. `a` adds eligible rows from the entire filtered table, including rows below the current page. Marks belong to the terminal session and survive navigation, filter changes, and rescans. A marked folder replaces any marks inside it. The status line reports skipped rows.

For VM storage such as OrbStack's disk image, select the item and press Space to queue it, or press `t` or `d` in Browse, Files, or Cleanup to preview removal. Bulk marking with `a` skips these items. Both removal previews show that VM or container data can be lost.

`[x]` marks an item you can unmark with Space. `[~]` marks an item included in a marked folder. Select that row to see which folder to unmark. `[ ]` indicates an unmarked row. The table reads these states from the same paths used by the removal queue.

Press `9` for Pending Deletion. The tab shows the number of queued paths, including zero. When the full tab bar is hidden, the count is in the footer or on the active Pending Deletion tab. The list shows each queued path and its saved allocation. Space removes the selected mark. Press `t` to preview moving every marked item to Finder Trash or `d` to preview permanent deletion. The confirmation shows the count and scrollable full paths. Press `y` to move items to Trash. You can restore them until you empty Trash. Type `delete` and press Enter to remove the items permanently. The same keys operate on one item in Browse, Files, and Cleanup.

The views drop removed items immediately and keep failed items marked with their errors. After a successful removal, Disk Audit scans again and saves the updated totals. A batch triggers one scan after it finishes. Ctrl+C stops before the next item and can interrupt a permanent deletion in progress.

Verify mark indicators and the count after marking a folder, unmarking it, and processing a batch with a failure. Run the terminal on a disposable scan at narrow and wide widths and check both confirmation screens.
