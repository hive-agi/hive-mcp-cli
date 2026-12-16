package hive

import (
	"fmt"
	"runtime"

	"github.com/BuddhiLW/bonzai"
	"github.com/fatih/color"
	"github.com/hive-agi/hive-mcp-cli/internal/detect"
	"github.com/hive-agi/hive-mcp-cli/internal/doctor"
	"github.com/hive-agi/hive-mcp-cli/internal/setup"
	"github.com/hive-agi/hive-mcp-cli/internal/version"
)

// showHelp displays help information for a command
func showHelp(cmd *bonzai.Cmd) error {
	// Header
	fmt.Printf("%s - %s\n", color.CyanString(cmd.Name), cmd.Short)
	if cmd.Vers != "" {
		fmt.Printf("Version: %s\n", cmd.Vers)
	}
	fmt.Println()

	// Usage
	if cmd.Usage != "" {
		fmt.Printf("Usage: %s\n\n", cmd.Usage)
	}

	// Commands
	if len(cmd.Cmds) > 0 {
		fmt.Println("Commands:")
		for _, c := range cmd.Cmds {
			if c.Name != "" && !c.IsHidden() {
				aliasStr := ""
				if c.Alias != "" {
					aliasStr = fmt.Sprintf(" (%s)", c.Alias)
				}
				fmt.Printf("  %s%s - %s\n", color.GreenString(c.Name), aliasStr, c.Short)
			}
		}
		fmt.Println()
	}

	// Long description
	if cmd.Long != "" {
		fmt.Println(cmd.Long)
	}

	return nil
}

// helpCmd displays help for commands
var helpCmd = &bonzai.Cmd{
	Name:  "help",
	Alias: "h|?|-h|--help",
	Short: "display help information",
	Long: `Display help for hive-mcp-cli commands.

Usage:
  hive help           # Show main help
  hive help detect    # Show help for detect command
  hive help setup     # Show help for setup command`,

	Do: func(x *bonzai.Cmd, args ...string) error {
		caller := x.Caller()

		// If args provided, seek to that subcommand
		if len(args) > 0 && caller != nil {
			target, _, _ := caller.SeekInit(args...)
			if target != nil && target != caller {
				return showHelp(target)
			}
		}

		// Show help for caller (parent command)
		if caller != nil && caller != x {
			return showHelp(caller)
		}

		// Fallback: show help for self
		return showHelp(x)
	},
}

// Cmd is the root command for hive-mcp-cli
var Cmd = &bonzai.Cmd{
	Name:  "hive",
	Alias: "hive-mcp",
	Vers:  version.String(), // stamped from the release tag, never by hand
	Short: "automated hive-mcp setup CLI",

	// MCP metadata for AI tool discovery
	Mcp: &bonzai.McpMeta{
		Desc: "Automated setup and management CLI for hive-mcp swarm infrastructure. Provides detection, installation, and health checking capabilities.",
	},

	Long: `hive-mcp-cli automates the installation and verification of hive-mcp.

Commands:
  setup   - Install and configure hive-mcp components
  update  - Fast-forward bb-mcp (--all: hive-mcp too) to the latest release
  start  - Start the hive-mcp backend (the JVM bb-mcp talks to)
  login  - Sign in to your hive account (opens the browser)
  logout  - Sign out and revoke this machine's tokens
  auth    - Who is signed in; print the session token
  addon   - Browse the store, load an addon into the host, scaffold your own
  cloak   - Sealing: hive cloak status | unlock | reveal id=X reason=... | help
  doctor  - Diagnose and fix common issues
  detect  - Detect system prerequisites and installed components
  guide   - Install the setup skills your agents read
  store   - Paste an artifact token by hand (hive store login)
  help    - Display help information

Getting started:
  hive setup                 # the FOSS stack; bb-mcp registers hive with your MCP clients
  hive start                 # boot the backend
  hive update                # later: pull the latest bb-mcp release (--all: hive-mcp too)
  hive login               # subscribers: sign in; paid addons now resolve
  hive addon add hive-carto  # load one into the host, then restart Claude Code

Skills and prompts:
  hive ships its operating knowledge as Agent Skills, the agentskills.io standard
  that Claude Code, Codex, Cursor, Gemini CLI and Copilot all read. hive guide
  --install writes the same set to ~/.claude/skills and ~/.agents/skills.

  hive guide                 # list the embedded guides and the seed-pack skills
  hive guide --install       # write them to ~/.claude/skills and ~/.agents/skills
  hive addon skill <id>      # render a skill for one addon, from the store catalog

  In bb-mcp v1.4.6: the MCP prompts hive-start, hive-catchup and hive-wrap,
  which most MCP clients show as slash commands (bb-mcp pull 75), and Skills
  over MCP (SEP-2640), so a connected client lists the skills with nothing
  installed (bb-mcp pull 76). Skills over MCP is an MCP extension the client
  must support (beta in the SDKs), so not every client lists skills yet.`,

	Cmds: []*bonzai.Cmd{helpCmd, setupCmd, updateCmd, startCmd, loginCmd, logoutCmd, authCmd, addonCmd, cloakCmd, doctorCmd, detectCmd, guideCmd, storeCmd},

	// Show help when called without arguments
	Do: func(x *bonzai.Cmd, args ...string) error {
		return showHelp(x)
	},
}

