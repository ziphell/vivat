# 0003 — Reference media transport: declared by the protocol, overridable per provider

Status: accepted (2026-12-19)

## Problem

Some protocols cannot take inline data URLs and demand fetchable media URLs
(`requiresPublicMediaUrls`). Requiring object storage for all of them shuts out
users without a bucket. Meanwhile many providers offer a **native** way to hand
over reference media — a Files API (upload → file id / URI) or an asset library
(upload → `asset://id`) — and a manifest can already express that with its
`upload` block (kinds, operation, id expression), which the host runs before
create and exposes to templates as `media.uploadId`.

But a third-party gateway (new-api / one-api style relay) may not implement the
upstream's Files API even when the protocol declaration says it exists. So the
decision cannot be baked into the protocol alone.

## Decision

Three transports per media kind (`image` / `video` / `audio`):

| transport | what vivat does | when |
|---|---|---|
| `upload` | POST the media to the protocol's declared upload endpoint (Files API / asset library), put the returned id in `media.uploadId`; the create template references it | protocol declares an `upload` for that kind |
| `url` | upload inline media to the configured object storage on demand (content-addressed, TTL-managed) and send the URL | protocol `requiresPublicMediaUrls` and no upload declared |
| `inline` | leave the data URL in the request body | everything else |

Resolution: **protocol default** (`upload` > `url` > `inline`) unless the provider
instance overrides it via `providers.<id>.transport.<kind>` (or `transport.media`),
values `protocol | inline | url | upload`. Forcing `upload` on a protocol without a
declaration is an error. That override is the escape hatch for gateways: declare the
capability on the protocol, pin the gateway to `url` or `inline`.

## Consequences

- The protocol layer declares capability (manifest `upload` + `requiresPublicMediaUrls`);
  `vivat protocol show <id>` exposes `uploadKinds` and the default transports.
- `gen.Run` resolves transports once, annotates every reference
  (`Metadata["mediaTransport"]`), materializes only `url` references, and
  `host.uploadMedia` uploads only `upload` references — no double work, no surprise
  uploads on a gateway.
- `vivat gen --dry-run` shows the resolved transports and native-upload endpoints.
- Local assets remain the authority; object storage stays a disposable cache (ADR 0002).
- Adding a provider's native Files API/asset library is a manifest change (`upload`
  block) plus, when the API needs special signing/credentials (e.g. Volcengine Ark asset
  library with IAM AK/SK), a builtin adapter or a protocol auth extension.
- First real declaration: `minimax-video` (MiniMax H3) uploads image/video/audio via
  `POST /v1/files/upload` (`purpose=video_generation_input`) and references the result as
  `mm_file://{file_id}` in `content[].*_url.url` (files live 7 days, declared as
  `"ttl": "7d"` and reused through the upload cache).
- Understanding protocols: `gemini-generate-content` (Gemini Developer API) declares
  `flow: gemini-files` (resumable Files API → `file.uri`, ttl 48h) — text media parts carry
  `part.uploadId`, which the template maps to `fileData.fileUri`; and the new
  `volcengine-ark-responses` (Ark Responses API, Doubao multimodal understanding) declares
  `POST /api/v3/files` (`purpose=user_data` → `file_id`, ttl 7d) with parts mapped to
  `input_image` / `input_video` / `input_audio` `file_id` or url (audio: ≤ 512 MB uploaded,
  ≤ 120 min per request; 25 MB for the inline/url fallback). Video uploads carry
  `preprocess_configs[video][model]` (Ark requires it for video preprocessing; defaults to
  the request model, `--extra ark_preprocess_model` overrides). Vertex Gemini keeps `gs://`/http URIs (no
  Files API there). The call entry (`vivat gen text` / `vivat understand`) is still pending.
- Third: MiniMax H3-Image (`minimax-image`) uploads `purpose=image_generation_input`
  (`mm_file://<file_id>` in `images[].image_url`).
- Evaluated and removed: DashScope (Alibaba Model Studio) temporary OSS storage as a
  `flow: "dashscope-temp"` upload (`getPolicy` → OSS form POST → `oss://<key>`, 48 h,
  model-bound). It added a per-model cache key and an extra header for little value;
  DashScope generation inputs keep the generic paths (inline Base64 / data URL within
  the request budget, or a public URL via object storage). 百炼 asset-center `asset_id` is
  not integrated either.
- Second: WaveSpeedAI (`wavespeed-image-edit`, `image-tools-remove-background`,
  `image-tools-layer-decomposition`) uploads images through the one-step legacy endpoint
  `POST /api/v3/media/upload/binary` → `data.download_url`, which is directly the model
  input (`ttl: 7d`). Note the upload path resolves through the same base-URL rules as
  create (a `/api/v3` base keeps the `/api/v3` prefix).
