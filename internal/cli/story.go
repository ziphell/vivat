package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/story"
	"github.com/vivat-ai/vivat/internal/timeline"
)

const storyUsage = `usage: vivat story create --project <project> [--name N] [--form script|novel|storyboard] [--expression <text>] [--json]
       vivat story create <dir|script.xml> [--name <name>] [--form script|novel|storyboard] [--expression <text>] [--force] [--json]   (local draft outside a project; not synced)
       vivat story show <dir|script.xml> [--full] [--depth scene|beat] [--from N] [--limit N] [--json]
       vivat story apply <dir|script.xml> --ops <json|@file> [--expected-revision N] [--dry-run] [--json]
       vivat story schema [--set script|shots|kernel|series|all] [--op <name>] [--json]
       vivat story check <dir|script.xml> [--runtime-scenes] [--json]
       vivat story simulate <dir|script.xml> [--json]
       vivat story export <dir|script.xml> [--form script|novel|storyboard] [--out <file>] [--json]

       vivat story outline <dir|script.xml> [--depth scene|beat] [--scene <id>] [--from N] [--limit N] [--seconds] [--json]
       vivat story read <dir|script.xml> <id> [--json]
       vivat story grep <dir|script.xml> <pattern> [--scene <id>] [--what <kind>] [--case-sensitive] [--limit N] [--json]
       vivat story refs <dir|script.xml> <id> [--json]
       vivat story pov <dir|script.xml> --scene <id> [--character <id>] [--all-secrets] [--json]

       vivat story shots create <dir|script.xml> [--name <name>] [--force] [--json]
       vivat story shots show <dir|script.xml> [--block <id>] [--from N] [--limit N] [--json]
       vivat story shots apply <dir|script.xml> --ops <json|@file> [--expected-revision N] [--dry-run] [--json]
       vivat story shots attach <dir|script.xml> <block> --job <id> | --asset <ref> [--note <text>] [--expected-revision N] [--json]
       vivat story shots produce <dir|script.xml> <block> [--capability video|image] [--provider p --model m] [--ref <image>]... [--background] [--dry-run] [--json]
       vivat story shots check <dir|script.xml> [--require approved] [--json]

       vivat story leakscan <dir|script.xml> [--scene <id>] [--provider p --model m] [--min-confidence 0.75] [--temperature 0] [--refresh] [--timeout 2m] [--json]
       vivat story personascan <dir|script.xml> [--scene <id>] [--provider p --model m] [--min-confidence 0.6] [--temperature 0] [--refresh] [--timeout 2m] [--json]
       vivat story plausibilityscan <dir|script.xml> [--scene <id>] [--provider p --model m] [--min-confidence 0.7] [--temperature 0] [--refresh] [--timeout 2m] [--json]

       vivat story kernel create|show|apply|check <dir|ip.xml> [--json]
       vivat story series create|show|apply|check|outline|grep <dir|series.xml> [--json]
       vivat story devices [--category structure|reveal|pacing|time|macro] [--source builtin|user] [--json]
       vivat story devices add <file.json> [--name <pack>] [--force] [--json] | remove <pack> | validate <file.json> | dir
       vivat story device <id> [--json]
       vivat story instantiate <dir|script.xml> --scene <id> --device <id> [--param k=v]... [--expected-revision N] [--dry-run] [--json]
       vivat story to-timeline --project <project> --story <id|name> [--name <timeline-name>] [--width 1080] [--height 1920] [--fps 30] [--shot-seconds 2] [--refs auto|off] [--json]
       vivat story to-timeline <dir|script.xml> --out <timeline-dir> [--width 1080] [--height 1920] [--fps 30] [--shot-seconds 2] [--refs auto|off] [--force] [--json]   (standalone timeline)

script-source@1 — the story/script document (one episode per file): scenes → beats → blocks.
  blocks are typed by surface form: prose (novel) · action/dialogue/transition (script) · shot (storyboard).
  the primary form is the one written directly; the other forms are views of the same units (ids).
  edits go through atomic ops + revision CAS (like timeline apply); no rendering host is needed.
  op vocabulary: «vivat story schema [--set script|shots|kernel|series] [--op name] --json» lists every
  op with its fields, types, required flags and enums; «vivat story apply --help» prints the same
  ops list beside the flags. Workflows and examples live in «vivat skill show story-writing».
  large ops batches: pass --ops @file.json — on Windows inline JSON beyond ~30 KB
  exceeds the OS command-line limit (CreateProcess error 206) and is refused.
  the optional characters / facts / knowledge sections are the knowledge ledger: truth facts plus
  who knows each one, when, and what they believe; knowledge is resolved per beat (a fact anchored
  at a beat is known from that beat onward, a scene anchor from the start of that scene) and a
  character may hold several entries for the same fact at different anchors — the latest anchor
  at or before a point wins, so beliefs can be revised or corrected. pov prints a character's
  packet for a scene: the scene card (heading, goal / conflict / outcome / valueShift, beats), the
  cast, what the character knows (by the end of the scene) and learns here, the red lines it must
  not know yet (secrets), what the audience already knows (audience — public + block reveals in
  earlier scenes) and the dramatic irony that follows (irony: audience knows, POV does not yet);
  unknown facts never appear among what the character knows. check flags knowledge_leak when a
  block mentions a fact its POV / speaker does not know yet at that beat.
  check runs plot rules: heading, POV/speaker presence, scene card (scene_spine_missing), scene
  turn, foreshadow/payoff, shot coverage, knowledge leak, reveal accounting, undeclared cast.
  scene card: scene goal / conflict / outcome (valueShift = the value at stake flipping) — check
  warns scene_spine_missing until every scene has them; dialogue blocks accept intent (what the
  speaker is after with the line; subtext, not exported); beat roles: setup, develop, obstacle,
  complication, decision, turn, reversal, reveal, payoff, hook, cliffhanger, resolve.
  navigation (context management for big documents): «story show» prints only counts + an outline
  window by default («--full» prints the whole document). Read a story like a code repository — «story outline [--depth scene|beat] [--scene id] [--from N --limit N]» is
  the index (counts, cast, a window of scenes with their scene card and optional beat list);
  «story read <id>» is go-to-definition for a scene, beat, block, character, fact, flag or arc
  (with containing scene card and prev/next ids); «story grep <pattern> [--scene id] [--what kind]» searches the
  text of scenes/beats/blocks and entity sheets; «story refs <id>» is find-references (cast, POV,
  dialogue, knowledge, mentions/reveals, state, relation, memory, arc turns, payoff, flag usage).
  pacing: set targetSeconds on the document (set_meta) to opt into episode pacing — check reports
  the estimated runtime (written blocks only; dialogue ≈ 5 chars/s, action ≈ 8 chars/s, one page
  ≈ 60s) with runtime {totalSeconds, pages} and warns episode_runtime (>15% off target),
  opening_hook_missing / ending_hook_missing (first / last scene needs a hook or cliffhanger beat
  or a hook / cold-open device); a scene targetSeconds adds scene_over_target (>25% over).
  series: a series.xml (series-source@1, «vivat story series create|show|apply|check») lists episodes
  in order; an episode listed in a series.xml (beside it or in a parent directory) inherits the
  ending ledgers of the earlier episodes when loaded — knowledge, last state, relations, memories
  and what the audience was told (matched by character / fact id) — so story pov / check in
  episode N know what episodes 1..N-1 established; series check checks every episode in order.
  character core (want/need/lie/truth/wound) + states (character, at, goal, mask, tension) + arcs
  (id, character, from, to, want, need, lie, truth, turns) model growth and inner contradiction;
  empty arc core fields inherit the character core (an override that conflicts with it is an
  arc_core_conflict warning); pov includes the character core, the state effective at the scene
  and the character's arcs; check warns arc_turn_missing, arc_core_conflict and state_without_cause
  (a cause is scoped to the character: a turn-function or reveal beat they are present for, a flag
  change, or their own knowledge / memory / arc turn).
  relations (from, to, at?, kind?, stance?) record dynamic stances; pov includes effective relations;
  simulate replays arc turns (arc_turn_idle when a turn beat changes nothing for the character).
  optional memory (character, at, text, feeling, salience, distortion, event, via) records what a
  character remembers in their own subjective version; pov also returns that character's memory
  stream for the scene (authored memories + beats of earlier scenes where they were present at
  the beat level: listed in beat.characters, or else POV, dialogue speaker or reveal witness).
  a beat may list its own characters (beat.characters, XML attribute characters) — the beat-level
  cast used for presence (derived memories, reveal/flag credit, memory_without_witness).
  move_scene / move_beat / move_block reorder in place (after or index; a beat can move to another
  scene, a block to another beat) without changing ids or anchors.
  world flags (flag id desc initial) + beat when/sets/clears drive a replay simulation: story
  simulate walks the beats in order and reports precondition_unmet, quest_chain_deadlock and
  flag_never_set; check includes the same findings.
  personascan is an advisory LLM character-consistency scan: per (scene, character with core/state)
  it checks out_of_character / unmotivated_shift / contradiction (issue code persona_drift).
  leakscan is an advisory LLM text-level leak scan (needs a configured text model): for each
  (scene, knower) it checks whether a block reveals or acts on a fact the character does not
  know yet — issue code knowledge_leak_llm; complements the deterministic knowledge_leak.
  plausibilityscan is an advisory LLM plausibility scan (needs a configured text model): per scene
  it reports concrete real-world hard errors — physics/technical function of objects and devices
  (a SIM card cannot store recorded audio, incompatible batteries), anachronism against the
  story's established period/place (scene headings, storyTime, expression, facts), and internal
  logic/continuity contradictions — issue code plausibility_llm; deliberate speculative/fantasy
  premises are left to the author. It runs separately from the deterministic «story check».
  leakscan / personascan / plausibilityscan send temperature 0 by default («--temperature»,
  -1 = provider default) and cache the report per (content/unit prompts, provider, model,
  temperature, min-confidence, scene) under «$VIVAT_HOME/cache/story-scan»: repeating the same
  scan returns the stored report (cached: true) without a model call, so the same revision
  answers the same; «--refresh» recomputes it.
  shots: shots.xml (shots-source@1, «vivat story shots --help») is the shot production ledger
  beside script.xml — decisions only (selected/approved takes, requirement overrides, explicit
  takes) plus style anchors; requirement fingerprints, takes (jobs tagged meta shot/script/
  requirement), staleness and coverage are derived. «story shots produce <dir> <block>» generates
  a take from the derived requirement (prompt/refs/provider/model/duration + meta tag); an ordinary
  «vivat gen» result can be linked after the fact with «story shots attach <dir> <block> --job <id>»
  (or add_take job/asset via shots apply); to-timeline
  --refs auto picks shots.xml selected → shot.ref → card; story check folds the ledger in when
  shots.xml exists.
  an IP kernel (ip-source@1, ip.xml — see «vivat story kernel --help») is shared canon: beat.covers
  anchors a beat to kernel events, doc omits/adds record adaptation choices; check also flags
  uncovered canon events, unknown events, missing participants and fact drift.
  narrative devices are a built-in catalog (foreshadow, reveal, reversal, cliffhanger, hook, cold-open,
  red-herring, montage, quest-chain): story devices lists them, story instantiate expands a device
  into beats (add_beat ops) through the same ops/CAS path; check warns on unknown devices, reveals
  without recorded reveals facts, and incomplete/unsettled quest chains.`

