# 0032 — Relations ledger, arc-turn replay, LLM persona scan and WebUI authoring forms

Status: **implemented (2026-12-26)** — four follow-ups to 0030/0031 landed together:
`internal/story/relations.go` + `relation_ops.go` (relations), `simulate.go` arc replay,
`personascan.go` (LLM persona consistency scan), and the WebUI state/relation/arc forms
(`web/src/pages/StoryForms.tsx`).

## Context

- 0031 added core/state/arc but left: no dynamic relationship ledger, no replay of arc
  turns ("does each turning beat actually change anything for the character?"), no LLM
  check for out-of-character writing, and no WebUI forms to author state/arc (POV panel
  showed them read-only).
- Relations are the counterpart of state: a character's stance toward another character
  changes over time (ally → rival → trust), with the same "latest entry at or before the
  scene wins" semantics and the same "change needs a cause" rule.

## Decision

1. **Relations ledger `Relation{From, To, At?, Kind?, Stance?}`** (empty `At` = from the
   start): ops `add_relation` (refuses self-relations and entries without kind/stance),
   `update_relation`, `remove_relation` keyed by (from, to, at); `Validate`: from/to
   required, distinct, declared characters (when cast declared), `at` is a scene/beat,
   duplicate (from, to, at) refused. XML `<relation from to at kind stance/>`.
   `currentRelationsAt(doc, character, sceneIndex)` gives the character's effective
   outgoing relations at the scene (latest anchor ≤ scene, inclusive; sorted by
   counterpart); `POVContext.Relations`; CLI `story pov` prints `relations (n): → mo (莫)
   · 盟友 · 开始依赖  [sc2]`; `CheckReport.relations` / `Counts.relations`.
2. **Check `relation_without_cause`** (warning): a relation change (non-opening entry
   for that pair) anchored in a scene with no cause (same cause set as
   `state_without_cause`: turn-ish beat, flag change, knowledge/memory anchored in the
   scene, arc turn beat).
3. **Simulate arc replay:** `SimulationReport.Arcs` (`SimArc{id, character, changed,
   total, turns:[{beat, changed, reasons}]}`). For each arc turn beat the replay checks
   whether anything changes for the arc's character in that beat/scene: flag
   `sets`/`clears` (when reachable), block `reveals`, a state / relation / knowledge /
   memory anchored at the beat or its scene. Idle turns report `arc_turn_idle` (warning)
   with scene/beat; CLI `story simulate` prints `arc <id> (<character>): n/m turns
   changed` with `✓/✗` reasons (and `(idle)`); JSON carries `arcs`.
4. **LLM persona consistency scan (`vivat story personascan`, MCP `vivat_story
   action=personascan`):** for each (scene, character with persona data — core
   want/need/lie/truth/wound or an effective state) it sends CORE, CURRENT STATE, recent
   memories (up to 5), present cast and the character's blocks (narration → scene POV,
   dialogue → speaker) to a configured text model, asking for strict JSON findings
   `{block, issue, quote, reason, confidence}` where `issue` is `out_of_character` |
   `unmotivated_shift` | `contradiction`; intentional contradictions explained by state/
   tension are not flagged. Findings are filtered (block in unit, confidence ≥
   `--min-confidence` default 0.6, omitted = 1.0, dedupe, unknown issue → out_of_character),
   sorted, and reported as warning issues `persona_drift`; advisory (not merged into
   check). CLI: `--scene` (scene or beat id), `--provider/--model`, `--min-confidence`,
   `--timeout`, `--json` (exit 1 on findings), model call via `internal/ask` with
   package-level `storyPersonaAsk` for tests; MCP has its own `storyPersonaAsk` stub.
5. **WebUI authoring forms** (`StoryForms.tsx`, POV tab): `StateForm` (goal/mask/tension
   for the selected character at the current scene → add_state or update_state, delete),
   `RelationForm` (from = selected character; counterpart, kind, stance, "from the
   start" checkbox → add_relation or update_relation; delete), `ArcSection` (arc list
   with delete + add/update form: id/character/from/to/turns/want/need/lie/truth);
   POV panel lists effective relations; 检查 panel renders arc replay
   (`arc-id (char) · n/m` + per-turn `✓/✗ [reasons] (idle)`). All mutations go through
   `/api/story/apply` with revision CAS. i18n additions; dist rebuilt
   (`index-DyccreP5.js`).
6. **Not in this rung:** numeric relation values (stance stays free text), simulate
   replay of state/relation changes themselves (only arc turns are checked now),
   WebUI editing of character core fields, relationship-memory ledger.

## Verification

- `internal/story/relations_test.go`: relation ops (duplicate/self/bad anchor/unknown
  character/empty refusal; update incl. clearing stance; remove with empty at), POV
  effective relations (start anchor, scene anchor, beat anchor inclusive, reverse
  direction separate, name lookup), `relation_without_cause` (opening OK, change
  flagged, turn beat clears), XML round trip, `TestSimulateArcTurns` (b1 idle → 
  `arc_turn_idle` warning in simulate and check; b2 reasons `flag,state,relation`; b3
  `memory`; arc `changed=2/3`, OK stays true).
- `internal/cli/story_test.go` (`TestStoryRelationsArcReplayCLI`): POV JSON/text
  relations + state; simulate JSON arcs/turns/issues and text summary; check JSON
  counts `relations: 2`, `arcs: 1`, `states: 1`.
- `internal/story/personascan_test.go`: unit building (only characters with persona
  data), prompt contains core/state/memories/present/blocks, finding filtering
  (unknown block dropped, low confidence dropped, dedupe, unknown issue normalized),
  threshold, omitted confidence, scene/beat filters, unknown scene, ask error context,
  `ParsePersonaFindings` variants, no-persona doc → zero calls.
- `internal/cli/story_test.go` (`TestStoryPersonascanCLI`) and
  `internal/mcp/story_test.go` (`TestStoryPersonaScanTool`): stubbed model — findings,
  `persona_drift` warnings, provider/model/prompt forwarded, threshold, clean, errors.
- WebUI `npm run typecheck` + `npm run build`; `go test ./...`.
