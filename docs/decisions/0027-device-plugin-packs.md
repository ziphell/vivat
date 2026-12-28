# 0027 — Device plugin packs (`$VIVAT_HOME/devices/*.json`)

Status: **implemented (2026-12-25)** in `internal/story/device_packs.go` + device
catalog loading + CLI `vivat story devices add|remove|validate|dir|list --source`.

## Context

- 0020 shipped a data-driven builtin narrative-device catalog (foreshadow/reveal/…/
  quest-chain) embedded in the binary. Genre packs (悬疑/甜宠/逆袭 …) or studio-specific
  devices need to be added without rebuilding vivat.
- Motion plugins use `$VIVAT_HOME/motion/<namespace>/<name>/`; device packs follow the
  same idea in one JSON file per pack: `$VIVAT_HOME/devices/<pack>.json`.

## Decision

1. **Pack file format:** `{"name": "acme", "devices": [Device…]}` (same `Device`
   fields as the builtin catalog: id/version/category/label/when/guidance/params/beats).
   User device ids must be namespaced `<namespace>/<name>` (two lowercase segments,
   `builtin/` reserved). Loaded devices carry `source: "builtin" | "user"`.
2. **Validation (`ValidateDevicePack`, `CheckDevicePackFile`, report `{ok, path, name,
   devices, issues}`):** namespaced id (not builtin / no builtin collision / no
   duplicate within the pack), `version >= 1`, category in
   structure|reveal|pacing|time|macro, label required (guidance missing → warning),
   params: unique keys, type string|number|enum, enum needs options, default matches the
   type / enum options / min–max, beats: non-empty, unique keys, known roles, payoffKey
   must name an existing beat key.
3. **Install / remove:** `InstallDevicePack(src, name, force)` validates the file and
   copies it verbatim to `$VIVAT_HOME/devices/<name>.json` (name = `--name`, pack name
   or file base; existing file needs force); ids already claimed by *another* installed
   pack are rejected (`device_id_duplicate`). `RemoveDevicePack(name)` deletes by safe
   name. `InstalledDevicePacks()` lists files with per-pack validity.
4. **Catalog loading:** `Devices()` / `DeviceByID()` return the builtin devices followed
   by valid installed-pack devices (invalid packs and later packs with colliding ids
   are skipped — fresh read on every call, like plugin tools). Everything downstream
   picks them up automatically: `story instantiate` (`DeviceOps`, beat-id prefix =
   device short name), `check` (`beat_unknown_device` recognises pack ids), MCP
   `vivat_story action=devices|device|instantiate`.
5. **CLI:** `vivat story devices [--category c] [--source builtin|user] [--json]`,
   `devices add <file.json> [--name <pack>] [--force]`, `devices remove <pack>`,
   `devices validate <file.json>`, `devices dir [--json]` (prints the directory and
   installed packs).
6. **Not in this rung:** device pack code/behavior beyond `add_beat` templates (no
   custom checks/scripts), remote registry, pack signing.

## Verification

- `internal/story/device_packs_test.go`:
  - validate/install/instantiate a `acme/price-tag` pack (source user, params
    substitution `¥199`, beat ids `price-tag-1/2`, device stamp, clean check);
    re-install needs force; cross-pack duplicate id rejected; remove hides the device;
    unsafe pack name rejected;
  - validation error table: reserved `builtin/`, invalid ids, version/category/label/
    guidance, params (enum options/default, number default type/bounds, unknown type,
    duplicates), beats (empty, duplicate keys, unknown role, unknown payoff key), empty
    pack, parse error;
  - broken/invalid pack files dropped from `Devices()` while `InstalledDevicePacks`
    reports them invalid.
- `internal/cli/story_test.go` (`TestStoryDevicesPackCLI`): validate ok/invalid, add
  (duplicate without force fails), `--source user` list, `devices dir --json`, instantiate
  the user device, clean check, remove → user count 0.
- `go test ./...`.
