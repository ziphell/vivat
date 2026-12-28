# 0026 — Bundled `story-writing` skill (POV → write → check → revise)

Status: **implemented (2026-12-25)** — `internal/skill/bundled/story-writing/SKILL.md`
(embedded, discovered by the skill catalog automatically) + a mention in the main
`SKILL.md` rule.

## Context

- The story tooling (0016–0025) is reachable from CLI, MCP and HTTP, but an agent asked
  to "write the next scene" has to discover the workflow by itself: load the POV packet
  first, never leak unknown facts, annotate `mentions`/`reveals`, use CAS batches, check,
  revise. A bundled skill encodes that loop as instructions the agent loads on demand.
- Bundled skills are plain `SKILL.md` files under `internal/skill/bundled/<name>/`
  (embedded via `go:embed`, listed by the catalog, surfaced in the generated main
  `SKILL.md` index) — no new mechanism is needed.

## Decision

1. **Add bundled skill `story-writing`** describing the authoring loop:
   read state (`show`) → **load the POV packet** (`vivat story pov --scene …`, only the
   facts that character knows at that scene; never bring in other characters' secrets or
   the omniscient truth) → write beats/blocks with `mentions`/`reveals` + knowledge
   entries → `vivat story check` (knowledge_leak / reveal_not_recorded / plot / device /
   kernel / replay findings) → optional `vivat story leakscan` → revise with small
   `expected_revision` CAS batches → re-check.
2. It also summarizes: building the cast/facts/scenes, flags + `simulate`, the device
   catalog + `instantiate`, exports (Fountain/Markdown views), `to-timeline` (shot.ref
   clips), and the IP kernel anchoring workflow.
3. **Main `SKILL.md`** adds one sentence pointing at the `story-writing` skill next to the
   story document rule.

## Verification

- `internal/skill/story_skill_test.go`: `Load(home, "story-writing")` succeeds with
  `Source=bundled` and a non-empty description; the body mentions the POV packet command,
  `knowledge_leak`, `expected_revision`, `reveal_not_recorded`, `story leakscan`,
  `vivat story devices`, `to-timeline`, `kernel`; `MarkdownFor(home)` indexes
  `` `story-writing` ``.
- `go test ./internal/skill`.
