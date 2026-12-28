# 0029 — WebUI story page (`#story`)

Status: **implemented (2026-12-26)** — `web/src/pages/Story.tsx` + nav entry `故事` +
`/api/story/instantiate` endpoint. Built into the embedded WebUI (`internal/webui/dist`;
asset `index-Cj83Zh2-.js`).

## Context

- 0025 added the `/api/story/*` REST group specifically to back a story page, and the
  WebUI frontend work that had been blocking it landed in `10a339c`, leaving a clean tree.
- A writer/agent pair needs one page to: navigate scenes/beats/blocks, edit scene meta
  and block text with revision CAS, load a POV packet, run checks/replay, preview the
  Fountain/novel/storyboard views, instantiate devices, inspect the IP kernel and
  project the document to a TLML timeline.

## Decision

1. **New page `StoryPage`** (`web/src/pages/Story.tsx`), routed at `#story` (aliases
   `stories`, `script`), navigation item `故事` (icon `edit`) between Chat and Library.
   The path field remembers the last story directory in `localStorage`
   (`vivat.story.path`) and auto-loads it; `新建` calls `POST /api/story/create`.
2. **Layout:** page header (name, form/revision/counts, path field, Load/New/Refresh);
   left scene/beat tree (scene buttons with heading + POV badge, nested beat buttons,
   inline New-scene form); right tabbed panel (`剧本 / POV / 检查 / 导出/投影 / 装置 /
   IP 内核`).
3. **剧本 tab:** scene edit form (intExt/location/timeOfDay/pov/storyTime/characters/
   notes → `update_scene`, delete scene with confirm), beat cards (role select + summary
   → `update_beat`, delete beat, read-only device/payoff/tags/covers/when/sets/clears
   line), block editors per kind (text textarea, `mentions`/`reveals` CSV; dialogue
   character + parenthetical; shot framing/movement/durationSec/ref → `update_block`,
   delete block), add-block form (kind-aware) and add-beat form. Every mutation goes
   through `POST /api/story/apply` with `expected_revision`; a 409 shows a revision-
   conflict toast and reloads the document; success toasts and re-selects the scene/beat.
4. **POV tab:** scene + character selectors (default the scene `pov`), `取 POV 包` loads
   `GET /api/story/pov` and renders goal/voice/present/known facts (public/learnedAt/via/
   wrong belief); an add-knowledge form (`add_knowledge` at the current scene) with
   auto-refresh.
5. **检查 tab:** `运行检查` (`GET /api/story/check`) → OK/FAIL badge, revision, error/
   warning counts (computed from `issues`), kernel file, issue list; `运行重放（flags）`
   (`GET /api/story/simulate`) → reachable/beats, initial→final flags, issues and a
   step table (`✓/✗`, unmet flags, `+flag`/`-flag` effects).
6. **导出/投影 tab:** form selector (`script`/`novel`/`storyboard`) → preview pre;
   To-timeline form (output dir defaulting to `<storyDir>-timeline`, `refs auto|off`,
   overwrite checkbox) → `POST /api/story/to-timeline`, result line with clips/cards/
   captions/markers/duration/revision.
7. **装置 tab:** `GET /api/story/devices` list (builtin + user packs, source badge),
   manifest panel (when/guidance/typed params with defaults/options) and
   `实例化装置` → new endpoint `POST /api/story/instantiate` `{path, scene, device,
   params, expected_revision, dry_run}` (wraps `story.DeviceOps` + `Apply`, 409 on
   revision conflict, 400 on unknown device/params); reload selects the target scene.
8. **IP 内核 tab:** `加载内核` (`GET /api/story/kernel?path=<storyDir>` — the
   `script.xml` suffix is stripped so the kernel resolver reads the sibling `ip.xml`),
   event list with variant badge/characters/requires/summary, `检查内核`
   (`GET /api/story/kernel/check`) with OK/FAIL + issues.
9. **i18n/CSS:** ~110 new English translations in `web/src/ui/i18n.tsx`; styles in
   `web/src/app.css` (`.story-layout`, `.story-tree`, `.story-scene-btn`,
   `.story-beat-btn`, `.beat-card`, `.block-row`, `.issue`, `.story-pre`, …), responsive
   to one column under 1000px.

## Verification

- `npm run typecheck` (tsc --noEmit, strict) and `npm run build` pass; dist rebuilt
  (`index-Cj83Zh2-.js` / `index-CtuONGLC.css`).
- `go test ./internal/server` (`TestStoryAPI` extended for `/api/story/instantiate`:
  creates `foreshadow-1/2`, CAS conflict 409, unknown device 400).
- Live browser smoke test against `vivat serve --no-auth` with a sample story:
  `#story` nav → path field → Load → scenes/beats tree; POV tab shows lin's known facts
  (rain, betray) without secrets; check tab OK + `fact_unestablished` warning, replay
  step table `3/3` with `+has_key`; device tab instantiated foreshadow (revision 1→2,
  `foreshadow-1/2` in the tree); block edit saved (`外面是谁？`, revision 2→3 in
  `script.xml`); export preview shows Fountain text; to-timeline wrote
  `ep01-timeline/index.tlml.html` (checked by `vivat timeline check`); kernel tab loads
  `ip.xml` and shows `雨夜结盟` / `莫家背叛`, check reports `kernel ip.xml` +
  `kernel_uncovered`.
- `go test ./...`.
