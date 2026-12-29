---
name: story-writing
description: How to write and revise story/script documents (script.xml) with vivat story / vivat_story — load the POV packet first (scene card, knows/learns/secrets, audience/irony), write only what the POV character knows, annotate facts, then check and fix.
---

# Story writing (POV → write → check → revise)

The story document is an **XML source** (`<dir>/script.xml`, `script-source@1`; the shared IP
canon is `<dir>/ip.xml`, `ip-source@1`). One episode per directory: scenes → beats → blocks
(`prose`, `action`, `dialogue`, `shot`, `transition`, `note`). All edits go through atomic
**ops batches with a `revision` CAS** — read first, pass `expected_revision`, never overwrite
blindly. Every unit has a stable id.

CLI: `vivat story …` · MCP: `vivat_story` (same actions) · HTTP: `/api/story/*`.

## Op and field reference

Every atomic op, field name, type, required flag and enum is machine-readable — do not
guess or grep the binary: `vivat story schema --json` (script.xml; add
`--set shots|kernel|series|all` for the other documents), one op with every field on
its own line via `vivat story schema --op <name>`, and the same op list beside the
flags via `vivat story apply --help [--json]` (also `shots|kernel|series apply
--help`). An unknown op error names the closest valid op and lists every valid op.

## The loop

1. **Read state.** `vivat story show <dir> --json` (or MCP `vivat_story action=show`) → note
   `revision`, counts, and the outline scene window; `--full` (MCP `full: true`) prints the whole
   document when you really need it (small scripts only — megabytes on a big one).
   - **Large documents — navigate, don't dump.** Read a story like a large code repository:
     `vivat story outline <dir> --depth beat [--from N --limit N] [--seconds]` is the index
     (counts, cast, a window of scenes with goal/conflict/outcome, their beat list, optional
     estimated seconds; `nextFrom` pages on);
     `vivat story read <dir> <id>` opens one scene / beat / block / character / fact / flag / arc
     with its containing scene card (prev/next block or beat ids included);
     `vivat story grep <dir> <pattern> [--scene id] [--what block|fact|...]` searches scene
     fields, beat summaries, block text/intent and entity sheets (literal, case-insensitive by
     default, `--limit`);
     `vivat story refs <dir> <id>` lists where an id is used (cast, POV, dialogue, knowledge,
     mentions, reveals, state, relation, memory, arc turns, payoff, flag when/sets/clears;
     anchored entries in discourse order).
     Same actions in MCP `vivat_story` (`outline` / `read` / `grep` / `refs`) and HTTP
     `/api/story/outline|read|grep|refs`. For a multi-episode project,
     `vivat story series outline <dir>` gives one line per episode (counts, seconds) and
     `vivat story series grep <dir> <pattern>` searches every episode.
   - **Context budgets.** The POV packet caps `secrets` (red lines) at the 30 most relevant — facts
     referred to in this scene first, then facts another present character knows — with
     `secretsTotal`; `--all-secrets` (MCP `all_secrets`) lists them all when you need it.
     `story check` reports the runtime summary only; add `--runtime-scenes` (MCP `runtime_scenes`)
     for the per-scene breakdown, or use `outline --seconds`. `story apply` returns `changed` and
     a line-level `diff` of `script.xml` (dry-run included) — check it like a code commit.
   - **Scene card.** Every scene carries its dramatic spine — `goal` (what the POV wants here),
     `conflict` (what blocks it), `outcome` (what the scene turns to), optional `valueShift`
     (the value at stake flipping, e.g. `"安全 → 危险"`). `check` warns `scene_spine_missing`
     until a scene has goal, conflict and outcome — write them **before** the blocks:
     `{"op":"update_scene","scene":"sc2","goal":"林逼问真相","conflict":"莫撒谎","outcome":"林决定跟踪","valueShift":"怀疑 → 确认"}`.
   - **Episode pacing (optional).** For a short-drama / fixed-length episode set the budget once:
     `{"op":"set_meta","targetSeconds":90}` (and per scene `{"op":"update_scene","scene":"sc3","targetSeconds":20}`
     when a scene has a slot). `check` then reports the estimated runtime and enforces the
     pacing rules (see step 4). Defaults are `dialogueCps` 4 (chars/second), `actionCps` 8,
     `sceneBaseSeconds` 0, `shotSeconds` 2 — tuned for short-drama dialogue with pauses; if
     your lines land slow or the first draft keeps going 30%+ over, lower `dialogueCps` further
     with `set_meta` (e.g. 3–3.5) or add `sceneBaseSeconds` for staging time. The estimate
     counts written words only, so a read-through usually runs a little longer — not shorter.
   - **Large ops batches:** write the ops to a JSON file and pass `--ops @file.json` — inline
     JSON beyond ~30 KB exceeds the Windows command-line limit.
