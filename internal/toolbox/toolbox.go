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
	return []Tool{
		{
			Name:  "vivat_generate",
			Pack:  "generate",
			Title: "Generate media",
			Description: "Run a generation request (image / video / audio / transcription / text) through a configured provider " +
				"and return the stored asset ids; text-capability requests (chat / multimodal understanding) also return the model output in `text`; " +
				"transcription returns timed segments and stores a text asset and an SRT asset by default (transcript_format: both|text|srt); video dubbing (capability video, e.g. volcengine-ark-video-dubbing) takes " +
				"video_refs + srt_refs (optional custom subtitle) + provider_options target_language and returns the dubbed video, audio and subtitle assets. " +
				"Every non-dry-run generation is recorded as a job task executed by a detached helper process; by default the call waits for the terminal record and returns the result, so a client timeout/cancellation cannot lose a paid synchronous response (the helper keeps running and the result stays on the job via vivat_task action=show/wait). " +
				"Set background=true to return the job id immediately instead of waiting; the job tracks stage and remote task id and can be resumed with vivat_task action=resume or cancelled with action=cancel. " +
				"Use dry_run=true to inspect the outgoing request without sending it (no job is recorded). " +
				"Pass idempotency_key (or \"auto\" to derive a stable key from the request content) for protocols that accept an idempotency/cache key; timeout_seconds defaults to 1800 (30m).",
			InputSchema: schema(object{
				"capability":        map[string]any{"type": "string", "enum": []string{"image", "video", "audio", "transcription", "text"}, "description": "what to generate or ask"},
				"provider":          str("provider instance id (optional if model is <provider>/<model> or unambiguous)"),
				"model":             str("model id, or <provider>/<model>"),
				"prompt":            str("prompt text (or transcript for transcription)"),
				"instructions":      str("system instructions (text capability, where the protocol supports it)"),
				"image_refs":        arrOf("string", "image references: local path | URL | asset:<id>"),
				"video_refs":        arrOf("string", "video references: local path | URL | asset:<id>"),
				"audio_refs":        arrOf("string", "audio references: local path | URL | asset:<id>"),
				"srt_refs":          arrOf("string", "subtitle references (SRT): local path | URL | asset:<id>; protocols that need public URLs (video dubbing) materialize them to object storage"),
				"aspect_ratio":      str("aspect ratio, e.g. 16:9"),
				"resolution":        str("resolution tier, e.g. 1080p / 2K"),
				"quality":           str("quality tier"),
				"duration":          intProp("duration in seconds (video/audio)"),
				"count":             intProp("number of images"),
				"generate_audio":    boolProp("generate audio track (video)"),
				"watermark":         boolProp("request watermark where supported"),
				"provider_options":  map[string]any{"type": "object", "description": "provider-specific options: {<provider>: {<key>: value}}"},
				"extra":             map[string]any{"type": "object", "description": "extra request fields (request.extra.*)"},
				"dry_run":           boolProp("return the request plan without sending it"),
				"transcript_format": str("for transcription: artifacts to store — both (default: text asset + SRT asset), text (text asset only) or srt (SRT asset only)"),
				"idempotency_key":   str("stable idempotency/cache key sent as request.extra.idempotencyKey where the protocol supports one; \"auto\" derives a stable key from the request content so a retry can hit the provider cache"),
				"background":        boolProp("return the running job id immediately instead of waiting for the result (check it with vivat_task show / wait)"),
				"timeout_seconds":   map[string]any{"type": "number", "description": "upstream request timeout in seconds (default 1800 = 30m)"},
			}, "capability"),
		},
		{
			Name:        "vivat_task",
			Pack:        "tasks",
			Title:       "Track generation jobs",
			Description: "List generation jobs, show one job record (status running|succeeded|failed|canceled|interrupted, stage, remoteTaskId, provider/model, resulting asset ids, error) or block until a job finishes. Jobs record the upstream task id and a sanitized resume context, so action=resume keeps polling the same remote task after a restart or timeout (never re-creates it) and stores its result; action=cancel asks the provider to cancel the remote task (best effort) and marks the job canceled. action=wait blocks until the job reaches a terminal state or timeout_seconds elapses (default 1800s; the job keeps running on timeout). A running job whose process vanished is shown as interrupted.",
			InputSchema: schema(object{
				"action":                map[string]any{"type": "string", "enum": []string{"list", "show", "wait", "resume", "cancel"}, "description": "list, show, wait (block until finished), resume (continue polling a remote task) or cancel"},
				"id":                    str("job id (show / wait / resume / cancel)"),
				"timeout_seconds":       map[string]any{"type": "number", "description": "for wait / resume: timeout in seconds (default 1800 = 30m)"},
				"poll_interval_seconds": map[string]any{"type": "number", "description": "for wait: how often to check the job record (default 1)"},
			}, "action"),
		},
		{
			Name:        "vivat_asset",
			Pack:        "assets",
			Title:       "Inspect assets",
			Description: "List assets in the local content-addressed library, show one asset's metadata (id, mediaType, mime, size, sha256, provenance), or make one fetchable by a remote provider: action=url uploads the asset blob to the configured object storage on demand (content-addressed, TTL-managed; works for any kind, including SRT subtitles and text) and returns its URL — e.g. an SRT link for a video dubbing / translation API.",
			InputSchema: schema(object{
				"action": map[string]any{"type": "string", "enum": []string{"list", "show", "url"}, "description": "list, show, or url (materialize to object storage and return a fetchable URL)"},
				"id":     str("asset id, e.g. asset_ab12cd34ef56 (show / url)"),
			}, "action"),
		},
		{
			Name:        "vivat_models",
			Pack:        "models",
			Title:       "List models",
			Description: "List models available on configured providers (ids are <provider>/<model>), optionally filtered by capability or model name.",
			InputSchema: schema(object{
				"capability": str("filter by capability (image|video|audio|transcription|text)"),
				"model":      str("filter by model name"),
			}),
		},
		{
			Name:  "vivat_voices",
			Pack:  "models",
			Title: "List preset voices",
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
			Name:  "vivat_timeline",
			Pack:  "timeline",
			Title: "Edit and render timelines",
			Description: "Work with a timeline directory (index.tlml.html, TLML timeline-source@1). Pure actions (state, apply, srt_*, check, vocabulary, preview, probe, templates, fonts, components, fcpxml, jianying, jianying_otio, export status/cancel) work without a browser; rendering actions (snapshot, storyboard, export, beats, check with render=true) need the system Chromium (see vivat browser status) and fail with a clear error when it is missing. " +
				"action=state lists tracks/clips/overlays with ids and revision; " +
				"action=apply runs an atomic batch of ops (add_track, remove_track, move_track, add_clip, move_clip, trim_clip, split_clip, remove_clip, duplicate_clip, set_transform, set_opacity, set_speed, set_transition, clear_transition, add_overlay, update_overlay, remove_overlay, set_settings), " +
				"bumps the revision (+1), writes the TLML file unless dry_run=true, and returns a line diff; pass expected_revision to guard against concurrent edits; " +
				"action=snapshot renders one frame at `at` or a clip's edge (`clip` + `edge` first|last) (stored as an asset; returns its asset id and a file:// resource_link — no image bytes); " +
				"action=storyboard renders a contact sheet every `every` seconds (asset id + file:// resource_link); " +
				"action=export renders the cut (or a from/to range slice, placed from 0) to mp4 / webm / mp3 with delivery presets (project|vertical|vertical-lite|square|landscape) and explicit width/height/fps/bitrate(kbps)/quality overrides (WebCodecs, stored as a video/audio asset); clip volume/mute/fades/automation/audio effects are mixed; export with background=true starts a detached job and returns its id, status=[<id>|all] reads job(s) (running|completed|failed|cancelled with asset/out/bytes) and cancel=<id> stops one; " +
				"action=srt_import turns SRT (inline `srt` text, `srt_path`, or an SRT `asset` id) into caption overlays on the caption track (offset seconds, replace, preset; same revision guard/diff as apply); " +
				"action=srt_export writes the caption overlays to an SRT asset and returns its asset id + file:// resource_link; " +
				"action=check validates the source (parse issues, overlapping clips/items, masks pointing at missing clips, font files/glyph coverage when a fonts/ dir exists; render=true draws sample frames twice and checks determinism); " +
				"action=vocabulary lists the TLML names and ops; " +
				"action=preview starts a loopback HTTP preview server (served by the MCP process for its lifetime) and returns the http://127.0.0.1:<port>/index.tlml.html URL (runtime, fonts, templates, media, assets all same-origin); " +
				"action=probe reads a media file's container metadata (src); action=beats analyses tempo/beat grid of src (or of a clip's source, mapped onto the timeline with clip); " +
				"actions templates (category) and fonts list the text-template and safe-font catalogs; action=jianying builds a 剪映 / CapCut draft (content + meta + media manifest; flavor jianying|capcut, name, os) as JSON — no files are written; action=jianying_otio builds a 剪映专业版 OTIO exchange package (.otioz zip: content.otio + media/) and stores it as an asset (+ resource_link) — name and cover are optional; the interchange exports (fcpxml, jianying, jianying_otio) include a fidelity report; action=components lists motion components (built-in + bundle templates/<id>); graphics tracks take kind=motion (add_overlay with component, params, seed, version) and kind=shape (shape rect|ellipse|line|arrow, fill, gradient, stroke, radius, rotate) items; action=fcpxml exports the cut as an FCPXML 1.9 asset (+ resource_link); srt_export accepts track to pick one caption track; " +
				"Speech is orthogonal to the timeline: synthesize with vivat_generate (audio capability) and place the asset with apply add_clip; transcribe with vivat_generate (transcription capability, transcript_format srt gives an SRT asset) then apply add_subtitles (srt/path/cues; sourceClipId maps source seconds through a clip's in/start/duration/speed). " +
				"apply also covers audio/fade/automation/effects/masks/keyframes/subtitle batch/takes/generation/clip markers/track/markers ops. " +
				"Relative clip sources resolve against the timeline directory; use asset:<id> for library assets.",
			InputSchema: schema(object{
				"action":              map[string]any{"type": "string", "enum": []string{"state", "apply", "snapshot", "storyboard", "export", "srt_import", "srt_export", "check", "vocabulary", "preview", "probe", "beats", "templates", "fonts", "fcpxml", "components", "jianying", "jianying_otio"}, "description": "what to do"},
				"path":                str("timeline directory (containing index.tlml.html) or path to the source file"),
				"ops":                 map[string]any{"type": "array", "items": map[string]any{"type": "object"}, "description": "operations for action=apply (1-50, each with an op name)"},
				"expected_revision":   intProp("for apply: abort unless the file is at this revision"),
				"dry_run":             boolProp("for apply: compute the diff without writing the file"),
				"label":               str("for apply: a short label for this batch (echoed in the reply)"),
				"render":              boolProp("for check: draw sample frames twice and check determinism"),
				"background":          boolProp("for export: start a background export job and return its id"),
				"status":              str("for export: background job to read — a job id, or all"),
				"cancel":              str("for export: background job id to cancel"),
				"edge":                str("for snapshot with clip: first (default) or last frame"),
				"allow_font_fallback": boolProp("for snapshot / storyboard / export: draw with the fallback font stack instead of refusing when project fonts are missing or lack glyphs (restricted or unknown families are still refused)"),
				"width":               intProp("for export: output width in pixels (overrides the preset)"),
				"height":              intProp("for export: output height in pixels (overrides the preset)"),
				"fps":                 map[string]any{"type": "number", "description": "for export: output frame rate (overrides the preset)"},
				"bitrate":             map[string]any{"type": "number", "description": "for export: video bitrate in kbps (overrides the preset)"},
				"from":                map[string]any{"type": "number", "description": "for export: range start in seconds"},
				"to":                  map[string]any{"type": "number", "description": "for export: range end in seconds (default timeline end)"},
				"at":                  map[string]any{"type": "number", "description": "for snapshot: timeline time in seconds"},
				"every":               map[string]any{"type": "number", "description": "for storyboard: seconds between frames (default 1)"},
				"start":               map[string]any{"type": "number", "description": "for storyboard: first frame time (default 0)"},
				"end":                 map[string]any{"type": "number", "description": "for storyboard: last frame time (default document duration)"},
				"columns":             intProp("for storyboard: grid columns (default 4)"),
				"tile_width":          intProp("for storyboard: longest edge of each tile in pixels (default 320)"),
				"max_edge":            intProp("for snapshot: cap the longest edge of the returned picture"),
				"container":           map[string]any{"type": "string", "enum": []string{"mp4", "webm", "mp3"}, "description": "for export: output container (default mp4)"},
				"quality":             map[string]any{"type": "string", "enum": []string{"low", "medium", "high", "very-high"}, "description": "for export: encoding quality"},
				"video_bitrate":       intProp("for export: video bitrate in bits per second (overrides quality)"),
				"audio_only":          boolProp("for export: render audio only"),
				"srt":                 str("for srt_import: SRT document text"),
				"srt_path":            str("for srt_import: path to an .srt file on disk"),
				"asset":               str("for srt_import: id of an SRT asset already in the local library (asset_…)"),
				"offset":              map[string]any{"type": "number", "description": "for srt_import: shift every cue by this many seconds (may be negative)"},
				"replace":             boolProp("for srt_import: remove existing caption overlays before importing"),
				"preset":              str("for export: delivery preset (project|vertical|vertical-lite|square|landscape); for srt_import: caption overlay preset (subtitle|title|neon|label)"),
				"src":                 str("for probe / beats: media file path"),
				"category":            str("for templates: filter by category (subtitle|title|label|promo|utility)"),
				"clip":                str("for snapshot: sample this clip's first or last frame edge"),
				"flavor":              str("for jianying: editor flavor — jianying (default) or capcut"),
				"name":                str("for jianying / jianying_otio: draft or timeline name"),
				"os":                  str("for jianying: platform in the draft block — windows (default) or mac"),
				"cover":               str("for jianying_otio: cover image path declared as an extra media reference"),
				"track":               str("for srt_export: export only this caption track"),
			}, "action", "path"),
		},
		{
			Name:        "vivat_doctor",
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
	"generate": {"vivat_generate"},
	"tasks":    {"vivat_task"},
	"assets":   {"vivat_asset"},
	"models":   {"vivat_models", "vivat_voices"},
	"config":   {"vivat_config"},
	"timeline": {"vivat_timeline"},
	"doctor":   {"vivat_doctor"},
}

// CompositePacks bundle core packs. "all" and "*" expand to every core pack.
var compositePacks = map[string][]string{
	"core":         {"generate", "tasks", "assets", "models", "timeline"},
	"image-studio": {"generate", "tasks", "assets", "models"},
	"video-editor": {"generate", "tasks", "assets", "models", "timeline", "doctor"},
	"all":          {"generate", "tasks", "assets", "models", "timeline", "config", "doctor"},
}

// DefaultPlatformPacks is the default pack list per entry point.
var DefaultPlatformPacks = map[string][]string{
	"cli":   {"all"},
	"mcp":   {"core"},
	"webui": {"all"},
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
