<p align="center">
  <img src="site/public/brand/logo-lockup.svg" width="300" alt="vivat">
</p>

<p align="center"><strong>vivat</strong> is a local-first home for AI filmmaking — write the story, produce every shot with the models you choose, and cut it into a finished film.</p>

<p align="center"><a href="https://vivat-ai.com">vivat-ai.com</a> · <a href="#install">Install</a> · <a href="#repository-layout">Repository layout</a> · <a href="#design-decisions">Design decisions</a> · <a href="https://www.npmjs.com/package/vivat-cli">npm</a></p>

AI can generate a shot in seconds. A film is harder: a story has to hold, characters have to stay true, shots have to be chosen, and the cut has to mean something. That work still breaks across prompt tabs, chat threads, export folders and editors — every handoff losing a little intent.

vivat is built for the whole arc: one place where a story lives from its first line to its final cut, with plain files, a local library and your own provider keys. Work from the terminal, through an agent, or in the built-in WebUI.

## Why vivat

The model layer changes every week — Volcengine Ark (Seedream / Seedance / Seed Audio), DashScope, Gemini, MiniMax, WaveSpeed, Runway-compatible endpoints, each with its own request shape, upload rules, async task model and error quirks. A studio should not have to rebuild its pipeline every time the best model changes.

The harder gap is not generation. It is making: scripts scattered across docs, prompts lost in chats, takes stacking up unnamed, edits living in another world. What is missing is a home where a story can stay whole — where the script, the shots and the cut share one truth, and where people and agents can pick up the work without losing the thread.

**vivat is that home. The story comes first; the models serve it; the work stays yours.**

### The ideas that shape it

