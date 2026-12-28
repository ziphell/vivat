# 0016 — Story documents rooted at the script: script-source@1

Status: **implemented (2026-12-25)** — v1 core in `internal/story` + CLI `vivat story`（命令面用 story，避免与 shell script 混淆）:
document model, ops/CAS, plot checks, Fountain/novel/storyboard exports.
World/knowledge sidecars, device catalog, shot→TLML projection are the following rungs.

## Context

- TLML is grounded in its renderer: tracks, clips, overlays, keyframes and effects map
  to what the Chromium compositor paints, and export is its oracle. Novel and
  screenplay have no pixel renderer, so their document model cannot be derived from
  "same shape as TLML".
- A story document is verified by three anchors instead:
  1. **page** — the readable screenplay page (Fountain / Final Draft conventions;
     one page ≈ one minute);
  2. **shootability** — breakdown and scheduling (INT/EXT · location · day/night,
     cast present, eighths of a page);
  3. **story logic** — world state + events + per-character belief: who knows what,
     when, and what they act on.
- The problems that motivated this:
  - an omniscient writing agent leaks knowledge across viewpoints; characters'
    "world lines" are not shared;
  - outline, script, prose and storyboard live as separate ad-hoc artifacts with no
    shared ids or traceability;
  - short drama / film production needs a chain from plot to shots to TLML that can
    be checked at every step.
- Prior art borrowed selectively: Fountain/FDX (page + scene elements), OTIO/EDL/AAF
  (TLML's layer), Ink / Yarn / articy:draft (conditions, flags, stable line ids),
  Inform 7 and quest condition/effect (world state as predicates), quality-based
  narrative / storylets, fair-play clue graphs and game narrative coverage tests.

## Decision

1. **The script/plot is the root document.** `script-source@1` (`script.xml`, one
   episode per file) holds `scenes → beats → blocks`, every unit carrying a globally
   unique stable id. Beats are the pivot unit: a scene groups beats, a shot splits
   beats, and outline / script / novel / storyboard are views over the same units.
2. **One model, three surface forms.** Block kinds: `prose` (novel),
   `action` / `dialogue` / `transition` (script), `shot` (storyboard, with
   framing / movement / duration estimate / asset ref), `note` shared. The
   document's `form` names the primary form written directly; the other forms are
   derived views. `Export(doc, form)` emits Fountain (script) or Markdown (novel,
   storyboard) deterministically. Story time is symbolic (`storyTime`, e.g.
   "三年前"), never seconds — seconds appear only when projecting to TLML.
3. **TLML's engineering shell is borrowed, not its schema:** atomic ops batch
   (`MaxOpsPerApply` 100), `Validate`, `revision` CAS (`--expected-revision`),
   `--dry-run`, notes and `createdIds`. The source of truth is canonical XML (`script.xml`); the
   text forms are exports. (JSON was the first encoding; see 0022.)
4. **Ops v1:** `set_meta`, `add/update/remove_scene`, `add/update/remove_beat`,
   `add/update/remove_block`; auto ids (`sc1`, `b1`, `l1`/`s1`/`a1`/`p1`/`t1`/`n1`);
   `after` / `index` placement; update ops treat explicit `""` / `[]` as clearing
   the field. Removing a beat still referenced as a payoff (or a scene holding one)
   is refused until the reference is cleared.
5. **Check v1 (plot rules, no render host):** structural validity; scene heading
   presence (error in script/storyboard forms, warning in novel form), missing
   intExt warning; POV must be in the cast and dialogue speakers must be in the
   cast (errors); empty scene / scene with no turn-function beat (`turn` /
   `reveal` / `payoff` / `hook` / `cliffhanger`); unknown beat role warning;
   `foreshadow` without `payoff` warning; `payoff` target missing or ordered before
   the setup (errors); storyboard form: beat without a shot, shot without a
   duration estimate (warnings); empty text blocks (warnings).
6. **Not in v1 (next rungs):** world/character/knowledge sidecar (truth vs belief
   ledger, POV context packet, leak check), narrative device catalog (data-driven
   manifests; quest-chain macro as a cross-document stateful composite with a
   dry-run simulation), `shot → TLML` projection, novel↔script adaptation with
   stale fingerprints, short-drama pacing spec (episode duration, opening hook,
   cliffhanger), MCP/WebUI surfaces. Non-goals: runtime branching (game engine),
   prose templating, a heavy narrative database/editor.

## Verification

- `internal/story/story_test.go`: ops lifecycle + CAS revision, auto ids and
  createdIds, invalid batches, check rules (POV/speaker, foreshadow/payoff
  ordering, scene function/roles, heading severity by form, storyboard coverage
  and duration), the three exports, save/load/resolve round trip.
- `internal/cli/story_test.go` (`TestStoryCLI`): `vivat story`
  create / apply (dry-run + revision conflict) / show / check / export end-to-end.
- `go test ./internal/story ./internal/cli`.