// cmdStory manages script-source@1 story documents (one episode per file).
func cmdStory(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, storyUsage)
		return ExitUsage
	}
	switch args[0] {
	case "create", "new", "init":
		return storyCreate(e, args[1:])
	case "show", "state", "ls":
		return storyShow(e, args[1:])
	case "apply":
		return storyApply(e, args[1:])
	case "schema", "ops":
		return storySchemaCommand(e, args[1:])
	case "check", "validate":
		return storyCheck(e, args[1:])
	case "simulate":
		return storySimulate(e, args[1:])
	case "leakscan", "leak-scan":
		return storyLeakscan(e, args[1:])
	case "personascan", "persona-scan":
		return storyPersonascan(e, args[1:])
	case "plausibilityscan", "plausibility-scan":
		return storyPlausibilityscan(e, args[1:])
	case "pov":
		return storyPOV(e, args[1:])
	case "series":
		return cmdStorySeries(e, args[1:])
	case "outline", "map", "toc":
		return storyOutlineCmd(e, args[1:])
	case "read", "cat":
		return storyReadCmd(e, args[1:])
	case "grep", "find":
		return storyGrepCmd(e, args[1:])
	case "refs", "ref":
		return storyRefsCmd(e, args[1:])
	case "shots":
		return cmdStoryShots(e, args[1:])
	case "kernel":
		return cmdStoryKernel(e, args[1:])
	case "to-timeline", "timeline":
		return storyToTimeline(e, args[1:])
	case "devices":
		return cmdStoryDevices(e, args[1:])
	case "device":
		return storyDeviceShow(e, args[1:])
	case "instantiate":
		return storyInstantiate(e, args[1:])
	case "export", "fmt":
		return storyExport(e, args[1:])
	case "-h", "--help", "help":
		fmt.Fprintln(e.out, storyUsage)
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown story subcommand %q\n%s\n", args[0], storyUsage)
		return ExitUsage
	}
}

