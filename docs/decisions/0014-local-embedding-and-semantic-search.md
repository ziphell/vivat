# 0014 — Local embedding (EmbeddingGemma 2) and semantic search

Status: accepted (2026-12-25)

Companion to [0012](0012-file-organization-and-the-asset-library.md) (what belongs
in the library) and [0013](0013-tasks-resources-assets.md) (task / resource /
asset dimensions). This ADR records the design of the local embedding engine and
the semantic asset index it feeds.

## Goals

- A local, offline text + image embedding model that runs inside the same system
  Chromium render host as timeline rendering and local ASR (no native ORT, no
  llama.cpp, no cgo, single Go binary).
- Semantic search over explicitly kept library assets (text→image, image→image,
  text→text) exposed on CLI, HTTP, MCP and WebUI, with task tracking and
  predictable resource use.
- Indexing is **explicit by default**: nothing is embedded just because a model
  was downloaded, a file was uploaded or a work was generated.

## Model and runtime

- **Model**: EmbeddingGemma 2 q4 ONNX (270M text + 170M vision encoders),
  registered as `embeddinggemma-2-q4` in `internal/embed`. No audio tower: the
  audio path in vivat is local SenseVoice ASR; the audio-tower ONNX backup
  lives in a separate repo (`ziphell/embeddinggemma-2-onnx-q4-audio`) and is not
  installed by default.
- **Files** (~301 MiB): `onnx/model_q4.onnx` + `.onnx_data` (text), 
  `onnx/vision_encoder_q4.onnx` + `.onnx_data` (vision), `tokenizer.json`,
  `config.json`, tokenizer/preprocessor/processor config, chat template.
  Installed under `$VIVAT_HOME/models/embed/<id>/`.
- **Runtime**: onnxruntime-web (WebGPU EP, asyncify build) pinned in
  `internal/embed/registry.go`, files under `$VIVAT_HOME/models/embed/ort/`.
  WebGPU is required — the q4 graph cannot run on the WASM EP; a missing WebGPU
  adapter returns a clear error.
- **Distribution**: model files from the pinned Hugging Face revision
  (`ziphell/embeddinggemma-2-onnx-q4`), mirrors tried in order
  `huggingface.co → hf-mirror.com → aifasthub.com → dl.vivat-ai.com` (dl last as
  fallback); runtime files from jsDelivr → `dl.vivat-ai.com`. All downloads
  verify size + sha256, write to `.part` then rename.
- **Embedding format** (`internal/embed/embed.go`): `query` prefix
  `task: search result | query: ` and `document` prefix `title: <title|none>
  | text: `; MRL truncation dims 768/512/256/128 (default 256); L2-normalized.
  Context is 8192 tokens; inputs are truncated before sending (prompts stored on
  assets/jobs are capped at 4000 runes by `gen.truncatePrompt`).
- **Execution**: a per-process `render.Host` (or warm render daemon) loads a
  local HTTP page (`internal/embed/pages`) that imports onnxruntime-web +
  Transformers.js. The page loads the model once (`/bootstrap`) and then loops
  `GET /job` → embed → `POST /result`, so **consecutive jobs in the same host
  reuse the loaded WebGPU model**: `embed.RunLocal` keeps one warm page per
  process/host with a 5-minute idle TTL (`localWarmTTL`); after the TTL the page
  and its local server are closed and the next job reloads the model. Measured
  E2E: first job LoadMs≈3.0s, second job ≈81ms (LoadMs=0); after TTL expiry the
  next job loads again. A local flock
  (`$VIVAT_HOME/models/embed/.embed.lock`) serializes GPU work across processes
  and a job timeout (default 5m per batch) bounds hangs.

## Index format and content

- **Storage**: one flat file `$VIVAT_HOME/vectors/assets.idx` (`internal/vector`,
  magic `VIVIDX1`): JSON header `{version, model, dim, updatedAt}` + length-
  prefixed records `{id, kind, assetId, parent, jobId, atSec, text, vector}`.
  Atomic write via `.part` + rename; brute-force dot-product search in memory
  (256d: 10k vectors ≈ 10 MB; 100k ≈ 98 MB, ~6 ms scan).
