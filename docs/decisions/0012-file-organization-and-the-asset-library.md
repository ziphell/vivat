# 0012 — File organization: the asset library is explicit, everything else is scratch, cache or user files

Status: accepted (2026-12-25)

Refines [0002](0002-local-assets-are-authoritative.md): the local asset store is
still the authority for *library assets*, but it is no longer a catch-all bucket
for every file a tool touches.

## Decision

vivat keeps four distinct places for files. Only the first is the asset library
(Library / search / semantic index / object-storage uploads / storage accounting).

| Place | Location | What goes there | Lifecycle |
| --- | --- | --- | --- |
| **Asset library (资产库)** | `$VIVAT_HOME/assets` | Durable, user-owned works and references the user asked to keep | Explicit, indexed, deleted only by user action |
| **Scratch / 草稿** | `$VIVAT_HOME/tmp/<prefix>-<ts>-<rand>` (`$VIVAT_TMP`) | One-off tool outputs: inspected frames, contact sheets, preview snapshots/storyboards, motion test sheets, video-index frame samples | Expendable; `vivat storage gc` removes entries older than its TTL |
| **Cache** | `$VIVAT_HOME/threads/prepared/<key>.d` (understand evidence), `$VIVAT_HOME/vectors`, `$VIVAT_HOME/models`, … | Re-computable derived data keyed by a signature | Evictable and rebuildable; never listed or indexed as works |
| **User files (用户文件)** | Any path the user names (`--ref`, `--file`, `--out`, timeline dirs, `draft.json`) | Inputs referenced in place and outputs written where the user asked | User-managed; vivat never copies them into the library on its own |

### Rules

1. **Entering the asset library requires an explicit act.** Either the command's
   product *is* a new work (generation outputs `vivat gen`, an export without
   `--out`) or the user asked to keep it (`vivat asset add`, WebUI upload,
   `--save` / `save: true`). **Derived tools default to scratch/out files**:
   `video trim/split/compress/crop/mute/extract-audio`, `image resize/thumbnail/
   crop/rotate/convert`, `image cutout`, `recording frames|sheet|audio|mute`,
   `timeline snapshot|storyboard`, `motion test` write a scratch file (or the
   `--out` path) and return its path; only `--save` stores a library asset.
   `--out` names a destination: writing there never also adds an asset unless
   `--save` is given (`timeline export` / `project export` included).
2. **Inspection and analysis never write to the library.** `recording
   probe/frames/analyze/sheet/beats` write scratch files by default; `--save`
   opts into a library asset (with provenance such as `source.parent` +
   `source.atSec` for video frames).
3. **Evidence is cache, not library.** `understand` writes sampled frames,
   extracted audio, remuxed video and internal transcription output into
   `$VIVAT_HOME/threads/prepared/<key>.d/` and its prepared JSON; its
   transcription step runs `gen` with `NoAssets`. Nothing it prepares shows up
   in the Library or the semantic index.
4. **Inputs are never imported implicitly.** Local files passed to `gen`, `ask`,
   `understand`, `recording`, `vindex`, etc. are referenced by path (inlined as
   data URLs when a protocol needs bytes) or copied into a cache directory when
   immutable evidence is required. `asset:` references point at existing library
   assets only.
5. **Previews are transient.** Local timeline previews (`timeline preview`),
   server snapshot/storyboard requests (inline `dataUrl`) and check renders do
   not create assets; MCP preview results link to scratch files and say they are
   not in the library unless `save=true`.
6. **The semantic index follows the library and is explicit.** `vindex`
   indexes library assets (images, prompts, text, transcripts, saved frames)
   plus opt-in video frame records sampled into scratch and deleted after
   embedding (`embed index --videos`); scratch files are never indexed.
   Indexing is explicit by default: installing the embedding model, uploading,
   generating or `asset add` does not start it; the user/agent starts it with
   `vivat embed index`, MCP `vivat_asset action=index`, `POST /api/embed/index`
   or the WebUI button. Opting in with `config.embed.autoIndex=true` adds
   automatic background syncs after HTTP uploads, CLI `gen` outputs and CLI
   `asset add` (single-flight, default off). Index writers hold a cross-process
   flock; deleting an asset prunes its vector records; pending/orphaned counts
   are reported by `vivat embed status`, `vivat doctor`, `GET /api/embed/index`
   and the WebUI button. See [0014](0014-local-embedding-and-semantic-search.md).

## Consequences

- The Library shows works and references the user chose to keep; it no longer
  fills up with frames, preview renders, attachment copies, ASR intermediates,
  transform outputs or files the user already wrote with `--out`.
- Reading/understanding a source is side-effect free: inspecting or asking about
  a local file creates zero library entries.
- To keep a scratch output, the user runs `--save` (or `vivat asset add <file>`);
  to keep an evidence file, move/promote it explicitly.
- Existing stored assets (from before this decision) stay valid; new implicit
  paths no longer write to the library.
