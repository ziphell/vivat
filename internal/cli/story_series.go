package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/story"
)

const storySeriesUsage = `usage: vivat story series create <dir|series.xml> [--name <name>] [--force] [--json]
       vivat story series show <dir|series.xml> [--json]
       vivat story series apply <dir|series.xml> --ops <json|@file> [--expected-revision N] [--dry-run] [--json]
       vivat story series check <dir|series.xml> [--json]
       vivat story series outline <dir|series.xml> [--json]
       vivat story series grep <dir|series.xml> <pattern> [--scene <id>] [--what kind] [--case-sensitive] [--limit N] [--json]

series.xml (series-source@1) is an ordered list of episodes that share continuity
(ops: set_meta name; add_episode path [id] [title] [after|index]; update_episode
episode path/title; move_episode episode after|index; remove_episode episode).
An episode listed in a series.xml (beside it or in a parent directory) inherits
the ending ledgers of the earlier episodes when loaded with story pov / check:
knowledge, last state, relations, memories and what the audience was told
(matched by character / fact id — re-declare the facts an episode uses).
story series check checks every episode in order with that carry; series outline gives
one line per episode (counts, seconds, missing flag); series grep <pattern> searches
every episode and tags matches with their episode id.
story series outline gives one line per episode (counts + estimated seconds);
story series grep searches every episode and tags each match with its episode.`

func cmdStorySeries(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, storySeriesUsage)
		return ExitUsage
	}
	switch args[0] {
	case "create", "new", "init":
		return storySeriesCreate(e, args[1:])
	case "show", "state", "ls":
		return storySeriesShow(e, args[1:])
	case "apply":
		return storySeriesApply(e, args[1:])
	case "check", "validate":
		return storySeriesCheck(e, args[1:])
	case "outline", "ls-outline":
		return storySeriesOutline(e, args[1:])
	case "grep", "search":
		return storySeriesGrep(e, args[1:])
	case "-h", "--help", "help":
		fmt.Fprintln(e.out, storySeriesUsage)
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown story series subcommand %q\n%s\n", args[0], storySeriesUsage)
		return ExitUsage
	}
}

func storySeriesDefaultName(file string) string {
	base := filepath.Base(file)
	if strings.EqualFold(base, story.DefaultSeriesFile) {
		dir := filepath.Base(filepath.Dir(file))
		if dir != "" && dir != "." && dir != string(filepath.Separator) {
			return dir
		}
	}
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func storySeriesCreate(e *env, args []string) int {
	fs := newFlagSet("story series create")
	name := fs.String("name", "", "series name (default: directory/file name)")
	force := fs.Bool("force", false, "overwrite an existing series.xml")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, storySeriesUsage)
		return ExitUsage
	}
	file, rerr := story.ResolveSeriesCreatePath(rest[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitUsage
	}
	if _, serr := os.Stat(file); serr == nil && !*force {
		msg := fmt.Sprintf("%s already exists (use --force to overwrite)", file)
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-series-create@1", map[string]any{"ok": false, "error": msg, "path": file})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	seriesName := strings.TrimSpace(*name)
	if seriesName == "" {
		seriesName = storySeriesDefaultName(file)
	}
	s := story.NewSeries(seriesName)
	if err := story.SaveSeriesFile(file, s); err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-series-create@1", map[string]any{"ok": false, "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-series-create@1", map[string]any{
			"ok": true, "path": file, "name": s.Name, "revision": s.Revision,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "created series %s (%s)\n", file, s.Name)
	fmt.Fprintf(e.out, "next: vivat story series apply %s --ops '[{\"op\":\"add_episode\",\"id\":\"ep01\",\"path\":\"ep01\"}]'\n", rest[0])
	return ExitOK
}

func storySeriesShow(e *env, args []string) int {
	fs := newFlagSet("story series show")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, storySeriesUsage)
		return ExitUsage
	}
	file, _, rerr := story.ResolveSeriesSource(rest[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	s, lerr := story.LoadSeriesFile(file)
	if lerr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-series-show@1", map[string]any{"ok": false, "error": lerr.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, lerr)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-series-show@1", map[string]any{"ok": true, "path": file, "series": s})
		return ExitOK
	}
	fmt.Fprintf(e.out, "%s revision %d · %d episode(s)\n", s.Name, s.Revision, len(s.Episodes))
	for _, ep := range s.Episodes {
		line := fmt.Sprintf("  %s  %s", ep.ID, ep.Path)
		if ep.Title != "" {
			line += "  (" + ep.Title + ")"
		}
		fmt.Fprintln(e.out, line)
	}
	return ExitOK
}

