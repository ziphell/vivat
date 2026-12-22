# 0006 — WebUI NLE

Status: **implemented (2026-12-22)** — in-page Canvas NLE inside the existing Timeline tab
(no separate sub-app, no iframe preview); Go remains the only authority via ops/restore +
revision CAS; the built-in Agent shares the same timeline via a side panel and
`timeline_context`. The original deferred decision notes below are kept for history; see
"Implementation (2026-12-22)" at the end.

Today the WebUI's Timeline tab is **preview only**: a path input plus an iframe playing the
timeline through the embedded Craft browser runtime (`/api/timeline/preview`). That HTML
preview is the interim carrier for the need. This ADR records the decided route for the NLE
so it can be picked up later without re-litigating the design.

## Context

- **Pain.** The agent authors a cut through `timeline_tool` / `vivat timeline apply`, but the
  person can only *watch* the result, not touch it. The last 10% of any cut — a wrong subtitle
  word, one shot 0.5 s too long, swap two images, lower the music — costs either another agent
  round or leaving vivat for CapCut/剪映, which loses the TLML artifact, the asset library and
  the agent's context.
- **What makes it affordable here.** The Craft NLE is our own code, and Craft's WebUI already
  embeds it in a browser: the renderer calls a small set of **host functions** through
  `window.electronAPI` (answered in web mode by a WebSocket RPC shim — `apps/webui/src/adapter/web-api.ts`
  with `packages/server-core/src/handlers/rpc/files.ts`). The NLE itself does not depend on
  Electron; porting means hosting those functions.
- **vivat already has the hard half.** Go `Document` model + 60+ ops + TLML parse/print +
  `ApplyWithOptions` (shared by CLI / MCP / HTTP), `check`, snapshot / storyboard / export on
  the Chromium render host, and the embedded Craft `timeline-runtime.js` / `timeline-three.js`
  used by both preview and export.
- **Scope position.** The NLE is a *review + finishing surface* ("agent 初剪 → 人收尾"), not a
  CapCut-class editor. No full feature-parity promise.

## Decision

1. **Frontend: port our own Craft NLE as a React sub-app in vivat.**
   New `web/` (Vite + React + TS), build output embedded into `internal/webui/dist` via
   `go:embed`, served at `/nle`. The existing single-file zero-build WebUI stays untouched;
   the Timeline tab keeps the HTML preview until `/nle` is ready.
   No third-party NLE SDK: mcut / @elah/editor / Twick / OpenCut either own their document
   model + renderer (dual truth against Go ops + Craft runtime) or carry licence/maturity risk.
2. **Reuse from Craft (our own code), vendored under `web/src/timeline/` with the upstream
   commit pinned:**
   - `packages/shared/src/timeline/*` — pure browser TS: `document.ts`, `overlay.ts`,
     `canvas-compositor.ts`, `effects`, `beats`, `arrange`, `srt`, `subtitles`, `fonts`,
     `font-loader`, `text-templates`, `motion-*`, `fcpxml`, `jianying*`, `export-presets`, …
     (skip node-only files: `fonts-node.ts` and the node half of `media-allowlist.ts`).
   - `components/edit/*` — `EditSurface.tsx`, `preview/` (stage, geometry, audio-graph,
     frame-source, master-clock, playhead), `filmstrip*`, `snap.ts`, `export-*`, plus the two
     shadcn primitives it uses (`popover`, `dropdown-menu`) and `sonner` / `lucide-react`.
   - The preview renderer is the same `canvas-compositor` the export/snapshot pages bundle,
     so in-editor preview and export stay identical.