func storyDefaultName(file string) string {
	base := filepath.Base(file)
	if strings.EqualFold(base, story.DefaultSourceFile) {
		dir := filepath.Base(filepath.Dir(file))
		if dir != "" && dir != "." && dir != string(filepath.Separator) {
			return dir
		}
	}
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func storyCreate(e *env, args []string) int {
	fs := newFlagSet("story create")
	name := fs.String("name", "", "story/document name (default: next 故事 NN in a project, or directory/file name)")
	form := fs.String("form", story.FormScript, "primary form: script|novel|storyboard")
	expression := fs.String("expression", "", "one sentence: why this story must be told (stored as script meta expression)")
	projectFlag := fs.String("project", "", "create the story inside this existing project (stories/<id>/script.xml)")
	force := fs.Bool("force", false, "overwrite an existing document (local draft path mode only)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	formVal := strings.ToLower(strings.TrimSpace(*form))
	if !story.FormValid(formVal) {
		fmt.Fprintf(e.err, "unknown form %q (want script|novel|storyboard)\n", *form)
		return ExitUsage
	}
	projectRef := strings.TrimSpace(*projectFlag)
	if projectRef != "" {
		if len(rest) != 0 {
			fmt.Fprintln(e.err, "story create --project takes no path argument (the story lives at stories/<id>/script.xml in the project)")
			return ExitUsage
		}
		p, perr := project.ResolveStoredProject(projectRef)
		if perr != nil {
			fmt.Fprintln(e.err, perr)
			return projectExitFor(perr)
		}
		docName := strings.TrimSpace(*name)
		expr := strings.TrimSpace(*expression)
		info, cerr := project.CreateStory(p.Root, docName, func(scriptPath string) error {
			n := docName
			if n == "" {
				n = filepath.Base(filepath.Dir(scriptPath))
			}
			doc := story.New(n, formVal)
			doc.Expression = expr
			return story.SaveFile(scriptPath, doc)
		})
		if cerr != nil {
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-story-create@1", map[string]any{"ok": false, "error": cerr.Error()})
			} else {
				fmt.Fprintln(e.err, cerr)
			}
			return projectExitFor(cerr)
		}
		doc, _ := story.LoadFile(info.Path)
		rev := 0
		if doc != nil {
			rev = doc.Revision
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-create@1", map[string]any{
				"ok": true, "project": p.Manifest.Name, "story": info, "storyId": info.ID,
				"path": info.Path, "name": docName, "form": formVal, "expression": expr, "revision": rev,
			})
			return ExitOK
		}
		fmt.Fprintf(e.out, "created story %s (%s) in project %q at %s\n", info.ID, info.Name, p.Manifest.Name, info.Path)
		return ExitOK
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story create --project <project> [--name N] [--form script|novel|storyboard] [--expression <text>] [--json]\n       vivat story create <dir|script.xml> [--name <name>] [--form script|novel|storyboard] [--expression <text>] [--force] [--json]")
		return ExitUsage
	}
	file, err := story.ResolveCreatePath(rest[0])
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if _, serr := os.Stat(file); serr == nil && !*force {
		msg := fmt.Sprintf("%s already exists (use --force to overwrite)", file)
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-create@1", map[string]any{"ok": false, "error": msg, "path": file})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	docName := strings.TrimSpace(*name)
	if docName == "" {
		docName = storyDefaultName(file)
	}
	doc := story.New(docName, formVal)
	doc.Expression = strings.TrimSpace(*expression)
	if err := story.SaveFile(file, doc); err != nil {
		msg := err.Error()
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-create@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-create@1", map[string]any{
			"ok": true, "path": file, "name": doc.Name, "form": doc.Form, "expression": doc.Expression, "revision": doc.Revision,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "created script %s (%s, form=%s)\n", file, doc.Name, doc.Form)
	fmt.Fprintf(e.out, "next: vivat story apply %s --ops '[{\"op\":\"add_scene\",...}]'\n", rest[0])
	return ExitOK
}

