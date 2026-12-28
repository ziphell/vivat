# 0041 — Deterministic story scans: temperature 0 and a content-addressed report cache

Status: **implemented (2026-12-26)** — makes `story leakscan` / `story personascan` usable as
a gate: the same revision always yields the same report.

## Context

Re-testing the Three-Body fixture showed the advisory LLM scans are not reproducible: the
same `ep02` at revision 7 gave 0 findings in one run and 4 in the next (s7 叶文洁 f2/f8/f9,
s13 史强 f11 — all plausible ledger-completion suggestions). The model (DeepSeek) samples,
and the scan made no temperature request and kept no record of what it had answered, so a
gate built on `leakscan --json` could flip between ok and not-ok on an unchanged script.

## Decision

1. **`temperature` on the ask door.** `ask.Options.Temperature *float64` is passed into
   `gen.Request.Extra["temperature"]` (both protocol families already merge `temperature`
   via `mergeExtra`). `nil` keeps the provider default; `0` asks for the most
   deterministic sampling the provider offers. `ask.ResolveTextTarget(provider, model)`
   resolves the actual provider/model a call would use (so cache keys name the real
   default model, not the empty flag).
2. **Scans request temperature 0 by default.** `story leakscan` / `story personascan` gain
   `--temperature` (default `0`; `-1` = provider default) and pass it through
   `storyLeakAsk` / `storyPersonaAsk` (signature extended with `temperature float64`).
   MCP takes `temperature` (default 0, same `-1` meaning).
3. **Report cache keyed by the exact prompts + call parameters.** New
   `internal/story/scan_cache.go`: `scanKeyHasher` hashes (NUL-separated) the scan kind,
   its system prompt, every unit prompt (which captures the document content — including
   inherited kernel facts and series carry — the prompt templates and the scene filter),
   and the parameters provider, model, temperature, min confidence, scene. Any change that
   could change the answer changes the key, so a stale report is never served. The report
   is stored at `$VIVAT_HOME/cache/story-scan/<kind>-<sha256>.json` (atomic temp + rename,
   best-effort: write errors never fail a scan).
   - `LeakScanOptions` / `PersonaScanOptions` gain `Provider`, `Model`, `Temperature`,
     `CacheDir`, `Refresh`. `CacheDir == ""` disables caching (unit tests, embedders).
   - A cache hit returns the stored report without calling `Ask` (even with `Ask == nil`)
     and sets `Cached: true`, `CacheKey` (first 16 hex chars) and refreshes `Name`/`Revision`
     from the loaded document. A corrupt entry is ignored and recomputed.
   - `--refresh` (CLI) / `refresh: true` (MCP) ignores the entry and overwrites it.
   - Reports carry `cached` and `cacheKey`; CLI text appends `· cached (--refresh to rescan)`.
   - CLI/MCP resolve the cache dir from `config.Home()` and the target model through
     `ask.ResolveTextTarget`.

## Consequences

- Same revision + same parameters returns byte-identical findings: `leakscan` can be a
  gate, and re-running an unchanged script costs no model call.
- Temperature 0 alone is not a guarantee on every backend (MoE routing, batching, gateway
  defaults); the cache is what makes repeated answers identical. Changing the model,
  temperature, min confidence, scene, prompt templates, script or inherited series/kernel
  context produces a new key and a fresh call.
- Tests: `TestLeakScanCacheAndKey`, `TestPersonaScanCache` (hit without Ask, refresh,
  parameter variants, scene filter, edited document, corrupt cache); CLI
  `TestStoryLeakscanCLI` / `TestStoryPersonascanCLI` and MCP `TestStoryLeakScanTool`
  assert temperature passing, `cached: true` on a repeat, and `--refresh`/`refresh`
  calling the model again.
