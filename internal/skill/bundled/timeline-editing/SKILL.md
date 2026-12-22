---
name: timeline-editing
description: How to inspect and edit a vivat TLML timeline with vivat_timeline — read state and revision first, send small op batches, check, then export.
---

# Timeline editing

- The timeline source is a directory holding `index.tlml.html` (or the file itself). Pass its `path`, or in a vivat project pass `project` (the project name/id from `vivat_project` action `list`) together with `timeline` (the timeline id).
- A vivat project groups timelines and shared `media/`, `fonts/`, `templates/` and `notes/` beside `vivat.project.json`. Use `vivat_project` to inspect or manage timelines; inside a timeline reference shared media as `../media/<file>` and shared templates as `templates/<id>/`.
- **Read before writing.** Call `vivat_timeline` action `state` → note `revision` and the ids of tracks / clips / overlays. Pass `expected_revision` with `apply` so a concurrent change is refused instead of overwritten.
- **Ops are a JSON array** in `ops` (same ops as `vivat timeline apply`). Send small focused batches (add clip, trim clip, add subtitle, move overlay …), then read `state` again. `dry_run: true` previews the diff without writing.
- **Track order is paint order**: later tracks paint above earlier ones. `add_track` without `at` lands above the tracks of its kind — a second video track sits above V1, graphics between video and captions, caption/text above their own kind, sound last.
- **Fonts are commercial-safe catalog ids** (default `noto-sans-sc` / 思源黑体). A catalog font resolves from `<timeline>/fonts/<id>.ttf|otf` or the same font installed on this machine; restricted families (微软雅黑, 苹方, 宋体 …) are refused everywhere. `vivat timeline fonts` / `vivat_timeline` action `fonts` reports project-file and system-installed availability.
- **Subtitles**: put SRT text or an SRT asset into the caption track with `srt_import` (optionally `replace: true` for a clean re-import); `srt_export` reads cues back out.
- **Renders are local and can be slow**: `snapshot` (one frame at `at`), `storyboard` (contact sheet every N seconds), `export` (MP4/WebM/MP3). Check with `check` before export; preview with `preview`.
- Reference clips/tracks by the ids printed by `state`, not by guessing names.