func storyShow(e *env, args []string) int {
	fs := newFlagSet("story show")
	full := fs.Bool("full", false, "print the whole document (default: counts + an outline window)")
	depth := fs.String("depth", "scene", "summary outline depth: scene | beat")
	limit := fs.Int("limit", 200, "summary outline window size in scenes")
	from := fs.Int("from", 1, "summary outline: 1-based first scene")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story show <dir|script.xml> [--full] [--depth scene|beat] [--from N] [--limit N] [--json]")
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
			_ = writeJSON(e.out, "vivat.cli-story-show@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	if *full {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-show@1", map[string]any{
				"ok": true, "path": file, "expression": doc.Expression, "counts": doc.Counts(), "document": doc,
			})
			return ExitOK
		}
		counts := doc.Counts()
		fmt.Fprintf(e.out, "%s (%s) revision %d · %d scenes · %d beats · %d blocks (%d shots)\n",
			doc.Name, doc.FormOrDefault(), doc.Revision, counts.Scenes, counts.Beats, counts.Blocks, counts.Shots)
		for si := range doc.Scenes {
			sc := &doc.Scenes[si]
			line := fmt.Sprintf("  %s  %s · %d beats", sc.ID, story.SceneHeading(*sc), len(sc.Beats))
			if sc.POV != "" {
				line += " · POV " + sc.POV
			}
			if sc.StoryTime != "" {
				line += " · " + sc.StoryTime
			}
			fmt.Fprintln(e.out, line)
			for bi := range sc.Beats {
				beat := &sc.Beats[bi]
				bl := fmt.Sprintf("    %s", beat.ID)
				if beat.Role != "" {
					bl += " [" + beat.Role + "]"
				}
				if beat.Summary != "" {
					bl += " " + beat.Summary
				}
				bl += fmt.Sprintf(" (%d blocks)", len(beat.Blocks))
				fmt.Fprintln(e.out, bl)
			}
		}
		return ExitOK
	}
	// Default: a summary — counts plus an outline window (the whole document can
	// be megabytes on a big script; read it like a code repo via outline/read/
	// grep/refs/pov, or ask for --full).
	ol, oerr := story.BuildOutline(doc, story.OutlineOptions{Depth: *depth, From: *from, Limit: *limit})
	if oerr != nil {
		fmt.Fprintln(e.err, oerr)
		return ExitUsage
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-show@1", map[string]any{
			"ok": true, "path": file, "expression": doc.Expression, "revision": doc.Revision, "counts": doc.Counts(), "outline": ol,
		})
		return ExitOK
	}
	printStoryOutline(e, doc, ol)
	fmt.Fprintln(e.out, "summary only — whole document: --full · more: story outline/read/grep/refs/pov")
	return ExitOK
}

func parseStoryOps(raw string) ([]story.Op, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "@") {
		path := strings.TrimSpace(strings.TrimPrefix(raw, "@"))
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read ops file: %w", err)
		}
		raw = strings.TrimSpace(string(data))
	}
	var ops []story.Op
	if strings.HasPrefix(raw, "[") {
		if err := json.Unmarshal([]byte(raw), &ops); err != nil {
			return nil, fmt.Errorf("parse ops: %w", err)
		}
		return ops, nil
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return nil, fmt.Errorf("parse ops: %w", err)
	}
	if inner, ok := obj["ops"].([]any); ok {
		for _, item := range inner {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("parse ops: every element of ops must be an object")
			}
			ops = append(ops, story.Op(m))
		}
		return ops, nil
	}
	if _, ok := obj["op"].(string); ok {
		return []story.Op{story.Op(obj)}, nil
	}
	return nil, fmt.Errorf("parse ops: expected an array of operations, {\"ops\":[...]}, or a single {\"op\":...} object")
}

func storyApply(e *env, args []string) int {
	fs := newFlagSet("story apply")
	opsFlag := fs.String("ops", "", "operations as JSON: an array, {\"ops\":[...]}, a single op object, or @file (use @file for large batches: inline JSON over ~30 KB exceeds the Windows command-line limit)")
	expected := fs.Int("expected-revision", -1, "abort unless the file is at this revision")
	dryRun := fs.Bool("dry-run", false, "apply in memory without writing the file")
	asJSON := fs.Bool("json", false, "JSON output")
	const applyUsage = "usage: vivat story apply <dir|script.xml> --ops <json|@file> [--expected-revision N] [--dry-run] [--json]"
	if hasHelpFlag(args) {
		return emitStoryApplyHelp(e, fs, "script", applyUsage, args)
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
	doc, err := story.LoadFile(file)
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-apply@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	beforeBytes, _ := os.ReadFile(file)
	if *expected >= 0 && doc.Revision != *expected {
		msg := fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, doc.Revision, *expected)
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-apply@1", map[string]any{
				"ok": false, "error": msg, "revision": doc.Revision, "expectedRevision": *expected, "path": file,
			})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	ops, err := parseStoryOps(*opsFlag)
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-apply@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitUsage
	}
	next, notes, err := story.Apply(doc, ops)
	if err != nil {
		msg := err.Error()
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-apply@1", map[string]any{"ok": false, "error": msg, "revision": doc.Revision, "path": file})
		} else {
			fmt.Fprintln(e.err, "apply failed:", msg)
		}
		return ExitError
	}
	diff := story.DiffLines(string(beforeBytes), story.PrintXML(next))
	written := false
	if !*dryRun {
		if err := story.SaveFile(file, next); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		written = true
	}
	created := story.CreatedIDsBetween(doc, next)
	if *asJSON {
		payload := map[string]any{
			"ok": true, "path": file, "applied": len(ops), "notes": notes,
			"previousRevision": doc.Revision, "revision": next.Revision,
			"dryRun": *dryRun, "written": written, "changed": diff != "", "createdIds": created,
		}
		if diff != "" {
			payload["diff"] = diff
		}
		_ = writeJSON(e.out, "vivat.cli-story-apply@1", payload)
		return ExitOK
	}
	mode := "applied"
	if *dryRun {
		mode = "dry-run"
	}
	fmt.Fprintf(e.out, "%s %d op(s): revision %d → %d\n", mode, len(ops), doc.Revision, next.Revision)
	for _, n := range notes {
		fmt.Fprintf(e.out, "  %s\n", n)
	}
	if created.HasAny() {
		parts := make([]string, 0, 3)
		if len(created.Scenes) > 0 {
			parts = append(parts, "scenes="+strings.Join(created.Scenes, ","))
		}
		if len(created.Beats) > 0 {
			parts = append(parts, "beats="+strings.Join(created.Beats, ","))
		}
		if len(created.Blocks) > 0 {
			parts = append(parts, "blocks="+strings.Join(created.Blocks, ","))
		}
		fmt.Fprintf(e.out, "%s create: %s\n", mode, strings.Join(parts, " "))
	}
	if diff != "" {
		fmt.Fprint(e.out, diff)
	}
	if !written {
		fmt.Fprintln(e.out, "(dry-run: file not written)")
	}
	return ExitOK
}

