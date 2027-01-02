# Price packs

vivat keeps cost audit local: a finished job records its normalized usage
(`billing.usage`) and its computed cost (`billing.costMicrocredits` /
`billing.cost`) on the job record (`$VIVAT_HOME/jobs/<id>.json`). The cost
comes from **price packs** — plain JSON files installed under
`$VIVAT_HOME/prices/`. There is no account, no wallet, no billing server.

This is an audit record, not a ledger: prices are user/community data, and no
price means no cost (never a silent zero).

Local pricing is deliberately single-track for the **settlement cost formula**:
`tiers` describes what the call costs under your price table. For the
`vivat-api` catalog snapshot this local cost is **the gateway sale price**
(what you pay vivat-maas), not the upstream provider cost — upstream cost /
margin accounting lives in vivat-maas. An entry may additionally carry
`estimateTiers` as a quote-only formula; it never conflicts with `tiers`
because estimates use request inputs while cost/settlement uses provider
usage.

## Usage

```bash
vivat price validate docs/pricing-packs/volcengine-ark-seed-audio.json
vivat price add docs/pricing-packs/volcengine-ark-seed-audio.json   # copy to $VIVAT_HOME/prices/
vivat price list --json
vivat price show volcengine-ark-audio                # entries matching a key
vivat price test volcengine-ark-audio/doubao-seed-audio-1-5-261128 \
  --usage '{"duration_ms":90000}' --mode video_ref --json
vivat price test volcengine-ark-audio-separate/doubao-seed-audio-1-5-261128 \
  --usage '{"duration_ms":60000,"tracks":3}' --mode separate --json   # 3 tracks × 1 min × 0.35 = 1.05 元
vivat price remove volcengine-ark-seed-audio
vivat price rates                                     # primary currency + USD-based exchange rates
vivat price currency CNY                              # primary currency (configure once; display/budgets follow)
vivat price rate CNY 7.0                              # override a rate: 1 USD = 7.0 CNY
vivat usage --month 2026-12 --json
```

`vivat task show <id>` prints the job's `billing` line; `task list` adds
`cost=` when a billing record exists.

## Primary currency and exchange rates

Price packs keep their own `currency` (default `CNY`); every quote and
`job.billing` record keeps the native currency of the matched pack. Exchange
rates are client-side and always **USD-anchored** (`1 USD = rates[X] X`), while
`pricing.currency` chooses the primary currency (default `USD`) for default
budgets, quote display equivalents and `vivat usage` totals:

```json
"pricing": { "currency": "CNY", "rates": { "CNY": 7.2 } }
```

- `currency` = primary currency (default `USD`); changing it never redefines or
  inverts the rates.
- `rates[X]` = units of `X` per 1 USD (`1 USD = 7.2 CNY`); USD is implicit 1.
  Built-in reference: `CNY: 7.2`.
- `vivat price currency CNY` sets the primary currency (fails if the currency
  has no rate yet); `vivat price rate CNY 7.0` overrides a rate;
  `vivat price rates [--json]` prints the effective table.
- `--max-cost` / MCP `max_cost` / agent `--max-cost` default to the primary
  currency; pass `--max-cost-currency <CODE>` / `max_cost_currency` to pin
  another currency. The quote is converted through USD before comparing; a
  missing rate fails closed (no silent 1:1).
- `vivat usage` totals are in the primary currency; each item keeps its native
  `currency`/`cost` plus `usdCost` and `baseCost` (primary), and `totals` gives
  the per-native-currency breakdown. Currencies without a rate are listed in
  `unconverted` and excluded from the total.
- Exchange rates affect budgets and display/aggregated totals only; recorded
  costs are never rewritten.

## Pack format (schemaVersion 1)

```json
{
  "schemaVersion": 1,
  "name": "volcengine-ark-seed-audio",
  "currency": "CNY",
  "updatedAt": "2026-12-21",
  "publisher": "vivat",
  "source": "https://…",
  "entries": {
    "<key>": { "tiers": [ { …tier… } ] }
  }
}
```

