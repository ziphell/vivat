# 0039 — Timeline navigation and state filters (agent tool surface)

Status: **implemented (2026-12-26)** — the lightweight counterpart of 0038 for the editing
(TLML) side: TLML already had a summary-based `state`, so these are narrow additions that
keep an agent's context small on long cuts rather than a new index layer.

## Context

Verification of the editing surface after 0038 showed TLML does not have the story's
"whole document" problem: `timeline state` is already `Document.Summary()` (not the raw
document), 10 KB for a short video, ~105 KB for a 45-minute episode with 600 captions,
~290 KB for a 2-hour film with 1500 captions — and the apply loop returns a line diff.
Three gaps remained, in the same shape as the story layer but smaller:

- state was all-or-nothing: every track's clips/overlays on each call, captions' full
  text included — no track / kind / time-window / count filter;
- the summary is lossy (no transform, crop, opacity, effect, keyframes, speed, blend,
  transition, markers, generation, takes, automation, ducking; overlays lack box, preset,
  style, opacity, animation, keyframes, component, params, shape, …; tracks lack language,
  style, locked; doc markers/masks absent) and there was no way to read one entity without
  opening the whole TLML file or the WebUI's `/api/timeline/doc` JSON;
- no text search (overlay/caption text, sources, marker names), no "what plays at time t"
  query, and no asset → clips reference lookup.

## Decision

1. **State filters (`SummaryOptions` / `Document.SummaryWithOptions`, `internal/timeline/summary.go`).**
   `Track` (track id or numeric index), `Kind` (track kind video|audio|image|caption|text|
   graphics), `From`/`To` (rows whose `[at, at+for)` overlaps the window, seconds), `Limit`
   (cap clip rows and overlay rows), `NoText` (omit overlay text bodies). The `Tracks` index
   stays complete; a non-default option echoes into `filter` and sets `clipsTotal` /
   `overlaysTotal` / `clipsTruncated` / `overlaysTruncated`. `Summary()` is unchanged for
   callers that do not filter. CLI `timeline state --track --kind --from --to --limit
   --no-text`; MCP `vivat_timeline action=state` takes the same fields (`track`, `kind`,
   `from`, `to`, `limit`, `no_text`); HTTP `/api/timeline/state` accepts them as query params.
2. **`timeline read <id>` (`ReadEntity`).** Go-to-definition for a clip (full struct),
   overlay (full struct), track (id / language / style / locked / muted / solo / volume /
   fade + counts) or marker, plus the track it sits in and `prev`/`next` ids within that
   track. Numeric ids select a track by index when no other entity matches.
3. **`timeline grep <pattern>` (`GrepTimeline`).** Literal, case-insensitive by default
   (opt-out `--case-sensitive`): overlay text / src / componentId, clip src / takes /
   generation payload / clip-marker names+comments / id, track id, timeline marker names;
   `--what clip|overlay|marker|track` narrows the entity kind; `--limit` default 50 (max
   500) with `total`/`truncated`; every match carries a locator (kind, id, track, at, for,
   field) and a snippet.
4. **`timeline at <seconds>` (`ItemsAt`).** Every clip and overlay with `At <= t < At+For`,
   ordered by track: `offset`, `remaining`, clip `sourceAt = In + offset × speed`, src /
   overlay text.
5. **`timeline refs <target>` (`BuildTimelineRefs`).** An entity id resolves to its place
   (`matched: entity`); any other target is matched as a case-insensitive substring of clip
   and overlay `Src` (`matched: src`) — e.g. `asset:asset_ab12` or `intro.mp4`.
6. **Surfaces.** CLI `vivat timeline read|grep|at|refs` (aliases `cat`, `find`, `ref`),
   `--json` on each; MCP `vivat_timeline` actions `read` / `grep` / `at` / `refs` (args
   `id`, `pattern`, `what`, `case_sensitive`, `limit`, `at`; state filters above); HTTP
   `GET /api/timeline/read|grep|at|refs`; toolbox schema + description and the main SKILL
   timeline workflow mention the filters and the new actions.

## Verification

- `internal/timeline/navigate_test.go`: `TestSummaryWithOptions` (track id/index, kind,
   overlap window, limit/totals/truncation, no-text, invalid inputs), `TestReadEntity`
   (clip detail/prev-next, overlay, track by id and index, marker, unknown),
   `TestGrepTimeline` (text/src/what/marker/case/limit), `TestItemsAt` (half-open bounds,
   offset/remaining/sourceAt with speed 2), `TestBuildTimelineRefs` (src substring, entity
   id, track, no match).
- `internal/cli/timeline_nav_test.go` `TestTimelineNavCLI`; `internal/mcp/timeline_test.go`
  `TestTimelineNavTool`.
- `go test ./...` green; `go vet ./...` clean.

## Not in this rung

WebUI NLE still fetches the full document JSON (`/api/timeline/doc`, canvas editing — not
an agent context issue); no embedding/semantic search; no per-track outline beyond the
tracks index.
