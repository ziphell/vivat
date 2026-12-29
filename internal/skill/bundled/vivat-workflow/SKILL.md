---
name: vivat-workflow
description: Core workflow for making or editing media with vivat tools — assets are the currency, quote/dry-run before spending, then generate, inspect, assemble a timeline and export.
---

# vivat workflow

## Rules

- **Assets are the currency.** Every result is an asset id (`asset_<hex>`). Pass media to later calls as `asset:<id>` (never paste file bytes or URLs). Import local files with `vivat_asset` action `add`.
- **Know the model first.** Call `vivat_models` to see configured `<provider>://<model>` refs and their capabilities; never guess ids. Each model entry exposes one `modes` list: entries with `selectable: true` are what `mode`/`--mode` accepts (with `label`, `description`, optional `preset` and `constraints`; `defaultMode` names the default), while entries with `selectable: false` are request-derived pricing modes that are not passed as `mode`. Entries also expose `referenceInputs`, `referenceLimits` (`promptMaxChars`, `maxImages`/`maxVideos`/`maxAudios`, byte/duration caps, `roleLimits`), `slotNaming` (how prompts address slots, e.g. `图{n}`/`视频{n}`/`音频{n}`) and `referenceRoles`. Pick a mode with `mode` (`auto | generate | reference | edit | extend ...`) instead of hand-writing protocol-namespaced `provider_options`: the protocol fills mode defaults (e.g. HappyWan `edit` → `reference_task_type=edit`, `duration=-1`, `ratio=adaptive`) and validates constraints before sending. Pass references by kind (`image_refs` / `video_refs` / `audio_refs`; CLI `--ref image=... --ref video=... --ref audio=...`) and keep `provider_options` for vendor extras only.
- **Quote before spending.** For paid generations pass a sensible `max_cost`, or call `vivat_generate` with `dry_run: true` to see the outgoing request and `plan.quote` first.
- **Background jobs are normal.** `vivat_generate` waits for the job by default; long video jobs can return early (`background: true`) — follow them with `vivat_task` action `show` / `wait` (do not re-submit the same request; use `idempotency_key`).
- **Report facts.** Never invent asset ids, job ids, costs or durations — read them from tool results.

## Typical flows

1. **Make a clip from nothing**: `vivat_models` (video/image) → `vivat_generate` (video, prompt, aspect_ratio, duration; `first_frame_ref` / `last_frame_ref` for keyframes, or `image_refs` prefixed `first_frame=` / `last_frame=`) → review assets → `vivat_task` show if backgrounded.
2. **Transcribe / subtitle**: `vivat_generate` capability `transcription` with `audio_refs` (or `video_refs`), `transcript_format: "both"` → returns text + SRT assets → feed the SRT asset to the timeline via `vivat_timeline` action `srt_import`.
3. **Dub**: `vivat_generate` capability `video` with `video_refs` (+ optional `srt_refs`) and `provider_options` target_language on a dubbing protocol.
4. **Understand before cutting**: `vivat_understand` on a video asset to get a summary or a structured plan; follow-ups use the returned `thread` (pass media with it to read a new window/file into the same thread).
5. **Assemble**: `vivat_timeline` action `create` → `state` → `apply` (ops JSON) → `snapshot` / `storyboard` to check → `export` to render.
6. **Inspect sources**: `vivat_recording` `probe` / `frames` / `analyze` / `beats` / `loudness` for metadata, stills, measured cuts/motion peaks, beat grid and loudness (integrated LUFS, true peak dBTP).
7. **Multi-timeline projects**: named projects live in `$VIVAT_HOME/projects` and are addressed by name. `vivat_project` action `list` lists them; `create` makes a new project by `project`; `project_rename` renames one (`project` + `new_name`; the project id stays the same); `state`/`timeline_create`/`timeline_duplicate`/`timeline_rename`/`timeline_remove`/`timeline_move` manage one project by `project` name/id (`name` is the timeline name). Timelines are ordered and the **first timeline is the project's default** (initial timeline has a generated opaque id and name `时间线 01`); timeline ids are always generated automatically (never supplied or changed) and names are editable and may repeat; every timeline can be renamed (name only) and reordered with `timeline_move` (`position: 0` makes it default); only the last remaining timeline cannot be removed. Address any timeline with `vivat_timeline` `project` (name/id) + `timeline` instead of a path. The active ids are in the Agent context (`vivat_project`, `vivat_timeline`, `vivat_timelines`). Export named timelines with `vivat_project` action `export` (`timelines: ["ep01", "竖版 9:16"]` or `all: true`); add `background: true` for one detached job per timeline/preset.
