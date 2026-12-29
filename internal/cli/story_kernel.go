package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/story"
)

const kernelUsage = `usage: vivat story kernel create <dir|ip.xml> [--name <name>] [--force] [--json]
       vivat story kernel show <dir|ip.xml> [--json]
       vivat story kernel apply <dir|ip.xml> --ops <json|@file> [--expected-revision N] [--dry-run] [--json]
       vivat story kernel check <dir|ip.xml> [--json]

ip-source@1 — the IP kernel (ip.xml): the medium-agnostic canon shared by adaptations.
  characters (sheets) · facts (truth) · events (canon event graph: title/summary/storyTime/
  characters/requires/variant). Adaptations anchor to events: beat.covers on the script side,
  omits/adds at the document level; vivat story check loads the kernel (doc "ip" or sibling
  ip.xml) and flags uncovered canon events, unknown events, missing participants, fact drift.`

// cmdStoryKernel manages ip-source@1 IP kernel documents (the shared canon).
func cmdStoryKernel(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, kernelUsage)
		return ExitUsage
	}
	switch args[0] {
	case "create", "new", "init":
		return kernelCreate(e, args[1:])
	case "show", "state", "ls":
		return kernelShow(e, args[1:])
	case "apply":
		return kernelApply(e, args[1:])
	case "check", "validate":
		return kernelCheck(e, args[1:])
	case "-h", "--help", "help":
		fmt.Fprintln(e.out, kernelUsage)
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown story kernel subcommand %q\n%s\n", args[0], kernelUsage)
		return ExitUsage
	}
}

func kernelDefaultName(file string) string {
	base := filepath.Base(file)
	if strings.EqualFold(base, story.DefaultKernelFile) {
		if dir := filepath.Base(filepath.Dir(file)); dir != "" && dir != "." && dir != string(filepath.Separator) {
			return dir
		}
	}
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func kernelCreate(e *env, args []string) int {
	fs := newFlagSet("story kernel create")
	name := fs.String("name", "", "kernel name (default: directory/file name)")
	force := fs.Bool("force", false, "overwrite an existing kernel")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story kernel create <dir|ip.xml> [--name <name>] [--force] [--json]")
		return ExitUsage
	}
	file, err := story.ResolveKernelCreatePath(rest[0])
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if _, serr := os.Stat(file); serr == nil && !*force {
		msg := fmt.Sprintf("%s already exists (use --force to overwrite)", file)
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-kernel-create@1", map[string]any{"ok": false, "error": msg, "path": file})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	docName := strings.TrimSpace(*name)
	if docName == "" {
		docName = kernelDefaultName(file)
	}
	k := story.NewKernel(docName)
	if err := story.SaveKernelFile(file, k); err != nil {
		msg := err.Error()
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-kernel-create@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-kernel-create@1", map[string]any{
			"ok": true, "path": file, "name": k.Name, "revision": k.Revision,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "created kernel %s (%s)\n", file, k.Name)
	fmt.Fprintf(e.out, "next: vivat story kernel apply %s --ops '[{\"op\":\"add_event\",...}]'\n", rest[0])
	return ExitOK
}

func kernelShow(e *env, args []string) int {
	fs := newFlagSet("story kernel show")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story kernel show <dir|ip.xml> [--json]")
		return ExitUsage
	}
	file, _, rerr := story.ResolveKernelSource(rest[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	k, err := story.LoadKernelFile(file)
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-kernel-show@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-kernel-show@1", map[string]any{
			"ok": true, "path": file, "counts": k.Counts(), "kernel": k,
		})
		return ExitOK
	}
	counts := k.Counts()
	fmt.Fprintf(e.out, "%s revision %d · %d characters · %d facts · %d events (%d variants)\n",
		k.Name, k.Revision, counts.Characters, counts.Facts, counts.Events, counts.Variants)
	for i := range k.Events {
		ev := &k.Events[i]
		line := fmt.Sprintf("  %s", ev.ID)
		if ev.Variant {
			line += " [variant]"
		}
		if ev.Title != "" {
			line += " " + ev.Title
		}
		if ev.StoryTime != "" {
			line += " · " + ev.StoryTime
		}
		if len(ev.Requires) > 0 {
			line += " · requires " + strings.Join(ev.Requires, ",")
		}
		if len(ev.Characters) > 0 {
			line += " · " + strings.Join(ev.Characters, ",")
		}
		fmt.Fprintln(e.out, line)
	}
	return ExitOK
}

