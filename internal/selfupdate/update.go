// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

package selfupdate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// `hive update --self` does not verify anything itself. The release's own
// install.sh does, with the tiers it reports on every install: sha256 of each
// binary against SHA256SUMS, the Ed25519 signature over SHA256SUMS with the key
// it pins, and GitHub build provenance through gh. A second verifier written
// here would be one more thing to keep in step, and the weaker of the two
// would decide.
//
// What this side checks is the installer it is about to run: the install.sh
// asset of the target release must hash to the line SHA256SUMS gives it AND to
// the digest hive-mcp.com serves from our own cluster. That is the check the
// README asks a careful newcomer to do by hand, and it means GitHub and the
// cluster would both have to be compromised. The installer then runs with
// --binaries-only (no skills, no client registration) and --require-signature
// (a machine that cannot check the signature is refused, not waved through),
// into a staging directory beside the binary, so the swap is one rename on the
// same filesystem.

const (
	// SecondOrigin serves install.sh.sha256 from a system that is not GitHub.
	SecondOrigin = "https://hive-mcp.com"
	// ReleaseDownload is where the release assets live.
	ReleaseDownload = "https://github.com/" + Repo + "/releases/download"
	// DownloadTimeout bounds each download of `hive update --self`.
	DownloadTimeout = 60 * time.Second
	installerAsset  = "install.sh"
	setupMCPBinary  = "hive-setup-mcp"
)

// ErrRefused marks a self-update that changed nothing. Its message always ends
// with the install.sh command that does the same job by hand.
var ErrRefused = errors.New("refused")

// InstallHint is the manual route, verified the way the README describes.
func InstallHint(binDir string) string {
	run := "sh install.sh"
	if binDir != "" {
		run += " --bin-dir " + binDir
	}
	return "update by hand with the verified installer:\n" +
		"    curl -fsSL " + SecondOrigin + "/install.sh -o install.sh\n" +
		"    curl -fsSL " + SecondOrigin + "/install.sh.sha256 -o install.sh.sha256\n" +
		"    sha256sum -c install.sh.sha256\n" +
		"    " + run
}

func refuse(binDir, format string, args ...any) error {
	return fmt.Errorf("%w: %s\n  %s", ErrRefused, fmt.Sprintf(format, args...), InstallHint(binDir))
}

// --- ports -------------------------------------------------------------------

// Sys is every effect `hive update --self` performs. DefaultSys is the machine.
type Sys struct {
	HTTP         Doer
	Executable   func() (string, error)
	EvalSymlinks func(string) (string, error)
	Stat         func(string) (os.FileInfo, error)
	MkdirTemp    func(dir, pattern string) (string, error)
	WriteFile    func(path string, data []byte, perm os.FileMode) error
	Rename       func(from, to string) error
	RemoveAll    func(string) error
	// Run executes argv with the user's terminal attached.
	Run func(argv ...string) error
	// Output runs argv and returns its combined output.
	Output func(argv ...string) (string, error)
	Say    func(string)
}

// DefaultSys wires Sys to the OS.
func DefaultSys() Sys {
	return Sys{
		HTTP:         &http.Client{Timeout: DownloadTimeout},
		Executable:   os.Executable,
		EvalSymlinks: filepath.EvalSymlinks,
		Stat:         os.Stat,
		MkdirTemp:    os.MkdirTemp,
		WriteFile:    os.WriteFile,
		Rename:       os.Rename,
		RemoveAll:    os.RemoveAll,
		Run: func(argv ...string) error {
			cmd := exec.Command(argv[0], argv[1:]...)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
			return cmd.Run()
		},
		Output: func(argv ...string) (string, error) {
			out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput()
			return string(out), err
		},
		Say: func(s string) { fmt.Println("  " + s) },
	}
}

// --- pure decisions ------------------------------------------------------------

// Request is what `hive update --self` was asked.
type Request struct {
	// Current is the version this binary reports.
	Current string
	// Version pins the target release; empty means the latest.
	Version string
	// Force replaces a binary that is not behind, or not a comparable release.
	Force  bool
	DryRun bool
}

// Decision is what to do once the target release is known.
type Decision int

