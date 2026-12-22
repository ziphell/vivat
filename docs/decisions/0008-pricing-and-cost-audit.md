# 0008 — Price packs and per-job cost audit

Status: accepted (2026-12-21)

## Decision

Cost audit is local and data-driven: finished jobs record normalized usage and
a computed cost (`Job.Billing`) from **price packs** — plain JSON files in
`$VIVAT_HOME/prices/`. There is no account, wallet or ledger; packages are
user/community data validated by `vivat price validate` and installed with
`vivat price add`.

Pieces:

- `internal/pricing` — pack schema (`SchemaVersion` 1), validation, raw-usage
  normalization (`Usage`), tier matching and cost calculation.
- `Job.Billing` — status (`computed` / `partial` / `unpriced`), currency,
  `costMicrocredits`, formatted `cost`, matched `mode` / `tier` / `priceKey` /
  `pack` / `priceUpdatedAt`, `missing` rates, and the normalized `usage`.
- `internal/gen` — on a succeeded job, `computeBilling` resolves the protocol's
  task mode from the manifest `modes` declaration, normalizes `usage`,
  derives audio track meters from stored assets, and records `Job.Billing`.
- Manifests may declare `modes`: ordered `{id, when}` entries evaluated with
  the existing manifest expression engine against `request.*`; the first
  truthy `when` wins, a mode without `when` is the default. This is how one
  protocol/model with different task shapes (Seed Audio 1.5: `t2a`, `ta2a`,
  `ti2a`, `video_ref`; separate: `separate`; dubbing: `dubbing`) gets
  different prices.
- Tier = `{match: {mode}, when: {inputTokens range, time window}}` plus rates:
  token rates (input / audio input / cached / cached audio / cache write /
  output, 元 per million tokens), one unit-priced meter (`audio_out_seconds`,
  `audio_in_seconds`, `video_in_seconds`, `video_out_seconds`,
  `track_seconds`, `images`, `chars`; `per_minute` / `per_second` /
  `per_item`), and/or `perRequest`. Components are additive; amounts are
  元 in `currency`, converted to microcredits (1 元 = 1,000,000) and rounded
  up once.
- Lookup keys at job end: `<provider id>/<model>`, `<protocol id>/<model>`,
  `<model>` — first hit across packs sorted by file name. Tiers are tried in
  order; first match wins.
- CLI: `vivat price list|show|validate|add|remove|dir|test`; `task show`
  prints the billing line and `task list` appends `cost=`. `vivat usage
  [--month YYYY-MM] [--since|--until] [--provider|--model] [--json]` sums the
  local billing records (total, per provider/model rows, partial/unpriced/
  unbilled counts). The WebUI Tasks table shows a cost column; MCP
  `vivat_generate` accepts `max_cost` and returns `plan.quote` on `dry_run`.
- Pre-run quote (`pricing.QuoteResult`): predicted usage from the request
  inputs (prompt text, counts, probed input-media durations, manifest mode
  `estimate` declarations) evaluated by the same tier matcher. Status
  `exact` / `estimated` / `partial` / `unknown` plus per-component `basis`
  (`input` / `estimated`) and `highMicrocredits` upper bound when one exists.
  Shown in `gen --dry-run` (`plan.quote`) and stored on the job (`job.quote`).
  `--max-cost` gates on the quote (high bound for estimated quotes) before
  any upstream request; `partial`/`unknown` quotes do not pass; `task show`
  prints the billed-vs-quote variance.
- Docs/example pack: `docs/pricing-packs/`.

## Consequences

- No price entry → no `billing` field. An entry with no matching tier →
  `unpriced`; a matched tier missing a needed rate → `partial` with `missing`.
  Costs are never silently zero.
- Price packs are plain data (no code) and can be produced by a third-party
  agent from natural language / vendor price pages; vivat validates schema and
  unknown fields before installing.
- Usage normalization is best-effort across provider shapes (OpenAI /
  Anthropic / DeepSeek / duration_ms). Audio-modality token splits and the
  per-separate-track `duration_ms` meaning need real response samples to
  confirm; until then such splits are only what the provider reports.
- Out of scope in v1: cache storage duration fees (元/M token/hour, cross-time
  accrual), progressive bracketed pricing (tiers are whole-request selection),
  sale price / markup, wallets, historical calibration of estimates
  (quote-vs-billed ratios).
