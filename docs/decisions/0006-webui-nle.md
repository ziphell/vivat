# 0006 — WebUI NLE (pending)

Status: **pending — decided, deliberately deferred** (2026-12-21).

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
