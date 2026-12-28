# Price packs

vivat keeps cost audit local: a finished job records its normalized usage
(`billing.usage`) and its computed cost (`billing.costMicrocredits` /
`billing.cost`) on the job record (`$VIVAT_HOME/jobs/<id>.json`). The cost
comes from **price packs** — plain JSON files installed under
`$VIVAT_HOME/prices/`. There is no account, no wallet, no billing server.

This is an audit record, not a ledger: prices are user/community data, and no
price means no cost (never a silent zero).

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
| `track_seconds` | Σ audio track seconds (separation: `audio_out_seconds × tracks` by default) | `per_minute`, `per_second` |
| `images` / `chars` | image count / text characters | `per_item` |

`unitPrice` is required with `meter`/`unit`; `perRequest` is a flat price per
successful request. All components are additive. `cacheWritePerMillion`
omitted = `inputPerMillion`.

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
- `images` — `--count` (input).
- `chars` — prompt rune count (input).
- `inputPerMillion` — char-based token estimate (CJK ≈ 1 token/字, other ≈ 4
  chars/token) for text requests (estimated). `outputPerMillion` uses a
  `maxTokens` / `max_tokens` hint from `--extra` or provider options when
  given (estimated); without one it is reported as missing → `partial`.
- `video_in_seconds` / `audio_in_seconds` — probed from local or inlined
  references (mp4/mov/webm/mkv/wav/mp3 container headers). Remote URLs are not
  fetched for a quote.
- `audio_out_seconds` — from the matched mode's `estimate` declaration in the
  protocol manifest (below); otherwise, for audio generation, estimated
  spoken duration from the prompt (CJK ≈ 4 chars/s, other ≈ 15 chars/s).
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
