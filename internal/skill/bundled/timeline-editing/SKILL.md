---
name: timeline-editing
description: How to inspect and edit a vivat TLML timeline with vivat_timeline — read state and revision first, send small op batches, check, then export. Covers transitions, chroma key, masks, keyframes and overlay edits.
---

# Timeline editing

- The timeline source is a directory holding `index.tlml.html` (or the file itself). Pass its `path`, or in a vivat project pass `project` (the project name/id from `vivat_project` action `list`) together with `timeline` (the timeline id). Every timeline subcommand accepts the same addressing: a directory/file path, a project name for its default timeline, a unique timeline id/name, or `--project <name> --timeline <id>`.
- A vivat project groups timelines and shared `media/`, `fonts/`, `templates/` and `notes/` beside `vivat.project.json`. Use `vivat_project` to inspect or manage timelines; inside a timeline reference shared media as `../media/<file>` and shared templates as `templates/<id>/`.
- **Read before writing.** Call `vivat_timeline` action `state` → note `revision` and the ids of tracks / clips / overlays. Pass `expected_revision` with `apply` so a concurrent change is refused instead of overwritten. State echoes every set field (transition, effect, masks, keyframes, box, style, animation …), so you can confirm an op landed without reading the file.
- **Ops are a JSON array** in `ops` (same ops as `vivat timeline apply`). Send small focused batches (add clip, trim clip, add subtitle, move overlay …), then read `state` again. `dry_run: true` previews the diff without writing. A batch that changes nothing, or an op with an unknown field, is refused (no revision bump, nothing written).
- **Field names**: `at`/`start` and `for`/`duration` are aliases everywhere. `vivat timeline vocabulary --json` has `commandCatalog` (every op with fields, ranges, examples and notes) and `reference` (the full TLML reference: timing, transitions, chroma key, masks, keyframes, overlays).
- **Track order is paint order**: later tracks paint above earlier ones. `add_track` without `at` lands above the tracks of its kind — a second video track sits above V1, graphics between video and captions, caption/text above their own kind, sound last.
- **Fonts are commercial-safe catalog ids** (default `noto-sans-sc` / 思源黑体). A catalog font resolves from `<timeline>/fonts/<id>.ttf|otf` or the same font installed on this machine; restricted families (微软雅黑, 苹方, 宋体 …) are refused everywhere. `vivat timeline fonts` / `vivat_timeline` action `fonts` reports project-file and system-installed availability.
- **Subtitles**: put SRT text or an SRT asset into the caption track with `srt_import` (optionally `replace: true` for a clean re-import); `srt_export` reads cues back out.
- **Renders are local and can be slow**: `snapshot` (one frame at `at`), `storyboard` (contact sheet every N seconds), `export` (MP4/WebM/MP3). Check with `check` before export; preview with `preview`.
- Reference clips/tracks by the ids printed by `state`, not by guessing names.

## Semantics you need before the first try

**Transitions** — `set_transition {id, kind, duration}` is set on the **incoming** clip (the one starting at the cut); it blends the previous clip on the same track into it. It is centred on the cut (last `duration/2` of the outgoing clip + first `duration/2` of the incoming clip) and **changes no duration** — a 5.000s cut with a 0.3s crossfade stays 5.000s. The first clip on a track has no predecessor. Kinds: crossfade, dip-black, dip-white, slide-left, wipe-left, zoom. Sound crossfades are `set_audio_transition` / `set_master_fade`.

**Chroma key** — `set_effect {id, key:{color, similarity?, softness?, spill?}}`. Keys on the BT.601 CbCr chroma plane: chroma distance ≤ `similarity` is cut, the next `softness` fades cut→kept, `spill` pulls leftover screen tint from kept pixels. A second rule cuts pixels whose RGB ratios match the screen colour at ANY brightness (tolerance `similarity*0.12`) — that kills shadows on the screen, and why raising `similarity` too far makes holes in dark subjects. Start from the measured screen colour (e.g. `#008549`) with similarity ~0.18, softness ~0.08, spill ~0.6. Pixel order: source → key → grade → outline → regional blur → masks → blend. `clearKey` keeps the grade.

**Masks** — `set_mask {id (clip), shape rectangle|ellipse|polygon, x,y,width,height, feather, expansion, combine}` uses composition fractions (0..1). **The op keeps one mask per clip**: the first call creates it (`mask-1`), a later call for the same clip (with or without an id) updates that mask in place — it does not add a second one. `combine`: `add` paints, `subtract` cuts away, `intersect` clips to the overlap, applied in document order; a leading subtract/intersect starts from a full-frame matte. `feather` is a blur radius in pixels on the edge (not geometry); `expansion` grows/shrinks the shape by pixels around its centre. `clear_mask` removes it.

**Keyframes** — clip placement keyframes (`set_keyframes`) use **clip-local** seconds (`time:0` = clip start, not timeline time): `{time, transform:{x?,y?,scale?,rotation?,radius?}, opacity?, easing?}`, easing `linear|ease-in|ease-out|ease-in-out`. Overlay keyframes use `set_overlay_keyframes` with `at` in seconds from the overlay start (`x,y,scale,rotate,opacity,easing`), composing with the preset `animation`. Mask keyframes live inside `set_mask.keyframes` in clip-local seconds.

**Overlays** — change with `update_overlay {id, change:{…}}` (or fields top-level): `text, at/start, for/duration, box{x,y,w,h}, style, preset, opacity, animation, keyframes, …`. Unknown fields and no-op calls error out instead of silently succeeding.
