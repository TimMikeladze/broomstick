# Agents tab

Coding agents keep session transcripts, worktrees, plugins, caches and VM images in their own folders. On this Mac `~/.codex`, `~/.claude` and the Claude app's support folder held 31 GB between them, spread over three categories in Overview. The Agents tab lists those folders in one table.

## Behavior

- Key `8`, the eighth slot in the tab bar, after Disk and before Queue. Tab and Shift+Tab cycle all nine. The palette has "Go to Agents".
- One row per agent folder found in the saved scan, labeled with the agent's name and its short path, largest allocation first. Folders missing from the scan are left out, so an agent that isn't installed, or a `--from` scan that doesn't reach the home folder, shows no row.
- Columns: age of the newest change, allocated and private bytes.
- The title counts the folders and sums their allocation. The folders are disjoint, so the sum counts nothing twice. It is not the Overview "Agent data" figure: `~/.codex/worktrees` counts as Git worktrees there, and the Claude app folder as app support.
- Enter opens the folder in Browse. The inspector lists the largest subfolders, such as `projects/` under `~/.claude`.
- Rows can't be marked. Marking all of `~/.claude` would queue settings and memory along with transcripts; mark subfolders in Browse instead.
- `/` filters by agent name or path.
- Some rows carry a cleanup note: Claude Code deletes transcripts older than `cleanupPeriodDays`, Codex keeps transcripts in `sessions/`.

## Agent folders

Paths are relative to the home folder.

| Agent | Folders |
| --- | --- |
| Claude Code | `.claude` |
| Claude app | `Library/Application Support/Claude` |
| Codex | `.codex` |
| ChatGPT app | `Library/Application Support/com.openai.chat` |
| Cursor | `.cursor`, `Library/Application Support/Cursor` |
| Windsurf | `.codeium`, `Library/Application Support/Windsurf` |
| Gemini CLI | `.gemini` |
| GitHub Copilot | `.copilot`, `.config/github-copilot` |
| opencode | `.local/share/opencode` |
| Kiro | `.kiro`, `Library/Application Support/Kiro` |
| Aider | `.aider` |
| Continue | `.continue` |
| Goose | `.local/share/goose` |
| Factory | `.factory` |
| Qwen Code | `.qwen` |
| Orca | `.orca` |

## Tab bar

Nine full labels don't fit 80 columns once the Queue label carries a count. The bar tries, in order: padded labels, then single-space labels, each with the full Queue label and then `Queue (n)`; then single-space labels with no padding on the active one and `Queue n`, then the same with plain `Queue`; then digits only, with the active label. At 80 columns the last labeled step fits, so the count leaves the tab bar but stays in the Queue title and toasts. `Queue n` fits from 82 columns.

## Pieces

- `tui_agents.go`: the agent list, row building from `report.Dirs` matched through `alias`, and the notes.
- `agentsTab` sits between `diskTab` and `findTab`; `barTabs` becomes 9.
- Per-tab cases in `subtitle`, `subtitleStats`, `keyBar`, `emptyTable`, `tableRow`, the inspector, the palette, help and the `/` key.

## Checklist

- Done: spec, tab and rows, tab bar tier, inspector, keys, palette, help, docs, tests, live check at 80x24 and 120x40 with the saved scan.
- Done: README screenshots show nine tabs and the Agents tab.
