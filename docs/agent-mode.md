# Agent mode

Claude Code or Codex can review disk usage with Broomstick, propose what to delete, and put the items you approve in the Queue. You confirm the deletion in the TUI. The agent never deletes anything.

## Install the skill

```sh
npx skills add TimMikeladze/broomstick -g -y
```

The [skills.sh](https://skills.sh) CLI reads `skills/broomstick/SKILL.md` from this repository and installs it to `~/.agents/skills`, where Codex and other agents read skills, with a symlink in `~/.claude/skills` for Claude Code. `-y` installs for every agent it detects without asking; pass `-a claude-code -a codex` to pick. Drop `-g` to install into the current project. `npx skills update` pulls later versions.

The agent installs Broomstick with `brew install timmikeladze/tap/broomstick` when it isn't on PATH, and scans `$HOME` when there's no saved scan yet. Claude Code asks before running `brew`.

The same file is embedded in the binary, so this works without Node:

```sh
broomstick skill install
```

This writes `~/.claude/skills/broomstick/SKILL.md` and `~/.agents/skills/broomstick/SKILL.md`. `broomstick skill` prints it without installing. Run `skill install` again after upgrading Broomstick to pick up changes. Start a new Claude Code or Codex session and say "use broomstick".

The skill pre-approves `broomstick agent`, `broomstick queue` and the read-only checks it runs (`jq`, `du`, `ls`, `pgrep`, `lsof`, `git -C`, `xcrun simctl list`, `docker system df`, `tmutil listlocalsnapshots`) in Claude Code, so those run without a permission prompt. Any other command still asks.

The skill reads the full report (`--top 500 --days 0 --min-mb 16`), scans big folders that have no candidates, and checks for running builds and unpushed worktrees before it asks. It never runs cleanup commands such as `docker system prune` or `git worktree remove`; it gives them to you.

## What the agent does

1. Runs `broomstick agent`, which reads the newest scan the TUI saved, or `broomstick agent --root "$HOME"` when there is none.
2. Proposes cleanup options with exact paths, sizes and what to check first, then asks which ones you approve.
3. Runs `broomstick queue add --note REASON PATH...` for the approved paths.
4. Tells you to open `broomstick`, press `5`, then `d`, and type `delete`.

An open TUI loads queue changes within a second. Items the agent queued show its note in the Queue list.

## Report

```sh
broomstick agent                                   # newest saved scan
broomstick agent --from scan.json.gz --top 10      # a specific saved scan
broomstick agent --root "$HOME/Library/Developer"  # fresh scan of one folder
broomstick agent --root "$HOME/.codex" --days 0 --min-mb 16   # recent and smaller items too
```

The command writes one JSON report to stdout and changes nothing. With no source it reads the newest loadable scan in `~/Library/Application Support/broomstick`, and fails with `no saved scan in ...` if there is none. Run `broomstick` once to make one.

The default report shows up to 15 candidates, 15 large files, and 15 large directories. Live scans rank directories within five levels of the root and traverse the full tree. Saved scans use their recorded ranking depth and retain the file rows from the original scan. The minimum size is 64 decimal MB. For saved scans, the effective minimum is at least the threshold recorded in that scan. Candidates use a seven-day age filter based on the newest recorded modification. Use `--days 0` to include recent items.

Candidates that look rebuildable come first, then items ranked by APFS private bytes. Private bytes estimate reclaimable allocation where APFS provides measurements. Allocation can stay in use after cleanup because of clones, hard links, or snapshots. Paths can overlap, so check for nesting before adding size estimates. Cleanup candidates exclude folders containing skipped mounts or firmlinks. If a saved scan is missing boundary paths, `candidate_note` says a fresh scan is needed.

`queued` lists what is already in the Queue. Agent folders such as `~/.claude` have no cleanup action, so they appear under `largest_directories`, not `candidates`.

A scan started by the agent has the Full Disk Access of the app the agent runs in. If the report shows `permission` issues, allow that terminal in System Settings and run it again.

## Queue

```sh
broomstick queue                                    # list
broomstick queue --json                             # list as JSON
broomstick queue add --note "rebuildable" PATH...   # add
broomstick queue remove PATH...                     # take out
broomstick queue clear                              # empty it
```

The Queue is `~/Library/Application Support/broomstick/queue.json`, shared with the TUI. `queue add` runs the same checks as marking in the TUI. It refuses protected and cloud-synced folders, symlinks, Git worktrees, simulator items and folders with partial scan coverage, printing a `Skipped PATH: reason` line for each. Sizes come from the newest saved scan, or from a fresh scan of the path when the saved scan doesn't list it. A queued folder replaces queued items inside it. `queue add` exits with an error when nothing was queued.

Deleting stays in the TUI, behind the typed `delete` confirmation. `broomstick delete --apply PATH` needs an interactive terminal, so an agent's shell gets `--apply requires an interactive terminal`.

## Codex sandbox

`broomstick queue add` writes `queue.json`, which is outside the Codex workspace. Give Codex that folder:

```sh
codex --sandbox workspace-write --add-dir "$HOME/Library/Application Support/broomstick"
```

In `--sandbox read-only` Codex can still run `broomstick agent`, but `queue add` fails. Copy the paths into the TUI with `f` (find) and Space instead.

## Without the skill

```sh
claude --allowedTools "Bash(broomstick agent *)" "Bash(broomstick queue *)" \
  "Run broomstick agent. Propose cleanup options with exact paths and sizes. Queue only what I approve with broomstick queue add."
```
