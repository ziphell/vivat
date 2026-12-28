# 0042 — Shot production ledger (`shots.xml`): takes, selection and staleness between script and edit

Status: **implemented (2026-12-26)** — v1 ledger + ops + board + check + projection, v1.1
closed loop (produce, HTTP `/api/story/shots*`, WebUI Shots tab), v1.2 flexible linking
(`<take job=…>`, `shots attach`, ordinary generations attached after the fact). Code:
`internal/story/shots*.go`, CLI `story shots …`, MCP `shots_*`, HTTP, `ShotsPanel.tsx`;
the "Implementation record" at the end lists what was built per rung.

## Context

Between the script and the edit, the pipeline currently has three things and one gap:

- **Script** (`script.xml`, script-source@1): shot blocks (`Shot{Framing, Movement,
  DurationSec, Ref}`) — *what to shoot* (intent + spec). `block.Framing`/`Movement`/
  `DurationSec` plus the block text/intent are the shot's specification; `shot.ref` is a
  single optional pointer (`asset:<id>` or a file path).
- **Jobs** (task/job records): the *request* (provider/model/prompt/params) and its outputs.
- **Assets** (`asset_<sha…>`): the *content* that exists — immutable, content-addressed,
  provenance (`Source.Kind/Provider/Model/Prompt/JobID/Parent/AtSec`), global and reusable
  across shots/episodes. Semantic search is retrieval, not identity.
- **Timeline** (`index.tlml.html`): *what plays in one cut* (`clip.Src`, `clip.Takes`,
  timing). `story to-timeline --refs auto` resolves `shot.ref` to a real clip or falls back
  to a text card.

Production needs things none of them can hold:

1. **multiple candidates / takes per shot, and a decision** (which one is the take, is it
   approved, why another was rejected);
2. **request context beyond the block fields** — style/character reference assets, model
   and params — which is neither writing intent (script) nor media (asset);
3. **staleness** — a take generated before the script text / framing / duration / style
   changed is outdated; production wants "regenerate only the stale shots";
4. **coverage** — which shots have no media yet, which have no selection, which are
   approved — now only `shot_coverage` (storyboard form has shot blocks) exists.

Selection cannot live in `script.xml` (every selection would bump the writer's CAS revision
and pollute its diff) nor only in a timeline (`clip.Takes` belongs to one cut; production
happens before edits and one episode may yield several cuts — trailer, main cut).

Design conclusions from the preceding discussion (adopted here):

- the **asset library stays the media bridge** (content + provenance; media is referenced
  as `asset:<id>` and never copied into documents);
- a **thin production ledger** is needed, and it is an **attached sidecar**, not an
  independent entity: it has its own file and revision/CAS, but no identity space of its
  own — entries are keyed by script shot block id and reference assets/jobs by their ids.
  It lives next to the script it belongs to (path-scoped identity, like `ip.xml` /
  `series.xml` in the story family); it is not registered in `projects/` or `$VIVAT_HOME`;
- the ledger stores **decisions only**; requirement, candidates, staleness and coverage are
  **derived at read time** (same philosophy as the deterministic-scan fingerprints, 0041).

## Decision

### 1. Placement and identity

- File: `shots.xml` beside `script.xml` (auto-detected as a sibling, like `ip.xml`),
  format id `shots-source@1`, `version="1"`, own `revision` + CAS.
- One ledger per episode. No global registry, no name uniqueness, no shot ids of its own:
  **the key is the script's shot block id** (already globally unique and stable per
  document). References: asset refs as `asset:<id>` (a local file path is tolerated like
  `shot.ref`), jobs as `job_<id>` (only in derived views, never written as a decision
  unless explicitly attached).
- Reference direction is one-way: **ledger → script** (derives the requirement, validates
  the block ids) and **ledger → assets/jobs**. `script.xml` never points at the ledger; a
  script without `shots.xml` behaves exactly as today.
- Moving/renaming/copying the episode directory carries the ledger along; deleting the
  script leaves a dangling ledger, reported by the checker, never auto-deleted.

### 2. What is stored (decisions only)

Header (`<shots …>`): document-level defaults —

| field | meaning |
|---|---|
| `name` | optional label |
| `stylePrompt`, `styleRefs` | episode style anchor: prompt text + reference asset ids (look book / style board) |
| `provider`, `model` | default generation target for this episode |

