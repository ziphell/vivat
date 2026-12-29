package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/skill"
	"github.com/vivat-ai/vivat/internal/version"
)

func skillDestination(agent, home string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(agent)) {
	case "claude", "claude-code":
		return filepath.Join(home, ".claude", "skills", "vivat", "SKILL.md"), true
	case "codex":
		return filepath.Join(home, ".codex", "skills", "vivat", "SKILL.md"), true
	case "cursor":
		return filepath.Join(home, ".cursor", "skills", "vivat", "SKILL.md"), true
	case "craft", "craft-agent":
		return filepath.Join(home, ".craft-agent", "skills", "vivat", "SKILL.md"), true
	default:
		return "", false
	}
}

const skillUsage = `usage: vivat skill print|install|list|ls|show [name]|new <name> [--description ...] [--json]

  print            print the agent-facing vivat SKILL.md
  list | ls        list catalog skills ($VIVAT_HOME/skills + bundled)
  show <name>      show one catalog skill (e.g. story-writing)
  new <name>       scaffold a user skill
  install          install the vivat skill for an agent (--agent claude|codex|cursor|craft|all)

Use «vivat skill show story-writing» for story ops workflows; «vivat story schema --json»
lists every story op with its fields.`

func cmdSkill(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, skillUsage)
		return ExitUsage
	}
	switch args[0] {
	case "-h", "--help", "-help", "help":
		fmt.Fprintln(e.out, skillUsage)
		return ExitOK
	case "print":
		_, asJSON := splitJSON(args[1:])
		md := skill.MarkdownFor(config.Home())
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-skill@1", map[string]any{"name": "vivat", "version": version.Version, "markdown": md})
			return ExitOK
		}
		fmt.Fprint(e.out, md)
		return ExitOK
	case "show":
		// `skill show <name>` loads a catalog skill; bare `skill show` keeps the
		// historical alias of `skill print` (the agent-facing SKILL.md).
		rest := args[1:]
		asJSON := false
		clean := make([]string, 0, len(rest))
		for _, a := range rest {
			if a == "--json" {
				asJSON = true
				continue
			}
			clean = append(clean, a)
		}
		if len(clean) == 0 {
			md := skill.MarkdownFor(config.Home())
			if asJSON {
				_ = writeJSON(e.out, "vivat.cli-skill@1", map[string]any{"name": "vivat", "version": version.Version, "markdown": md})
				return ExitOK
			}
			fmt.Fprint(e.out, md)
			return ExitOK
		}
		home := config.Home()
		sk, err := skill.Load(home, clean[0])
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-skill-show@1", map[string]any{
				"name": sk.Name, "description": sk.Description, "whenToUse": sk.WhenToUse,
				"source": sk.Source, "path": sk.Path, "markdown": sk.Body,
			})
			return ExitOK
		}
		fmt.Fprintf(e.out, "---\nname: %s\ndescription: %s\n", sk.Name, sk.Description)
		if sk.WhenToUse != "" {
			fmt.Fprintf(e.out, "whenToUse: %s\n", sk.WhenToUse)
		}
		fmt.Fprintf(e.out, "source: %s\n---\n\n%s\n", sk.Source, sk.Body)
		return ExitOK
	case "list", "ls":
		_, asJSON := splitJSON(args[1:])
		home := config.Home()
		list := skill.List(home)
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-skill-list@1", map[string]any{"count": len(list), "skills": list})
			return ExitOK
		}
		for _, s := range list {
			line := fmt.Sprintf("%-22s %-8s", s.Name, s.Source)
			if hint := scopeHint(s.AppliesTo); hint != "" {
				line += " [" + hint + "]"
			}
			if len(s.Requires) > 0 {
				line += " requires=" + strings.Join(s.Requires, ",")
			}
			fmt.Fprintf(e.out, "%s %s\n", line, s.Description)
		}
		return ExitOK
	case "new":
		fs := newFlagSet("skill new")
		description := fs.String("description", "", "one-line description shown in the skill catalog")
		asJSON := fs.Bool("json", false, "JSON output")
		rest, err := parseWithLeadingPositional(fs, args[1:])
		if err != nil || len(rest) != 1 {
			fmt.Fprintln(e.err, "usage: vivat skill new <name> [--description <text>] [--json]")
			return ExitUsage
		}
		path, serr := skill.Scaffold(config.Home(), rest[0], *description)
		if serr != nil {
			fmt.Fprintln(e.err, serr)
			return ExitError
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-skill-new@1", map[string]any{"ok": true, "name": rest[0], "path": path})
			return ExitOK
		}
		fmt.Fprintf(e.out, "created %s\n", path)
		return ExitOK
	case "install":
		fs := newFlagSet("skill install")
		agent := fs.String("agent", "all", "target agent: claude|codex|cursor|craft|all")
		asJSON := fs.Bool("json", false, "JSON output")
		if err := parseFlagSet(fs, args[1:]); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		agents := splitCSVList([]string{*agent})
		if len(agents) == 0 {
			agents = []string{"all"}
		}
		targets := make([]string, 0, 4)
		for _, a := range agents {
			if strings.EqualFold(a, "all") {
				targets = append(targets, "claude", "codex", "cursor", "craft")
				continue
			}
			targets = append(targets, a)
		}
		type installed struct {
			Agent string `json:"agent"`
			Path  string `json:"path"`
		}
		var out []installed
		for _, a := range targets {
			path, ok := skillDestination(a, home)
			if !ok {
				fmt.Fprintf(e.err, "unknown agent %q (claude|codex|cursor|craft|all)\n", a)
				return ExitUsage
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				fmt.Fprintln(e.err, err)
				return ExitError
			}
			if err := os.WriteFile(path, []byte(skill.MarkdownFor(config.Home())), 0o644); err != nil {
				fmt.Fprintln(e.err, err)
				return ExitError
			}
			out = append(out, installed{Agent: a, Path: path})
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-skill-install@1", map[string]any{"installed": out})
			return ExitOK
		}
		for _, item := range out {
			fmt.Fprintf(e.out, "installed vivat skill for %s -> %s\n", item.Agent, item.Path)
		}
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown skill subcommand %q\n%s\n", args[0], skillUsage)
		return ExitUsage
	}
}