func storyCheck(e *env, args []string) int {
	fs := newFlagSet("story check")
	runtimeScenes := fs.Bool("runtime-scenes", false, "include the per-scene runtime breakdown (runtime.scenes)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story check <dir|script.xml> [--runtime-scenes] [--json]")
		return ExitUsage
	}
	report := story.CheckFileWithOptions(rest[0], story.CheckOptions{RuntimeScenes: *runtimeScenes})
	errs, warns := report.IssueCounts()
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-check@1", map[string]any{
			"ok": report.OK, "path": report.Path, "name": report.Name, "form": report.Form,
			"revision": report.Revision, "characters": report.Characters, "facts": report.Facts,
			"flags": report.Flags, "memory": report.Memory, "states": report.States, "arcs": report.Arcs, "relations": report.Relations,
			"scenes": report.Scenes, "beats": report.Beats,
			"blocks": report.Blocks, "shots": report.Shots, "kernel": report.Kernel,
			"errors": errs, "warnings": warns, "runtime": report.Runtime,
			"shotsCoverage": report.ShotsCoverage, "issues": report.Issues,
		})
		if !report.OK {
			return ExitError
		}
		return ExitOK
	}
	if len(report.Issues) == 0 {
		fmt.Fprintf(e.out, "OK %s · %d scenes · %d beats · %d blocks%s%s\n", report.Path, report.Scenes, report.Beats, report.Blocks, storyRuntimeLine(report.Runtime), storyShotsCoverageLine(report.ShotsCoverage))
		return ExitOK
	}
	status := "OK"
	if !report.OK {
		status = "FAIL"
	}
	fmt.Fprintf(e.out, "%s %s · %d error(s), %d warning(s)%s%s\n", status, report.Path, errs, warns, storyRuntimeLine(report.Runtime), storyShotsCoverageLine(report.ShotsCoverage))
	if report.Kernel != "" {
		fmt.Fprintf(e.out, "  kernel: %s\n", report.Kernel)
	}
	for _, issue := range report.Issues {
		fmt.Fprintf(e.out, "  %s %s: %s\n", issue.Severity, issue.Code, issue.Message)
	}
	if !report.OK {
		return ExitError
	}
	return ExitOK
}

// storyShotsCoverageLine formats the shots.xml production coverage for the
// check text output (empty when there is no ledger).
func storyShotsCoverageLine(c *story.ShotsCounts) string {
	if c == nil {
		return ""
	}
	return fmt.Sprintf(" · shots approved %d/%d, stale %d, unproduced %d, dangling %d", c.Approved, c.Total, c.Stale, c.Unproduced, c.Dangling)
}

// storyRuntimeLine formats the pacing estimate for the check text output.
func storyRuntimeLine(rt *story.RuntimeReport) string {
	if rt == nil || (rt.TotalSeconds == 0 && rt.TargetSeconds == 0) {
		return ""
	}
	line := fmt.Sprintf(" · ~%.1fs (%.1f pages)", rt.TotalSeconds, rt.Pages)
	if rt.TargetSeconds > 0 {
		line += fmt.Sprintf(" of %.0fs target", rt.TargetSeconds)
	}
	return line
}

func storyExport(e *env, args []string) int {
	fs := newFlagSet("story export")
	form := fs.String("form", "", "surface form: script (Fountain) | novel (Markdown) | storyboard (Markdown); default: document primary form")
	out := fs.String("out", "", "write the export to this file (default: print to stdout)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story export <dir|script.xml> [--form script|novel|storyboard] [--out <file>] [--json]")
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
			_ = writeJSON(e.out, "vivat.cli-story-export@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	formVal := strings.ToLower(strings.TrimSpace(*form))
	if formVal == "" {
		formVal = doc.FormOrDefault()
	}
	text, err := story.Export(doc, formVal)
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-export@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitUsage
	}
	if outPath := strings.TrimSpace(*out); outPath != "" {
		if dir := filepath.Dir(outPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				fmt.Fprintln(e.err, err)
				return ExitError
			}
		}
		if err := os.WriteFile(outPath, []byte(text), 0o644); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-export@1", map[string]any{
				"ok": true, "path": file, "form": formVal, "out": outPath, "bytes": len(text),
			})
			return ExitOK
		}
		fmt.Fprintf(e.out, "wrote %s (form=%s, %d bytes)\n", outPath, formVal, len(text))
		return ExitOK
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-export@1", map[string]any{
			"ok": true, "path": file, "form": formVal, "content": text,
		})
		return ExitOK
	}
	fmt.Fprint(e.out, text)
	return ExitOK
}