- **The story comes first.** Stories are explicit XML sources in one episode directory — `script.xml` (scenes → beats → typed blocks with scene cards, beat roles, pacing targets, a knowledge ledger and POV packets), optional `ip.xml` (IP kernel canon) and `series.xml` (multi-episode continuity) — read like a code repository (`outline` / `read` / `grep` / `refs`), checked deterministically (plot, writing, flags replay, kernel anchoring, pacing) plus optional deterministic LLM scans (`leakscan`, `personascan`: temperature 0, cached per content). A thin **shot production ledger** (`shots.xml`, ADR 0042) sits beside the script: decisions only (selected/approved takes, requirement overrides, style anchors), while requirement fingerprints, candidate takes (jobs tagged `meta {shot, script, requirement}` or attached after the fact), staleness and coverage are derived. `story shots produce` generates a take from the requirement, `story to-timeline` projects the episode (ledger selection → `shot.ref` → text card) into a TLML timeline ready for editing.
- **Every model serves the story, without lock-in.** `internal/manifests` holds 135 bundled protocol manifests (a JSON description of endpoint, auth, request/response mapping and validation). `internal/protocol` executes any of them, so a new vendor is data, not code. Third-party agents can extend protocols at runtime: `vivat plugin init|validate|pack|add` creates a `.yingce-plugin` and installs it under `$VIVAT_HOME/plugins`, which is scanned on every command (no vivat upgrade needed).
- **Yours, by design.** Provider keys live in `~/.vivat/config.json`; there is no required vivat account and no relay — the built-in `vivat-api` catalog is optional one-command onboarding (`vivat connect vivat-api`). Object storage (Aliyun OSS / Tencent COS / Qiniu / Volcengine TOS / S3) is optional — only used when a protocol needs a public URL or you call `vivat asset url`. With a vivat-maas account you can skip OSS entirely: `vivat config set storage.backend vivat` uses the account's Files API (`/v1/files`, sha256-deduplicated, server-managed TTL; credentials reused from `vivat connect vivat-api`, or set `storage.vivat.baseUrl` / `storage.vivat.apiKey`).
- **Three dimensions: tasks, resources, assets (ADR 0013).** A *task* is one execution record (`job_…` / `exp-…`; status, progress, cost, output refs — owns no files). A *resource* is anything reusable: projects/timelines, drafts, local models/runtimes, provider config, scratch (`$VIVAT_HOME/tmp`), caches (prepared evidence, vectors), your files. An *asset* is an explicit, durable work in the local library (`asset_<id>` / `asset:<id>`) — only generation outputs, exports without `--out`, `asset add`/uploads and `--save` enter it. Inspection/transform outputs default to scratch files; `--out` writes a file only; local inputs are referenced in place.
- **For people and agents alike.** Every command speaks `--json` with stable exit codes. `vivat mcp` serves a fixed 16-tool catalog over stdio (core enables 14; packs/surfaces narrow it, `vivat tools ls` lists it); `vivat skill install` drops a SKILL.md into your agent, and the embedded WebUI gives you the same surface visually.
- **The cut is text, and it renders.** Probe, frames/contact sheets, ASR → text + SRT, audio and beat detection run locally. Edits are a text timeline (TLML) with revisioned op batches, rendering/snapshot/storyboard, subtitles, audio effects and BS.1770 loudness normalization, chroma key/outline, transparent GIF/WebP/WebM exports, FCPXML and 剪映 drafts. On long timelines use `state` filters (`--track/--kind/--from/--to/--limit/--no-text`) and `read` / `grep` / `at` / `refs` for targeted lookups.
- **Local OCR (PP-OCRv6).** `vivat ocr install` downloads the local PP-OCRv6 small detection+recognition ONNX models (~30 MiB, Apache-2.0, 50 languages including Japanese) and the onnxruntime-web WebGPU runtime; `vivat ocr <video|image|asset>` extracts hard subtitles / visible text in the render host (WebGPU, WASM fallback; images run as a single full-frame OCR pass and JPEG EXIF orientation is normalized with `imageOrientation: from-image`) with frame sampling (`--fps`, `--from/--to`, `--max-frames`), cue merging and `--min-score/--min-duration` filtering. Outputs are draft subtitle files under `$VIVAT_HOME/tmp` by default; `--out` writes a file only; `--save` stores the SRT as a subtitle asset (`Source.kind=ocr`, `Parent` = source video asset). OCR tasks are recorded as `capability=ocr` jobs; cues become indexed `transcript` records with `engine=ocr` and `atSec` (they coexist with ASR `engine=asr` transcripts for the same video, and hybrid keyword search scans timed-text snippets). Languages: 50 (Simplified/Traditional Chinese, English, Japanese + 46 Latin-script); Korean/Thai/Cyrillic/Arabic are not covered by PP-OCRv6. Only the small tier is shipped (tiny lacks Japanese and offers only ~20–30% faster inference; medium is too heavy for local video OCR).
- **Local semantic search (explicit).** `vivat embed install` downloads the local EmbeddingGemma 2 q4 model (text + vision, 301 MiB, WebGPU) — it never indexes anything by itself. The index is built only when asked: `vivat embed index [--videos]`, MCP `vivat_asset action=index`, `POST /api/embed/index`, or the WebUI 「建立嵌入索引」button; the button also shows pending/stale record counts (opt in to automatic syncs after HTTP uploads, CLI `gen` outputs and `asset add` with `vivat config set embed.autoIndex true`; default off). Deleting an asset prunes its vector records. `vivat asset search <query>` searches text→assets (`--kind`, `--min-score 0-1`, `--hybrid` fuses keyword matches), `vivat asset search --image <asset:<id>|path>` finds similar assets (以图搜图); results carry kind (`image|frame|prompt|text|transcript`), score, assetId/parent and atSec (video frame hits point at the video + timestamp; transcript hits carry `engine=asr|ocr` and seek the source video; WebUI frame tiles show the frame and clicking seeks the video player to it). `vivat embed index --videos --video <asset|name> --video-sampling changes` narrows video frame sampling.
- **Local WebUI.** `vivat serve` embeds a quiet studio dashboard (生成 · 对话 · 资产 · 任务 · 项目 · 设置) over the same `/api/*` the CLI uses — prompt-first generation with quotes and budget, the built-in agent transcript, the asset library (作品) with search/upload/detail, a separate task list (任务: status/progress/cost/output refs), the project NLE, and settings for providers / tools / usage. Sources in `web/` (Vite + React + TS); the built bundle is embedded from `internal/webui/dist`.

The name is Latin *vivat* — "may it live / long live".