2. **Load the POV packet before writing a scene.**
   `vivat story pov <dir> --scene <scene-id> --json` (MCP `action=pov`) is the scene briefing:
   - `sceneCard` — heading, notes, goal / conflict / outcome / valueShift and the beats of this
     scene: write the blocks **to serve this card** (beats get roles: `setup`, `develop`,
     `obstacle`, `complication`, `decision`, `turn`, `reversal`, `reveal`, `payoff`, `hook`,
     `cliffhanger`, `resolve`).
   - `cast` — the other characters present, with name and voice (the full `present` id list too).
   - `knows` — **only the facts this character knows by the end of the scene** (`learnedAt` /
     `via` / `belief`); `learns` — what they learn *in this scene* (the beat named by
     `learnedAt`), so you can stage the discovery; `secrets` — **red lines**: facts they must
     not know yet. Never let them mention, imply or act on a secret, and do not bring in
     facts from the world bible, other characters' secrets, or your own omniscient knowledge:
     if a fact is not in `knows` by the point it is mentioned, it is a leak.
   - `audience` — what the audience has already been told (public facts + `reveals` on the page
     in earlier scenes); `irony` — the subset this character does not know yet: **dramatic
     irony** — use it for suspense (the audience sees the trap closing, the character does not).
   - `state` (goal / mask / tension), `arcs` (effective core, turns), `relations`, and
     `memories` (authored + derived from beats where they were present).
3. **Write blocks into the scene's beats.** Add a `beat` and blocks under it, e.g.:
   ```bash
   vivat story apply ep01 --expected-revision 3 --ops '[
     {"op":"add_beat","scene":"sc1","id":"b2","role":"obstacle","summary":"林试探莫"},
     {"op":"add_block","beat":"b2","id":"l1","kind":"dialogue","character":"lin","intent":"逼他承认信在手上","text":"雨停之前，你去了哪里？"},
     {"op":"add_block","beat":"b2","id":"a1","kind":"action","text":"林把纸条按在桌上。","mentions":["fact:betray"]}
   ]'
   ```
   - A scene that turns uses `turn` / `reversal` / `reveal` / `payoff`; a scene that needs a
     push gives the beat a `decision` or `obstacle` role — the role is what `check` grades the
     scene's function on (`scene_no_turn`).
   - **Foreshadow → payoff direction:** the `payoff` field lives on the **setup/foreshadow beat**
     and points forward to the **payoff beat**: `{"op":"add_beat","scene":"sc1","id":"b1","role":"setup","summary":"埋下密信","device":"foreshadow","payoff":"b2"}`,
     then `{"op":"add_beat","scene":"sc1","id":"b2","role":"payoff","summary":"回收密信"}`.
     Do not put `payoff` on the payoff beat pointing back at the setup — that is
     `payoff_before_setup` (a beat must point to a later beat, never itself or an earlier one).
   - `dialogue` needs `character` (must be in the scene cast) and accepts `intent` — what the
     speaker is after with the line (the subtext, never spoken; metadata only, not exported);
     narration/action/shot blocks are filtered through the scene `pov`.
   - Annotate the facts the text touches with `mentions: ["fact:id"]` and the facts disclosed
     on the page with `reveals: ["fact:id"]` — the deterministic leak check needs them, and
     `reveals` is what tells the audience.
   - Record what a character learns: `{"op":"add_knowledge","character":"lin","fact":"fact:betray","at":"b3","via":"witnessed"}` (fields: `at` scene or beat id, `via`, optional wrong `belief`). Knowledge is resolved **per beat**: anchored at a beat it is known from that beat on, anchored at a scene from the start of the scene; a later beat's fact is not yet known in an earlier beat of the same scene. A character may hold several entries for one fact at different anchors — the latest anchor at or before a point wins, so a wrong belief can be corrected later (e.g. `at:"sc1" belief:"…"` then `at:"b6"` with a cleared belief). `update_knowledge` / `remove_knowledge` are keyed by character+fact+at (omit `at` only when the pair has a single entry); to re-anchor, remove + add in one batch. `public: true` facts are known to everyone from the start.
   - Beat cast: `add_beat` / `update_beat` accept `"characters":["lin","mo"]` — who is present in that beat. Without it, presence at a beat is derived from dialogue speakers, the scene POV and witnesses of revealed facts; the scene cast alone does not make a character present in every beat (derived memories, reveal credit and `memory_without_witness` follow beat presence).
   - Record subjective/distorted memories when they matter: `{"op":"add_memory","character":"lin","at":"b1","text":"林记得门缝滑进的纸条","feeling":"警觉","salience":0.9,"distortion":"他以为是风"}` (ops `add/update/remove_memory`; `via: "toldBy:mo"` for something they were told; derived memories from presence are automatic).
