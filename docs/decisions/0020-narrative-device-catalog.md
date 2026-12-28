# 0020 — Narrative device catalog and instantiation

Status: **implemented (2026-12-25)** in `internal/story/devices.go` +
`internal/story/data/devices.json` + CLI `vivat story devices|device|instantiate`
+ device checks in `story check`.

## Context

- TLML has a motion-component catalog because its renderer has a fixed primitive set;
  story structure has the same ceiling problem at the beat level: without a vocabulary
  an agent re-invents foreshadowing/reveals/quest chains in slightly different shapes
  every time and nothing can be checked.
- The story-side counterpart is a **data-driven narrative device catalog**: declarative,
  versioned, with params, beat templates and usage guidance — not prose templates
  (the writer's words stay free). A device instantiates as ordinary `add_beat` ops
  through the same ops/CAS path.
- `quest-chain` is a composite/macro device that spans several beats (opening →
  progression → settlement). A full state-machine replay (world flags, prerequisites)
  is out of scope for this rung; the checks here are structural (stages exist, a
  settlement exists).

## Decision

1. **Catalog** (`internal/story/data/devices.json`, embedded): entries have `id`
   (`builtin/<name>`), `version`, `category` (`structure|reveal|pacing|time|macro`),
   `label`, `when`, `guidance`, typed `params` (`string|number|enum`, default, optional
   `min`/`max`) and `beats` (`DeviceBeat`: key, role, device flag, summary with
   `{param}` placeholders, tags, `payoffKey`). Built-ins: `foreshadow`, `reveal`,
   `reversal`, `cliffhanger`, `hook`, `cold-open`, `red-herring`, `montage`,
   `quest-chain`. Lookup accepts bare names (`foreshadow`) or full ids
   (`builtin/foreshadow`).
2. **Instantiation** `DeviceOps(doc, sceneID, deviceID, params)`: validates the scene,
   device and params (unknown params rejected, numeric bounds, enum options), generates
   beat ids `<short>-<n>` skipping used ids, substitutes `{param}` placeholders, and
   returns `add_beat` ops (payoff links resolved to the generated ids). The caller applies
   them through `story.Apply` — atomic batch, validation, revision CAS unchanged.
   `quest-chain` is generated dynamically: `stages` 2–6 (default 3) → setup
   “接取任务：{subject}” → develop stages → payoff “任务结算（n/N）：{subject}（完成/失败）”,
   all stamped `device: builtin/quest-chain`, tag `quest`.
3. **CLI:** `vivat story devices [--category c] [--json]`,
   `vivat story device <id> [--json]`, `vivat story instantiate <dir|script.xml>
   --scene <id> --device <id> [--param k=v]... [--expected-revision N] [--dry-run]
   [--json]` (JSON formats `vivat.cli-story-devices/device/instantiate@1`).
4. **Check rules added:** `beat_unknown_device` (warning: `beat.device` not in the
   catalog); `device_reveal_unrecorded` (warning: reveal device beat has no block with
   `reveals` facts recorded); per scene quest-chain: `quest_chain_incomplete` (only one
   quest-chain beat) and `quest_chain_unresolved` (≥2 beats but no payoff/turn/resolve
   settlement). The foreshadow/payoff rule now matches both `foreshadow` and
   `builtin/foreshadow`.
5. **Not in this rung:** external/plugin device packs, authoring custom devices, a
   full replay simulation with world flags/preconditions, prose/style templating.

## Verification

- `internal/story/devices_test.go`: catalog invariants (ids, versions, categories,
  guidance, unique params/beat keys, known roles, payoff keys), bare-name resolution;
  foreshadow instantiation (generated ids `foreshadow-1/2`, payoff link, device stamp,
  summary substitution, clean check, second instantiation no id collision); unknown
  device/param/scene errors; quest-chain stages bound, 4-stage roles/ids/tags and clean
  check; device checks (unknown device warning, reveal without recorded reveals →
  cleared after adding a `reveals` block, quest incomplete/unresolved/settled).
- `internal/cli/story_test.go` (`TestStoryDevicesCLI`): devices list/category filter,
  device show, unknown device error, instantiate foreshadow + quest-chain via
  `--param` with revision CAS, clean check afterwards, unknown device / bad param errors.
- `go test ./...`.
