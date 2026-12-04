# Bulk cleanup in the terminal

Mark items in Browse, Files, Cleanup, and Find. `Space` toggles the current row. `a` adds eligible rows from the entire filtered table, including rows below the current page. Marks belong to the terminal session and survive navigation, filter changes, and rescans. A marked folder replaces any marks inside it. The status line reports skipped rows.

Press `9` for the Marked tab. It lists the paths and their saved allocation. `Space` removes a mark from the list. Press `t` to preview moving every marked item to Finder Trash or `d` to preview permanent deletion. The confirmation shows the count and scrollable full paths. Keep `y` for Trash and `delete` followed by Enter for permanent deletion. The same keys still operate on one item in Browse, Files, and Cleanup.

Reuse the single-item path and identity checks when adding marks and immediately before each action. Process the batch in one background command. Remove successful items from the views, keep failures marked with their errors, and check free space once after the batch. Ctrl+C stops before the next item and can interrupt a permanent deletion in progress.

Verify marking across filtered views, nested paths, cancellation, and a batch where one item changes before confirmation. Run the terminal on a disposable scan and check both confirmation screens.
