// Package toolbox defines vivat's MCP tool catalog and the pack (toolset)
// model: every tool belongs to exactly one core pack; composite packs bundle
// core packs; platforms (cli / mcp / webui) pick a default pack list.
package toolbox

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Tool is one MCP tool definition.
type Tool struct {
	Name         string         `json:"name"`
	Pack         string         `json:"pack"`
	Title        string         `json:"title,omitempty"`
	Description  string         `json:"description"`
	InputSchema  map[string]any `json:"inputSchema"`
	WritesConfig bool           `json:"writesConfig,omitempty"`
	// Requires names an optional runtime capability ("browser") without which
	// the tool is not advertised (see Gate).
	Requires string `json:"requires,omitempty"`
	// Source is "builtin" for the embedded catalog and "plugin" for a tool
	// contributed by an installed plugin (empty is treated as builtin).
	Source string `json:"source,omitempty"`
	// Annotations are the MCP tool annotations advertised in tools/list
	// (readOnlyHint / destructiveHint / idempotentHint / openWorldHint).
	Annotations map[string]any `json:"annotations,omitempty"`
}

// hints builds the MCP tool annotations map for a builtin tool.
func hints(readOnly, destructive, idempotent, openWorld bool) map[string]any {
	return map[string]any{
		"readOnlyHint":    readOnly,
		"destructiveHint": destructive,
		"idempotentHint":  idempotent,
		"openWorldHint":   openWorld,
	}
}

type object = map[string]any

