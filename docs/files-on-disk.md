# Files Broomstick writes

Everything Broomstick keeps lives in `~/Library/Application Support/broomstick`. Nothing else stays behind after a command finishes, except files you ask for: `broomstick scan --save PATH` and `broomstick skill install`.

## Checklist

- [x] Saved scans are capped. After each TUI scan, Broomstick keeps the 10 newest `scan-*.json.gz` files plus the oldest scan from each of the last 12 months, for Growth baselines. Other files in the folder are left alone.
- [x] Temporary files (`.broomstick-*.json`, `.queue-*.json`) are removed when the write finishes. A crash can leave one behind; the TUI removes any older than an hour when it starts. Saved-scan listings skip dotfiles.
- [x] Deletion never writes next to the item. It moves the item into `deleting/<id>/item` in the history folder, on the same volume, and removes it there. A `path` file beside it records the original location and stays locked while the deletion runs. When deletion stops or fails, the remainder moves back to its original name and the staging folder is removed. When a process is killed, the next `broomstick` or `broomstick delete` moves each unlocked remainder back. Staging folders that older versions left beside items (`.broomstick-delete-*`) are still recovered from the old `deleting.json`.
- [x] A deletion rewrites the saved scan it changed in place: same file name and scan time, deleted paths gone, new totals and free space. Growth then compares against the adjusted totals.
- [x] `update.json` holds the time of the last release check and the newest tag it found. The TUI rewrites it at most once a day. See [Update check](update-check.md).
- [x] README lists every path to remove when uninstalling.
