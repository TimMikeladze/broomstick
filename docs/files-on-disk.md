# Files Broomstick writes

Everything Broomstick keeps lives in `~/Library/Application Support/broomstick`. Nothing else stays behind after a command finishes, except files you ask for: `broomstick scan --save PATH` and `broomstick skill install`.

## Checklist

- [x] Saved scans are capped. After each TUI scan, Broomstick keeps the 10 newest `scan-*.json.gz` files plus the oldest scan from each of the last 12 months, for Growth baselines. Other files in the folder are left alone.
- [x] Temporary files (`.broomstick-*.json`, `.queue-*.json`) are removed when the write finishes. A crash can leave one behind; the TUI removes any older than an hour when it starts. Saved-scan listings skip dotfiles.
- [x] Deletion stages an item in a hidden `.broomstick-delete-*` folder next to it before removing it. When deletion stops or fails, the remainder moves back to its original name and the staging folder is removed. `deleting.json` in the history folder records the staging folder while it exists, so a killed process is recovered on the next `broomstick` or `broomstick delete`.
- [x] A deletion rewrites the saved scan it changed in place: same file name and scan time, deleted paths gone, new totals and free space. Growth then compares against the adjusted totals.
- [x] README lists every path to remove when uninstalling.