func storySeriesApply(e *env, args []string) int {
	fs := newFlagSet("story series apply")
	opsFlag := fs.String("ops", "", "operations as JSON: an array, {\"ops\":[...]}, a single op object, or @file")
	expected := fs.Int("expected-revision", -1, "abort unless the file is at this revision")
	dryRun := fs.Bool("dry-run", false, "apply in memory without writing the file")
	asJSON := fs.Bool("json", false, "JSON output")
	const applyUsage = "usage: vivat story series apply <dir|series.xml> --ops <json|@file> [--expected-revision N] [--dry-run] [--json]"
	if hasHelpFlag(args) {
		return emitStoryApplyHelp(e, fs, "series", applyUsage, args)
	}
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 || strings.TrimSpace(*opsFlag) == "" {
		fmt.Fprintln(e.err, applyUsage)
		return ExitUsage
	}
	file, _, rerr := story.ResolveSeriesSource(rest[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	s, lerr := story.LoadSeriesFile(file)
	if lerr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-series-apply@1", map[string]any{"ok": false, "error": lerr.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, lerr)
		}
		return ExitError
	}
	if *expected >= 0 && s.Revision != *expected {
		msg := fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, s.Revision, *expected)
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-series-apply@1", map[string]any{
				"ok": false, "error": msg, "revision": s.Revision, "expectedRevision": *expected, "path": file,
			})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	ops, perr := parseStoryOps(*opsFlag)
	if perr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-series-apply@1", map[string]any{"ok": false, "error": perr.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, perr)
		}
		return ExitUsage
	}
	next, notes, aerr := story.ApplySeries(s, ops)
	if aerr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-series-apply@1", map[string]any{"ok": false, "error": aerr.Error(), "revision": s.Revision, "path": file})
		} else {
			fmt.Fprintln(e.err, "apply failed:", aerr)
		}
		return ExitError
	}
	written := false
	if !*dryRun {
		if serr := story.SaveSeriesFile(file, next); serr != nil {
			fmt.Fprintln(e.err, serr)
			return ExitError
		}
		written = true
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-series-apply@1", map[string]any{
			"ok": true, "path": file, "applied": len(ops), "notes": notes,
			"previousRevision": s.Revision, "revision": next.Revision, "dryRun": *dryRun, "written": written,
		})
		return ExitOK
	}
	mode := "applied"
	if *dryRun {
		mode = "dry-run"
	}
	fmt.Fprintf(e.out, "%s %d op(s): revision %d → %d\n", mode, len(ops), s.Revision, next.Revision)
	for _, n := range notes {
		fmt.Fprintf(e.out, "  %s\n", n)
	}
	return ExitOK
}

func storySeriesCheck(e *env, args []string) int {
	fs := newFlagSet("story series check")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, storySeriesUsage)
		return ExitUsage
	}
	report := story.CheckSeriesFile(rest[0])
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-series-check@1", map[string]any{
			"ok": report.OK, "path": report.Path, "name": report.Name, "revision": report.Revision,
			"episodes": report.Episodes, "totalSeconds": report.TotalSeconds,
			"errors": report.Errors, "warnings": report.Warnings, "issues": report.Issues,
		})
		if !report.OK {
			return ExitError
		}
		return ExitOK
	}
	status := "OK"
	if !report.OK {
		status = "FAIL"
	}
	fmt.Fprintf(e.out, "%s %s · %s rev %d · %d episode(s) · ~%.1fs · %d error(s), %d warning(s)\n",
		status, report.Path, report.Name, report.Revision, len(report.Episodes), report.TotalSeconds, report.Errors, report.Warnings)
	for _, ep := range report.Episodes {
		epStatus := "OK"
		if !ep.OK {
			epStatus = "FAIL"
		}
		line := fmt.Sprintf("  %s %s  %s · %d scenes · %d beats · ~%.1fs", epStatus, ep.ID, ep.Path, ep.Scenes, ep.Beats, ep.Seconds)
		if ep.Errors > 0 || ep.Warnings > 0 {
			line += fmt.Sprintf(" · %d error(s), %d warning(s)", ep.Errors, ep.Warnings)
		}
		fmt.Fprintln(e.out, line)
	}
	for _, issue := range report.Issues {
		who := issue.Episode
		if who == "" {
			who = "-"
		}
		fmt.Fprintf(e.out, "  [%s] %s %s: %s\n", who, issue.Severity, issue.Code, issue.Message)
	}
	if !report.OK {
		return ExitError
	}
	return ExitOK
}