// detectCmd checks system prerequisites
var detectCmd = &bonzai.Cmd{
	Name:  "detect",
	Alias: "d|check",
	Short: "detect system prerequisites and components",

	// MCP metadata for AI tool discovery
	Mcp: &bonzai.McpMeta{
		Desc: "Detect installed hive-mcp components, prerequisites, and environment configuration. Scans for Java, Clojure, Babashka, Docker, Git, Claude CLI, the optional Emacs/tmux hosts, and checks environment variables.",
	},

	Long: `Detect scans your system for:
  - Platform (Linux/macOS) and package manager
  - Shell configuration files
  - Required tools: Java 21, Clojure CLI, Babashka (runs bb-mcp), Docker, Git, Claude CLI
  - Optional hosts the starter pack degrades without: Emacs, tmux
  - Running services: Emacs daemon, Chroma, Ollama
  - Environment variables: HIVE_MCP_DIR, BB_MCP_DIR, OPENROUTER_API_KEY`,

	Do: func(x *bonzai.Cmd, args ...string) error {
		fmt.Println("Detecting system configuration...")
		fmt.Println()

		result, err := detect.Run()
		if err != nil {
			return fmt.Errorf("detection failed: %w", err)
		}

		// Create colorizer function
		colorize := func(status detect.Status, s string) string {
			switch status {
			case detect.StatusOK:
				return color.GreenString(s)
			case detect.StatusWarning:
				return color.YellowString(s)
			case detect.StatusError, detect.StatusMissing:
				return color.RedString(s)
			default:
				return s
			}
		}

		detect.PrintResult(result, colorize)
		return nil
	},
}

