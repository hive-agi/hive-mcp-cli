// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

package skill

import "strings"

// GuideSummary is the one-line description a skill's frontmatter carries:
// its description cut at the first sentence.
func GuideSummary(s Skill) string {
	desc := frontmatterField(s.Body, "description")
	if i := strings.IndexRune(desc, '.'); i > 0 {
		return desc[:i+1]
	}
	return desc
}

// frontmatterField reads one scalar key out of the leading YAML block. It
// handles exactly the shape these files are written in (`key: value` on one
// line), and returns "" for anything else rather than pulling in a parser.
func frontmatterField(body, key string) string {
	if !strings.HasPrefix(body, "---\n") {
		return ""
	}
	end := strings.Index(body[4:], "\n---")
	if end < 0 {
		return ""
	}
	for _, line := range strings.Split(body[4:4+end], "\n") {
		if rest, ok := strings.CutPrefix(line, key+":"); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}