- `name` is required and also decides the file name (`<slug>.json`).
- `entries` keys are looked up at job end in this order: `<provider id>/<model>`
  (the user's configured provider name, e.g. `ark-main/…`), then
  `<protocol id>/<model>` (e.g. `volcengine-ark-audio/…`), then `<model>`.
  A community pack should use `<protocol id>/<model>`; a user override can use
  the provider id.
- **Tiers are tried in order; the first match wins.**

### Tier fields (monetary values in `currency`, 元 by default)

Each tier may also set its own `currency` (ISO code) to override the pack-level
`currency`; this lets `estimateTiers` and `tiers` use different native
currencies (for example estimate in CNY while cost/settlement is USD). The
matched quote keeps the estimate tier's currency and `job.billing` keeps the
cost tier's currency; USD-anchor and primary-currency equivalents are computed
through `pricing.rates` (a missing rate leaves the equivalent unconverted).

Token rates are 元 per **million tokens**:

| field | meaning |
|---|---|
| `inputPerMillion` | non-audio, non-cached input tokens |
| `inputAudioPerMillion` | audio input tokens |
| `cachedPerMillion` | non-audio cache-hit input tokens |
| `cachedAudioPerMillion` | audio cache-hit input tokens |
| `cacheWritePerMillion` | cache-write tokens (falls back to `inputPerMillion` when omitted) |
| `outputPerMillion` | output tokens |

Unit-priced meters (seconds / item counts):

| `meter` | value used | allowed `unit` |
|---|---|---|
| `audio_out_seconds` | audio output duration (from `usage.duration_ms`, or output probe) | `per_minute`, `per_second` |
| `audio_in_seconds` | input audio duration | `per_minute`, `per_second` |
| `video_in_seconds` / `video_out_seconds` | video duration | `per_minute`, `per_second` |
| `video_total_seconds` | input reference video + output video seconds (or provider `usage.duration`) | `per_minute`, `per_second` |
| `track_seconds` | Σ audio track seconds (separation: `audio_out_seconds × tracks` by default) | `per_minute`, `per_second` |
| `images` / `chars` / `tts_chars` | image count / plain text characters / TTS weighted characters (Han ×2, other ×1 — Doubao TTS 3.0 / vivat-maas `ttschar`) | `per_item` |

`unitPrice` is required with `meter`/`unit`; `perRequest` is a flat price per
successful request. All components are additive. `cacheWritePerMillion`
omitted = `inputPerMillion`. `inputImagePrice` / `freeInputImages` add a
per-image fee for billable input images (`max(0, inputImages - freeInputImages)`)
alongside output `images` fees (Seedream 5.5 input image billing).

### 估价公式与成本公式分开配置（`estimateTiers`）

每个 entry 可以选择配置两套公式：

- `tiers`：**结算公式**，任务完成后用上游返回的 `usage`（Token、实际时长等）结算；
- `estimateTiers`：**估价公式**，仅用于运行前的 `vivat gen --dry-run`、`--max-cost` 和预估展示，用请求输入推导出的用量（输入/输出视频秒数、图片数、字符数等）计算。

`estimateTiers` 存在时，估价只走它；未配置 `estimateTiers` 时，只有 `tiers` 能在输入完全确定时给出 `exact` 报价，否则返回 `billed_by_usage` / 不显示数值估价，**不会把 `tiers` 售价公式当作估价**。估价命中 `estimateTiers` 时结果固定为 `estimated`（带 `estimateRule: true`），不会被当作精确成本锁定，任务结束后仍用 `tiers` 按真实 usage 结算。`vivat connect` / `vivat price refresh vivat-api` 生成线上网关快照时，会同时读取 `/api/catalog` 的 `tiers`（售价）与 `estimateTiers`（估价）；网关档位配置了估价公式时，快照会写入本地 `estimateTiers`。

### 估计的输入与默认值规则

- **best-effort**：`vivat gen --dry-run` / 报价按当前可用参数尽力计算——本地文件或资产会先在本机 probe 时长/分辨率/fps（不会为了估价上传）；请求中的显式参数（`resolution`、`duration`、`fps` 等）直接使用。
- **已有 `vivat_file://<file_id>` 时**：CLI 会 best-effort 读取 Files API `GET /v1/files/{id}` 的元数据（宽高/时长等）用于估价，不下载、不重复上传；服务端 probe 的字段优先于客户端 hint，服务端缺失的字段才保留前端 best-effort 值。
- **公式不满足就不显示估价**：匹配不到估价档位，或匹配到档位但缺少必需 meter/用量（例如公网 URL 没有时长/分辨率元数据）时，返回 `billed_by_usage` / `unknown`，不生成一个兜底数字；不会在代码里静默推断默认分辨率。
- **默认值必须显式声明在公式/协议里**：如果某个工具/协议希望缺省时按默认档（如默认 720p）估价，应在 `estimateTiers` 里显式配置 `selector: {}` 的默认档（或由协议 manifest 显式声明默认值），前端/CLI 按公式可见地执行；也可以选择不配置默认档（参数不足不估价）。

视频估价可以使用 `video_total_seconds` 计量（= 输入参考视频秒数 + 输出视频秒数），适合“估价按输入+输出秒数计价、成本按 Token 或实际 usage 结算”的模型。例如 Seedance 2.5 这类“前置按秒估价、后置按 Token 成本”的场景：

```json
"vivat-api-seedance/volcengine/doubao-seedance-2-5-260628": {
  "tiers": [
    {"selector": {"resolution": "720p"}, "outputPerMillion": 4.0}
  ],
  "estimateTiers": [
    {"selector": {"resolution": "720p"},
     "meter": "video_total_seconds", "unit": "per_second", "unitPrice": 0.5}
  ]
}
```

### Selectors

```json
"match":  { "mode": ["t2a", "ta2a"] }        // or "mode": "video_ref"; "*" matches any mode
"when":   { "inputTokens": {"lte": 32000},   // whole-request token-length tier
            "time": {"start": "00:30", "end": "08:30", "tz": "+08:00"} }
```

- `match.mode` matches the task mode declared by the protocol manifest
  (`"modes": [{"id": "…", "when": {…expression…}}]`, see the Seed Audio
  manifests). Omit `match` to match any mode.
- `when.inputTokens` compares **total input tokens** (uncached text/audio +
  cache hits + cache writes): `gt`/`gte`/`lt`/`lte`, all optional. This models
  context-length tiers (e.g. Doubao: [0,32] / (32,128] / (128,256] K tokens
  with different rates). It is whole-request tier selection, not progressive.
- `when.time` is a daily window `[start, end)`; `start > end` wraps past
  midnight. `tz` accepts an IANA name, `UTC`, `Local` or a fixed offset like
  `+08:00`; empty = Asia/Shanghai (+08:00). Evaluated at the job's start time.
  Covers peak/off-peak prices.

### Examples

Context-length tiers + cache rates (Doubao-Seed-2.0-lite, from the Volcengine
LLM price list):

```json
"ark-main/doubao-seed-2.0-lite": {
  "tiers": [
    {"when": {"inputTokens": {"lte": 32000}},
     "inputPerMillion": 0.60, "inputAudioPerMillion": 9.00,
     "cachedPerMillion": 0.12, "cachedAudioPerMillion": 1.80, "outputPerMillion": 3.60},
    {"when": {"inputTokens": {"gt": 32000, "lte": 128000}},
     "inputPerMillion": 0.90, "inputAudioPerMillion": 13.50,
     "cachedPerMillion": 0.18, "cachedAudioPerMillion": 2.70, "outputPerMillion": 5.40},
    {"when": {"inputTokens": {"gt": 128000, "lte": 256000}},
     "inputPerMillion": 1.80, "inputAudioPerMillion": 27.00,
     "cachedPerMillion": 0.36, "cachedAudioPerMillion": 5.40, "outputPerMillion": 10.80}
  ]
}
```

Peak / off-peak (DeepSeek-V4.1-Flash style):

```json
"ark-main/deepseek-v4.1-flash": {
  "tiers": [
    {"when": {"time": {"start": "00:30", "end": "08:30"}},
     "inputPerMillion": 1.00, "cachedPerMillion": 0.02, "outputPerMillion": 4.00},
    {"inputPerMillion": 2.00, "cachedPerMillion": 0.04, "outputPerMillion": 8.00}
  ]
}
```

Per-weighted-character TTS (Doubao TTS 3.0 style; `unitPrice` is the price per
weighted character):

```json
"vivat-api-ark-tts-3-0/doubao-seed-tts-3.0": {
  "tiers": [
    {"meter": "tts_chars", "unit": "per_item", "unitPrice": 0.00006}
  ]
}
```

Per-minute audio by task mode: see
[volcengine-ark-seed-audio.json](volcengine-ark-seed-audio.json).

## How usage is normalized

The raw provider `usage` object is mapped to a normalized vector
(`billing.usage` in the job record):

- OpenAI-style: `prompt_tokens` (includes cache hits) / `completion_tokens`,
  `prompt_tokens_details.cached_tokens`, `…audio_tokens`, `…cached_audio_tokens`.
- Anthropic-style: `input_tokens` / `output_tokens` / `cache_read_input_tokens`
  / `cache_creation_input_tokens`.
- DeepSeek-style: `prompt_cache_hit_tokens` / `prompt_cache_miss_tokens`.
- Durations: `duration_ms` (e.g. Seed Audio 1.5) → `audioOutSeconds`.
- Characters: `characters` / `chars` → `chars`; `tts_characters` / `tts_chars` / `weighted_characters` / `weighted_chars` → `ttsChars`.

**Input-derived fallback for billing:** provider-reported usage wins for every meter it carries, but meters that are determined by the request itself do not require a usage response: `chars` / `tts_chars` from the prompt (Han ×2, other ×1 for TTS), `video_out_seconds` from `--duration`, and `audio_in_seconds` / `video_in_seconds` from local or inlined reference probes (container headers; remote URLs are not fetched). A flat `perRequest` tier is billed even when no usage is reported at all. Output counts and durations (`images` from provider `generated_images` or stored output image assets; `audio_out_seconds` / `video_out_seconds` from provider usage or stored output probes) settle after the job; request `--count`, `maxImages`, and manifest mode `estimate` mappings are quote-only predictions and never settle or lock a job.
- Audio separation: `tracks` = number of audio assets produced,
  `trackSeconds = audioOutSeconds × tracks` when the usage does not carry them.

Token split (non-overlapping): `inputTextTokens`, `inputAudioTokens`,
`cachedTextTokens`, `cachedAudioTokens`, `cacheWriteTokens`, `outputTokens`.
`total input` = all five input-side components.

## Status values

- `computed` — a tier matched and every used component had a rate.
- `partial` — a tier matched but some rate was missing (`missing` lists them);
  the recorded cost covers only the priced components.
- `unpriced` — an entry exists for the job's key but no tier matched (e.g. the
  job's mode has no tier).

No entry → the job has no `billing` field.

## Pre-run quotes and --max-cost

The same price pack powers a pre-execution **quote** (`quote` in `gen --dry-run`
JSON, and on the job record as `job.quote`): usage is predicted from the
request inputs (never by calling the provider), then the same tier matching
runs on the predicted vector.

**Input-locked vs usage-settled pricing.** When the quote is `exact` (every
priced component is determined by the request inputs — prompt chars/weighted
TTS chars, requested counts/duration, probed input-media durations, or a flat
`perRequest`), the cost is **locked at submission**: final billing returns that
quoted cost unchanged with `billing.locked: true` and provider usage never
reprices it. Manifest mode `estimate` mappings are predictions only: they
produce `estimated` quotes and never lock final cost. Components that depend on
the provider's response (token counts, actual output duration, output track
count, …) are settled after the job from provider usage (or stored output probe
when usage omits duration); in a mixed tier those usage-settled components use
provider usage while input-determined meters stay fixed to the submitted request.

