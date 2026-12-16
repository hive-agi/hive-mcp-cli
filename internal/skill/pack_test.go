// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

package skill

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The Agent Skills spec (agentskills.io/specification) names exactly these
// front-matter fields. Claude Code, Codex, Cursor, Gemini CLI, skills-ref and
// `npx skills` drop or reject anything else, so a skill hive ships carries
// only these. Mirrors hive-mcp.memory.seed.spec/allowed-fields.
var specFields = map[string]bool{
	"name": true, "description": true, "license": true,
	"compatibility": true, "metadata": true, "allowed-tools": true,
}

var specName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// topLevelKeys answers the top-level keys of BODY's YAML front matter: lines
// that start a key at column 0. Indented lines belong to a mapping above.
func topLevelKeys(t *testing.T, body string) []string {
	t.Helper()
	if !strings.HasPrefix(body, "---\n") {
		t.Fatalf("no YAML front matter")
	}
	end := strings.Index(body[4:], "\n---")
	if end < 0 {
		t.Fatalf("front matter not closed with ---")
	}
	var keys []string
	for _, line := range strings.Split(body[4:4+end], "\n") {
		if line == "" || line[0] == ' ' || line[0] == '\t' || line[0] == '#' {
			continue
		}
		if i := strings.Index(line, ":"); i > 0 {
			keys = append(keys, line[:i])
		}
	}
	return keys
}

// The pack on disk is the contract: every directory under pack/ is one skill,
// so the count is derived, never hardcoded (a skill added in hive-mcp and
// copied here must not break a number somewhere).
func TestSeedPackIsEveryEmbeddedDirectory(t *testing.T) {
	pack, err := SeedPack()
	if err != nil {
		t.Fatalf("SeedPack: %v", err)
	}
	dirs, err := fs.ReadDir(packFS, "pack")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, d := range dirs {
		if d.IsDir() {
			n++
		}
	}
	if n == 0 || len(pack) != n {
		t.Fatalf("SeedPack returned %d skills for %d embedded directories", len(pack), n)
	}
}

// hive-getting-started is the entry point a new user is told to read, and
// repl-and-ports carries the port 7910 rule; both must ship.
func TestSeedPackIncludesTheEntryPoints(t *testing.T) {
	for _, name := range []string{"hive-getting-started", "tools-tour", "repl-and-ports", "guards"} {
		if _, err := Seed(name); err != nil {
			t.Errorf("Seed(%q): %v", name, err)
		}
	}
}

// Every embedded skill, guides included, must be a valid Agent Skill: only the
// spec's fields, a spec-shaped name equal to its directory, and a description
// of 1..1024 characters. A skill whose name disagrees with its directory is
// installed under one name and announces another.
func TestEmbeddedSkillsFollowTheAgentSkillsSpec(t *testing.T) {
	pack, err := SeedPack()
	if err != nil {
		t.Fatal(err)
	}
	guides, err := Guides()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range append(append([]Skill{}, guides...), pack...) {
		for _, k := range topLevelKeys(t, s.Body) {
			if !specFields[k] {
				t.Errorf("%s: front-matter field %q is not in the Agent Skills spec", s.Name, k)
			}
		}
		name := frontmatterField(s.Body, "name")
		if name != s.Name {
			t.Errorf("%s: frontmatter name is %q, want the directory name", s.Name, name)
		}
		if len(name) > 64 || !specName.MatchString(name) {
			t.Errorf("%s: name %q breaks the spec's name rule", s.Name, name)
		}
		if desc := frontmatterField(s.Body, "description"); len(desc) < 1 || len(desc) > 1024 {
			t.Errorf("%s: description is %d chars, want 1..1024", s.Name, len(desc))
		}
		if err := safeName(s.Name); err != nil {
			t.Errorf("%s: %v", s.Name, err)
		}
	}
}

// The allowed-fields check itself must catch the pre-spec shape the pack used
// to have (primer:, memory:), or it proves nothing.
func TestTheAllowedFieldsCheckRejectsNonSpecKeys(t *testing.T) {
	old := "---\nname: x\ndescription: d\nprimer: p\nmemory:\n  id: seed-x\n---\nbody\n"
	var bad []string
	for _, k := range topLevelKeys(t, old) {
		if !specFields[k] {
			bad = append(bad, k)
		}
	}
	if strings.Join(bad, ",") != "primer,memory" {
		t.Errorf("non-spec keys found = %v, want [primer memory]", bad)
	}
}

func TestSeedFindsOneSkillAndRejectsAnUnknownName(t *testing.T) {
	s, err := Seed("repl-and-ports")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.Body, "7910") {
		t.Error("the repl-and-ports skill must state the port 7910 rule")
	}
	if _, err := Seed("no-such-skill"); err == nil {
		t.Fatal("want an error naming what is available")
	} else if !strings.Contains(err.Error(), "hive-getting-started") {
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

	for _, r := range InstallToRoots(roots, skills, InstallOpts{}) {
		if r.Err != nil {
			t.Fatalf("%s: %v", r.Root.Name, r.Err)
		}
		if len(r.Written) != len(skills) {
			t.Errorf("%s: %d results for %d skills", r.Root.Name, len(r.Written), len(skills))
		}
		for _, w := range r.Written {
			if w.Status != StatusWritten {
				t.Errorf("%s/%s: first install status %q", r.Root.Name, w.Name, w.Status)
			}
		}
	}
	for _, s := range pack {
		if _, err := os.Stat(filepath.Join(b, s.Name, "SKILL.md")); err != nil {
			t.Errorf("cross-client root missing %s: %v", s.Name, err)
		}
	}
	for _, r := range InstallToRoots(roots, skills, InstallOpts{}) {
		for _, w := range r.Written {
			if w.Status != StatusUnchanged {
				t.Errorf("%s/%s: re-install status %q, want unchanged", r.Root.Name, w.Name, w.Status)
			}
		}
	}
}
