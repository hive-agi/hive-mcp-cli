// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

// Package version is the one place the hive binaries learn which release
// they are. The release workflow stamps it from the git tag:
//
//	go build -ldflags "-X github.com/hive-agi/hive-mcp-cli/internal/version.Version=v0.5.0"
//
// A hand-set version string drifts: the v0.5.0 binary printed v0.4.0 because
// nobody edited the literal in cmd.go when VERSION was bumped.
package version

import "runtime/debug"

// Version is set at link time by -ldflags -X. Empty means "not stamped".
// It must stay a plain, uninitialised-by-expression string var: -X can only
// overwrite a string variable whose value is a constant or unset.
var Version = ""

// Dev is what an unstamped build with no usable module version reports.
const Dev = "dev"

// maxLen mirrors bonzai's limit on Cmd.Vers (it refuses 50 runes or more at
// run time, which would make every command fail).
const maxLen = 49

// String is the version the binaries report: the stamped one, else the
// module version Go recorded in the build (a `go install ...@v0.5.0`, or the
// VCS-derived pseudo-version of a `go build` in a checkout), else Dev.
func String() string {
	return Resolve(Version, buildInfoVersion())
}

// Resolve picks the reported version from the link-time stamp and the
// module version in the build info. Pure, so it is tested without a build.
func Resolve(stamped, module string) string {
	switch {
	case usable(stamped):
		return stamped
	case usable(module) && module != "(devel)":
		return module
	default:
		return Dev
	}
}

func usable(v string) bool { return v != "" && len(v) <= maxLen }

func buildInfoVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return info.Main.Version
}
