# 0017 — Story knowledge ledger and POV context

Status: **implemented (2026-12-25)** in `internal/story` + `vivat story pov` + `story check`
knowledge rules. This is the L2 rung of 0016 (world/knowledge sidecar) and the answer to
the original writing problem: an omniscient agent must not leak knowledge across
characters' viewpoints — characters have separate, partial, possibly wrong world lines.

## Context

- Every character knows a different subset of the truth. A fact only enters someone's
  knowledge through an event (witnessed, told, read, inferred) and never earlier.
- Structural plot checks (0016) cannot see this: a line can be well-formed and still
  say something its speaker cannot know yet.
- The ledger is stored in the script document itself (same file, same revision CAS) as
  optional sections; it is designed to be lifted later into a shared IP kernel
  (`ip-source@1`) when multiple adaptations anchor to one canon.

## Decision

1. **Optional ledger sections in `script-source@1`:**
   - `characters`: `{id, name, goal, voice, notes}` — the character sheet keyed by the
     id used by scene cast lists, `pov` and dialogue speakers.
   - `facts`: `{id, text, public?}` — truth facts. `public: true` = known to everyone
     from the start; other facts need knowledge entries.
   - `knowledge`: `{character, fact, at?, via?, belief?}` — `at` is a scene or beat id
     (empty = known before scene 1); `via` is freeform convention
     (`witnessed` | `toldBy:<character>` | `inferred` | `read`); `belief` overrides
     the truth for that character (wrong beliefs are allowed).
   - `block.mentions`: fact ids the text touches; `block.reveals`: facts disclosed on
     the page in that block. Both are metadata and never exported into the surface forms.
2. **Knowledge semantics (scene granularity):** a character knows a fact at scene S iff
   the fact is public, or a knowledge entry for (character, fact) has `at` empty or in
   a scene at index ≤ S (a beat id resolves to its containing scene). When several
   entries grant the same fact, the earliest one wins and its `via` / `belief` /
   `learnedAt` are reported.
3. **Ops:** `add_character` / `update_character` / `remove_character`,
   `add_fact` / `update_fact` / `remove_fact`, `add_knowledge` / `update_knowledge` /
   `remove_knowledge` (pair key = character + fact); `mentions` / `reveals` on
   `add_block` / `update_block`. Removal is refused while another element references
   the character, fact or knowledge. `Validate` enforces unique character/fact ids,
   knowledge references (fact exists, character exists when cast is declared, `at` is
   an existing scene or beat id, no duplicate character+fact), and
   `mentions`/`reveals` referencing existing facts.
4. **POV context packet:** `BuildPOVContext(doc, scene|beat id, character?)` returns the
   character sheet, the present cast, and only the facts the character knows at that
   scene (truth text + `belief` / `via` / `learnedAt`, public flag). Unknown facts
   never appear in the packet. CLI: `vivat story pov <dir|script.xml> --scene <id>
   [--character <id>] [--json]`; the default character is the scene's `pov`.
5. **Check rules added:**
   - `knowledge_leak` (error): a block's `mentions` includes a fact its knower does not
     know at that scene. The knower is the speaker for a `dialogue` block and the scene
     `pov` for narration/action/shot/prose blocks; scenes without either are skipped.
   - `reveal_not_recorded` (warning): a block `reveals` a fact while a present cast
     member has no knowledge entry at or before that scene.
   - `fact_unestablished` (warning): a non-public fact nobody knows.
   - `cast_unknown` (warning): when `characters` is declared, a scene `pov`, cast
     member or dialogue speaker is not declared there.
6. **Not in this rung:** per-beat (intra-scene) knowledge precision; deriving ledger
   facts/knowledge from the IP kernel (canon/variant events); LLM-assisted leak check
   on free prose (leaks are declared via `mentions`, not inferred from text); reader
   knowledge layer; automatic injection of the POV packet into generation prompts.

## Verification

- `internal/story/knowledge_test.go`: POV packet filtering (unknown fact text absent
  from the JSON), beat-id scene resolution, explicit character, missing pov/scene
  errors; knowledge timing (learned in a later scene does not help an earlier leak;
  scene-granularity inclusive), belief override + clearing; `knowledge_leak` for POV
  narration and for a dialogue speaker whose POV knows the fact; `reveal_not_recorded`
  recorded/cleared; `fact_unestablished`; `cast_unknown`; op validation and reference
  protected removal.
- `internal/cli/story_test.go` (`TestStoryKnowledgeCLI`): create → apply ledger ops →
  check (characters/facts counted, ok) → `story pov --scene sc2` has only the public
  fact and no secret text → leak mentions fail check (exit 1, `knowledge_leak`) →
  record Mo's knowledge at sc2 clears it → POV packet then includes the fact with
  `toldBy:lin`; unknown scene errors in JSON mode.
- `go test ./internal/story ./internal/cli`.