3. **Host bridge: `vivat-host.ts` implements only what the NLE calls** (10 methods, measured
   from Craft's edit directory):
   | host call | vivat answer |
   |---|---|
   | `readFile` | `GET /api/timeline/doc?path=` (full Document JSON); bundle resources via `/api/timeline/preview/<token>/bundle/…` |
   | `writeFile` | `POST /api/timeline/apply` (target) or `PUT /api/timeline/source` (shortcut) |
   | `listServerDirectory` | `GET /api/fs/list?dir=` (read-only, loopback) |
   | `getTimelinePlayerUrl` | existing `/api/timeline/preview?path=` |
   | `allowTimelineMedia` | folded into the `/api/media` allowlist |
   | media URL (`mediaUrl`) | **new** `GET /api/media?path=` — allowlist = paths referenced by that timeline (the runtime also requests this) |
   | `ensureTimelineCover` | small endpoint or wrap `timeline.Snapshot(at=0)` |
   | `asrTranscribe` / `ttsSynthesize` | wrap existing `gen transcription` / TTS protocols (may be stubbed to an error first) |
   | `saveFileDialog` / `openFileDialog` | browser download / `<input type=file>` (no backend) |
   | `editExport` + progress | existing `POST /api/timeline/export`; prefer background job + progress |
4. **Authority and write path: Go stays the only authority** (`Document` + ops + TLML +
   revision, the single truth is `index.tlml.html` + `revision`).
   - Target: each gesture emits the same-named op(s) as CLI (`timeline apply`) →
     `POST /api/timeline/apply` with `expected_revision` → rebuild editor state from the
     returned doc / revision / diff / notes. Human and agent then share one write path.
   - Shortcut only to get running: raw `PUT /api/timeline/source` with CAS (Craft's original
     `printTimelineSource` + writeFile model), converged to ops later.
   - Undo = client-side op history; agent-side edits detected by polling `revision` / 409
     conflict handling (Craft's `isStaleRevision` / `nextRevision` / "external change as one
     undo step" semantics carry over).
5. **Drift guard:** golden test that TS `printTimelineSource` output is accepted and
   round-trips through Go `ParseTLML` / `PrintTLML`; do not let a second document model become
   authoritative in the browser.

## Deferred — and what starts it

Left pending because 0.1.x priorities are generation reliability, protocol coverage, real-key
smoke and packaging. Pick this up when there is a concrete signal, e.g.:

- users/agents hitting `timeline apply` failures or multi-round re-prompts that a direct
  edit would settle in one gesture;
- someone asking to trim / reorder / fix a subtitle without writing ops;
- the WebUI becoming the first contact for non-CLI users.

## Interim (today)

- WebUI Timeline tab = path + iframe preview only (`vivat timeline preview` / MCP `preview`
  equivalent). Editing is CLI/MCP: `timeline apply`, `srt import/export`, `snapshot`,
  `storyboard`, `export`, …
- Preview serves bundle-relative media and `asset:` blobs. Clips pointing at **absolute paths
  outside the bundle** need the `/api/media` endpoint above before they play in a browser.


## Implementation (2026-12-22)

- Frontend: `web/src/nle/` — `NlePage.tsx` is rendered directly by the existing Timeline tab
  (`web/src/pages/Timeline.tsx`), reusing the single Vite build, auth cookie, `api.ts`, Toast
  and `app.css`. No separate entry/port/sub-app; no iframe preview.
- In-page Canvas preview: vendored Craft shared timeline TS under `web/src/nle/timeline/`
  (`canvas-compositor`, `document`, `overlay`, `render-clips`, `effects`, `blend`, `masks`,
  `fonts`, `font-loader`, `motion-*`, `audio-effect*`, `preview/master-clock`,
  `preview/realtime-audio-graph`) plus ported `preview/{PreviewStage,frame-source,geometry,playhead}`.
  `adapter.ts` maps Go `Document` JSON → normalized Craft `EditDocument` read-only;
  `usePreviewEngine.ts` wires frame-source pool, project fonts, motion workers, clock and audio.
  Pinned upstream commit recorded in `web/src/nle/timeline/UPSTREAM.md`.
- Timeline UI: `TimelineView.tsx` (ruler/playhead/zoom/tracks/clips/overlays, drag-move, edge
  trim, add/delete/flag/reorder tracks) and `Inspector.tsx` (clip/overlay/track grouped fields).
  Every gesture emits the same timeline ops as CLI/MCP through `POST /api/timeline/apply`
  with `expected_revision`.
- Undo/redo: client keeps Go Document snapshots; undo/redo calls `POST /api/timeline/restore`
  (Go validates, bumps revision, prints TLML atomically). External/agent writes are detected
  by polling `GET /api/timeline/revision`; 409 reloads and reports the conflict.
- APIs added in `internal/server/timeline_nle_api.go`: `GET /api/timeline/doc`,
  `GET /api/timeline/revision`, `POST /api/timeline/restore`, `GET /api/media?path=&timeline=`
  (path-allowlisted local media with Range; `asset:` continues via `/api/assets/<id>/blob`).
  Preview token resources (`/api/timeline/preview/<token>/bundle/...` and `/fonts/...`) are
  reused directly by the Canvas frame-source/font/motion loaders.
- Agent collaboration: `AgentSidebar.tsx` reuses background runs, approvals and cancel
  endpoints inside the NLE page; `POST /api/agent/run` accepts `timeline_context`
  (`path/revision/selection/playhead`) and injects a compact prefix into the prompt
  (`internal/server/agent_timeline_context.go`). `vivat_timeline` tool results trigger an
  immediate timeline refresh; human and agent writes both use revision CAS.
- Legacy Timeline tooling (Raw ops / State / Snapshot / Storyboard / Export / iframe preview)
  remains available in the Advanced section; CLI/MCP/Agent timeline behavior is unchanged.

### Feel pass (2026-12-22)

- Canvas overlay drag/resize paints optimistic boxes (`PreviewStage` liveBoxes) until the Go apply completes; failure clears the override.
- Timeline drag/trim snaps to 0, the playhead and other clip/overlay edges (`web/src/nle/snap.ts`, Alt suspends), with a 3px drag threshold, Esc cancel, snap guide line and live start/end labels; compatible cross-track drops emit `move_clip {trackId}` (Go `opMoveClip` now accepts `trackId`) or `move_overlay` + `update_overlay`.
- Ruler and playhead-head scrub with snapping; Ctrl/Cmd+wheel zooms around the pointer; Shift+wheel scrolls horizontally; playback auto-follows the playhead.
- Preview/Inspector row has a fixed height and notice/Check panels are floating, so selection, undo and notices never move the timeline under the pointer.
- Browser regression: live overlay drag pixels before pointerup, snap to playhead, trim handle, cross-track clip move, Esc cancel, playhead drag, wheel zoom, and a fake-provider agent run paused at the approval card, approved, then refreshed the timeline to the new revision.

### Multi-select and finishing shortcuts (2026-12-22)

- Timeline selection is now a list (`NleSelection[]`), with Ctrl/Cmd/Shift-click toggling on blocks and the canvas; Delete / S / Ctrl+D operate on all selected clips/overlays.
- Multi-selection group drag shares one snapped delta (`snapGroupMove`), paints every selected block/overlay optimistically until the Go apply resolves, and submits a single batch (`move_clip`/`update_overlay`); multi-overlay canvas drag commits every dragged box.
- Right-click context menu on clips/overlays: Split at playhead, Trim start/end to playhead, Duplicate (clips), Delete; Fit zoom button and Home/End seek shortcuts.

### Drag robustness (2026-12-22)

- Timeline block drags no longer rely on element-level pointer capture (window-level
  pointermove/up handle fast drags and pointers leaving the block); blocks also reject
  native dragstart.
- Track headers are drag-reorderable (`move_track`) with a drop-target marker; buttons keep
  their click behavior. Attempting to drag a block on a locked track shows an inline hint
  ("轨道已锁定（点轨道头 L 解锁）") instead of silently doing nothing.

### Undo/redo semantics aligned with Craft (2026-12-22)

- Mirrors Craft `EditSurface.tsx`: past/future Document snapshots; an external (Agent/CLI)
  change adopted while the person is idle becomes **one undo step** (current doc pushed to
  undo, redo cleared, new doc adopted without writing the file). Undo reverts the Agent edit
  and redo re-applies it.
- Adoption is deferred while a pointer gesture is down, an INPUT/TEXTAREA/SELECT/
  contentEditable owns focus, or a local apply is in flight; a notice says the external
  update will sync after the interaction, and pointerup/focusout retries. A local apply 409
  adopts the disk version as one undo step and asks the user to redo the gesture.
- Undo/redo keeps paired stacks (every undo pushes the replaced doc to redo, every redo
  pushes back to undo) and calls `/api/timeline/restore` without `expected_revision`
  (Craft's `allowStale` exception), so any state that can be undone can always be redone.
- Focus rule: text controls own the keyboard; toolbar button focus keeps NLE shortcuts.
