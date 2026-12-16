// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

package skill

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Root is one user-level skills directory an agent client reads.
//
// hive writes two: Claude Code's own directory, and the cross-client path
// ~/.agents/skills, which Codex ($HOME/.agents/skills), Gemini CLI (an alias
// of ~/.gemini/skills) and Cursor (~/.agents/skills as well as
// ~/.cursor/skills) all scan. Writing only ~/.claude/skills left a Codex or
// Cursor user with nothing to read.
type Root struct {
	Name string // "claude" or "agents"
	Path string
}

// ManifestName is the file, inside a skills root, that records what hive
// installed and the sha256 of each installed file.
//
// Without it an install cannot tell its own skill from a user's edit of the
// same name, nor from a third-party skill that happens to share a name: both
// look like "a file that differs from the embedded copy". With it, an
// install overwrites only what it wrote and left alone.
const ManifestName = ".hive-skills.json"

// DefaultRoot is where Claude Code reads user skills from.
// HIVE_SKILLS_DIR overrides it, which is what a test and a non-default
// CLAUDE_CONFIG_DIR both need.
func DefaultRoot() string {
	if d := strings.TrimSpace(os.Getenv("HIVE_SKILLS_DIR")); d != "" {
		return d
	}
	if d := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR")); d != "" {
		return filepath.Join(d, "skills")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "skills"
	}
	return filepath.Join(home, ".claude", "skills")
}

// AgentsRoot is the cross-client user-level skills directory: the Agent Skills
// standard's interoperable location, read by Codex, Gemini CLI, Cursor and
// others. HIVE_AGENTS_SKILLS_DIR overrides it.
func AgentsRoot() string {
	if d := strings.TrimSpace(os.Getenv("HIVE_AGENTS_SKILLS_DIR")); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".agents", "skills")
}

// Roots returns every user-level skills directory hive installs into, in
// report order: Claude Code first, then the cross-client path. A root that
// resolves empty (no home directory) or duplicates an earlier one is skipped.
func Roots() []Root {
	out := make([]Root, 0, 2)
	seen := map[string]bool{}
	add := func(name, path string) {
		if path == "" || seen[filepath.Clean(path)] {
			return
		}
		seen[filepath.Clean(path)] = true
		out = append(out, Root{Name: name, Path: path})
	}
	add("claude", DefaultRoot())
	add("agents", AgentsRoot())
	return out
}

// Status is what an install decided about one skill.
type Status string

const (
	// StatusWritten: the file was created, or replaced because the manifest
	// showed the copy on disk was still hive's own.
	StatusWritten Status = "written"
	// StatusUnchanged: the file on disk is already the embedded body.
	StatusUnchanged Status = "unchanged"
	// StatusDiverged: the file on disk is not what hive installed (the user
	// edited it, or another tool put a same-named skill there). Skipped.
	StatusDiverged Status = "diverged"
)

// Written reports what an install did to one skill under one root.
type Written struct {
	Name    string
	Path    string
	Changed bool
	Status  Status
}

// Manifest is the record of one skills root: skill name -> sha256 of the
// installed SKILL.md. Written by hive, read by hive; a root without one has
// nothing hive may overwrite.
type Manifest struct {
	// Version is the manifest format, so a later shape can be told apart.
	Version int `json:"version"`
	// Skills maps a skill directory name to the sha256 hex of its SKILL.md
	// as hive last installed it.
	Skills map[string]string `json:"skills"`
}

func newManifest() Manifest {
	return Manifest{Version: 1, Skills: map[string]string{}}
}

// ManifestPath is the manifest inside root.
func ManifestPath(root string) string { return filepath.Join(root, ManifestName) }

// ReadManifest reads the manifest of ROOT. A missing or unreadable manifest
// answers an empty one: hive then treats every existing file as not its own
// and will not overwrite it, which is the safe direction to fail.
func ReadManifest(root string) Manifest {
	m := newManifest()
	raw, err := os.ReadFile(ManifestPath(root))
	if err != nil {
		return m
	}
	if json.Unmarshal(raw, &m) != nil || m.Skills == nil {
		return newManifest()
	}
	if m.Version == 0 {
		m.Version = 1
	}
	return m
}

// WriteManifest writes the manifest of ROOT, creating the root if needed. It
// is written atomically enough for this purpose (temp file then rename) so an
// interrupted install never leaves a half-written record that would make the
// next install think every file was edited by the user.
func WriteManifest(root string, m Manifest) error {
	if m.Skills == nil {
		m.Skills = map[string]string{}
	}
	if m.Version == 0 {
		m.Version = 1
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", root, err)
	}
	body, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	body = append(body, '\n')

	tmp := ManifestPath(root) + ".tmp"
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, ManifestPath(root)); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("rename %s: %w", tmp, err)
	}
	return nil
}