4. **Check.** `vivat story check <dir> --json` → fix every error before moving on, and clear the
   writing warnings too:
   - `knowledge_leak` — a block mentions a fact its knower (dialogue speaker, else scene POV)
     does not know yet (at that beat); `speaker_not_present` / `pov_not_present` — not in the
     scene cast.
   - `reveal_not_recorded` — a `reveals` fact a present character has no knowledge entry for.
   - `scene_spine_missing` — a scene without goal / conflict / outcome: fill its scene card.
   - `story_empty` (error: the document has no scenes at all — an empty script never passes
     check; add a scene with `add_scene` first), `kernel_empty` (error: no canon characters /
     facts / events), `series_empty` (error: no episodes), `scene_no_turn`, `scene_empty`,
     `heading_missing`, `foreshadow_unpaid` / `payoff_missing` /
     `payoff_before_setup`, storyboard `shot_coverage`; device rules (`beat_unknown_device`,
     `device_reveal_unrecorded`, quest chain); kernel anchoring (`kernel_uncovered`,
     `kernel_unknown_event`, …) and the flag replay (`precondition_unmet`,
     `quest_chain_deadlock`, `flag_never_set` — also visible with `vivat story simulate`).
   - **Pacing** (the report carries the summary `runtime: {totalSeconds, pages, targetSeconds}`;
     the per-scene list `runtime.scenes` only with `--runtime-scenes` — or use `outline --seconds`):
     with a document `targetSeconds` — `episode_runtime` (estimate more than 15% off the
     target: cut or add beats/blocks rather than fudging the number), `opening_hook_missing`
     (first scene needs a hook / cliffhanger beat or a hook / cold-open device),
     `ending_hook_missing` (last scene needs one); with a scene `targetSeconds` —
     `scene_over_target` (scene more than 25% over: trim or move beats).
   - Character ledgers: `state_without_cause` / `relation_without_cause` (the change has no
     cause of their own in the scene), `arc_turn_idle` (a declared arc turn changes nothing),
     `arc_turn_missing`, `arc_core_conflict`, `memory_without_witness`, `memory_conflict`.
   - Optional deeper scans (run separately from the deterministic `check`; temperature 0 by default; cached per content + parameters — `--refresh` rescans):
     - `vivat story leakscan <dir> --json` — LLM text-level leak scan, issue `knowledge_leak_llm`, default `--min-confidence 0.75` (lower to ~0.6 for inferential warnings); catches implied leaks where no `mentions` was declared.
     - `vivat story personascan <dir> --json` — character consistency scan, issue `persona_drift`; skips one-field NPCs (needs at least two core constants or a state).
     - `vivat story plausibilityscan <dir> --json` — real-world plausibility scan, issue `plausibility_llm`, default `--min-confidence 0.7`: per scene it checks **physics/technical function** (a SIM card cannot store recorded audio, incompatible batteries, a device doing what it cannot), **anachronism** against the story's established period/place (scene headings, `storyTime`, `expression`, facts), and **internal logic/continuity** contradictions. It checks against real-world physics and the period/place the story establishes; deliberate speculative/fantasy premises, metaphors and taste calls are left to the author; `--scene <id>` narrows to one scene (a beat id works too). Use it before finalizing a prop or a historical setting — treat findings as questions for a human/creative decision.
