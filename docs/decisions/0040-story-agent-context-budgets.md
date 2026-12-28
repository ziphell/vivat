# 0040 — Story agent context budgets: show summary, capped POV secrets, check runtime opt-in, apply diff, navigation filters

Status: **implemented (2026-12-26)** — follow-up to 0038 (navigation layer): now that an
agent can navigate a story, the remaining bulk on the default entry points was measured
and cut, so the common calls stay small on a large script without losing access to the
full data.

## Context

Measured on the large fixture (1200 scenes, 30k blocks, ~500 facts):

| call | before | why |
|------|--------|-----|
| `story show --json` | 25.8 MB | returned the whole document |
| `story pov --scene sc1` | 55 KB | `secrets` (red lines) 719 facts / 42.8 KB = 77% |
| `story check --json` | 380 KB – 2.25 MB | `runtime.scenes` (one entry per scene) dominated |
| `story apply --json` | notes + createdIds only | no visible diff of what changed |

## Decision

1. **`story show` is a summary by default, `--full` prints the whole document.**
   Default: revision, counts, and an outline scene window (`--depth scene|beat`, `--from`,
   `--limit`, same shape as `story outline`, shared text printer). JSON:
   `{ok, path, revision, counts, outline}`. `--full` keeps the previous output
   (`document`). MCP `vivat_story action=show` mirrors it: summary by default,
   `full: true` adds `document` (the outline window accepts `depth`/`from`/`limit`).
   Skills tell agents to open large documents with `outline` / `read` / `grep` / `refs`.
2. **POV red lines are capped at the 30 most relevant (`DefaultPOVSecretsLimit`).**
   `POVOptions{SecretsLimit}` / `BuildPOVContextWithOptions`; `BuildPOVContext` stays
   unlimited (WebUI, tests). When cut, `Secrets` is ranked deterministically: facts
   referenced by this scene's blocks (mentions / reveals) first, then facts another
   character present in the scene knows by the end of the scene, then the rest in fact
   order; `SecretsTotal` carries the full count. CLI `--all-secrets`, MCP `all_secrets`.
3. **`check` omits the per-scene runtime breakdown by default.**
   `CheckOptions{RuntimeScenes}` / `CheckWithOptions` / `CheckFileWithOptions`;
   `Runtime.Scenes` has `omitempty` and is filled only on request — CLI
   `--runtime-scenes`, MCP `runtime_scenes`, HTTP `?runtime_scenes=1` (the WebUI story
   page passes it so its per-scene line stays). Per-scene seconds on demand:
   `story outline --seconds` (same `sceneEstimateSeconds` numbers).
   The MCP check payload also gained the missing count fields (`flags`, `memory`,
   `states`, `arcs`, `relations`) and `runtime`.
4. **`apply` receipts carry the diff.** After `story.Apply`, the receipt adds
   `changed` and, when changed, `diff` — a unified-style line diff of `script.xml`
   (3 lines of context, `@@ -old,count +new,count @@` hunks), also on `dry_run`.
   CLI prints it after the notes, MCP returns the field. `story.DiffLines` is a linear
   implementation (common prefix/suffix trim, LCS only under a size cap, patience-style
   unique anchors for larger stretches, replace hunk without anchors) — a plain LCS
   table like `timeline.DiffLines` would be quadratic on a 30k-line script.
5. **Navigation small items.**
   - `grep --what <kind>` (`GrepOptions.What`, CLI `--what`, MCP `what`, HTTP `what`)
     restricts matches to scene|beat|block|character|fact|flag|memory|state|relation|arc.
   - `refs` sorts anchored ledger entries (knowledge, memory, state, relation; character
     and fact targets) by discourse position (scene, beat) instead of ledger list order.
   - Series navigation: `story series outline <dir|series.xml>` (`SeriesOutlineFile`:
     one line per episode — id/title/path, counts, characters, facts, estimated
     seconds, missing flag; totals) and `story series grep <dir|series.xml> <pattern>`
     (`SeriesGrep`: Grep over every episode, matches tagged with the episode id;
     missing/unparsable episodes listed in `skipped`; `--what`, `--scene`,
     `--case-sensitive`, `--limit`). MCP `series_outline` / `series_grep`; no HTTP
     routes (series has none).

## Consequences

- Default entry points are small: show ≈ outline window (~57 KB at 1200 scenes),
  pov ≈ 12 KB at the same fixture, check runtime is a few numbers.
- Backwards compatibility: `show --full` equals the old `show`; `BuildPOVContext` and
  `EstimateRuntime` are unchanged; `runtime.scenes` is lost from the default check JSON
  (consumers opt in).
- Tests: `TestPOVSecretsCapAndRanking`, `TestCheckRuntimeScenesOptionAndOutlineSeconds`,
  `TestDiffLinesRoundTrip`, `TestDiffLinesScale`, `TestBuildRefsDiscourseOrder`,
  `TestSeriesOutlineAndGrep`, extended `TestGrep`, CLI `TestStoryCLI` (show summary vs
  `--full`, apply diff, series outline/grep), MCP `TestStorySeriesTool`.
