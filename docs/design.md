# Disk Audit design

Measure the writable macOS Data volume, identify the biggest directories and files, and record a baseline for measuring future growth. The CLI runs locally and defaults to a read-only scan. Cleanup is a separate command that previews one explicitly named item and uses Finder Trash after terminal confirmation.

Use Go for traversal and reporting with a small Darwin bridge for `getattrlistbulk`, directory-relative opens and stat fallback, and the Foundation Trash API. A wrapper around `du` would give directory totals but require additional passes to classify individual files and track their modification dates. Per-file `lstat` would be simpler but would issue millions of extra calls on this Mac.

1. Build the scan engine and test it against `du` and fixtures for sparse files, hard links, symlinks, hidden paths, package directories, worktrees and inaccessible directories. Walk the Data volume once, stay on its filesystem, and record access failures and mount boundaries. Keep directory totals to the requested depth, bounded largest-file results, and disjoint category totals. Track the newest modification in cleanup candidates. Show allocated, logical and APFS private bytes. Use allocated bytes for scan rankings and private bytes for cleanup rankings.
2. Add `scan`, `doctor`, `compare`, `plan` and `trash`. Save versioned JSON with private permissions and optional gzip compression. Show APFS container and volume accounting, snapshot inventory and visible open unlinked files. Compare compatible scans and show signed changes. Generate ranked, review-only cleanup suggestions. Require an interactive terminal and exact confirmation to move a user-owned item under the home directory or directly inside `/private/tmp` to Trash.
3. Run the installed CLI on this Mac. Compare scanned allocation to Data volume consumption, rank observed sources, investigate substantial discrepancies, and save the initial audit for future comparisons.

APFS clone sharing, snapshots, deleted files held open, volume metadata, concurrent changes and inaccessible directories affect the relationship between per-file allocation and free capacity. A directory's measured bytes prioritize cleanup. File private bytes describe individual files and shared blocks can be released when the last reference disappears. Native app and Git tools are the default route for managing their own stores and worktrees.

## Terminal interface

Interactive launches open the TUI. Scripted invocations keep the existing
commands and JSON formats. Use Bubble Tea for raw terminal input, redraws,
resizing, and terminal restoration. Keep scanning and filesystem effects in
the same engine the CLI uses.

Open the latest saved scan in Overview and scan in the background when a
baseline is absent. Browse shows directory allocation and private bytes.
Going deeper than the saved report depth runs a scoped scan. Find uses saved
paths. Growth picks a compatible baseline from local history, and Coverage
shows the issue counts and path samples recorded in the scan.
A Trash action displays the exact path, asks for confirmation, checks the item
identity again, and uses the same Trash API as the CLI. See
[Terminal workflows](terminal-workflows.md).

## Fast deletion

Preview by checking the selected path and its identity. Read the size from
the current TUI row when available. Trash uses a same-volume move. The CLI
can measure a directory explicitly when a fresh estimate is needed.

Permanent deletion is an explicit command and a separate TUI action. After
literal confirmation, rename one selected item into a private sibling
staging directory and verify its identity there. Use Darwin's native
memory-efficient removal for directory trees. Keep mount boundaries in
place. If an operation fails after staging, report the path containing any
remainder. Verify with fixture directories and compare measured preview and
deletion times on a high-entry-count tree.
