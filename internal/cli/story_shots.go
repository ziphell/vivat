package cli

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/genbg"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/story"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/timefmt"
)

const storyShotsUsage = `usage: vivat story shots create <dir|script.xml> [--name <name>] [--force] [--json]
       vivat story shots show <dir|script.xml> [--block <id>] [--from N] [--limit N] [--json]
       vivat story shots apply <dir|script.xml> --ops <json|@file> [--expected-revision N] [--dry-run] [--json]
       vivat story shots check <dir|script.xml> [--require approved] [--json]
       vivat story shots produce <dir|script.xml> <block> [--capability video|image] [--provider p --model m] [--ref <image>]... [--background] [--dry-run] [--json]
       vivat story shots attach <dir|script.xml> <block> --job <job id> | --asset <ref> [--note <text>] [--expected-revision N] [--json]

shots.xml (shots-source@1) is the shot production ledger beside script.xml: an attached
sidecar keyed by script shot block ids (no ids of its own). It stores decisions only —
selected / approved takes, requirement overrides (prompt, refs, provider, model,
durationSec) and ledger-attached takes (an asset without a job, or a job linked after
the fact) — plus episode style anchors (stylePrompt/styleRefs) and default provider/
model. Requirement, candidate takes (jobs tagged meta shot=<block> & script=<abs
script.xml> & requirement=<fingerprint>, or ledger-attached jobs/assets), staleness and
coverage are derived at read time.

ops: set_meta (name/stylePrompt/styleRefs/provider/model); add_shot block [selected,
approved, prompt, refs, provider, model, durationSec, note]; update_shot block (an
explicit "" / [] / 0 clears); remove_shot block; add_take block asset [note] OR block job
[requirement] [note]; remove_take block asset|job. apply is atomic, revision-CAS and
prints a diff receipt.

establishing a take relationship is flexible:
  - at generation time: shots produce / vivat gen --meta shot=<block> --meta script=<abs
    script.xml> --meta requirement=<fp> (shots show --block prints the exact meta line);
  - after the fact (ordinary gen without meta): vivat story shots attach <dir> <block>
    --job job_… links that job as a take — provenance (assets, provider/model, createdAt)
    comes from the job, the requirement fingerprint is recorded at attach time so later
    script edits mark it stale; --asset <ref> attaches media without a job; both can also
    be written as add_take ops via shots apply; remove_take detaches (asset or job).

to-timeline --refs auto resolves a shot block: shots.xml selected → shot.ref → card.
story check folds the ledger in when shots.xml exists (shot_unproduced, shot_stale,
shot_asset_missing, shot_block_missing, shot_not_shot_block; invalid ledger =
shots_invalid error).

produce runs the generation for one shot from its derived requirement: the prompt is
ShotRequirement.GenPrompt() (block text, entry prompt, intent, camera, scene + cast, style),
image refs are the entry refs + style refs (+ --ref), provider/model/duration come from the
requirement unless overridden, and the job is tagged meta {shot, script, requirement} so it
shows up as a take in shots show once it succeeds. The loop: shots show --block s1 →
shots produce <dir> s1 → shots show (take appears) → shots apply select/approve → to-timeline.`

func cmdStoryShots(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, storyShotsUsage)
		return ExitUsage
	}
	switch args[0] {
	case "create", "new", "init":
		return storyShotsCreate(e, args[1:])
	case "show", "state", "ls":
		return storyShotsShow(e, args[1:])
	case "apply":
		return storyShotsApply(e, args[1:])
	case "check", "validate":
		return storyShotsCheck(e, args[1:])
	case "produce", "gen", "generate":
		return storyShotsProduce(e, args[1:])
	case "attach", "take":
		return storyShotsAttach(e, args[1:])
	case "-h", "--help", "help":
		fmt.Fprintln(e.out, storyShotsUsage)
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown story shots subcommand %q\n%s\n", args[0], storyShotsUsage)
		return ExitUsage
	}
}

