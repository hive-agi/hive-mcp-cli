// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The seed pack is the operating knowledge hive ships; these seven names are
// the contract with hive-mcp's resources/hive-mcp/skills and with the seed-pack
// index (resources/hive-mcp/seed-pack.edn).
func TestSeedPackIncludesTheOperatingSkills(t *testing.T) {
	pack, err := SeedPack()
	if err != nil {
		t.Fatalf("SeedPack: %v", err)
	}
	want := []string{
		"carto-editing", "git-and-shipping", "guards",
		"kanban-and-memory", "repl-and-ports", "swarm-and-lings", "tools-tour",
	}
	if len(pack) != len(want) {
		t.Fatalf("seed pack has %d skills, want %d", len(pack), len(want))
	}
	for i, name := range want {
		if pack[i].Name != name {
			t.Errorf("pack[%d] = %q, want %q", i, pack[i].Name, name)
		}
	}
}

// Every seed-pack skill must be a valid Agent Skill: frontmatter naming the
// directory, and a description long enough to trigger on. A skill whose name
// disagrees with its directory is installed under one name and announces
// another, which is the failure this pins.
func TestSeedPackCarriesValidFrontmatter(t *testing.T) {
	pack, err := SeedPack()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range pack {
		if !strings.HasPrefix(s.Body, "---\n") {
			t.Errorf("%s: body does not open with YAML frontmatter", s.Name)
		}
		if got := frontmatterField(s.Body, "name"); got != s.Name {
			t.Errorf("%s: frontmatter name is %q, want the directory name", s.Name, got)
		}
		if desc := frontmatterField(s.Body, "description"); len(desc) < 40 || len(desc) > 1024 {
			t.Errorf("%s: description is %d chars, want 40..1024", s.Name, len(desc))
		}
		if err := safeName(s.Name); err != nil {
			t.Errorf("%s: %v", s.Name, err)
		}
	}
}

func TestSeedFindsOneSkillAndRejectsAnUnknownName(t *testing.T) {
	s, err := Seed("repl-and-ports")
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "repl-and-ports" {
		t.Errorf("Seed returned %q", s.Name)
	}
	if !strings.Contains(s.Body, "7910") {
		t.Error("the repl-and-ports skill must state the port 7910 rule")
	}
	if _, err := Seed("no-such-skill"); err == nil {
		t.Fatal("want an error naming what is available")
	} else if !strings.Contains(err.Error(), "tools-tour") {
		t.Errorf("error should list the available names, got %q", err.Error())
	}
}

// `hive guide --install` writes the seed pack beside the guides, to both
// roots, and is idempotent.
func TestSeedPackInstallsIdempotentlyUnderEveryRoot(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	pack, err := SeedPack()
	if err != nil {
		t.Fatal(err)
	}
	guides, err := Guides()
	if err != nil {
		t.Fatal(err)
	}
	skills := append(append([]Skill{}, guides...), pack...)

	roots := []Root{{Name: "claude", Path: a}, {Name: "agents", Path: b}}
	for _, r := range InstallToRoots(roots, skills) {
		if r.Err != nil {
			t.Fatalf("%s: %v", r.Root.Name, r.Err)
		}
		for _, w := range r.Written {
			if !w.Changed {
				t.Errorf("%s/%s: first install reported unchanged", r.Root.Name, w.Name)
			}
		}
	}

	for _, s := range pack {
		p := filepath.Join(b, s.Name, "SKILL.md")
		if _, err := os.Stat(p); err != nil {
			t.Errorf("cross-client root missing %s: %v", s.Name, err)
		}
	}

	for _, r := range InstallToRoots(roots, skills) {
		for _, w := range r.Written {
			if w.Changed {
				t.Errorf("%s/%s: re-install rewrote an identical file", r.Root.Name, w.Name)
			}
		}
	}
}
