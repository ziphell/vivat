<p align="center">
  <img src="site/public/brand/logo-lockup.svg" width="300" alt="vivat">
</p>

<p align="center"><strong>vivat</strong> is the AI video agent CLI — generate, understand and edit media from the terminal, or from an agent through MCP.</p>

<p align="center"><a href="https://vivat-ai.com">vivat-ai.com</a> · <a href="#install">Install</a> · <a href="#repository-layout">Repository layout</a> · <a href="#design-decisions">Design decisions</a> · <a href="https://www.npmjs.com/package/vivat-cli">npm</a></p>

Like Ollama hides model-runner differences, vivat hides the differences between image / video / speech / music generation APIs behind one CLI, one local engine and one asset library — and turns every input and output into a reusable **asset**.

## Project background

Creators and coding agents work with a growing list of media providers — Volcengine Ark (Seedream / Seedance / Seed Audio), DashScope, Gemini, MiniMax, WaveSpeed, Runway-compatible endpoints, … — each with its own request shape, upload rules, async task model and error quirks. Scripts pile up per vendor; outputs land in random folders; an agent cannot move one model's output into another model or edit what it generated.

vivat's position: **the CLI is the interface, and the local asset library is the authority.**

- **One manifest per API.** `internal/manifests` holds 126 bundled protocol manifests (a JSON description of endpoint, auth, request/response mapping and validation). `internal/protocol` executes any of them, so a new vendor is data, not code. Third-party agents can extend protocols at runtime: `vivat plugin init|validate|pack|add` creates a `.yingce-plugin` and installs it under `$VIVAT_HOME/plugins`, which is scanned on every command (no vivat upgrade needed).
- **Local-first, BYOK.** Provider keys live in `~/.vivat/config.json`; there is no vivat account and no relay. Object storage (Aliyun OSS / Tencent COS / Qiniu / Volcengine TOS / S3) is optional — only used when a protocol needs a public URL or you call `vivat asset url`.
- **Three dimensions: tasks, resources, assets (ADR 0013).** A *task* is one execution record (`job_…` / `exp-…`; status, progress, cost, output refs — owns no files). A *resource* is anything reusable: projects/timelines, drafts, local models/runtimes, provider config, scratch (`$VIVAT_HOME/tmp`), caches (prepared evidence, vectors), your files. An *asset* is an explicit, durable work in the local library (`asset_<id>` / `asset:<id>`) — only generation outputs, exports without `--out`, `asset add`/uploads and `--save` enter it. Inspection/transform outputs default to scratch files; `--out` writes a file only; local inputs are referenced in place.
- **Agent-native.** Every command speaks `--json` with stable exit codes. `vivat mcp` serves a fixed tool catalog over stdio (packs/surfaces narrow it; `vivat tools ls` lists it); `vivat skill install` drops a SKILL.md into your agent.
- **Understand → edit → deliver.** Probe, frames/contact sheets, ASR → text + SRT, audio and beat detection run locally. Edits are a text timeline (TLML) with revisioned op batches, rendering/snapshot/storyboard, subtitles, audio effects and BS.1770 loudness normalization, chroma key/outline, transparent GIF/WebP/WebM exports, FCPXML and 剪映 drafts. On long timelines use `state` filters (`--track/--kind/--from/--to/--limit/--no-text`) and `read` / `grep` / `at` / `refs` for targeted lookups.
- **Local semantic search (explicit).** `vivat embed install` downloads the local EmbeddingGemma 2 q4 model (text + vision, 301 MiB, WebGPU) — it never indexes anything by itself. The index is built only when asked: `vivat embed index [--videos]`, MCP `vivat_asset action=index`, `POST /api/embed/index`, or the WebUI 「建立嵌入索引」button; the button also shows pending/stale record counts (opt in to automatic syncs after HTTP uploads, CLI `gen` outputs and `asset add` with `vivat config set embed.autoIndex true`; default off). Deleting an asset prunes its vector records. `vivat asset search <query>` searches text→assets (`--kind`, `--min-score 0-1`, `--hybrid` fuses keyword matches), `vivat asset search --image <asset:<id>|path>` finds similar assets (以图搜图); results carry kind (`image|frame|prompt|text|transcript`), score, assetId/parent and atSec (video frame hits point at the video + timestamp; WebUI frame tiles show the frame and clicking seeks the video player to it). `vivat embed index --videos --video <asset|name> --video-sampling changes` narrows video frame sampling.
- **Local OCR (PP-OCRv6).** `vivat ocr install` downloads the local PP-OCRv6 small detection+recognition ONNX models (~30 MiB, Apache-2.0, 50 languages including Japanese) and the onnxruntime-web WebGPU runtime; `vivat ocr <video|image|asset>` extracts hard subtitles / visible text in the render host (WebGPU, WASM fallback; images run as a single full-frame OCR pass and JPEG EXIF orientation is normalized with `imageOrientation: from-image`) with frame sampling (`--fps`, `--from/--to`, `--max-frames`), cue merging and `--min-score/--min-duration` filtering. Outputs are draft subtitle files under `$VIVAT_HOME/tmp` by default; `--out` writes a file only; `--save` stores the SRT as a subtitle asset (`Source.kind=ocr`, `Parent` = source video asset). OCR tasks are recorded as `capability=ocr` jobs; cues become indexed `transcript` records with `engine=ocr` and `atSec` (they coexist with ASR `engine=asr` transcripts for the same video, and hybrid keyword search scans timed-text snippets). Languages: 50 (Simplified/Traditional Chinese, English, Japanese + 46 Latin-script); Korean/Thai/Cyrillic/Arabic are not covered by PP-OCRv6. Only the small tier is shipped (tiny lacks Japanese and offers only ~20–30% faster inference; medium is too heavy for local video OCR).
- **Local WebUI.** `vivat serve` embeds a quiet studio dashboard (生成 · 对话 · 资产 · 任务 · 项目 · 设置) over the same `/api/*` the CLI uses — prompt-first generation with quotes and budget, the built-in agent transcript, the asset library (作品) with search/upload/detail, a separate task list (任务: status/progress/cost/output refs), the project NLE, and settings for providers / tools / usage. Sources in `web/` (Vite + React + TS); the built bundle is embedded from `internal/webui/dist`.

