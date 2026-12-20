# 0005 — High-level understanding carries a Responses session and a bounded media-inspection loop

Status: **planned** (todo, 2026-12-20) — design agreed, not implemented yet.

## Context

vivat's MCP policy is deliberate (ADR 0002): a tool result never carries media bytes or
image blocks, only text and references (`asset:<id>`, `file://` resource links). The
calling agent is therefore a **text-only** consumer of media: it cannot look at a frame
or scrub a video, it only sees what a tool told it.

That is a problem for *high-level* tools such as video understanding. A one-shot Q&A
(`vivat gen text --video-ref asset:<id> --prompt "what happens?"`) is stateless and
simple, but it forces the main agent to design every question up front — without having
seen the video. It cannot react to what the subagent noticed ("what is on that sign when
the camera pans left?"). The subagent (vivat, with its VL model, local frame extraction
and transcription) does see the media; the main agent only sees text.

So the understanding subagent needs to **hold the conversation context itself** — the
main agent keeps a short session id, not the media — and it needs a *little* agency to
decide what to inspect next.

## Decision

Two layers, both opt-in and scoped to high-level understanding tools. Atomic tools
(`vivat gen text`, `vivat gen image|video|audio|transcription`, `vivat timeline …`)
stay **stateless**.

### 1. Session layer — Responses semantics (`internal/responses`)

Every turn is a response record: `resp_…`, parent, provider/model/protocol, **media
handles** (`asset:<id>` plus the resolved `file.uri` / `file_id` / `oss://` /
`cachedContent`), `items` (input_text, input_image, function_call,
function_call_output, reasoning, output), usage, timestamps, tenant scope. Records
store references only — never bytes.

- **Upstream speaks Responses** (OpenAI `openai-response`, `volcengine-ark-responses`):
  pass `previous_response_id` / `store` through. The provider replays history,
  reasoning items and server-side tool-call items (`web_search_call`, …). Locally we
  only keep the `resp_… ↔ provider response id` mapping and the media handles.
- **Upstream does not speak Responses** (DeepSeek / Kimi / Qwen / MiniMax chat,
  Claude Messages, Gemini generateContent): the local record reconstructs the history
  each turn and converts it to the protocol's message format. Media handles come from
  `uploadcache` (ADR 0004), so the same `file.uri` / `file_id` is reused and the request
  prefix stays stable (prefix-cache hits). Long Gemini contexts may additionally use
  `cachedContent`.
- TTLs follow the upstream media handles (Gemini Files 48 h, Ark 7 d). Scopes are
  tenant-isolated by credential fingerprint (ADR 0004): rotating a key starts a fresh
  scope and handles are re-materialized. Missing/expired `previous_response_id` is a
  clear error, never a silent context drop. `store: false` returns no id.
- Surfaces: `vivat gen text --previous-response-id resp_… [--store]` and
  `vivat responses list|show|rm`; the JSON envelope returns `response_id` and (when the
  upstream provides one) `providerResponseId` plus opaque `outputItems`; MCP
  `vivat_generate` accepts and returns the same.
- Prerequisite fixes: `openai-response` must pass through `previous_response_id`,
  `store`, `include`, `reasoning`, `prompt_cache_key`, `truncation`, built-in `tools`
  (not only `function`), and return `id` / `status` / full `output[]` items / usage;
  `volcengine-ark-responses` gets `previous_response_id` / `store` / `caching`
  passthrough and the response `id`.

### 2. High-level tool — `vivat understand` (+ MCP `vivat_understand`)

Input: `asset:<id>` (video / audio / image) + prompt. Output: text + `response_id` (+
any assets produced along the way). A follow-up passes
`--previous-response-id resp_…` and does **not** resend the media.

Inside, a bounded Responses function-calling loop with a fixed, cheap, local toolset:

| tool | what it does |
|---|---|
| `snapshot(at)` | one frame of the video (timeline snapshot → JPEG asset) |
| `storyboard(every, columns)` | contact sheet of the video |
| `transcribe()` | speech-to-text of the audio track |

The VL model decides what to look at; vivat executes locally and returns the result
as a tool output (only the subagent's model ever sees the frames). The loop stops at
the final answer, a step budget (about 4–6 rounds) or an error. Every call and
observation is recorded in the session so the next question can refer to "that frame
from second 3".

The MCP tool is capability-gated on the browser (frame tools need Chromium, like
`vivat_timeline`); the main agent always receives text and references only — ADR 0002
stands.

## Boundaries

- Not a general agent loop: fixed media-tool allowlist, hard step budget, no arbitrary
  tools, no autonomy beyond inspecting the given asset.
- The main agent stays the brain: it decides when to ask, what to ask next, and what to
  do with the answer.
- State is opt-in, disposable and reference-only (no media bytes on disk in the store);
  deleting `$VIVAT_HOME/responses/` loses conversation history, not assets.
- Server-side tool calls (web search, code interpreter) happen inside the upstream
  provider behind a Responses passthrough; vivat does not execute them and preserves
  their output items verbatim.

## Phases

1. Session layer: `internal/responses` store, `gen text --previous-response-id/--store`,
   native passthrough fields for `openai-response` and `volcengine-ark-responses`,
   `response_id` in CLI/MCP/API envelopes, e2e tests with fake upstreams.
2. `vivat understand` single-turn wrapper: media pre-analysis (duration, storyboard,
   transcript) + model answer, returns text + `response_id`.
3. Bounded function-call loop (`snapshot` / `storyboard` / `transcribe` executors) and
   the MCP `vivat_understand` tool (packs, browser gating), with continuation tests.

## Acceptance

- `vivat gen text` accepts `--previous-response-id`, returns `response_id`; native
  Responses upstreams receive `previous_response_id`/`store` and their output items are
  preserved; non-Responses upstreams rebuild history locally and reuse media handles
  without re-uploading.
- `vivat understand` answers questions about an asset, may call the local media tools
  within budget, returns text + `response_id`; a follow-up with the id does not resend
  the media; MCP returns text + references only (no image/bytes blocks).
- `go test ./...` green; e2e tests run against fake upstream servers.
