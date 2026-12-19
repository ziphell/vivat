# Changelog

## Unreleased

- Timeline documents + snapshot (`internal/timeline` + `vivat timeline state|snapshot`):
  `timeline.json` (width/height/fps/tracks of clips and caption/text overlays; clip
  sources relative, absolute or `asset:<id>`), projected to Craft Agents' render-clip /
  overlay format and drawn by Craft's canvas-compositor snapshot page bundle
  (embedded, Apache-2.0 — see NOTICE) running in the headless system Chromium via a
  loopback page server (`/page.html`, `/snapshot-page.js`, `/file`).
  `vivat timeline snapshot <file.json> --at <s> [--out frame.jpg] [--max-edge N] [--json]`
  returns/stores the JPEG asset (and warnings for undecodable sources).

- Render host (`internal/render`) on top of the browser package: exported
  `browser.Open` / `Session.NewPage` / `Page` (Navigate, Eval, SetViewport,
  WaitReady, WaitFor, WaitFrames, Screenshot) — no Node/Playwright, plain Go +
  gorilla/websocket CDP. `render.Host.RenderHTML` renders a local HTML file or
  inline HTML to PNG/JPEG with viewport control and an optional WaitJS condition;
  CLI: `vivat browser shot <file.html> --out out.png [--width N --height N]
  [--format png|jpeg] [--wait-js EXPR] [--json]`. Tests render a canvas page and
  verify pixel colours + JPEG/WaitJS.

- Light browser pipeline (`internal/browser` + `vivat browser status|path|smoke|install`):
  resolves the **system Chromium** first (Edge on Windows, Chrome on macOS,
  chrome/chromium on Linux) via VIVAT_BROWSER_BIN / config browser.path, then a
  previously installed Chrome for Testing. `browser install` is an opt-in fallback
  (CfT index → download → extract to $VIVAT_HOME/browsers/chrome-<ver>,
  VIVAT_CFT_INDEX_URL / --index-url for mirrors). Headless launch
  (`--headless=new --remote-debugging-port=0`) + minimal Go CDP client
  (gorilla/websocket; no Node/Playwright); `browser smoke` probes WebCodecs on a
  file:// page (secure context) — videoEncoder / audioEncoder / H.264 / AAC /
  OffscreenCanvas. doctor now reports the resolved browser.

- Config & status: `vivat config get|set|path` (dotted keys, unknown keys rejected),
  `vivat status [--json]`, `vivat init [--non-interactive]` (interactive wizard when
  stdin is a TTY).
- Agent onboarding: `vivat skill print|install [--agent claude|codex|cursor|craft|all]`
  (official SKILL.md), `vivat mcp --install claude|cursor|codex` (writes ~/.claude.json,
  ~/.cursor/mcp.json, ~/.codex/config.toml; idempotent).
- Local daemon: `vivat serve [--addr] [--port]` and `vivat ui` (opens browser) serving
  the embedded WebUI (overview/generate/assets/tasks/config) and JSON API:
  /api/health, /api/status, /api/config, /api/providers, /api/models, /api/tools,
  /api/assets (+ /blob), /api/tasks, /api/generate, /api/doctor.

- Tool surface & MCP (P2a): `internal/toolbox` catalog (6 tools, each in one core pack:
  generate/tasks/assets/models/config/doctor), composite packs (`core`, `image-studio`,
  `video-editor`, `all`), `platformPacks` in config (cli/webui=all, mcp=core),
  `vivat tools ls|size|packs [--platform] [--json]` (schema byte budget),
  `vivat mcp [--pack|--toolsets|--tools]` stdio JSON-RPC server (initialize /
  tools/list / tools/call), `vivat mcp --print-config claude|codex|cursor|json`.
  MCP config writes (`vivat_config provider_add/remove`) are gated on
  `tools.allowConfig=true`; `internal/doctor` now shared by CLI and MCP.

- Provider config for agents: `provider add --key-env <VAR>` (key read from an env
  var, never echoed), `--add-model/--remove-model` without re-supplying the key,
  `vivat provider test <id> [--network] [--json]`, `vivat config show [--json]` (redacted).

### P1 — generation closed loop (local)

- Provider config: `vivat provider add|list|show|remove` (BYOK channel: protocol,
  apiKey, baseUrl, models, headers, transport, defaults) stored in `~/.vivat/config.json`.
- Protocol host (`internal/host`): create → poll (backoff) → result; upload step
  support (`MediaUploadAdapter`, `media.uploadId`), independent result endpoints,
  bearer/header/query/basic/anthropic/google-api-key auth; local/private endpoints allowed.
- Generation (`internal/gen`): `vivat gen image|video|audio|transcription` with
  `--ref/--video-ref/--audio-ref` (path | URL | asset:<id>), `--opt ns.key=v`,
  `--extra k=v`, `--dry-run` (plan, masked URL, summarized body), `--json`.
- Model identity: `<provider>/<model>`; bare model names resolve only with a
  capability default, alias, or a single provider; ambiguity is an error listing candidates.
- Local asset store (`internal/assets`): content-addressed blobs + metadata
  (`~/.vivat/assets`), dedupe, provenance (provider/protocol/model/jobId).
- Jobs (`internal/jobs`): JSON records under `~/.vivat/jobs`; `vivat task list|show`.
- Assets CLI: `vivat asset list|show|get <id> [--out]`.
- Tests: httptest end-to-end (`host`, `gen`, `cli`) plus batching for resolve-target.

## 0.1.0-dev (P0 scaffold)

- Repository scaffold: `cmd/vivat`, `internal/cli`, `internal/config`, `internal/version`.
- Vendored from open-ai-canvas (MIT): `internal/protocol` (+ tests, 23 doc embeds),
  `internal/storage` (+ kernel/outbound), `internal/providercatalog` (+ catalog.json),
  `internal/agent/tool`.
- 119 protocol manifests embedded under `internal/manifests/`; test fixtures
  (`plugin-packages/*.yingce-plugin`) generated by `scripts/gen-plugin-fixtures.py`.
- CLI: `vivat version`, `vivat doctor [--json]`, `vivat protocol list|show [--json]`.
- JSON output contract: `{"format":"vivat.cli-*@1", …}` + stable exit codes.