| quote status | meaning |
|---|---|
| `exact` | every priced component is determined by the inputs (`basis: input`) — the price is known before running |
| `estimated` | at least one component was predicted; `highMicrocredits` carries the upper bound when one exists |
| `partial` | a tier matched but a needed rate or predicted meter is missing (`missing`) |
| `unknown` | an entry exists but no tier matched, or nothing could be priced |

Each `components[]` line has `meter`, `qty`, `unit`, `rate`, `costMicrocredits`
and `basis` (`input` or `estimated`).

How meters are predicted:

- `perRequest` — always 1 (input).
- `images` — `--count`, or the mode's `maxImages` upper bound for group/layer modes (estimated; final cost uses provider `generated_images` or stored output image count).
- `chars` — prompt rune count (input).
- `tts_chars` — prompt weighted count, Han ×2 and every other rune ×1 (input); matches TTS 3.0 billing (and vivat-maas `ttschar`).
- `inputPerMillion` — char-based token estimate (CJK ≈ 1 token/字, other ≈ 4
  chars/token) for text requests (estimated). `outputPerMillion` uses a
  `maxTokens` / `max_tokens` hint from `--extra` or provider options when
  given (estimated); without one it is reported as missing → `partial`.
- `video_in_seconds` / `audio_in_seconds` — probed from local or inlined
  references (mp4/mov/webm/mkv/wav/mp3 container headers). Remote URLs are not
  fetched for a quote.
