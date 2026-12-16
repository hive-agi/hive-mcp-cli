// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

// The hive seed pack: hive's operating knowledge, shipped inside the CLI as
// skill files in the Agent Skills format (YAML front matter + markdown).
//
// The same skills are the source of truth in hive-mcp under
// resources/hive-mcp/skills/ (indexed by resources/hive-mcp/seed-pack.edn),
// where `memory seed` imports them into hive's memory and the ling primer
// reads them. They are embedded here as well so that a first run on a machine
// with no hive-mcp checkout, no network and no token still leaves the guidance
// in the user's skills directory: the installer runs before anything else
// exists.
//
// Keep the two copies byte-identical. The tests in pack_test.go hold the
// front matter to the Agent Skills spec (only the spec's fields, name equal
// to the directory, description 1..1024) and pin hive-getting-started as the
// entry point; refresh the copies from hive-mcp when a skill changes there
// (README, Development).
package skill

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

//go:embed pack/*/SKILL.md
var packFS embed.FS

// SeedPack returns the seed-pack skills, name-sorted.
//
// These are what a person's agents should know about hive out of the box:
// which tools answer which question, how to edit code, the port 7910 rule,
// how to ship a change, how to track work in kanban and memory, how lings
// work, and what a guard refusal means.
func SeedPack() ([]Skill, error) {
	entries, err := fs.ReadDir(packFS, "pack")
	if err != nil {
		return nil, fmt.Errorf("read embedded seed pack: %w", err)
	}
	out := make([]Skill, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		s, err := readSeed(e.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Seed returns the one seed-pack skill named name.
func Seed(name string) (Skill, error) {
	all, err := SeedPack()
	if err != nil {
		return Skill{}, err
	}
	for _, s := range all {
		if s.Name == name {
			return s, nil
		}
	}
	names := make([]string, 0, len(all))
	for _, s := range all {
		names = append(names, s.Name)
	}
	return Skill{}, fmt.Errorf("no seed-pack skill named %q; have %s", name, strings.Join(names, ", "))
}

func readSeed(name string) (Skill, error) {
	body, err := packFS.ReadFile(path.Join("pack", name, "SKILL.md"))
	if err != nil {
		return Skill{}, fmt.Errorf("read seed-pack skill %s: %w", name, err)
	}
	return Skill{Name: name, Body: string(body)}, nil
}