// Hash is the sha256 hex of a skill's body, the value a manifest records.
func Hash(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

// InstallOpts carries the one decision an install can be told to reverse.
type InstallOpts struct {
	// Force overwrites a file the manifest does not claim (or claims with a
	// different hash): a card that the user asked for anyway.
	Force bool
}

// Install writes one skill under root, never clobbering what hive did not
// write. It is idempotent: a skill whose body is already byte-identical is
// left alone and reported unchanged, so running it on every setup does not
// churn mtimes or look like work.
//
// The rule, unchanged from hive-mcp's `memory seed` :diverged:
//
//	no file on disk            -> write it, record its hash
//	identical to the body      -> unchanged, record its hash
//	manifest hash == on disk   -> hive wrote it, replace it, record the new hash
//	no manifest entry, on-disk
//	hash is a body hive once
//	shipped (knownHashes)      -> a pre-manifest install of hive's: replace,
//	                              record
//	otherwise                  -> the user (or another tool) owns it: skip,
//	                              report diverged, touch nothing
//
// A root with no manifest entry for a name that exists on disk is DIVERGED
// unless its bytes are a known hive body: ~/.agents/skills is a shared
// directory other tools write into, so a same-named skill there belongs to
// whoever put it there. Force overrides the skip.
//
// It refuses to write outside root, because Name comes from a catalog this
// process did not author: an id carrying a path separator would otherwise
// place a file anywhere the user can write.
func Install(root string, s Skill, opts InstallOpts) (Written, error) {
	ws, err := InstallAll(root, []Skill{s}, opts)
	if len(ws) == 0 {
		return Written{Name: s.Name, Path: s.Path(root)}, err
	}
	return ws[0], err
}

// installOne applies the rule above to one skill, recording into M (the
// manifest of ROOT, shared across one InstallAll run so every skill's entry
// survives to the single write at the end).
func installOne(root string, s Skill, opts InstallOpts, m *Manifest) (Written, error) {
	w := Written{Name: s.Name, Path: s.Path(root)}
	if err := safeName(s.Name); err != nil {
		return w, err
	}
	want := Hash(s.Body)

	prior, readErr := os.ReadFile(w.Path)
	switch {
	case readErr == nil && string(prior) == s.Body:
		w.Status = StatusUnchanged
		m.Skills[s.Name] = want
		return w, nil

	case readErr == nil:
		// Something is there and it is not the embedded body. Overwrite only
		// when hive provably wrote it, unless --force: the manifest records
		// this exact copy, or (no entry: an install from before the manifest
		// existed) its bytes are a body hive once shipped under this name.
		have := Hash(string(prior))
		recorded, inManifest := m.Skills[s.Name]
		ours := (inManifest && recorded == have) || (!inManifest && knownShipped(s.Name, have))
		if !opts.Force && !ours {
			w.Status = StatusDiverged
			return w, nil
		}

	case !os.IsNotExist(readErr):
		return w, fmt.Errorf("read %s: %w", w.Path, readErr)
	}

	if err := os.MkdirAll(s.Dir(root), 0o755); err != nil {
		return w, fmt.Errorf("create %s: %w", s.Dir(root), err)
	}
	if err := os.WriteFile(w.Path, []byte(s.Body), 0o644); err != nil {
		return w, fmt.Errorf("write %s: %w", w.Path, err)
	}
	w.Changed = true
	w.Status = StatusWritten
	m.Skills[s.Name] = want
	return w, nil
}

// safeName rejects a skill name that could escape the skills root.
func safeName(name string) error {
	switch {
	case name == "", name == ".", name == "..":
		return fmt.Errorf("refusing to install a skill named %q", name)
	case strings.ContainsRune(name, os.PathSeparator),
		strings.ContainsRune(name, '/'),
		strings.ContainsRune(name, '\\'):
		return fmt.Errorf("refusing to install a skill whose name carries a path separator: %q", name)
	}
	return nil
}

// InstallAll writes every skill under root, reporting each, and saves the
// manifest once at the end (so an interrupted run leaves the manifest as it
// was, and the next run re-reads the disk rather than trusting a half state).
func InstallAll(root string, skills []Skill, opts InstallOpts) ([]Written, error) {
	out := make([]Written, 0, len(skills))
	m := ReadManifest(root)
	for _, s := range skills {
		w, err := installOne(root, s, opts, &m)
		if err != nil {
			return out, err
		}
		out = append(out, w)
	}
	if err := WriteManifest(root, m); err != nil {
		return out, err
	}
	return out, nil
}

// RootResult is what InstallToRoots did under one root.
type RootResult struct {
	Root    Root
	Written []Written
	Err     error
}

// InstallToRoots writes SKILLS under every root, reporting per root. One root
// failing does not stop the next: a missing ~/.agents parent, or an
// unwritable one, must not cost the Claude Code install that came before it.
func InstallToRoots(roots []Root, skills []Skill, opts InstallOpts) []RootResult {
	out := make([]RootResult, 0, len(roots))
	for _, r := range roots {
		w, err := InstallAll(r.Path, skills, opts)
		out = append(out, RootResult{Root: r, Written: w, Err: err})
	}
	return out
}
