# 0005 — High-level understanding: vivat's own session layer + a bounded media-inspection loop

Status: **planned** (todo, 2026-12-20) — design agreed, not implemented yet.

Revision: 2026-12-20 — the earlier draft proposed passing upstream Responses API schema
(`previous_response_id`, `store`, `tools`, output items) through for OpenAI/Ark Responses
protocols. That is rejected: vivat is **not a gateway**, and it does not expose URL
inputs. See "Why no upstream passthrough" below.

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

## Why no upstream passthrough

Responses-API passthrough (forwarding `previous_response_id`, `store`, `tools`, raw
`input` items, `output[]` items and upstream error objects) was considered and rejected:

- **vivat is not a gateway on its surface** (gateway engineering may be borrowed inside
  the implementation — see below). It exposes its own normalized contract: inputs are
  text + `asset:<id>` references (never URLs), outputs are text / reasoning / assets /
  usage, errors are vivat's error envelope. A passthrough field would be a second,
  drifting schema — another description of the upstream API to maintain.
- **The input side is already vivat's own Files API.** Every media reference is
  materialized by vivat (upload cache, Gemini Files flow, DashScope temp storage …).
  There is no `image_url` / `file_id` / `video_url` in vivat's input vocabulary, so
  forwarding upstream input items cannot apply.
- **Errors cannot be passed through** — they are normalized (HTTP status → vivat error
  code/message). A passthrough that promises upstream semantics on input but cannot
  faithfully return upstream errors is not a contract.
- **Server-side tool calls** (`web_search`, `code_interpreter`, …) produce output items
  vivat's result shape does not carry; exposing the tools would promise something the
  output cannot return.

Therefore upstream Responses features are **not** part of vivat's surface. Every
protocol — including Responses-shaped ones (OpenAI Responses, `volcengine-ark-responses`)
— is treated as a target protocol that vivat *converts to* each turn.

### Gateway techniques are borrowed internally, never exposed as the tool surface

vivat may borrow gateway engineering *inside* the implementation: a canonical internal
request/response model with per-protocol converters, a response store with
`previous_response_id`-style continuation (vivat's own ids), credential-scoped caches,
prefix stability for provider prompt caching, normalized errors, retries and budget
limits. An upstream state feature (e.g. Responses `store` / `previous_response_id`) may
only ever be used as an opaque, disposable optimisation: canonical history stays local,
so dropping the upstream state loses nothing. It never appears in vivat's contract.

The surface exposed to agents — CLI subcommands, MCP tools, `/api/*` — is always
vivat's own vocabulary: inputs are text + `asset:<id>` references, outputs are
`text` / `reasoning` / `assets` / `usage`, the only state handle is vivat's own
`response_id`, and errors are vivat's error envelope. No upstream schema, ids, output
items, tool definitions or error bodies cross that boundary.

## Decision

Two layers, both opt-in and scoped to high-level understanding tools. Atomic tools
(`vivat gen text`, `vivat gen image|video|audio|transcription`, `vivat timeline …`)
stay **stateless**.

### 1. Session layer — vivat's own response records

Every turn is a response record owned by vivat: `resp_…`, parent, provider / model /
protocol, **media handles** (`asset:<id>` plus the resolved `file.uri` / `file_id` /
`oss://` / `cachedContent`), canonical `items` (text, media references, function call,
function result — in vivat's normalized shape), normalized usage, timestamps, tenant
scope. Records store references only — never bytes.

- **Canonical history is always local.** Each turn vivat rebuilds the request from its
  own canonical history and converts it to the target protocol's message/tool format
  (chat-completions messages, Claude messages, Gemini contents, OpenAI/Ark Responses
  `input` arrays). Upstream `previous_response_id` / `store` are *not* relied on; the
  local record is the source of truth, so any protocol can continue any session and
  state can never drift from what vivat recorded.
- **Media never re-uploaded across turns.** Media references resolve through
  `uploadcache` (ADR 0004): the same `file.uri` / `file_id` / `oss://` is reused while it
  is fresh, so the request prefix stays stable and provider-side automatic prefix
  caching can hit. Long Gemini contexts may additionally use `cachedContent`.
- **TTLs follow the upstream media handles** (Gemini Files 48 h, Ark 7 d). Scopes are
  tenant-isolated by credential fingerprint (ADR 0004): rotating a key starts a fresh
  scope and handles are re-materialized. A missing/expired `previous_response_id` is a
  clear error, never a silent context drop. `--no-store` returns no id.
- **Errors are normalized** like every other vivat call (HTTP error / protocol error →
  vivat error envelope, stable exit codes). Upstream error objects never surface.
- Surfaces: `vivat gen text --previous-response-id resp_… [--no-store]` and
  `vivat responses list|show|rm`; JSON envelopes return `response_id` (vivat's own;
  upstream response ids are never exposed) plus the usual `text` / `reasoning` / `usage` /
  `assets`; MCP `vivat_generate` accepts and returns the same.

#### Media in multi-turn sessions: handles, not bytes

A stateless rebuild re-sends the history, and history contains the media of earlier
turns. If media travels inline (base64 data URLs), every turn re-carries it and the
request body grows by ~4/3 of the media size each time — eventually the provider rejects
the HTTP request outright (Gemini inline requests are capped around 20 MB in total;
gateways commonly reject bodies above 64 MB). Rules for the session layer:

1. **Session records store references only** (`asset:<id>` plus the resolved handle
   metadata) — never base64. The request builder decides the wire representation per
   turn.
2. **Prefer a provider-side handle, always.** When the protocol declares an upload flow
   (`gemini-files`, Ark `/api/v3/files`, `dashscope-temp`) or a URL transport, multi-turn
   sessions pin media to `upload`/`url` rather than `inline`, regardless of the
   protocol's inline default. The media is materialized at first use; the handle is
   recorded in the session record and reused on every later turn through `uploadcache`
   (same tenant scope, TTL aligned). The body then carries a short URI/id, not bytes.
   The handle form is per protocol: Gemini Files yields `file.uri`
   (`…/v1beta/files/<id>`); Ark `/api/v3/files` yields a `file_id` (`file-…`); MiniMax
   yields `mm_file://<file_id>`; **DashScope temporary storage yields an `oss://…` URL,
   not a file id** (48 h, bound to the model — hence `perModel` in the upload cache — and
   the request must carry `X-DashScope-OssResourceResolve: enable`). DashScope's OpenAI
   compatible `/compatible-mode/v1/files` `file-…` ids are for batch / Qwen-Long document
   QA only and are not media reference handles.
3. **Inline only within a budget.** Inline is allowed only when the protocol has no
   upload/url path AND the turn's total inline payload stays under a per-protocol budget
   (conservative defaults: Gemini ~20 MB total request, generic gateways 64 MB body;
   vivat budgets well below the limit, e.g. 8–10 MB of base64 payload). The builder sums
   the inline payloads (base64 length + overhead) before sending and refuses early with
   a clear capability error instead of letting the provider answer HTTP 413.
4. **Compaction when there is no handle path.** If inline media would exceed the budget
   and the protocol offers no upload/url transport: older turns' media are replaced in
   the rebuilt history by compact text facts derived from them (transcript, storyboard /
   frame description, “media asset_<id> was attached: 30 s video”) while the derived text
   stays; only the newest media may remain inline. If the newest media alone exceeds the
   budget, the turn fails with an actionable error (use a protocol with a Files API / URL
   transport).
5. **Tool outputs are bounded too.** `snapshot`/`storyboard` results fed back to the VL
   model are small JPEGs (capped `max_edge`, capped count per round), or uploaded through
   the same handle path; the session records `mediaBytesInline` / `bytesEstimate` per
   response so `vivat responses show` can surface the budget state.

`vivat understand` already pre-processes the media (duration, storyboard, transcript
summary) into text/assets at session creation, so the history stays small: heavy media is
referenced by handle, and frame-level detail is fetched on demand by local tools.

### 2. High-level tool — `vivat understand` (+ MCP `vivat_understand`)

Input: `asset:<id>` (video / audio / image) + prompt. Output: text + `response_id` (+
any assets produced along the way). A follow-up passes `--previous-response-id resp_…`
and does **not** resend the media.

Inside, a bounded tool loop over vivat's own call shape (not upstream Responses
function calling): the model is offered a small, fixed, local toolset —

| tool | what it does |
|---|---|
| `snapshot(at)` | one frame of the video (timeline snapshot → JPEG asset) |
| `storyboard(every, columns)` | contact sheet of the video |
| `transcribe()` | speech-to-text of the audio track |

vivat translates the tool definitions and the model's tool-call / tool-result items to
each protocol's function-calling format (chat `tools` + `tool_calls`, Gemini
`functionDeclarations` + `functionCall`/`functionResponse`, Responses `function_call` /
`function_call_output`), executes the tools locally, feeds results back (as assets the
VL model can view in its next request), and stops at the final answer, a step budget
(about 4–6 rounds) or an error. Every call and observation is recorded in the session so
the next question can refer to "that frame from second 3".