func storyShotsCreate(e *env, args []string) int {
	fs := newFlagSet("story shots create")
	name := fs.String("name", "", "ledger name (default: the script name)")
	force := fs.Bool("force", false, "overwrite an existing shots.xml")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story shots create <dir|script.xml> [--name <name>] [--force] [--json]")
		return ExitUsage
	}
	file, _, rerr := story.ResolveSource(rest[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	shotsFile := story.ShotsFileBeside(file)
	if _, serr := os.Stat(shotsFile); serr == nil && !*force {
		msg := fmt.Sprintf("%s already exists (use --force to overwrite)", shotsFile)
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-shots-create@1", map[string]any{"ok": false, "error": msg, "shots": shotsFile})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	docName := strings.TrimSpace(*name)
	if docName == "" {
		if doc, derr := story.LoadFile(file); derr == nil && strings.TrimSpace(doc.Name) != "" {
			docName = doc.Name
		} else {
			docName = storyDefaultName(shotsFile)
		}
	}
	s := story.NewShots(docName)
	if err := story.SaveShotsFile(shotsFile, s); err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-shots-create@1", map[string]any{"ok": false, "error": err.Error(), "shots": shotsFile})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-shots-create@1", map[string]any{
			"ok": true, "path": file, "shots": shotsFile, "name": s.Name, "revision": s.Revision,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "created shots ledger %s (%s)\n", shotsFile, s.Name)
	fmt.Fprintf(e.out, "next: vivat story shots apply %s --ops '[{\"op\":\"set_meta\",\"provider\":\"…\",\"model\":\"…\"}]'\n", rest[0])
	return ExitOK
}

func storyShotsShow(e *env, args []string) int {
	fs := newFlagSet("story shots show")
	block := fs.String("block", "", "show the derived requirement and takes of one shot block")
	from := fs.Int("from", 1, "1-based first shot block to list")
	limit := fs.Int("limit", 0, "maximum shot blocks to list (0 = all)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story shots show <dir|script.xml> [--block <id>] [--from N] [--limit N] [--json]")
		return ExitUsage
	}
	file, _, rerr := story.ResolveSource(rest[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	doc, err := story.LoadFile(file)
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-shots-show@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	shotsFile := story.ShotsFileBeside(file)
	shots, serr := story.LoadShotsFile(shotsFile)
	if serr != nil {
		msg := serr.Error()
		if os.IsNotExist(serr) {
			msg = fmt.Sprintf("no shots ledger at %s (create one: vivat story shots create %s)", shotsFile, rest[0])
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-shots-show@1", map[string]any{"ok": false, "error": msg, "path": file, "shots": shotsFile})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	board := story.BuildShotsBoardForScript(doc, file, shots)
	if b := strings.TrimSpace(*block); b != "" {
		detail, derr := story.BuildShotDetail(doc, shots, board, b)
		if derr != nil {
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-story-shots-show@1", map[string]any{"ok": false, "error": derr.Error(), "path": file, "shots": shotsFile})
			} else {
				fmt.Fprintln(e.err, derr)
			}
			return ExitError
		}
		detail.Meta = detail.Requirement.MetaForFingerprint(detail.State.Fingerprint, file)
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-shots-show@1", map[string]any{"ok": true, "path": file, "shots": shotsFile, "detail": detail})
			return ExitOK
		}
		printShotDetail(e, detail, file)
		return ExitOK
	}
	paged := *from > 1 || *limit > 0
	var window story.ShotsWindow
	if paged {
		board, window = story.WindowShotsBoard(board, *from, *limit)
	}
	if *asJSON {
		payload := map[string]any{"ok": true, "path": file, "shots": shotsFile, "board": board}
		if paged {
			payload["page"] = window
		}
		_ = writeJSON(e.out, "vivat.cli-story-shots-show@1", payload)
		return ExitOK
	}
	c := board.Counts
	fmt.Fprintf(e.out, "shots %s (rev %d) · %d shots · produced %d · selected %d · approved %d · stale %d · unproduced %d · dangling %d\n",
		shotsFile, board.Revision, c.Total, c.Produced, c.Selected, c.Approved, c.Stale, c.Unproduced, c.Dangling)
	for _, st := range board.Shots {
		line := fmt.Sprintf("  %-8s %-10s", st.Block, st.Status)
		if st.Selected != "" {
			line += " selected=" + st.Selected
		}
		line += fmt.Sprintf(" · %d take(s) · fp %s", len(st.Takes), st.Fingerprint)
		if st.Stale {
			line += " · STALE"
		}
		if st.SelectedMissing {
			line += " · selected missing"
		}
		if st.Inflight > 0 {
			line += fmt.Sprintf(" · %d inflight", st.Inflight)
		}
		if st.Failed > 0 {
			line += fmt.Sprintf(" · %d failed", st.Failed)
		}
		if st.Note != "" {
			line += " · " + st.Note
		}
		fmt.Fprintln(e.out, line)
	}
	for _, d := range board.Dangling {
		line := fmt.Sprintf("  (dangling) %-8s %s", d.Block, d.Reason)
		if d.Note != "" {
			line += " · " + d.Note
		}
		fmt.Fprintln(e.out, line)
	}
	if window.Truncated {
		fmt.Fprintf(e.out, "next: --from %d (%d of %d shots shown)\n", window.NextFrom, window.Returned, window.Total)
	}
	if c.Total == 0 && c.Dangling == 0 {
		fmt.Fprintln(e.out, "no shot blocks in the script")
	}
	if c.Total > 0 {
		fmt.Fprintf(e.out, "detail: vivat story shots show %s --block <id>\n", rest[0])
	}
	return ExitOK
}

func printShotDetail(e *env, detail *story.ShotDetail, scriptFile string) {
	st := detail.State
	req := detail.Requirement
	fmt.Fprintf(e.out, "%s  [%s]  fp %s · scene %s\n", st.Block, st.Status, st.Fingerprint, st.Scene)
	if st.Selected != "" {
		line := "  selected: " + st.Selected
		if st.Approved {
			line += " (approved)"
		}
		if st.SelectedMissing {
			line += " (missing)"
		}
		if st.Stale {
			line += " (stale)"
		}
		fmt.Fprintln(e.out, line)
	}
	reqLine := fmt.Sprintf("  requirement: text=%q", req.Text)
	if req.Intent != "" {
		reqLine += fmt.Sprintf(" · intent=%q", req.Intent)
	}
	if req.Framing != "" {
		reqLine += " · framing=" + req.Framing
	}
	if req.Movement != "" {
		reqLine += " · movement=" + req.Movement
	}
	if req.DurationSec > 0 {
		reqLine += fmt.Sprintf(" · durationSec=%g", req.DurationSec)
	}
	fmt.Fprintln(e.out, reqLine)
	ctxLine := fmt.Sprintf("  scene: %s %s %s · POV %s", req.IntExt, req.Location, req.TimeOfDay, req.POV)
	if len(req.Cast) > 0 {
		ctxLine += " · cast " + strings.Join(req.Cast, ",")
	}
	fmt.Fprintln(e.out, ctxLine)
	if req.StylePrompt != "" || len(req.StyleRefs) > 0 {
		style := "  style:"
		if req.StylePrompt != "" {
			style += " prompt=" + req.StylePrompt
		}
		if len(req.StyleRefs) > 0 {
			style += " · refs=" + strings.Join(req.StyleRefs, ",")
		}
		fmt.Fprintln(e.out, style)
	}
	if req.Prompt != "" {
		fmt.Fprintf(e.out, "  prompt: %s\n", req.Prompt)
	}
	if len(req.Refs) > 0 {
		fmt.Fprintf(e.out, "  refs: %s\n", strings.Join(req.Refs, ","))
	}
	fmt.Fprintf(e.out, "  target: provider=%s model=%s\n", req.Provider, req.Model)
	if st.Note != "" {
		fmt.Fprintf(e.out, "  note: %s\n", st.Note)
	}
	if len(st.Takes) > 0 {
		fmt.Fprintf(e.out, "  takes (%d):\n", len(st.Takes))
		for _, t := range st.Takes {
			switch {
			case t.Explicit:
				line := fmt.Sprintf("    (explicit) %s", t.Asset)
				if t.Note != "" {
					line += " · " + t.Note
				}
				if t.Missing {
					line += " · MISSING"
				}
				fmt.Fprintln(e.out, line)
			default:
				createdShown := t.CreatedAt
				if parsed, perr := timefmt.Parse(t.CreatedAt); perr == nil {
					createdShown = timefmt.Full(parsed)
				}
				line := fmt.Sprintf("    %s  %s  %s/%s  assets=%s", t.Job, createdShown, t.Provider, t.Model, strings.Join(t.Assets, ","))
				if t.Requirement != "" {
					line += "  req " + t.Requirement
				}
				if t.Stale {
					line += "  STALE"
				}
				fmt.Fprintln(e.out, line)
			}
		}
	}
	if st.Inflight > 0 || st.Failed > 0 {
		fmt.Fprintf(e.out, "  jobs: %d inflight · %d failed\n", st.Inflight, st.Failed)
	}
	abs := scriptFile
	if a, err := filepath.Abs(scriptFile); err == nil {
		abs = a
	}
	fmt.Fprintf(e.out, "  gen meta: --meta shot=%s --meta script=%s --meta requirement=%s\n", st.Block, abs, st.Fingerprint)
	dir := filepath.Dir(scriptFile)
	fmt.Fprintf(e.out, "  produce: vivat story shots produce %s %s [--capability video|image]\n", dir, st.Block)
	fmt.Fprintf(e.out, "  attach:  vivat story shots attach %s %s --job <job id>   (link an ordinary generation as a take)\n", dir, st.Block)
}

func storyShotsApply(e *env, args []string) int {
	fs := newFlagSet("story shots apply")
	opsFlag := fs.String("ops", "", "operations as JSON: an array, {\"ops\":[...]}, a single op object, or @file")
	expected := fs.Int("expected-revision", -1, "abort unless shots.xml is at this revision")
	dryRun := fs.Bool("dry-run", false, "apply in memory without writing the file")
	asJSON := fs.Bool("json", false, "JSON output")
	const applyUsage = "usage: vivat story shots apply <dir|script.xml> --ops <json|@file> [--expected-revision N] [--dry-run] [--json]"
	if hasHelpFlag(args) {
		return emitStoryApplyHelp(e, fs, "shots", applyUsage, args)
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
	file, _, rerr := story.ResolveSource(rest[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	fail := func(msg string, extra map[string]any) int {
		if *asJSON {
			payload := map[string]any{"ok": false, "error": msg, "path": file}
			for k, v := range extra {
				payload[k] = v
			}
			_ = writeJSON(e.out, "vivat.cli-story-shots-apply@1", payload)
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	shotsFile := story.ShotsFileBeside(file)
	shots, serr := story.LoadShotsFile(shotsFile)
	if serr != nil {
		if os.IsNotExist(serr) {
			return fail(fmt.Sprintf("no shots ledger at %s (create one: vivat story shots create %s)", shotsFile, rest[0]), nil)
		}
		return fail(serr.Error(), map[string]any{"shots": shotsFile})
	}
	doc, derr := story.LoadFile(file)
	if derr != nil {
		return fail(derr.Error(), map[string]any{"shots": shotsFile})
	}
	if *expected >= 0 && shots.Revision != *expected {
		msg := fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", shotsFile, shots.Revision, *expected)
		return fail(msg, map[string]any{"shots": shotsFile, "revision": shots.Revision, "expectedRevision": *expected})
	}
	ops, perr := parseStoryOps(*opsFlag)
	if perr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-shots-apply@1", map[string]any{"ok": false, "error": perr.Error(), "path": file, "shots": shotsFile})
		} else {
			fmt.Fprintln(e.err, perr)
		}
		return ExitUsage
	}
	next, notes, aerr := story.ApplyShots(shots, doc, ops)
	if aerr != nil {
		return fail(aerr.Error(), map[string]any{"shots": shotsFile, "revision": shots.Revision})
	}
	diff := story.DiffLines(story.PrintShotsXML(shots), story.PrintShotsXML(next))
	written := false
	if !*dryRun {
		if werr := story.SaveShotsFile(shotsFile, next); werr != nil {
			fmt.Fprintln(e.err, werr)
			return ExitError
		}
		written = true
	}
	if *asJSON {
		payload := map[string]any{
			"ok": true, "path": file, "shots": shotsFile, "applied": len(ops), "notes": notes,
			"previousRevision": shots.Revision, "revision": next.Revision,
			"dryRun": *dryRun, "written": written, "changed": diff != "",
		}
		if diff != "" {
			payload["diff"] = diff
		}
		_ = writeJSON(e.out, "vivat.cli-story-shots-apply@1", payload)
		return ExitOK
	}
	mode := "applied"
	if *dryRun {
		mode = "dry-run"
	}
	fmt.Fprintf(e.out, "%s %d op(s): revision %d → %d\n", mode, len(ops), shots.Revision, next.Revision)
	for _, n := range notes {
		fmt.Fprintf(e.out, "  %s\n", n)
	}
	if diff != "" {
		fmt.Fprint(e.out, diff)
	}
	if !written {
		fmt.Fprintln(e.out, "(dry-run: file not written)")
	}
	return ExitOK
}

func storyShotsCheck(e *env, args []string) int {
	fs := newFlagSet("story shots check")
	require := fs.String("require", "", "gate: approved (exit 1 while any shot block is not approved)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story shots check <dir|script.xml> [--require approved] [--json]")
		return ExitUsage
	}
	requireMode := strings.ToLower(strings.TrimSpace(*require))
	if requireMode != "" && requireMode != "approved" {
		fmt.Fprintln(e.err, "--require supports only \"approved\"")
		return ExitUsage
	}
	file, _, rerr := story.ResolveSource(rest[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	fail := func(msg string) int {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-shots-check@1", map[string]any{"ok": false, "error": msg, "path": file})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	doc, derr := story.LoadFile(file)
	if derr != nil {
		return fail(derr.Error())
	}
	shotsFile := story.ShotsFileBeside(file)
	shots, serr := story.LoadShotsFile(shotsFile)
	if serr != nil {
		if os.IsNotExist(serr) {
			return fail(fmt.Sprintf("no shots ledger at %s (create one: vivat story shots create %s)", shotsFile, rest[0]))
		}
		return fail(serr.Error())
	}
	board := story.BuildShotsBoardForScript(doc, file, shots)
	issues := story.ShotsIssues(board)
	errs, warns := 0, 0
	for _, is := range issues {
		if is.Severity == "error" {
			errs++
		} else {
			warns++
		}
	}
	unmet := []string{}
	if requireMode == "approved" {
		for _, st := range board.Shots {
			if st.Status != story.ShotStatusApproved {
				unmet = append(unmet, st.Block)
			}
		}
	}
	ok := errs == 0 && len(unmet) == 0
	if *asJSON {
		payload := map[string]any{
			"ok": ok, "path": file, "shots": shotsFile, "revision": board.Revision,
			"counts": board.Counts, "issues": issues, "errors": errs, "warnings": warns,
		}
		if requireMode != "" {
			payload["require"] = requireMode
			payload["unmet"] = unmet
		}
		_ = writeJSON(e.out, "vivat.cli-story-shots-check@1", payload)
		if !ok {
			return ExitError
		}
		return ExitOK
	}
	status := "OK"
	if !ok {
		status = "FAIL"
	}
	c := board.Counts
	fmt.Fprintf(e.out, "%s %s · %d shots · approved %d/%d · selected %d · stale %d · unproduced %d · dangling %d · %d error(s), %d warning(s)\n",
		status, shotsFile, c.Total, c.Approved, c.Total, c.Selected, c.Stale, c.Unproduced, c.Dangling, errs, warns)
	for _, issue := range issues {
		fmt.Fprintf(e.out, "  %s %s: %s\n", issue.Severity, issue.Code, issue.Message)
	}
	if len(unmet) > 0 {
		fmt.Fprintf(e.out, "unapproved shots: %s\n", strings.Join(unmet, ", "))
	}
	if !ok {
		return ExitError
	}
	return ExitOK
}

// storyShotsProduce generates one take for a shot directly from its derived
// requirement (prompt, refs, provider/model, duration) and tags the job with
// the meta that makes it a take of that shot.
func storyShotsProduce(e *env, args []string) int {
	fs := newFlagSet("story shots produce")
	capabilityFlag := fs.String("capability", "video", "generation capability: video | image")
	provider := fs.String("provider", "", "provider (default: the shot requirement's provider, then the model defaults)")
	model := fs.String("model", "", "model id (default: the shot requirement's model, then the model defaults)")
	var extraRefs stringList
	fs.Var(&extraRefs, "ref", "extra image reference: path | URL | asset:<id> (repeatable)")
	dryRun := fs.Bool("dry-run", false, "print the request plan without sending")
	background := fs.Bool("background", false, "return the job id immediately instead of waiting for the result")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 2 {
		fmt.Fprintln(e.err, "usage: vivat story shots produce <dir|script.xml> <block> [--capability video|image] [--provider p --model m] [--ref <image>]... [--background] [--dry-run] [--json]")
		return ExitUsage
	}
	var capability protocol.Capability
	switch strings.ToLower(strings.TrimSpace(*capabilityFlag)) {
	case "video":
		capability = protocol.CapabilityVideo
	case "image":
		capability = protocol.CapabilityImage
	default:
		fmt.Fprintln(e.err, "--capability must be video or image")
		return ExitUsage
	}
	fail := func(msg string) int {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-shots-produce@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	file, _, rerr := story.ResolveSource(rest[0])
	if rerr != nil {
		return fail(rerr.Error())
	}
	doc, derr := story.LoadFile(file)
	if derr != nil {
		return fail(derr.Error())
	}
	shotsFile := story.ShotsFileBeside(file)
	shots, serr := story.LoadShotsFile(shotsFile)
	if serr != nil {
		if os.IsNotExist(serr) {
			return fail(fmt.Sprintf("no shots ledger at %s (create one: vivat story shots create %s)", shotsFile, rest[0]))
		}
		return fail(serr.Error())
	}
	spec, gerr := story.BuildShotGenerationSpec(doc, shots, file, rest[1])
	if gerr != nil {
		return fail(gerr.Error())
	}
	cfg, cerr := config.Load()
	if cerr != nil {
		return fail(cerr.Error())
	}
	providerFlag := strings.TrimSpace(*provider)
	if providerFlag == "" {
		providerFlag = spec.Provider
	}
	modelFlag := strings.TrimSpace(*model)
	if modelFlag == "" {
		modelFlag = spec.Model
	}
	providerID, modelID, terr := surface.ResolveTarget(cfg, capability, providerFlag, modelFlag)
	if terr != nil {
		return fail(terr.Error())
	}
	rawRefs := append(append([]string{}, spec.Refs...), []string(extraRefs)...)
	imageRefs, rerr2 := gen.ResolveMediaRefs(rawRefs, "image")
	if rerr2 != nil {
		return fail(rerr2.Error())
	}
	req := gen.Request{
		Capability: capability, ProviderID: providerID, Model: modelID,
		Prompt: spec.Prompt, Images: imageRefs, Meta: spec.Meta, DryRun: *dryRun,
	}
	if capability == protocol.CapabilityVideo && spec.DurationSec > 0 {
		req.Duration = int(math.Ceil(spec.DurationSec))
	}
	if capability == protocol.CapabilityImage {
		req.ImageCount = 1
	}
	if *dryRun || genbg.InlineMode() {
		return runGenAndPrint(e, cfg, req, *asJSON, "", false)
	}
	protocolID := cfg.Providers[providerID].Protocol
	if protocolID == "" {
		protocolID = providerID
	}
	bgSpec := genbg.Spec{
		Capability: string(capability), Surface: surface.Active(), Protocol: protocolID,
		Provider: providerID, Model: modelID,
		Prompt: spec.Prompt, ImageRefs: gen.AbsRefPaths(rawRefs),
		Duration: req.Duration, Count: req.ImageCount,
		Meta: req.Meta,
	}
	return startGenTask(e, req, bgSpec, *asJSON, "", *background, false)
}

// storyShotsAttach links existing media to a shot directly: a job id (an
// ordinary generation attached after the fact; the current requirement
// fingerprint is recorded so later edits mark it stale) or an asset ref
// (an upload / stock / manual pick). It is a one-op apply (add_take).
func storyShotsAttach(e *env, args []string) int {
	fs := newFlagSet("story shots attach")
	job := fs.String("job", "", "existing job id to attach as a take (an ordinary generation linked after the fact)")
	asset := fs.String("asset", "", "asset ref (asset:<id> or path) to attach as an explicit take")
	note := fs.String("note", "", "note on the take")
	expected := fs.Int("expected-revision", -1, "abort unless shots.xml is at this revision")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 2 {
		fmt.Fprintln(e.err, "usage: vivat story shots attach <dir|script.xml> <block> --job <id> | --asset <ref> [--note <text>] [--expected-revision N] [--json]")
		return ExitUsage
	}
	jobID := strings.TrimSpace(*job)
	assetRef := strings.TrimSpace(*asset)
	if (jobID == "") == (assetRef == "") {
		fmt.Fprintln(e.err, "pass exactly one of --job or --asset")
		return ExitUsage
	}
	file, _, rerr := story.ResolveSource(rest[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	fail := func(msg string, extra map[string]any) int {
		if *asJSON {
			payload := map[string]any{"ok": false, "error": msg, "path": file}
			for k, v := range extra {
				payload[k] = v
			}
			_ = writeJSON(e.out, "vivat.cli-story-shots-attach@1", payload)
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	shotsFile := story.ShotsFileBeside(file)
	shots, serr := story.LoadShotsFile(shotsFile)
	if serr != nil {
		if os.IsNotExist(serr) {
			return fail(fmt.Sprintf("no shots ledger at %s (create one: vivat story shots create %s)", shotsFile, rest[0]), nil)
		}
		return fail(serr.Error(), map[string]any{"shots": shotsFile})
	}
	doc, derr := story.LoadFile(file)
	if derr != nil {
		return fail(derr.Error(), map[string]any{"shots": shotsFile})
	}
	if *expected >= 0 && shots.Revision != *expected {
		msg := fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", shotsFile, shots.Revision, *expected)
		return fail(msg, map[string]any{"shots": shotsFile, "revision": shots.Revision, "expectedRevision": *expected})
	}
	op := story.Op{"op": "add_take", "block": strings.TrimSpace(rest[1])}
	if jobID != "" {
		op["job"] = jobID
	} else {
		op["asset"] = assetRef
	}
	if n := strings.TrimSpace(*note); n != "" {
		op["note"] = n
	}
	next, notes, aerr := story.ApplyShots(shots, doc, []story.Op{op})
	if aerr != nil {
		return fail(aerr.Error(), map[string]any{"shots": shotsFile, "revision": shots.Revision})
	}
	diff := story.DiffLines(story.PrintShotsXML(shots), story.PrintShotsXML(next))
	if werr := story.SaveShotsFile(shotsFile, next); werr != nil {
		fmt.Fprintln(e.err, werr)
		return ExitError
	}
	what, kind := jobID, "job"
	if assetRef != "" {
		what, kind = assetRef, "asset"
	}
	if *asJSON {
		payload := map[string]any{
			"ok": true, "path": file, "shots": shotsFile, "kind": kind, "took": what,
			"applied": 1, "notes": notes, "previousRevision": shots.Revision,
			"revision": next.Revision, "changed": diff != "",
		}
		if diff != "" {
			payload["diff"] = diff
		}
		_ = writeJSON(e.out, "vivat.cli-story-shots-attach@1", payload)
		return ExitOK
	}
	fmt.Fprintf(e.out, "attached %s %s to shot %s: revision %d → %d\n", kind, what, strings.TrimSpace(rest[1]), shots.Revision, next.Revision)
	for _, n := range notes {
		fmt.Fprintf(e.out, "  %s\n", n)
	}
	if diff != "" {
		fmt.Fprint(e.out, diff)
	}
	return ExitOK
}