const (
	// Replace swaps the binary for the target release.
	Replace Decision = iota
	// UpToDate changes nothing: this binary is the target or newer.
	UpToDate
	// Incomparable refuses: this build is not a release, so nothing says it is behind.
	Incomparable
)

// Decide is pure: current and target versions, and --force, to what to do.
func Decide(current, target string, force bool) Decision {
	switch {
	case force:
		return Replace
	case !Comparable(current):
		return Incomparable
	case Behind(current, target):
		return Replace
	default:
		return UpToDate
	}
}

// Sha256Hex is the lowercase hex sha256 of b.
func Sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// digestFor finds name's digest in a `sha256sum` listing: "<hex>  name" or
// "<hex> *name". "" when the listing has no line for exactly that name.
func digestFor(listing []byte, name string) string {
	for _, line := range strings.Split(string(listing), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 || strings.TrimPrefix(f[1], "*") != name {
			continue
		}
		if d := strings.ToLower(f[0]); len(d) == 64 && isHex(d) {
			return d
		}
	}
	return ""
}

func isHex(s string) bool {
	for _, r := range s {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return true
}

// VerifyInstaller is pure: the installer is trusted to run only when its
// sha256 is the one the release's SHA256SUMS lists for install.sh AND the one
// the second origin publishes. Either missing is a refusal, never a pass.
func VerifyInstaller(installer, sums, origin []byte) error {
	got := Sha256Hex(installer)
	listed := digestFor(sums, installerAsset)
	switch {
	case listed == "":
		return errors.New("the release's SHA256SUMS lists no install.sh")
	case listed != got:
		return fmt.Errorf("install.sh hashes to %s, the release's SHA256SUMS says %s", got, listed)
	}
	published := digestFor(origin, installerAsset)
	switch {
	case published == "":
		return fmt.Errorf("%s/install.sh.sha256 names no install.sh", SecondOrigin)
	case published != got:
		return fmt.Errorf("install.sh hashes to %s, %s/install.sh.sha256 says %s (it vouches only for the latest release's installer)", got, SecondOrigin, published)
	}
	return nil
}

// InstallerArgv runs the release installer in the mode that only fetches,
// verifies and installs the binaries, into dir.
func InstallerArgv(installer, tag, dir string) []string {
	return []string{"sh", installer,
		"--binaries-only", "--require-signature",
		"--version", strings.TrimPrefix(tag, "v"),
		"--bin-dir", dir}
}

// --- boundary ------------------------------------------------------------------

// Updater replaces the running hive binary with a verified release.
type Updater struct {
	Sys Sys
	// Latest finds the newest release; consulted only without Request.Version.
	Latest func(context.Context) (string, error)
	// SecondOrigin and ReleaseBase default to the real ones.
	SecondOrigin string
	ReleaseBase  string
}

// NewUpdater wires an Updater to the machine.
func NewUpdater() *Updater {
	c := NewChecker()
	c.Timeout = 10 * time.Second
	return &Updater{Sys: DefaultSys(), Latest: c.Fetch}
}

func (u *Updater) origin() string {
	if u.SecondOrigin != "" {
		return strings.TrimSuffix(u.SecondOrigin, "/")
	}
	return SecondOrigin
}

func (u *Updater) releaseBase() string {
	if u.ReleaseBase != "" {
		return strings.TrimSuffix(u.ReleaseBase, "/")
	}
	return ReleaseDownload
}

// Run performs `hive update --self`. Any error wraps ErrRefused, and nothing
// on disk changed: the swap is the last step and happens only after the
// installer verified every tier it requires.
func (u *Updater) Run(ctx context.Context, req Request) error {
	sys := u.Sys

	exe, err := sys.Executable()
	if err != nil {
		return refuse("", "cannot locate this binary: %v", err)
	}
	if real, err := sys.EvalSymlinks(exe); err == nil {
		exe = real
	}
	binDir := filepath.Dir(exe)

	target := req.Version
	if target == "" {
		if u.Latest == nil {
			return refuse(binDir, "no way to ask for the latest release")
		}
		if target, err = u.Latest(ctx); err != nil {
			return refuse(binDir, "cannot read the latest release: %v", err)
		}
	}
	if !Comparable(target) {
		return refuse(binDir, "%q is not a release version (want vMAJOR.MINOR.PATCH)", target)
	}
	target = Tag(target)

	switch Decide(req.Current, target, req.Force) {
	case UpToDate:
		sys.Say(fmt.Sprintf("hive %s is up to date (latest %s); nothing to do", Tag(req.Current), target))
		return nil
	case Incomparable:
		return refuse(binDir, "this build reports %q, not a release version, so nothing says it is behind %s; pass --force to replace it anyway", req.Current, target)
	}

	installer := u.releaseBase() + "/" + target + "/" + installerAsset
	if req.DryRun {
		sys.Say("dry run, nothing changes:")
		sys.Say(fmt.Sprintf("replace %s (%s) with %s", exe, req.Current, target))
		sys.Say("download " + installer + " and " + u.releaseBase() + "/" + target + "/SHA256SUMS")
		sys.Say("require its sha256 to match SHA256SUMS and " + u.origin() + "/install.sh.sha256")
		sys.Say("run " + strings.Join(InstallerArgv("install.sh", target, "<staging dir in "+binDir+">"), " "))
		sys.Say("check the staged binary reports " + target + ", then rename it over " + exe)
		return nil
	}

	sys.Say(fmt.Sprintf("hive %s -> %s (%s)", req.Current, target, exe))
	script, err := u.get(ctx, installer)
	if err != nil {
		return refuse(binDir, "cannot download %s: %v (releases before the one that ships --binaries-only cannot self-update)", installer, err)
	}
	sums, err := u.get(ctx, u.releaseBase()+"/"+target+"/SHA256SUMS")
	if err != nil {
		return refuse(binDir, "cannot download the release's SHA256SUMS: %v", err)
	}
	vouch, err := u.get(ctx, u.origin()+"/install.sh.sha256")
	if err != nil {
		return refuse(binDir, "cannot read the second origin %s/install.sh.sha256: %v", u.origin(), err)
	}
	if err := VerifyInstaller(script, sums, vouch); err != nil {
		return refuse(binDir, "the installer did not verify: %v. Nothing was changed", err)
	}
	sys.Say("installer verified: sha256 matches SHA256SUMS and " + u.origin())

	stage, err := sys.MkdirTemp(binDir, ".hive-update-")
	if err != nil {
		return refuse(binDir, "cannot stage next to %s: %v", exe, err)
	}
	defer sys.RemoveAll(stage)

	scriptPath := filepath.Join(stage, installerAsset)
	if err := sys.WriteFile(scriptPath, script, 0o600); err != nil {
		return refuse(binDir, "cannot write the installer: %v", err)
	}
	if err := sys.Run(InstallerArgv(scriptPath, target, stage)...); err != nil {
		return refuse(binDir, "the installer refused (see its report above): %v. Nothing was changed", err)
	}

	staged := filepath.Join(stage, "hive")
	out, err := sys.Output(staged, "help")
	if err != nil || !strings.Contains(out, "Version: "+target) {
		return refuse(binDir, "the staged binary does not report %s. Nothing was changed", target)
	}

	// hive-setup-mcp first, hive last: a failure in between leaves the old
	// hive in place, and rerunning `hive update --self` finishes the job.
	sibling := filepath.Join(binDir, setupMCPBinary)
	if _, err := sys.Stat(sibling); err == nil {
		if err := sys.Rename(filepath.Join(stage, setupMCPBinary), sibling); err != nil {
			return refuse(binDir, "cannot replace %s: %v. hive itself was not changed", sibling, err)
		}
	}
	if err := sys.Rename(staged, exe); err != nil {
		return refuse(binDir, "cannot replace %s: %v", exe, err)
	}
	sys.Say(fmt.Sprintf("updated %s to %s", exe, target))
	sys.Say("refresh the setup skills with: hive guide --install")
	return nil
}

func (u *Updater) get(ctx context.Context, url string) ([]byte, error) {
	if u.Sys.HTTP == nil {
		return nil, errors.New("no HTTP client")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := u.Sys.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %d", url, resp.StatusCode)
	}
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, io.LimitReader(resp.Body, 1<<20)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
