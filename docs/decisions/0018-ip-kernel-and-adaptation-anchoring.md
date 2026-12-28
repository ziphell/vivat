# 0018 — IP kernel (ip-source@1) and adaptation anchoring

Status: **implemented (2026-12-25)** in `internal/story` (`kernel.go`, `kernel_ops.go`,
`kernel_check.go`) + CLI `vivat story kernel create|show|apply|check` + script-side
anchoring (`doc.ip/omits/adds`, `beat.covers`).

## Context

- Novels, scripts and game narratives of the same franchise share one IP core (world,
  cast, facts, events) but their text volume differs by an order of magnitude, so they
  cannot share one same-granularity document. The shared thing is the *canon event graph*;
  adaptations anchor to it by event id (many-to-many, with explicit omissions and
  adaptation-only additions).
- Distinct terms: the kernel has **events** (canon facts of what happens); an adaptation
  has **scenes / beats / blocks** that cover events. Beat ids and event ids live in
  different documents and are never shared ids.
- Game-style branching: canon events are the main line; `variant: true` events belong to
  alternate routes. A novelization picks a path; a game may realize all routes.

## Decision

1. **Kernel document `ip-source@1` (`ip.xml`, `internal/story/kernel.go`):**
   `{version, name, revision, characters, facts, events[]}`. `Event` =
   `{id, title, summary, storyTime, characters (participants), requires (prior event ids),
   variant}`. `storyTime` is symbolic, like the script side. Ops/CAS mirror the script
   document: `set_meta`, `add/update/remove_character|fact|event`, atomic batch,
   revision CAS, auto event ids (`e1`…), `after`/`index` placement. `Validate`: unique ids,
   `requires` must be existing events (not self), participants must be declared when the
   kernel declares characters. `CheckKernelFile` adds `event_untitled` warnings and
   `event_cycle` errors (requires cycle).
2. **Adaptation anchoring on `script-source@1`:**
   - document `ip`: kernel path relative to the script file; empty = sibling `ip.xml`
     when present;
   - document `omits`: kernel event ids deliberately left out by this adaptation;
   - document `adds`: adaptation-only additions (free labels — not canon);
   - `beat.covers`: kernel event ids the beat realizes. Mapping is many-to-many: several
     beats may cover one event (expansion) and one beat may cover several events (merge).
3. **`story check` with a kernel loaded** (no kernel → these checks are skipped):
   - `kernel_missing` / `kernel_invalid` (error): referenced kernel cannot be loaded;
   - `kernel_unknown_event` (error): `covers` / `omits` reference an event not in the kernel;
   - `kernel_uncovered` (warning): a non-variant event is neither covered by any beat nor
     omitted (variant events may stay uncovered);
   - `kernel_participant_missing` (warning): a covered event lists a participant that is
     not in the covering scene's cast (when the scene declares a cast);
   - `cast_unknown` (warning): when the script declares no `characters` of its own, the
     kernel cast is the declared cast and undeclared POV/cast/speakers are flagged;
   - `kernel_fact_unknown` (warning): a local fact id is not defined in the kernel;
   - `kernel_no_anchor` (warning): the kernel has events but nothing covers or omits any.
   `CheckReport.kernel` names the kernel file that was used.
4. **Not in this rung:** aligning text volume across adaptations (word count / page count
   / minutes are each reported in their own units); deriving the script knowledge ledger
   from kernel events/variants; per-route coverage of variant events; multiple kernels
   per document; game-branch documents.

## Verification

- `internal/story/kernel_test.go`: kernel lifecycle (ops, revision, auto ids, created ids,
  rejection of duplicate ids / unknown requires / referenced removals), `CheckKernel`
  (untitled warning, requires cycle error), adaptation anchoring on a temp directory with
  sibling `ip.xml` (uncovered + no-anchor warnings → clean after cover e1 + omit e2 →
  unknown covers/omits errors → participant-missing warning → kernel-cast `cast_unknown` +
  `kernel_fact_unknown` → explicit missing `ip` path error), resolve/save/load round trip.
- `internal/cli/story_test.go` (`TestStoryKernelCLI`): kernel create/apply/show/check,
  stale-revision conflict, script create/apply in the same directory, anchored check with
  `kernel: ip.xml`, unknown-event failure (exit 1).
- `go test ./internal/story ./internal/cli`.