- `audio_out_seconds` — estimated from the matched mode's `estimate`
  declaration in the protocol manifest (below) and marked `estimated`, never
  locked; otherwise, for audio generation, estimated spoken duration from the
  prompt (CJK ≈ 4 chars/s, other ≈ 15 chars/s). Final cost always comes from
  provider usage (`usage.duration_ms`) or the probed stored output audio
  duration, not from input video duration.
- `track_seconds` (audio separation) — central: input audio seconds × 1 track;
  high bound: × 6 tracks.

Manifest `modes` can declare how a mode's billable meters map to input-derived
meters, e.g. Volcengine Seed Audio 1.5:

```json
"modes": [
  {"id": "video_ref", "when": {...}, "estimate": {"audio_out_seconds": "video_in_seconds"}},
  {"id": "separate", "estimate": {"track_seconds": "audio_in_seconds"}}
]
```

`vivat gen … --max-cost <amount>` is the budget gate: the quote is converted
from its pack currency into the limit currency (`--max-cost-currency <CODE>`;
default: the primary currency, see `vivat price rates`) through the USD anchor
and compared with the limit (for `estimated` quotes the **high bound** is
compared). The same applies to MCP `max_cost` / `max_cost_currency` and
`vivat agent --max-cost` / `--max-cost-currency` (agent spec
`limits.maxCostCurrency`). A `partial` or `unknown` quote, or a currency without
a configured exchange rate, does not pass the gate — complete the price pack /
configure the rate or omit `--max-cost`. The gate runs before any upstream
request; a blocked attempt is recorded as a failed job with the error message.
Quotes also carry `usdCost` and `baseCurrency` / `baseCost` alongside the native
ones.

After the job finishes, `job.billing` holds the measured cost and
`task show` prints `variance: +x% vs quote`. The MCP `vivat_generate` tool
takes `max_cost` for the same gate and returns `plan.quote` on `dry_run`; the
WebUI Tasks table shows the cost column.

## Monthly report

`vivat usage [--month YYYY-MM] [--since YYYY-MM-DD] [--until YYYY-MM-DD]
[--provider <id>] [--model <id>] [--json]` sums the local `job.billing` records:
total cost in the primary currency, per provider/model/currency rows (native
cost plus `usdCost` and `baseCost`), the per-native-currency `totals`
breakdown, plus counts of partial / unpriced / no-billing succeeded jobs. It is
computed from `$VIVAT_HOME/jobs` — no database, no server.

## Out of scope (v1)

- Cache storage duration fees (e.g. 元/M token/hour) — cross-time accrual, not
  part of a single request's usage; the Volcengine bill stays authoritative.
- Progressive (bracketed) pricing — tiers are whole-request selection.
- Sale prices / markup / wallets — this is a local BYOK cost audit.
- Historical calibration of estimates (quote-vs-billed ratios per model/mode).
