# 0023 — `shot.ref` → real TLML clips in the story projection

Status: **implemented (2026-12-25)** in `internal/story/timeline_project.go` +
`vivat story to-timeline --refs auto|off` + MCP `vivat_story action=to_timeline refs`.

Amended by 0042 (2026-12-26): the sibling `shots.xml` selection takes precedence over
`shot.ref` in `--refs auto`; `--refs off` ignores both.

## Context

- 0019 projected every shot as a text card (animatic) because no media was assumed.
  Shots already carry `ref` (`asset:<id>` / `asset_<id>` / a file path); once a shot has
  real media (uploaded, generated and written back into `shot.ref`), the projection
  should place it as a real clip so the story chain reaches actual picture.
- Missing or unresolvable refs must never break the projection: they fall back to the
  text card exactly as before.

## Decision

1. **`ToTimelineOptions` adds `BaseDir`** (the story file's directory, for resolving
   relative `shot.ref` paths) **and `Refs`** (`"auto"` default | `"off"`).
2. **`resolveShotRef(ref, baseDir)`**:
   - `asset:<id>` / `asset_<id>` → asset library lookup (`assets.Store.Get`); media type
     image/video → clip source `asset:<id>` (isVideo for video);
   - file path → normalized, relative paths resolved against `BaseDir`, must exist and
     not be a directory; kind by extension (mp4/m4v/mov/webm/mkv/avi = video;
     png/jpg/jpeg/webp/gif/bmp/avif/tif/tiff/svg = image); returns an absolute path;
   - anything else (empty, missing, unsupported type) → `ok=false` → text card fallback.
3. **Projection (`refs=auto`, default):** when a shot's ref resolves:
   - `add_clip` op with `id` = block id, `src`, `at` = cursor, `for` = clip duration
     (TLML lands it on the default video track, auto-created — the text/caption tracks
     are unchanged); the block no longer emits a text card;
   - duration = `shot.durationSec` when > 0; otherwise, for video sources, the probed
     duration (`timeline.ProbeResolved` + `SourceDuration`, rounded to 0.01) when it is
     > 0; otherwise `DefaultShotSeconds` (2 s). Still images use
     `DefaultShotSeconds` unless `durationSec` is given.
   - `refs=off` projects every shot as a text card (0019 behaviour).
   Result counts add `clips` (shots total stays `shots`; `cards` counts text cards only).
4. **CLI:** `vivat story to-timeline … [--refs auto|off]` (passes `BaseDir` = story file
   dir; text summary shows clips/cards/captions/markers); **MCP:** `to_timeline` accepts
   `refs` and passes the script directory as `BaseDir`; toolbox schema documents `refs`.
5. **Not in this rung:** generating media automatically for shots without refs
   (write-back of `gen` outputs into `shot.ref`), audio tracks for shots, clip-level
   transitions/trimming.

## Verification

- `internal/story/timeline_project_test.go` (`TestProjectToTimelineRefs`): relative
  path ref → absolute clip src; `asset:<id>` ref → `asset:` clip src; image ref → still
  clip; missing ref → text card fallback; shot without duration whose video probe fails
  → default duration; mixed timeline cursor arithmetic (8.5 s, 4 clips, 1 card,
  1 caption); `timeline.Load` clip ids/at/for/src; `timeline.CheckFile` OK; `refs=off`
  → 0 clips / 5 cards; invalid refs mode error.
- `internal/cli/story_test.go` (`TestStoryToTimelineRefsCLI`): local media file in the
  story dir + one missing ref → result clips 1 / cards 1 / 3.5 s, `timeline check`
  passes, `--refs off` → clips 0 / cards 2, `--refs wat` fails.
- `go test ./...`.
