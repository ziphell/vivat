# 0035 — Story surfaces completion: WebUI authoring forms and series continuity

Status: **implemented (2026-12-26)** — the remaining follow-ups of 0033/0034: the story
page now edits the new fields and shows the new POV sections, and a series manifest
(`series.xml`) carries ledgers from episode to episode.

## Context

0034 closed the writer loop at the model / CLI / skill level but left the WebUI forms for
the new fields (`goal/conflict/outcome/valueShift`, `targetSeconds`, beat `characters`,
dialogue `intent`, reorder buttons, POV `sceneCard`/`learns`/`secrets`/`audience`/`irony`/
`arcs`, check `runtime`) and the series layer open (a series of episodes had no shared
continuity: writing episode 12 could not see what episodes 1–11 established). Draft
annotations stay out of scope: git is the draft store.

## Decision

1. **WebUI (story page, `web/src/pages/Story.tsx`, i18n, dist rebuilt).**
   - `SceneForm` edits the scene card (`goal`, `conflict`, `outcome`, `valueShift`,
     `targetSeconds`); a row in the 剧本 tab edits the episode `targetSeconds`
     (`set_meta`); the scene tree marks scenes that have a scene card.
   - `BeatHeader` edits `characters` (beat-level cast); `BlockRow` / `AddBlockForm` edit
     dialogue `intent`; `ROLES` includes `obstacle`, `complication`, `decision`,
     `reversal`.
   - Reorder buttons (↑/↓) for scenes, beats and blocks call `move_scene` / `move_beat` /
     `move_block` with `index` (ids and anchors untouched).
   - POV tab renders `sceneCard` (heading, spine, beats), `cast`, `learns`, `secrets`
     (red lines), `audience`, `irony`, `arcs` beside the existing knows / memories /
     relations / state; hint text updated. 检查 tab shows `runtime`
     (`~Ns (N pages) / target`, per-scene seconds) and the updated check hint.
   - ~40 new i18n entries; `tsc --noEmit` + `vite build` → `internal/webui/dist`.
2. **Series manifest `series-source@1` (`series.xml`, `internal/story/series.go`).**
   `Series{version, name, revision, episodes:[{id, path, title?}]}` — ordered episodes;
   `path` is relative to the series file's directory (a `script.xml` or the directory
   holding it). Ops (`ApplySeries`, same atomic/CAS shell): `set_meta name`,
   `add_episode` (`id?` auto `ep1`…, `path` required, `title?`, `after|index`),
   `update_episode`, `move_episode` (`after|index`), `remove_episode`. `Validate`:
   unique non-empty ids, unique paths. Canonical XML + `LoadSeriesFile`/`SaveSeriesFile`.
   CLI `vivat story series create|show|apply|check`; MCP `vivat_story` actions
   `series_create|series_show|series_apply|series_check`; toolbox schema updated.
3. **Series carry (cross-episode continuity, `internal/story/series_carry.go`).**
   `FindSeriesForFile` looks for `series.xml` beside the script or in its parent
   directory that lists it; `LoadFile` / `CheckFile` attach the carry to
   `Document.Carry` (never serialized). Carry = the prior episodes' ending ledgers:
   non-public knowledge per character/fact (belief, via, episode), the last state per
   character, the latest relation per (from,to) pair, each character's memory stream and
   the non-public facts already revealed to the audience. Resolutions consult the carry:
   `knownFactsAtPositionWith` (carry anchors before episode start; this episode's own
   entries override), `currentStateAt`, `currentRelationsAt`, `memoryStreamAt` (carried
   memories first, `At` = `episode/beat`, still capped at 24), `audienceFactsAt`
   (`At` = the episode that revealed it), `fact_unestablished` (carried knowledge
   counts). Facts are matched by id: an episode re-declares the facts it uses. Carry is
   best effort on load (a broken series never blocks reading a script).
   `POVContext.Series{series, episode, prior}` + CLI `story pov` prints
   `series: <name> · episode <id> (carried from ep01, …)`.
4. **Series check (`CheckSeriesFile`, `series_check.go`).** Every episode is checked in
   order with the carry of the episodes before it (the same carry a writer gets), issues
   tagged with `CheckIssue.Episode`; `series_episode_missing` /
   `series_episode_invalid` (errors); per-episode report (scenes, beats, blocks,
   estimated seconds, errors/warnings) and the series total.

## Verification

- `internal/story/series_test.go`: `TestSeriesOpsAndXML`, `TestSeriesCarryPOVAndCheck`
  (ep01 → ep02 carry: knows/learns/secrets/audience/irony/state/relation/memory, leak
  check with and without carried knowledge, `fact_unestablished` satisfied by carry,
  `CheckSeriesFile`), `TestSeriesCheckMissingEpisode`, `TestFindSeriesNotListed`.
- `internal/cli/story_test.go` `TestStorySeriesCLI` (series create/apply/show/check, pov
  series line + `learnedAt ep01`); `internal/mcp/story_test.go` `TestStorySeriesTool`.
- `web`: `tsc --noEmit` + `vite build` (new `internal/webui/dist` bundle).
- `go test ./...` green.

## Not in this rung

Series-level authoring UI on the story page (the manifest is edited via CLI / MCP / ops;
the page still opens one `script.xml`); flags are not carried across episodes (episode
local); draft annotations / review comments (git).
