package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/agent"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/timefmt"
)

func cmdSession(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat session list|show|tree|resume|fork|clone|rm [id] [flags]")
		return ExitUsage
	}
	home := config.Home()
	switch args[0] {
	case "list":
		_, asJSON := splitJSON(args[1:])
		list, err := agent.ListSessions(home)
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-session-list@1", map[string]any{"count": len(list), "sessions": list})
			return ExitOK
		}
		if len(list) == 0 {
			fmt.Fprintln(e.out, "no sessions yet — start one with `vivat agent \"...\"`")
			return ExitOK
		}
		for _, s := range list {
			fmt.Fprintf(e.out, "%s  %s  %3d entries  %s  %s\n", s.ID, timefmt.Short(s.UpdatedAt), s.Entries, s.Model, s.Title)
		}
	case "show":
		rest := args[1:]
		asJSON := false
		filtered := make([]string, 0, len(rest))
		for _, a := range rest {
			if a == "--json" {
				asJSON = true
				continue
			}
			filtered = append(filtered, a)
		}
		if len(filtered) != 1 {
			fmt.Fprintln(e.err, "usage: vivat session show <id> [--json]")
			return ExitUsage
		}
		s, err := agent.LoadSession(home, filtered[0])
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		path := s.ActivePath()
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-session@1", map[string]any{
				"id": s.ID, "path": s.Path, "entries": s.Entries, "activePath": path,
			})
			return ExitOK
		}
		fmt.Fprintf(e.out, "session %s (%d entries, %s)\n", s.ID, len(s.Entries), s.Path)
		for _, en := range path {
			fmt.Fprintln(e.out, formatEntryLine(en))
		}
	case "tree":
		_, asJSON := splitJSON(args[1:])
		rest := args[1:]
		clean := make([]string, 0, len(rest))
		for _, a := range rest {
			if a != "--json" {
				clean = append(clean, a)
			}
		}
		if len(clean) != 1 {
			fmt.Fprintln(e.err, "usage: vivat session tree <id> [--json]")
			return ExitUsage
		}
		s, err := agent.LoadSession(home, clean[0])
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-session-tree@1", map[string]any{"id": s.ID, "entries": s.Entries})
			return ExitOK
		}
		children := map[string][]agent.Entry{}
		roots := make([]agent.Entry, 0)
		byID := map[string]bool{}
		for _, en := range s.Entries {
			byID[en.ID] = true
		}
		for _, en := range s.Entries {
			if en.ParentID == "" || !byID[en.ParentID] {
				roots = append(roots, en)
				continue
			}
			children[en.ParentID] = append(children[en.ParentID], en)
		}
		var walk func(en agent.Entry, depth int)
		walk = func(en agent.Entry, depth int) {
			fmt.Fprintf(e.out, "%s%s\n", strings.Repeat("  ", depth), formatEntryLine(en))
			for _, ch := range children[en.ID] {
				walk(ch, depth+1)
			}
		}
		for _, r := range roots {
			walk(r, 0)
		}
	case "resume":
		if len(args) < 2 {
			fmt.Fprintln(e.err, "usage: vivat session resume <id> [prompt...]")
			return ExitUsage
		}
		rest := append([]string{"--session", args[1]}, args[2:]...)
		return cmdAgent(e, rest)
	case "fork":
		fs := newFlagSet("session fork")
		entry := fs.String("entry", "", "entry id to fork from (default: the active leaf)")
		asJSON := fs.Bool("json", false, "JSON output")
		rest, err := parseWithLeadingPositional(fs, args[1:])
		if err != nil || len(rest) != 1 {
			fmt.Fprintln(e.err, "usage: vivat session fork <id> [--entry <entryId>] [--json]")
			return ExitUsage
		}
		forked, ferr := agent.ForkSession(home, rest[0], *entry)
		if ferr != nil {
			fmt.Fprintln(e.err, ferr)
			return ExitError
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-session-fork@1", map[string]any{"id": forked.ID, "from": rest[0], "path": forked.Path, "entries": len(forked.Entries)})
			return ExitOK
		}
		fmt.Fprintf(e.out, "%s (from %s, %d entries)\n", forked.ID, rest[0], len(forked.Entries))
	case "clone":
		_, asJSON := splitJSON(args[1:])
		rest := args[1:]
		clean := make([]string, 0, len(rest))
		for _, a := range rest {
			if a != "--json" {
				clean = append(clean, a)
			}
		}
		if len(clean) != 1 {
			fmt.Fprintln(e.err, "usage: vivat session clone <id> [--json]")
			return ExitUsage
		}
		cloned, cerr := agent.CloneSession(home, clean[0])
		if cerr != nil {
			fmt.Fprintln(e.err, cerr)
			return ExitError
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-session-clone@1", map[string]any{"id": cloned.ID, "from": clean[0], "path": cloned.Path, "entries": len(cloned.Entries)})
			return ExitOK
		}
		fmt.Fprintf(e.out, "%s (clone of %s, %d entries)\n", cloned.ID, clean[0], len(cloned.Entries))
	case "rm", "remove", "delete":
		_, asJSON := splitJSON(args[1:])
		rest := args[1:]
		clean := make([]string, 0, len(rest))
		for _, a := range rest {
			if a != "--json" {
				clean = append(clean, a)
			}
		}
		if len(clean) != 1 {
			fmt.Fprintln(e.err, "usage: vivat session rm <id>")
			return ExitUsage
		}
		if err := agent.RemoveSession(home, clean[0]); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-session-rm@1", map[string]any{"ok": true, "removed": clean[0]})
			return ExitOK
		}
		fmt.Fprintf(e.out, "removed session %s\n", clean[0])
	default:
		fmt.Fprintf(e.err, "unknown session subcommand %q\n", args[0])
		return ExitUsage
	}
	return ExitOK
}

