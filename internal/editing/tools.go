package editing

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/story"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// toolOutcome is the structured result of one internal tool call.
type toolOutcome struct {
	ok              bool
	result          map[string]any
	applied         int
	revision        int
	check           *timeline.CheckReport
	timelinePath    string
	createdTimeline bool
	exportAssets    []assets.Asset
	summary         string
	errMsg          string
}

func (o toolOutcome) errText() string {
	if o.errMsg != "" {
		return o.errMsg
	}
	if o.result != nil {
		if s, ok := o.result["error"].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return "tool call failed"
}

func (o toolOutcome) observation() string {
	if o.result == nil {
		if o.ok {
			return `{"ok":true}`
		}
		return mustJSON(map[string]any{"ok": false, "error": o.errText()})
	}
	return truncateText(mustJSON(o.result), maxObservationChars)
}

func errorOutcome(format string, args ...any) toolOutcome {
	msg := fmt.Sprintf(format, args...)
	return toolOutcome{ok: false, result: map[string]any{"ok": false, "error": msg}, errMsg: msg}
}

func buildSystemPrompt() string {
	ops := []string{}
	if raw, ok := timeline.Vocabulary()["ops"].([]string); ok {
		ops = raw
	}
	var b strings.Builder
	b.WriteString(`You are vivat's timeline editing workflow (vivat_editing). You work inside ONE vivat project and can edit ANY of its timelines. The user prompt lists the project's timelines and the current active timeline state.

Return EXACTLY ONE JSON object per turn, with no markdown fences and no prose around it:
- To call a tool: {"tool":"<tool_name>","args":{...}}
- To finish: {"final":{"summary":"<short summary of what you did or why you stopped>"}}

Rules:
- Work only through the tools. There is no shell, no arbitrary filesystem access and no persistent memory.
- This is a multi-timeline project: call timeline_list to see all timelines. Timeline tools operate on the active timeline by default; pass "timeline":"<timeline id|name>" to any timeline tool (state/read/at/refs/grep/apply/check) to operate another timeline in the same project. timeline_create makes a new timeline in the project and makes it active.
- Read the current timeline state before editing and use ids/revisions from that state.
- Before using an operation you are unsure about, call timeline_ops with its op name to see its exact fields, constraints and example.
- Apply edits in atomic batches with timeline_apply. Pass expected_revision from the latest state/apply result for that timeline. If an apply fails, read the error and correct the ops.
- After editing, run timeline_check on the edited timeline(s). If it reports errors, fix them before finishing.
- Do not claim edits you did not apply via timeline_apply. Do not invent source paths or asset ids not present in the state, the task, the user's prompt or the provided media list.
- Prefer the smallest set of operations that satisfies the task. If the task is ambiguous or impossible, finish with a final summary explaining what is missing.
- Story & shots: call story_list / story_show to understand the project's stories. shots_board shows the shot list and takes; shots_create initializes the ledger; shots_produce generates a take for a shot from its derived requirement (video or image) — the generated assets come back as assetIds and the job is tagged so shots_board lists it as a take; shots_apply selects/approves takes or edits the ledger. Place generated or selected shot assets on a timeline with timeline_apply (src asset:<id>). When a story changes, story_list flags timelines whose storyRevision is stale; call timeline_reproject to refresh a linked timeline from the story and its shots ledger (force=true also refreshes after shots selection changes). When the cut is ready, use timeline_export to render the finished media file (it is also stored as a library asset).
- Understand your material before cutting: call recording for metadata / motion analysis / beats / loudness, understand for high-level visual or audio understanding of a media ref, transcribe (ASR) for speech/timing/subtitles, and tts for voiceover or generated audio. For dubbing, transcribe the source first, write matching lines, synthesize them with tts (voice/language), then place audio clips and subtitles with timeline_apply so timing matches; use beats/loudness when syncing cuts or music.
- Keep summaries concise and in the language of the user's task.

Available tools:
- timeline_list: {} — list every timeline in this project (id, name, path, order, active flag).
- timeline_create: {"name?":"<new timeline name>","width?":1920,"height?":1080,"fps?":30,"story?":"<story id|name>","story_revision?":N} — create a new timeline in this project and make it the active timeline; pass story to link it to a story (defaults to the story's current revision).
- timeline_state: {"timeline?":"<id|name>","track?":"<track id|index>","kind?":"video|audio|image|caption|text|graphics","from?":0,"to?":0,"limit?":0,"no_text?":false} — read tracks/clips/overlays/masks/markers with ids and revision. Use filters on long timelines.
- timeline_read: {"timeline?":"<id|name>","id":"<clip|overlay|track|marker id>"} — full details of one entity.
- timeline_at: {"timeline?":"<id|name>","at":12.5} — what plays at a time in seconds.
- timeline_refs: {"timeline?":"<id|name>","id":"<entity id|asset:<id>|src substring>"} — find where an entity/source is used.
- timeline_grep: {"timeline?":"<id|name>","pattern":"<literal text>","what?":"clip|overlay|marker|track","case_sensitive?":false,"limit?":50} — search overlay/caption text, sources, generation payloads, marker names and ids.
- timeline_ops: {"op?":"<op name>"} — list TLML op names, or return the full field/example documentation for one or more ops (ops: ["add_clip", ...]).
- timeline_apply: {"timeline?":"<id|name>","ops":[{"op":"..."}, ...],"expected_revision":N,"label?":"..."} — atomically apply 1-50 operations to that timeline, bump its revision and write the file. On failure nothing is written.
- timeline_check: {"timeline?":"<id|name>"} — validate that timeline (parse issues, overlaps, missing sources/fonts, masks, etc.). Returns {ok, check:{ok, issues, ...}}.
- recording: {"action":"probe|analyze|beats|loudness|extract_audio","media":"<asset:<id>|local path>","from?":0,"to?":0,"fps?":2,"threshold?":0.3,"max_samples?":600,"max_edge?":256,"bucket?":0.02,"sensitivity?":0.5,"save?":false} — local media inspection/analysis: probe container metadata; analyze measured picture-change windows (cut candidates); beats tempo grid; loudness (LUFS / true peak); extract_audio to MP3 (save=true stores it as an asset).
- understand: {"media":"<asset:<id>|local path|timeline path|array of images>","prompt?":"<question>","instructions?":"...","mode?":"auto|native-video|frames-audio|audio|frames|transcript|transcript-frames","sampling?":"auto|timeline|changes","fps?":2,"from?":0,"to?":0,"frames?":0-24|"off","audio?":true,"max_edge?":768,"provider?":"...","model?":"...","thread?":"uth-..."} — high-level media understanding (vision/audio model with locally prepared evidence); returns text/facts/route/thread. Use it to understand visual content, topics, shots, on-screen text or audio before deciding cuts.
- transcribe: {"media":"<asset:<id>|local audio/video path>","provider?":"...","model?":"...","language?":"zh","extra?":{...}} — speech-to-text (ASR; uses configured transcription model or local ASR); returns text plus timed cues [{start,end,text}] and inline srt that timeline_apply add_subtitles accepts directly.
- voices: {"family?":"tts-2.0|tts-3.0","search?":"<text>"} — list preset TTS voice IDs (id/name/language/tags) to choose a voice for tts.
- tts: {"text?":"<text to speak>","prompt?":"<audio prompt/text>","voice?":"<voice id>","language?":"zh","instructions?":"...","speed?":1,"duration?":0,"provider?":"...","model?":"...","extra?":{...},"provider_options?":{...}} — synthesize voiceover/speech or other audio with the configured audio model; returns stored audio assets (assetIds/assets) to place on an audio track via timeline_apply add_clip (src asset:<id>, at, for).
- generate: {"capability":"image|video|audio","prompt":"...","provider?":"...","model?":"...","aspect_ratio?":"16:9","resolution?":"720p","duration?":5,"count?":1,"mode?":"...","image_refs?":["<asset:<id>|local path|first_frame=...>"],"video_refs?":[],"audio_refs?":[],"generate_audio?":true,"watermark?":false,"provider_options?":{},"extra?":{},"dry_run?":false} — generate images, video or audio with the configured model; returns stored assets (assetIds/assets) for timeline_apply. generate_image / generate_video are capability shortcuts; generate_audio is an alias of tts.
- story_list: {} — list the project's stories (id, name, path, revision, form) and the timelines linked to each story, with stale flags when a timeline's storyRevision differs from the story's current revision.
- story_show: {"story?":"<story id|name>","depth?":"scene|beat","scene?":"<scene/beat id>","from?":1,"limit?":200,"seconds?":false} — read a story's outline (scenes, beats, counts, cast); defaults to the active timeline's story or the only story.
- shots_board: {"story?":"<id|name>","block?":"<shot block id>","from?":1,"limit?":0} — show the shots ledger board and generated takes (status, selected, approved, stale, inflight/failed), or one shot's requirement/detail when block is given.
- shots_create: {"story?":"<id|name>","name?":"...","force?":false} — create the shots ledger (shots.xml) beside the story script.
- shots_apply: {"story?":"<id|name>","ops":[{"op":"update_shot","block":"s1","selected":"asset:<id>","approved":true}, ...],"expected_revision":N,"dry_run?":false} — atomically update the shots ledger. Ops: set_meta, add_shot, update_shot (can set selected/approved/note/prompt/refs/provider/model/durationSec), remove_shot, add_take (block + asset or job), remove_take.
- timeline_reproject: {"timeline?":"<id|name>","story?":"<id|name>","refs?":"auto|off","shot_seconds?":2,"width?":0,"height?":0,"fps?":0,"force?":false} — re-project the linked story (and its shots.xml selections) onto this timeline, updating its storyRevision. If the timeline already reflects the current story revision it is skipped unless force=true (needed after changing shots selection). Returns counts/check.
- shots_produce: {"story?":"<id|name>","block":"<shot block id>","capability?":"video|image","prompt?":"...","provider?":"...","model?":"...","image_refs?":[],"aspect_ratio?":"...","resolution?":"...","dry_run?":false} — generate one take from a shot's derived requirement (story context, camera, style, refs). The job is tagged with shot metadata so shots_board lists it as a take; returns the generated assets to place on a timeline.
- import_media: {"path":"<local media path>","mime?":"..."} — import a local media file into the project's media scope; returns its handle asset:<id> (deduplicated by content) for timeline_apply. project_media: {} lists the project's imported media.
- timeline_export: {"timeline?":"<id|name>","timelines?":["<id|name>",...]|"all","all?":false,"container?":"mp4|webm|mp3|gif|webp","preset?":"project|vertical|vertical-lite|square|landscape|sticker|sticker-small","width?":1080,"height?":1920,"fps?":30,"bitrate?":6000,"quality?":"high","from?":0,"to?":0,"audio_only?":false,"transparent?":false,"loudness?":0,"out?":"<path>","save?":true,"dry_run?":false} — render one timeline (or a batch with timelines/all) to finished media files through the export pipeline, store each as a library asset (returned as asset / outputs) and optionally copy a single result to out. Batch export cannot use out. Use dry_run=true to validate settings without rendering.
`)
	b.WriteString("\nTLML op names: " + strings.Join(ops, ", ") + ".\n")
	b.WriteString("Timeline structure: tracks are ordered (later tracks paint above earlier); clips live on video/audio/image tracks; captions/text/graphics are overlay tracks. Times are seconds (float).\n")
	return b.String()
}

func (s *loopState) execTool(tool string, args map[string]any) (toolOutcome, error) {
	if args == nil {
		args = map[string]any{}
	}
	name := strings.ToLower(strings.TrimSpace(tool))
	name = strings.TrimPrefix(name, "timeline_")
	mediaOnly := name == "recording" || name == "record" || name == "understand" || name == "transcribe" || name == "asr" || name == "transcription" || name == "tts" || name == "audio" || name == "generate_audio" || name == "voiceover" || name == "voices" || name == "voice" ||
		name == "generate" || name == "generate_image" || name == "image" || name == "generate_video" || name == "video" ||
		name == "story_list" || name == "stories" || name == "story_show" || name == "story" ||
		name == "shots_board" || name == "shots" || name == "shots_create" || name == "shots_apply" || name == "shots_produce" ||
		name == "import_media" || name == "media_import" || name == "project_media" || name == "media_list"
	metaTools := name == "list" || name == "timelines" || name == "create" || name == "new" || name == "init" || name == "ops" || name == "op" || name == "vocabulary" || name == "ops_help"
	if s.target == "" && !mediaOnly && !metaTools {
		return errorOutcome("no active timeline; call timeline_list and pass timeline, or call timeline_create"), nil
	}
	switch name {
	case "list", "timelines":
		return s.toolTimelineList(args), nil
	case "create", "new", "init":
		return s.toolCreate(args), nil
	case "recording", "record":
		return s.toolRecording(args), nil
	case "understand":
		return s.toolUnderstand(args), nil
	case "transcribe", "asr", "transcription":
		return s.toolTranscribe(args), nil
	case "tts", "audio", "generate_audio", "voiceover":
		return s.toolTTS(args), nil
	case "voices", "voice":
		return s.toolVoices(args), nil
	case "generate":
		return s.toolGenerate(args, ""), nil
	case "generate_image", "image":
		return s.toolGenerate(args, "image"), nil
	case "generate_video", "video":
		return s.toolGenerate(args, "video"), nil
	case "story_list", "stories":
		return s.toolStoryList(args), nil
	case "story_show", "story":
		return s.toolStoryShow(args), nil
	case "shots_board", "shots":
		return s.toolShotsBoard(args), nil
	case "shots_create":
		return s.toolShotsCreate(args), nil
	case "shots_apply":
		return s.toolShotsApply(args), nil
	case "shots_produce":
		return s.toolShotsProduce(args), nil
	case "reproject", "reproject_story", "story_reproject":
		return s.toolTimelineReproject(args), nil
	case "import_media", "media_import":
		return s.toolImportMedia(args), nil
	case "project_media", "media_list":
		return s.toolProjectMedia(args), nil
	case "export":
		return s.toolExport(args), nil
	case "state", "get_state":
		return s.toolState(args), nil
	case "read":
		return s.toolRead(args), nil
	case "at":
		return s.toolAt(args), nil
	case "refs", "ref":
		return s.toolRefs(args), nil
	case "grep", "find":
		return s.toolGrep(args), nil
	case "ops", "op", "vocabulary", "ops_help":
		return s.toolOps(args), nil
	case "apply":
		return s.toolApply(args), nil
	case "check", "validate":
		return s.toolCheck(args), nil
	default:
		return errorOutcome("unknown tool %q (available: timeline_list, timeline_create, timeline_state, timeline_read, timeline_at, timeline_refs, timeline_grep, timeline_ops, timeline_apply, timeline_check, timeline_export, recording, understand, transcribe, tts, voices, generate, story_list, story_show, shots_board, shots_create, shots_apply, shots_produce)", tool), nil
	}
}

func (s *loopState) resolveToolTimeline(args map[string]any) (path, id, name string, err error) {
	if strings.TrimSpace(s.projectRoot) == "" {
		return "", "", "", fmt.Errorf("editing is not bound to a project")
	}
	p, lerr := project.Load(s.projectRoot)
	if lerr != nil {
		return "", "", "", lerr
	}
	sel := strings.TrimSpace(strArg(args, "timeline"))
	if sel == "" {
		sel = strings.TrimSpace(strArg(args, "timeline_id"))
	}
	var ref *project.TimelineRef
	if sel == "" {
		if s.timelineID != "" {
			if r, rerr := p.Timeline(s.timelineID); rerr == nil {
				ref = r
			}
		}
		if ref == nil {
			if r, rerr := p.Timeline(p.DefaultTimelineID()); rerr == nil {
				ref = r
			}
		}
		if ref == nil {
			return "", "", "", fmt.Errorf("project %s has no timeline to operate on; call timeline_create first", p.Manifest.Name)
		}
	} else {
		r, rerr := p.TimelineByName(sel)
		if rerr != nil {
			return "", "", "", fmt.Errorf("%w (use timeline_list to see timelines in project %s)", rerr, p.Manifest.Name)
		}
		ref = r
	}
	s.target = absPath(ref.SourcePath)
	s.timelineID = ref.Entry.ID
	s.timelineName = ref.Entry.Name
	return s.target, ref.Entry.ID, ref.Entry.Name, nil
}

func (s *loopState) toolTimelineList(args map[string]any) toolOutcome {
	if strings.TrimSpace(s.projectRoot) == "" {
		return errorOutcome("editing is not bound to a project")
	}
	p, err := project.Load(s.projectRoot)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	list := make([]map[string]any, 0, len(p.Manifest.Timelines))
	for _, e := range p.Manifest.Timelines {
		path := e.Path
		rev := 0
		if src, serr := p.Timeline(e.ID); serr == nil {
			path = src.SourcePath
			if r, ok := fileRevision(src.SourcePath); ok {
				rev = r
			}
		}
		list = append(list, map[string]any{
			"id": e.ID, "name": e.Name, "path": path, "order": e.Order, "revision": rev,
			"active": e.ID == s.timelineID, "storyId": e.StoryID, "storyRevision": e.StoryRevision,
		})
	}
	active := map[string]any{"id": s.timelineID, "name": s.timelineName, "path": s.target}
	return toolOutcome{ok: true, result: map[string]any{
		"ok": true, "project": p.Manifest.Name, "active": active, "count": len(list), "timelines": list,
	}, revision: s.activeRevision(), summary: fmt.Sprintf("project %s has %d timeline(s); active %s", p.Manifest.Name, len(list), s.timelineName)}
}

func (s *loopState) activeRevision() int {
	if s.target == "" {
		return 0
	}
	rev, _ := fileRevision(s.target)
	return rev
}

func (s *loopState) toolCreate(args map[string]any) toolOutcome {
	if s.projectRoot == "" {
		return errorOutcome("timeline_create requires a project context")
	}
	opts := s.createOpts
	if w, ok := intArgOK(args, "width"); ok && w > 0 {
		opts.Width = w
	}
	if h, ok := intArgOK(args, "height"); ok && h > 0 {
		opts.Height = h
	}
	if f := floatArg(args, "fps", 0); f > 0 {
		opts.FPS = f
	}
	name := strings.TrimSpace(strArg(args, "name"))
	storySel := strings.TrimSpace(strArg(args, "story"))
	if storySel == "" {
		storySel = strings.TrimSpace(strArg(args, "story_id"))
	}
	if storySel != "" {
		p, perr := project.Load(s.projectRoot)
		if perr != nil {
			return errorOutcome("%s", perr.Error())
		}
		ref, serr := p.Story(storySel)
		if serr != nil {
			return errorOutcome("%s", serr.Error())
		}
		opts.StoryID = ref.Entry.ID
		if rev, ok := intArgOK(args, "story_revision"); ok {
			opts.StoryRevision = rev
		} else if doc, derr := story.LoadFile(ref.SourcePath); derr == nil {
			opts.StoryRevision = doc.Revision
		}
	}
	info, err := project.CreateTimeline(s.projectRoot, name, opts)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	warning := ""
	if _, werr := timeline.WriteRuntimeFile(info.Dir); werr != nil {
		warning = "runtime file: " + werr.Error()
	}
	abs := absPath(info.Path)
	s.target = abs
	s.timelineID = info.ID
	s.timelineName = info.Name
	s.created = true
	payload := map[string]any{
		"ok": true, "project": s.projectName, "id": info.ID, "name": info.Name,
		"timelineId": info.ID, "path": abs, "dir": info.Dir, "revision": info.Revision,
		"width": info.Width, "height": info.Height, "fps": info.FPS,
	}
	if info.StoryID != "" {
		payload["storyId"] = info.StoryID
		payload["storyRevision"] = info.StoryRevision
	}
	if warning != "" {
		payload["warning"] = warning
	}
	return toolOutcome{ok: true, result: payload, revision: info.Revision, timelinePath: abs, createdTimeline: true, summary: fmt.Sprintf("created timeline %q (%s) in project %s (revision %d); it is now active", info.Name, info.ID, s.projectName, info.Revision)}
}

func (s *loopState) toolState(args map[string]any) toolOutcome {
	tpath, _, tname, terr := s.resolveToolTimeline(args)
	if terr != nil {
		return errorOutcome("%s", terr.Error())
	}
	doc, warnings, err := timeline.Load(tpath)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	sum, err := doc.SummaryWithOptions(timeline.SummaryOptions{
		Track:  strArg(args, "track"),
		Kind:   strArg(args, "kind"),
		From:   floatArg(args, "from", 0),
		To:     floatArg(args, "to", 0),
		Limit:  intArg(args, "limit"),
		NoText: boolArg(args, "no_text"),
	})
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	fields := toMap(sum)
	fields["ok"] = true
	if len(warnings) > 0 {
		fields["warnings"] = warnings
	}
	fields["timeline"] = map[string]any{"id": s.timelineID, "name": tname, "path": tpath}
	return toolOutcome{ok: true, result: fields, revision: doc.Revision, summary: fmt.Sprintf("state of %q revision %d (%d tracks, %d clips, %d overlays)", tname, doc.Revision, len(doc.Tracks), len(sum.Clips), len(sum.Overlays))}
}

func (s *loopState) toolRead(args map[string]any) toolOutcome {
	id := strings.TrimSpace(strArg(args, "id"))
	if id == "" {
		return errorOutcome("timeline_read requires id (a clip, overlay, track or marker id from state)")
	}
	tpath, _, _, terr := s.resolveToolTimeline(args)
	if terr != nil {
		return errorOutcome("%s", terr.Error())
	}
	doc, _, err := timeline.Load(tpath)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	view, err := timeline.ReadEntity(doc, id)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	return toolOutcome{ok: true, result: map[string]any{"ok": true, "result": view}, revision: doc.Revision, summary: "read " + id}
}

func (s *loopState) toolAt(args map[string]any) toolOutcome {
	t := floatArg(args, "at", -1)
	if t < 0 {
		return errorOutcome("timeline_at requires at (timeline time in seconds, >= 0)")
	}
	tpath, _, _, terr := s.resolveToolTimeline(args)
	if terr != nil {
		return errorOutcome("%s", terr.Error())
	}
	doc, _, err := timeline.Load(tpath)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	res, err := timeline.ItemsAt(doc, t)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	return toolOutcome{ok: true, result: map[string]any{"ok": true, "result": res}, revision: doc.Revision, summary: fmt.Sprintf("at %.2fs: %d items", t, len(res.Items))}
}

func (s *loopState) toolRefs(args map[string]any) toolOutcome {
	target := strings.TrimSpace(strArg(args, "id"))
	if target == "" {
		target = strings.TrimSpace(strArg(args, "target"))
	}
	if target == "" {
		target = strings.TrimSpace(strArg(args, "ref"))
	}
	if target == "" {
		return errorOutcome("timeline_refs requires id (an entity id, asset:<id>, or source path fragment)")
	}
	tpath, _, _, terr := s.resolveToolTimeline(args)
	if terr != nil {
		return errorOutcome("%s", terr.Error())
	}
	doc, _, err := timeline.Load(tpath)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	res, err := timeline.BuildTimelineRefs(doc, target)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	return toolOutcome{ok: true, result: map[string]any{"ok": true, "result": res}, revision: doc.Revision, summary: fmt.Sprintf("refs %s: %d matches", target, len(res.Refs))}
}

func (s *loopState) toolGrep(args map[string]any) toolOutcome {
	pattern := strings.TrimSpace(strArg(args, "pattern"))
	if pattern == "" {
		return errorOutcome("timeline_grep requires pattern")
	}
	tpath, _, _, terr := s.resolveToolTimeline(args)
	if terr != nil {
		return errorOutcome("%s", terr.Error())
	}
	doc, _, err := timeline.Load(tpath)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	what := strArg(args, "what")
	if what == "" {
		what = strArg(args, "kind")
	}
	res, err := timeline.GrepTimeline(doc, timeline.TimelineGrepOptions{
		Pattern: pattern, Kind: what, CaseSensitive: boolArg(args, "case_sensitive"), Limit: intArg(args, "limit"),
	})
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	return toolOutcome{ok: true, result: map[string]any{"ok": true, "result": res}, revision: doc.Revision, summary: fmt.Sprintf("grep %q: %d matches", pattern, len(res.Matches))}
}

func (s *loopState) toolOps(args map[string]any) toolOutcome {
	catalog := timeline.CommandCatalog()
	names := []string{}
	if raw, ok := timeline.Vocabulary()["ops"].([]string); ok {
		names = raw
	}
	filter := []string{}
	if op := strings.TrimSpace(strArg(args, "op")); op != "" {
		filter = append(filter, op)
	}
	if opList := stringListArg(args, "ops"); len(opList) > 0 {
		filter = append(filter, opList...)
	}
	if opList := stringListArg(args, "names"); len(opList) > 0 {
		filter = append(filter, opList...)
	}
	if len(filter) == 0 {
		return toolOutcome{ok: true, result: map[string]any{"ok": true, "ops": names}, summary: fmt.Sprintf("%d ops", len(names))}
	}
	want := map[string]bool{}
	for _, n := range filter {
		want[strings.TrimSpace(n)] = true
	}
	found := make([]map[string]any, 0, len(want))
	seen := map[string]bool{}
	for _, entry := range catalog {
		op, _ := entry["op"].(string)
		if want[op] && !seen[op] {
			found = append(found, entry)
			seen[op] = true
		}
	}
	missing := []string{}
	for n := range want {
		if n != "" && !seen[n] {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return errorOutcome("unknown op(s): %s (use timeline_ops without op to list valid names)", strings.Join(missing, ", "))
	}
	return toolOutcome{ok: true, result: map[string]any{"ok": true, "ops": found}, summary: fmt.Sprintf("docs for %d op(s)", len(found))}
}

func (s *loopState) toolApply(args map[string]any) toolOutcome {
	ops, err := opsFromArgs(args)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	if len(ops) == 0 {
		return errorOutcome("timeline_apply requires ops (a non-empty array of operation objects)")
	}
	tpath, tid, tname, terr := s.resolveToolTimeline(args)
	if terr != nil {
		return errorOutcome("%s", terr.Error())
	}
	file, _, err := timeline.ResolveSource(tpath)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	info, err := os.Stat(file)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	beforeBytes, err := os.ReadFile(file)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	doc, warnings, err := timeline.ParseTLML(string(beforeBytes))
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	if v, ok := intArgOK(args, "expected_revision"); ok && v != doc.Revision {
		return errorOutcome("revision conflict: timeline is at revision %d, expected %d (re-read timeline_state and retry)", doc.Revision, v)
	}
	applyOpts, closeHost := timeline.ApplyServices(filepath.Dir(file))
	defer closeHost()
	next, notes, err := timeline.ApplyWithOptions(doc, ops, applyOpts)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	next = timeline.QuantizeDocument(next)
	after := timeline.PrintTLML(next)
	diff := timeline.DiffLines(string(beforeBytes), after)
	if err := os.WriteFile(file, []byte(after), info.Mode().Perm()); err != nil {
		return errorOutcome("write timeline: %s", err.Error())
	}
	payload := map[string]any{
		"ok":               true,
		"path":             tpath,
		"timeline":         map[string]any{"id": tid, "name": tname, "path": tpath},
		"applied":          len(ops),
		"notes":            notes,
		"previousRevision": doc.Revision,
		"revision":         next.Revision,
		"written":          true,
		"changed":          diff != "",
		"createdIds":       timeline.CreatedIDsBetween(doc, next),
	}
	if len(warnings) > 0 {
		payload["warnings"] = warnings
	}
	if diff != "" {
		payload["diff"] = truncateText(diff, maxDiffChars)
	}
	if label := strings.TrimSpace(strArg(args, "label")); label != "" {
		payload["label"] = label
	}
	return toolOutcome{
		ok: true, result: payload, applied: len(ops), revision: next.Revision, timelinePath: tpath,
		summary: fmt.Sprintf("applied %d op(s) to %q: revision %d -> %d", len(ops), tname, doc.Revision, next.Revision),
	}
}

func (s *loopState) toolCheck(args map[string]any) toolOutcome {
	tpath, _, tname, terr := s.resolveToolTimeline(args)
	if terr != nil {
		return errorOutcome("%s", terr.Error())
	}
	report := timeline.CheckFile(tpath)
	if report == nil {
		return errorOutcome("timeline check failed")
	}
	cp := *report
	if len(cp.Issues) > 50 {
		cp.Issues = cp.Issues[:50]
	}
	payload := map[string]any{"ok": true, "check": cp}
	summary := fmt.Sprintf("check %q: ok=%v (%d issues)", tname, cp.OK, len(cp.Issues))
	return toolOutcome{ok: true, result: payload, revision: cp.Revision, check: &cp, timelinePath: tpath, summary: summary}
}

func opsFromArgs(args map[string]any) ([]timeline.Op, error) {
	raw, ok := args["ops"]
	if !ok || raw == nil {
		return nil, fmt.Errorf("ops is required (array of operation objects)")
	}
	return decodeOps(raw)
}

func decodeOps(raw any) ([]timeline.Op, error) {
	switch v := raw.(type) {
	case []any:
		out := make([]timeline.Op, 0, len(v))
		for i, item := range v {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("ops[%d] is not an object", i)
			}
			out = append(out, timeline.Op(m))
		}
		return out, nil
	case []map[string]any:
		out := make([]timeline.Op, 0, len(v))
		for _, m := range v {
			out = append(out, timeline.Op(m))
		}
		return out, nil
	case map[string]any:
		if inner, ok := v["ops"]; ok {
			return decodeOps(inner)
		}
		if _, ok := v["op"].(string); ok {
			return []timeline.Op{timeline.Op(v)}, nil
		}
		return nil, fmt.Errorf("ops object must be {\"ops\":[...]} or a single {\"op\":...} object")
	default:
		return nil, fmt.Errorf("ops must be an array of operation objects")
	}
}

func toMap(v any) map[string]any {
	out := map[string]any{}
	raw, err := json.Marshal(v)
	if err != nil {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func strArg(args map[string]any, key string) string {
	s, _ := args[key].(string)
	return strings.TrimSpace(s)
}

func boolArg(args map[string]any, key string) bool {
	b, _ := args[key].(bool)
	return b
}

func floatArg(args map[string]any, key string, def float64) float64 {
	switch v := args[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case json.Number:
		if f, err := v.Float64(); err == nil {
			return f
		}
	}
	return def
}

func intArg(args map[string]any, key string) int {
	v, _ := intArgOK(args, key)
	return v
}

func intArgOK(args map[string]any, key string) (int, bool) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return 0, false
	}
	f, ok2 := raw.(float64)
	if ok2 {
		return int(f), true
	}
	if n, ok := raw.(int); ok {
		return n, true
	}
	if n, ok := raw.(json.Number); ok {
		if f, err := n.Float64(); err == nil {
			return int(f), true
		}
	}
	return 0, false
}

func stringListArg(args map[string]any, key string) []string {
	raw, ok := args[key]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return nil
		}
		return []string{strings.TrimSpace(v)}
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	}
	return nil
}

func checkSummaryJSON(report *timeline.CheckReport) string {
	if report == nil {
		return "{}"
	}
	cp := *report
	if len(cp.Issues) > 20 {
		cp.Issues = cp.Issues[:20]
	}
	return mustJSON(cp)
}