The name is Latin *vivat* — "may it live / long live".

> **Status: `0.1.14`** — generation (image / video / audio / music / TTS / transcription / text, video dubbing), understanding, timeline (audio effects, loudness normalization, chroma key/outline, transparent GIF/WebP/WebM, navigation and state filters), SRT, runtime protocol plugins, pricing quotes/budget/usage, surfaces, local ASR, local PP-OCRv6 subtitle OCR, local embedding + semantic asset search, the built-in media agent (`vivat agent`), MCP and the React WebUI are in. The WebUI includes an in-page Canvas NLE with an Agent side panel, and Projects group multiple timelines with shared media/fonts/templates. Deferred items (streaming output, verifier, remaining creative-tool gaps) are tracked in [docs/decisions](docs/decisions).

```bash
vivat provider add ark-main --protocol volcengine-ark-video --key $ARK_KEY --model seedream-5-lite
vivat models list
vivat gen image --provider ark-main --model seedream-5-lite --prompt "a cat" --json
vivat task list
vivat asset get asset_… --out out.png

# local semantic search (explicit): download model -> build index -> search
vivat embed install && vivat embed index --json
vivat asset search "invoice 发票" --hybrid --min-score 0.2 --json
vivat asset search --image asset:asset_… --json

# extend protocols at runtime (no upgrade): scaffold -> validate -> pack -> add
vivat plugin init my-provider --capability text
vivat plugin validate my-provider
vivat plugin pack my-provider --out my-provider.yingce-plugin
vivat plugin add my-provider.yingce-plugin

# local cost audit: price packs are plain JSON under $VIVAT_HOME/prices
vivat price add docs/pricing-packs/volcengine-ark-seed-audio.json
vivat gen audio … --dry-run --json     # plan.quote: pre-run cost quote (exact | estimated)
vivat gen audio … --max-cost 1.5       # refuse to run if the quote exceeds the cap
vivat task show job_<id> --json        # job.quote + job.billing: cost, mode, normalized usage
```

