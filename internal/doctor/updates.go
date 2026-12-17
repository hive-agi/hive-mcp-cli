package doctor

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hive-agi/hive-mcp-cli/internal/selfupdate"
	"github.com/hive-agi/hive-mcp-cli/internal/setup"
	"github.com/hive-agi/hive-mcp-cli/internal/version"
)

// The Updates category answers "is anything here older than it should be?"
// for the hive binary and the two checkouts `hive update` moves. It never
// fetches: a checkout is compared with what its last fetch brought, and one
// that was never fetched is reported unknown rather than up to date.
//
// Strata:
//   collect  CheckUpdates        the version, the latest release, git counts
//   promote  cliUpdateRow,       pure: observations -> rows
//            checkoutUpdateRow

// CheckoutBehind is what git knows about one checkout without a fetch.
type CheckoutBehind struct {
	Name string
	Dir  string
	// Present is false when Dir is not a git checkout.
	Present bool
	// Upstream is the tracked ref, empty when none.
	Upstream string
	// Behind is the number of commits on @{u} that HEAD lacks; -1 unknown.
	Behind int
	// FetchedAt is when the last fetch happened, zero when it never did.
	FetchedAt time.Time
}

// CheckUpdates collects and folds the Updates rows.
func CheckUpdates() []CheckResult {
	current := version.String()
	var latest string
	var known bool
	if selfupdate.Comparable(current) {
		latest, known = selfupdate.NewChecker().Latest(context.Background())
	}
	sys := setup.DefaultUpdateSys()
	rows := []CheckResult{cliUpdateRow(current, latest, known)}
	bb := setup.ObserveRepo(sys, "bb-mcp", setup.ResolveBBMCPDir(setup.DefaultBBMCPSys()))
	rows = append(rows, checkoutUpdateRow(observeBehind(sys, bb), time.Now()))
	hm := setup.ObserveRepo(sys, "hive-mcp", setup.ResolveHiveMCPDir(sys))
	rows = append(rows, checkoutUpdateRow(observeBehind(sys, hm), time.Now()))
	return rows
}

func observeBehind(sys setup.UpdateSys, st setup.RepoState) CheckoutBehind {
	c := CheckoutBehind{Name: st.Name, Dir: st.Dir, Present: st.Present, Upstream: st.Upstream, Behind: -1}
	if !st.Present {
		return c
	}
	if info, err := sys.Stat(filepath.Join(st.Dir, ".git", "FETCH_HEAD")); err == nil {
		c.FetchedAt = info.ModTime()
	}
	if st.Upstream == "" {
		return c
	}
	out, err := sys.Output("git", "-C", st.Dir, "rev-list", "--count", "HEAD..@{u}")
	if err != nil {
		return c
	}
	if n, err := strconv.Atoi(strings.TrimSpace(out)); err == nil {
		c.Behind = n
	}
	return c
}

// cliUpdateRow is pure: this binary's version and the latest release (when
// known) to one row.
func cliUpdateRow(current, latest string, known bool) CheckResult {
	r := CheckResult{Name: "hive CLI"}
	switch {
	case !selfupdate.Comparable(current):
		r.Status = StatusOK
		r.Message = fmt.Sprintf("%s (a development build; not compared with releases)", current)
	case !known:
		r.Status = StatusWarning
		r.Message = fmt.Sprintf("%s (latest unknown: could not reach github.com)", selfupdate.Tag(current))
		r.FixHint = "check again later; HIVE_NO_UPDATE_CHECK=1 turns the check off"
	case selfupdate.Behind(current, latest):
		r.Status = StatusWarning
		r.Message = fmt.Sprintf("%s (latest %s)", selfupdate.Tag(current), latest)
		r.FixHint = selfupdate.UpdateCommand
	default:
		r.Status = StatusOK
		r.Message = fmt.Sprintf("%s (latest %s)", selfupdate.Tag(current), latest)
	}
	return r
}

// checkoutUpdateRow is pure: one checkout's git observation to one row.
func checkoutUpdateRow(c CheckoutBehind, now time.Time) CheckResult {
	r := CheckResult{Name: c.Name + " checkout"}
	fix := "hive update"
	if c.Name == "hive-mcp" {
		fix = "hive update --all"
	}
	switch {
	case !c.Present:
		r.Status = StatusWarning
		r.Message = fmt.Sprintf("not found at %s", c.Dir)
		r.FixHint = "hive setup"
	case c.Upstream == "":
		r.Status = StatusWarning
		r.Message = "behind unknown: the checked-out branch tracks no remote branch"
		r.Details = c.Dir
		r.FixHint = fmt.Sprintf("git -C %s switch main", c.Dir)
	case c.FetchedAt.IsZero():
		r.Status = StatusWarning
		r.Message = fmt.Sprintf("behind %s unknown: never fetched", c.Upstream)
		r.Details = c.Dir
		r.FixHint = fix
	case c.Behind < 0:
		r.Status = StatusWarning
		r.Message = fmt.Sprintf("behind %s unknown: git could not count", c.Upstream)
		r.Details = c.Dir
	case c.Behind == 0:
		r.Status = StatusOK
		r.Message = fmt.Sprintf("up to date with %s as of the fetch %s", c.Upstream, ago(now, c.FetchedAt))
	default:
		r.Status = StatusWarning
		r.Message = fmt.Sprintf("%d commit(s) behind %s (fetched %s)", c.Behind, c.Upstream, ago(now, c.FetchedAt))
		r.Details = c.Dir
		r.FixHint = fix
	}
	return r
}

// ago renders a coarse age: "3h ago", "2d ago".
func ago(now, then time.Time) string {
	d := now.Sub(then)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}
