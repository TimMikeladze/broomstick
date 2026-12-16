# Bulk cleanup in the terminal

Mark items in Browse, Files, Cleanup, and Find. Space toggles the current row. Press `d` to mark the selected row and open the Queue. `a` adds eligible rows from the entire filtered table, including rows below the current page and results inside collapsed rows in Find. Marks are saved to `~/Library/Application Support/broomstick/queue.json`, so they survive navigation, filter changes, rescans and restarts. `broomstick queue add PATH` adds to the same file, and an open TUI picks the change up within a second. A marked folder replaces any marks inside it. The status line reports the queue's size and any skipped rows.

For VM storage such as OrbStack's disk image, mark the item individually with Space or `d`. Bulk marking with `a` skips VM storage. The deletion preview warns that VM or container data can be lost.

`[x]` marks an item you can unmark with Space. `[~]` marks an item included in a marked folder. Select that row to see which folder to unmark. `[ ]` indicates an unmarked row. The table reads these states from the same paths used by the removal queue.

Press `9` to review the Queue. The tab shows the number of queued paths and, when the terminal is wide enough, their saved allocation. The title above the list shows the allocated and private totals, and the list shows each path and its saved allocation. Space selects a row and moves down, `a` selects every matching row and pressing it again clears the selection. The title shows how many rows are selected and their size. `x` takes the selected rows, or the row under the cursor when none are selected, out of the Queue. Press `/` to filter queued paths and Enter to keep the filter. Esc clears it.

Press `d` in the Queue to preview permanent deletion of the selected rows. With nothing selected, `d` previews every matching path, including matches below the current page. `D` always previews every matching path. The preview shows the count, the total size and scrollable full paths. Type `delete` and press Enter to confirm. Items outside the filter stay queued.

Deletion runs in the background. You can keep browsing, filtering, and marking while it runs, and the status line shows `Deleting 2 of 5`. A second `d` preview waits until the batch finishes, and `q` stays disabled. Deleting and scanning can run at the same time, in either order. Deleted paths stay hidden when that scan's report arrives, and their sizes come off it when the report lists them. A path the report doesn't list may or may not have been counted, so the status line says `r rescans for exact totals`. Ctrl+C stops before the next item and can interrupt a permanent deletion in progress.

The views drop removed items immediately and keep failed items marked with their errors. The status line reports how many items were deleted and their saved size. Broomstick doesn't scan again after a removal. It subtracts each removed item's saved size from its parent folders, its category, and the scan total, and reads the volume's free space again. The saved scan on disk is unchanged. Press `r` to scan and save fresh totals.

Verify the count after marking a folder, filtering queued paths, and processing a batch with a failure. Run the terminal on a disposable scan at narrow and wide widths and check the confirmation screen.