## Product shape

```
vivat            CLI client (--json, stable exit codes)
vivat serve      local daemon + embedded WebUI (assets / tasks / timeline / config);
                 prints a /?token=… URL — /api/* needs Authorization: Bearer <token> (--no-auth disables)
vivat mcp        MCP server (tools per pack/surface: generate / understand / ask / recording / image / video /
                 ocr / asset / tasks / timeline / project / voices / models) + skill; `--surface <name>` narrows
vivat agent      built-in media agent (one-shot or REPL over the same toolbox; sessions/memory/skills
                 under $VIVAT_HOME; approvals + --max-steps/--max-cost/--json; `--agent <id|file.json>`
                 picks a composable agent definition, default `default` / `editor` / `analyst`)
vivat agents     agent definitions in $VIVAT_HOME/agents/*.json: tools / skills / instructions /
                 limits / policy, single-inheritance `extends`, `ls|show|new|explain|rm`
vivat capabilities  one discoverable catalog over tools, skills and configured models with source,
                 policy, availability and the reason something is unavailable (`ls|show`)
vivat surface    named exposure presets: which tools, models and policies an entry point may use
                 (`set/list/show/resolve/rm`; bind with `--surface` or `VIVAT_SURFACE`)
vivat pack       capability packs (tool subset + skills + model defaults)
vivat update     self-update from the channel manifest on dl.vivat-ai.com
```

v1 is **local-first and single-user (BYOK)**: providers are direct API keys, assets live in
`~/.vivat`, object storage is optional.

### What is in the box

| Area | Commands |
| --- | --- |
| Providers & protocols | `provider add/list/show/test/remove`, `protocol list/show`, `plugin init/validate/pack/add/list/remove/dir`, `models list`, `voices` |
| Generate | `gen image\|video\|audio\|transcription\|text` (+ video dubbing via `--video-ref` / `--srt-ref`; `--background` returns a job id), `task list/show/wait/resume/cancel/prune` (`--kind all|generate|export|index`) |
| Understand | `understand <media>` (frames + ASR + vision analysis), `ask` (secondary text/vision model with threads), `recording probe/frames/analyze/sheet/audio/beats/loudness` |
| Local OCR | `ocr <video\|image\|asset>` (local PP-OCRv6 hard-subtitle / visible-text OCR: draft SRT by default, `--out` file only, `--save` subtitle asset), `ocr install/status/remove` |
| Local media | `image info/resize/thumbnail/crop/rotate/convert/cutout`, `video probe/trim/split/compress/crop/mute/extract-audio` (outputs default to scratch files: `--out` writes files only, `--save` stores library assets), local models `asr|embed|cutout|ocr install|status|remove` |
| Assets & search | `asset ls/search/show/get/add/delete/url`, `embed install/status/remove`, `embed index/query/text/image/search`, `storage status/gc`, `draft`, `tmp` |
| Cost audit | `price list/show/validate/add/remove/dir/test` (price packs in `$VIVAT_HOME/prices`) → `job.quote` / `job.billing` on tasks; `usage [--month]` cost report; `gen --max-cost` budget gate |
| Projects & timelines | `project create <name>` / `project list` (named projects in `$VIVAT_HOME/projects`), `project show <name>`, `project rename <name> --name <new-name>`, `project timeline list/create/duplicate/rename/remove/move <name> …`, `project export <name> <timeline...> [--all]`; `timeline … [--project <name> --timeline <id>]`; timeline verbs `create/state/read/grep/at/refs/apply/snapshot/storyboard/export/srt/check/vocabulary/preview/probe/beats/loudness/templates/fonts/fcpxml/jianying/components/subtitles` |
| Agent surface | `mcp [--surface <name>]`, `surface list/show/resolve/set/rm`, `skill print/install/list/show/new`, `tools ls/size/packs` (+ `--surface`), `capabilities ls/show`, `agents ls/show/new/explain/rm` |
| Built-in agent | `agent [prompt...] [--agent <id|file.json>]` (one-shot / REPL; composable definition → immutable tool/skill/model/limits/policy plan; approvals, budget, `--json` events, session composition record), `session list/show/tree/resume/fork/clone/rm`, `memory show/edit/append/clear` |
| Operations | `doctor`, `status`, `init`, `config show/get/set/path`, `update`, `version` |