func storyPOV(e *env, args []string) int {
	fs := newFlagSet("story pov")
	scene := fs.String("scene", "", "scene id (or a beat id inside the scene)")
	character := fs.String("character", "", "character id (default: the scene's pov)")
	allSecrets := fs.Bool("all-secrets", false, "list every red-line secret (default: capped at 30, most relevant first)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 || strings.TrimSpace(*scene) == "" {
		fmt.Fprintln(e.err, "usage: vivat story pov <dir|script.xml> --scene <id> [--character <id>] [--all-secrets] [--json]")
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
			_ = writeJSON(e.out, "vivat.cli-story-pov@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	limit := story.DefaultPOVSecretsLimit
	if *allSecrets {
		limit = 0
	}
	ctx, err := story.BuildPOVContextWithOptions(doc, *scene, *character, story.POVOptions{SecretsLimit: limit})
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-pov@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-pov@1", map[string]any{
			"ok": true, "path": file, "scene": ctx.Scene, "character": ctx.Character, "context": ctx,
		})
		return ExitOK
	}
	title := fmt.Sprintf("POV %s", ctx.Character)
	if ctx.Name != "" {
		title += " (" + ctx.Name + ")"
	}
	fmt.Fprintf(e.out, "%s — scene %s\n", title, ctx.Scene)
	if ctx.Series != nil && ctx.Series.Series != "" {
		line := "  series: " + ctx.Series.Series + " · episode " + ctx.Series.Episode
		if len(ctx.Series.Prior) > 0 {
			line += " (carried from " + strings.Join(ctx.Series.Prior, ", ") + ")"
		}
		fmt.Fprintln(e.out, line)
	}
	if ctx.Goal != "" {
		fmt.Fprintf(e.out, "  goal: %s\n", ctx.Goal)
	}
	if ctx.Voice != "" {
		fmt.Fprintf(e.out, "  voice: %s\n", ctx.Voice)
	}
	core := []string{}
	if ctx.Want != "" {
		core = append(core, "want: "+ctx.Want)
	}
	if ctx.Need != "" {
		core = append(core, "need: "+ctx.Need)
	}
	if ctx.Lie != "" {
		core = append(core, "lie: "+ctx.Lie)
	}
	if ctx.Truth != "" {
		core = append(core, "truth: "+ctx.Truth)
	}
	if ctx.Wound != "" {
		core = append(core, "wound: "+ctx.Wound)
	}
	for _, line := range core {
		fmt.Fprintf(e.out, "  %s\n", line)
	}
	if ctx.State != nil {
		parts := []string{}
		if ctx.State.Goal != "" {
			parts = append(parts, "goal="+ctx.State.Goal)
		}
		if ctx.State.Mask != "" {
			parts = append(parts, "mask="+ctx.State.Mask)
		}
		if ctx.State.Tension != "" {
			parts = append(parts, "tension="+ctx.State.Tension)
		}
		fmt.Fprintf(e.out, "  state @%s: %s\n", ctx.State.At, strings.Join(parts, " · "))
	}
	if len(ctx.Arcs) > 0 {
		fmt.Fprintf(e.out, "  arcs (%d):\n", len(ctx.Arcs))
		for _, a := range ctx.Arcs {
			line := fmt.Sprintf("    - %s: %s → %s", a.ID, a.From, a.To)
			for _, f := range [][2]string{{"want", a.Want}, {"need", a.Need}, {"lie", a.Lie}, {"truth", a.Truth}} {
				if f[1] != "" {
					line += " · " + f[0] + ": " + f[1]
				}
			}
			if len(a.Turns) > 0 {
				line += "  [turns " + strings.Join(a.Turns, ", ") + "]"
			}
			fmt.Fprintln(e.out, line)
		}
	}
	if sc := ctx.SceneCard; sc != nil {
		head := make([]string, 0, 4)
		for _, part := range []string{sc.IntExt, sc.Location, sc.TimeOfDay, sc.StoryTime} {
			if strings.TrimSpace(part) != "" {
				head = append(head, part)
			}
		}
		if len(head) > 0 {
			fmt.Fprintf(e.out, "  scene: %s\n", strings.Join(head, " · "))
		}
		card := make([]string, 0, 4)
		if sc.Goal != "" {
			card = append(card, "goal="+sc.Goal)
		}
		if sc.Conflict != "" {
			card = append(card, "conflict="+sc.Conflict)
		}
		if sc.Outcome != "" {
			card = append(card, "outcome="+sc.Outcome)
		}
		if sc.ValueShift != "" {
			card = append(card, "valueShift="+sc.ValueShift)
		}
		if len(card) > 0 {
			fmt.Fprintf(e.out, "  scene card: %s\n", strings.Join(card, " · "))
		}
		if sc.Notes != "" {
			fmt.Fprintf(e.out, "  notes: %s\n", sc.Notes)
		}
		if len(sc.Beats) > 0 {
			beats := make([]string, 0, len(sc.Beats))
			for _, b := range sc.Beats {
				txt := b.ID
				if b.Role != "" {
					txt += " " + b.Role
				}
				if b.Summary != "" {
					txt += " " + b.Summary
				}
				beats = append(beats, txt)
			}
			fmt.Fprintf(e.out, "  beats: %s\n", strings.Join(beats, " | "))
		}
	}
	if len(ctx.Present) > 0 {
		fmt.Fprintf(e.out, "  present: %s\n", strings.Join(ctx.Present, ", "))
	}
	if len(ctx.Cast) > 0 {
		cast := make([]string, 0, len(ctx.Cast))
		for _, c := range ctx.Cast {
			txt := c.ID
			if c.Name != "" {
				txt += " (" + c.Name + ")"
			}
			if c.Voice != "" {
				txt += " · " + c.Voice
			}
			cast = append(cast, txt)
		}
		fmt.Fprintf(e.out, "  cast: %s\n", strings.Join(cast, "; "))
	}
	fmt.Fprintf(e.out, "  knows (%d):\n", len(ctx.Knows))
	for _, kf := range ctx.Knows {
		line := fmt.Sprintf("    - %s — %s", kf.Fact, kf.Text)
		if kf.Belief != "" {
			line += " (believes: " + kf.Belief + ")"
		}
		tags := make([]string, 0, 3)
		if kf.Public {
			tags = append(tags, "public")
		}
		if kf.LearnedAt != "" {
			tags = append(tags, "learnedAt "+kf.LearnedAt)
		}
		if kf.Via != "" {
			tags = append(tags, "via "+kf.Via)
		}
		if len(tags) > 0 {
			line += "  [" + strings.Join(tags, " · ") + "]"
		}
		fmt.Fprintln(e.out, line)
	}
	if len(ctx.Learns) > 0 {
		fmt.Fprintf(e.out, "  learns here (%d):\n", len(ctx.Learns))
		for _, kf := range ctx.Learns {
			line := fmt.Sprintf("    - %s — %s", kf.Fact, kf.Text)
			if kf.Belief != "" {
				line += " (believes: " + kf.Belief + ")"
			}
			tags := make([]string, 0, 2)
			if kf.LearnedAt != "" {
				tags = append(tags, kf.LearnedAt)
			}
			if kf.Via != "" {
				tags = append(tags, "via "+kf.Via)
			}
			if len(tags) > 0 {
				line += "  [" + strings.Join(tags, " · ") + "]"
			}
			fmt.Fprintln(e.out, line)
		}
	}
	if len(ctx.Secrets) > 0 {
		if ctx.SecretsTotal > len(ctx.Secrets) {
			fmt.Fprintf(e.out, "  secrets — must not know yet (showing %d of %d most relevant; --all-secrets for all):\n", len(ctx.Secrets), ctx.SecretsTotal)
		} else {
			fmt.Fprintf(e.out, "  secrets — must not know yet (%d):\n", len(ctx.Secrets))
		}
		for _, kf := range ctx.Secrets {
			fmt.Fprintf(e.out, "    - %s — %s\n", kf.Fact, kf.Text)
		}
	}
	if len(ctx.Audience) > 0 {
		fmt.Fprintf(e.out, "  audience knows (%d):\n", len(ctx.Audience))
		for _, af := range ctx.Audience {
			line := fmt.Sprintf("    - %s — %s", af.Fact, af.Text)
			if af.At != "" {
				line += "  [revealed at " + af.At + "]"
			} else {
				line += "  [public]"
			}
			fmt.Fprintln(e.out, line)
		}
	}
	if len(ctx.Irony) > 0 {
		fmt.Fprintf(e.out, "  irony — audience knows, POV does not yet (%d):\n", len(ctx.Irony))
		for _, af := range ctx.Irony {
			fmt.Fprintf(e.out, "    - %s — %s  [revealed at %s]\n", af.Fact, af.Text, af.At)
		}
	}
	if len(ctx.Relations) > 0 {
		fmt.Fprintf(e.out, "  relations (%d):\n", len(ctx.Relations))
		for _, r := range ctx.Relations {
			line := fmt.Sprintf("    - → %s", r.To)
			if r.Name != "" {
				line += " (" + r.Name + ")"
			}
			if r.Kind != "" {
				line += " · " + r.Kind
			}
			if r.Stance != "" {
				line += " · " + r.Stance
			}
			if r.At != "" {
				line += "  [" + r.At + "]"
			}
			fmt.Fprintln(e.out, line)
		}
	}
	if len(ctx.Memories) > 0 {
		fmt.Fprintf(e.out, "  memories (%d):\n", len(ctx.Memories))
		for _, m := range ctx.Memories {
			line := fmt.Sprintf("    - [%s", m.At)
			if m.Scene != "" {
				line += " · " + m.Scene
			}
			line += "] " + m.Text
			if m.Feeling != "" {
				line += "  (" + m.Feeling + ")"
			}
			tags := make([]string, 0, 4)
			if m.Derived {
				tags = append(tags, "derived")
			}
			if m.Salience > 0 && !m.Derived {
				tags = append(tags, fmt.Sprintf("salience %.2f", m.Salience))
			}
			if m.Via != "" {
				tags = append(tags, "via "+m.Via)
			}
			if m.Event != "" {
				tags = append(tags, "event "+m.Event)
			}
			if m.Distortion != "" {
				tags = append(tags, "remembers it as: "+m.Distortion)
			}
			if len(tags) > 0 {
				line += "  [" + strings.Join(tags, " · ") + "]"
			}
			fmt.Fprintln(e.out, line)
		}
	}
	return ExitOK
}

