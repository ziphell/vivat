# 0034 — Story writing loop closure: scene card, POV briefing, audience/irony, pacing, intents

Status: **implemented (2026-12-26)** — the writing/context pass over `internal/story` after
0033 (which fixed the ledger semantics), making the agent loop
`POV packet → write → check → revise` complete.

## Context

After 0033 the world-model ledgers were consistent, but a writer agent still could not
write a scene from the packet alone: the POV packet carried facts/memories/relations but no
scene heading, notes, beat outline or dramatic spine; there were no red lines ("what this
character must not know yet") and no audience view (who has been *told* what, so the agent
can use dramatic irony); scenes had no goal/conflict/outcome; the beat vocabulary was plot
functions only and dialogue had no place for subtext; and nothing measured page/runtime so
"one-minute pages", opening hooks and cliffhanger endings were ungraded.

## Decision

1. **Scene card (dramatic spine).** `Scene` gains `Goal` (what the POV wants here),
   `Conflict` (what blocks it), `Outcome` (what the scene turns to), `ValueShift` (the value
   at stake flipping, e.g. `安全 → 危险`) and `TargetSeconds`. Ops `add_scene` /
   `update_scene` accept them; XML scene attributes `goal conflict outcome valueShift
   targetSeconds`. `check` warns `scene_spine_missing` for every scene lacking goal,
   conflict or outcome (advisory, check stays OK). `POVContext.SceneCard` carries the
   heading, notes, spine and beats of the scene being written.
2. **POV packet is the scene briefing.** `POVContext` gains `SceneCard`, `Cast`
   (present characters with name/voice), `Learns` (facts whose winning knowledge entry is
   anchored inside this scene — `learnedAt` names the beat), `Secrets` (non-public facts
   the character does not know by the end of the scene — the red lines), `Audience` and
   `Irony`. `Knows` stays "by the end of the scene". The long-standing rule holds: unknown
   facts never appear among what the character knows — they appear only as explicitly
   labelled red lines (`secrets`) and dramatic irony (`irony`) the character must not act
   on. CLI `story pov` prints scene / scene card / notes / beats / cast and the new
   sections.
3. **Audience ledger is derived.** `AudienceFact{Fact, Text, At}`: `audienceFactsAt(doc,
   pos)` = public facts + facts disclosed by `block.reveals` in scenes/beats at or before
   the position (`At` = the beat that revealed it; public = empty). `audienceIronyAt(doc,
   order, character, pos)` = audience-known non-public facts the character does not know
   at the position (dramatic irony / suspense). No new authored entity: `reveals` is the
   record.
4. **Beat roles extended.** `obstacle`, `complication`, `decision`, `reversal` join the
   vocabulary (`KnownRoleList` for messages); `reversal` counts as a scene turn function
   (`sceneTurnRoles`); unknown roles remain warnings.
5. **Dialogue intent.** `Block.Intent` — what the speaker is after with the line (subtext,
   never spoken, not exported). Dialogue blocks only (validated; ops reject intent on other
   kinds; changing a block's kind clears it); XML attribute `intent` on `<dialogue>`.
6. **Pacing.** `Document.TargetSeconds` (ops `set_meta`, XML root attribute) opts the
   document into the episode rules; `Scene.TargetSeconds` is a per-scene slot.
   `EstimateRuntime(doc)` → `RuntimeReport{targetSeconds, totalSeconds, pages, scenes[
   {scene, seconds, pages, targetSeconds}], issues}`: written blocks only, timed with the
   projection heuristics (dialogue ≈ 5 chars/s, action/prose ≈ 8 chars/s, shot =
   `durationSec` or 2 s; 1 page ≈ 60 s). With a document target: `episode_runtime` (>15%
   off), `opening_hook_missing` / `ending_hook_missing` (first / last scene lacks a hook
   beat: role `hook` / `cliffhanger`, or device `hook` / `cold-open`); with a scene target:
   `scene_over_target` (>25% over). `CheckReport.Runtime` carries the report and check
   merges the pacing issues (warnings); CLI `story check` prints/JSON-carries the runtime.
7. **Loop instructions.** The bundled `story-writing` skill is rewritten around the loop
   (scene card first → POV briefing incl. red lines & irony → write with roles / intent,
   annotate facts → check clears errors and writing warnings → small CAS batches); main SKILL,
   toolbox description and `story --help` are synced.

## Verification

- `internal/story/story_writing_test.go`: `TestSceneSpineAndPacingFields` (spine warning,
  update clears it, set_meta targetSeconds, XML round trip incl. spine/target/intent,
  intent only on dialogue, kind change clears intent), `TestNewBeatRoles`,
  `TestPOVSceneCardCastAndLearns` (scene card, cast, learns, secrets, audience, irony,
  per-position audience), `TestPacingReport` (formula, tolerances, hooks, scene target,
  check runtime + merged issues, shot durations).
- Existing baselines updated with `dropCode(issues, "scene_spine_missing")`; POV tests
  assert the secret is absent from `knows` and present in `secrets` (CLI/MCP/JSON).
- `go test ./...` green; `go vet ./...` clean.

## Not in this rung

WebUI authoring forms for the scene card / pacing targets and POV panel sections
(`sceneCard`, `learns`, `secrets`, `audience`, `irony`); a series-level document
(multi-episode continuity); draft annotation/review surfaces.
