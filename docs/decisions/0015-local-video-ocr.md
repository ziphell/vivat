# 0015 — Local video OCR (PP-OCRv6) and timed-text index coexistence

Status: implemented (2026-12-25)

## Context

vivat already understands speech (local SenseVoice ASR), images/frames and video
frames, but has no local OCR: burned-in hard subtitles and on-screen text are
invisible to the agent and to semantic search. Volcengine AI MediaKit provides
a cloud video-OCR API (Standard/Pro, ≤10 min, ~0.25/2.5 CNY per minute), but it
requires a MediaKit key plus public/uploaded video, and cannot run offline.

A local spike on PP-OCRv6 ONNX models in the system Chromium (WebGPU,
onnxruntime-web) recognized 19/19 reference hard-subtitle lines from a 39s
1080×1920 clip with ~70 ms/frame on a subtitle-band crop; the remaining work
was video sampling, filtering, output and integration, not OCR accuracy.

## Decision

### 1. Built-in local engine: PP-OCRv6 via minimal direct ORT page

- `internal/ocr` owns the local OCR model registry (`pp-ocrv6-small`, the only
  shipped tier; Apache-2.0 official PaddleOCR ONNX exports), the onnxruntime-web
  WebGPU runtime (`ort.webgpu.min.js` + asyncify wasm pair), and the browser
  pipeline. PP-OCRv6 tiny was evaluated and removed: it lacks Japanese and is
  only ~20–30% faster per GPU band-crop frame (74ms vs 92ms average; model load
  faster but frame extraction dominates video jobs), while small is ~30 MiB and
  covers 50 languages including Japanese; medium (~133 MiB) is too heavy.
- `internal/ocr/pages` is a minimal page that talks to `onnxruntime-web`
  directly — **no OpenCV.js and no PaddleOCR.js bundle**. Detection reads the
  DBNet probability map, finds connected components, scores/filters them and
  expands boxes; recognition crops axis-aligned boxes, resizes to 48px height,
  pads to ~320px width and greedily decodes CTC using the model's
  `inference.yml` character dictionary (parsed in Go; space token appended).
- Model archives are verified (size + sha256), extracted at install time to
  `det.onnx/det.yml/rec.onnx/rec.yml`; runtime files are fetched from jsDelivr
  with `dl.vivat-ai.com` last. Installing a model only writes under
  `$VIVAT_HOME/models/ocr` (a resource); it never adds assets or builds index.
- WebGPU is preferred; if either session cannot be created, both sessions fall
  back to WASM (same wasm pair). WebGPU in Chromium is required for comfortable
  video throughput; WASM is a correctness fallback.

### 2. Video sampling and post-processing

- Inputs are a video, image, or library asset (`asset:<id>`). Images run as a
  single frame (full-frame detection; `--mode subtitle` band does not apply);
  the browser page decodes every frame with
  `createImageBitmap(blob, { imageOrientation: 'from-image' })`, so JPEG EXIF
  orientation is normalized (tested with orientation 6 and 8) before boxes and
  recognition crops are computed. Videos are sampled through
  `recording.Frames` using explicit timestamps (no 48-frame extraction cap):
  default `fps=2`, `max_frames=1200`, `from/to` optional, frames capped to
  `max_edge=960` and removed after the run.
- `subtitle` mode (default) crops the bottom band (y 56%–88%) before OCR and
  drops lines below `min_score` (0.5); `detailed` mode reads the full frame.
- Frame items are grouped into lines by vertical overlap; consecutive frames
  with the same normalized text merge into one cue (start = first frame,
  end = last frame + step, capped at duration). Cues shorter than
  `min_duration` (0.4s) are dropped as transition noise.
- Known limits: hard subtitles are the target; animated/stylized text,
  scene text inside the band (signs, labels) and very short flashes can be
  missed or noisy. Korean/Thai/Cyrillic/Arabic are not covered by PP-OCRv6;
  for those, use a cloud OCR provider or another local model later.

### 3. Explicit outputs and assets

- Default output is a draft subtitle file under
  `$VIVAT_HOME/tmp/ocr-<...>/subtitles.srt` — never listed or indexed.
- `--out` writes the chosen file only (`srt`, `json`, `text` formats).
- `--save` stores the SRT as a library asset with `Source.kind="ocr"`,
  `Source.parent` = source video asset id (when the input was an asset),
  `Source.jobId`, and a `.ocr.srt` name. It never overwrites an ASR SRT asset.
- OCR runs are recorded as `kind=generate`, `capability=ocr` jobs with
  `InputAssets` = source asset, `Result` containing cues/text and a
  `transcription` segment list. CLI/MCP/WebUI run synchronously and update the
  job (running → succeeded/failed); task list/prune treat it like other local
  extraction jobs.

### 4. Index coexistence with ASR (explicit indexing)

- `vector.Record` and `vindex.Hit` gain `engine` (`asr` | `ocr`; empty on old
  transcript records is treated as `asr`).
- `vindex.Collect` generalizes `timedTextOf` over `capability=transcription`
  (engine `asr`) and `capability=ocr` (engine `ocr`): each segment becomes a
  `transcript` record with `assetId` = source video asset (from
  `InputAssets[0]`) and `atSec` = start time. OCR cues therefore open the
  source video at the right time just like ASR transcripts.
- ASR and OCR are parallel sources: record ids include the job id, no
  cross-engine dedupe happens, and both sets are indexed when both jobs point
  at the same video. OCR jobs tied to a library video are indexed even without
  `--save`; an OCR SRT asset whose job has timed segments is skipped as a plain
  text chunk to avoid duplicate records. Deleting the source video prunes both
  via `PruneAsset`.
- Indexing remains explicit: OCR never starts an index build. `vivat embed
  index` (or the WebUI button / MCP `vivat_asset action=index`) picks up OCR
  records; pending counts expose them. Pruning an OCR job removes its timed
  records on the next sync unless the saved SRT asset is re-indexed through a
  future asset-sidecar mechanism.
- Hybrid keyword search scans record snippets (not just asset metadata), so
  exact terms in OCR cues or ASR transcripts return timed hits with
  `keyword=true`, `engine`, `assetId` and `atSec`. The WebUI badges transcript
  hits as ASR / OCR.

## Non-goals (first version)

- Cloud OCR provider integration (Volcengine MediaKit etc.) is left as a future
  optional backend; local engine and cue contract are backend-agnostic.
- No automatic cross-checking/merging of ASR and OCR text, no timeline alignment
  to existing subtitle clips, no per-frame OCR sliding window inside the browser
  page (sampling happens before the page).
- No change-index persistence independent of task records yet.

## Verification

- Unit: `internal/ocr/ocr_test.go` (options, frame line grouping, cue merge /
  noise drop, character dict parser, archive extraction/hash verification);
  `internal/vindex/ocr_test.go` (ASR+OCR coexistence, source asset/atSec
  attribution, no duplicate SRT text chunks, hybrid keyword hit with
  `engine=ocr`).
- Live (temporary `VIVAT_HOME`, 39s 1080×1920 demo video with hard subs):
  `ocr install` verified; 4fps/156 frames on `pp-ocrv6-small` WebGPU produced
  20 cues covering all 19 reference lines with no scene-text noise; latency
  load ~1.6s, infer ~7.7s; `--from 24 --to 31 --save` saved an SRT asset;
  `embed index --kinds transcript` added 24 OCR records; hybrid search for
  “叶姨娘” returned `engine=ocr`, `atSec=25.25`, `keyword=true`.
