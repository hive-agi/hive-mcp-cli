// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

package selfupdate

import (
	"strconv"
	"strings"
)

// Semver is a release version, vMAJOR.MINOR.PATCH and nothing else.
type Semver [3]int

// Parse accepts exactly a release version: an optional leading v and three
// dot-separated decimal numbers. Everything else is refused, on purpose:
//
//   - "dev", the version of a build nobody stamped,
//   - a Go pseudo-version (v0.5.1-0.20261216...-abcdef), which a `go build`
//     in a checkout records and which says nothing about the release it is
//     ahead of or behind,
//   - "+dirty" builds and pre-releases (-rc1).
//
// A version Parse refuses is NOT comparable, and an incomparable build is
// never told it is behind.
func Parse(v string) (Semver, bool) {
	var s Semver
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return s, false
	}
	for i, p := range parts {
		if p == "" || len(p) > 9 {
			return s, false
		}
		for _, r := range p {
			if r < '0' || r > '9' {
				return s, false
			}
		}
		if len(p) > 1 && p[0] == '0' {
			return s, false
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			return s, false
		}
		s[i] = n
	}
	return s, true
}

// Comparable reports whether v is a release version Parse accepts.
func Comparable(v string) bool {
	_, ok := Parse(v)
	return ok
}

// Compare is -1, 0 or 1 as a is below, equal to or above b.
func Compare(a, b Semver) int {
	for i := range a {
		switch {
		case a[i] < b[i]:
			return -1
		case a[i] > b[i]:
			return 1
		}
	}
	return 0
}

// Behind reports whether current is an older release than latest. False
// whenever either side is not comparable: a dev build is never nagged.
func Behind(current, latest string) bool {
	c, ok := Parse(current)
	if !ok {
		return false
	}
	l, ok := Parse(latest)
	if !ok {
		return false
	}
	return Compare(c, l) < 0
}

// Tag renders v with exactly one leading "v", the form release tags take.
func Tag(v string) string {
	return "v" + strings.TrimPrefix(strings.TrimSpace(v), "v")
}