func schema(props object, required ...string) map[string]any {
	out := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func boolProp(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func intProp(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}
func arrOf(item string, desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": item}, "description": desc}
}

// Catalog returns the canonical tool list in fixed order.
func Catalog() []Tool {
	base := builtinCatalog()
	return append(base, pluginToolCatalog()...)
}

// builtinCatalog returns the embedded tool list in fixed order (no plugin
// contributions).
func builtinCatalog() []Tool {
	return []Tool{
		{
			Name:        "vivat_generate",
			Annotations: hints(false, false, false, true),
			Pack:        "generate",
			Title:       "Generate media",
			Description: "Run a generation request (image / video / audio / transcription / text) through a configured provider and return stored asset ids; text requests also return the model output in `text`; transcription returns timed segments and stores text + SRT assets by default (transcript_format: both|text|srt). " +
				"Inspect the model first with vivat_models (protocolParams, modes, mediaTransports, limitations, usageSkills); when usageSkills names a skill, load it with the `skill` tool — model/provider-specific usage (prompt conventions, required refs, provider_options/extra keys) lives there. " +
				"Non-dry-run calls run as a detached job and wait by default (background=true returns the job id immediately; vivat_task show/wait/resume/cancel manages it). dry_run=true returns the request plan without sending. " +
				"Modes: mode (auto | generate | reference | edit | extend ...) selects a protocol-declared selectable mode (vivat_models modes entries with selectable:true; defaultMode names the default) whose preset fills defaults (e.g. HappyWan edit → reference_task_type=edit, duration=-1, ratio=adaptive) and rejects conflicting explicit flags; non-selectable modes are request-derived pricing modes; reference limits/slot naming/roles are in referenceLimits/slotNaming/referenceRoles. Reference roles: image_refs/video_refs/audio_refs (CLI: --ref image= --ref video= --ref audio=, or --ref first_frame= etc.). " +
				"idempotency_key (or \"auto\") replays the same job for the same key + request and rejects a different request under that key. First/last-frame image-to-video: first_frame_ref / last_frame_ref (or image_refs prefixed first_frame= / last_frame=). timeout_seconds defaults to 1800. VIVAT_TRACE=1 (CLI --trace) records upstream JSONL (credentials redacted; media data URLs/base64 kept verbatim) to $VIVAT_HOME/traces/<job>.jsonl. meta attaches caller string metadata to the job record only (never sent upstream) — e.g. shot production tags {shot, script, requirement} so the job becomes a take (see vivat_story shots_* / shots_attach), or batch/scene tags for filtering with vivat_task list --meta.",
			InputSchema: schema(object{
				"capability":        map[string]any{"type": "string", "enum": []string{"image", "video", "audio", "transcription", "text"}, "description": "what to generate or ask"},
				"provider":          str("provider instance id (optional if model is <provider>://<model> or unambiguous)"),
				"model":             str("model id, or <provider>://<model>"),
				"action":            str("resolve a configured processing tool by media action (e.g. cutout, layer-decomposition, video-matte, video-enhance, video-depth); cannot be combined with provider/model; ambiguous or unconfigured actions return candidate ids or providers to configure"),
				"prompt":            str("prompt text (or transcript for transcription)"),
				"instructions":      str("system instructions (text capability, where the protocol supports it)"),
				"image_refs":        arrOf("string", "image references: local path | URL | asset:<id>; optional role prefix first_frame= / last_frame= / reference_image= sets the media role (e.g. first_frame=asset:<id>)"),
				"first_frame_ref":   str("first-frame image reference (local path | URL | asset:<id>); shorthand for an image_refs entry prefixed first_frame="),
				"last_frame_ref":    str("last-frame image reference (local path | URL | asset:<id>); shorthand for an image_refs entry prefixed last_frame="),
				"video_refs":        arrOf("string", "video references: local path | URL | asset:<id>"),
				"audio_refs":        arrOf("string", "audio references: local path | URL | asset:<id>"),
				"srt_refs":          arrOf("string", "subtitle references (SRT): local path | URL | asset:<id>"),
				"aspect_ratio":      str("aspect ratio (e.g. 16:9) or explicit pixel size (e.g. 1024x1024) for protocols whose size field accepts both"),
				"resolution":        str("resolution tier, e.g. 1K / 2K / 1080p (protocol-specific)"),
				"quality":           str("quality tier (protocol-specific)"),
				"duration":          intProp("duration in seconds (video/audio; -1 = smart duration where supported)"),
				"mode":              str("task mode (auto | generate | reference | edit | extend ...); protocol-declared selectable modes carry presets (e.g. edit fills reference_task_type=edit, duration=-1, ratio=adaptive) and reject conflicting flags; see vivat_models modes with selectable:true"),
				"count":             intProp("number of images"),
				"generate_audio":    boolProp("generate audio track (video); omit to use the protocol/upstream default, false disables explicitly"),
				"watermark":         boolProp("request provider watermark where supported (default false/off)"),
				"trace":             boolProp("record a redacted upstream HTTP trace JSONL for this job ($VIVAT_HOME/traces/<job>.jsonl; readable in WebUI Tasks → Trace)"),
				"mute_video_refs":   boolProp("strip audio from reference videos before sending (lossless remux; use when the reference video's original speech must not be reproduced)"),
				"provider_options":  map[string]any{"type": "object", "description": "provider-specific options: {<protocol-id>: {<key>: value}} (see vivat_models protocolParams / model usage skills)"},
				"image_parameters":  map[string]any{"type": "object", "description": "protocol-declared image options keyed by vivat_models imageParameters[].name (e.g. layerDecomposition, maxImages, layerSize, textRecognition, background, outputFormat); mapped through the protocol's imageParameters bindings"},
				"extra":             map[string]any{"type": "object", "description": "extra request fields (request.extra.*); nested objects are allowed (CLI --extra also accepts dotted keys like a.b=c); which keys a model reads is in vivat_models or its usage skill"},
				"meta":              map[string]any{"type": "object", "description": "job metadata key → string persisted on the task record (never sent to the provider); shot production passes {\"shot\":\"s1\",\"script\":\"<abs script.xml>\",\"requirement\":\"<fingerprint>\"} so shots.xml takes can be derived; filter tasks with vivat_task list meta={key:value}"},
				"dry_run":           boolProp("return the request plan without sending it"),
				"transcript_format": str("for transcription: artifacts to store — both (default: text asset + SRT asset), text (text asset only) or srt (SRT asset only)"),
				"idempotency_key":   str("local + upstream idempotency key: same key + request replays the existing job (7d); a different request under the same key is rejected; \"auto\" derives a stable key from the request content"),
				"background":        boolProp("return the running job id immediately instead of waiting"),
				"timeout_seconds":   map[string]any{"type": "number", "description": "upstream request timeout in seconds (default 1800 = 30m)"},
				"max_cost":          map[string]any{"type": "number", "description": "budget gate: refuse if the pre-call quote (high bound for estimated quotes) exceeds this amount in max_cost_currency (default: the user's primary currency, e.g. USD; active rates are USD-based and shown via `vivat price rates --json`; quotes in other pack currencies are converted; a missing rate fails closed); needs a complete quote from an installed price pack; dry_run returns plan.quote"},
				"max_cost_currency": str("optional currency code of max_cost (e.g. USD or CNY); omit to use the primary currency; lets a caller pin the budget currency regardless of local config"),
			}, "capability"),
		},
		{
			Name:        "vivat_understand",
			Annotations: hints(false, false, false, true),
			Pack:        "understand",
			Title:       "Understand media (high-level workflow)",
			Description: "One model answer about a recording or image, cloud-only (no local models, no masking). " +
				"vivat probes the media locally, picks a route from facts + configured model capabilities, prepares the evidence locally " +
				"(frames placed on locally measured picture-change windows plus even/fps filling, sampling as fallback; windowed audio, optional ASR transcript), then asks the configured vision/text " +
				"model. Frames: default grows with length (one per 3s, 6-24), explicit frames goes up to 24, fps 0.1-10 (measurement default 2 = 0.5s/sample) sets both density and measurement rate, identical consecutive frames are collapsed and reported (first+last kept); narrowing with from/to is a cheap way to get more detail. Local picture-change numbers (mad/hist/ssim/aligned/score) are passed as evidence, not cut labels; the model is asked to address strong windows (score>=0.60 or hist>=0.30) rather than silently answering \"no cuts\". When strong candidates exist (score>=0.60 or hist>=0.30), the result is marked preliminary (preliminary=true; text starts with \"Preliminary, unverified:\") and carries motionCandidates, needsFollowUp=true and followUps=[{fromMs,toMs,fps,frames}] (same shape/ms as suggestedFollowUp; understand from/to params take seconds, divide by 1000) as suggested checks — not a final cut count. Routes (auto order): frames-audio > audio > transcript-frames > frames > transcript; native video is opt-in via mode=native-video and never chosen by auto (providers often sample video at a fixed low fps); explicit mode=native-video sends the video file when the model declares video input, supports from/to via lossless trim, audio=false via lossless mute, maps fps to protocol request.videoFps (video parts also carry part.fps), and rejects sampling/frames options; an explicit mode " +
				"that does not fit is refused with the missing reasons (never silently downgraded). Model capabilities come from " +
				"models.capabilities.<provider>://<model> (inputs: text|image|audio|video, maxImages, audioMaxBytes, audioMaxMs); " +
				"per-model audio routes require audio in inputs. With no prompt a fresh call runs the structured replication analysis. " +
				"Prepared evidence (frames, extracted audio, remuxed video, transcript text) is cached by signature under $VIVAT_HOME/threads/prepared — cache files, never added to the asset library; each answer carries a thread handle — pass thread to continue or branch, and add media (with any media options) to read new media into the same thread as its next turn. " +
				"A timeline works as the subject too — pass timeline (a project timeline id/name; optionally project; also project/timeline, a unique timeline id/name in the project store, or a project name for its default timeline) or media=timeline:<id>, or a timeline path (folder holding index.tlml.html, or that file): frames are rendered and its sound mixed on the fly, no export needed. " +
				"Output: text + facts line + thread + evidence file paths (cache under $VIVAT_HOME/threads/prepared, never library assets; never media bytes).",
			InputSchema: schema(object{
				"media":           map[string]any{"oneOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "array", "items": map[string]any{"type": "string"}}}, "description": "media reference (asset:<id>, bare asset id, or local path), a timeline (prefer the timeline arg + optional project; also timeline:<id> or a folder/file path with index.tlml.html), or an array of up to maxImages image references (omit on a thread follow-up that only asks about what the thread already read)"},
				"project":         str("project name/id used to resolve timeline (a timeline id/name via the project store)"),
				"timeline":        str("timeline id/name as the subject instead of media (unique timeline id/name or project name, or project/timeline; project+timeline always disambiguates)"),
				"images":          arrOf("string", "multiple image references (asset:<id> or local path; videos/audio are one per call)"),
				"prompt":          str("question or task (default on fresh call: structured replication analysis); name the moment/detail you care about, or pass from/to for one stretch instead of describing it in prose"),
				"instructions":    str("extra system instructions"),
				"thread":          str("earlier answer handle (thread ...) to continue or branch from; add media (and media options) to read new media into the same thread; media options without media re-read the thread's recorded source (a thread that recorded none needs media)"),
				"mode":            map[string]any{"type": "string", "enum": []string{"auto", "native-video", "frames-audio", "audio", "frames", "transcript", "transcript-frames"}, "description": "route: default auto uses local frame/audio preparation; native-video is explicit opt-in only (sends the video file when the model declares video input, maps fps to provider video fps, refuses sampling/frames)"},
				"sampling":        map[string]any{"type": "string", "enum": []string{"auto", "timeline", "changes"}, "description": "fallback frame selection when local change measurement finds no strong window: auto (uniform under 60s, movement above), timeline (uniform), changes (movement-only frame selection, not cut detection); when change windows are measured, frames go on those windows (start/peak/end) plus even/fps filling"},
				"fps":             map[string]any{"type": "number", "description": "frames route density: one frame every 1/fps seconds (0.1-10, measurement default 2 = 0.5s/sample), also the local change measurement rate; without frames the ceiling grows to fit up to 24; ignored when the route reads no frames (audio, transcript, images); mode=native-video: provider-side sampling fps mapped to request.videoFps / video part fps (refuses sampling/frames)"},
				"from":            map[string]any{"type": "number", "description": "inspection window start seconds, decimals OK; both boundary moments are included (closed [from,to], unlike a half-open clip range); native-video: trimmed via lossless remux"},
				"to":              map[string]any{"type": "number", "description": "inspection window end seconds, decimals OK (omit = to the end); the closing moment is included (closed [from,to]); native-video: trimmed via lossless remux"},
				"frames":          map[string]any{"oneOf": []any{map[string]any{"type": "integer", "minimum": 0, "maximum": 24}, map[string]any{"type": "string", "enum": []string{"off", "auto"}}}, "description": "frame ceiling: omit/auto = grows with length (one per 3s, 6-24 frames); 0/off = ignore picture; explicit 1-24 for dense action/cuts"},
				"audio":           boolProp("use the soundtrack (default true; false ignores audio; native-video: soundtrack is stripped via lossless remux)"),
				"max_edge":        intProp("cap sampled frame size (default 768)"),
				"provider":        str("vision/text provider (default: models.defaults.text or provider defaults.text)"),
				"model":           str("vision/text model id, <provider>://<model>"),
				"asr_provider":    str("transcription provider (default: models.defaults.transcription)"),
				"asr_model":       str("transcription model id, <provider>://<model>"),
				"timeout_seconds": map[string]any{"type": "number", "description": "timeout per model call in seconds (default 1800 = 30m)"},
			}, "prompt"),
		},
		{
			Name:        "vivat_ask",
			Annotations: hints(false, false, false, true),
			Pack:        "ask",
			Title:       "Ask a secondary model (call_llm)",
			Description: "Invoke a secondary cloud text/vision model for focused subtasks: classification, structured extraction, per-frame prompt drafting, yes/no checks, or image Q&A. " +
				"Attach text files (files: path or {path,start_line,end_line}, UTF-8, bounded) and images (images: asset:<id> or local path, up to model maxImages); images are sent to the configured vision/text model, " +
				"text files are included in the prompt under -- filename -- headers. Results are text + a thread handle; pass thread to continue or branch (system prompt and provider/model are fixed per thread; " +
				"attachments remain in thread history and are replayed). Provider/model default to models.defaults.text. No media bytes are returned.",
			InputSchema: schema(object{
				"prompt":          str("prompt/instructions for the secondary model (required)"),
				"system":          str("system instructions (fixed per thread)"),
				"thread":          str("earlier answer handle (thread ...) to continue or branch from"),
				"images":          arrOf("string", "image attachments: asset:<id> or local path (repeatable)"),
				"files":           map[string]any{"type": "array", "items": map[string]any{"oneOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "object", "properties": map[string]any{"path": map[string]any{"type": "string"}, "start_line": map[string]any{"type": "integer"}, "end_line": map[string]any{"type": "integer"}}, "required": []string{"path"}}}}, "description": "text file attachments: path strings or {path, start_line, end_line} (1-based inclusive)"},
				"provider":        str("text provider (default: models.defaults.text)"),
				"model":           str("text model id, <provider>://<model>"),
				"timeout_seconds": map[string]any{"type": "number", "description": "timeout in seconds (default 1800 = 30m)"},
			}, "prompt"),
		},
		{
			Name:        "vivat_editing",
			Annotations: hints(false, true, false, false),
			Pack:        "editing",
			Title:       "Edit a timeline (bounded LLM workflow)",
			Description: "Bounded, project-scoped editing workflow (vivat_editing = the edit counterpart of vivat_understand): one session works inside ONE project and can read/edit ANY of its timelines. " +
				"The internal loop has timeline_list, timeline_create, timeline_state/read/at/refs/grep/ops/apply/check (every timeline tool accepts timeline = id/name; default = active timeline), applies atomic op batches (timeline_apply with expected_revision), validates with timeline_check and retries boundedly (max_steps, default 8, ceiling 16). " +
				"It also has internal media tools: recording (probe/analyze motion/beats/loudness/extract_audio), understand (vision/audio understanding of a media ref), transcribe (ASR with timed cues + SRT), tts (voiceover/audio synthesis, voices for preset voice IDs) — so it can understand source media and align cuts, subtitles and dubbing. " +
				"Target an existing project with project (project + timeline sets the initial active timeline; a missing timeline name creates that new timeline as active; project alone uses the project's default timeline as active and the loop may switch/create timelines via tools). " +
				"A path to a project-owned timeline is also accepted (it resolves the owning project). Media refs in `media` are exposed to the loop with local probe metadata so clips can be built from them. " +
				"The session belongs to the project and is persisted as JSONL under $VIVAT_HOME/projects/<project>/sessions/<session>/session.jsonl (user prompt, every tool step with args/result, assistant answer), so it syncs with the project bundle; each call returns `session` (and legacy `thread`); pass it with a new prompt to append another turn (project, media and provider/model are fixed per session; timelines can be switched inside the same project). " +
				"No shell, no arbitrary filesystem access, no external memory; there is no free-form chat runtime — only this bounded editing loop. " +
				"Output: ok/status, summary, session/thread, path/project/timeline, revision, applied ops, steps (tool calls and outcomes), checks (timeline.CheckReport), modelCalls, usage. " +
				"Stops with status=max_steps or check_failed (isError) when the budget is exhausted or validation still reports errors.",
			InputSchema: schema(object{
				"prompt":          str("natural-language editing instruction for the timeline (required)"),
				"path":            str("optional project-owned timeline path (resolves its owning project; standalone timeline files are rejected)"),
				"project":         str("existing project name/id that owns this editing session (required unless a project-owned timeline path is given)"),
				"timeline":        str("optional initial active timeline id/name inside project (a missing name creates a new timeline with that name); omit to start on the project's default timeline"),
				"media":           map[string]any{"oneOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "array", "items": map[string]any{"type": "string"}}}, "description": "media references exposed to the loop as editing material: asset:<id> or local path (repeatable); local probe metadata (duration/size/etc.) is included in the prompt and each ref is usable as a clip src"},
				"width":           intProp("width in pixels for a newly created timeline (default 1920)"),
				"height":          intProp("height in pixels for a newly created timeline (default 1080)"),
				"fps":             map[string]any{"type": "number", "description": "frame rate for a newly created timeline (default 30)"},
				"session":         str("existing editing session id to continue (appends to its session.jsonl); target, media and provider/model are inherited and fixed"),
				"thread":          str("legacy alias of session"),
				"provider":        str("text provider for the internal loop (default: models.defaults.text / provider defaults)"),
				"model":           str("text model id, <provider>://<model>"),
				"max_steps":       intProp("maximum model/tool loop steps (default 8, ceiling 16)"),
				"timeout_seconds": map[string]any{"type": "number", "description": "timeout per model call in seconds (default 1800)"},
			}, "prompt"),
		},
		{
			Name:        "vivat_recording",
			Annotations: hints(false, false, true, false),
			Pack:        "recording",
			Title:       "Inspect source recordings / media",
			Description: "Read-only source media inspection/analysis (no shell, no model): recording = look at a source, vivat_video = transform it. " +
				"action=probe returns container metadata (duration, size, fps, codec, audio) only (programmatic analysis stays in recording; understand routing lives in vivat_understand); " +
				"action=frames samples frames into a scratch directory (files only, NOT added to the asset library; save=true stores them as image assets with provenance instead): sampling=timeline (uniform across the window; every/fps or count, whole span kept when capped), changes (movement only, pixel threshold, samples ~3x finer; explicit changes never falls back), auto (uniform under 60s, movement above, falls back when too little moves; first+last always included by understand); options times[], count, every, fps, sampling, threshold, first, last, include_ends, from/to window, max_edge; " +
				"action=analyze measures picture change locally (no model) and returns JSON candidate windows. First-class fields: windowMs, peakMs, score, needsVerification, suggestedFollowUp. Heuristic labels heuristicType/hintOnly (and hintCuts) are hints only and can be wrong — not verdicts; top-level note repeats that. The analysis window includes both endpoints (closed: 0-4s at 5 fps = 21 samples), unlike a half-open clip range. For a closer look, e.g. inspect a candidate window with vivat_understand from/to at 8-10 fps; options fps (0.1-10, default 2 = 0.5s per sample), from/to window, max_samples (default 600, 10-1000), max_edge (default 256), threshold (default 0.3); the JSON also carries data timelines (numbers, no rendered image): colorTimeline (mean frame r/g/b/brightness, <=60 buckets), changeTimeline (strongest change per bucket, <=60) and audioEnergyTimeline (rms envelope 0..1, <=120 points, best-effort; [] when silent/unreadable); " +
				"action=sheet renders a contact sheet into a scratch PNG file by default (save=true stores a PNG asset); action=beats analyses tempo/beat grid; action=loudness measures the sound (ITU-R BS.1770-4 / EBU R128): integratedLufs, truePeakDbtp, samplePeakDbfs, maxMomentaryLufs, maxShortTermLufs, loudnessRangeLu (from/to select a window; null = silence). Frames/analyze/sheet/beats/loudness need the system Chromium render host (except image inputs/probe). " +
				"Legacy aliases kept for compatibility: action=audio and action=mute — prefer vivat_video action=extract_audio / action=mute.",
			InputSchema: schema(object{
				"action":          map[string]any{"type": "string", "enum": []string{"probe", "frames", "analyze", "sheet", "beats", "loudness", "audio", "mute"}, "description": "what to do (default probe); audio/mute are legacy aliases for vivat_video extract_audio/mute"},
				"media":           str("media reference: asset:<id>, bare asset id, or local path"),
				"times":           map[string]any{"type": "array", "items": map[string]any{"type": "number"}, "description": "for frames: explicit timestamps in seconds"},
				"count":           intProp("for frames: frame count when every/fps are not set (default 6, max 48)"),
				"every":           map[string]any{"type": "number", "description": "for frames/sheet: seconds between frames"},
				"fps":             map[string]any{"type": "number", "description": "for frames: one frame every 1/fps seconds (0.1-10), capped by count; for analyze: samples per second (0.1-10, default 2)"},
				"sampling":        map[string]any{"type": "string", "enum": []string{"auto", "timeline", "changes"}, "description": "for frames: sampling strategy (default timeline)"},
				"threshold":       map[string]any{"type": "number", "description": "for frames with sampling=changes: pixel change ratio (0,1] (default 0.01; smaller keeps more); for analyze: minimum event score (default 0.3; smaller reports more)"},
				"first":           boolProp("for frames: first frame only (with last: both ends only)"),
				"last":            boolProp("for frames: last frame only (with first: both ends only)"),
				"include_ends":    boolProp("for frames: always include the first and last frame of the window"),
				"save":            boolProp("for frames/sheet and the legacy audio/mute aliases: store the output in the asset library (default false: scratch files under $VIVAT_HOME/tmp, not in the library)"),
				"from":            map[string]any{"type": "number", "description": "for frames/sheet/audio/analyze: range start seconds"},
				"to":              map[string]any{"type": "number", "description": "for frames/sheet/audio/analyze: range end seconds (0 = to the end)"},
				"max_samples":     intProp("for analyze: ceiling on analysed samples (default 600, 10..1000)"),
				"max_edge":        intProp("for frames/analyze: cap the longest edge"),
				"columns":         intProp("for sheet: grid columns (default 4)"),
				"tile_width":      intProp("for sheet: tile longest edge (default 320)"),
				"bucket":          map[string]any{"type": "number", "description": "for beats: analysis bucket seconds (default 0.02)"},
				"sensitivity":     map[string]any{"type": "number", "description": "for beats: 0-1 (default 0.5)"},
				"container":       map[string]any{"type": "string", "enum": []string{"mp4", "webm"}, "description": "for mute: output container (default keeps the source container family)"},
				"timeout_seconds": map[string]any{"type": "number", "description": "per-step timeout in seconds"},
			}, "action", "media"),
		},
		{
			Name:        "vivat_video",
			Annotations: hints(false, false, true, false),
			Pack:        "video",
			Title:       "Transform a single video",
			Description: "Deterministic single-file media transforms (no timeline needed), no bytes returned. By default results are scratch files under $VIVAT_HOME/tmp — NOT added to the asset library; save=true stores the output as a library asset (asset id + blob path), out writes the file to a path instead: video = mutate a source file, vivat_recording = read/analyse it (actions probe/frames/analyze/sheet/beats). " +
				"action=probe is a convenience alias of vivat_recording probe (reads container metadata); " +
				"action=trim cuts [from, to] seconds: lossless packet-copy remux by default (fast, no quality loss; cuts snap to packet boundaries), or re-encoded via WebCodecs when render options are given or reencode=true; " +
				"action=split cuts at ascending `at` times (seconds) into consecutive videos (lossless remux by default, same reencode rule); " +
				"action=compress re-encodes with width/height (aspect preserved when one side is omitted), fps, bitrate (kbps) and quality (low|medium|high|very-high), container mp4|webm; " +
				"action=crop cuts a pixel rectangle x/y/w/h from the source frame, optional width/height resizes the cropped result; " +
				"action=mute removes the audio track losslessly (MediaBunny remux, no video re-encode); " +
				"action=extract_audio extracts the soundtrack (optional from/to window) as MP3. " +
				"All actions except probe need the system Chromium render host (see vivat browser status). Outputs default to scratch files (path returned, never added to the asset library); save=true stores the output as a library asset (asset id + blob path) — the reply carries path, dimensions and duration.",
			InputSchema: schema(object{
				"action":          map[string]any{"type": "string", "enum": []string{"probe", "trim", "split", "compress", "crop", "mute", "extract_audio"}, "description": "what to do"},
				"save":            boolProp("store the output in the asset library (default false: scratch file under $VIVAT_HOME/tmp, not in the library)"),
				"out":             str("write the result to this file path only (split: a directory of segment files); not added to the asset library unless save=true"),
				"media":           str("video reference: asset:<id>, bare asset id, or local path"),
				"from":            map[string]any{"type": "number", "description": "trim/extract_audio: window start in seconds"},
				"to":              map[string]any{"type": "number", "description": "trim/extract_audio: window end in seconds (0 = to the end)"},
				"at":              map[string]any{"type": "array", "items": map[string]any{"type": "number"}, "description": "split: ascending cut times in seconds"},
				"width":           intProp("compress/trim/split/crop: output width in pixels (aspect preserved when height omitted)"),
				"height":          intProp("compress/trim/split/crop: output height in pixels (aspect preserved when width omitted)"),
				"fps":             map[string]any{"type": "number", "description": "compress/trim/split: output frame rate (0 = source)"},
				"bitrate":         intProp("compress/trim/split: video bitrate in kbps"),
				"quality":         map[string]any{"type": "string", "enum": []string{"low", "medium", "high", "very-high"}, "description": "compress/trim/split: encoding quality"},
				"container":       map[string]any{"type": "string", "enum": []string{"mp4", "webm"}, "description": "output container (default: keep source container family; mp4 for compress when source is not WebM)"},
				"x":               intProp("crop: left edge in source pixels"),
				"y":               intProp("crop: top edge in source pixels"),
				"w":               intProp("crop: crop width in source pixels"),
				"h":               intProp("crop: crop height in source pixels"),
				"reencode":        boolProp("trim/split: force WebCodecs re-encode instead of the lossless packet-copy remux"),
				"timeout_seconds": map[string]any{"type": "number", "description": "whole operation timeout in seconds (default 1800)"},
			}, "action", "media"),
		},
		{
			Name:        "vivat_ocr",
			Annotations: hints(false, false, true, false),
			Pack:        "video",
			Title:       "Recognize subtitles / visible text (local OCR)",
			Description: "Local OCR for video or images. Returns timed text cues: hard-subtitle recognition by default (subtitle mode crops the bottom band; detailed mode reads the whole frame). Supports Simplified/Traditional Chinese, English, Japanese and 46 Latin-script languages (no Korean/Thai). " +
				"Outputs are drafts under $VIVAT_HOME/tmp by default and are NOT added to the asset library; out writes the subtitle file to a path only; save=true stores the SRT as a subtitle asset (Source.kind=ocr, Parent=source video asset). " +
				"Install the local OCR model with vivat_models action=install target=ocr; running it also requires a working local browser runtime (otherwise local OCR fails with install guidance). Video OCR is compute-heavy: GPU acceleration is used when available, otherwise it runs on CPU and can take a while, so lower fps/max_frames for long videos. " +
				"OCR never indexes automatically: run vivat_asset action=index (or the WebUI index button) afterwards; OCR cues become transcript records with engine=ocr at the cue start time and coexist with ASR engine=asr transcripts for the same video. " +
				"Sampling defaults: fps=2 (0.1-10), max_frames=1200, min_score=0.5, min_duration=0.4s, max_edge=960; use from/to for a window. Background scene text can be recognized as noise; subtitle mode + min_score/min_duration filter transitions.",
			InputSchema: schema(object{
				"media":           str("video/image reference: asset:<id>, bare asset id, or local path (required)"),
				"model":           str("local OCR model id (default: installed model)"),
				"mode":            map[string]any{"type": "string", "enum": []string{"subtitle", "detailed"}, "description": "subtitle (default: crop bottom band) | detailed (full frame visible text)"},
				"fps":             map[string]any{"type": "number", "description": "video sampling frames per second (0.1-10, default 2)"},
				"max_frames":      intProp("sampling ceiling (default 1200)"),
				"from":            map[string]any{"type": "number", "description": "window start in seconds"},
				"to":              map[string]any{"type": "number", "description": "window end in seconds (0 = to the end)"},
				"min_score":       map[string]any{"type": "number", "description": "drop OCR lines below this confidence (default 0.5)"},
				"min_duration":    map[string]any{"type": "number", "description": "drop cues shorter than this many seconds (default 0.4)"},
				"max_edge":        intProp("cap extracted frame longest edge (default 960)"),
				"format":          map[string]any{"type": "string", "enum": []string{"srt", "json", "text"}, "description": "output file format (default srt)"},
				"out":             str("write the subtitle file to this path only (not added to the library unless save=true)"),
				"save":            boolProp("store the SRT as a library subtitle asset (default false: draft file under $VIVAT_HOME/tmp)"),
				"timeout_seconds": map[string]any{"type": "number", "description": "run timeout in seconds (default 600)"},
			}, "media"),
		},
		{
			Name:        "vivat_image",
			Annotations: hints(false, false, true, true),
			Pack:        "image",
			Title:       "Inspect, transform and cut out images",
			Description: "Image operations on an asset or path (no bytes returned). By default results are scratch files under $VIVAT_HOME/tmp — NOT added to the asset library; save=true stores the result as a library asset (asset id + blob path), out writes it to a file path instead: " +
				"action=info reports dimensions/format/mime; resize (width/height; one side keeps aspect); thumbnail (max_edge); " +
				"crop (x/y/w/h); rotate (degrees multiple of 90); convert (format png|jpeg|gif, quality); Supports PNG/JPEG/GIF input. " +
				"action=cutout removes the background → transparent PNG (scratch file by default; save=true stores a library asset, out writes a file): engine=auto|local|online (default from config, else auto); local runs offline using the installed local cutout model (install with `vivat cutout install`): 512x512 analysis canvas, ~2GB peak memory, single concurrent, slower, and the whole image is resized into the square so >512px or extreme-aspect images lose edge detail — requires the local model and a browser runtime; use the online provider for those or final-quality output. online uses the configured provider with action cutout (provider+model pin the target). For solid-color backgrounds prefer timeline chroma key. Local cutout also supports contour (contour_color #RRGGBB, contour_size 1-100px) and crop_background (trim transparent margins). " +
				"Other toolkit image tools (e.g. layer-decomposition) are processing providers: configure them and call vivat_generate (capability image); vivat_models lists them with kind=processing.",
			InputSchema: schema(object{
				"action":          map[string]any{"type": "string", "enum": []string{"info", "resize", "thumbnail", "crop", "rotate", "convert", "cutout"}, "description": "what to do (default info)"},
				"save":            boolProp("store the result in the asset library (default false: scratch file or out path, not in the library)"),
				"out":             str("write the result to this file path only (not added to the asset library)"),
				"ref":             str("image reference: asset:<id>, bare asset id, or local path"),
				"engine":          str("cutout: auto | local | online (default from config cutout.engine, else auto)"),
				"local_model":     str("cutout: local model id (default from config or installed)"),
				"contour":         boolProp("cutout (local engine): draw a solid outline around the subject"),
				"contour_color":   str("cutout contour color #RRGGBB (default #FFFFFF)"),
				"contour_size":    intProp("cutout contour width in px 1-100 (default 10)"),
				"crop_background": boolProp("cutout (local engine): crop the output to the subject's alpha bounding box"),
				"provider":        str("cutout: online provider instance for engine=online"),
				"model":           str("cutout: online model id for engine=online"),
				"width":           intProp("resize: target width"),
				"height":          intProp("resize: target height"),
				"max_edge":        intProp("thumbnail/resize: longest edge"),
				"x":               intProp("crop: left"),
				"y":               intProp("crop: top"),
				"w":               intProp("crop: width (0 = to right edge)"),
				"h":               intProp("crop: height (0 = to bottom edge)"),
				"degrees":         intProp("rotate: clockwise degrees (90|180|270)"),
				"format":          str("convert: output format png|jpeg|gif (default keeps source)"),
				"quality":         intProp("jpeg quality 1-100 (default 85)"),
				"timeout_seconds": map[string]any{"type": "number", "description": "cutout: timeout in seconds (default 300)"},
			}, "ref"),
		},
		{
			Name:        "vivat_task",
			Annotations: hints(false, false, true, false),
			Pack:        "tasks",
			Title:       "Track tasks (generation, transcription, export, index)",
			Description: "Tasks are execution records (they own no files). List tasks (generation, transcription, embedding index, export via kind), show one record (status running|succeeded|failed|canceled|interrupted, stage, progress, remoteTaskId, provider/model, output asset ids, error) or block until a task finishes. Index tasks (kind=index) can be canceled; the index sync stops between batches. Export tasks live in the export-job store and appear in list with kind=export. Jobs record the upstream task id and a sanitized resume context, so action=resume keeps polling the same remote task after a restart or timeout (never re-creates it) and stores its result; action=cancel asks the provider to cancel the remote task (best effort) and marks the job canceled. action=wait blocks until the job reaches a terminal state or timeout_seconds elapses (default 1800s; the job keeps running on timeout). A running job whose process vanished is shown as interrupted. The job record also carries `quote` (pre-run cost estimate from local price packs), `billing` (cost computed from the provider usage after success) and `meta` (caller string metadata; list filters by meta key=value, e.g. {\"shot\":\"s1\"}).",
			InputSchema: schema(object{
				"action":                map[string]any{"type": "string", "enum": []string{"list", "show", "wait", "resume", "cancel", "prune"}, "description": "list, show, wait (block until finished), resume (continue polling a remote task), cancel, or prune finished tasks older than older_than (default 7d)"},
				"id":                    str("job id (show / wait / resume / cancel)"),
				"limit":                 intProp("for list: page size (default 20, max 200)"),
				"offset":                intProp("for list: number of newest tasks to skip (default 0)"),
				"kind":                  str("for list: task kind filter — all (default) | generate | index"),
				"since":                 str("for list: only tasks created at/after this time — RFC3339, YYYY-MM-DD, or a duration like 24h / 7d"),
				"meta":                  map[string]any{"type": "object", "description": "for list: only tasks whose job meta matches every key=value (e.g. {\"shot\":\"s1\"}); show returns task.meta"},
				"full":                  boolProp("for list: return complete job records instead of concise summaries"),
				"timeout_seconds":       map[string]any{"type": "number", "description": "for wait / resume: timeout in seconds (default 1800 = 30m)"},
				"poll_interval_seconds": map[string]any{"type": "number", "description": "for wait: how often to check the job record (default 1)"},
				"older_than":            str("for prune: remove finished tasks older than this age (e.g. 7d, 24h; default 7d)"),
				"dry_run":               boolProp("for prune: only count what would be removed"),
			}, "action"),
		},
		{
			Name:        "vivat_asset",
			Annotations: hints(false, true, false, false),
			Pack:        "assets",
			Title:       "Inspect, search and import assets",
			Description: "Local content-addressed asset library: action=add imports one or more local files (same streamed import as `vivat asset add`, deduplicated by content); action=list lists assets; action=search runs semantic search over the local embedding index: query text (query) or a reference image (image: asset:<id>|path, 以图搜图 / find similar) -> hits with kind image|frame|prompt|text|transcript, score, assetId, parent, snippet, atSec, keyword; min_score drops weak hits, hybrid=true fuses keyword search with vector hits; empty index error says to run action=index; action=index builds/syncs that index (local embedding model + WebGPU render host required: `vivat embed install`); indexing is explicit by default — installing the embedding model, uploading or generating assets does not start it unless the user opted in with config embed.autoIndex=true; action=show returns metadata (id, mediaType, mime, size, sha256, provenance); action=delete removes an asset and prunes its vector records; action=url uploads an asset blob to the configured object storage on demand (content-addressed, TTL-managed; works for any kind, including SRT subtitles and text) and returns its fetchable URL — e.g. an SRT link for a video dubbing / translation API. action=upload_hint (remote MCP only; filename, scope=asset|project|attachment, project for scope=project) returns a one-time upload URL and a curl hint: the remote agent uploads a local file itself over HTTP and then references the returned asset:<id> (MCP never carries base64/binary bytes); action=add accepts scope=asset (default, library) or scope=attachment (session attachment, staging until a session references it); action=url also accepts path/paths (local files materialized straight to fetchable URLs without importing them); action=promote (id) turns a project/attachment record into a library asset (same asset:<id> handle, kind flips). Imported assets are referenced as asset:<id> everywhere.",
			InputSchema: schema(object{
				"action":         map[string]any{"type": "string", "enum": []string{"add", "list", "search", "index", "show", "delete", "url", "upload_hint", "promote"}, "description": "add (import local files; scope=asset default | attachment), list, search (semantic query over the local embedding index), index (explicitly build/sync the embedding index — never automatic unless embed.autoIndex opted in), show, delete (remove asset + vector records), url (id → materialize an asset to a fetchable URL; path/paths → materialize local files directly without importing), upload_hint (remote MCP: one-time upload URL + curl hint for uploading a local file from the agent's machine), promote (id: project/attachment → library asset, handle unchanged)"},
				"scope":          str("for add/upload_hint/list: asset (library, default) | attachment | project | all (list: which scope to list; attachments that were used by a generation are kept until explicitly deleted)"),
				"filename":       str("for upload_hint: suggested file name for the curl hint"),
				"project":        str("for upload_hint with scope=project: project name or id"),
				"id":             str("asset id, e.g. asset_ab12cd34ef56 (show / delete / url)"),
				"path":           str("for add / url: local file path (add imports it; url materializes it to a fetchable URL without importing)"),
				"paths":          arrOf("string", "for add / url: multiple local file paths (add imports them; url materializes them to fetchable URLs without importing)"),
				"mime":           str("for add: MIME type override (default: sniffed / from extension)"),
				"query":          str("for search: natural-language query text"),
				"image":          str("for search: reference image (asset:<id> or local path) to find similar assets instead of a text query (以图搜图)"),
				"min_score":      map[string]any{"type": "number", "description": "for search: drop hits with similarity below this value (0-1)"},
				"hybrid":         boolProp("for search: fuse keyword search with vector hits (keyword boosts + keyword-only matches)"),
				"limit":          map[string]any{"type": "number", "description": "for search: max hits (default 10, max 50)"},
				"kind":           str("for search: comma-separated record kinds: image|frame|prompt|text|transcript|video|audio|all"),
				"kinds":          str("for index: comma-separated record kinds to embed (default all)"),
				"force":          boolProp("for index: re-embed every record"),
				"videos":         boolProp("for index: also sample frames from video assets (scratch files, never added to the library) as frame records carrying the video asset + timestamp"),
				"video_refs":     arrOf("string", "for index: limit/force video frame sampling to these video assets (id or source name; implies videos)"),
				"video_sampling": str("for index: video frame sampler timeline (default) | changes (motion-only frames) | auto"),
				"video_frames":   map[string]any{"type": "number", "description": "for index: fixed frames per video (default 0 = 1 fps + tail frame, capped at 12 frames)"},
			}, "action"),
		},
		{
			Name:        "vivat_models",
			Annotations: hints(false, false, true, true),
			Pack:        "models",
			Title:       "List models",
			Description: "List models on configured providers (each entry has id <provider>://<model>; pass id or provider+model to generation/understand/ask), plus localModels (installed local ASR/embedding/cutout/OCR models on this machine). action=install / action=remove manage a local model (target asr|embed|cutout|ocr, optional id; install downloads it — the embedding index is still never built automatically; OCR models never add assets automatically). Entries carry id, provider, model, capabilities, protocolParams (with arg hints), modes (id/label/description/constraints/selectable/preset + defaultMode), referenceInputs/referenceLimits/referenceRoles/slotNaming, audioOperations, actions, inputCaps, mediaTransports (upload|url|inline), publicUrlMaterialization, limitations and usageSkills (load with the `skill` tool). kind=processing entries are input-media tools (cutout, image quality enhancement, layer decomposition, video matte/enhance/depth, audio voice-separation), not generation models. Pass action=<media action> (cutout, image-enhance, video-matte, video-matte-portrait, video-matte-greenscreen, video-enhance, video-depth, voice-separate, audio-separate) to list configured candidates; when none are configured the response includes bundledProviders to configure.",
			InputSchema: schema(object{
				"action":     str("list (default) | install | remove — install/remove manage a local model (target asr|embed|cutout|ocr); for list, a media action name (cutout, image-enhance, video-matte, video-matte-portrait, video-matte-greenscreen, video-enhance, video-depth, voice-separate, audio-separate) filters configured candidates"),
				"target":     str("for action=install/remove: local model kind — asr | embed | cutout | ocr"),
				"id":         str("for action=install/remove: local model id (omit for the default model)"),
				"capability": str("filter by capability (image|video|audio|transcription|text)"),
				"model":      str("filter by model name or id (<provider>://<model>)"),
			}),
		},
		{
			Name:        "vivat_voices",
			Annotations: hints(true, false, true, false),
			Pack:        "models",
			Title:       "List preset voices",
			Description: "List embedded Doubao preset voice ids: tts-3.0 (doubao-seed-tts-3.0, pass as extra.audioVoice) and " +
				"tts-2.0 (seed-tts-2.0, extra.audioVoice; also the Seed Audio 1.5 speaker:// presets for providerOptions voice). " +
				"Filter by family and a case-insensitive substring over id, name, scene, language and tags. Cloned/custom voice ids also work and are not listed.",
			InputSchema: schema(object{
				"family": str("voice family: tts-2.0 | tts-3.0 (aliases: 2.0, 3.0, seed-audio-1.5); omit for both"),
				"search": str("case-insensitive substring over id, name, hint, scene, language, tags"),
			}),
		},
		{
			Name:         "vivat_config",
			Annotations:  hints(false, true, false, false),
			Pack:         "config",
			Title:        "Configure providers",
			Description:  "Inspect or edit vivat configuration: provider list/show/test/add/remove and config show. Writes require tools.allowConfig=true; secrets should be passed as key_env (environment variable name), not as literal keys.",
			WritesConfig: true,
			InputSchema: schema(object{
				"action": map[string]any{"type": "string",
					"enum":        []string{"config_show", "provider_list", "provider_show", "provider_test", "provider_add", "provider_remove"},
					"description": "what to do"},
				"id":            str("provider instance id"),
				"protocol":      str("protocol manifest id (for provider_add, defaults to id)"),
				"key_env":       str("name of an environment variable holding the API key (preferred over key)"),
				"key":           str("literal API key (avoid; visible in tool arguments)"),
				"base_url":      str("override provider base URL"),
				"models":        arrOf("string", "replace the provider's model allowlist"),
				"add_models":    arrOf("string", "add models to the allowlist"),
				"remove_models": arrOf("string", "remove models from the allowlist"),
				"headers":       map[string]any{"type": "object", "description": "extra headers"},
				"defaults":      map[string]any{"type": "object", "description": "capability -> default model"},
			}, "action"),
		},
		{
			Name:        "vivat_timeline",
			Annotations: hints(false, false, false, false),
			Pack:        "timeline",
			Title:       "Edit and render timelines",
			Description: "Work with one timeline: timelines live inside vivat projects under $VIVAT_HOME/projects/<project>/<timeline>. Target with path (an explicit timeline directory/source file, project/timeline, a unique timeline id/name, or a project name for its first/default timeline) or project + timeline (project name/id; see vivat_project). Pure actions (state, apply, srt_*, check, vocabulary, preview, probe, templates, fonts, components, fcpxml, jianying, jianying_otio, export status/cancel) work without a browser; rendering actions (snapshot, storyboard, export, beats, loudness, check with render=true) need the system Chromium (see vivat browser status) and fail with a clear error when it is missing. " +
				"action=create makes a timeline: pass project (an existing project, or a new project name to auto-create a single-timeline project) and optional name (the timeline name; defaults to the next unused 时间线 NN; for a new project overrides the initial name 时间线 01); timeline ids are always generated by the server as opaque short strings and never change; names are freely editable (width/height/fps; no browser needed; writes the browser runtime beside index.tlml.html); " +
				"action=state lists tracks/clips/overlays with ids and revision (narrow a long cut with track: id|index, kind: track kind, from/to: overlap window in seconds, limit: max clip & overlay rows, no_text: omit caption text); " +
				"action=read shows one clip / overlay / track / marker in full — the styling details state summarises away (transform, crop, opacity, effect, keyframes, speed, transition, style, box, animation, component, shape, …) — with prev/next ids in its track (id); " +
				"action=grep searches overlay/caption text, sources, clip generation payloads and marker names (pattern, what: clip|overlay|marker|track, case_sensitive, limit) and returns matches with locators; " +
				"action=at lists every clip and overlay playing at time `at` (offset, remaining, clip sourceAt, overlay text); " +
				"action=refs finds where an entity id, asset:<id> or source path is used (clips and overlays whose src matches); " +
				"action=apply runs an atomic batch of ops (full op list in vocabulary/state: add_track, remove_track, move_track, set_track, set_track_audio, add_clip, move_clip, trim_clip, split_clip, remove_clip, duplicate_clip, cut_at, ripple_delete, close_gap, remove_gaps, freeze_frame, set_transform, set_opacity, set_crop, set_blend_mode, set_effect, set_keyframes, clear_keyframes, set_mask, clear_mask, set_speed, set_transition, clear_transition, set_audio_transition, clear_audio_transition, set_master_fade, add_overlay, update_overlay, remove_overlay, move_overlay, set_overlay_frame, set_overlay_animation, set_clip_animation, set_audio, set_fade, set_audio_transition, clear_audio_transition, set_master_fade, set_track_audio (muted, solo, volume, fadeIn, fadeOut), set_automation, clear_ducking, set_audio_effect, add_subtitles, clear_subtitles, shift_subtitles, replace_subtitle_text, dedupe_subtitles, style_subtitles, add_clip_take, set_clip_take, remove_clip_take, set_generation, add_clip_marker, update_clip_marker, remove_clip_marker, add_marker, rename_marker, remove_marker, rename, set_settings, cut_on_beats, apply_ducking, auto_edit, detach_audio), " +
				"track order is paint order (later tracks paint above earlier ones); add_track without `at` lands above the existing tracks of its kind (video above video, graphics between video and captions, caption/text above their own kind, sound last), " +
				"bumps the revision (+1), writes the TLML file unless dry_run=true, and returns a line diff; pass expected_revision to guard against concurrent edits; " +
				"action=snapshot renders one frame at `at` or a clip's edge (`clip` + `edge` first|last) (scratch file by default — returns its path + a file:// resource_link, never added to the asset library; save=true stores an asset and returns its asset id — no image bytes); " +
				"action=storyboard renders a contact sheet every `every` seconds (scratch file by default; save=true stores an asset — file:// resource_link); " +
				"action=analyze measures picture change on the cut without exporting (fps/from/to/max_samples/max_edge/threshold; JSON cuts, peaks, picture, frameRate); " +
				"action=export renders the cut (or a from/to range slice, placed from 0) to mp4 / webm / mp3 with delivery presets (project|vertical|vertical-lite|square|landscape) and explicit width/height/fps/bitrate(kbps)/quality overrides (WebCodecs, stored as a video/audio asset); clip volume/mute/fades/automation/audio effects are mixed; export with background=true starts a detached job and returns its id, status=[<id>|all] reads job(s) (running|succeeded|failed|canceled with asset/out/bytes/progress) and cancel=<id> stops one; " +
				"action=srt_import turns SRT (inline `srt` text, `srt_path`, or an SRT `asset` id) into caption overlays on the caption track (offset seconds, replace, preset; same revision guard/diff as apply); " +
				"action=srt_export writes the caption overlays to an SRT asset and returns its asset id + file:// resource_link; " +
				"action=check validates the source (parse issues, overlapping clips/items, masks pointing at missing clips, font files/glyph coverage when a fonts/ dir exists; render=true draws sample frames twice across the whole timeline by default (from/to/every/samples narrow it) and checks determinism); " +
				"action=vocabulary lists the TLML names and ops; " +
				"action=preview returns a signed preview link served by the `vivat serve` daemon on its port (auto-starting vivat serve when none is running; no in-process fallback — errors if no daemon can be started, use CLI `vivat timeline preview <dir> --ephemeral` for a one-off loopback server); the link opens without a session token (LAN: add the host to --allow-hosts) and is reachable wherever serve is; " +
				"action=probe reads a media file's container metadata (src); action=beats analyses tempo/beat grid of src (or of a clip's source, mapped onto the timeline with clip); action=loudness measures src's loudness (ITU-R BS.1770-4 / EBU R128: integratedLufs, truePeakDbtp, maxMomentaryLufs, maxShortTermLufs, loudnessRangeLu; null = silence); " +
				"actions templates (category) and fonts list the text-template and safe-font catalogs; action=jianying builds a 剪映 / CapCut draft (content + meta + media manifest; flavor jianying|capcut, name, os) as JSON — no files are written; action=jianying_otio builds a 剪映专业版 OTIO exchange package (.otioz zip: content.otio + media/) and stores it as an asset (+ resource_link) — name and cover are optional; the interchange exports (fcpxml, jianying, jianying_otio) include a fidelity report; action=components lists motion components (built-in: title-rise, glass-card-three, lower-third, count-up, progress-bar, promo-badge, countdown-ring, confetti-burst, karaoke-caption, bar-chart, ranking-list, line-chart, chat-bubble, kinetic-title, checklist, quote-card, annotation-callout, waveform-visualizer, donut-chart, vlog-stamp, neon-flicker-title, score-stars, image-parallax, logo-reveal-3d, photo-card-3d, product-stand, album-card, screen-mockup, before-after, photo-wall, previz-shot, chapter-card, comment-card, cta-endcard, compare-vs, kpi-dashboard, spec-table, interview-split, timeline-events + bundle templates/<id> + global plugins in $VIVAT_HOME/motion/<namespace>/<name>/ installed via CLI `vivat motion scaffold|validate|test|install|remove|pack|list`); graphics tracks take kind=motion (add_overlay with component, params, seed, version) and kind=shape (shape rect|ellipse|line|arrow, fill, gradient, stroke, radius, rotate) items; add_overlay without a track picks a matching-kind track with room for its time range and inserts a new lane when all are busy (overlapping items auto-stack, no item-overlap), while trackId/track place it explicitly; overlays of any kind accept animation {preset, inDuration, outDuration, delay, easing (ease-out|linear|ease-in|ease-in-out|back), distance, loop (none|pulse|float|sway|spin), loopPeriod} and keyframes [{at, x, y, scale, rotate, opacity, easing}] (set_overlay_keyframes op too; keyframes compose with the preset motion); action=fcpxml exports the cut as an FCPXML 1.9 asset (+ resource_link); srt_export accepts track to pick one caption track; " +
				"Speech is orthogonal to the timeline: synthesize with vivat_generate (audio capability) and place the asset with apply add_clip; transcribe with vivat_generate (transcription capability, transcript_format srt gives an SRT asset) then apply add_subtitles (srt/path/cues; sourceClipId maps source seconds through a clip's in/start/duration/speed). " +
				"apply also covers audio/fade/automation/effects/masks/keyframes/subtitle batch/takes/generation/clip markers/track/markers ops. " +
				"Text fonts are commercial-safe catalog ids: a catalog font resolves from a project font file (fonts/<id>.ttf|otf) or the same font installed on this machine; restricted families (微软雅黑, 苹方…) are always refused, and action=fonts (with path) reports project-file and system-installed availability. " +
				"Relative clip sources resolve against the timeline directory; use asset:<id> for library assets.",
			InputSchema: schema(object{
				"action":              map[string]any{"type": "string", "enum": []string{"create", "state", "read", "grep", "at", "refs", "apply", "snapshot", "storyboard", "analyze", "export", "bake", "srt_import", "srt_export", "check", "vocabulary", "preview", "probe", "beats", "loudness", "templates", "fonts", "fcpxml", "components", "jianying", "jianying_otio"}, "description": "what to do"},
				"path":                str("timeline target for non-create actions: an explicit timeline directory (containing index.tlml.html) or source file, project/timeline, a unique timeline id/name, or a project name for its first/default timeline (not needed for vocabulary/templates/fonts/components); or use project + timeline"),
				"project":             str("project name/id from the project store (`vivat project list`; use with timeline instead of path; for action=create: an existing project, or a new project name to auto-create a single-timeline project)"),
				"timeline":            str("existing timeline id or exact name inside the vivat project (use with project instead of path; not used by action=create, which generates the id automatically — pass name to set the timeline name)"),
				"ops":                 map[string]any{"type": "array", "items": map[string]any{"type": "object"}, "description": "operations for action=apply (1-50, each with an op name)"},
				"expected_revision":   intProp("for apply: abort unless the file is at this revision"),
				"dry_run":             boolProp("for apply: compute the diff without writing the file"),
				"label":               str("for apply: a short label for this batch (echoed in the reply)"),
				"render":              boolProp("for check: draw sample frames twice and check determinism"),
				"background":          boolProp("for export: start a background export job and return its id"),
				"status":              str("for export: background job to read — a job id, or all"),
				"cancel":              str("for export: background job id to cancel"),
				"edge":                str("for snapshot with clip: first (default) or last frame"),
				"save":                boolProp("for snapshot / storyboard: store the render in the asset library (default false: scratch file under $VIVAT_HOME/tmp, not in the library)"),
				"allow_font_fallback": boolProp("for snapshot / storyboard / export: draw with the fallback font stack instead of refusing when project fonts are missing or lack glyphs (restricted or unknown families are still refused)"),
				"width":               intProp("for export: output width in pixels (overrides the preset)"),
				"height":              intProp("for export: output height in pixels (overrides the preset)"),
				"fps":                 map[string]any{"type": "number", "description": "for export: output frame rate (overrides the preset); for analyze: samples per second (0.1..10)"},
				"bitrate":             map[string]any{"type": "number", "description": "for export: video bitrate in kbps (overrides the preset)"},
				"from":                map[string]any{"type": "number", "description": "for export / bake / analyze: range start in seconds"},
				"to":                  map[string]any{"type": "number", "description": "for export / bake / analyze: range end in seconds (default timeline end)"},
				"at":                  map[string]any{"type": "number", "description": "for snapshot: timeline time in seconds"},
				"every":               map[string]any{"type": "number", "description": "for storyboard: seconds between frames (default 1)"},
				"start":               map[string]any{"type": "number", "description": "for storyboard: first frame time (default 0)"},
				"end":                 map[string]any{"type": "number", "description": "for storyboard: last frame time (default document duration)"},
				"samples":             intProp("for check with render: uniform frames to sample (default 6; check also accepts from/to/every)"),
				"columns":             intProp("for storyboard: grid columns (default 4)"),
				"tile_width":          intProp("for storyboard: longest edge of each tile in pixels (default 320)"),
				"max_edge":            intProp("for snapshot / analyze: cap the longest edge of the rendered picture"),
				"max_samples":         intProp("for analyze: ceiling on analysed samples (default 600, 10..1000)"),
				"threshold":           map[string]any{"type": "number", "description": "for analyze: minimum event score to report (0.01..1, default 0.3)"},
				"container":           map[string]any{"type": "string", "enum": []string{"mp4", "webm", "mp3", "gif", "webp"}, "description": "for export: output container (default mp4; gif/webp = transparent animated sticker, webp keeps 8-bit alpha and is smaller)"},
				"transparent":         boolProp("for snapshot: clear the background to alpha 0 and keep alpha; for export: keep the alpha channel as WebM VP9/VP8 alpha side data (container webm only; keyed video overlays)"),
				"format":              map[string]any{"type": "string", "enum": []string{"jpeg", "png", "webp"}, "description": "for snapshot: output encoding (default follows transparent: png, else jpeg)"},
				"quality":             map[string]any{"type": "string", "enum": []string{"low", "medium", "high", "very-high"}, "description": "for export: encoding quality"},
				"video_bitrate":       intProp("for export: video bitrate in bits per second (overrides quality)"),
				"loudness":            map[string]any{"type": "number", "description": "for export: integrated loudness target in LUFS (e.g. -14 short video, -16 podcast, -23 broadcast; omitted = as mixed; the mix is gain-matched and peak-limited at -1 dBFS)"},
				"audio_only":          boolProp("for export: render audio only"),
				"srt":                 str("for srt_import: SRT document text"),
				"srt_path":            str("for srt_import: path to an .srt file on disk"),
				"asset":               str("for srt_import: id of an SRT asset already in the local library (asset_…)"),
				"offset":              map[string]any{"type": "number", "description": "for srt_import: shift every cue by this many seconds (may be negative)"},
				"replace":             boolProp("for srt_import: remove existing caption overlays before importing"),
				"preset":              str("for export: delivery preset (project|vertical|vertical-lite|square|landscape|sticker|sticker-small); for srt_import: caption overlay preset (subtitle|title|neon|label)"),
				"src":                 str("for probe / beats / loudness: media file path"),
				"category":            str("for templates: filter by category (subtitle|title|label|promo|utility)"),
				"clip":                str("for snapshot: sample this clip's first or last frame edge"),
				"flavor":              str("for jianying: editor flavor — jianying (default) or capcut"),
				"name":                str("for action=create: timeline name (optional; defaults to the next unused 时间线 NN; for a new project overrides the initial name 时间线 01); for jianying / jianying_otio: draft or timeline name; for bake: directory for the new one-clip timeline"),
				"out":                 str("for bake: write the baked media here (default <new timeline dir>/baked.mp4)"),
				"os":                  str("for jianying: platform in the draft block — windows (default) or mac"),
				"cover":               str("for jianying_otio: cover image path declared as an extra media reference"),
				"track":               str("for state: only rows of this track (track id or index); for srt_export: export only this caption track"),
				"id":                  str("for read: a clip, overlay, track or marker id (from state); for refs: an entity id, asset:<id> or a source path fragment"),
				"pattern":             str("for grep: literal text (overlay text, src, generation payload, marker names, ids; case-insensitive unless case_sensitive)"),
				"what":                map[string]any{"type": "string", "enum": []string{"clip", "overlay", "marker", "track"}, "description": "for grep: only this entity kind (default all)"},
				"kind":                str("for state: only rows of tracks of this kind (video|audio|image|caption|text|graphics)"),
				"limit":               intProp("for state: cap clip rows and overlay rows (0 = all); for grep: max matches (default 50, max 500)"),
				"no_text":             boolProp("for state: omit overlay text bodies (captions/titles: read them with grep / srt_export)"),
				"case_sensitive":      boolProp("for grep: case-sensitive match"),
			}, "action"),
		},
		{
			Name:        "vivat_project",
			Annotations: hints(false, false, false, false),
			Pack:        "timeline",
			Title:       "Manage vivat projects and timelines",
			Description: "A vivat project is the workspace + sync unit: a folder containing vivat.project.json with stories (script.xml + shots/ip files under stories/<id>/), timelines (TLML documents under <timelineId>/) and shared media/fonts/templates/notes/sessions. Every story and timeline belongs to exactly one project; story-derived timelines record storyId + storyRevision. " +
				"Named projects live in the local project store ($VIVAT_HOME/projects) and are addressed by project name or id everywhere. " +
				"action=list lists stored projects (no project argument needed); " +
				"action=create creates a named project in the project store (project, width, height, fps) with its initial timeline (generated opaque id, name 时间线 01); " +
				"action=story_create creates a story inside the project (project, name?, form=script|novel|storyboard, expression?) at stories/<storyId>/script.xml; action=story_rename renames a story (story/id, name); action=story_remove removes an unreferenced story (stories referenced by a timeline cannot be removed); " +
				"action=project_rename renames a project (project = existing project name/id, new_name = the new display name; names are unique case-insensitively and the project id stays the same); " +
				"action=state lists one project's manifest and timeline summaries in display order (project id, name, timeline id, name, revision, duration, fps); " +
				"action=timeline_create appends a timeline (optional name; id generated automatically; width, height, fps; optional story = story id/name records sourceStoryId + storyRevision); " +
				"action=timeline_duplicate copies a timeline (from id or unique name; optional name; new id generated automatically); " +
				"action=timeline_rename updates any timeline's name (id or unique name, name; ids never change); " +
				"action=timeline_remove removes any timeline except the last remaining one (id or unique name); " +
				"action=timeline_move moves a timeline to a 0-based position (id or unique name, position); position 0 makes it the default timeline; " +
				"Timeline ids are generated automatically (opaque short strings) and never change; names are editable and may repeat. Timelines are ordered and the FIRST timeline in display order is the project's default; all timelines can be renamed and reordered; " +
				"Project media (kind=project, referenced by clips as asset:<id> and hidden from the library index): action=media_list lists the project's imported media; action=media_add imports local files (path/paths; network URLs are refused — download first) and returns their asset:<id> handles; action=media_remove (id) detaches one record; action=media_replace (from/old, to/new — asset:<id> or path) rewrites every clip/take/overlay source across all project timelines (content-addressed ids are immutable, so replacing a resource points references at the new asset id in one revision). " +
				"action=export renders one or more named timelines (timelines: array of ids or exact names, or all=true) to media assets — optional preset/container/width/height/fps/bitrate/quality/loudness/from/to/audio_only/out directory; background=true starts one detached job per timeline/preset (poll with vivat_timeline action=export status=all or cancel=<job id>). " +
				"Timelines are addressed by their stable id; use vivat_timeline with project + timeline for edits/renders.",
			InputSchema: schema(object{
				"action":              map[string]any{"type": "string", "enum": []string{"list", "state", "create", "project_rename", "story_create", "story_rename", "story_remove", "timeline_create", "timeline_duplicate", "timeline_rename", "timeline_remove", "timeline_move", "media_list", "media_add", "media_remove", "media_replace", "export"}, "description": "what to do"},
				"path":                str("for media_add: local file path to import as project media"),
				"paths":               arrOf("string", "for media_add: multiple local file paths to import as project media"),
				"mime":                str("for media_add: MIME type override"),
				"old":                 str("for media_replace: reference to replace (asset:<id> or path; alias from)"),
				"new":                 str("for media_replace: reference to replace it with (asset:<id> or path; alias to)"),
				"project":             str("project name/id from the project store (`vivat project list`); for action=create: the new project's name"),
				"new_name":            str("for action=project_rename: the new project display name (unique case-insensitively; the project id stays the same)"),
				"name":                str("name for timeline_create/timeline_duplicate/timeline_rename/story_create/story_rename"),
				"story":               str("for timeline_create: story id or unique name to record as the timeline's source story; for story_rename/story_remove: story id or unique name"),
				"story_id":            str("alias of story for story_rename/story_remove (ids generated automatically; not accepted on create)"),
				"form":                map[string]any{"type": "string", "enum": []string{"script", "novel", "storyboard"}, "description": "for story_create: document form (default script)"},
				"expression":          str("for story_create: one-sentence story expression meta"),
				"id":                  str("timeline/story id for rename/remove/move; not for create/duplicate (ids generated automatically)"),
				"from":                str("source timeline id or unique exact name for timeline_duplicate; for export: range start seconds (number)"),
				"to":                  str("for export: range end seconds (number)"),
				"position":            intProp("for timeline_move: 0-based target position; 0 makes it the default timeline"),
				"timelines":           arrOf("string", "for export: timeline ids or exact names to render (点名导出); omit and pass all=true for every timeline"),
				"all":                 boolProp("for export: render every timeline in the project"),
				"preset":              str("for export: delivery preset project|vertical|vertical-lite|square|landscape|sticker|sticker-small (comma list allowed)"),
				"container":           str("for export: output container mp4|webm|mp3|gif|webp (default mp4; gif/webp = transparent animated sticker)"),
				"quality":             str("for export: low|medium|high|very-high"),
				"bitrate":             map[string]any{"type": "number", "description": "for export: video bitrate in kbps"},
				"video_bitrate":       intProp("for export: video bitrate in bits per second"),
				"loudness":            map[string]any{"type": "number", "description": "for export: integrated loudness target in LUFS (e.g. -14 short video, -16 podcast, -23 broadcast; omitted = as mixed; the mix is gain-matched and peak-limited at -1 dBFS)"},
				"audio_only":          boolProp("for export: render audio only"),
				"transparent":         boolProp("for export: keep the alpha channel as WebM VP9/VP8 alpha side data (container webm only; keyed video overlays)"),
				"allow_font_fallback": boolProp("for export: allow fallback fonts when project fonts lack glyphs"),
				"background":          boolProp("for export: launch background export job(s) instead of waiting"),
				"out":                 str("for export: optional directory for rendered files (<id>[-<preset>].<ext>); files only unless save=true"),
				"save":                boolProp("for export with out: also store the rendered files as library assets (default: out writes files only)"),
				"width":               intProp("pixels for init / timeline_create / export"),
				"height":              intProp("pixels for init / timeline_create / export"),
				"fps":                 map[string]any{"type": "number", "description": "frame rate for init / timeline_create / export"},
			}, "action"),
		},
		{
			Name:        "vivat_story",
			Annotations: hints(false, false, false, true),
			Pack:        "story",
			Title:       "Write and check story / script documents (script-source@1) and the IP kernel",
			Description: "Write, check, navigate and produce story documents. Files in one episode directory: script.xml (script-source@1: scenes → beats → blocks — prose = novel, action/dialogue/transition = script, shot = storyboard; global stable ids, symbolic storyTime), ip.xml (ip-source@1 canon, optional), series.xml (series-source@1 ordered episodes) and shots.xml (shots-source@1 shot production ledger). Sources are XML; every edit is an atomic ops batch with revision CAS (expected_revision) returning notes; apply also returns changed + a line-level diff (dry_run gives the same without writing). " +
				"Project stories: pass project (+ name?, form, expression?) to create to create the story inside an existing project at stories/<storyId>/script.xml; to_timeline with project + story (+ name? = new timeline name) registers a timeline in that same project and records storyId + storyRevision. Standalone path mode (create path / to_timeline path+out) is a local draft outside projects and is not synced. Authoring & checks: create (project? or path, name?, form=script|novel|storyboard, force?), show (path, full?, depth?, from?, limit? → summary: revision, counts, outline scene window; full=true → the whole document), apply (path, ops = array | {ops:[...]} | single op | JSON string, expected_revision?, dry_run?), check (path, runtime_scenes? → ok, errors/warnings, issues, runtime {totalSeconds, pages, targetSeconds, issues}; runtime_scenes=true adds the per-scene list), pov (path, scene, character? → scene packet: scene card, cast, knows + learns, red-line secrets capped at 30 most relevant + secretsTotal (all_secrets=true for the full list), audience + irony, memories, relations, state, arcs; unknown facts never appear in knows), export (path, form?, out?). " +
				"Ops (apply): set_meta (name/form/ip/omits/adds/targetSeconds, pacing coefficients dialogueCps/actionCps/sceneBaseSeconds/shotSeconds); add/update/remove_scene|beat|block (scene card goal/conflict/outcome/valueShift + targetSeconds; beat roles setup|develop|obstacle|complication|decision|turn|reversal|reveal|payoff|hook|cliffhanger|resolve; dialogue intent; shot framing/movement/durationSec/ref); move_scene|move_beat|move_block (after|index; ids and anchors unchanged); add/update/remove_character (core want/need/lie/truth/wound)|fact|flag|memory|state|arc|relation|knowledge (knowledge resolved per beat, several entries per fact allowed — the latest anchor at or before a point wins; beat when/sets/clears + characters; arc core fields inherit the character core; memory stream includes beat-derived memories). simulate (path → flag replay: precondition_unmet, quest_chain_deadlock, flag_never_set, arc turn replay, steps, final state). " +
				"Checks & scans: check runs plot/writing rules (heading, POV/speaker cast, scene_spine_missing, scene turn function, foreshadow/payoff, storyboard shot coverage, knowledge_leak, reveal accounting, cast_unknown, state_without_cause/relation_without_cause, arc_core_conflict, memory_without_witness/conflict, device rules, kernel anchoring, flag replay; pacing episode_runtime / opening_hook_missing / ending_hook_missing / scene_over_target when targets are set) and folds shotsCoverage in when a sibling shots.xml exists (shot_unproduced / shot_stale / shot_asset_missing / shot_block_missing / shot_not_shot_block; an invalid ledger is the error shots_invalid). leakscan (path, scene?, provider?, model?, min_confidence? default 0.75, temperature?, refresh? → advisory LLM leak scan, issue knowledge_leak_llm), personascan (path, scene?, provider?, model?, min_confidence? default 0.6, temperature?, refresh? → advisory persona_drift scan; skips one-field NPCs) and plausibilityscan (path, scene?, provider?, model?, min_confidence? default 0.7, temperature?, refresh? → advisory LLM plausibility scan: physics/technical hard errors, anachronism against the story's period/place, internal logic contradictions; issue plausibility_llm; never part of check) send temperature 0 by default and cache the report per (unit prompts/content, provider, model, temperature, min_confidence, scene) in $VIVAT_HOME/cache/story-scan — a repeat returns the stored report (cached:true, cacheKey) without a model call; refresh=true recomputes. " +
				"Navigation (read a big script like a code repository): outline (depth scene|beat, scene?, from?, limit?, seconds? → counts, cast, scene window with scene card + optional beats + estimated seconds; truncated/nextFrom page on), read (id → scene/beat/block/character/fact/flag/arc with containing scene card and prev/next ids), grep (pattern, scene?, what?, case_sensitive?, limit? → literal matches with locators; what filters one kind scene|beat|block|character|fact|flag|memory|state|relation|arc), refs (id → find-references: cast, pov, dialogue, knowledge, mentions, reveals, state, relation, memory, arcTurn, payoffBy, when, sets, clears; anchored entries in discourse order). " +
				"IP kernel (ip-source@1, ip.xml): kernel_create (path, name?, force?), kernel_show, kernel_apply (path, ops, expected_revision?, dry_run?), kernel_check — characters/facts/events (canon + variant routes, requires). Kernel facts are inherited without re-declaring; inside a series kernel coverage is graded across the whole series. " +
				"Series (series-source@1, series.xml): series_create (path, name?, force?), series_show, series_apply (ops set_meta name, add_episode path [id] [title] [after|index], update_episode, move_episode, remove_episode), series_check (every episode in order), series_outline (one line per episode: counts + seconds), series_grep (path, pattern → search across episodes, matches tagged with their episode). An episode listed in a series.xml (beside it or in a parent directory) inherits earlier episodes ending ledgers on load — knowledge, last state, relations, memories, audience, facts. " +
				"Devices (narrative catalog + installed packs under $VIVAT_HOME/devices/*.json): devices (category?, source?), device (device id), instantiate (path, scene, device, params, expected_revision?, dry_run?) — catalog: foreshadow, reveal, reversal, cliffhanger, hook, cold-open, red-herring, montage, quest-chain. " +
				"Shots production ledger (shots-source@1, shots.xml beside script.xml; keyed by shot block ids; decisions only — selected/approved takes, requirement overrides prompt/refs/provider/model/durationSec, explicit takes, style anchors stylePrompt/styleRefs + default provider/model; requirement fingerprints, takes, staleness and coverage are derived): shots_create (path, name?, force?), shots_show (path, block?, from?, limit? → board: per shot status unproduced|available|selected|approved, fingerprint, takes from jobs tagged meta shot/script/requirement plus ledger-linked jobs/assets, inflight/failed, stale/missing/dangling; block → derived requirement + genPrompt + meta + entry), shots_apply (path, ops: set_meta; add/update/remove_shot block [selected, approved, prompt, refs, provider, model, durationSec, note]; add_take block asset|job [requirement] [note]; remove_take block asset|job; expected_revision?, dry_run? → notes, changed, diff), shots_attach (path, block, job?|asset?, note?, expected_revision?, dry_run? → link an ordinary generation job as a take after the fact — provenance from the job record, requirement fingerprint recorded at attach time so later script edits mark it stale — or attach an asset without a job), shots_check (path, require?=approved → counts, issues, unmet list), shots_produce (path, block, capability?=video|image, provider?, model?, image_refs?, dry_run?, background? → builds the generation from the derived requirement — prompt GenPrompt, refs = entry refs + style refs, duration, provider/model — and tags the job meta {shot, script, requirement} so the finished job becomes a take; same semantics as vivat_generate; dry_run returns the plan). to_timeline --refs auto picks shots.xml selected → shot.ref → text card (ledger durationSec override applies); story check folds shotsCoverage in when shots.xml exists; the WebUI Story page has a Shots tab (board, takes, select/approve, produce). " +
				"When writing or revising a story/script, load the story-writing skill (POV packet → write → check → revise).",
			InputSchema: schema(object{
				"action":            map[string]any{"type": "string", "enum": []string{"create", "show", "apply", "check", "simulate", "leakscan", "personascan", "plausibilityscan", "pov", "outline", "read", "grep", "refs", "export", "to_timeline", "instantiate", "devices", "device", "kernel_create", "kernel_show", "kernel_apply", "kernel_check", "series_create", "series_show", "series_apply", "series_check", "series_outline", "series_grep", "shots_create", "shots_show", "shots_apply", "shots_attach", "shots_check", "shots_produce"}, "description": "what to do"},
				"project":           str("project name/id for project-scoped story create or to_timeline"),
				"story":             str("story id/name inside project for to_timeline"),
				"expression":        str("create: one-sentence story expression meta"),
				"path":              str("script directory or script.xml (project story create uses project instead; kernel: kernel dir or ip.xml; series: dir or series.xml; shots: the same dir/script.xml)"),
				"name":              str("create / kernel_create / series_create / shots_create: document name (default: directory name)"),
				"form":              map[string]any{"type": "string", "enum": []string{"script", "novel", "storyboard"}, "description": "create: primary form (default script); export: surface form to render (default: document form)"},
				"force":             boolProp("create / kernel_create / series_create / shots_create / to_timeline: overwrite an existing file"),
				"runtime_scenes":    boolProp("check: include the per-scene runtime breakdown (runtime.scenes)"),
				"seconds":           boolProp("outline: add the estimated screen time of each scene"),
				"full":              boolProp("show: return the whole document instead of the summary (counts + outline window)"),
				"all_secrets":       boolProp("pov: return the full red-line list instead of the capped view"),
				"what":              str("grep: restrict to one match kind — scene|beat|block|character|fact|flag|memory|state|relation|arc"),
				"ops":               map[string]any{"description": "apply / kernel_apply / series_apply / shots_apply: operations as an array, {\"ops\":[...]}, a single op object, or a JSON string"},
				"expected_revision": intProp("apply / kernel_apply / series_apply / shots_apply / shots_attach / instantiate: abort unless the file is at this revision"),
				"dry_run":           boolProp("apply / kernel_apply / series_apply / shots_apply / shots_attach / instantiate: compute without writing; shots_produce: print the plan without sending"),
				"scene":             str("pov / instantiate / leakscan / personascan / plausibilityscan / outline / grep: scene id (pov and the scans also accept a beat id; outline limits to it; grep restricts to it)"),
				"character":         str("pov: character id (default: the scene's pov)"),
				"block":             str("shots_show / shots_attach / shots_produce: shot block id"),
				"job":               str("shots_attach: existing job id to attach as a take (an ordinary generation linked after the fact)"),
				"asset":             str("shots_attach: asset ref (asset:<id> or path) to attach as an explicit take"),
				"note":              str("shots_attach: note on the attached take"),
				"capability":        map[string]any{"type": "string", "enum": []string{"video", "image"}, "description": "shots_produce: generation capability (default video)"},
				"image_refs":        arrOf("string", "shots_produce: extra image references appended to the requirement refs (entry refs + style refs)"),
				"require":           str("shots_check: gate — \"approved\" fails while any shot block is not approved"),
				"out":               str("export: write the text to this file only; to_timeline (standalone draft mode): output timeline directory"),
				"width":             intProp("to_timeline: frame width in pixels (default 1080)"),
				"height":            intProp("to_timeline: frame height in pixels (default 1920)"),
				"fps":               map[string]any{"type": "number", "description": "to_timeline: frames per second (default 30)"},
				"shot_seconds":      map[string]any{"type": "number", "description": "to_timeline: default duration for a shot without durationSec (default 2)"},
				"refs":              map[string]any{"type": "string", "enum": []string{"auto", "off"}, "description": "to_timeline: shot.ref handling (default auto: existing image/video asset or file → real TLML clip, else text card; off: always text cards)"},
				"device":            str("device / instantiate: device id (e.g. foreshadow, builtin/reveal, quest-chain)"),
				"params":            map[string]any{"type": "object", "description": "instantiate: device parameters (key → value; e.g. subject=密信 or stages=4)"},
				"category":          str("devices: filter by category structure|reveal|pacing|time|macro"),
				"provider":          str("leakscan / personascan / plausibilityscan: text provider (default: models.defaults.text); shots_produce: override the requirement provider (default: requirement provider, then model defaults)"),
				"model":             str("leakscan / personascan / plausibilityscan: text model id; shots_produce: override the requirement model (default: requirement model, then model defaults)"),
				"min_confidence":    map[string]any{"type": "number", "description": "leakscan / personascan / plausibilityscan: drop findings below this confidence (leakscan default 0.75, personascan 0.6, plausibilityscan 0.7)"},
				"temperature":       map[string]any{"type": "number", "description": "leakscan / personascan / plausibilityscan: sampling temperature sent to the model (default 0 = as deterministic as the provider allows; -1 = provider default)"},
				"refresh":           boolProp("leakscan / personascan / plausibilityscan: ignore the cached report for the same content + parameters and call the model again"),
				"id":                str("read / refs: entity id (scene, beat, block, character, fact, flag, arc)"),
				"pattern":           str("grep: literal text to search (case-insensitive unless case_sensitive)"),
				"depth":             map[string]any{"type": "string", "enum": []string{"scene", "beat"}, "description": "outline: scene (default, one line per scene) | beat (list beats under each scene)"},
				"from":              intProp("outline / shots_show: 1-based first row index (default 1)"),
				"limit":             intProp("outline / grep / shots_show: max rows (outline default 200, grep default 50 max 500, shots_show default all)"),
				"case_sensitive":    boolProp("grep: case-sensitive match"),
			}, "action"),
		},
		{
			Name:        "vivat_doctor",
			Annotations: hints(true, false, true, true),
			Pack:        "doctor",
			Title:       "Diagnose environment",
			Description: "Check the local environment (config, bundled manifests, catalog, browser) and report problems.",
			InputSchema: schema(object{}),
		},
	}
}

// CorePacks maps each core pack to the tools it owns. Every tool belongs to
// exactly one core pack.
var corePacks = map[string][]string{
	"generate":   {"vivat_generate"},
	"understand": {"vivat_understand"},
	"ask":        {"vivat_ask"},
	"editing":    {"vivat_editing"},
	"recording":  {"vivat_recording"},
	"image":      {"vivat_image"},
	"video":      {"vivat_video", "vivat_ocr"},
	"tasks":      {"vivat_task"},
	"assets":     {"vivat_asset"},
	"models":     {"vivat_models", "vivat_voices"},
	"config":     {"vivat_config"},
	"timeline":   {"vivat_timeline", "vivat_project"},
	"story":      {"vivat_story"},
	"doctor":     {"vivat_doctor"},
}

// CompositePacks bundle core packs. "all" and "*" expand to every core pack.
var compositePacks = map[string][]string{
	"core":         {"generate", "understand", "ask", "editing", "recording", "image", "video", "tasks", "assets", "models", "timeline", "story"},
	"image-studio": {"generate", "understand", "ask", "image", "tasks", "assets", "models"},
	"video-editor": {"generate", "understand", "ask", "editing", "recording", "image", "video", "tasks", "assets", "models", "timeline", "story", "doctor"},
	"all":          {"generate", "understand", "ask", "editing", "recording", "image", "video", "tasks", "assets", "models", "timeline", "story", "config", "doctor"},
}

// DefaultPlatformPacks is the default pack list per entry point.
var DefaultPlatformPacks = map[string][]string{
	"cli":   {"all"},
	"mcp":   {"core"},
	"webui": {"all"},
}

// IsKnownName reports whether name resolves as a pack or tool name ("all"
// and "*" included). It is used to validate surface definitions.
func IsKnownName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	if name == "all" || name == "*" {
		return true
	}
	if _, ok := corePacks[name]; ok {
		return true
	}
	if _, ok := compositePacks[name]; ok {
		return true
	}
	for _, t := range Catalog() {
		if t.Name == name {
			return true
		}
	}
	if strings.HasPrefix(name, "plugin:") {
		id := strings.TrimPrefix(name, "plugin:")
		for _, pt := range pluginTools() {
			if pt.Plugin == id {
				return true
			}
		}
	}
	return false
}

// IsTool reports whether name is a catalog tool name.
func IsTool(name string) bool {
	name = strings.TrimSpace(name)
	for _, t := range Catalog() {
		if t.Name == name {
			return true
		}
	}
	return false
}

// PackNames lists every pack name (core + composite) sorted.
func PackNames() []string {
	seen := map[string]bool{}
	for name := range corePacks {
		seen[name] = true
	}
	for name := range compositePacks {
		seen[name] = true
	}
	for _, pt := range pluginTools() {
		seen["plugin:"+pt.Plugin] = true
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Resolve expands a pack list (pack names and/or tool names, "all" / "*")
// into a deduplicated, ordered tool list, then filters out disabled tools.
// Config-write gating is not applied here: vivat_config stays listed and
// enforces allowConfig on write actions.
func Resolve(packs []string, disabled []string) ([]Tool, error) {
	byName := map[string]Tool{}
	for _, t := range Catalog() {
		byName[t.Name] = t
	}
	disabledSet := map[string]bool{}
	for _, d := range disabled {
		disabledSet[strings.TrimSpace(d)] = true
	}
	selected := map[string]bool{}
	var expand func(name string, stack map[string]bool) error
	expand = func(name string, stack map[string]bool) error {
		name = strings.TrimSpace(name)
		if name == "" {
			return nil
		}
		if name == "all" || name == "*" {
			for core := range corePacks {
				if err := expand(core, stack); err != nil {
					return err
				}
			}
			return nil
		}
		if stack[name] {
			return fmt.Errorf("pack cycle at %q", name)
		}
		if members, ok := compositePacks[name]; ok {
			stack[name] = true
			for _, m := range members {
				if err := expand(m, stack); err != nil {
					return err
				}
			}
			delete(stack, name)
			return nil
		}
		if members, ok := corePacks[name]; ok {
			for _, t := range members {
				if !disabledSet[t] {
					selected[t] = true
				}
			}
			return nil
		}
		if strings.HasPrefix(name, "plugin:") {
			found := false
			for _, pt := range pluginTools() {
				if "plugin:"+pt.Plugin == name {
					if !disabledSet[pt.Name] {
						selected[pt.Name] = true
					}
					found = true
				}
			}
			if found {
				return nil
			}
		}
		if _, ok := byName[name]; ok {
			if !disabledSet[name] {
				selected[name] = true
			}
			return nil
		}
		return fmt.Errorf("unknown pack or tool %q (see `vivat tools ls`)", name)
	}
	for _, p := range packs {
		if err := expand(p, map[string]bool{}); err != nil {
			return nil, err
		}
	}
	// Return in canonical catalog order.
	out := make([]Tool, 0, len(selected))
	for _, t := range Catalog() {
		if selected[t.Name] {
			out = append(out, t)
		}
	}
	return out, nil
}

// SchemaBytes returns the serialized size of a tool's name, description and
// input schema — the fixed prompt-cache prefix cost of advertising it.
func SchemaBytes(t Tool) int {
	total := len(t.Name) + len(t.Description)
	if raw, err := json.Marshal(t.InputSchema); err == nil {
		total += len(raw)
	}
	return total
}
