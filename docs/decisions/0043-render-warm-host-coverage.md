# 0043 — Warm render host coverage: try the daemon before starting a browser

Status: **implemented (2027-01-01)** — rule + guard test + the remaining call sites wired
(`timeline analyze`, `browser shot`, gen audio trim / reference video mute, vindex video
frame indexing, `timeline.ApplyServices` audio levels). Code: `internal/renderhost/*`,
`internal/cli/renderhost_wire.go`, `internal/gen/warm.go`,
`internal/renderhost/coverage_test.go`.

## Context

A one-shot CLI command cannot reuse a browser it started: the process exits and the next
command cold-starts Edge again (launch, page load, video-encoder init). `render.Shared()`
(an in-process warm host) only helps a long-lived process — `vivat serve`, `vivat mcp`,
the editing agent's media tools, the renderhost daemon itself. For the CLI there is
`internal/renderhost`: a small per-user daemon (`vivat __render-host`, sidecar
`$VIVAT_HOME/render-host.json`, loopback HTTP + bearer token, idle exit, disabled with
`VIVAT_RENDER_DAEMON=0`) that owns the shared host; CLI commands send render ops to it
via `renderhost.Try*`, and fall back to an in-process `render.New()` host when the
daemon cannot be used.

Over time this coverage drifted: new call sites (`browser shot`, `timeline analyze`,
gen's audio trim and reference-video mute, vindex video frame indexing,
`timeline.ApplyServices` audio levels) called `render.New()` directly, paying a cold
browser every time and bypassing the warm daemon — and nothing said so. (The same kind
of gap once left `render.New()` in CLI paths that already had a `Try*` twin.)

## Rule

