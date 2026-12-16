package hive

import (
	"fmt"

	"github.com/BuddhiLW/bonzai"
	"github.com/fatih/color"
	"github.com/hive-agi/hive-mcp-cli/internal/skill"
)

// guideCmd installs the skills this binary carries: the setup guides (how to
// stand a harness up) plus the seed pack (how to work in one once it is up).
//
// Exposed over MCP so an assistant that has just been pointed at a bare machine
// can put the procedure in front of itself before doing anything.
var guideCmd = &bonzai.Cmd{
	Name:  "guide",
	Alias: "guides",
	Short: "install the setup and operating skills",

	Mcp: &bonzai.McpMeta{
		Desc: "Install or print the skills compiled into this binary: the setup guides (how to set up the hive-mcp harness, FOSS or licensed, and how to use the store) and hive's seed pack (its operating knowledge, the same skills hive-mcp ships in resources/hive-mcp/skills). Embedded, so this works with no network, no token and no hive-mcp installed. Use install=true to write them under every user-level skills directory an agent client reads: ~/.claude/skills and the cross-client ~/.agents/skills. A skill the user edited is never overwritten unless force=true.",
		Params: []bonzai.McpParam{
			{Name: "name", Desc: "One skill name. Omit for all of them.", Type: "string"},
			{Name: "install", Desc: "Write the skills to disk instead of printing them", Type: "boolean"},
			{Name: "force", Desc: "With install: overwrite skills that diverged from what hive installed", Type: "boolean"},
		},
	},

	Long: `Install the skills that teach an agent how to set hive up and how to work in it.

  hive guide                        list what is embedded
  hive guide --install              write them to every skills directory your agents read
  hive guide --install --force      ... and overwrite skills that diverged
  hive guide hive-mcp-setup         print one
  hive guide hive-getting-started   print one of the seed pack

Two groups ship inside the binary (run 'hive guide' for the current list):

  setup guides   how to stand a harness up, and how the store works.
  seed pack      hive's operating knowledge, starting with hive-getting-started.
                 The same skills are the source in hive-mcp
                 (resources/hive-mcp/skills), where 'memory seed' imports them
                 into hive's memory and the ling primer reads them.

They are compiled in so a first run on a bare machine leaves the whole
procedure behind before anything else exists.

--install writes each skill to BOTH user-level roots:

  ~/.claude/skills      Claude Code
  ~/.agents/skills      the cross-client path: Codex ($HOME/.agents/skills),
                        Gemini CLI (alias of ~/.gemini/skills), Cursor and
                        other Agent Skills clients

It never overwrites a skill it did not write. Each root keeps a
.hive-skills.json manifest with the sha256 of every file hive installed; a
file that no longer matches it (you edited it, or another tool installed a
skill of the same name) is skipped and reported diverged. --force overwrites.

After installing, start your agent and say what you want:

  "help me set up the hive-mcp harness locally, I have a key"
  "help me set up a FOSS build of the hive-mcp harness"

Environment:
  HIVE_SKILLS_DIR          where Claude Code's copy goes (default ~/.claude/skills)
  HIVE_AGENTS_SKILLS_DIR   the cross-client root (default ~/.agents/skills)`,

	Do: func(x *bonzai.Cmd, args ...string) error {
		install, _, rest := skillFlags(args)
		opts := skill.InstallOpts{Force: forceFlag(args)}

		guides, err := skill.Guides()
		if err != nil {
			return err
		}
		pack, err := skill.SeedPack()
		if err != nil {
			return err
		}

		if len(rest) > 0 {
			picked, err := pickSkills(rest, guides, pack)
			if err != nil {
				return err
			}
			if !install {
				for i, g := range picked {
					if i > 0 {
						fmt.Println()
					}
					fmt.Print(g.Body)
				}
				return nil
			}
			_, err = installSkills(picked, opts)
			return err
		}

		if !install {
			fmt.Println(color.New(color.Bold).Sprint("setup guides"))
			for _, g := range guides {
				fmt.Printf("  %-22s %s\n", color.New(color.Bold).Sprint(g.Name), skill.GuideSummary(g))
			}
			fmt.Println()
			fmt.Println(color.New(color.Bold).Sprint("seed pack (hive's operating knowledge)"))
			for _, s := range pack {
				fmt.Printf("  %-22s %s\n", color.New(color.Bold).Sprint(s.Name), skill.GuideSummary(s))
			}
			fmt.Printf("\n%d setup guide(s), %d seed-pack skill(s).\n", len(guides), len(pack))
			printRoots()
			return nil
		}

		_, err = installSkills(append(append([]skill.Skill{}, guides...), pack...), opts)
		return err
	},
}

// pickSkills resolves NAME positional args against the guides and the seed
// pack, in that order, so one name can print either group.
func pickSkills(names []string, groups ...[]skill.Skill) ([]skill.Skill, error) {
	out := make([]skill.Skill, 0, len(names))
	for _, name := range names {
		var found bool
		for _, group := range groups {
			for _, s := range group {
				if s.Name == name {
					out = append(out, s)
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			var all []string
			for _, group := range groups {
				for _, s := range group {
					all = append(all, s.Name)
				}
			}
			return nil, fmt.Errorf("no skill named %q; have %v", name, all)
		}
	}
	return out, nil
}

// printRoots says where --install writes, so a person sees both destinations
// before anything lands on disk.
func printRoots() {
	fmt.Println("\n`hive guide --install` writes each skill to:")
	for _, r := range skill.Roots() {
		fmt.Printf("  %-22s (%s)\n", r.Path, r.Name)
	}
}