> **Status: `0.2.5`** — `vivat-api` gateway onboarding (`vivat connect vivat-api`, browser device authorization, live online model catalog), generation (image / video / audio / music / TTS / transcription / text, video dubbing), understanding, timeline (audio effects, loudness normalization, chroma key/outline, transparent GIF/WebP/WebM, navigation and state filters), SRT, runtime protocol plugins, pricing quotes/budget/usage, surfaces, local ASR, local PP-OCRv6 subtitle OCR, local embedding + semantic asset search, story documents (script / IP kernel / series / shot production ledger, navigation layer, checks, deterministic scans, TLML projection), the built-in media agent (`vivat agent`), MCP and the React WebUI are in. The WebUI includes an in-page Canvas NLE with an Agent side panel, the Story page (script editing, POV, checks, projection, kernel and a Shots tab), the provider-catalog onboarding wizard in Settings, and Projects grouping multiple timelines with shared media/fonts/templates. Deferred items (streaming output, verifier, remaining creative-tool gaps) are tracked in [docs/decisions](docs/decisions).

```bash
vivat connect vivat-api                     # open the browser to approve the CLI (register/login there), verify the minted key, import models + defaults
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

`vivat connect vivat-api` opens `https://vivat-ai.com/device` in your browser — sign in there, approve the CLI, and the gateway mints an `sk-vm-…` API key, which is verified against `https://api.vivat-ai.com/v1/models` and written to `~/.vivat/config.json` as providers + capability defaults (no password ever enters the terminal).

## Product shape

