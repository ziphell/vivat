# 0033 — Story ledger semantics revision: per-beat knowledge, beat presence, arc core inheritance, scoped causes, move ops

Status: **implemented (2026-12-26)** — correctness pass over `internal/story` after a
model review (before any writing/pacing additions).

## Context

A review of script-source@1 found the world-model ledgers sound in intent but
inconsistent in mechanics:

- `knowledge` resolved at **scene** granularity (a beat anchor was folded to its scene,
  so a block at b1 could mention a fact the character only learns at b3 of the same
  scene) and the **earliest** entry won, while `state` / `relation` let the **latest**
  entry at or before the scene win. `(character, fact)` was a unique key, so a belief
  could never be revised or corrected later.
- Derived memories, `memory_without_witness` and arc-turn attribution used the
  **scene cast** ("in the scene" = present for every beat of it), and
  `state_without_cause` / `relation_without_cause` treated any turn-ish beat in the
  scene as a cause for everybody (`sceneCauses` was almost always true; arc turns
  credited reveals in the scene to any character).
- `Arc.Want/Need/Lie/Truth` duplicated `Character` core fields and were never read
  anywhere (dead data).
- Editing lacked reorder ops: changing scene/beat order meant remove+add, which loses
  or blocks ids that carry anchors (payoff, knowledge, state, arc turns, …).

## Decision

1. **Knowledge is resolved per beat, latest wins, beliefs can evolve.**
   A knowledge anchor is a discourse position: a beat anchor applies from that beat
   onward, a scene anchor from the start of the scene, empty `at` = before scene 1
   (inclusive). A character may hold several entries for the same fact at different
   anchors; the latest anchor at or before a position wins (ties: later entry).
   `Validate` refuses only a duplicate `(character, fact, at)`. Ops: `add_knowledge`
   (duplicate = same character/fact/at), `update_knowledge` / `remove_knowledge` keyed
   by character+fact+at — `at` is the entry's identity (a single entry for the pair may
   omit it; two or more require `at`); re-anchoring is remove + add in one batch.
   Resolution helpers: `knownFactsAtPosition(doc, character, [scene, beat])` (beat −1 =
   scene start), `knownFactsAt` (= by the end of the scene, the POV packet view),
   `knownFactSetAtPosition`. `check`'s `knowledge_leak` is per block (the block's beat
   position); `reveal_not_recorded` stays at scene end (a character may record the
   learning at a later beat of the scene). `leakscan` groups a knower's blocks into
   segments sharing the same known set, so a fact learned at a later beat stays secret
   for earlier blocks of the scene.
2. **Beat-level presence (`Beat.Characters`, optional).** XML `characters="a,b"` on
   `<beat>`, ops `add_beat`/`update_beat` accept `characters`, validated against
   declared characters. `beatHasCharacter(sc, beat, c)`: an explicit beat list decides;
   otherwise the character is present when they are the scene POV, speak in one of the
   beat's dialogue blocks, or (as a scene-cast member) witness a block of the beat that
   reveals a fact — scene cast alone is not beat presence. Derived memories
   (`memoryStreamAt`), `memory_without_witness` (for beat anchors) and arc-turn
   `reveal` / `flag` credit use beat presence.
3. **Arc core inherits from the character core.** `effectiveArcCore(doc, arc)` merges
   the arc's want/need/lie/truth over the character's core (empty arc fields inherit).
   An override that differs from a non-empty character-core field is a warning
   `arc_core_conflict` (keep the override explicit or align them). The POV packet
   carries the character's arcs with their effective core (`POVContext.Arcs`,
   `povArcs`); CLI `story pov` prints an `arcs (n):` section.
4. **Causes are scoped to the character.** `characterCause(doc, order, character, si,
   maxBeat)` replaces the scene-wide `sceneCauses`: a beat up to the anchor causes a
   change for the character when it has a flag change, or when the character is present
   in it and it is a turn-function beat or reveals a fact; plus a knowledge entry they
   gain, a memory of theirs, or a turn of their arc anchored in the scene at or before
   the anchor beat. `state_without_cause` / `relation_without_cause` (relation:
   `From`) use it. `arcTurnReasons` credits a beat's flag change or reveal only when the
   arc's character is present in the beat.
5. **Move ops.** `move_scene` (`scene`, `after` | `index`), `move_beat` (`beat`,
   optional `scene` target, `after` | `index`), `move_block` (`block`, optional `beat`
   target, `after` | `index`) reorder in place; ids and every anchor are untouched;
   a missing destination is an error (`after or index is required`).

## Verification

- `internal/story/story_semantics_test.go`: `TestKnowledgePerBeatResolution` (b1 leak,
  b3 clean, position view, POV learnedAt), `TestKnowledgeBeliefEvolution` (latest wins,
  update by anchor, check stays clean), `TestLeakScanSegmentsByBeat`,
  `TestBeatPresenceAndDerivedMemory` (+ beat.characters XML round trip and validation),
  `TestArcCoreInheritance` (effective core, arcs in POV, `arc_core_conflict`),
  `TestCharacterScopedCauses`, `TestArcTurnRevealRequiresPresence`, `TestMoveOps`.
- Updated: `knowledge_test.go` (re-anchor via remove+add, duplicate key includes `at`),
  `memory_test.go` (explicit beat cast fixtures, POV on the long-scene fixture).
- `go test ./...` green; `go vet ./...` clean.

## Not in this rung

WebUI forms for beat `characters` / move buttons (model-level only; the story page
ignores the new `arcs` field of the POV packet for now). The writing layer — scene goal /
conflict / outcome, audience knowledge & dramatic irony, page/runtime pacing, series
level — remains open (P1/P2 from the review).