5. **Revise with small CAS batches**: `{op:"update_block", block:"l1", text:"…"}`,
   `{op:"update_beat", …}`, `{op:"remove_block", block:"…"}` … then check again. Use
   `--dry-run` to preview a batch; on a revision conflict re-read state and retry.
   To reorder without losing ids or anchors use `{op:"move_scene", scene:"sc3", after:"sc1"}`
   (or `index`), `{op:"move_beat", beat:"b4", after:"b2"}` (add `"scene":"sc2"` to move it to
   another scene), `{op:"move_block", block:"a1", beat:"b2", index:0}`.

## Craft notes

Structural green (`errors=0, warnings=0`) is the floor; the notes below speak to the work
above it. They are written mainly for grounded, character-driven narrative. Every piece has
its own contract — realism, fable/allegory/parable, genre/procedural, absurdist/satire,
magical realism, formal experiment. Read these notes through that contract and explore them
as questions with the author; the author's chosen form sets the direction.

- **Expression is a common entry point.** `表达 → 形式 → 材料` suits expression-led work: one
  sentence the author must say, recorded before the form is fixed. When the author offers one,
  put it in script meta: `vivat story create <dir> --expression "删除一个东西，和失去一个人不是一回事。"`
  or `{"op":"set_meta","expression":"…"}`. A story can equally start from a form, a genre
  frame, a commission, a piece of news, a person, a scene or an image. `expression` is
  optional.