### WebUI (`vivat serve`)

The dashboard is a React app (Vite + TS, sources in `web/`, built to `internal/webui/dist` and embedded in the binary) served at `/`. It is a local workbench over the same `/api/*` the CLI uses:

The UI follows a calm, low-chrome layout: warm paper surfaces, hairline rules, one accent, a light/dark theme that follows the system (a toggle in the sidebar cycles auto → light → dark), and progressive disclosure for anything technical. The interface language follows the browser (`zh*` → 中文, `en*` → English, anything else defaults to English); the sidebar language button switches between English and 中文 at any time and remembers the choice (`localStorage` `vivat.lang`). Six destinations live in the left sidebar:

- **生成 (Create)** — a prompt-first composer: capability switch (图像 / 视频 / 音频 / 转写 / 文本), model picker, large prompt area with references (asset picker, local path, URL) and the essential controls for that capability (aspect chips, size, count / duration / transcript format); quality, audio, watermark, budget, timeouts, idempotency, `provider_options` and `extra` live under **更多选项**. **预估** runs the dry-run plan and shows a quote from installed price packs; **生成** runs a background job (or sync when 后台任务 is off) and the result appears on the stage with open / copy-id / use-as-reference actions and a filmstrip of this session's results.
- **对话 (Agent)** — the built-in media agent (`vivat agent`) as a calm console: session list on the left; transcript with user bubbles, assistant prose (light Markdown rendering), and tool calls / reasoning collapsed into one quiet **活动 · N 个工具** disclosure per turn (expand for arguments, reasoning, result previews and generated-asset thumbnails). Composer sends with ⌘/Ctrl+Enter; **选项** holds auto-approve / max steps / budget. Runs use the CLI's loop (`POST /api/agent/run {background:true}` → `GET /api/agent/runs/<id>`, `POST .../cancel`); **approvals** pause a paid/write tool call and show a prominent card (allow once / always for this run / reject with optional reason). Assistant messages can be forked into a new session (`POST /api/agent/sessions/<id>/fork`); sessions live under `$VIVAT_HOME/sessions`. Non-streaming output; usage is recorded on the session.
- **资产 (Library)** — the asset gallery (explicit works/references only). Tiles show media previews with model/source and size; filters + search on top, plus a semantic-search toggle (语义, with kind chips) and an explicit embedding-index button (建立嵌入索引 / 更新嵌入索引, showing pending/stale counts — indexing is explicit by default; opt-in `embed.autoIndex` can auto-sync). Click a tile for a detail drawer (large preview, metadata, 用作参考, 找相似 for images, open, copy ref, delete — deleting also prunes its vector records; frame/transcript search hits seek the player to their timestamp). Upload from the button or by dropping files anywhere on the page. APIs: `/api/assets`, `/api/assets/<id>/blob`, `/api/assets/<id>/frame?at=&max_edge=`, `POST /api/assets/<id>/url`, `DELETE /api/assets/<id>`, `/api/assets/search?q=|image=&kind=&min_score=&hybrid=1`, `/api/embed/index`, `/api/tasks`.
- **任务 (Tasks)** — execution records (generation, transcription, export, embedding index) with live status, duration, progress, cost when priced and output thumbnails; the same records as `vivat task list|show|wait|cancel`. Tasks are not the asset library: canceling/pruning a task never removes an asset.
- **项目 (Projects)** — a vivat project is a folder with `vivat.project.json` that groups multiple timelines and shared `media/`, `fonts/`, `templates/`, `notes/`; named projects live in `$VIVAT_HOME/projects` and are addressed by name everywhere (`vivat project create <name>`, `vivat project list`, `--project <name>`, `vivat project timeline … <name>`, `vivat project export <name> …`). The Projects page lists named projects as cards and creates new ones by name; opening one hides the sidebar and switches to a full-screen NLE with a slim header (back, project name, timeline tabs, **导出**, more menu: 复制为 / 重命名 / 设为默认 / 重命名项目 / 删除时间线). Each timeline is a tab in the in-page Canvas NLE (no iframe, no sub-app), edited directly over the Go-authoritative document — tracks/clips/overlays, ruler/playhead/zoom, drag-move, trim, split (`S`), delete/duplicate, canvas click-select + drag/resize overlay boxes, Inspector for clip/overlay/track fields, undo/redo via Go snapshots with per-timeline undo/redo/playhead/selection preserved across tab switches, in-page playback with audio graph/fonts/motion workers, Check/Export, plus the older raw-ops/state/snapshot/storyboard tools in 高级与导出. **导出** opens a dialog where any subset of timelines (by name/id) can be rendered with a chosen container/preset/quality; the project media/fonts/templates bin adds shared assets to the active timeline. A timeline **Agent** sidebar runs the same background agent with `vivat_project` / `vivat_timeline` / `vivat_timelines` context (plus path/revision/selection/playhead), refreshes the timeline after `vivat_timeline` writes, and shares revision CAS with human edits. APIs: `GET/POST /api/project`, `/api/project/rename`, `/api/project/timeline/{create,duplicate,rename,remove,move}`, `GET /api/project/resources`, `GET /api/timeline/doc|revision|probe`, `POST /api/timeline/restore`, `GET /api/media?path=&timeline=` (path-allowlisted local media with Range).
- **设置 (Settings)** — six quiet sections: **供应商** (add/edit/test/delete providers; secrets are write-only and blank inputs keep stored values), **本地模型** (ASR / embedding / cutout local models: installed state and install/remove buttons — installing the embedding model never auto-builds the index), **工具** (the MCP tool catalog with forms generated from each tool's JSON schema; `POST /api/tool/<name>` runs the same handler agents call), **用量** (local cost report by month or all time, same numbers as `vivat usage`), **服务** (status: version, paths, browser, counts, and `doctor` checks), **配置** (browser, storage/OSS, disabled tools, model capabilities, and the redacted effective config). Plugins, surfaces and price packs are managed from the CLI (`vivat plugin`, `vivat surface`, `vivat price`) and their JSON APIs; prices still drive the quotes shown in 生成 and 用量.

Notes: `vivat agent` records its text-step token usage on sessions (`vivat session show`), not in `vivat usage` (which sums job billing). `vivat agent --max-cost` relies on the same price-pack quote as `vivat gen`; without a matching price pack the injected cap makes generation tools refuse to run. Agent definitions (`vivat agents explain`) show the resolved tools/skills/model/limits/policy, environment facts (Chromium, object storage) and which scoped model skills match configured models; model/provider-specific usage lives in scoped skills (`seed-audio-1-5`, `seed-audio-dubbing`, `seed-audio-separate`, `doubao-tts`, plus plugin-contributed skills) named by `vivat_models` `usageSkills`, and `limitations` reports when local media needs a public URL (`storage.oss`). Provider-wide request defaults live in `providers.<id>.requestDefaults` (`vivat config set providers.<id>.requestDefaults '{...}'`; explicit call arguments win). Installed plugins can also contribute declarative tools (`contributes.tools`: a wrapper over a builtin tool with `fixed` args + `map` paths + `inputSchema`, opt-in via `plugin:<id>` pack or explicit include) and model skills (`contributes.skills`); the WebUI Agent page and NLE sidebar select the agent definition per run.

**Developing the UI:** `make web-install` once, then run `vivat serve --no-auth --port 11616` and `make web-dev` (Vite on :5173 proxies `/api` to the daemon — HMR + React DevTools). `make web-build` rebuilds `internal/webui/dist` (commit it so `go build` and releases need no node). Offline API reference: `GET /api/tools` (schemas), `POST /api/tool/<name>`, `GET /api/models`, `/api/usage`, `/api/plugins`, `/api/surfaces`, `/api/prices`, `/api/voices`.

- **Subtitles**: `vivat gen transcription … --srt subs.srt` writes SRT from ASR segments; `vivat timeline srt import|export` moves SRT in and out of the caption track (burned into rendered frames); `vivat asset url <srt asset>` materializes an asset to a fetchable object-storage URL (e.g. an SRT link for a video dubbing / translation API). Built-in transcription protocols include `dashscope-qwen-asr` (Qwen-Audio-ASR on DashScope, sentence-level timeline and SRT) alongside OpenAI-compatible, MiniMax and Volcengine; plugin packages using the Yingce `response.segments` shape also produce timed segments and SRT.

### Install

```bash
# npm
npm install -g vivat-cli          # stable
npm install -g vivat-cli@next     # prerelease (e.g. 0.1.0-dev.1)

# one-line installers (binaries + update manifest served from dl.vivat-ai.com)
curl -fsSL https://vivat-ai.com/install.sh | sh          # macOS / Linux -> ~/.local/bin
irm https://vivat-ai.com/install.ps1 | iex               # Windows -> %LOCALAPPDATA%\Programs\vivat

# self-update
vivat update --check     # report current vs the channel manifest
vivat update             # download, verify SHA-256, replace the running binary
```

Platforms: Windows, Linux and macOS on `amd64` / `arm64`.

Release binaries and the channel manifests (`update/stable.json`, `update/next.json`) live at
`https://dl.vivat-ai.com` (R2 bucket behind the `vivat-ai.com` zone); `vivat update` defaults to
the `next` channel on prerelease builds and `stable` on releases (`--channel` / `VIVAT_UPDATE_CHANNEL`
to override). See [docs/decisions/0007-cli-distribution-and-self-update.md](docs/decisions/0007-cli-distribution-and-self-update.md).

The `vivat-cli` npm package is a tiny Node shim that resolves the Go binary from a
platform package (`vivat-<os>-<arch>`) installed as an optional dependency — no
postinstall download. Build the packages locally with
`node scripts/build-npm.mjs --version <semver>`; see [npm/README.md](npm/README.md)
for the publish checklist and the tag-driven GitHub Actions workflow.

The landing page lives in [site/](site/README.md) (Cloudflare Worker static assets, deployed with
`cd site && cf deploy ./public`); publish a release with `node scripts/publish-cli.mjs --version <semver>`
(CI: `.github/workflows/publish-cli.yml`, needs `CLOUDFLARE_API_TOKEN` / `CLOUDFLARE_ACCOUNT_ID` secrets).

## Repository layout

```
cmd/vivat/               CLI entry point
internal/cli/            command dispatch, JSON envelopes, doctor, protocol inspection
internal/config/         ~/.vivat/config.json (+ VIVAT_HOME)
internal/manifests/      embedded protocol manifests (126 plugins)
internal/protocol/       manifest-driven protocol engine (expression eval, adapter, validation, response mapping)
internal/gen/ genbg/     generation pipeline (media refs, upload cache, background jobs, preflight)
internal/assets/         content-addressed local asset library; materialize/ = OSS links; storage/ = backends
internal/jobs/           job records (remote task ids, resume)
internal/understand/ ask/ recording/ llmthread/   media understanding, threads, local probes (frames, ASR, beats)
internal/ocr/            local PP-OCRv6 OCR models, runtime and subtitle/visible-text recognition
internal/timeline/       TLML model, ops, rendering, export (MP4/WebM/MP3), SRT, FCPXML, 剪映, preview runtime
internal/subtitles/      SRT parse/format
internal/voices/         embedded Doubao TTS 2.0 / 3.0 voice catalogs
internal/render/ exportjob/ imageops/ browser/   Chromium rendering, export jobs, image transforms
internal/mcp/ skill/ server/ webui/ toolbox/     MCP server, SKILL.md, local daemon + embedded WebUI (dist), tool packs
internal/usage/          local cost-audit report shared by `vivat usage` and GET /api/usage
web/                     dashboard sources (Vite + React + TS); `make web-build` → internal/webui/dist
internal/update/         self-update (channel manifest, SHA-256 verified download, in-place replace)
internal/outbound/       outbound HTTP policy (timeouts, proxy, SSRF guards)
internal/kernel/         error codes and shared helpers
internal/providercatalog/  provider/model catalog seed + pricing helpers
internal/agent/tool/     tool policy metadata (Kind, approval, schema)
plugin-packages/         generated test fixtures (.yingce-plugin zips + manifest copies)
scripts/                 build-npm, publish-cli, fixture generation, provider catalog data
site/                    vivat-ai.com landing page + installers (Cloudflare Worker static assets)
docs/decisions/          architecture decision records
```

## Development

```bash
make build          # bin/vivat
make test           # go test ./...
make fixtures       # regenerate plugin-packages/ from internal/manifests/
make fmt-check
```

Requires Go 1.25+. Test fixtures under `plugin-packages/` are generated from
`internal/manifests/` by `scripts/gen-plugin-fixtures.py` and committed so a
plain `go test ./...` works on a fresh clone.

Site + release tooling needs Node 22+ and the Cloudflare CLI (`npm i -g cf`, `cf auth login`).

## Design decisions

Architecture decisions are recorded in [docs/decisions/](docs/decisions/):

- [0001 — v1 scope](docs/decisions/0001-v1-scope.md)
- [0002 — The local asset library is the authority](docs/decisions/0002-local-assets-are-authoritative.md)
- [0003 — Reference media transport: protocol declaration + provider override](docs/decisions/0003-reference-media-transport.md)
- [0004 — Remote upload ids cached per tenant (credential fingerprint)](docs/decisions/0004-remote-upload-cache-scope.md)
- [0005 — High-level understanding: Responses session + bounded media loop (planned)](docs/decisions/0005-understand-subagent-responses-session.md)
- [0006 — WebUI NLE (implemented: in-page Canvas NLE, Go-authoritative ops/restore, Agent sidebar)](docs/decisions/0006-webui-nle.md)
- [0007 — CLI distribution and self-update via vivat-ai.com](docs/decisions/0007-cli-distribution-and-self-update.md)
- [0008 — Pricing and cost audit](docs/decisions/0008-pricing-and-cost-audit.md)
- [0009 — Surfaces](docs/decisions/0009-surfaces.md)
- [0010 — Embedded media agent (CLI-first, closed tool surface)](docs/decisions/0010-embedded-agent.md)
- [0011 — Agent composition control plane: capability catalog, agent specs, scoped skills](docs/decisions/0011-agent-composition.md)
- [0012 — File organization: the asset library is explicit; scratch, cache and user files](docs/decisions/0012-file-organization-and-the-asset-library.md)
- [0013 — Three dimensions: tasks, resources, assets](docs/decisions/0013-tasks-resources-assets.md)
- [0014 — Local embedding (EmbeddingGemma 2) and semantic search](docs/decisions/0014-local-embedding-and-semantic-search.md)
- [0015 — Local video OCR (PP-OCRv6) and timed-text index coexistence](docs/decisions/0015-local-video-ocr.md)
- [0039 — Timeline navigation and state filters (agent tool surface)](docs/decisions/0039-timeline-navigation-and-state-filters.md)

## License

MIT — see [LICENSE](LICENSE).
