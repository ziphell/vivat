# 0030 — Character episodic memory (`memory` ledger + POV memory stream)

Status: **implemented (2026-12-26)** in `internal/story` (`document.go`, `memory.go`,
`memory_ops.go`, `xml.go`, `check.go`, `knowledge.go`) + CLI `story pov` / `story check`
+ WebUI POV panel + MCP `vivat_story` (apply/pov).

## Context

- The knowledge ledger (0017) models **semantic memory**: which facts a character
  knows, when and how they learned them (with `belief` for wrong knowledge). It does
  not model **episodic memory**: what a character remembers experiencing, in their own
  subjective version (possibly distorted), with an emotional colour and salience —
  nor what an audience-facing writer needs to keep characterization and continuity
  ("he was there that night; he remembers it as…").
- Design goals from the discussion: memory should mostly be **derived** from presence
  (no authoring burden), with explicit overrides for subjective/distorted memories;
  the POV packet should carry the memory stream into the writing context; forgetting is
  approximated by salience-weighted trimming rather than a separate decay model.

## Decision

1. **Authored memory entry (`Memory`)** in `script-source@1`:
   `{Character, At (scene or beat id), Text, Feeling?, Salience (0..1, default 0.5),
   Distortion?, Event? (kernel event id), Via? (e.g. toldBy:<character> — a memory of
   something the character did not witness)}`. XML:
   `<memory character="lin" at="b1" feeling="警觉" salience="0.9" distortion="他以为是风" event="e1" via="…">text</memory>`.
   Ops: `add_memory` / `update_memory` / `remove_memory` keyed by (character, at);
   `Validate`: character declared (when cast declared), `at` is an existing scene/beat,
   text required, salience in 0..1, duplicate (character, at) refused.
2. **Derived memories (computed, not stored):** for the memory stream of a character at
   scene S, every beat of an **earlier** scene whose `characters` cast includes the
   character yields a derived memory `{At: beat id, Scene, Text: beat summary (or the
   first non-empty block text, truncated to 80 runes), Salience 0.5, Derived: true}`.
   An authored entry at the same beat replaces the derived one. Memories formed in the
   current scene or later are not included (writer-facing "before this scene").
3. **POV memory stream (`POVContext.Memories`):** `BuildPOVContext` / `vivat story pov`
   now returns the character's memories into the scene: authored + derived entries,
   chronological; when more than 24 entries exist the most salient (then most recent)
   24 are kept and re-sorted chronologically. Each entry carries at/scene/text/feeling/
   salience/distortion/event/via/derived.
4. **Checks:**
   - `memory_without_witness` (warning): an authored memory anchored at a scene whose
     cast does not include the character, with no `via` (set `via` if they were told,
     or add them to the cast);
   - `memory_conflict` (warning): two characters' authored memories of the same kernel
     `event` differ in text — intentional for unreliable narration, flagged so it is a
     choice; identical texts are not flagged.
   `CheckReport.memory` reports the authored memory count; `Counts.memory` too.
5. **Surfaces:** CLI `story pov` text prints the memories section (`memories (n): …`
   with derived/via/event/distortion tags); `story check --json` includes `memory`;
   MCP `vivat_story` apply accepts the ops and `pov` returns the stream; WebUI POV
   panel shows `情景记忆` (feeling, distortion as 记成了, via, derived); toolbox/skill
   docs updated.
6. **Not in this rung:** forgetting/decay simulation over time, memory-triggered
   callbacks (cue → flashback suggestions), memory-based leak scan integration,
   relationship memory (first meeting/debts/promises) as a separate ledger.

## Verification

- `internal/story/memory_test.go`: ops lifecycle (add/duplicate refusal/update incl.
  clearing distortion and salience bounds/remove), structural validation table
  (unknown character, bad at, empty text, salience, duplicate pair), XML round trip
  with escaping and deterministic reprint; POV memory stream (derived memories for a
  character present in sc1, authored entry replacing the derived one, told-by memory
  at an earlier scene, chronological order, current scene excluded); stream cap 24
  keeps the high-salience authored memory; block-text fallback when a beat has no
  summary; checks `memory_without_witness` (and silenced by `via`) and
  `memory_conflict` (different texts flagged, identical not) + `report.Memory` count.
- `internal/cli/story_test.go` (`TestStoryMemoryCLI`): apply memory ops → `story pov
  --json` context.memories (fields), text output `memories (1): … remembers it as: …`,
  `story check --json` includes `"memory": 1`.
- `web` typecheck/build; `go test ./...`.
