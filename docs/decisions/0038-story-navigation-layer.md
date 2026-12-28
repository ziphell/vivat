# 0038 — Story navigation layer: outline / read / grep / refs (agent context management)

Status: **implemented (2026-12-26)** — a structured-retrieval layer over story documents:
the document is read like a large code repository (index first, then targeted reads),
not dumped whole into an agent's context.

Amended by 0040 (2026-12-26): `story show` returns a summary by default (`--full`
prints the document); `grep` gained `--what <kind>`; `refs` sorts anchored ledger
entries by discourse order; the POV secrets list is capped at 30 most relevant
(`--all-secrets`, `secretsTotal`); `check` omits `runtime.scenes` unless
`--runtime-scenes` / HTTP `runtime_scenes=1`; `apply` returns `changed` + a
line-level diff. Amended by 0042: HTTP `/api/story/shots*` and the shots ledger

## Context

- Returning the whole document (`story show --json` / `/api/story/doc`) is not merely a
  performance problem: for an agent it is a **context management** problem. A 5000-scene
  script is ~19 MB of JSON; an agent that pulls it once spends its context on trivia and
  loses the plot it was asked to write.
- A story document already has what a code index needs: globally unique stable ids
  (scene / beat / block), named entities (characters, facts, flags, arcs), anchor
  references (knowledge, memories, states, relations anchored at beats/scenes) and a
  reference graph (mentions / reveals, dialogue speakers, cast, payoff links, arc turns,
  flag when/sets/clears). What was missing was the navigation surface — the equivalents of
  a code map, go-to-definition, grep and find-references.

## Decision

1. **Index: `outline`** (`BuildOutline`, `internal/story/navigate.go`).
   `OutlineResult{name, revision, counts, targetSeconds, characters[id,name], from,
   returned, totalScenes, truncated, nextFrom, scenes[]}`. `Depth` `scene` (one line per
   scene: index, id, heading, POV, goal, valueShift, beat/block counts) or `beat` (adds
   `beatList[]{id, role, summary, blocks}`). `Scene` limits to one scene (a beat id resolves
   to its scene), `From` (1-based) + `Limit` (default 200) page through large documents;
   `Truncated` + `NextFrom` tell the caller how to fetch the next page.
2. **Go-to-definition: `read <id>`** (`Read`). Resolves scene → the full scene (beats and
   blocks); beat → the beat with its blocks, the containing scene card (`sceneCard`) and
   `prevBeat`/`nextBeat`; block → the block, its beat summary, the scene card and
   `prevBlock`/`nextBlock`; character / fact / flag / arc → their definition sheet.
3. **Text search: `grep <pattern>`** (`Grep`). Literal search (case-insensitive by
   default, `--case-sensitive` to opt out) over scene fields (location, storyTime, notes,
   goal, conflict, outcome, valueShift), beat summaries, block text and intent, and the
   entity sheets (character fields, fact text, flag desc, memory text/feeling/distortion,
   state goal/mask/tension, relation kind/stance, arc fields). `Scene` restricts to one
   scene's scene/beat/block text. `Limit` default 50 (max 500), `Total`/`Truncated`
   report the rest; every match carries its locator (`scene`/`beat`/`block`/`field`) and a
   snippet around the hit.
4. **Find-references: `refs <id>`** (`BuildRefs`). Per target kind: character → cast, pov,
   beatCast, dialogue blocks, knowledge, state, memory, relation, arc; fact → knowledge
   entries (who / when / via / belief), mentions and reveals blocks; flag → beats' when /
   sets / clears; beat → payoffBy (other beats paying it off), arcTurn, and anchors
   (knowledge / memory / state / relation at that beat); scene → anchors at that scene;
   block → its beat context; arc → itself. `Counts` by kind.
5. **Surfaces.**
   - CLI: `vivat story outline|read|grep|refs` (aliases `map`/`toc`, `cat`, `find`, `ref`),
     `--json` on each; usage text explains the "read like a code repository" model.
   - MCP `vivat_story` actions `outline` / `read` / `grep` / `refs` (args `id`, `pattern`,
     `depth`, `from`, `limit`, `case_sensitive`) with schema + description pointing agents
     at outline → read/grep/refs/pov for large documents instead of `show`.
   - HTTP `GET /api/story/outline|read|grep|refs`.
   - Skills: the main SKILL and the bundled `story-writing` skill gained a
     "Large documents — navigate, don't dump" rule (use `show` only for small documents).
6. **POV stays the writing context** (per scene × character, filtered facts/red lines/
   irony); the navigation layer is the reading/planning context around it.

## Verification

- `internal/story/navigate_test.go`: outline (window/from/limit/truncated/nextFrom, depth
  beat, scene filter by beat id, bad depth/unknown scene), read (scene/beat/block/character/
  fact/flag/arc, context fields, prev/next, unknown id), grep (field kinds, scene filter,
  limit/truncated, snippet, case sensitivity, empty pattern), refs (fact/character/flag/
  beat/scene counts and kinds, unknown id).
- `internal/cli/story_nav_test.go` `TestStoryNavCLI`; `internal/mcp/story_test.go`
  `TestStoryNavTool`.
- Measured on the 5000-scene fixture: `outline --depth scene` returns the 200-scene window
  (a few hundred KB at most) instead of the 18.9 MB document; `outline --depth beat --scene
  <id>` is one scene; `read` returns one entity.

## Not in this rung

No cross-document/RAG index (one document at a time; series carry remains the cross-episode
mechanism); no semantic/embedding search (literal grep only); WebUI still fetches the full
document JSON (virtualized tree in 0037); `show --json` is unchanged for compatibility.
