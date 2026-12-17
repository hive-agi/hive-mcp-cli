package hive

import (
	"context"
	"fmt"

	"github.com/BuddhiLW/bonzai"
	"github.com/hive-agi/hive-mcp-cli/internal/selfupdate"
	"github.com/hive-agi/hive-mcp-cli/internal/setup"
	"github.com/hive-agi/hive-mcp-cli/internal/version"
)

// updateCmd fast-forwards the bb-mcp checkout the anchor resolves to (and,
// with --all, the hive-mcp checkout) and lets bb-mcp verify itself.
var updateCmd = &bonzai.Cmd{
	Name:  "update",
	Alias: "up-to-date|upgrade",
	Short: "fast-forward bb-mcp to its latest release",

	Mcp: &bonzai.McpMeta{
		Desc: "Update bb-mcp: resolve the checkout published at ~/.local/share/hive-mcp/bb-mcp, refuse when it has local changes or is not on a tracked branch, git fetch then fast-forward only, then run '<checkout>/bb-mcp setup --check'. --all also updates the hive-mcp checkout at $HIVE_MCP_DIR (default ~/hive-mcp). --dry-run prints the plan.",
		Params: []bonzai.McpParam{
			{Name: "dry-run", Desc: "Print the plan without changing anything", Type: "boolean"},
			{Name: "all", Desc: "Also update the hive-mcp checkout hive setup cloned", Type: "boolean"},
		},
	},

	Long: `Update brings your bb-mcp checkout up to date. MCP clients launch bb-mcp
through the anchor ~/.local/share/hive-mcp/bb-mcp, so updating means
fast-forwarding the checkout the anchor points at:

  1. resolve the checkout through the anchor (else ${BB_MCP_DIR:-~/bb-mcp})
  2. refuse when it has local changes, a detached HEAD, or no tracked branch,
     and say how to proceed; nothing is stashed, rebased or switched for you
  3. git fetch the tracked remote, then git merge --ff-only @{u}
  4. run '<checkout>/bb-mcp setup --check' and show its result

  hive update              # bb-mcp only
  hive update --all        # also the hive-mcp checkout ($HIVE_MCP_DIR, ~/hive-mcp)
  hive update --dry-run    # print the plan, change nothing

Restart your MCP clients afterwards so they launch the new bb-mcp; after
--all, restart the backend too (hive start).

The hive binary itself:

  hive update --self                   # replace this binary with the latest release
  hive update --self --dry-run         # print the plan, change nothing
  hive update --self --version v0.6.0  # a specific release
  hive update --self --force           # also when not behind, or a dev build

--self runs the release's own install.sh, after checking its sha256 against
the release's SHA256SUMS and against https://hive-mcp.com/install.sh.sha256,
with --binaries-only --require-signature into a directory next to this
binary. The installer verifies every binary (sha256, the Ed25519 signature,
and build provenance when gh is logged in); only then is the new binary
renamed over this one. Anything that does not verify changes nothing and
prints the install.sh command to run by hand.

After a command, hive prints one line on stderr when a newer release exists
(checked at most once a day, cached in ~/.cache/hive/latest.json). It stays
quiet when stderr is not a terminal, when CI is set, under MCP, and when
HIVE_NO_UPDATE_CHECK=1.`,

	Do: func(x *bonzai.Cmd, args ...string) error {
		var opts setup.UpdateOptions
		var self selfupdate.Request
		doSelf := false
		for i := 0; i < len(args); i++ {
			switch a := args[i]; a {
			case "--dry-run", "-n":
				opts.DryRun = true
			case "--all", "-a":
				opts.All = true
			case "--self", "-s":
				doSelf = true
			case "--force":
				self.Force = true
			case "--version":
				if i+1 >= len(args) {
					return fmt.Errorf("--version needs a release, e.g. --version v0.6.0")
				}
				i++
				self.Version = args[i]
			default:
				return fmt.Errorf("unknown argument %q (try: hive help update)", a)
			}
		}
		if doSelf {
			if opts.All {
				return fmt.Errorf("--self replaces the hive binary only; run hive update --all separately")
			}
			self.Current = version.String()
			self.DryRun = opts.DryRun
			fmt.Println("hive update --self")
			return selfupdate.NewUpdater().Run(context.Background(), self)
		}
		if self.Force || self.Version != "" {
			return fmt.Errorf("--force and --version go with --self")
		}
		fmt.Println("hive update")
		if err := setup.RunUpdate(setup.DefaultUpdateSys(), opts); err != nil {
			fmt.Println()
			fmt.Println("Update incomplete; see the lines above for how to proceed.")
			return err
		}
		if !opts.DryRun {
			fmt.Println()
			fmt.Println("Up to date. Restart your MCP clients to pick up the new bb-mcp.")
		}
		return nil
	},
}
