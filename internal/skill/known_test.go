// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

package skill

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// plantPreManifest puts BODY at root/name/SKILL.md the way an install from
// before the manifest did: the file, and no .hive-skills.json.
func plantPreManifest(t *testing.T, root, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, name, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ManifestPath(root)); !os.IsNotExist(err) {
		t.Fatalf("a pre-manifest root must have no manifest")
	}
}

func historical(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "historical", file))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A guide an older CLI installed (the body before cli#4, real bytes from git
// history, no manifest) is hive's: the upgrade replaces it and records it.
func TestAPreManifestGuideFromAnOlderCLIIsUpgraded(t *testing.T) {
	root := t.TempDir()
	old := historical(t, "hive-mcp-setup.pre-cli4.md")
	plantPreManifest(t, root, "hive-mcp-setup", old)

	cur, err := Guide("hive-mcp-setup")
	if err != nil {
		t.Fatal(err)
	}
	if old == cur.Body {
		t.Fatal("testdata must be an OLD body, not the current one")
	}
	w := mustInstall(t, root, cur, InstallOpts{})
	if w.Status != StatusWritten {
		t.Fatalf("pre-manifest hive guide = %+v, want written (upgraded)", w)
	}
	if readSkill(t, root, "hive-mcp-setup") != cur.Body {
		t.Error("the stale guide was not replaced")
	}
	if ReadManifest(root).Skills["hive-mcp-setup"] != Hash(cur.Body) {
		t.Error("the upgraded guide was not recorded in the manifest")
	}
}

// A pre-#875 seed-pack skill (primer:/memory: front matter, as cli#5 first
// shipped it) is upgraded to the spec-conformant body the same way.
func TestAPrePackSpecSkillIsUpgraded(t *testing.T) {
	root := t.TempDir()
	plantPreManifest(t, root, "tools-tour", historical(t, "tools-tour.pre-875.md"))

	cur, err := Seed("tools-tour")
	if err != nil {
		t.Fatal(err)
	}
	if w := mustInstall(t, root, cur, InstallOpts{}); w.Status != StatusWritten {
		t.Fatalf("pre-#875 tools-tour = %+v, want written", w)
	}
	if readSkill(t, root, "tools-tour") != cur.Body {
		t.Error("the pre-#875 body was not replaced")
	}
}

// A known OLD body is only hive's when there is no manifest entry. Once the
// manifest records something else for the name, the manifest is the truth: a
// file that matches neither the record nor the current body is diverged, even
// if it happens to equal an old shipped body.
func TestTheManifestWinsOverTheKnownList(t *testing.T) {
	root := t.TempDir()
	cur, err := Guide("hive-mcp-setup")
	if err != nil {
		t.Fatal(err)
	}
	mustInstall(t, root, cur, InstallOpts{}) // records the current hash
	// The user deliberately pins the old guide back.
	if err := os.WriteFile(filepath.Join(root, "hive-mcp-setup", "SKILL.md"),
		[]byte(historical(t, "hive-mcp-setup.pre-cli4.md")), 0o644); err != nil {
		t.Fatal(err)
	}
	if w := mustInstall(t, root, cur, InstallOpts{}); w.Status != StatusDiverged {
		t.Errorf("a user-restored old body under a manifest entry = %+v, want diverged", w)
	}
}

// An unknown body with no manifest entry is still not hive's: the known list
// widens ownership only to exact bytes hive shipped.
func TestAnUnknownPreManifestFileIsStillDiverged(t *testing.T) {
	root := t.TempDir()
	plantPreManifest(t, root, "hive-mcp-setup", historical(t, "hive-mcp-setup.pre-cli4.md")+"\nmy note\n")
	cur, err := Guide("hive-mcp-setup")
	if err != nil {
		t.Fatal(err)
	}
	if w := mustInstall(t, root, cur, InstallOpts{}); w.Status != StatusDiverged {
		t.Errorf("an edited old guide with no manifest = %+v, want diverged", w)
	}
}

// The known list holds OLD bodies only, well-formed, and only for names hive
// ships. A current body in it would be harmless but means a refresh forgot
// to move the old hash in; a misspelt name would never match anything.
func TestKnownHashesNeverIncludeTheCurrentBody(t *testing.T) {
	guides, err := Guides()
	if err != nil {
		t.Fatal(err)
	}
	pack, err := SeedPack()
	if err != nil {
		t.Fatal(err)
	}
	current := map[string]string{}
	for _, s := range append(guides, pack...) {
		current[s.Name] = Hash(s.Body)
	}
	hex64 := regexp.MustCompile(`^[0-9a-f]{64}$`)
	for name, hashes := range knownHashes {
		cur, shipped := current[name]
		if !shipped {
			t.Errorf("knownHashes names %q, which hive does not ship", name)
		}
		for _, h := range hashes {
			if !hex64.MatchString(h) {
				t.Errorf("%s: %q is not a sha256 hex", name, h)
			}
			if h == cur {
				t.Errorf("%s: the current body's hash is in the known-old list", name)
			}
		}
	}
	for _, f := range []struct{ name, file string }{
		{"hive-mcp-setup", "hive-mcp-setup.pre-cli4.md"},
		{"tools-tour", "tools-tour.pre-875.md"},
	} {
		if !knownShipped(f.name, Hash(historical(t, f.file))) {
			t.Errorf("%s: the historical body in testdata is not in knownHashes", f.file)
		}
	}
}