The MCP tool is capability-gated on the browser (frame tools need Chromium, like
`vivat_timeline`); the main agent always receives text and references only — ADR 0002
stands.

## Boundaries

- Not a general agent loop: fixed media-tool allowlist, hard step budget, no arbitrary
  tools, no autonomy beyond inspecting the given asset.
- The main agent stays the brain: it decides when to ask, what to ask next, and what to
  do with the answer.
- State is opt-in, disposable and reference-only (no media bytes in the store); deleting
  `$VIVAT_HOME/responses/` loses conversation history, not assets.
- No upstream schema passthrough: no `previous_response_id` / `store` / server-side
  `tools` / raw `output[]` items / upstream errors in vivat's contract; protocol
  differences are converted by vivat.

## Phases

1. Session layer: `internal/responses` store (vivat's own records), `gen text
   --previous-response-id / --no-store`, canonical history → protocol conversion for
   every text protocol (including Responses-shaped ones), `response_id` in CLI / MCP /
   API envelopes, e2e tests with fake upstreams (multi-turn rebuilt from local history;
   media handles reused through `uploadcache`).
2. `vivat understand` single-turn wrapper: media pre-analysis (duration, storyboard,
   transcript) + model answer, returns text + `response_id`.
3. Bounded tool loop (`snapshot` / `storyboard` / `transcribe` executors + protocol
   function-calling conversion) and the MCP `vivat_understand` tool (packs, browser
   gating), with continuation tests.

## Acceptance

- `vivat gen text` accepts `--previous-response-id`, returns vivat's own `response_id`;
  the next turn is rebuilt from local canonical history and converted to the target
  protocol (no upstream `previous_response_id` / `store` / raw items are required or
  surfaced); media handles are reused through `uploadcache` without re-uploading.
- Upstream errors are normalized to vivat's error envelope.
- `vivat understand` answers questions about an asset, may call the local media tools
  within budget, returns text + `response_id`; a follow-up with the id does not resend
  the media; MCP returns text + references only (no image/bytes blocks).
- `go test ./...` green; e2e tests run against fake upstream servers.