Per entry (`<shot block="…"/>`), keyed by a shot block id:

| field | meaning |
|---|---|
| `block` | **required**; the `shot` block id in the sibling script |
| `selected` | chosen take ref (`asset:<id>` preferred; a path is tolerated) |
| `approved` | bool; `true` requires `selected` |
| `prompt` | requirement override: extra/full prompt text for generation |
| `refs` | requirement override: comma-separated reference asset ids (character look, props, previous shot) |
| `provider`, `model` | requirement override: per-shot generation target |
| `durationSec` | requirement override: target duration (wins over the block's `durationSec`) |
| `note` | free-form production note |
| `<take asset="…" note="…"/>` children | **explicit takes**: media without a generation job (uploaded/stock footage, manual pick), or `<take job="job_…" requirement="<fp>" note="…"/>` — an existing job linked after the fact; exactly one of `asset` / `job` per take |

Not stored: candidate lists from generation jobs (derived, see §4), asset metadata,
fingerprints of old requirements, generated files, per-cut choices.

### 3. XML and ops

```xml
<?xml version="1.0" encoding="UTF-8"?>
<shots version="1" name="雨夜" revision="2" stylePrompt="冷色雨夜、低照度、手持" styleRefs="asset:asset_style1" provider="comfy" model="…">
  <shot block="s1" selected="asset:asset_cd34" approved="true" prompt="茶楼内，林低头看纸条" refs="asset:asset_look_lin" durationSec="3" note="定稿">
    <take asset="asset_uploaded1" note="实拍素材"/>
  </shot>
  <shot block="s2" note="待生成">
    <take job="job_abc" requirement="1ae6f166b174efaf" note="普通生成挂接"/>
  </shot>
</shots>
```

Canonical serialization follows the story family rules (fixed attribute order, 2-space
indent, XML declaration, trailing newline, strict parser: unknown elements/attributes are
errors, lists are comma-separated attributes).

`ApplyShots(shots *Shots, script *Document, ops []Op)` — atomic batch, `MaxOpsPerApply`,
revision CAS, same shape as `ApplySeries` / `ApplyKernel` (struct `clone()`; no JSON
round trip):

| op | fields |
|---|---|
| `set_meta` | `name`, `stylePrompt`, `styleRefs`, `provider`, `model` |
| `add_shot` | `block` (required), the entry fields of §2; `block` must be a `shot` block in `script`; duplicate block → error |
| `update_shot` | `block` + fields to change; `""` / `[]` clears a field; changing `block` is not allowed |
| `remove_shot` | `block` |
| `add_take` | `block`, `asset` **or** `job` (exactly one), optional `requirement` (job takes; default: the block's current requirement fingerprint), optional `note`; creates the entry when the block has none yet (a new entry must be a shot block) |
| `remove_take` | `block` + `asset` or `job` |

Validation: unique blocks; `selected` required when `approved`; `approved` cleared when
`selected` is cleared; refs non-empty strings; each take has exactly one of `asset` /
`job`; on `add_shot` / `update_shot` the `block` must be a `shot` block of the current
script (existing entries whose block disappeared after a script edit stay valid and are
reported by the checker instead).

Surfaces: CLI `vivat story shots create|show|apply|check|produce|attach` (`apply` takes
`--ops <json|@file>`, `--expected-revision`, `--dry-run`, `--json` and returns the same
`changed` + `diff` receipt as `story apply`); MCP `vivat_story` actions `shots_create`,
`shots_show`, `shots_apply`, `shots_attach`, `shots_check`, `shots_produce`; HTTP
`/api/story/shots*`; the WebUI Story page Shots tab (see the Implementation record).

### 4. Derivation (read time, nothing persisted)

**Requirement.** Built from three layers (later wins):

1. script: block `text` + `intent`, `framing`, `movement`, `durationSec`; scene context
   (`intExt`, `location`, `timeOfDay`, `pov`, present cast ids + names);
2. ledger header: `stylePrompt`, `styleRefs` (sorted), `provider`, `model`;
3. entry overrides: `prompt`, `refs` (sorted), `durationSec`, `provider`, `model`.

Canonical JSON of that struct + a template version constant → sha256 →
**requirement fingerprint** (16 hex). Any edit that changes what should be shot changes
the fingerprint; edits to unrelated scenes/beats do not.

**Takes (candidates).** Derived from jobs: a job is a candidate for `(episode, block)` when
its metadata carries `shot=<block id>` and `script=<canonical script.xml path>`. Plumbing
needed on the generation side (the only change outside `internal/story`):

- `gen.Request.Meta map[string]string`, persisted as `jobs.Job.Meta` and carried through
  the detached helper's request spec (`genbg.Spec.Meta`, copied from the request by the
  launcher and back into `gen.Request` by the helper);
- CLI `vivat gen … --meta key=value` (repeatable), MCP `vivat_generate` `meta`; `vivat task
  list|show` exposes `meta` (and `--meta key=value` filters `task list`);
- the production loop writes `--meta shot=s1 --meta script=<abs script.xml> --meta
  requirement=<fingerprint at generation time>`.

A take = one succeeded job: `{jobId, assets[], createdAt, provider, model, prompt,
requirement (job meta), stale bool}`. Ledger-attached takes are merged into the same list
and de-duplicated by job id: `<take job=…/>` reads provenance from the job record (a job
with matching meta is not duplicated; a running linked job counts as inflight, a failed
one as failed, a missing job record keeps the take visible as `missing`), and
`<take asset=…/>` (no job; never stale by fingerprint) covers uploads/stock. Failed/running
jobs with the tag are counted as `inflight`/`failed`, not listed as takes.

**Derived shot state** (`ShotState`, computed by `BuildShotsBoard(doc, shots, ShotsBoardOptions)`):
`block`, `requirement` (fields + fingerprint), `takes[]`, `selected` (with existence
check), `approved`, `stale` (selected take's requirement ≠ current; when nothing is
selected: all takes stale), derived `status`:
`unproduced` (no takes, no selected) | `available` (takes, none selected) | `selected` |
`approved`. Counts: `total`, `produced`, `selected`, `approved`, `stale`, `unproduced`,
`dangling`.

`vivat story shots show <dir> [--json]` prints this board: one line per shot block
(`s1 selected approved · 3 takes · ~2 stale · fp 1ae6f166b174efaf`), a requirements/takes
detail on demand (`--block s1`), and the counts line. Default JSON is the full board; the
per-block detail carries the derived requirement fields so an agent can compose the
generation call (`--meta shot=… --meta script=… --meta requirement=…`).

### 5. Checking

`ShotsIssues(board)` — `story shots check <dir> [--json]`, and folded into `story check`
when a sibling `shots.xml` exists (`CheckReport.ShotsCoverage *ShotsCounts`, JSON
`shotsCoverage`, with the counts above). Issue codes:

| code | severity | when |
|---|---|---|
| `shots_invalid` | error | `shots.xml` fails to parse or validate (also surfaced by `story check`) |
| `shot_block_missing` | warning | entry's `block` no longer exists in the script |
| `shot_not_shot_block` | warning | entry's `block` exists but is not a `shot` block |
| `shot_asset_missing` | warning | `selected`, an explicit take's asset, or a linked job is missing (asset not in the store / file not on disk / job record not found) |
| `shot_unproduced` | warning | a shot block has no takes and no selection |
| `shot_stale` | warning | the selected take was generated against an older requirement fingerprint (or nothing is selected and every take is stale) |

`shots check --require approved` (optional flag) exits non-zero while any shot block is not
`approved` — the gate use case. Default exit code follows errors only (all the above are
warnings, as with the other advisory production checks).

### 6. Projection into the timeline

`story to-timeline --refs auto` resolves a shot block in this order (first that resolves):

1. ledger `selected` (asset or path) — the approved take; the ledger's `durationSec`
   override feeds the clip duration like the block's would;
2. `shot.ref` — the existing explicit script pointer (keeps working with no ledger);
3. text card (existing fallback).

`--refs off` ignores both (text cards only). The projection result reports where each clip
came from (`refSource: ledger | ref | card`) and the counts. Per-cut overrides stay in the
timeline: a trailer cut picks a different take by editing its own `clip.Src` / `clip.Takes`
— the ledger only supplies the default selection.

### 7. Not in the ledger

No shot ids of its own; no take list derived from jobs (only explicit `<take>` children);
no media copies; no script content; no timeline references; no per-cut choices; no global
registry. Style anchors are the only "creative" text in the ledger and are optional.

## Alternatives considered

- **Asset library as the only bridge** — rejected: assets are immutable facts with
  provenance; they cannot carry per-shot intent, selection/approval, multiple ordered
  takes, or staleness. Naming conventions in `Source.Name` have no CAS and no query.
- **Ledger as an independent entity** (own id space / registry) — rejected: a shot has no
  identity without its script block (script is the root); a second id space would need
  reconciliation and orphan management; nothing global references the ledger.
- **Inside `script.xml`** — rejected: production churn (dozens of selection updates per
  shot) would bump the writer's revision and CAS, and every script consumer would have to
  round-trip production data; a writer does not need takes.
- **Attached to a timeline / project** — rejected: production precedes editing; one
  episode serves several cuts; `projects/` is a timeline container, not a script home.

## Consequences

- Unchanged behaviour for scripts without `shots.xml`; `shot.ref` and `--refs auto` keep
  working.
- Script edits never write the ledger (staleness is derived), and production decisions
  never bump the script revision — the two CAS domains are independent.
- Reading the board scans the jobs store for `meta.shot` + `meta.script` (Jobs `List`
  filter; a meta index can come later if the job list grows).
- `gen.Request.Meta` / `jobs.Job.Meta` is the only non-story plumbing; it is additive and
  useful beyond shots (any generation tagging).
- New code: `internal/story/shots.go` (model, XML, clone), `shots_ops.go` (ApplyShots),
  `shots_board.go` (requirement fingerprint, takes from jobs, board, CheckShots),
  `shots_project.go` or a hook in `timeline_project.go`; CLI `story shots …`; MCP actions;
  toolbox / skills / docs updates.
- Tests: XML round-trip and strict parsing; ops/validation/CAS/diff; requirement
  fingerprint stability (unrelated edits keep it, block/style/override edits change it);
  staleness with job meta; explicit takes; check codes; `to-timeline` precedence
  ledger → ref → card and `refSource`; CLI `TestStoryShotsCLI`; MCP `TestStoryShotsTool`.

## Open questions (resolved at implementation — see the Implementation record)

1. `jobs.Job.Meta` listing/filtering: `task list --meta key=value` only, or a dedicated
   jobs-by-meta index for `shots show`?
2. `selected` / `refs` / `take.asset`: assets only, or also local file paths (parity with
   `shot.ref`)? Proposed: `asset:<id>` preferred, a path tolerated and existence-checked.
3. Does `shots show` need paging on a 5000-shot script (like `outline --from/--limit`)?
   Proposed: text output pages by default (`--from/--limit`), `--json` is complete unless
   paged explicitly.
4. Should `story check` treat `shot_unproduced` as a warning always, or only when the
   document opts into production gating (e.g. a ledger exists)? Proposed: only when
   `shots.xml` exists (a script with no ledger has no production expectations).
5. WebUI board and HTTP endpoints (`/api/story/shots*`) — deliberately deferred to v1.1.

## Implementation record (2026-12-26)

Three rungs were built in order; the later rungs only add to the ledger — v1 semantics
stay as decided above.

### v1 — ledger, ops, derived board, check, projection

- **Code**: `internal/story/shots.go` (types, canonical XML, strict parser, Validate, clone,
  file resolution `ShotsFileBeside` / `ShotsForScript`), `shots_ops.go` (`ApplyShots`: set_meta,
  add/update/remove_shot, add/remove_take; atomic, CAS, block-kind validation against the
  script — `add_shot` requires a shot block, `update_shot` tolerates a dangling block,
  clearing `selected` clears `approved` unless the op sets it), `shots_board.go`
  (`ShotRequirement` + `Fingerprint`, `BuildShotsBoard`, `BuildShotDetail`,
  `BuildShotsBoardForScript`, `ShotsIssues`, `WindowShotsBoard`, `attachShots`).
- **CheckReport field**: `Shots` was already the count of shot blocks, so the coverage summary
  is `CheckReport.ShotsCoverage` (`json:"shotsCoverage"`), folded in by `CheckFile` only when a
  sibling `shots.xml` exists; an unreadable/invalid ledger becomes the error `shots_invalid`.
- **Requirement fields actually hashed**: `template` (`shot-requirement@1`), `block`, block
  `text` / `intent` / `framing` / `movement` / `durationSec` (entry override wins), scene
  `intExt` / `location` / `timeOfDay` / `pov` and sorted cast ids, header `stylePrompt` +
  sorted `styleRefs` + `provider`/`model` (entry overrides win), entry `prompt` + sorted `refs`.
  `shot.ref` is an explicit media pointer, not a requirement — changing it does not change the
  fingerprint.
- **Takes**: jobs matched by `Meta["shot"]` + `Meta["script"]` (canonical absolute path, case-
  insensitive on Windows); a succeeded job with assets is one take, `Meta["requirement"]` vs the
  current fingerprint decides `stale`; running jobs count as `inflight`, failed/canceled/
  interrupted as `failed`; explicit ledger takes are never stale (flag `missing` when the
  existence check fails). Meta plumbing: `gen.Request.Meta` → `jobs.Job.Meta` →
  `genbg.Spec.Meta` (helper round trip); CLI `vivat gen --meta k=v` / MCP `vivat_generate`
  `meta`; `vivat task list --meta k=v` filter (no index — the store is scanned) and
  `task list|show` echo `meta`.
- **Selection precedence in `to-timeline --refs auto`**: ledger `selected` → `shot.ref` → card
  (ledger `durationSec` override feeds the clip duration); result adds `fromLedger`, `fromRef`
  and `refSource` (block → `ledger` | `ref`). `--refs off` ignores the ledger.
- **Surfaces**: CLI `vivat story shots create|show|apply|check` (`show --block` returns the
  derived requirement, takes and the exact `gen meta:` line; `show --from/--limit` windows the
  shot list with a `page` object; `check --require approved` gates on approval); MCP
  `vivat_story` actions `shots_create|shots_show|shots_apply|shots_check`; HTTP/WebUI not
  added (open question 5, still deferred).
- **Open questions resolved**: (1) no meta index — `task list --meta` / board scans the job
  list; (2) `selected` / `refs` / takes accept `asset:<id>` or a file path (resolved and
  existence-checked like `shot.ref`); (3) paging implemented as above (JSON is complete unless
  `from`/`limit` is given); (4) `shot_unproduced` / `shot_stale` etc. only appear when
  `shots.xml` exists; (5) WebUI/HTTP deferred.
- **Tests**: `internal/story/shots_test.go` (XML round trip + strict parse table + validate
  errors, ops/CAS/clearing/dangling, requirement fingerprint stability and change triggers,
  board derivation with synthetic jobs / staleness / explicit takes / dangling / missing
  assets, projection precedence + `--refs off` + check coverage & `shots_invalid`), CLI
  `TestStoryShotsCLI`, MCP `TestStoryShotsTool`, `TestJobMetaPersists`.

### v1.1 — closed loop: produce, HTTP, WebUI

The deferred pieces and the generation step were closed end to end:

- **One-shot produce** (`shots produce`): `ShotRequirement.GenPrompt()` renders the
  deterministic generation prompt (block text, entry prompt, intent, camera spec, scene +
  cast, style); `BuildShotGenerationSpec(doc, shots, scriptFile, block)` returns prompt,
  refs (entry refs + style refs, sorted), provider/model/duration from the requirement and
  the job meta `{shot, script, requirement}`.
  - CLI `vivat story shots produce <dir> <block> [--capability video|image] [--provider p
    --model m] [--ref <image>]... [--dry-run] [--background] [--json]` — runs through the
    same generation pipeline as `vivat gen` (the background helper keeps the meta through
    `genbg.Spec.Meta`; the tag makes the finished job a take).
  - MCP `vivat_story action=shots_produce` (path, block, capability?, provider?, model?,
    image_refs?, dry_run?, background?) delegates to the generate handler with synthesized args
    (payload format `vivat.mcp-generate@1`).
  - `ShotDetail.GenPrompt` is returned by `story shots show --block` (JSON) and the WebUI
    detail.
- **HTTP** (`internal/server/story_api.go`, under the existing token middleware):
  - `GET /api/story/shots?path=&block=&from=&limit=` → board (or one block's detail).
  - `POST /api/story/shots/create` `{path, name?, force?}` (409 on existing without force).
  - `POST /api/story/shots/apply` `{path, ops, expected_revision?, dry_run?}` → CAS
    (409 with revision info), notes, changed, diff.
  - `GET /api/story/shots/check?path=&require=approved` → counts, issues, unmet.
  - `POST /api/story/shots/produce` `{path, block, capability?, provider?, model?, refs?,
    dry_run?}` → runs the derived generation (same synchronous semantics as
    `/api/generate`; `dry_run` returns the plan) and echoes prompt/fingerprint/meta.
  - `/api/generate` now also accepts a `meta` object and writes it to `jobs.Job.Meta`
    (so any HTTP generation can be tagged as a shot take).
- **WebUI** (`web/src/pages/ShotsPanel.tsx`, Story page `镜头` tab):
  - board counts + shot list (status badge, selected, takes, stale/missing, dangling
    entries); detail panel with the derived requirement, generation prompt, take list
    (job/asset/provider/model/requirement/stale/explicit), select-take dropdown and
    approve checkbox (both write through `/api/story/shots/apply` with CAS), produce
    controls (capability + `生成 take` → `/api/story/shots/produce`, board refreshes and
    the new take appears), and a check button listing issues.
  - The ledger is created from the tab when missing (`创建镜头账本`); i18n keys added.
- Tests: `TestShotGenerationSpecAndPrompt`, CLI produce dry-run assertions in
  `TestStoryShotsCLI`, `TestStoryShotsAPI` (HTTP create/apply/conflict/board/detail/page/
  check/produce plan/story check coverage), MCP `shots_produce` dry-run in
  `TestStoryShotsTool`, `go test ./...` green; WebUI `tsc --noEmit` + vite build.

### v1.2 — flexible linking and agent choice

Establishing "this media belongs to that shot" can happen at several moments, so an
agent that uses ordinary generation (`vivat gen` / `vivat_generate`, any provider or
model) does not have to start over:

1. **At generation time** — `shots produce` (derived requirement) or any `gen` call with
   the meta line printed by `shots show --block`
   (`--meta shot=<block> --meta script=<abs script.xml> --meta requirement=<fp>`, JSON
   `detail.meta`). The job is derived into a take by meta match.
2. **After the fact, by job** — ledger `<take job="job_…" requirement="<fp>" note="…"/>`:
   `vivat story shots attach <dir> <block> --job job_…` (CLI) / `shots_attach` (MCP) /
   `{"op":"add_take","block":"s1","job":"job_…"}` (apply). Provenance (assets, provider,
   model, prompt, createdAt) comes from the job record; the requirement fingerprint is
   recorded at attach time (default: the block's current requirement) so a later script
   edit marks the take stale exactly like a derived one. A job already derived by matching
   meta is not duplicated; a linked job that is running counts as inflight, a failed one
   as failed, and a missing job record keeps the take visible as `missing`
   (`shot_asset_missing`).
3. **After the fact, by asset** — `<take asset="asset:…" note="…"/>` /
   `--asset <ref>` / `add_take block asset`: media without any job (upload, stock,
   manual pick), never stale by fingerprint (missing asset flagged).
4. **Selection without a take** — `selected` may point at any asset/path; later
   `attach` the job when provenance matters. `remove_take` detaches by `asset` or `job`.

`add_take` auto-creates the shot entry when the block has none yet (new entry must be a
shot block of the script). Validation requires exactly one of `asset` / `job` per take.
`shots show --block` prints the `produce:` and `attach:` command hints and its JSON detail
carries `meta` so the agent can copy the exact metadata instead of deriving it.

On agent choice: the generation surface is a capability × provider/model × params matrix,
but an agent rarely needs to choose from it directly — model defaults
(`models.defaults.<capability>`) resolve an empty provider/model, `shots produce` fixes
the request shape (prompt/refs/duration from the requirement, capability is one of
video|image), and product-specific params live in the model's usage skill
(`vivat models list --action … --json` / `vivat protocol show`). When a shot truly needs
another provider/model or exotic param, the escape hatch is ordinary `gen` plus either
`--meta` or `shots attach --job` — the relationship stays in the ledger without forcing
the agent to re-run the generation through `produce`.