1. **Any render call site first tries the warm render daemon**, through a
   `renderhost.Try*` function (or, when the package cannot import `renderhost`, through
   the wired hook — see 3). Only `handled == false` (daemon disabled by env, unreachable,
   transport failure) creates an in-process host with `render.New()` and runs the same
   operation locally.
   - `handled == true` + `err != nil` is a real answer (the daemon failed the work, or the
     caller's context was cancelled) — do **not** retry it in-process.
2. **`render.Shared()` is only for long-lived processes** that own the host for their
   lifetime: `vivat serve`, `vivat mcp`, the editing agent's media tools, the renderhost
   daemon itself. A one-shot CLI process must never use it as a "warm" strategy.
3. **Packages that cannot import `renderhost`** (renderhost sits above them in the import
   graph: `renderhost → matting → gen`, `renderhost → timeline`, `asr`, `ocr`) get a
   package-level hook variable, wired to the matching `renderhost.Try*` from the CLI:

   | package | hook | wired in |
   |---|---|---|
   | `asr` | `DaemonRunner` | `internal/cli/asr.go` (init) |
   | `ocr` | `DaemonRunner` | `internal/cli/ocr.go` (init) |
   | `gen` | `DaemonExport`, `DaemonMute` | `internal/cli/renderhost_wire.go` |
   | `timeline` | `WarmAudioLevels` | `internal/cli/renderhost_wire.go` |

   A hook has the same contract as `Try*`: `(result, handled, error)`.

4. **Daemon startup is serialized across processes**: `ensureDaemon` takes a
   cross-process flock (`$VIVAT_HOME/render-host.lock`) around the spawn and
   re-checks the sidecar once it holds the lock. A concurrent CLI waits on the
   lock and then reuses the daemon the winner spawned, instead of spawning one
   more that would only exit on the sidecar-ownership check.

## How to add a daemon op (checklist)

1. `internal/renderhost/daemon.go`
   - add the method to the `renderOps` interface and implement it on `timelineOps`
     (call the same package function the local path calls, with `o.host`);
   - add a `case "<op>":` in `handleRender` — `setResult(&meta, res, rerr)` for JSON
     results; for binary payloads set a response meta field and `payload`.
2. `internal/renderhost/renderhost.go` / `more.go`
   - request struct with `json` tags (`absPath(path)` for file paths, `absRef(ref)` for
     media refs — the daemon may run in another working directory);
   - `Try<Op>` wrapper: JSON ops use `tryJSON[T](ctx, "<op>", req, timeout)`, binary ops
     follow `TrySnapshot`; `timeout` = option timeout + a margin; `Disabled()` → `false, nil`.
3. `internal/renderhost/renderhost_test.go`
   - implement the new `renderOps` method on `fakeOps` and extend
     `TestExtraOpsRoundTrip` (paths get absolute, options arrive intact, payload round-trips).
4. Caller: `Try*` first; `if !handled { render.New(); …local… }`.
5. If the caller package cannot import `renderhost`: add a hook var in that package and
   wire it in `internal/cli/renderhost_wire.go` (or `asr.go` / `ocr.go`).

## Guard (what keeps this from drifting again)

`internal/renderhost/coverage_test.go` — `TestWarmRenderCoverage` parses every non-test
`.go` file under `internal/` (except `renderhost` and `render`) and fails when a function
calls `render.New`/`render.Shared` without also calling a warm attempt in the same
function: `renderhost.Try*`, or one of the hook identifiers (`DaemonRunner`,
`DaemonExport`, `DaemonMute`, `WarmAudioLevels`).

The only escapes are the files in `directRenderAllowed` (each with a reason — the
long-lived `Shared()` sites: `internal/editing/media_tools.go`, `internal/mcp/*.go`,
`internal/server/timeline_api.go`). The test also fails on a stale allowlist entry.

When a new call site trips the test: wire it (above) or add it to `directRenderAllowed`
with a reason and record the gap below.

## Coverage today (2027-01-01)

Daemon ops (`handleRender`): `snapshot`, `export`, `storyboard`, `check_render`,
`audio_levels`, `audio_loudness`, `recording_frames`, `recording_sheet`,
`recording_audio`, `recording_beats`, `recording_loudness`, `recording_analyze`,
`recording_remux`, `recording_mute`, `timeline_analyze`, `shot`, `cutout_local`,
`asr_transcribe`, `embed`, `ocr_run`.

Wired this round (were direct `render.New()` before):

- `vivat timeline analyze` → `TryTimelineAnalyze` (new op `timeline_analyze`)
- `vivat browser shot` → `TryShot` (new op `shot`; response meta `ShotMeta{Mime}`)
- `gen.trimAudioBytes` (audio longer than requested duration) → `gen.DaemonExport`
  (= `TryExportDoc`, the existing `export` op with an in-memory document)
- `gen.muteVideoRefs` (reference video without sound) → `gen.DaemonMute`
  (= `TryRecordingMute`, existing `recording_mute` op)
- `vindex.sampleVideoFrames` (video frame indexing) → `TryRecordingFrames`
- `timeline.ApplyServices` audio levels (used by CLI `timeline apply`, editing, MCP,
  HTTP) → `timeline.WarmAudioLevels` (= `TryAudioLevels`)
- `TryRecordingFrames` now makes `OutDir` absolute before sending it to the daemon.

Allowed direct sites (not drift):

- `render.Shared()`: `internal/editing/media_tools.go`, `internal/mcp/creative.go`,
  `internal/mcp/project_export.go`, `internal/mcp/timeline.go`, `internal/mcp/video.go`,
  `internal/server/timeline_api.go`, `internal/renderhost/daemon.go` (the daemon itself).
- Fallbacks after `!handled`: every other `render.New()` in `internal/cli/*`,
  `internal/editing/export_tools.go`, `internal/understand/understand.go` (remux),
  `internal/vindex`, `internal/gen`.

## Known gaps

- `internal/understand/understand.go` still creates its own host for frame sampling
  (`recording.Frames` / `recording.TimelineFrames`), audio extraction
  (`recording.AudioWithOptions`, timeline audio) and local motion measurement
  (`recording.Analyze` / `recording.AnalyzeTimeline`) — it passes the guard only because
  the same function also calls `TryRecordingRemux`. Closing it needs `timeline_frames`
  and `timeline_audio` daemon ops; until then the first understand call per process still
  pays one cold browser.
- `vivat browser shot` with inline `--html` sends the markup in the request JSON (fine
  for the CLI's page-sized inputs; large documents should be written to a file and passed
  as `HTMLPath`).