func storySeriesOutline(e *env, args []string) int {
	fs := newFlagSet("story series outline")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story series outline <dir|series.xml> [--json]")
		return ExitUsage
	}
	res, oerr := story.SeriesOutlineFile(rest[0])
	if oerr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-series-outline@1", map[string]any{"ok": false, "error": oerr.Error()})
		} else {
			fmt.Fprintln(e.err, oerr)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-series-outline@1", map[string]any{"ok": true, "path": res.Path, "outline": res})
		return ExitOK
	}
	fmt.Fprintf(e.out, "%s (%s, rev %d) · %d episode(s) · %d scenes · %d beats · %d blocks · ~%.1fs\n",
		res.Path, res.Name, res.Revision, len(res.Episodes), res.TotalScenes, res.TotalBeats, res.TotalBlocks, res.TotalSeconds)
	for _, ep := range res.Episodes {
		label := ep.ID
		if ep.Title != "" {
			label += " " + ep.Title
		} else if ep.Name != "" {
			label += " " + ep.Name
		}
		if !ep.Exists {
			fmt.Fprintf(e.out, "  %d  %s  %s  · MISSING: %s\n", ep.Index, label, ep.Path, ep.Error)
			continue
		}
		fmt.Fprintf(e.out, "  %d  %s  %s  · %d scenes / %d beats / %d blocks · %d characters · %d facts · ~%.1fs\n",
			ep.Index, label, ep.Path, ep.Scenes, ep.Beats, ep.Blocks, ep.Characters, ep.Facts, ep.Seconds)
	}
	return ExitOK
}

func storySeriesGrep(e *env, args []string) int {
	fs := newFlagSet("story series grep")
	scene := fs.String("scene", "", "limit to one scene id (episodes without it are skipped)")
	what := fs.String("what", "", "limit to one kind: scene|beat|block|character|fact|flag|memory|state|relation|arc")
	caseSensitive := fs.Bool("case-sensitive", false, "case-sensitive match")
	limit := fs.Int("limit", 50, "maximum matches to return (max 500)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 2 {
		fmt.Fprintln(e.err, "usage: vivat story series grep <dir|series.xml> <pattern> [--scene <id>] [--what kind] [--case-sensitive] [--limit N] [--json]")
		return ExitUsage
	}
	file, _, rerr := story.ResolveSeriesSource(rest[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	series, lerr := story.LoadSeriesFile(file)
	if lerr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-series-grep@1", map[string]any{"ok": false, "error": lerr.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, lerr)
		}
		return ExitError
	}
	res, gerr := story.SeriesGrep(series, file, story.GrepOptions{Pattern: rest[1], Scene: *scene, What: *what, CaseSensitive: *caseSensitive, Limit: *limit})
	if gerr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-series-grep@1", map[string]any{"ok": false, "error": gerr.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, gerr)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-series-grep@1", map[string]any{"ok": true, "path": file, "result": res})
		return ExitOK
	}
	for _, m := range res.Matches {
		loc := m.Scene
		if m.Beat != "" {
			loc += "/" + m.Beat
		}
		if m.Block != "" {
			loc += "/" + m.Block
		}
		if loc == "" {
			loc = "-"
		}
		field := m.Kind
		if m.Field != "" {
			field += "." + m.Field
		}
		fmt.Fprintf(e.out, "%-8s %-14s %-20s %s\n", m.Episode, field, loc, m.Snippet)
	}
	if res.Total == 0 {
		fmt.Fprintf(e.out, "no match for %q\n", res.Pattern)
		return ExitOK
	}
	if res.Truncated {
		fmt.Fprintf(e.out, "%d of %d matches shown (use --limit, --scene or --what to narrow)\n", res.Returned, res.Total)
	} else {
		fmt.Fprintf(e.out, "%d match(es)\n", res.Total)
	}
	return ExitOK
}
