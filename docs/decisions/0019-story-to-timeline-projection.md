# 0019 — Story → TLML projection (`vivat story to-timeline`)

Status: **implemented (2026-12-25)** in `internal/story/timeline_project.go` + CLI
`vivat story to-timeline`.

Amended by 0042 (2026-12-26): when a sibling `shots.xml` exists, `--refs auto` picks the
ledger's `selected` take before `shot.ref` (then text card), and the ledger `durationSec`
override applies; the result reports `fromLedger` / `fromRef` / `refSource`.

## Context

- TLML is the cutting room (renderer-grounded); `script-source@1` is the story spine.
  The chain from plot to picture needs a deterministic projection that turns scenes,
  beats, shots and dialogue into a renderable timeline without requiring generated
  media yet (an animatic / previz timeline the person or agent can then replace with
  real clips in the NLE).
- Time is the first place the symbolic story clock becomes real seconds: shot
  `durationSec` (or a default) and a reading-speed estimate for dialogue lines.

## Decision

1. **`ProjectToTimeline(doc, outDir, ToTimelineOptions)`** writes `<out>/index.tlml.html`
   (via `timeline.Apply` ops in chunks of 25, then `timeline.PrintTLML`) and
   `timeline-runtime.js` (`timeline.WriteRuntimeFile`). Output is deterministic; an
   existing `index.tlml.html` is only overwritten with `Force` / `--force`.
2. **Tracks:** one `text` track id `story-cards` (visual cards) and one `caption`
   track id `story-subs` (dialogue cues); overlays reference tracks by id, so the
   canonical TLML track ordering (caption above text) is respected.
3. **Sequential timing:** every block advances a single cursor; scenes and beats get a
   timeline marker at the cursor where they start:
   - scene marker: `<sceneId> · <SceneHeading>` (e.g. `sc1 · INT. 茶楼 - NIGHT`);
   - beat marker: `<beatId> [role] summary`.
4. **Block mapping (in block order):**
   - `shot` → text card overlay (id = block id; text = `<id> · framing · movement` on
     the first line, body = block text or beat summary; duration = `shot.durationSec`
     or `DefaultShotSeconds` 2 s; box x .08 y .30 w .84 h .40);
   - `dialogue` → caption overlay (id = block id; text = `character（parenthetical）：text`;
     `preset: subtitle`; duration = `max(1.2, runes / 5.0)` seconds, rounded to 0.01);
   - beats **without** shots: `action` / `prose` blocks → proxy card (id = block id;
     duration = `max(1.5, runes / 8.0)`); when a beat has shots, action/prose are not
     projected (the shots carry the picture);
   - a beat that emits nothing → synthetic card from its summary (or `<beatId> [role]`),
     duration `DefaultShotSeconds`;
   - `transition` / `note` are skipped.
5. **Defaults:** 1080×1920 @ 30 fps (vertical short drama), overridable with
   `--width/--height/--fps`; `--shot-seconds N` sets the default shot duration.
   `--json` returns the result counts (scenes/beats/shots/cards/captions/markers,
   duration, revision).
6. **Not in this rung:** using `shot.ref` assets as real clips (or calling `gen` to
   fill shots), motion/typography templates, export, scene reordering, multiple
   timelines per story.

## Verification

- `internal/story/timeline_project_test.go`: cursor/duration arithmetic (1.5 s shot +
  1.2 s dialogue + 2 s beat card + 1.5 s proxy card = 6.2 s), shot card text
  (`特写 · 缓推` + body), caption text/preset (`lin：谁？`, `subtitle`), beat-summary
  fallback card, proxy card timing, marker order/names, `timeline.Load` round trip
  (duration, tracks, overlays), `timeline.CheckFile(out).OK`, runtime file written,
  overwrite refusal and `Force` with custom size/fps/shot-seconds.
- `internal/cli/story_test.go` (`TestStoryToTimelineCLI`): create → apply → `to-timeline
  --json` result counts (4.7 s, 2 cards, 1 caption, 3 markers), `vivat timeline check`
  on the output passes, overwrite without `--force` fails (exit 1), `--force` succeeds.
- `go test ./...`.
