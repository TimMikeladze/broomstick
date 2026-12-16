package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

//go:embed skill/SKILL.md
var skillMarkdown []byte

// skillDirs are the user skill folders Claude Code and Codex read.
var skillDirs = []string{".claude/skills", ".codex/skills"}

func runSkill(args []string, out, stderr io.Writer) error {
	flags := newFlags("skill", "broomstick skill [install]", stderr)
	if err := flags.Parse(args); err != nil {
		return err
	}
	switch rest := flags.Args(); {
	case len(rest) == 0:
		_, err := out.Write(skillMarkdown)
		return err
	case len(rest) == 1 && rest[0] == "install":
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		for _, dir := range skillDirs {
			path := filepath.Join(home, dir, "broomstick", "SKILL.md")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(path, skillMarkdown, 0o644); err != nil {
				return err
			}
			fmt.Fprintln(out, "Installed", path)
		}
		fmt.Fprintln(out, `Start a new Claude Code or Codex session and say "use broomstick".`)
		return nil
	default:
		return errors.New("usage: broomstick skill [install]")
	}
}