func storyToTimeline(e *env, args []string) int {
	fs := newFlagSet("story to-timeline")
	out := fs.String("out", "", "output timeline directory (standalone mode)")
	projectRef := fs.String("project", "", "existing project to add a timeline to")
	storyRef := fs.String("story", "", "story id/name inside --project")
	timelineName := fs.String("name", "", "new timeline name (project mode; default: next 时间线 NN)")
	width := fs.Int("width", 1080, "frame width")
	height := fs.Int("height", 1920, "frame height")
	fps := fs.Float64("fps", 30, "frame rate")
	shotSeconds := fs.Float64("shot-seconds", 2, "default duration for a shot without durationSec")
	refs := fs.String("refs", "auto", "shot.ref handling: auto (existing image/video asset or file → real TLML clip, else text card) | off (always text cards)")
	force := fs.Bool("force", false, "standalone mode: overwrite an existing index.tlml.html")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	pRef, sRef := strings.TrimSpace(*projectRef), strings.TrimSpace(*storyRef)
	if pRef != "" || sRef != "" {
		if pRef == "" || sRef == "" {
			fmt.Fprintln(e.err, "--project and --story must be given together")
			return ExitUsage
		}
		if len(rest) != 0 || strings.TrimSpace(*out) != "" {
			fmt.Fprintln(e.err, "story to-timeline --project/--story takes no path or --out (the timeline is registered in the project)")
			return ExitUsage
		}
		p, perr := project.ResolveStoredProject(pRef)
		if perr != nil {
			fmt.Fprintln(e.err, perr)
			return projectExitFor(perr)
		}
		ref, rerr := p.Story(sRef)
		if rerr != nil {
			fmt.Fprintln(e.err, rerr)
			return projectExitFor(rerr)
		}
		doc, lerr := story.LoadFile(ref.SourcePath)
		if lerr != nil {
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-story-to-timeline@1", map[string]any{"ok": false, "error": lerr.Error(), "path": ref.SourcePath})
			} else {
				fmt.Fprintln(e.err, lerr)
			}
			return ExitError
		}
		tlName := strings.TrimSpace(*timelineName)
		if tlName == "" {
			tlName = ref.Entry.Name
		}
		info, cerr := project.CreateTimeline(p.Root, tlName, project.CreateOptions{
			Width: *width, Height: *height, FPS: *fps,
			StoryID: ref.Entry.ID, StoryRevision: doc.Revision,
		})
		if cerr != nil {
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-story-to-timeline@1", map[string]any{"ok": false, "error": cerr.Error(), "path": ref.SourcePath})
			} else {
				fmt.Fprintln(e.err, cerr)
			}
			return projectExitFor(cerr)
		}
		if _, werr := timeline.WriteRuntimeFile(info.Dir); werr != nil {
			fmt.Fprintln(e.err, werr)
			return ExitError
		}
		res, perr := story.ProjectToTimeline(doc, info.Dir, story.ToTimelineOptions{
			Width: *width, Height: *height, FPS: *fps, DefaultShotSeconds: *shotSeconds,
			Force: true, BaseDir: filepath.Dir(ref.SourcePath), Refs: *refs,
		})
		if perr != nil {
			_, _ = project.RemoveTimeline(p.Root, info.ID)
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-story-to-timeline@1", map[string]any{"ok": false, "error": perr.Error(), "path": ref.SourcePath})
			} else {
				fmt.Fprintln(e.err, perr)
			}
			return ExitError
		}
		if fresh, lerr := project.Load(p.Root); lerr == nil {
			for _, tli := range fresh.Info().Timelines {
				if tli.ID == info.ID {
					info = tli
					break
				}
			}
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-to-timeline@1", map[string]any{
				"ok": true, "project": p.Manifest.Name, "storyId": ref.Entry.ID, "story": ref.Entry.Name,
				"path": ref.SourcePath, "timeline": info, "timelineId": info.ID, "out": res.Path, "result": res,
			})
			return ExitOK
		}
		fmt.Fprintf(e.out, "created timeline %s (%q) in project %q from story %s · %d cards · %d captions · %d markers · %.2fs · %dx%d@%g (revision %d)\n",
			info.ID, info.Name, p.Manifest.Name, ref.Entry.Name, res.Cards, res.Captions, res.Markers, res.Duration, res.Width, res.Height, res.FPS, res.Revision)
		fmt.Fprintf(e.out, "open: %s\n", res.Path)
		return ExitOK
	}
	if len(rest) != 1 || strings.TrimSpace(*out) == "" {
		fmt.Fprintln(e.err, "usage: vivat story to-timeline --project <project> --story <id|name> [--name <timeline>] [--width 1080] [--height 1920] [--fps 30] [--shot-seconds 2] [--refs auto|off] [--json]\n       vivat story to-timeline <dir|script.xml> --out <timeline-dir> [--width 1080] [--height 1920] [--fps 30] [--shot-seconds 2] [--refs auto|off] [--force] [--json]")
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
			_ = writeJSON(e.out, "vivat.cli-story-to-timeline@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	res, err := story.ProjectToTimeline(doc, *out, story.ToTimelineOptions{
		Width: *width, Height: *height, FPS: *fps, DefaultShotSeconds: *shotSeconds, Force: *force,
		BaseDir: filepath.Dir(file), Refs: *refs,
	})
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-to-timeline@1", map[string]any{"ok": false, "error": err.Error(), "path": file, "out": *out})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-to-timeline@1", map[string]any{
			"ok": true, "path": file, "out": res.Path, "result": res,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "wrote %s · %d cards · %d captions · %d markers · %.2fs · %dx%d@%g (revision %d)\n",
		res.Path, res.Cards, res.Captions, res.Markers, res.Duration, res.Width, res.Height, res.FPS, res.Revision)
	fmt.Fprintf(e.out, "next: vivat timeline check %s\n", *out)
	return ExitOK
}

