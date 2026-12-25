# 0013 — Three dimensions: tasks, resources, assets (任务 / 资源 / 资产)

Status: accepted (2026-12-25)

Refines [0012](0012-file-organization-and-the-asset-library.md): files live in four
places, and every noun vivat manages belongs to exactly one of three dimensions —
a **task**, a **resource**, or an **asset**. The dimensions answer different
questions, have different lifetimes and identities, and are never used as
synonyms in CLI/WebUI/MCP/skill text.

## The three dimensions

| Dimension | Question it answers | Identity | Lives in | Lifetime | Verbs |
| --- | --- | --- | --- | --- | --- |
| **Task (任务)** | *"What is happening / happened once?"* — one execution record | `job_<id>` (generate, transcription, index) · `exp-<id>` (export); shown by `vivat task …` | `$VIVAT_HOME/jobs`, `$VIVAT_HOME/export-jobs`, `/api/tasks` | Operational history: queued/running/succeeded/failed/canceled; prunable; **owns no files** | list · show · wait · resume · cancel · prune |
| **Resource (资源)** | *"What reusable thing do I work with or need?"* — inputs, environments, intermediates | No single id space; typed refs/paths (see below) | Projects/timelines (`$VIVAT_HOME/projects`, timeline dirs); drafts (`draft.json` beside work); local models/runtimes (`$VIVAT_HOME/models`); config/providers/plugins/prices; scratch (`$VIVAT_HOME/tmp`, `$VIVAT_TMP`); caches (`threads/prepared`, `vectors`, `uploadcache`); user files | Each by its own rule: durable workspace, installed model, TTL scratch, evictable cache, user-managed file | Own commands / filesystem: `project`, `timeline`, `draft`, `models`, `asr`/`embed`/`cutout`, `config`/`provider`/`plugin`, `tmp`, `storage status|gc` |
| **Asset (资产)** | *"What have I explicitly kept?"* — durable works and references in the Library | `asset_<id>` (reference as `asset:<id>`) | `$VIVAT_HOME/assets` (content-addressed blobs + meta); Library; semantic index; materialized object storage | Immutable, explicit, user-managed; searchable/uploadable; deleting prunes vector records; survives tasks and scratch GC | `vivat asset ls|show|search|add|get|delete|url`, `vivat embed index|search` |

### What is not a task

- A request that returns synchronously without a tracked execution record is not
  a task (e.g. `image resize`, `recording probe`, `understand`/`ask` answers —
  their results/evidence follow the resource/asset rules).
- A task is never a storage container: outputs it produces are either **assets**
  (explicit save / creation / export without `--out`), **user files** (`--out`),
  or **scratch resources** (`$VIVAT_HOME/tmp/...`, the returned `path`).

### What is a resource

- **Workspaces**: projects & timelines (editable, referenced as `timeline:<id>`
  or a directory), drafts (`draft.json` manifests beside a working directory;
  draft items reference asset/job ids or a timeline path).
- **Capabilities / local models**: installed ASR (`local/sensevoice-small`),
  embedding (`embeddinggemma-2-q4`), cutout (`birefnet-lite`), runtimes; LLM
  targets stay `provider://model` (a different namespace from local models).
- **Configuration**: providers, plugins, surfaces, price packs, browser,
  render daemon.
- **Scratch & caches**: `$VIVAT_HOME/tmp` runs (frames, previews, transform
  outputs, `vivat tmp`), prepared evidence `threads/prepared/<key>.d`, vector
  index `vectors/assets.idx`, thread nodes `threads/<handle>`, upload cache.
  These are expendable/rebuildable and never listed in the Library.
- **User files**: any local path passed as `--ref`/`--file`/`--media` or written
  with `--out`; referenced in place, never copied into the Library implicitly.

### Relationship rules

1. **Tasks act on resources to produce assets.** A task's record references its
   inputs and outputs (asset ids or paths), but ownership never transfers:
   pruning or cancelling a task never deletes an asset; deleting an asset never
   rewrites task history (`source.jobId` is provenance only).
2. **Resources may reference assets** (timeline clip `src: "asset:<id>"`,
   draft items, thread prepared evidence may point at an asset input), but a
   resource is not an asset and is not listed/searched as one.
3. **Assets only enter the Library through an explicit act** (ADR 0012):
   generation outputs (`vivat gen`), an export without `--out`, `vivat asset
   add`/upload, or any tool called with `--save` / `save: true`.
4. **When in doubt, it is not an asset.** Scratch output, cache evidence, task
   history, model files, config, timelines and drafts are resources; only the
   explicit act above promotes something to `asset_<id>`.
5. **JSON replies say which dimension a path/ref belongs to**: `asset` (asset
   id/blob path) vs `path` + `scratch:true` (scratch resource) vs `out` (user
   file) vs `jobId`/`taskId` (task record).

## How humans and agents meet the dimensions

| Surface | Task | Resource | Asset |
| --- | --- | --- | --- |
| CLI | `vivat task list/show/wait/resume/cancel/prune` | `vivat project/timeline/draft/models/asr/embed/cutout/config/storage/tmp` | `vivat asset ls/show/search/add/get/delete/url`, `vivat embed install/status/index/search` |
| Overview | `vivat status` reports counts for all three; `vivat storage status` groups local usage as assets / tasks / resources; `vivat storage gc` cleans scratch & expired export-job records and never touches assets | | |
| MCP | `vivat_task` (generation/transcription/index/export) | `vivat_project`, `vivat_timeline`, `vivat_models` (incl. local model install/remove), `vivat_voices`, `vivat_config`, `vivat_doctor`; tools taking `asset:<id>` / paths / `save` | `vivat_asset` (add/list/search/index/show/delete/url) |
| WebUI | top-level **任务 / Tasks** section (status, progress, cost, output refs) | top-level **项目 / Projects** (timelines), **设置** (providers, local models, tools, storage) | top-level **资产 / Assets** (works, search, upload, details) |
| Skill | "a task is one execution record (`job_…`/`exp-…`)" | "a resource is reusable input/environment/intermediate" | "an asset is an explicit durable work/reference (`asset:<id>`)" |

## Consequences

- `vivat task` and `vivat_task` mean executions only; "job" remains the legacy id
  prefix in records (`job_…`, `exp-…`) but not the user-facing noun.
- `vivat status` and the WebUI sidebar expose the three dimensions so a person
  or an agent can tell where something lives and how to manage it.
- Documents and tool descriptions use the three nouns consistently: a tool
  result says whether it produced an asset, a scratch path, an out file, or a
  task record.
