package main

import (
	"path/filepath"
	"slices"
	"strings"
)

type agentFolder struct {
	agent, path, note string
}

// agentFolders are home-relative and never nested inside one another, so
// their sizes add up without counting anything twice.
var agentFolders = []agentFolder{
	{"Claude Code", ".claude", "Transcripts in projects/ older than cleanupPeriodDays in settings.json (30 days by default) are deleted when Claude Code starts."},
	{"Claude app", "Library/Application Support/Claude", ""},
	{"Codex", ".codex", "Transcripts are in sessions/. Remove worktrees through Codex or git worktree remove."},
	{"ChatGPT app", "Library/Application Support/com.openai.chat", ""},
	{"Cursor", ".cursor", ""},
	{"Cursor", "Library/Application Support/Cursor", ""},
	{"Windsurf", ".codeium", ""},
	{"Windsurf", "Library/Application Support/Windsurf", ""},
	{"Gemini CLI", ".gemini", ""},
	{"GitHub Copilot", ".copilot", ""},
	{"GitHub Copilot", ".config/github-copilot", ""},
	{"opencode", ".local/share/opencode", ""},
	{"Kiro", ".kiro", ""},
	{"Kiro", "Library/Application Support/Kiro", ""},
	{"Aider", ".aider", ""},
	{"Continue", ".continue", ""},
	{"Goose", ".local/share/goose", ""},
	{"Factory", ".factory", ""},
	{"Qwen Code", ".qwen", ""},
	{"Orca", ".orca", ""},
}

// agentRows finds each agent folder in the saved scan, largest first. Scan
// paths can carry the Data volume prefix, so they are matched through alias.
func agentRows(report *scanReport, terms []string) []tuiRow {
	wanted := make(map[string]agentFolder, len(agentFolders))
	for _, folder := range agentFolders {
		wanted[filepath.Join(report.Home, folder.path)] = folder
	}
	var rows []tuiRow
	for _, d := range report.Dirs {
		folder, ok := wanted[alias(d.Path)]
		if !ok {
			continue
		}
		name := folder.agent + " · " + shortPath(d.Path, report.Home)
		if matchesTerms(name, terms) {
			rows = append(rows, tuiRow{item: d, name: name, note: folder.note, dir: true})
		}
	}
	slices.SortStableFunc(rows, func(a, b tuiRow) int {
		if a.item.Size.Allocated != b.item.Size.Allocated {
			if a.item.Size.Allocated > b.item.Size.Allocated {
				return -1
			}
			return 1
		}
		return strings.Compare(a.name, b.name)
	})
	return rows
}

func (m *tuiModel) agentsTotal() (total int64) {
	for _, row := range m.rows {
		total += row.item.Size.Allocated
	}
	return total
}