- **Record kinds** (`internal/vindex`):
  - `image` — library image assets (id `asset:<id>:image`).
  - `prompt` — generation prompts stored on assets/jobs (`job:<jobId>:prompt`).
  - `text` — text assets split into 480-rune chunks with 60-rune overlap.
  - `transcript` — timed segments of successful transcription jobs; `assetId`
    prefers the job's `inputAssets[0]` (the source audio/video asset recorded by
    `gen.ResolveMediaRef` metadata) and falls back to `job.Assets[0]`
    (text/SRT output). Internal `NoAssets` evidence transcription is skipped.
  - `frame` — frames sampled from videos. Two sources:
    - explicitly saved `recording frames --save` assets (carry
      `source.parent` + `source.atSec`);
    - opt-in video indexing (`embed index --videos`): scratch frames are
      extracted with `recording.Frames` (`NoSave`) through `timeline.SnapshotTimes`
      (one Chromium page/readCache for all timestamps of a video), embedded, then deleted —
      never library assets. Record ids are `frame:<videoAssetId>:<ms>`,
      `assetId`/`parent` are the video asset, `atSec` is the timestamp, text is
      `"<name> @12.5s"`. Default sampling is **1 frame per second plus the
      tail frame** (`videoSampleTimes`: 0s, 1s, 2s, … and `duration - 0.001s`),
      capped at 24 frames per video: clips up to ~24s keep the literal 1s grid
      plus tail; longer clips are thinned evenly to 24 while keeping first and
      tail; very short clips get at least first + tail. Max edge is 768px; the
      tail frame lands at `duration - 0.001s` (snapshot page decodes via
      MediaBunny and looks up the exact sample timestamp: `duration-0.0001`
      still returns the true last frame, exact `duration` draws black; the
      HTML-video `recording analyze` path also clamps seeks to `duration - 1ms`
      and appends the tail sample whenever the sampling grid leaves a gap).
      `--video-frames N` (MCP `video_frames`) fixes the count instead.
      `--video <asset|name>` narrows/re-samples selected videos;
      `--video-sampling timeline|changes|auto` selects the sampler
      (`changes` = motion-only frames).
- **Incremental sync**: `Collect` scans the library + jobs, `Sync` embeds only
  missing records in shared text+image job batches (256 texts / 32 images per
  call by default — the embedding page loads the local model once per call
  (~3s), then chunks texts internally in 32s and encodes images one at a time,
  so one job embeds both kinds with one model load), upserts each batch and saves,
  prunes records whose source disappeared, and preserves existing video-sampled
  frame records while their parent video exists. `--force` re-embeds everything;
  a different `--dim`/model rebuilds the index.
- **Staleness**: `Inspect` returns `{exists, model, dim, records, kinds,
  pending, orphaned, updatedAt}` comparing `Collect` with the index; shown by
  `vivat embed status`, `vivat status` (`resources.caches.index`),
  `vivat doctor`, `GET /api/embed/index` and the WebUI index button
  (`（待 N）` / `（清理 N）`).
- **Consistency & concurrency**:
  - All writers (`Sync`, `PruneAsset`, `PruneAll`) hold a cross-process flock
    (`$VIVAT_HOME/vectors/.assets.idx.lock`); `PruneAsset` waits at most briefly
    and returns `ErrIndexBusy` when a sync is running.
  - Deleting an asset (`DELETE /api/assets/<id>`, CLI `vivat asset delete`, MCP
    `vivat_asset action=delete`) calls `PruneAsset` to drop records whose
    `assetId`/`parent` is that asset; search also filters ghost hits whose
    backing asset no longer exists and renumbers ranks.
  - Long-lived processes cache the loaded index in memory keyed by file
    size+mtime (`vindex/cache.go`); writers never mutate the cached object.

## Indexing is explicit (opt-in autoIndex)

- Default: only `vivat embed index` / MCP `vivat_asset action=index` /
  `POST /api/embed/index` / WebUI 「建立嵌入索引」 build or sync the index.
  `vivat embed install` only downloads the model/runtime.
- Opt-in: `config.embed.autoIndex=true` (`vivat config set embed.autoIndex true`)
  lets:
  - the HTTP server start an in-process index task after `/api/assets` uploads
    (single-flight `startEmbedIndexJob`);
  - `internal/indexbg` launch a detached `vivat embed index --json` after
    successful `gen` outputs (cloud + local ASR, skipped when `NoAssets`) and
    CLI `vivat asset add`. `indexbg` skips spawning when an index task is
    already running.
- Indexing runs as a normal task (`jobs.Job kind="index"`, stage/progress 0..1,
  Result = SyncStats) so `vivat task list --kind index`, `/api/tasks`, WebUI
  Tasks and `vivat_task` (list/show/wait/cancel) manage it.
- **Cancellation** is cooperative: `vivat task cancel` marks the job canceled;
  `RunJob` has a 500 ms watcher that cancels the sync context (interrupting
  in-flight embed requests and `recording.Frames` capture, which checks
  `ctx.Err()` per frame) and records partial stats in the canceled Result
  (`canceled:true, partial:true`). Batches already committed stay in the index
  (next sync resumes incrementally); renderer-internal calls may finish
  naturally. There is no process kill / rollback.