func kernelApply(e *env, args []string) int {
	fs := newFlagSet("story kernel apply")
	opsFlag := fs.String("ops", "", "operations as JSON: an array, {\"ops\":[...]}, a single op object, or @file")
	expected := fs.Int("expected-revision", -1, "abort unless the file is at this revision")
	dryRun := fs.Bool("dry-run", false, "apply in memory without writing the file")
	asJSON := fs.Bool("json", false, "JSON output")
	const applyUsage = "usage: vivat story kernel apply <dir|ip.xml> --ops <json|@file> [--expected-revision N] [--dry-run] [--json]"
	if hasHelpFlag(args) {
		return emitStoryApplyHelp(e, fs, "kernel", applyUsage, args)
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
	file, _, rerr := story.ResolveKernelSource(rest[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	k, err := story.LoadKernelFile(file)
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-kernel-apply@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	if *expected >= 0 && k.Revision != *expected {
		msg := fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, k.Revision, *expected)
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-kernel-apply@1", map[string]any{
				"ok": false, "error": msg, "revision": k.Revision, "expectedRevision": *expected, "path": file,
			})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	ops, err := parseStoryOps(*opsFlag)
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-kernel-apply@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitUsage
	}
	next, notes, err := story.ApplyKernel(k, ops)
	if err != nil {
		msg := err.Error()
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-kernel-apply@1", map[string]any{"ok": false, "error": msg, "revision": k.Revision, "path": file})
		} else {
			fmt.Fprintln(e.err, "apply failed:", msg)
		}
		return ExitError
	}
	written := false
	if !*dryRun {
		if err := story.SaveKernelFile(file, next); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		written = true
	}
	created := story.CreatedKernelIDsBetween(k, next)
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-kernel-apply@1", map[string]any{
			"ok": true, "path": file, "applied": len(ops), "notes": notes,
			"previousRevision": k.Revision, "revision": next.Revision,
			"dryRun": *dryRun, "written": written, "createdIds": created,
		})
		return ExitOK
	}
	mode := "applied"
	if *dryRun {
		mode = "dry-run"
	}
	fmt.Fprintf(e.out, "%s %d op(s): revision %d → %d\n", mode, len(ops), k.Revision, next.Revision)
	for _, n := range notes {
		fmt.Fprintf(e.out, "  %s\n", n)
	}
	if created.HasAny() {
		parts := make([]string, 0, 3)
		if len(created.Characters) > 0 {
			parts = append(parts, "characters="+strings.Join(created.Characters, ","))
		}
		if len(created.Facts) > 0 {
			parts = append(parts, "facts="+strings.Join(created.Facts, ","))
		}
		if len(created.Events) > 0 {
			parts = append(parts, "events="+strings.Join(created.Events, ","))
		}
		fmt.Fprintf(e.out, "%s create: %s\n", mode, strings.Join(parts, " "))
	}
	if !written {
		fmt.Fprintln(e.out, "(dry-run: file not written)")
	}
	return ExitOK
}

func kernelCheck(e *env, args []string) int {
	fs := newFlagSet("story kernel check")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story kernel check <dir|ip.xml> [--json]")
		return ExitUsage
	}
	report := story.CheckKernelFile(rest[0])
	errs, warns := report.IssueCounts()
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-kernel-check@1", map[string]any{
			"ok": report.OK, "path": report.Path, "name": report.Name, "revision": report.Revision,
			"characters": report.Characters, "facts": report.Facts, "events": report.Events, "variants": report.Variants,
			"errors": errs, "warnings": warns, "issues": report.Issues,
		})
		if !report.OK {
			return ExitError
		}
		return ExitOK
	}
	if len(report.Issues) == 0 {
		fmt.Fprintf(e.out, "OK %s · %d characters · %d facts · %d events (%d variants)\n",
			report.Path, report.Characters, report.Facts, report.Events, report.Variants)
		return ExitOK
	}
	status := "OK"
	if !report.OK {
		status = "FAIL"
	}
	fmt.Fprintf(e.out, "%s %s · %d error(s), %d warning(s)\n", status, report.Path, errs, warns)
	for _, issue := range report.Issues {
		fmt.Fprintf(e.out, "  %s %s: %s\n", issue.Severity, issue.Code, issue.Message)
	}
	if !report.OK {
		return ExitError
	}
	return ExitOK
}