func storySimulate(e *env, args []string) int {
	fs := newFlagSet("story simulate")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story simulate <dir|script.xml> [--json]")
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
			_ = writeJSON(e.out, "vivat.cli-story-simulate@1", map[string]any{"ok": false, "error": err.Error(), "path": file})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	report := story.Simulate(doc)
	errs, warns := report.IssueCounts()
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-simulate@1", map[string]any{
			"ok": report.OK, "path": file, "name": report.Name, "revision": report.Revision,
			"flags": report.Flags, "beats": report.Beats, "reachable": report.Reachable, "unreachable": report.Unreachable,
			"initial": report.Initial, "final": report.Final, "arcs": report.Arcs, "errors": errs, "warnings": warns,
			"issues": report.Issues, "steps": report.Steps,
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
	fmt.Fprintf(e.out, "%s %s · %d beats (%d reachable, %d unreachable) · flags [%s] → [%s]\n",
		status, file, report.Beats, report.Reachable, report.Unreachable,
		strings.Join(report.Initial, ","), strings.Join(report.Final, ","))
	for _, step := range report.Steps {
		mark := "✓"
		if !step.Met {
			mark = "✗"
		}
		line := fmt.Sprintf("  %s %s/%s", mark, step.Scene, step.Beat)
		if len(step.When) > 0 {
			line += " when " + strings.Join(step.When, ",")
		}
		if len(step.Unmet) > 0 {
			line += " unmet " + strings.Join(step.Unmet, ",")
		}
		if len(step.Applied) > 0 {
			line += " → " + strings.Join(step.Applied, " ")
		}
		fmt.Fprintln(e.out, line)
	}
	for _, arc := range report.Arcs {
		fmt.Fprintf(e.out, "  arc %s (%s): %d/%d turns changed\n", arc.ID, arc.Character, arc.Changed, arc.Total)
		for _, tn := range arc.Turns {
			mark := "✓"
			if !tn.Changed {
				mark = "✗"
			}
			line := fmt.Sprintf("    %s %s", mark, tn.Beat)
			if len(tn.Reasons) > 0 {
				line += " · " + strings.Join(tn.Reasons, " · ")
			}
			if !tn.Changed {
				line += " (idle)"
			}
			fmt.Fprintln(e.out, line)
		}
	}
	for _, issue := range report.Issues {
		fmt.Fprintf(e.out, "  %s %s: %s\n", issue.Severity, issue.Code, issue.Message)
	}
	if !report.OK {
		return ExitError
	}
	return ExitOK
}
