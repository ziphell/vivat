# 0031 — Character core, dynamic state and growth arcs (`state` / `arc`)

Status: **implemented (2026-12-26)** in `internal/story` (`document.go`, `arc.go`,
`state_ops.go`, `knowledge_ops.go`, `xml.go`, `check.go`) + CLI `story pov` /
`story check` + WebUI POV panel + MCP `vivat_story` (apply/pov).

## Context

- The static `character` sheet (`goal`/`voice`/`notes`) and the memory ledger (0030)
  still describe a flat person: goals do not change, and there is no place to say what
  a character wants vs needs, what lie they believe, or where the arc turns.
- Design goals from the discussion: a character is a **constant core + changing state
  + explicit arc**; contradictions are written as free text (`tension`), not rated
  traits; state changes must have a cause; authoring stays optional (minor characters
  can keep using just a sheet).

## Decision

1. **Character core constants** on `Character`: `Want` (the goal that drives them),
   `Need` (what they resist needing), `Lie` (the false belief), `Truth` (what they must
   accept), `Wound` (what caused the lie). All optional strings; ops `add_character` /
   `update_character` accept them; XML attributes on `<character … want need lie truth
   wound/>`.
2. **Dynamic state ledger `State`:** `{Character, At (scene or beat id), Goal?, Mask?,
   Tension?}`; ops `add_state` (refuses when all three fields are empty) /
   `update_state` / `remove_state` keyed by (character, at); `Validate`: character and
   anchor exist, no duplicate (character, at). XML `<state character="lin" at="sc1"
   goal="…" mask="…" tension="…"/>`.
   Effective state at scene S (`currentStateAt`) = the entry anchored at or before S
   with the greatest discourse position (scene anchor ranks before a beat anchor in the
   same scene; later beats/scenes win).
3. **Growth arc `Arc`:** `{ID, Character, From, To, Want?, Need?, Lie?, Truth?,
   Turns []beat id}`; ops `add_arc` (auto id `arc1`…), `update_arc` (key `arc`),
   `remove_arc`; `Validate`: unique id, character exists (when cast declared),
   from/to required, every turn beat id must exist. XML `<arc id="lin-growth"
   character="lin" from="谁也不信" to="愿意托付" want="…" need="…" lie="…" truth="…"
   turns="b1,b3"/>`.
4. **POV packet (`story pov`):** now also carries the character core
   (`want/need/lie/truth/wound`) and `state` = the effective dynamic state at the scene
   (nil when none). CLI text prints `want/need/lie/truth/wound` lines and
   `state @<anchor>: goal=… · mask=… · tension=…`; WebUI POV panel shows the core line
   and 当前状态（目标/面具/矛盾）.
5. **Checks:**
   - `arc_turn_missing` (warning): an arc declares no turning beats;
   - `state_without_cause` (warning): a state change (a second or later state entry
     for that character) is anchored in a scene that has no cause — no
     turn/reveal/payoff/resolve/cliffhanger beat, no flag `sets`/`clears`, no knowledge
     anchored there, no authored memory there and no arc turn beat there. The first
     state entry for a character is the opening stance and needs no cause.
   `CheckReport.states` / `arcs` (and `Counts.states` / `arcs`) count the ledgers.
6. **Surfaces:** MCP `vivat_story` apply accepts the new ops and `pov` returns the new
   fields; toolbox description, main SKILL and the bundled `story-writing` skill
   mention core/state/arc.
7. **Not in this rung:** numeric relationships, simulation of arc progression
   (`simulate` doesn't replay states yet), LLM persona-consistency scanning, WebUI
   editing forms for states/arcs (display only in the POV panel).

## Verification

- `internal/story/arc_test.go`: character core add/update/clear word; state/arc ops
  (duplicate refusal, empty state, duplicate arc id, unknown character, unknown turn
  beat, bad anchor, update, remove); currentStateAt ordering (scene anchor vs beat
  anchor, earlier/later scenes, no state → nil); POV core + state fields;
  `arc_turn_missing` (and silence with turns), `state_without_cause` (opening state
  not flagged; later change flagged; flag change in the scene clears it),
  report counts; XML round trip of character core attrs, `<state>` and `<arc>`
  (escaping, deterministic reprint).
- `internal/cli/story_test.go` (`TestStoryStateArcCLI`): apply character core/state/arc
  → `story pov --scene sc2 --json` returns want/need and state at `b2`; text output
  shows `want:` / `state @b2:`; `story check --json` has `states: 2`, `arcs: 1`, `ok`.
- WebUI typecheck/build; `go test ./...`.
