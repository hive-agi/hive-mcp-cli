// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The cross-client path is the whole point: a Codex, Gemini CLI or Cursor user
// reads ~/.agents/skills, so an install that only wrote ~/.claude/skills left
// them with nothing. Both roots must resolve, with HOME as the only input.
func TestRootsCoversClaudeAndTheCrossClientPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("HIVE_SKILLS_DIR", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("HIVE_AGENTS_SKILLS_DIR", "")

	roots := Roots()
	if len(roots) != 2 {
		t.Fatalf("Roots() returned %d roots, want 2: %+v", len(roots), roots)
	}
	if want := filepath.Join(home, ".claude", "skills"); roots[0].Path != want || roots[0].Name != "claude" {
		t.Errorf("roots[0] = %+v, want claude at %s", roots[0], want)
	}
	if want := filepath.Join(home, ".agents", "skills"); roots[1].Path != want || roots[1].Name != "agents" {
		t.Errorf("roots[1] = %+v, want agents at %s", roots[1], want)
	}
}

// The explicit overrides win, so a test and a non-default config directory
// never write into the real home.
func TestRootsHonoursBothOverrides(t *testing.T) {
	claude, agents := t.TempDir(), t.TempDir()
	t.Setenv("HIVE_SKILLS_DIR", claude)
	t.Setenv("HIVE_AGENTS_SKILLS_DIR", agents)

	roots := Roots()
	if len(roots) != 2 {
		t.Fatalf("want 2 roots, got %+v", roots)
	}
	if roots[0].Path != claude || roots[1].Path != agents {
		t.Errorf("overrides ignored: %+v", roots)
	}
}

// A CLAUDE_CONFIG_DIR moves the Claude root the way Claude Code itself does.
func TestRootsRespectsClaudeConfigDir(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("HIVE_SKILLS_DIR", "")
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	t.Setenv("HIVE_AGENTS_SKILLS_DIR", t.TempDir())

	roots := Roots()
	if want := filepath.Join(cfg, "skills"); roots[0].Path != want {
		t.Errorf("claude root = %q, want %q", roots[0].Path, want)
	}
}

// One root must not be installed twice when both resolve to the same place.
func TestRootsDeduplicates(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HIVE_SKILLS_DIR", dir)
	t.Setenv("HIVE_AGENTS_SKILLS_DIR", dir+string(os.PathSeparator))

	if roots := Roots(); len(roots) != 1 {
		t.Errorf("a duplicate root must be dropped, got %+v", roots)
	}
}

func TestInstallToRootsWritesEveryRoot(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	roots := []Root{{Name: "claude", Path: a}, {Name: "agents", Path: b}}
	skills, err := Guides()
	if err != nil {
		t.Fatal(err)
	}

	results := InstallToRoots(roots, skills, InstallOpts{})
	if len(results) != 2 {
		t.Fatalf("want 2 results, got %d", len(results))
	}
	for _, r := range results {
		if r.Err != nil {
			t.Fatalf("%s: %v", r.Root.Name, r.Err)
		}
		for _, w := range r.Written {
			if !w.Changed {
				t.Errorf("%s/%s: first install reported unchanged", r.Root.Name, w.Name)
			}
			body, err := os.ReadFile(filepath.Join(r.Root.Path, w.Name, "SKILL.md"))
			if err != nil {
				t.Errorf("%s/%s: %v", r.Root.Name, w.Name, err)
				continue
			}
			if !strings.HasPrefix(string(body), "---\nname: "+w.Name) {
				t.Errorf("%s/%s: frontmatter does not name the skill", r.Root.Name, w.Name)
			}
		}
	}

	// A second pass over the same roots changes nothing.
	for _, r := range InstallToRoots(roots, skills, InstallOpts{}) {
		for _, w := range r.Written {
			if w.Changed {
				t.Errorf("%s/%s: re-install rewrote an identical file", r.Root.Name, w.Name)
			}
		}
	}
}

// A root that cannot be written must not cost the other root its install: the
// failure is reported, and the surviving root still has the skills.
func TestInstallToRootsKeepsGoingAfterAFailure(t *testing.T) {
	home := t.TempDir()
	blocked := filepath.Join(home, "blocked")
	if err := os.WriteFile(blocked, []byte("a file where a directory is wanted"), 0o644); err != nil {
		t.Fatal(err)
	}
	good := filepath.Join(home, "good")
	roots := []Root{{Name: "claude", Path: blocked}, {Name: "agents", Path: good}}
	skills, err := Guides()
	if err != nil {
		t.Fatal(err)
	}

	results := InstallToRoots(roots, skills, InstallOpts{})
	if results[0].Err == nil {
		t.Fatal("a root under a regular file must report an error")
	}
	if results[1].Err != nil {
		t.Fatalf("the second root must still install: %v", results[1].Err)
	}
	if len(results[1].Written) != len(skills) {
		t.Errorf("second root wrote %d of %d skills", len(results[1].Written), len(skills))
	}
}
