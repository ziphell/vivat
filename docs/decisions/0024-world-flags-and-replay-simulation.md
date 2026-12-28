# 0024 — World flags and replay simulation (`vivat story simulate`)

Status: **implemented (2026-12-25)** in `internal/story/simulate.go`,
`internal/story/flags_ops.go`, XML `flag`/beat attributes, `vivat story simulate`
(CLI), MCP `vivat_story action=simulate`, and `story check` integration.

## Context

- 0020 added structural device checks (quest chain has a settlement beat), but not a
  replay: a settlement beat whose precondition can never be satisfied still passed.
  The earlier design called this "replay verification": walk the beats in order over a
  boolean world state and catch unreachable beats / deadlocked quest chains.

## Decision

1. **Model additions (`script-source@1`):**
   - `Flag{ID, Desc, Initial}` declared at document level: a boolean world state;
     `Initial=true` means set before the story starts. XML:
     `<flag id="has_key" desc="拿到了钥匙" initial="true"/>`.
   - `Beat.When` (preconditions), `Beat.Sets`, `Beat.Clears` — comma-separated ids in
     XML attributes (`when="has_key" sets="door_open" clears="key_used"`).
   - Ops: `add_flag` (auto id `fl1`…), `update_flag` (desc/initial), `remove_flag`
     (refused while a beat references it); `add_beat`/`update_beat` accept
     `when`/`sets`/`clears` lists. `Validate`: flag ids unique; every `when`/`sets`/
     `clears` reference must be a declared flag.
2. **Replay (`Simulate(doc)`)**: state starts as the initial flags; beats are visited
   in document (discourse) order:
   - a beat fires when every `when` flag is set; its `clears` are applied first, then
     its `sets`;
   - an unmet precondition means the beat does not fire (its effects are **not**
     applied — so downstream beats depending on them fail too) and reports
     `precondition_unmet` (error); if the beat is a `quest-chain` settlement beat
     (role payoff/turn/resolve) it reports `quest_chain_deadlock` (error) instead;
   - a declared flag that is neither initial nor set by any beat reports
     `flag_never_set` (warning).
   The report carries `initial`/`final` flag sets, reachable/unreachable counts and
   per-beat `steps` (`met`, `unmet`, `applied` as `+flag` / `-flag`).
3. **`story check` integration:** check appends the simulation issues (deduplicating
   the structural `invalid` issue) and reports the `flags` count, so one check covers
   both static rules and the replay.
4. **Surfaces:** CLI `vivat story simulate <dir|script.xml> [--json]` (text: summary
   line, per-beat ✓/✗ steps, issues; exit 1 when not OK); MCP `vivat_story
   action=simulate`; `story --help`, SKILL and toolbox schema updated.
5. **Not in this rung:** branching/world-state choices (an unmet beat is reported, not
   searched for alternate paths), flag values beyond booleans, kernel-level flags,
   flag effects on knowledge/reveals.

## Verification

- `internal/story/simulate_test.go`: basic replay (initial/final sets, `+flag`/`-flag`
  steps, `flag_never_set` warning, check carries the issue + flags count);
  precondition failure and skipped effects (two `precondition_unmet`, final state
  unchanged); quest-chain deadlock (`quest_chain_deadlock` on a settlement beat,
  healthy chain completes); flag ops/validation (auto id `fl1`, duplicate id, unknown
  `when` flag, referenced remove refused, update); XML round trip of `<flag …/>` and
  `<beat … when sets clears>` incl. escaping and re-print determinism.
- `internal/cli/story_test.go` (`TestStorySimulateCLI`): simulate JSON (flags/beats/
  reachable/final/steps/flag_never_set), check flags count, unmet beat → simulate and
  check exit 1 with `precondition_unmet`.
- `internal/mcp/story_test.go`: `simulate` action returns steps/beats/reachable.
- `go test ./...`.
