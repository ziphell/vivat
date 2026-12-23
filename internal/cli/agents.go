package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/agentspec"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/surface"
)

const agentsUsage = `usage: vivat agents ls [--json]
       vivat agents show <id> [--json]
       vivat agents new <id> [--from <id>] [--json]
       vivat agents explain [<id|file.json>] [--json]
       vivat agents rm <id> [--json]

Agent definitions live in $VIVAT_HOME/agents/<id>.json (built in: default,
editor, analyst). A definition composes tools, skills, instructions, limits
and policy; ` + "`explain`" + ` resolves it against the current config (the global
--surface flag narrows it as the scope ceiling).`

func cmdAgents(e *env, args []string) int {
	if len(args) == 0 {
		return agentsList(e, nil)
	}
	switch args[0] {
	case "ls", "list":
		return agentsList(e, args[1:])
	case "show":
		return agentsShow(e, args[1:])
	case "new", "create", "scaffold":
		return agentsNew(e, args[1:])
	case "explain", "resolve":
		return agentsExplain(e, args[1:])
	case "rm", "remove":
		return agentsRemove(e, args[1:])
	default:
		fmt.Fprintln(e.err, agentsUsage)
		return ExitUsage
	}
}

func agentsList(e *env, args []string) int {
	_, asJSON := splitJSON(args)
	home := config.Home()
	list := agentspec.List(home)
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-agents@1", map[string]any{"count": len(list), "agents": list})
		return ExitOK
	}
	for _, a := range list {
		if a.Error != "" {
			fmt.Fprintf(e.out, "%-16s %-8s error: %s\n", a.ID, a.Source, a.Error)
			continue
		}
		desc := a.Name
		if a.Description != "" {
			if desc != "" {
				desc += " — "
			}
			desc += a.Description
		}
		if a.Extends != "" {
			desc += " (extends " + a.Extends + ")"
		}
		fmt.Fprintf(e.out, "%-16s %-8s %s\n", a.ID, a.Source, firstLine(desc))
	}
	return ExitOK
}

func agentsShow(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat agents show <id> [--json]")
		return ExitUsage
	}
	home := config.Home()
	spec, source, path, digest, err := agentspec.LoadMerged(home, rest[0])
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-agent-show@1", map[string]any{
			"id": spec.ID, "source": source, "path": path, "digest": digest, "spec": spec,
		})
		return ExitOK
	}
	data, _ := json.MarshalIndent(spec, "", "  ")
	fmt.Fprintf(e.out, "# %s (%s, digest %s)\n", spec.ID, source, digest)
	fmt.Fprintln(e.out, string(data))
	return ExitOK
}

func agentsNew(e *env, args []string) int {
	fs := newFlagSet("agents new")
	from := fs.String("from", "", "base agent id to extend (default: default)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil || len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat agents new <id> [--from <id>] [--json]")
		return ExitUsage
	}
	home := config.Home()
	path, serr := agentspec.Scaffold(home, rest[0], *from)
	if serr != nil {
		fmt.Fprintln(e.err, serr)
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-agent-new@1", map[string]any{"ok": true, "id": rest[0], "path": path})
		return ExitOK
	}
	fmt.Fprintf(e.out, "created %s\n", path)
	return ExitOK
}

func agentsRemove(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat agents rm <id> [--json]")
		return ExitUsage
	}
	home := config.Home()
	removed, err := agentspec.Remove(home, rest[0])
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if !removed {
		fmt.Fprintf(e.err, "agent %q has no user definition\n", rest[0])
		return ExitError
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-agent-remove@1", map[string]any{"ok": true, "removed": rest[0]})
		return ExitOK
	}
	fmt.Fprintf(e.out, "removed agent %s\n", rest[0])
	return ExitOK
}

func agentsExplain(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	ref := "default"
	if len(rest) == 1 {
		ref = rest[0]
	} else if len(rest) > 1 {
		fmt.Fprintln(e.err, "usage: vivat agents explain [<id|file.json>] [--json]")
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	home := config.Home()
	opts := agentspec.ResolveOptions{Home: home, Surface: e.surface, Platform: "cli"}
	if opts.Surface == "" {
		opts.Surface = surface.Active()
	}
	res, xerr := agentspec.ExplainSpec(cfg, home, ref, opts)
	if xerr != nil {
		fmt.Fprintln(e.err, xerr)
		return ExitError
	}
	if asJSON {
		payload := map[string]any{
			"spec": res.Spec, "source": res.Source, "path": res.Path, "specDigest": res.SpecDigest,
			"composition": res.Composition, "facts": res.Facts,
			"promptBytes": res.PromptBytes, "toolBytes": res.ToolBytes, "toolCount": res.ToolCount,
		}
		if len(res.Warnings) > 0 {
			payload["warnings"] = res.Warnings
		}
		if len(res.SkillMatches) > 0 {
			payload["skillMatches"] = res.SkillMatches
		}
		_ = writeJSON(e.out, "vivat.cli-agent-explain@1", payload)
		return ExitOK
	}
	comp := res.Composition
	fmt.Fprintf(e.out, "agent: %s (%s, digest %s)\n", comp.Spec, res.Source, comp.Digest)
	if comp.Surface != "" {
		fmt.Fprintf(e.out, "surface: %s (scope ceiling)\n", comp.Surface)
	}
	fmt.Fprintf(e.out, "model: %s/%s\n", comp.Provider, comp.Model)
	fmt.Fprintf(e.out, "policy: spend=%s write=%s\n", comp.Policy.Spend, comp.Policy.Write)
	fmt.Fprintf(e.out, "limits: maxSteps=%d maxCost=%.4g contextBudgetTokens=%d toolTimeoutSec=%d stepTimeoutSec=%d\n",
		comp.Limits.MaxSteps, comp.Limits.MaxCost, comp.Limits.ContextBudgetTokens, comp.Limits.ToolTimeoutSec, comp.Limits.StepTimeoutSec)
	fmt.Fprintf(e.out, "tools (%d, %d bytes schema):\n", res.ToolCount, res.ToolBytes)
	for _, t := range comp.Tools {
		fmt.Fprintf(e.out, "  - %s\n", t)
	}
	if len(comp.Skills) > 0 {
		fmt.Fprintf(e.out, "skills catalog (%d): %s\n", len(comp.Skills), strings.Join(comp.Skills, ", "))
	}
	if len(comp.Preloaded) > 0 {
		fmt.Fprintf(e.out, "preloaded skills: %s\n", strings.Join(comp.Preloaded, ", "))
	}
	if len(res.SkillMatches) > 0 {
		names := make([]string, 0, len(res.SkillMatches))
		for k := range res.SkillMatches {
			names = append(names, k)
		}
		sort.Strings(names)
		fmt.Fprintln(e.out, "model skills matched:")
		for _, n := range names {
			fmt.Fprintf(e.out, "  - %s → %s\n", n, strings.Join(res.SkillMatches[n], ", "))
		}
	}
	fmt.Fprintf(e.out, "prompt: %d bytes\n", res.PromptBytes)
	fmt.Fprintf(e.out, "environment: browser=%v publicUrl=%v(%s) providers=%d models=%d\n",
		res.Facts.Browser, res.Facts.PublicURL.Ready, res.Facts.PublicURL.Reason, res.Facts.Providers, res.Facts.Models)
	for _, w := range res.Warnings {
		fmt.Fprintf(e.out, "warning: %s\n", w)
	}
	return ExitOK
}
