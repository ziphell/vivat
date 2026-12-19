package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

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

func cmdSkill(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat skill print|install [--agent claude|codex|cursor|craft|all] [--json]")
		return ExitUsage
	}
	switch args[0] {
	case "print", "show":
		_, asJSON := splitJSON(args[1:])
		md := skill.Markdown()
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-skill@1", map[string]any{"name": "vivat", "version": version.Version, "markdown": md})
			return ExitOK
		}
		fmt.Fprint(e.out, md)
		return ExitOK
	case "install":
		fs := newFlagSet("skill install")
		agent := fs.String("agent", "all", "target agent: claude|codex|cursor|craft|all")
		asJSON := fs.Bool("json", false, "JSON output")
		if err := fs.Parse(args[1:]); err != nil {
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
			if err := os.WriteFile(path, []byte(skill.Markdown()), 0o644); err != nil {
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
		fmt.Fprintf(e.err, "unknown skill subcommand %q\n", args[0])
		return ExitUsage
	}
}
