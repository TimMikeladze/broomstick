package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestSkillInstallWritesClaudeAndCodexSkills(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var out, stderr bytes.Buffer
	if err := run(t.Context(), []string{"skill", "install"}, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	for _, dir := range skillDirs {
		got, err := os.ReadFile(filepath.Join(home, dir, "broomstick", "SKILL.md"))
		if err != nil || !bytes.Equal(got, skillMarkdown) {
			t.Fatalf("%s: %v", dir, err)
		}
	}
	if !bytes.HasPrefix(skillMarkdown, []byte("---\nname: broomstick\n")) {
		t.Fatal("skill frontmatter must start with name: broomstick")
	}
}
