# Find as a tree

Find used to list every matching saved path flat, so one folder and each of its matching subfolders took a row of its own, all with full paths. Opening a category from Overview filled the screen with `/private/tmp/claude-501/s/...` repeated down the table.

Find now nests each result under its nearest matching ancestor and starts collapsed.

## Behavior

- A result's parent is the closest folder above it that is also a result. Results with no such folder are top-level rows.
- Top-level rows show the short path. Nested rows show the path relative to their parent row, indented two cells per level. The detail line and inspector still show the full path.
- `▸` marks a collapsed row with nested results, `▾` an expanded one. Rows without nested results get no marker.
- Siblings keep the size order of `s`.
- Enter on a row with nested results expands or collapses it. Enter on any other row opens it as before: a folder in Browse, a file in its parent folder.
- Backspace selects the parent row.
- Expanded rows reset when Find opens again, from `f` or an Overview category. They survive filter edits and size changes.
- `a` marks every matching result, including those inside collapsed rows. The title counts every result.
- The indent is capped at half the name column so names stay readable in narrow terminals.

## Pieces

- `tuiRow` gains `depth` and `kids`. The model keeps `findRows` (every result, sorted, with depth and kids) and `findOpen` (expanded paths).
- `rebuild` sorts as before, then `nestFind` builds the tree and flattens the visible rows into `rows`.
- `rowLine` draws a name prefix (indent and marker) outside the left truncation that keeps the end of a path visible.

## Checklist

- Done: spec, tree build, rendering, keys, help, palette, docs, tests, live check.