## Search

- `Search(ctx, home, embedFn, query, opts)` embeds a prefixed text query;
  `SearchByImage` embeds an asset ref or local image path (asset refs resolve
  against the given home, invalid refs are `ErrBadReference`).
- Pipeline: load header (cached), check model, embed query at index dim, fetch
  `limit*3` vector candidates, enrich with asset metadata, drop ghost hits,
  optional `MinScore` filter, optional `Hybrid` fusion, sort, limit, renumber.
- **Options** (`vindex.SearchOptions`): `Limit`, `Kinds` (image | frame | prompt
  | text | transcript | video | audio), `MinScore` (0..1), `Hybrid`, `Timeout`.
  - `Hybrid` runs the library keyword search (`assets.Store.Search`: metadata,
    prompt, name, extension) and fuses it with vector hits: keyword-matching
    vector hits get +0.15 (capped at 1, marked `keyword`); keyword-only assets
    are appended as `keyword:<assetId>` hits with score `0.55 - 0.01*rank`
    (floor 0.25), respecting kind filters.
- **Results** (`vindex.Hit`): rank, score, kind, id, assetId, parent, jobId,
  atSec, text snippet, keyword flag, enriched `asset` when it still exists.
  Frame/transcript hits point at the video/audio asset + timestamp.
- **Surfaces**:
  - CLI: `vivat asset search (<query...> | --image <ref>) [--limit] [--kind]
    [--min-score] [--hybrid] [--json]` (alias `vivat embed search`).
  - HTTP: `GET /api/assets/search?q=|image=&limit=&kind=&min_score=&hybrid=1`;
    409 with the `vivat embed index` hint when the index is missing; 400 for bad
    image refs/min_score.
  - MCP: `vivat_asset action=search query|image|kind|limit|min_score|hybrid`;
    `action=index` accepts `videos`, `video_refs`, `video_sampling`,
    `video_frames`, `kinds`, `force`.
  - WebUI: Library semantic mode (语义) with kind filter chips, hybrid results
    marked 关键词, frame thumbnails via `GET /api/assets/<id>/frame?at=&max_edge=`
    (extracted video previews are cached under `$VIVAT_HOME/threads/prepared/`
    keyed by asset + ms + edge, 7-day TTL enforced on read and swept by
    `storage gc`) and click-to-seek on the video/audio player
    (frame/transcript hits);
    `找相似` in an image's detail drawer runs image search; index button shows
    availability, running state, record/pending/orphaned counts.

## Status and diagnostics

- `vivat embed install|status|remove`: install model+runtime (only downloads),
  show model/runtime/index/autoIndex state, remove the model (keeps the index
  file and notes it needs the model to search).
- `vivat status`: resources includes local model counts, scratch and
  `caches.index {exists, records, pending, orphaned}`.
- `vivat doctor`: `embedding` check reports missing model/runtime (optional, not
  a failure), index records, and pending/orphaned hints.
- `vivat_models` lists provider models plus `localModels` (asr/embed/cutout
  installed/bytes) and `action=install|remove` manages local models; WebUI
  Settings → 本地模型 does the same.

## Non-goals / known limits

- No audio encoder in the default embedding model (speech uses SenseVoice; sound
  events/music/emotion are out of scope for the embedding index).
- No OCR/text extraction from images; semantic text→image search covers
  screenshots by meaning.
- No native video embeddings: video search uses frames (optionally motion-
  sampled) tied to video asset + timestamp.
- Index lives in memory on load (no mmap); no vector DB (flat file + brute-force
  cosine chosen for local library scale).
- No built-in embedding quality evaluation / model-comparison command yet.
- Cancellation is cooperative (watcher + ctx), not a process kill; see above.

## Testing

- `internal/embed`: registry/candidate URLs/download fallback, E2E gated by
  `VIVAT_EMBED_E2E=1` (+ `VIVAT_EMBED_IMAGES`).
- `internal/vector`: file round-trip, upsert/prune/search.
- `internal/vindex`: mock-embedder tests for incremental sync, kinds, hybrid /
  min_score, image search, staleness/pending/orphaned, prune-on-delete, ghost
  filtering, frame-record preservation, lock contention and cancel (in-flight
  batch interrupted by watcher, partial stats), cache invalidation.
- `internal/server`: upload does not auto-index (default), explicit
  `/api/embed/index`, search by image bad-ref 400, delete prunes index, frame
  endpoint, task/tool surfaces.
- `internal/cli` / `internal/mcp` / `internal/toolbox`: CLI search/index flags,
  MCP asset search/index/model actions, task export support, negative cases.
