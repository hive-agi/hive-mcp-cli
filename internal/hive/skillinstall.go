// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

package hive

import (
	"fmt"

	"github.com/fatih/color"
	"github.com/hive-agi/hive-mcp-cli/internal/skill"
)

// installSkills writes SKILLS under every user-level skills root hive knows:
// Claude Code's directory and the cross-client ~/.agents/skills path, which
// Codex, Gemini CLI, Cursor and others read. It prints one table per root and
// returns how many skills changed anywhere.
//
// A root that fails does not stop the next one. The Claude Code install that
// came before an unwritable ~/.agents must still stand, and the failure is
// reported rather than swallowed.
func installSkills(skills []skill.Skill) (int, error) {
	roots := skill.Roots()
	results := skill.InstallToRoots(roots, skills)
	total := 0
	var firstErr error

	for _, r := range results {
		if r.Err != nil {
			fmt.Printf("\n%s (%s): %v\n", color.RedString("failed"), r.Root.Path, r.Err)
			if firstErr == nil {
				firstErr = r.Err
			}
			continue
		}
		changed := 0
		for _, w := range r.Written {
			mark := "unchanged"
			if w.Changed {
				mark = color.GreenString("written")
				changed++
			}
			fmt.Printf("  %-28s %s\n", w.Name, mark)
		}
		total += changed
		fmt.Printf("\n%d skill(s) under %s (%s), %d changed.\n", len(r.Written), r.Root.Path, r.Root.Name, changed)
	}

	if total > 0 {
		fmt.Println("Your agents pick them up on their next start.")
	}
	return total, firstErr
}
