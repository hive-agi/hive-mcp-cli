package doctor

import (
	"strings"
	"testing"
	"time"
)

func TestCLIUpdateRow(t *testing.T) {
	cases := []struct {
		name, cur, latest string
		known             bool
		status            Status
		msg, fix          string
	}{
		{"behind", "v0.5.0", "v0.6.0", true, StatusWarning, "v0.5.0 (latest v0.6.0)", "hive update --self"},
		{"current", "v0.6.0", "v0.6.0", true, StatusOK, "v0.6.0 (latest v0.6.0)", ""},
		{"unknown", "v0.6.0", "", false, StatusWarning, "latest unknown", ""},
		{"dev", "dev", "v0.6.0", true, StatusOK, "development build", ""},
		{"pseudo", "v0.5.1-0.20261216120000-abcdef123456", "v0.6.0", true, StatusOK, "development build", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := cliUpdateRow(c.cur, c.latest, c.known)
			if r.Name != "hive CLI" || r.Status != c.status || !strings.Contains(r.Message, c.msg) {
				t.Errorf("got %+v", r)
			}
			if c.fix != "" && r.FixHint != c.fix {
				t.Errorf("fix %q, want %q", r.FixHint, c.fix)
			}
		})
	}
}

func TestCheckoutUpdateRow(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	fetched := now.Add(-3 * time.Hour)
	base := CheckoutBehind{Name: "bb-mcp", Dir: "/b", Present: true, Upstream: "origin/main", FetchedAt: fetched}

	r := base
	r.Behind = 4
	if got := checkoutUpdateRow(r, now); got.Status != StatusWarning || got.Message != "4 commit(s) behind origin/main (fetched 3h ago)" || got.FixHint != "hive update" {
		t.Errorf("behind: %+v", got)
	}
	r.Behind = 0
	if got := checkoutUpdateRow(r, now); got.Status != StatusOK || !strings.Contains(got.Message, "up to date") {
		t.Errorf("current: %+v", got)
	}
	r = base
	r.Behind, r.FetchedAt = 0, time.Time{}
	if got := checkoutUpdateRow(r, now); got.Status != StatusWarning || !strings.Contains(got.Message, "unknown: never fetched") {
		t.Errorf("never fetched is unknown, not up to date: %+v", got)
	}
	r = base
	r.Upstream, r.Behind = "", -1
	if got := checkoutUpdateRow(r, now); !strings.Contains(got.Message, "unknown") {
		t.Errorf("no upstream: %+v", got)
	}
	if got := checkoutUpdateRow(CheckoutBehind{Name: "hive-mcp", Dir: "/h"}, now); got.FixHint != "hive setup" {
		t.Errorf("missing: %+v", got)
	}
	r = base
	r.Name, r.Behind = "hive-mcp", 2
	if got := checkoutUpdateRow(r, now); got.FixHint != "hive update --all" {
		t.Errorf("hive-mcp is moved by --all: %+v", got)
	}
}
