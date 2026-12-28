# 0037 — Story large-document follow-ups: virtualized WebUI tree, fast XML scanner, batch id cache, persona boundary

Status: **implemented (2026-12-26)** — the remaining items from the stress / adaptation report
after 0036 (P5, the residual `apply` cost, the personascan one-liner false positive).

## Context

- P5: the story page rendered the whole scene/beat tree — a 5000-scene document meant 5002
  rows and ~105 000 DOM nodes with a ~0.5 s long frame at 1200 scenes.
- `apply`: after the structural clone (0036) the remaining cost at 30 000 scenes was the
  per-op `allIDs` full scan (every id-minting op rebuilt the scene/beat/block id set) plus
  the XML parse (1.8 s for 61 MB through encoding/xml).
- `personascan` still flagged a defiant one-liner (史强's "虫子" speech, 0.75) as
  `out_of_character`; the prompt had no boundary rule for aphorisms / catchphrases.

## Decision

1. **Virtualized scene tree (`SceneTreeList` in `web/src/pages/Story.tsx`).** The scene +
   beat rows become a fixed-row-height virtual list (34 / 28 px) rendered in a scroll
   container inside the sticky tree: a prefix-offset array + binary search pick the
   rows inside the viewport ±320 px overscan; the selected row is scrolled into view on
   selection change. CSS: `.story-tree { overflow: hidden }` with a scrolling
   `.story-tree-list` (flex child, `min-height: 120px`; mobile keeps a 60vh cap).
   `IssueList` renders the first 200 issues with a "show all" button. Result on the
   5000-scene fixture: ~620 DOM nodes (was ~105 000), 47 tree buttons in the DOM, after
   scrolling to the end the bottom scenes (sc4993–sc4999) render; selecting one shows its
   scene form (4362 nodes with the scene's blocks).
2. **Fast XML scanner (`internal/story/xmlfast.go`).** A byte-level scanner for the
   restricted XML the story family writes (elements, double-quoted attributes, text, XML
   prolog, entity decoding + CRLF normalisation) building the same `*xmlNode` tree;
   anything it does not recognise (comments, CDATA, single quotes, namespaces, malformed
   markup) returns a fallback sentinel and `parseXMLTreeSlow` (encoding/xml) takes over
   with full compatibility and exact error messages. 18.5 MB 386 ms → 210 ms; 61 MB
   1.83 s → 1.08 s.
3. **Per-batch id cache (`Document.idSet`).** `allIDs` caches the id set on the document
   for the duration of one `Apply` batch: the id-minting ops (`add_scene` / `add_beat` /
   `add_block`) insert the chosen id, the remove ops drop the cache (so a freed id can be
   reused exactly like a fresh scan), and `clone()` starts each batch with a nil cache.
   `Apply(100 ops)` on the 30 000-scene document: 3.44 s → 0.27 s; CLI `apply` on
   t3 / t5 / t7: 1 op 0.15 / 0.35 / 1.65 s, 100 ops 0.25 / 0.63 / 2.46 s (was
   0.19/0.70/2.40 and 0.47/1.82/6.11).
4. **Persona scan boundary.** The system prompt now says not to flag a memorable
   one-liner, catchphrase, joke, taunt, rhetorical flourish or defiant declaration merely
   for being terse or dramatic — only when its content contradicts the core or the
   current state — and to leave it out (or report below 0.6) when in doubt. Re-run on
   the Three-Body ep02 (`--scene s9` and the full episode): 0 findings (was 5, incl. the
   0.75 one-liner).

## Verification

- `internal/story/xml_fast_test.go`: fast tree ≡ slow tree on canonical inputs (entities,
  numeric refs, CRLF, CJK) and fallback for comments / single quotes / namespaces;
  `TestBatchIDCache`: auto ids unique in a batch, duplicate explicit ids refused, a freed
  id reused after a remove.
- Browser check on the 5000-scene fixture (local `vivat serve --no-auth`): 625 DOM nodes,
  47 tree buttons, bottom scenes render after scrolling, selection works.
- `verify_fix.py` re-run: inherited facts (f5/f6 `learnedAt ep1`), export names, pacing
  coefficients, provider `--default`, `--ops` hint; personascan ep02 25 units / 0 findings.
- `go test ./...` green; `tsc --noEmit` + `vite build` (dist rebuilt).

## Not changed

`episode_runtime` warnings on skeleton scripts (a true reading of written content; tune
with the pacing coefficients or write the scenes out); the story page still fetches the
whole document JSON (≈ XML size) on load.