```
vivat            CLI client (--json, stable exit codes)
vivat serve      local daemon + embedded WebUI (assets / tasks / timeline / config);
                 prints a /?token=… URL — /api/* needs Authorization: Bearer <token> (--no-auth disables)
vivat mcp        MCP server (tools per pack/surface: generate / understand / ask / recording / image / video /
                 ocr / asset / tasks / timeline / project / story / voices / models) + skill; `--surface <name>` narrows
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
| Generate | `gen image\|video\|audio\|transcription\|text` (+ video dubbing via `--video-ref` / `--srt-ref`; `--background` returns a job id; `--meta k=v` tags the job record), `task list/show/wait/resume/cancel/prune` (`--kind all|generate|export|index`; `task list --meta k=v` filters) |
| Understand | `understand <media>` (frames + ASR + vision analysis), `ask` (secondary text/vision model with threads), `recording probe/frames/analyze/sheet/audio/beats/loudness` |
| Local OCR | `ocr <video\|image\|asset>` (local PP-OCRv6 hard-subtitle / visible-text OCR: draft SRT by default, `--out` file only, `--save` subtitle asset), `ocr install/status/remove` |
| Local media | `image info/resize/thumbnail/crop/rotate/convert/cutout`, `video probe/trim/split/compress/crop/mute/extract-audio` (outputs default to scratch files: `--out` writes files only, `--save` stores library assets), local models `asr|embed|cutout|ocr install|status|remove` |
| Assets & search | `asset ls/search/show/get/add/delete/url`, `embed install/status/remove`, `embed index/query/text/image/search`, `storage status/gc`, `draft`, `tmp` |
| Cost audit | `price list/show/validate/add/remove/dir/test` (price packs in `$VIVAT_HOME/prices`) → `job.quote` / `job.billing` on tasks; `usage [--month]` cost report; `gen --max-cost` budget gate |
| Story & shots | `story create/show/apply/check/simulate/export`, `story outline/read/grep/refs` (navigation), `story pov`, `story leakscan/personascan`, `story devices/device/instantiate`, `story kernel create/show/apply/check`, `story series create/show/apply/check/outline/grep`, `story shots create/show/apply/attach/check/produce`, `story to-timeline`; files `script.xml` / `ip.xml` / `series.xml` / `shots.xml` |
| Projects & timelines | `project create <name>` / `project list` (named projects in `$VIVAT_HOME/projects`), `project show <name>`, `project rename <name> --name <new-name>`, `project timeline list/create/duplicate/rename/remove/move <name> …`, `project export <name> <timeline...> [--all]`; `timeline … [--project <name> --timeline <id>]`; timeline verbs `create/state/read/grep/at/refs/apply/snapshot/storyboard/export/srt/check/vocabulary/preview/probe/beats/loudness/templates/fonts/fcpxml/jianying/components/subtitles` |
| Agent surface | `mcp [--surface <name>]`, `surface list/show/resolve/set/rm`, `skill print/install/list/show/new`, `tools ls/size/packs` (+ `--surface`), `capabilities ls/show`, `agents ls/show/new/explain/rm` |
| Built-in agent | `agent [prompt...] [--agent <id|file.json>]` (one-shot / REPL; composable definition → immutable tool/skill/model/limits/policy plan; approvals, budget, `--json` events, session composition record), `session list/show/tree/resume/fork/clone/rm`, `memory show/edit/append/clear` |
| Operations | `doctor`, `status`, `init`, `config show/get/set/path`, `update`, `version` |

### From first line to final cut (quick example)

```bash
vivat story create ep01 --name "雨夜"
vivat story apply ep01 --ops '[{"op":"add_scene","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT","pov":"lin","characters":["lin","mo"],"goal":"林逼问密信","conflict":"莫撒谎","outcome":"信被看到"},{"op":"add_beat","scene":"sc1","role":"turn","summary":"信落在地上"},{"op":"add_block","beat":"b1","id":"s1","kind":"shot","framing":"特写","movement":"缓推","durationSec":2,"text":"林低头看纸条"}]'
vivat story show ep01 --json                  # summary: revision, counts + outline scene window (--full for the whole document)
vivat story outline ep01 --depth beat --seconds   # index for big scripts; read / grep / refs for targeted lookups
vivat story check ep01 --json                 # plot rules, pacing, flags replay, kernel anchoring (+ shots coverage once shots.xml exists)
vivat story pov ep01 --scene sc1 --json       # POV packet: knows / learns / red-line secrets / audience / irony / state / arcs
vivat story shots create ep01                 # shot production ledger (shots.xml) beside script.xml
vivat story shots show ep01 --block s1        # derived requirement + generation prompt + gen meta hint
vivat story shots produce ep01 s1 --dry-run   # plan the generation (then without --dry-run, or vivat gen … --meta …, or shots attach --job)
vivat story to-timeline ep01 --out cut-ep01   # TLML animatic: ledger selected → shot.ref → text card, captions, markers
```

### WebUI (`vivat serve`)

The dashboard is a React app (Vite + TS, sources in `web/`, built to `internal/webui/dist` and embedded in the binary) served at `/`. It is a local workbench over the same `/api/*` the CLI uses:

The UI follows a calm, low-chrome layout: warm paper surfaces, hairline rules, one accent, a light/dark theme that follows the system (a toggle in the sidebar cycles auto → light → dark), and progressive disclosure for anything technical. The interface language follows the browser (`zh*` → 中文, `en*` → English, anything else defaults to English); the sidebar language button switches between English and 中文 at any time and remembers the choice (`localStorage` `vivat.lang`). Seven destinations live in the left sidebar:

- **生成 (Create)** — a prompt-first composer: capability switch (图像 / 视频 / 音频 / 转写 / 文本), model picker, large prompt area with references (asset picker, local path, URL) and the essential controls for that capability (aspect chips, size, count / duration / transcript format); quality, audio, watermark, budget, timeouts, idempotency, `provider_options` and `extra` live under **更多选项**. **预估** runs the dry-run plan and shows a quote from installed price packs; **生成** runs a background job (or sync when 后台任务 is off) and the result appears on the stage with open / copy-id / use-as-reference actions and a filmstrip of this session's results.
- **对话 (Agent)** — the built-in media agent (`vivat agent`) as a calm console: session list on the left; transcript with user bubbles, assistant prose (light Markdown rendering), and tool calls / reasoning collapsed into one quiet **活动 · N 个工具** disclosure per turn (expand for arguments, reasoning, result previews and generated-asset thumbnails). Composer sends with ⌘/Ctrl+Enter; **选项** holds auto-approve / max steps / budget. Runs use the CLI's loop (`POST /api/agent/run {background:true}` → `GET /api/agent/runs/<id>`, `POST .../cancel`); **approvals** pause a paid/write tool call and show a prominent card (allow once / always for this run / reject with optional reason). Assistant messages can be forked into a new session (`POST /api/agent/sessions/<id>/fork`); sessions live under `$VIVAT_HOME/sessions`. Non-streaming output; usage is recorded on the session.
- **故事 (Story)** — the script workbench (`#story`): scene/beat tree with virtualized rendering, scene cards (goal / conflict / outcome / valueShift, pacing targets), beat roles, typed blocks (prose / action / dialogue / shot with framing, movement, duration, ref), reorder buttons, POV packets (scene card, knows/learns, red-line secrets, audience/irony, memories, relations, state, arcs), checks (plot, pacing, flags replay, shot coverage) and replay steps, export / TLML projection, narrative devices, and the IP kernel view. A **镜头 (Shots)** tab shows the shot production ledger board: per-shot status (`unproduced | available | selected | approved`), requirement fingerprint, takes (from tagged jobs, linked jobs or assets) with staleness/missing flags, select-take dropdown and approve checkbox (CAS writes through `/api/story/shots/apply`), one-shot 「生成 take」 (video/image via `/api/story/shots/produce`), check issues, and a one-click ledger create when missing. APIs: `/api/story/*` (doc, source, create, apply, check, simulate, pov, outline, read, grep, refs, export, to-timeline, instantiate, devices, kernel, shots endpoints `shots`, `shots/create`, `shots/apply`, `shots/check`, `shots/produce`).
- **资产 (Library)** — the asset gallery (explicit works/references only). Tiles show media previews with model/source and size; filters + search on top, plus a semantic-search toggle (语义, with kind chips; transcript hits are badged ASR / OCR) and an explicit embedding-index button (建立嵌入索引 / 更新嵌入索引, showing pending/stale counts — indexing is explicit by default; opt-in `embed.autoIndex` can auto-sync; the 视频帧 / 强制重建 toggles send `videos` / `force` to the index job). Click a tile for a detail drawer (large preview, metadata, 用作参考, 找相似 for images, 识别字幕 (OCR) for videos/images — runs local PP-OCRv6 and saves the SRT subtitle asset, open, copy ref, copy OSS URL (materializes via `POST /api/assets/<id>/url`), delete — deleting also prunes its vector records; frame/transcript search hits seek the player to their timestamp). Upload from the button or by dropping files anywhere on the page. APIs: `/api/assets`, `/api/assets/<id>/blob`, `/api/assets/<id>/frame?at=&max_edge=`, `POST /api/assets/<id>/url`, `DELETE /api/assets/<id>`, `/api/assets/search?q=|image=&kind=&min_score=&hybrid=1`, `GET/POST /api/embed/index` (POST body accepts `force`, `kinds`, `dim`, `videos`, `video_refs`, `video_sampling`, `video_frames`, `video_max_edge`), `/api/tasks`.
- **任务 (Tasks)** — execution records (generation, transcription, OCR, export, embedding index) with live status, duration, progress, cost when priced and output thumbnails; the same records as `vivat task list|show|wait|cancel`. Kind filter chips (全部 / 生成·转写 / 索引 / 导出) and **清理 7 天前的已结束任务** run `GET /api/tasks?kind=&since=&limit=&offset=` and `POST /api/tasks/prune {older_than,dry_run}` (also MCP `vivat_task action=prune`). Rows for jobs with an upstream HTTP trace show a **Trace** button that opens the trace viewer (HTTP events as cards: method/URL/status/duration/error, request/response headers & pretty JSON with media placeholders, base64 `data:` image/video/audio media rendered inline (including headerless `data:;base64,…` / bare base64 detected by magic bytes: PNG/JPEG/GIF/WebP/BMP/WAV/MP3/OGG/FLAC/MP4/M4A/MOV/WebM), http(s) URL fields and request URLs shown as links that open in a new tab, raw JSONL download, delete; `GET /api/traces`, `GET/DELETE /api/traces/<jobId>`, `GET /api/traces/<jobId>/raw`). Traces are written only when requested per job (`trace: true` on `POST /api/generate` / MCP `vivat_generate` / 生成→更多选项→记录 Trace, or CLI `--trace` / `VIVAT_TRACE=1`). Tasks are not the asset library: canceling/pruning a task never removes an asset.
- **项目 (Projects)** — a vivat project is a folder with `vivat.project.json` that groups multiple timelines and shared `media/`, `fonts/`, `templates/`, `notes/`; named projects live in `$VIVAT_HOME/projects` and are addressed by name everywhere (`vivat project create <name>`, `vivat project list`, `--project <name>`, `vivat project timeline … <name>`, `vivat project export <name> …`). The Projects page lists named projects as cards and creates new ones by name; opening one hides the sidebar and switches to a full-screen NLE with a slim header (back, project name, timeline tabs, **导出**, more menu: 复制为 / 重命名 / 设为默认 / 重命名项目 / 删除时间线). Each timeline is a tab in the in-page Canvas NLE (no iframe, no sub-app), edited directly over the Go-authoritative document — tracks/clips/overlays, ruler/playhead/zoom, drag-move, trim, split (`S`), delete/duplicate, canvas click-select + drag/resize overlay boxes, Inspector for clip/overlay/track fields, undo/redo via Go snapshots with per-timeline undo/redo/playhead/selection preserved across tab switches, in-page playback with audio graph/fonts/motion workers, Check/Export, plus the older raw-ops/state/snapshot/storyboard tools in 高级与导出. **导出** opens a dialog where any subset of timelines (by name/id) can be rendered with a chosen container/preset/quality; the project media/fonts/templates bin adds shared assets to the active timeline. A timeline **Agent** sidebar runs the same background agent with `vivat_project` / `vivat_timeline` / `vivat_timelines` context (plus path/revision/selection/playhead), refreshes the timeline after `vivat_timeline` writes, and shares revision CAS with human edits. APIs: `GET/POST /api/project`, `/api/project/rename`, `/api/project/timeline/{create,duplicate,rename,remove,move}`, `GET /api/project/resources`, `GET /api/timeline/doc|revision|probe`, `POST /api/timeline/restore`, `GET /api/media?path=&timeline=` (path-allowlisted local media with Range).
- **设置 (Settings)** — ten quiet sections: **供应商** (add/edit/test/delete providers; secrets are write-only and blank inputs keep stored values), **本地模型** (ASR / embedding / cutout / OCR local models: installed state and install/remove buttons — installing the embedding model never auto-builds the index; OCR models never add assets automatically), **工具** (the MCP tool catalog with forms generated from each tool's JSON schema; `POST /api/tool/<name>` runs the same handler agents call), **价格包** (list/validate/install/remove packs: `GET/POST /api/prices`, `DELETE /api/prices/<file>`, plus `test` action for pricing a usage sample), **插件** (list bundles/installed plugins, validate/install from a local path or upload: `GET/POST /api/plugins`, `DELETE /api/plugins/<id>`), **表面** (list/resolved tools and edit surface JSON: `GET/PUT/DELETE /api/surfaces/<name>`), **存储** (local usage grouped by assets/tasks/resources, GC and OSS materialized-object management: `GET /api/storage`, `POST /api/storage/gc {dry_run,tmp_max_age,export_jobs_max_age}`, `GET /api/storage/objects?expired=1` lists materialized objects with expiry/URL, `DELETE /api/storage/objects?key=` deletes one object + index entry), **用量** (local cost report by month or all time, same numbers as `vivat usage`), **服务** (status: version, paths, browser, counts, and `doctor` checks), **配置** (browser, storage/OSS, disabled tools, model capabilities, and the redacted effective config). Prices still drive the quotes shown in 生成 and 用量.

Notes: `vivat agent` records its text-step token usage on sessions (`vivat session show`), not in `vivat usage` (which sums job billing). `vivat agent --max-cost` relies on the same price-pack quote as `vivat gen`; without a matching price pack the injected cap makes generation tools refuse to run. Agent definitions (`vivat agents explain`) show the resolved tools/skills/model/limits/policy, environment facts (Chromium, object storage) and which scoped model skills match configured models; model/provider-specific usage lives in scoped skills (`seed-audio-1-5`, `seed-audio-dubbing`, `seed-audio-separate`, `doubao-tts`, plus plugin-contributed skills) named by `vivat_models` `usageSkills`, and `limitations` reports when local media needs a public URL (`storage.oss`). Provider-wide request defaults live in `providers.<id>.requestDefaults` (`vivat config set providers.<id>.requestDefaults '{...}'`; explicit call arguments win). Installed plugins can also contribute declarative tools (`contributes.tools`: a wrapper over a builtin tool with `fixed` args + `map` paths + `inputSchema`, opt-in via `plugin:<id>` pack or explicit include) and model skills (`contributes.skills`); the WebUI Agent page and NLE sidebar select the agent definition per run.

**Developing the UI:** `make web-install` once, then run `vivat serve --no-auth --port 11616` and `make web-dev` (Vite on :5173 proxies `/api` to the daemon — HMR + React DevTools). `make web-build` rebuilds `internal/webui/dist` (commit it so `go build` and releases need no node). Offline API reference: `GET /api/tools` (schemas), `POST /api/tool/<name>`, `GET /api/models`, `/api/usage`, `/api/plugins`, `/api/surfaces`, `/api/prices`, `/api/storage`, `/api/traces`, `/api/voices`.

- **Subtitles**: `vivat gen transcription … --srt subs.srt` writes SRT from ASR segments; `vivat ocr <video|asset> [--save]` extracts hard subtitles / visible text with local PP-OCRv6 into an SRT draft/subtitle asset (timed OCR cues are indexed as `engine=ocr` transcripts alongside ASR); `vivat timeline srt import|export` moves SRT in and out of the caption track (burned into rendered frames); `vivat asset url <srt asset>` materializes an asset to a fetchable object-storage URL (e.g. an SRT link for a video dubbing / translation API). Built-in transcription protocols include `dashscope-qwen-asr` (Qwen-Audio-ASR on DashScope, sentence-level timeline and SRT) alongside OpenAI-compatible, MiniMax and Volcengine; plugin packages using the Yingce `response.segments` shape also produce timed segments and SRT.

### Install

```bash
# npm
npm install -g vivat-cli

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

#### Docker (WebUI daemon)

```bash
cp .env.example .env              # optional: VIVAT_SERVE_TOKEN, model API keys
docker compose up -d --build      # vivat serve --addr 0.0.0.0:11616 + headless Chromium
docker compose logs vivat | grep -i webui
```

The image runs the `vivat serve` daemon (HTTP API + embedded WebUI) as the container process with a
persistent `VIVAT_HOME` volume at `/data/vivat`; `SITE=cn` builds the CN preset (vivat-ai.cn gateway,
CNY pricing, cn update channel). See [docs/docker.md](docs/docker.md) for keys, host allow-list,
volume layout and security notes.

Since 0.2 the apex `vivat-ai.com` is a single project: the landing page (`public/landing.html`), the
portal (`/login`, `/account/*`, `/docs`, `/models`, `/device`), installers and fonts are served by the
gateway (`vivat-maas-go`) through Cloudflare Tunnel, and model/tool APIs live on `api.vivat-ai.com`.
[site/](site/README.md) keeps the landing design reference and installer scripts; its static Worker is
retired and must not be deployed with apex domains again. Publish a CLI release with
`node scripts/publish-cli.mjs --version <semver>` (CI: `.github/workflows/publish-cli.yml`, needs
`CLOUDFLARE_API_TOKEN` / `CLOUDFLARE_ACCOUNT_ID` secrets).

## Repository layout

```
cmd/vivat/               CLI entry point
internal/cli/            command dispatch, JSON envelopes, doctor, protocol inspection
internal/config/         ~/.vivat/config.json (+ VIVAT_HOME)
internal/manifests/      embedded protocol manifests (135 plugins)
internal/protocol/       manifest-driven protocol engine (expression eval, adapter, validation, response mapping)
internal/gen/ genbg/     generation pipeline (media refs, upload cache, background jobs, preflight)
internal/assets/         content-addressed local asset library; materialize/ = OSS links; storage/ = backends
internal/jobs/           job records (remote task ids, resume)
internal/understand/ ask/ recording/ llmthread/   media understanding, threads, local probes (frames, ASR, beats)
internal/ocr/            local PP-OCRv6 OCR models, runtime and subtitle/visible-text recognition
internal/story/          story documents (script.xml, ip.xml, series.xml, shots.xml), checks, POV packets,
                         LLM scans (cached, temperature 0), navigation (outline/read/grep/refs), TLML projection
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
internal/agent/tool/     tool policy metadata (Kind, approval, schema)
plugin-packages/         generated test fixtures (.yingce-plugin zips + manifest copies)
scripts/                 build-npm, publish-cli, fixture generation
site/                    landing-page design reference + installers (static Worker retired in 0.2; apex served by gateway)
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

Architecture decisions are recorded in [docs/decisions/](docs/decisions/). The TLML timeline
reference (timing/frame grid, transitions, chroma key, masks, keyframes, overlays, state/check/export
behaviour) lives at [docs/tlml-reference.md](docs/tlml-reference.md) and is also returned by
`vivat timeline vocabulary --json` under `reference`. The story → shot →
timeline chain runs through 0016–0024 (documents, knowledge ledger, IP kernel, projection,
devices, XML format), 0025–0026 (HTTP API, story-writing skill), 0028–0038 and 0040–0042
(LLM scans, WebUI story page, character model, semantics, scale, navigation, context budgets,
deterministic scans, shot production ledger); 0006 and 0039 cover the timeline surface, 0009–0011
the agent surfaces. Later ADRs carry an "Amended by" note where they refine an earlier one.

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
- [0016 — Story documents rooted at the script: script-source@1](docs/decisions/0016-story-script-source.md)
- [0017 — Story knowledge ledger and POV context](docs/decisions/0017-story-knowledge-ledger.md)
- [0018 — IP kernel (ip-source@1) and adaptation anchoring](docs/decisions/0018-ip-kernel-and-adaptation-anchoring.md)
- [0019 — Story → TLML projection](docs/decisions/0019-story-to-timeline-projection.md)
- [0020 — Narrative device catalog and instantiation](docs/decisions/0020-narrative-device-catalog.md)
- [0021 — vivat_story MCP tool and the story pack](docs/decisions/0021-story-mcp-tool.md)
- [0022 — XML source format for story documents (script.xml / ip.xml)](docs/decisions/0022-story-xml-source-format.md)
- [0023 — shot.ref → real TLML clips in the story projection](docs/decisions/0023-shot-ref-clips-in-projection.md)
- [0024 — World flags and replay simulation (vivat story simulate)](docs/decisions/0024-world-flags-and-replay-simulation.md)
- [0025 — HTTP story API (/api/story/*)](docs/decisions/0025-story-http-api.md)
- [0026 — Bundled story-writing skill](docs/decisions/0026-story-writing-bundled-skill.md)
- [0027 — Device plugin packs ($VIVAT_HOME/devices/*.json)](docs/decisions/0027-device-plugin-packs.md)
- [0028 — LLM text-level leak scan (vivat story leakscan)](docs/decisions/0028-llm-text-level-leak-scan.md)
- [0029 — WebUI story page (#story)](docs/decisions/0029-webui-story-page.md)
- [0030 — Character episodic memory (memory ledger + POV memory stream)](docs/decisions/0030-character-episodic-memory.md)
- [0031 — Character core, dynamic state and growth arcs (state / arc)](docs/decisions/0031-character-state-and-arcs.md)
- [0032 — Relations ledger, arc-turn replay, LLM persona scan and WebUI forms](docs/decisions/0032-relations-arc-replay-persona-scan.md)
- [0033 — Story ledger semantics revision: per-beat knowledge, beat presence, arc core inheritance, scoped causes, move ops](docs/decisions/0033-story-ledger-semantics-revision.md)
- [0034 — Story writing loop closure: scene card, POV briefing, audience/irony, pacing, intents](docs/decisions/0034-story-writing-loop-closure.md)
- [0035 — Story surfaces completion: WebUI authoring forms and series continuity](docs/decisions/0035-story-webui-forms-and-series.md)
- [0036 — Story scale and adaptation fixes: linear timeline build, check memory, series kernel coverage, inherited facts, pacing coefficients](docs/decisions/0036-story-scale-and-adaptation-fixes.md)
- [0037 — Story large-document follow-ups: virtualized WebUI tree, fast XML scanner, batch id cache, persona boundary](docs/decisions/0037-story-large-doc-ui-xml-fast-persona-boundary.md)
- [0038 — Story navigation layer: outline / read / grep / refs (agent context management for large documents)](docs/decisions/0038-story-navigation-layer.md)
- [0039 — Timeline navigation and state filters (agent tool surface)](docs/decisions/0039-timeline-navigation-and-state-filters.md)
- [0040 — Story agent context budgets: show summary, capped POV secrets, check runtime opt-in, apply diff, navigation filters](docs/decisions/0040-story-agent-context-budgets.md)
- [0041 — Deterministic story scans: temperature 0 and a content-addressed report cache](docs/decisions/0041-deterministic-story-scans.md)
- [0042 — Shot production ledger (shots.xml): takes, selection and staleness between script and edit](docs/decisions/0042-shot-production-ledger.md)

## License

vivat is **source-available** under the [vivat Community License 1.0](LICENSE): the Apache License 2.0 with additional conditions.

- self-hosting, internal use, client work and single-tenant deployments are free;
- providing a hosted or multi-tenant service to third parties, or embedding vivat in a commercially distributed product, requires a commercial license;
- generated output belongs to you;
- this is not an OSI-approved open source license.

Commercial licensing and branding waivers: 253475443@qq.com (or see [vivat-ai.com](https://vivat-ai.com)).

Versions 0.1.x and earlier were released under the MIT License.