// setupCmd installs and configures components
var setupCmd = &bonzai.Cmd{
	Name:  "setup",
	Alias: "s|install",
	Short: "install and configure hive-mcp components",

	// MCP metadata for AI tool discovery
	Mcp: &bonzai.McpMeta{
		Desc: "Install and configure the batteries-included hive-mcp stack: clone the repo, install prerequisites (including Babashka), resolve the core + starter-pack classpath, start Chroma, configure Ollama, then install bb-mcp, publish it at ~/.local/share/hive-mcp/bb-mcp and run 'bb-mcp setup --client all' to register hive with Claude Code and Codex. Pass --emacs to also sync Doom and start the Emacs daemon.",
		Params: []bonzai.McpParam{
			{Name: "emacs", Desc: "Also sync Doom Emacs packages and start the Emacs daemon", Type: "boolean"},
		},
	},

	Long: `Setup performs the following steps:
  1. Clone hive-mcp (the backend JVM, nREPL on 7910)
  2. Configure shell environment (HIVE_MCP_DIR, BB_MCP_DIR)
  3. Install prerequisites (platform-specific; Babashka is required)
  4. Download Clojure dependencies: core plus starter.deps.edn
  5. Setup Docker volumes and Chroma
  6. Configure Ollama with embedding model
  7. Install bb-mcp and register hive with your MCP clients:
     reuse the checkout published at ~/.local/share/hive-mcp/bb-mcp, else
     clone https://github.com/hive-agi/bb-mcp to ${BB_MCP_DIR:-~/bb-mcp},
     then run '<checkout>/bb-mcp setup --client all' (Claude Code, Codex)

Registration lives only in bb-mcp setup. Already have bb-mcp checked out
somewhere? Run <that checkout>/bb-mcp setup: wherever bb-mcp lives becomes
the reference. Verify with bb-mcp setup --check.

Setup does not boot the backend; 'hive start' does.

With --emacs, two more steps run before registration: sync Emacs packages
and start the Emacs daemon. Without it the Emacs vessel simply stays
dormant until a daemon appears; lings run in tmux.`,

	Do: func(x *bonzai.Cmd, args ...string) error {
		fmt.Println("🐝 hive-mcp setup")
		fmt.Println()

		// Determine platform
		platform := runtime.GOOS

		withEmacs := false
		for _, arg := range args {
			if arg == "--emacs" || arg == "-e" {
				withEmacs = true
			}
		}

		// Build step list
		steps := []setup.Step{
			&setup.CloneStep{},
			&setup.ShellStep{},
			&setup.PrerequisitesStep{Platform: platform},
			&setup.CloneDepsStep{},
			&setup.ChromaStep{},
			&setup.OllamaStep{},
		}
		if withEmacs {
			steps = append(steps, &setup.DoomSyncStep{}, &setup.EmacsDaemonStep{})
		}
		steps = append(steps, &setup.BBMCPStep{})

		// Create runner with progress output
		runner := setup.NewRunner(steps)

		// Run all steps
		if err := runner.RunAll(); err != nil {
			fmt.Println()
			fmt.Printf("Setup failed: %v\n", err)
			fmt.Println("Run 'hive doctor' to diagnose issues.")
			return err
		}

		// Summary
		fmt.Println()
		fmt.Println("Setup complete!")
		fmt.Println()
		fmt.Println("Next:")
		fmt.Println("  1. Open a NEW terminal (it picks up HIVE_MCP_DIR, BB_MCP_DIR and the docker group)")
		fmt.Println("  2. hive start   boots the hive-mcp backend (about a minute)")
		fmt.Println("  3. Run claude (or codex) in any project; it launches hive through bb-mcp.")
		fmt.Println()
		fmt.Println("Subscribers: hive login, then hive addon add <id> for each paid addon.")
		fmt.Println("Something off? hive doctor")
		fmt.Println()

		return nil
	},
}

// doctorCmd diagnoses and fixes issues
var doctorCmd = &bonzai.Cmd{
	Name:  "doctor",
	Alias: "dr|diagnose",
	Short: "diagnose and fix common issues",

	// MCP metadata for AI tool discovery
	Mcp: &bonzai.McpMeta{
		Desc: "Run health checks on hive-mcp installation including version verification, service health, environment validation, and MCP registration status. Use --fix flag to attempt automatic fixes.",
		Params: []bonzai.McpParam{
			{Name: "fix", Desc: "Attempt automatic fixes for fixable issues", Type: "boolean"},
		},
	},

	Long: `Doctor performs health checks:
  - Version verification (minimum requirements)
  - Service health (Chroma, Ollama endpoints)
  - Environment variable validation
  - MCP registration: <ANCHOR>/bb-mcp setup --check, where ANCHOR is
    ~/.local/share/hive-mcp/bb-mcp (fix: bb-mcp setup)
  - Legacy entries that still launch bin/hive-mcp-foss directly
  - Backend launcher present and executable, nREPL reachable on 7910
  - Optional observability stack check

Use --fix to attempt automatic fixes for fixable issues.`,

	Do: func(x *bonzai.Cmd, args ...string) error {
		fmt.Println("Running hive-mcp health checks...")

		// Check for --fix flag
		fix := false
		for _, arg := range args {
			if arg == "--fix" || arg == "-f" {
				fix = true
				break
			}
		}

		// Run all health checks
		result, err := doctor.RunAll()
		if err != nil {
			return fmt.Errorf("health check failed: %w", err)
		}

		// Print results
		doctor.PrintResult(result)

		// Attempt fixes if requested
		if fix {
			fixable := result.FixableChecks()
			if len(fixable) > 0 {
				fmt.Println()
				fmt.Println("Attempting automatic fixes...")
				fixed, failed := doctor.RunFixes(result)
				fmt.Printf("\nFixed %d issue(s), %d failed\n", fixed, failed)

				// Re-run checks to show updated status
				if fixed > 0 {
					fmt.Println("\nRe-running health checks...")
					result, _ = doctor.RunAll()
					doctor.PrintResult(result)
				}
			} else {
				fmt.Println("\nNo fixable issues found.")
			}
		}

		return nil
	},
}
