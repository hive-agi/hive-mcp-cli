// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

package skill

import (
	"os"
	"path/filepath"
	"testing"
)

func mustInstall(t *testing.T, root string, s Skill, opts InstallOpts) Written {
	t.Helper()
	ws, err := InstallAll(root, []Skill{s}, opts)
	if err != nil {
		t.Fatalf("install %s: %v", s.Name, err)
	}
	return ws[0]
}

func readSkill(t *testing.T, root, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, name, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var v1 = Skill{Name: "demo", Body: "---\nname: demo\ndescription: v1\n---\nv1\n"}
var v2 = Skill{Name: "demo", Body: "---\nname: demo\ndescription: v2\n---\nv2\n"}

// Fresh install: written, and the manifest records the hash of what landed.
func TestFreshInstallWritesAndRecordsTheHash(t *testing.T) {
	root := t.TempDir()
	if w := mustInstall(t, root, v1, InstallOpts{}); w.Status != StatusWritten || !w.Changed {
		t.Fatalf("fresh install = %+v, want written", w)
	}
	if got := ReadManifest(root).Skills["demo"]; got != Hash(v1.Body) {
		t.Errorf("manifest hash = %q, want %q", got, Hash(v1.Body))
	}
	if _, err := os.Stat(ManifestPath(root)); err != nil {
		t.Errorf("no manifest at %s: %v", ManifestPath(root), err)
	}
}

// One run over many skills records EVERY skill, not just the last one: the
// manifest is read once, filled across the loop, written once.
func TestOneRunRecordsEverySkillInTheManifest(t *testing.T) {
	root := t.TempDir()
	pack, err := SeedPack()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InstallAll(root, pack, InstallOpts{}); err != nil {
		t.Fatal(err)
	}
	m := ReadManifest(root)
	if len(m.Skills) != len(pack) {
		t.Fatalf("manifest records %d skills after installing %d", len(m.Skills), len(pack))
	}
	for _, s := range pack {
		if m.Skills[s.Name] != Hash(s.Body) {
			t.Errorf("%s: manifest hash missing or wrong", s.Name)
		}
	}
	// A second run keeps them all.
	if _, err := InstallAll(root, pack, InstallOpts{}); err != nil {
		t.Fatal(err)
	}
	if got := len(ReadManifest(root).Skills); got != len(pack) {
		t.Errorf("after a re-run the manifest records %d of %d", got, len(pack))
	}
}

// Re-install of the same body: unchanged, nothing rewritten.
func TestReinstallOfTheSameBodyIsUnchanged(t *testing.T) {
	root := t.TempDir()
	mustInstall(t, root, v1, InstallOpts{})
	if w := mustInstall(t, root, v1, InstallOpts{}); w.Status != StatusUnchanged || w.Changed {
		t.Fatalf("re-install = %+v, want unchanged", w)
	}
}

// A newer hive body replaces a copy hive installed and nobody touched: that is
// an upgrade, not a clobber.
func TestANewerBodyReplacesAnUntouchedHiveCopy(t *testing.T) {
	root := t.TempDir()
	mustInstall(t, root, v1, InstallOpts{})
	if w := mustInstall(t, root, v2, InstallOpts{}); w.Status != StatusWritten {
		t.Fatalf("upgrade = %+v, want written", w)
	}
	if readSkill(t, root, "demo") != v2.Body {
		t.Error("the untouched copy was not upgraded")
	}
	if ReadManifest(root).Skills["demo"] != Hash(v2.Body) {
		t.Error("manifest not updated to the new hash")
	}
}

// The user edited the installed skill: skipped, reported diverged, the edit
// and the recorded hash both survive.
func TestAUserEditedSkillIsSkippedAsDiverged(t *testing.T) {
	root := t.TempDir()
	mustInstall(t, root, v1, InstallOpts{})
	edited := v1.Body + "\nmy own note\n"
	if err := os.WriteFile(filepath.Join(root, "demo", "SKILL.md"), []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	if w := mustInstall(t, root, v2, InstallOpts{}); w.Status != StatusDiverged || w.Changed {
		t.Fatalf("install over a user edit = %+v, want diverged", w)
	}
	if readSkill(t, root, "demo") != edited {
		t.Error("the user's edit was overwritten")
	}
	if ReadManifest(root).Skills["demo"] != Hash(v1.Body) {
		t.Error("a skipped skill must keep the hash hive last installed")
	}
}

// A same-named skill another tool put in a shared root (no manifest entry) is
// not hive's: skipped, reported diverged.
func TestAThirdPartySkillOfTheSameNameIsSkipped(t *testing.T) {
	root := t.TempDir()
	theirs := "---\nname: demo\ndescription: someone else's\n---\ntheirs\n"
	if err := os.MkdirAll(filepath.Join(root, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "demo", "SKILL.md"), []byte(theirs), 0o644); err != nil {
		t.Fatal(err)
	}

	if w := mustInstall(t, root, v1, InstallOpts{}); w.Status != StatusDiverged {
		t.Fatalf("install over a third-party skill = %+v, want diverged", w)
	}
	if readSkill(t, root, "demo") != theirs {
		t.Error("a third-party skill was overwritten")
	}
	if _, ok := ReadManifest(root).Skills["demo"]; ok {
		t.Error("hive must not claim a skill it did not write")
	}
}

// --force overwrites a diverged skill and takes ownership in the manifest.
func TestForceOverwritesADivergedSkill(t *testing.T) {
	root := t.TempDir()
	mustInstall(t, root, v1, InstallOpts{})
	if err := os.WriteFile(filepath.Join(root, "demo", "SKILL.md"), []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if w := mustInstall(t, root, v2, InstallOpts{Force: true}); w.Status != StatusWritten {
		t.Fatalf("forced install = %+v, want written", w)
	}
	if readSkill(t, root, "demo") != v2.Body {
		t.Error("force did not overwrite")
	}
	if ReadManifest(root).Skills["demo"] != Hash(v2.Body) {
		t.Error("force must record the new hash")
	}
	// And the next plain install sees it as hive's again.
	if w := mustInstall(t, root, v2, InstallOpts{}); w.Status != StatusUnchanged {
		t.Errorf("after force, re-install = %+v, want unchanged", w)
	}
}

// A corrupt manifest reads as empty, which is the safe direction: existing
// files become not-ours and are skipped, never clobbered.
func TestACorruptManifestFailsSafe(t *testing.T) {
	root := t.TempDir()
	mustInstall(t, root, v1, InstallOpts{})
	if err := os.WriteFile(ManifestPath(root), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if w := mustInstall(t, root, v2, InstallOpts{}); w.Status != StatusDiverged {
		t.Errorf("with a corrupt manifest, install = %+v, want diverged", w)
	}
	if readSkill(t, root, "demo") != v1.Body {
		t.Error("a file was overwritten under a corrupt manifest")
	}
}
