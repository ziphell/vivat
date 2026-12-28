# 0028 — LLM text-level leak scan (`vivat story leakscan`)

Status: **implemented (2026-12-25)** in `internal/story/leakscan.go` + CLI
`vivat story leakscan` + MCP `vivat_story action=leakscan` + toolbox schema.

Amended by 0041 (2026-12-26): scan calls send temperature 0 by default and the
report is cached under $VIVAT_HOME/cache/story-scan keyed by the unit prompts and
call parameters (`--refresh` recomputes); the default `--min-confidence` is 0.75.
The persona scan (persona_drift) was added in 0032.

## Context

- The deterministic `knowledge_leak` check (0017) only catches leaks where a block
  declares `mentions: [factId]`. Free prose written by an agent can leak implicitly —
  paraphrase, presupposition, foreknowledge, motive — with no `mentions` at all.
- This scanner is an **advisory** second pass: ask a configured text model whether a
  block reveals or acts on a fact its character does not know yet. The deterministic
  check stays authoritative; findings are advisory warnings.

## Decision

1. **Scan units (`leakUnits`):** per scene (optionally one scene via `--scene`, which also
   accepts a beat id), blocks are grouped by their knower — narration blocks
   (`prose`/`action`/`shot`) belong to the scene `pov`, `dialogue` blocks to their
   speaker; `note`/`transition` are ignored; blocks without text and knowers without
   blocks are skipped. For each (scene, knower) unit:
   - `known` = `knownFactsAt` (public facts + knowledge entries at/before the scene;
     wrong beliefs are shown alongside the truth),
   - `secrets` = non-public facts the character does not know at that scene yet.
   Units with no secrets are skipped (nothing to leak).
2. **Prompt:** a continuity-editor system prompt plus a unit prompt listing
   `KNOWN FACTS`, `SECRET FACTS` and `BLOCKS` (`[blockId] kind: text`, speaker for
   dialogue; 16 000-char budget) asks for strict JSON
   `{"findings":[{"block","fact","quote","reason","confidence"}]}`; the model is told to
   flag only reliance on a listed secret fact (not ignorance, wrong beliefs or generic
   observations).
3. **Parsing & filtering (`ParseLeakFindings`, `LeakScan`):** accepts `{"findings":[…]}`
   or a bare array, tolerating code fences / surrounding prose (first `{`…last `}` or
   `[`…`]`). Findings are dropped when the block is not one of the unit's blocks, the
   fact is not one of the unit's secrets (known facts / hallucinated ids), or
   confidence is below `MinConfidence` (default 0.6; omitted confidence counts as 1.0);
   duplicates by scene+block+fact are collapsed; results sorted by scene/block.
4. **Report:** `LeakScanReport{ok, name, revision, scenes, units, findings, issues}`;
   each finding yields a `CheckIssue` with severity `warning`, code
   `knowledge_leak_llm` (block/scene attached, message carries quote, reason and
   confidence); `ok` = no findings. It is **not** merged into `story check`/`simulate` —
   deterministic findings stay the gate.
5. **Surfaces:**
   - CLI `vivat story leakscan <dir|script.xml> [--scene <id>] [--provider p --model m]
     [--min-confidence 0.6] [--timeout 2m] [--json]` — the model call goes through
     `internal/ask` (`ask.Run`, `models.defaults.text` or explicit provider/model);
     JSON format `vivat.cli-story-leakscan@1`; exit 1 when findings exist.
   - MCP `vivat_story action=leakscan` (`scene`, `provider`, `model`,
     `min_confidence`); toolbox schema/description updated; `story --help`, SKILL and
     the bundled `story-writing` skill mention the command.
6. **Not in this rung:** caching responses by content hash, a verification/self-check
   second pass, auto-fix, merging into `story check`, scanning kernel documents.

## Verification

- `internal/story/leakscan_test.go`: core flow with a fake `Ask` — two units
  (sc1/lin narration + dialogue, sc2/mo; sc3 without POV skipped), prompt known/secret
  split (betray known for lin, secret for mo; letter secret for both), findings
  filtered (known fact, unknown block) and confidence threshold, sorted findings and
  `knowledge_leak_llm` warning issues; scene filter by id and beat id; 0.95 threshold
  drops a 0.8 finding; omitted confidence accepted as 1.0; Ask error propagation with
  unit context; `ParseLeakFindings` variants (object, empty, bare array, prose, fenced,
  invalid); no-secrets document makes zero model calls.
- `internal/cli/story_test.go` (`TestStoryLeakscanCLI`): stubbed model call —
  `--provider/--model` forwarded, prompt contains SECRET FACTS; JSON payload
  ok/findings/issues/units; `--min-confidence` drop; clean answer; unknown scene and
  model errors (exit 1, JSON error).
- `internal/mcp/story_test.go` (`TestStoryLeakScanTool`): stub leak model — finding
  payload (`ok:false`, knowledge_leak_llm, block/fact), provider/model/prompt passed;
  clean answer (`ok:true`, units 1).
- `go test ./...`.
