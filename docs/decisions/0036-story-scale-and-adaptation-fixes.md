# 0036 — Story scale and adaptation fixes (from the stress / Three-Body / DeepSeek test rounds)

Status: **implemented (2026-12-26)** — fixes for the issues reported by three test rounds
(capacity stress, a two-episode Three-Body TV adaptation, DeepSeek provider bring-up).

## Context

- Stress test: `to-timeline` was quadratic (470 s for 5000 scenes; 4.7 h extrapolated for
  30 000), `check` memory grew superlinearly (1.75 GB at 30 000 scenes) and had a few
  O(n²) ledger scans, and `apply` deep-cloned the whole document through JSON per batch.
- Three-Body adaptation: kernel coverage was graded per episode (episode 1 reported
  events episode 2 adapts as `kernel_uncovered`; the only workaround was a semantically
  wrong `omits`), facts had to be re-declared and re-learned facts disappeared from the
  POV packet when an episode omitted their declaration, and exports printed character
  ids instead of names.
- DeepSeek bring-up: `provider add --default` did not feed `models.defaults`; inline
  `--ops` on Windows hits the ~32 KB command-line limit with an unfriendly error; story
  HTTP POST bodies were unbounded; pacing was chars-only; leak scan's 0.6 threshold
  surfaced inferential warnings and the persona scan judged a one-field NPC.

## Decision

1. **`timeline.Build` (in-place builder).** `Build(doc, ops)` applies ops without cloning
   and validates once (one revision bump), for callers that own the document from scratch
   (the story projection). `add_overlay` / `add_clip` / `add_marker` use a `buildIndex`
   (id maps + auto-id counters; rebuilt lazily after any other op) instead of rescanning
   the document per op, and markers are sorted once at the end. `ProjectToTimeline` now
   calls `Build` once. Result: 1200 scenes 41.5 s → 1.0 s; 5000 → 1.26 s; 30000 → 4.3 s.
2. **`check` memory and scans.** The per-(character, beat) known-fact map cache is replaced
   by a membership index (`knownAt`: earliest anchor per character+fact, carry-known pairs,
   public facts). `fact_unestablished` is one known-set pass; `memory_conflict` groups
   once; state / relation `hasEarlier` group by character / pair and sort; `characterCause`
   becomes `causeIndex` (first flag beat per scene, lazily computed first presence-at-
   turn/reveal beat per (character, scene), earliest knowledge / memory / arc-turn beat).
   Result: 30 000 scenes 9.56 s / 1748 MB → 2.4 s / 443 MB; dense ledger scene 1.52 s →
   0.27 s.
3. **`Document.clone()`.** Apply clones structurally (`clone.go`) instead of
   JSON marshal/unmarshal, matching the JSON round-trip outcome (empty omitempty slices
   become nil, Carry / SeriesScope dropped, all slices and the Shot pointer deep-copied).
   JSON clone of the 5000-scene document was 309 ms, the structural clone 3.6 ms; in-process
   Apply(1 op) 19 ms. CLI apply time is now dominated by parsing/printing the XML file.
4. **Series-wide kernel coverage (`SeriesScope`).** `LoadFile` / `CheckFile` attach a
   `SeriesScope` for scripts listed in a series (events covered / omitted by *any* episode,
   `series_scope.go`); `checkKernelFor` skips `kernel_uncovered` for events another
   episode adapts or omits; `CheckSeriesFile` pre-parses all episodes and shares one scope.
5. **Inherited facts.** `Document.KernelFacts` (injected by `LoadFile`/`CheckFile` from the
   IP kernel; kept in JSON so an Apply clone preserves it, never written to script.xml) and
   `SeriesCarry.Facts` + `CarriedKnowledge.FactText` feed `effectiveFacts()` = declared
   facts → kernel facts → carried facts → carried knowledge texts (matched by id, the
   earlier source wins). `Validate` accepts kernel facts; knowledge / POV knows, secrets,
   audience / irony and leak scan all read `effectiveFacts()`.
6. **Export names.** Fountain cues, novel dialogue and storyboard dialogue use
   `Character.Name` (falling back to the id).
7. **Pacing coefficients.** Document fields `dialogueCps`, `actionCps`,
   `sceneBaseSeconds`, `shotSeconds` (ops `set_meta`, XML root attributes; 0 = defaults
   5 / 8 / 0 / 2). `sceneEstimateSeconds` uses them and adds the scene base to every scene
   that has written content.
8. **Smaller fixes.** Leak scan default `--min-confidence` 0.6 → 0.75 (inferential
   warnings dropped; explicit values still work); persona scan only considers characters
   with ≥ 2 core constants or an effective state; `provider add --default cap=model` also
   writes `models.defaults.<cap> = <id>/<model>` (pre-qualified values kept) and the text
   output names the default; `--ops` help and skills point large batches at `@file`
   (Windows command-line limit); all `/api/story/*` POST bodies decode through
   `decodeStoryBody` with a 16 MB limit; five pre-existing gofmt offenders fixed (CI green).

## Verification

- `internal/story/story_fixes_test.go`: clone ≡ JSON round trip, kernel facts inherited
  (load/validate/POV/Apply), series-wide kernel coverage, carry facts, export names,
  pacing coefficients (+ XML round trip), leak scan default threshold, thin-persona skip.
- `internal/timeline/build_test.go`: Build output equals per-op Apply; duplicate ids refused;
  auto ids continue after explicit ids; index rebuilt after non-add ops.
- `internal/cli/provider_default_test.go`: `--default` sets `models.defaults`.
- Measured (same fixtures as the stress test): timeline build 1200/5000/30000 scenes
  1.0 s / 1.26 s / 4.3 s; check t7 2.40 s / 443 MB; dense check 0.27 s.
- `go test ./...` green; `go vet ./...` clean.

## Not in this rung

WebUI virtual scrolling for > 2000 scenes (P5 from the stress report); LLM confidence
semantics beyond the threshold default; caching of XML parsing across CLI calls.
