// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

package version

import (
	"strings"
	"testing"
)

func TestResolve(t *testing.T) {
	long := "v" + strings.Repeat("9", maxLen) // one rune over bonzai's limit
	cases := []struct {
		name, stamped, module, want string
	}{
		{"the release stamp wins", "v0.6.0", "v0.5.1-0.20261216-bdd1c07", "v0.6.0"},
		{"go install @tag records the module version", "", "v0.5.0", "v0.5.0"},
		{"a checkout build reports its pseudo-version", "", "v0.5.1-0.20261216214751-bdd1c07a612e+dirty", "v0.5.1-0.20261216214751-bdd1c07a612e+dirty"},
		{"a devel build with no stamp is dev", "", "(devel)", Dev},
		{"nothing at all is dev", "", "", Dev},
		{"a stamp bonzai would refuse falls back", long, "v0.5.0", "v0.5.0"},
		{"a module version bonzai would refuse is dev", "", long, Dev},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Resolve(c.stamped, c.module); got != c.want {
				t.Fatalf("Resolve(%q, %q) = %q, want %q", c.stamped, c.module, got, c.want)
			}
		})
	}
}

func TestStringFitsBonzai(t *testing.T) {
	if n := len(String()); n == 0 || n > maxLen {
		t.Fatalf("String() = %q (%d bytes); want 1..%d", String(), n, maxLen)
	}
}