- **The human often owns expression; you often own form.** Asking the user what they cannot
  stop thinking about / what irritates them usually yields more than inventing a theme and
  filling a template. If they ask you to draft end-to-end, do it and name the choices. When
  the user pushes back ("why a convenience store?", "this name sounds AI", "a SIM card can't
  store audio"), let their reaction steer the next pass of the form.
- **Scene clichés are pre-compiled emotion packs.** In grounded work, for loneliness/redemption
  AI reaches for convenience stores, 2 a.m., warm milk, oden. Ask what space *this* story's
  characters would actually occupy (their job, their commute, their debts) before choosing the
  obvious one. Genre and trope-based work often uses a familiar setting as convention or
  deliberate irony; match the setting to the work's contract.
- **Names: grounded texture or deliberate symbol.** In grounded/realist work a name carries
  family expectation, class and era (招娣 / 耀祖 / 建军 / 梓涵); low-frequency surname + poetic
  character combinations (宋晚 / 陆川 / 小陆) can sound like theme labels placed on top of a
  person. Fable, allegory, satire, stylized genre and expressionist work can use symbolic
  names on purpose; match the name style to the work's contract.
- **Props: real-world function comes first in realism.** Validate the object's real function
  before building a scene on it; avoid inventing a device or habit just because the plot needs
  a symbol (voice saved on a SIM card, two phones sharing a battery, a stuck play button that
  loops forever). Speculative, fantasy, absurdist, dream-logic and magical-realist premises
  can break physics on purpose: the work's contract, `expression` and scene notes tell you
  which rules apply. `vivat story plausibilityscan` offers optional findings to discuss.
- **Characters: independent want or deliberate function.** In character-driven work, ask:
  removing the theme, does the character still have a want? `want` / `need` / `lie` / `truth` /
  `wound` should hold up on their own, and a scene `goal` should grow from the character's
  want. Fable, allegory, morality plays and absurdist theatre often use types or functions by
  design; make want/need/lie/truth/wound meaningful for the form you are writing.
- **Form choice is a risk judgement.** Today's models have uneven access to lived texture:
  realism (loneliness, mother-daughter, working-class lives) carries a higher risk of feeling
  second-hand, while design-forward forms (fable, sci-fi, genre, structural experiments) often
  fit better. This capability observation shifts as models change. When the user wants
  realism, write it, keep the design modest, and say where lived detail needs the author's own
  material.
- **Start from anything.** A story can start from a person, a scene, an image, a piece of news,
  a relationship, a genre frame, a constraint, or a theme. Build the initial structure around
  what the user brings.

## Shot production (shots.xml)

Shot blocks can be produced between writing and editing. `shots.xml` sits beside `script.xml`
(create once: `vivat story shots create <dir>`); it stores decisions only:

- `vivat story shots show <dir> [--block s1] --json` → derived board: per shot block
  `unproduced | available | selected | approved`, requirement fingerprint, takes (succeeded
  generation jobs tagged `--meta shot=s1 --meta script=<abs script.xml> --meta requirement=<fp>`
  plus explicit ledger takes), staleness, inflight/failed.
- Generate a take: `vivat story shots show <dir> --block s1` prints the derived requirement
  (`text/framing/movement/durationSec`, scene cast, style prompt/refs, prompt override, target
  provider/model) and the exact `gen meta:` line — pass those `--meta` pairs to `vivat gen` /
  MCP `vivat_generate` (`meta`) so the job becomes a take of that shot.
- Decide: `vivat story shots apply <dir> --ops '[{"op":"add_shot","block":"s1","selected":"asset:…","approved":true}]'`
  (or `update_shot`; explicit uploads: `{"op":"add_take","block":"s1","asset":"asset:…"}`).
  Changing the script text/framing/duration, style or overrides changes the fingerprint; stale
  takes are flagged `shot_stale` — regenerate only those.
- One-shot produce: `vivat story shots produce <dir> s1 [--capability video|image] [--dry-run]`
  builds the generation from the derived requirement (prompt, refs, provider/model, duration)
  and tags the job — the finished job shows up as a take; `--dry-run` prints the plan.
- Ordinary generation still counts: if you generated with `vivat gen` / `vivat_generate`
  (any provider/model/params) without the shot meta, link it afterwards with
  `vivat story shots attach <dir> s1 --job job_…` (provenance from the job; the requirement
  at attach time is recorded so later script edits mark it stale) — or attach media without
  a job via `--asset asset:…`; `remove_take` detaches by asset or job; `add_take` creates the
  shot entry when missing. Passing the `gen meta:` line from `shots show --block` to
  `vivat gen --meta …` gives the same result at generation time.
- Gate: `vivat story shots check <dir> --require approved` fails while any shot block is not
  approved. `to-timeline --refs auto` picks the ledger's `selected` take first, then `shot.ref`,
  then a text card (per-cut choices stay in the timeline's own clip). The WebUI Story page has a
  Shots tab (board, takes, select/approve, produce).

## Building the world before the scene

- Characters (in grounded/realist work pick a name with family/class/era texture): `{"op":"add_character","id":"lin","name":"林","goal":"查清真相","voice":"冷硬","want":"查清家变真相","need":"学会信任别人","lie":"只能靠自己","truth":"有人值得托付","wound":"被父亲抛弃过"}` (core constants); dynamic state ledger `{"op":"add_state","character":"lin","at":"sc1","goal":"…","mask":"…","tension":"嘴硬心软"}`; growth arc `{"op":"add_arc","id":"lin-growth","character":"lin","from":"谁也不信","to":"愿意托付","turns":["b2","b5"]}` (an arc inherits the character core for any want/need/lie/truth left empty; an override that differs from a set core field is an `arc_core_conflict` warning) — pov returns core + the state effective at the scene + the character's arcs, and check warns `arc_turn_missing` / `arc_core_conflict` / `state_without_cause` (cause is scoped to the character's own beats, knowledge, memory and arc turns)
- Facts: `{"op":"add_fact","id":"fact:betray","text":"莫家已叛变"}` (add `"public":true` for common knowledge). `reveals` on blocks is how the audience learns a fact. Facts defined by the IP kernel are inherited (no local copy needed); a fact only declared in an earlier episode also resolves through the series carry.
- Scene: `{"op":"add_scene","id":"sc1","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT","pov":"lin","characters":["lin","mo"],"storyTime":"三年前","goal":"…","conflict":"…","outcome":"…","valueShift":"…"}`. Beats may list their own cast: `{"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"…","characters":["lin","mo"]}`.
- Symbolic time only (`storyTime`); real seconds appear only in `to-timeline` (and in the pacing estimate).
- Flags for world state: `{"op":"add_flag","id":"has_key","desc":"拿到钥匙"}` (ops `add_flag`/`update_flag`/`remove_flag`) and beat `when` / `sets` / `clears` — verify with `vivat story simulate <dir> --json`.

## Series (multi-episode continuity)

When a story is a series (short drama / multi-episode), the episodes live in a directory with a
`series.xml` manifest (`vivat story series create <dir> --name "…"`, then
`vivat story series apply <dir> --ops '[{"op":"add_episode","id":"ep01","path":"ep01"}]'`;
each episode is an ordinary `epNN/script.xml` directory). An episode listed in a `series.xml`
(beside it or in a parent directory) **inherits the ending ledgers of the earlier episodes**
when loaded: what characters know, their last state, relations, memory stream and what the
audience was told (matched by character / fact id; facts declared in earlier episodes resolve too).
So `vivat story pov` / `story check` on episode N already know what episodes 1..N-1 established;
kernel coverage is graded for the series as a whole (an event episode 2 adapts is not
`kernel_uncovered` in episode 1); the packet's `series` field names the prior episodes, and carried knowledge shows
`learnedAt ep01`. `vivat story series check <dir> --json` checks every episode in order with
that carry (`series_episode_missing` / `series_episode_invalid` for a broken manifest).

## Devices (structure vocabulary)

`vivat story devices` lists the catalog (`foreshadow`, `reveal`, `reversal`, `cliffhanger`, `hook`, `cold-open`, `red-herring`, `montage`, `quest-chain`); `vivat story instantiate <dir> --scene sc1 --device foreshadow --param subject=密信 --expected-revision N` expands a device into beats (payoff links wired). Use `vivat story device <id>` for guidance/params before instantiating. User packs live in `$VIVAT_HOME/devices/*.json` (`vivat story devices add <file.json>`).

## Views and downstream

- `vivat story export <dir> --form script --out ep01.fountain` — Fountain screenplay; `--form novel` / `storyboard` for prose/shot cards (views of the same units; never hand-edit the forms back).
- `vivat story to-timeline <dir> --out cut-ep01 [--refs auto|off]` → TLML animatic/timeline: a shot resolves to a real clip from the ledger's `selected` take first, then `shot.ref` (existing image/video asset or file), otherwise a shot text card; dialogue → captions; then `vivat timeline check|snapshot|export`.
- IP canon: `vivat story kernel create|show|apply|check <dir>` (`ip.xml`); anchor beats with `covers: ["e1"]` and the document `omits`/`adds` — `story check` then flags uncovered canon events and drift.

## Rules of thumb

- Never give a character knowledge they have not learned yet (deterministic check + optional LLM scan). The POV packet lists what they know (`knows` / `learns`); everything else is a red line (`secrets`) or audience-only (`irony`).
- Wrong beliefs are data too: write `belief` on the knowledge entry, not into the fact text.
- Every scene has a card: goal → conflict → outcome (and the value that flips). Write it first, write blocks to it, then check it.
- Keep `mentions`/`reveals` current when you change a line; they are what makes the checks exact and what tells the audience.
- Track relationships with `{"op":"add_relation","from":"lin","to":"mo","at":"sc2","kind":"盟友","stance":"戒备但开始依赖"}` (pov shows effective relations; `simulate` replays arc turns and flags `arc_turn_idle`; optional `vivat story personascan` asks a text model for `persona_drift`).
- Dialogue speakers must be in the scene's `characters` list; non-dialogue narration follows the scene `pov`.
- Read state → write small batch with `expected_revision` → check → fix; repeat until `check` is clean.
