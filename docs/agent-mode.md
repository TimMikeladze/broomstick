# Use Broomstick with Claude Code or Codex

The [Broomstick skill](../skills/broomstick/SKILL.md) asks your agent to check what is using space, show the paths and estimated savings, and ask before adding anything to the Queue. You review the Queue in Broomstick and confirm any permanent deletion there.

## Install the skill

If you already have Broomstick, run just the second command.

```sh
brew install timmikeladze/broomstick/broomstick
broomstick skill install
```

The installer writes the skill bundled with your version of Broomstick to `~/.claude/skills/broomstick/SKILL.md` and `~/.agents/skills/broomstick/SKILL.md`. Run `broomstick skill` to read it. After a Homebrew upgrade, rerun `broomstick skill install` to replace those copies.

Alternatively, install the skill from GitHub with [skills.sh](https://skills.sh). This command targets Claude Code and Codex. Omit the two `-a` options to install for all detected agents.

```sh
npx skills add TimMikeladze/broomstick -g -a claude-code -a codex -y
```

The skill tells the agent to install Broomstick with Homebrew if it is missing. Your agent may ask for permission to run commands.

## Review disk usage

Start a new agent session. For a report without any Queue changes, try this prompt.

> Use Broomstick to find out what is taking up space on my Mac. Show the largest folders, what I could rebuild, and what is still in use. Leave the Queue alone.

For a review of one project, give the agent the folder to scan.

> Use Broomstick to check only the current project for old build outputs. Show each path, its size and the last change. Ask me before queueing anything.

The skill tells the agent to check for active builds and unpublished work in Git worktrees. For items that need their own tools, such as simulator runtimes, the agent gives you the cleanup command to review.

To see how much disk space the coding tools themselves use, press `8` in Broomstick to open the [Agents tab](agents-tab.md). It works without the skill.

## Review approved paths

The agent runs `broomstick queue add --note REASON PATH...` for the paths you approve. An open Broomstick window picks up changes within a second. Items you queued earlier can still be in the list.

1. Run `broomstick` and press `9` to review the paths and notes.
2. Press Space to select individual rows. Press `x` to take items out of the Queue without deleting them.
3. Press `d` to preview permanent deletion. **With no selection, the preview includes every matching row.** Check the full paths before typing `delete` and pressing Enter.

## Use the JSON report from another agent

Any tool that can run a shell command and parse JSON can use `broomstick agent` without installing the skill. Start with the newest saved scan or use `--root` for a fresh scan of one folder. With no saved scan, the skill falls back to the home folder for a general review.

```sh
broomstick agent                                   # newest saved scan
broomstick agent --from scan.json.gz --top 10      # a specific saved scan
broomstick agent --root "$HOME/Library/Developer"  # fresh scan of one folder
broomstick agent --root "$HOME/.codex" --days 0 --min-mb 16   # recent and smaller items too
```

To see the source and proposed actions with [jq](https://jqlang.org/), run this from a project folder.

```sh
broomstick agent --root . --days 0 --min-mb 0 | jq '{
  root, scanned_at, issue_counts,
  candidates: [.candidates[] | {path, action, private_bytes: .size.private_bytes, review}],
  approval_question
}'
```

Each candidate includes a check to make before proposing it. For example, the `review` for a `build` candidate says "Check that the project can regenerate these outputs and has no active builds."

The command writes one JSON report to stdout without saving a new scan or queueing files. With no source it reads the newest loadable scan in `~/Library/Application Support/broomstick`, and fails with `no saved scan in ...` if there is none. Run `broomstick` once to make one.

The default report shows up to 15 candidates, 15 large files, and 15 large directories. Live scans rank directories within five levels of the root and traverse the full tree. Saved scans use their recorded ranking depth and retain the file rows from the original scan. The minimum size is 64 decimal MB. For saved scans, the effective minimum is at least the threshold recorded in that scan. Candidates use a seven-day age filter based on the newest recorded modification. Use `--days 0` to include recent items.

Candidates that look rebuildable come first, then items ranked by APFS private bytes. Private bytes estimate reclaimable allocation where APFS provides measurements. Allocation can stay in use after cleanup because of clones, hard links, or snapshots. Paths can overlap, so check for nesting before adding size estimates. Cleanup candidates exclude folders containing skipped mounts or firmlinks. If a saved scan is missing boundary paths, `candidate_note` says a fresh scan is needed.

Check `root` and `scanned_at` before relying on a saved scan. The report contains local paths. Even with `--root`, `queued` lists the shared Queue, which may include paths outside the scan root. Look in `largest_directories` for agent folders such as `~/.claude` that have no cleanup action.

Check `issue_counts` and `problem_samples` for paths the scan couldn't read. A live scan uses the permissions of the app running the agent.

## Queue

```sh
broomstick queue                                    # list
broomstick queue --json                             # list as JSON
broomstick queue add --note "rebuildable" PATH...   # add
broomstick queue remove PATH...                     # take out
broomstick queue clear                              # empty it
```

`broomstick queue --json` returns an object with `version` and `items`. An empty Queue can have `"items": null`. Use `broomstick queue --json | jq '.items // []'` if your tool expects an array.

The Queue is `~/Library/Application Support/broomstick/queue.json`, shared with the TUI. `queue add` runs the same checks as marking in the TUI. It refuses protected and cloud-synced folders, symlinks, Git worktrees, simulator items and folders with partial scan coverage, printing a `Skipped PATH: reason` line for each. Sizes come from the newest saved scan, or from a fresh scan of the path when the saved scan doesn't list it. A queued folder replaces queued items inside it. `queue add` exits with an error when nothing was queued.

Queue commands only change the list. The skill instructs the agent to leave deletion to you. The JSON approval fields are instructions for the calling tool. If you build your own integration, ask for approval before running `queue add` and restrict the commands the agent can run.

## Codex sandbox

`broomstick queue add` writes `queue.json`, which is outside the Codex workspace. To let Codex update the Queue in a workspace-write session, include that directory.

```sh
codex --sandbox workspace-write --add-dir "$HOME/Library/Application Support/broomstick"
```

In `--sandbox read-only` Codex can still run `broomstick agent`, but `queue add` fails. Copy the paths into the TUI with `f` (find) and Space instead.

## Run a review from the Claude Code CLI

```sh
claude "Run broomstick agent --root . and show the largest build outputs. Leave the Queue alone."
```