func formatEntryLine(en agent.Entry) string {
	ts := ""
	if !en.At.IsZero() {
		ts = timefmt.Clock(en.At)
	}
	kind := en.Type
	if en.Type == agent.EntryMessage {
		kind = en.Role
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[%s %s] %s", en.ID, kind, ts)
	switch en.Type {
	case agent.EntryMessage:
		if len(en.ToolCalls) > 0 {
			names := make([]string, 0, len(en.ToolCalls))
			for _, c := range en.ToolCalls {
				names = append(names, c.Name)
			}
			fmt.Fprintf(&b, " tool_calls(%s)", strings.Join(names, ", "))
		}
		if strings.TrimSpace(en.Content) != "" {
			fmt.Fprintf(&b, ": %s", truncateLine(en.Content, 160))
		}
	case agent.EntryToolResult:
		status := "ok"
		if en.IsError {
			status = "error"
		}
		fmt.Fprintf(&b, " %s %s %dms: %s", en.Name, status, en.DurationMs, truncateLine(en.Content, 160))
	case agent.EntrySummary:
		fmt.Fprintf(&b, ": %s", truncateLine(en.Content, 160))
	case agent.EntryInterrupted:
		fmt.Fprintf(&b, ": %s", truncateLine(en.Content, 160))
	case agent.EntryComposition:
		var c agent.Composition
		if json.Unmarshal([]byte(en.Content), &c) == nil && c.Spec != "" {
			fmt.Fprintf(&b, " agent %s · %s/%s · %d tools · policy spend=%s write=%s", c.Spec, c.Provider, c.Model, len(c.Tools), c.Policy.Spend, c.Policy.Write)
			if c.Surface != "" {
				fmt.Fprintf(&b, " · surface %s", c.Surface)
			}
			fmt.Fprintf(&b, " · digest %s", c.Digest)
		} else {
			fmt.Fprintf(&b, ": %s", truncateLine(en.Content, 160))
		}
	}
	if len(en.Usage) > 0 {
		u := pricing.NormalizeUsage(en.Usage)
		src := en.UsageSource
		if src == "" {
			src = "reported"
		}
		fmt.Fprintf(&b, " [tokens %d in / %d out %s]", u.TotalInputTokens(), u.OutputTokens, src)
	}
	return b.String()
}

func truncateLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
