# Broomstick design

Measure the writable macOS Data volume, identify the biggest directories and files, and record a baseline for measuring future growth. The CLI runs locally and defaults to a read-only scan. The `delete` command previews one explicitly named item and requires terminal confirmation for permanent deletion.

Use Go for traversal and reporting with a small Darwin bridge for `getattrlistbulk`, directory-relative opens and stat fallback, and tree removal. A wrapper around `du` would give directory totals but require additional passes to classify individual files and track their modification dates. Per-file `lstat` would be simpler but would issue millions of extra calls on this Mac.

1. Build the scan engine and test it against `du` and fixtures for sparse files, hard links, symlinks, hidden paths, package directories, worktrees and inaccessible directories. Walk the Data volume once, stay on its filesystem, and record access failures and mount boundaries. Keep directory totals to the requested depth, bounded largest-file results, and disjoint category totals. Track the newest modification in cleanup candidates. Show allocated, logical and APFS private bytes. Use allocated bytes for scan rankings and private bytes for cleanup rankings.
2. Add `scan`, `doctor`, `compare`, `plan` and `delete`. Save versioned JSON with private permissions and optional gzip compression. Show APFS container and volume accounting, snapshot inventory and visible open unlinked files. Compare compatible scans and show signed changes. Generate ranked, review-only cleanup suggestions. Require an interactive terminal and exact confirmation to delete a user-owned item under the home directory or directly inside `/private/tmp`.
3. Run the installed CLI on this Mac. Compare scanned allocation to Data volume consumption, rank observed sources, investigate substantial discrepancies, and save the initial audit for future comparisons.

APFS clone sharing, snapshots, deleted files held open, volume metadata, concurrent changes and inaccessible directories affect the relationship between per-file allocation and free capacity. A directory's measured bytes prioritize cleanup. File private bytes describe individual files and shared blocks can be released when the last reference disappears. Native app and Git tools are the default route for managing their own stores and worktrees.

## Terminal interface

Interactive launches open the TUI. Scripted invocations keep the existing
commands and JSON formats. Use Bubble Tea for raw terminal input, redraws,
resizing, and terminal restoration. Keep scanning and filesystem effects in
the same engine the CLI uses.

Open the latest saved scan in Overview and start a background scan, unless
`--no-scan` is set. With no saved scan for the root, scan first.
Browse shows directory allocation and private bytes.
Going deeper than the saved report depth runs a scoped scan. Find uses saved
paths. Growth picks a compatible baseline from local history, and Disk
shows APFS accounting with the issue counts and path samples recorded in the
scan. The Queue previews all queued paths that match the current filter.
Deletion checks each confirmed item's identity. See [Terminal workflows](terminal-workflows.md)
and the [terminal redesign](tui-redesign.md).

## Fast deletion

Check the selected path and its identity when adding it to the queue. Use
the saved allocation in the TUI. The CLI can measure a directory explicitly
when a fresh estimate is needed.

After literal confirmation, rename each selected item into a private sibling
staging directory and verify its identity there. Use Darwin's native
memory-efficient removal for directory trees. Keep mount boundaries in
place. If an operation fails after staging, move the remainder back to its
original name and remove the staging directory; report the staging path only
when that move fails. `deleting.json` in the history folder names the staging
directory while it exists, so the next run recovers after a killed process. Verify with fixture directories and compare measured preview and
deletion times on a high-entry-count tree.
