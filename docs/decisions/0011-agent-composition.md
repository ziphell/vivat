# 0011 — Agent composition control plane: capability catalog, agent specs, scoped skills

Status: **accepted** (2026-12-23).

## Context

The embedded media agent (ADR 0010) assembled everything inside `agent.Run`:
it resolved the text model from the process-global surface, built the tool table
from `mcp.BuildHandlers()` + toolbox packs, read skills/memory from globals and
ran the loop. That had concrete costs:

- The WebUI agent and the NLE sidebar shared one process-level surface; the
  server temporarily re-bound the global surface around a run (under a mutex)
  so concurrent/background runs could cross scopes.
- There was no inspectable, reusable **agent definition** — every scenario got
  the same 14-tool set (≈41 KB of tool schema) and generic prompt, and only a
  global `--yes` to relax approvals.
- Capability discovery was fragmented (`tools ls`, `models list`, `skill list`,
  `surface resolve`), with no single source, no availability reason, and no way
  for model/provider-specific usage (e.g. Seed Audio 1.5 T2A/TA2A/TI2A/video_ref,
  dubbing, separation, TTS) to reach the built-in agent: that knowledge lived in
  a 20 KB manifest `documentation` and in hardcoded prose in the external
  `SKILL.md`, while the built-in catalog only had two generic skills.
- User providers are incremental and dynamic: models/providers/plugins change at
  any time; object-storage readiness (`storage.oss`) decides whether local media
  can be materialized to public URLs for many protocols. Resolution was late and
  opaque (e.g. `ErrNotConfigured` only at generation time).
- `providers.<id>.models` only guided discovery/defaults; explicit targets
  bypassed it.

## Decision

Split the agent into a **control plane** and an **execution plane**, with
capabilities as a discoverable catalog and agent definitions as composable files.

### 1. Capability catalog (`internal/capability`)

One view over `tool` (toolbox catalog + policy + runtime gate), `skill`
(bundled → plugin → user) and `model` (modelview) descriptors with `source`,
`policy`, `available` and `reason`, plus environment `facts` (browser, object
storage readiness, counts). It is recomputed on every `Load` (no cross-request
cache), so provider/model/plugin/storage changes take effect on the next call.
CLI: `vivat capabilities ls|show`; HTTP: `GET /api/capabilities`; future
`contributes.tools` / MCP tools only add a provider.

### 2. Agent definitions (`internal/agentspec`)

Declarative files `$VIVAT_HOME/agents/<id>.json` (or `--agent ./file.json`):

```jsonc
{
  "id": "editor", "extends": "default", "surface": "video-editor",
  "model": {"provider": "", "model": ""},
  "tools":  {"packs": [], "include": [], "exclude": []},
  "skills": {"include": [], "exclude": [], "preload": []},
  "instructions": "…",
  "limits": {"maxSteps": 30, "maxCost": 0, "contextBudgetTokens": 60000,
             "toolTimeoutSec": 1800, "stepTimeoutSec": 0},
  "policy": {"spend": "deny", "write": "ask"}
}
```

- `extends` is single inheritance (depth ≤ 8, cycles rejected; unset fields
  inherit, `tools`/`skills` blocks replace, `instructions` append, `limits` and
  `policy` merge per field). Unknown JSON fields are rejected.
- Builtins: `default` (all-round, platform default packs, full skill catalog,
  ask/ask), `editor` (timeline/project/assets/models/recording/video/image,
  `spend: deny`, `write: ask`, preloads `timeline-editing`), `analyst`
  (understand/ask/recording/asset/models, `spend: ask`, `write: deny`).
  A user file overrides a builtin of the same id.
- `Resolve` layers, each narrowing: inventory → `config.Tools.Disabled` + runtime
  gate → ceiling (entry-bound surface / `spec.surface` / platform default packs)
  → `spec.tools` (packs ∩ ceiling + include − exclude) → builtin agent tools
  (the `skill` tool is restricted to the selected skills) → explicit run
  overrides (limits; model within the surface allowlist). Unknown names are hard
  errors; capabilities that exist but are unavailable are filtered with a
  warning and reason. A bound surface cannot be widened/swapped by a spec.
- `policy: spend|write = deny` refuses those kinds before the approver; `--yes`
  cannot override it.
- `tools` semantics: an `exclude`-only block starts from the ceiling set and
  subtracts; when **no surface is bound** an explicit `tools.include` may also
  add any inventory tool (e.g. a plugin-contributed tool) beyond the platform
  default packs; a bound surface always remains the ceiling.
- `vivat agents ls|show|new|explain|rm`; HTTP `GET /api/agent/agents` and
  `GET /api/agent/agents/<id>[/explain]`. `explain` reports composition, warnings,
  environment facts and scoped-skill → matched-model mapping (only skills that
  are part of the composition are reported as matched).

### 3. Execution plane contract (`internal/agent`)

`Definition` is immutable and carries everything a run needs: tools
(`ToolBinding` with schema/classify/execute), driver model, `Limits`, `Policy`,
`PromptConfig`, a `ModelFunc` closure (built over the surface-narrowed config),
and an optional `Scope(ctx)` wrapper. `agent.Run(ctx, Options{Session,
Definition, Approver, Emit, Chat?, FixedPrompt?}, prompt)` no longer reads
config, `surface.Active()`, `mcp.BuildHandlers()` or `skill.List()`.
`agent` no longer imports `config`, `mcp`, `surface`, `protocol` or `skill`.
Builtin tools are constructed through `agent.BuiltinTools(BuiltinOptions)`.
The model caller uses `agentllm.ChatTarget(ctx, cfg, provider, model, req)` so it
never consults the process-global surface either.

### 4. Session composition record

Sessions are append-only; a `type:"composition"` entry records
`{spec, source, digest, surface, provider, model, tools, skills, preloaded,
promptDigest, limits, policy}`. The first turn writes it; later turns append
only when the digest changes. On resume without explicit `--agent/--surface/
--provider/--model`, the recorded spec/surface/model are re-resolved against
the current config (no silent model switch: a removed model is a clear error).

### 5. Context-scoped surface

`surface.WithContext(ctx, name)` / `ActiveCtx` / `LoadCtx` /
`ConfigWritesAllowedCtx`: the context scope wins over the process binding and
never mutates it. The 11 `internal/mcp` handler call sites use the ctx variants,
and `Definition.Scope` wraps each tool execution context with the composition's
ceiling surface. The server no longer binds the process-global surface around
agent runs, so different agent definitions (and a bound `vivat serve --surface`)
run concurrently without crossing scopes.

### 6. Scoped skills for model/provider-specific usage

- Frontmatter adds `appliesTo` (`protocols`/`models`/`providers`/
  `capabilities`/`modes`, case-insensitive globs; empty dimension = any,
  declared dimensions AND) and `requires` (`object-storage`/`public-url`/
  `browser`). Priority: user > plugin > bundled.
- One short skill per protocol/mode family, sections per scenario; the manifest
  `documentation` stays the protocol reference. Bundled: `seed-audio-1-5`
  (T2A/TA2A/TI2A/video_ref, prompt rules, limits), `seed-audio-dubbing`
  (requires public-url), `seed-audio-separate`, `doubao-tts`, `seedream`,
  `seedance` (`volcengine-ark-seedance` / `-25`).
- Plugins can contribute skills declaratively: `contributes.skills`
  (`name`, `description`, `whenToUse`, `path`, `appliesTo`, `requires`), with
  `plugin validate/pack/add` checking the file exists, ≤16 KB, safe path and
  known `appliesTo.protocols`. Plugin skills ship with the plugin.
- `modelview.Model` gains `usageSkills` (scoped skills matching the model),
  `mediaTransports` (resolved per media kind, honouring `providers.<id>.transport`),
  `publicUrlMaterialization` (from `materialize.Status(cfg)`, no index load) and
  `limitations` (e.g. local video refs need a public URL or `storage.oss`).
  `vivat models list` / `vivat_models` / `/api/models` expose them.
- Agent skill catalog = generic skills + scoped skills matching a configured,
  in-scope model (explicit `skills.include` overrides, with a warning when no
  configured model matches); preloaded skills move from the catalog into the
  prompt body; the `skill` tool is limited to the selected set.
- External `skill.MarkdownFor(home)` shrinks to core rules/workflow plus an
  auto-generated model/provider skill index; the hardcoded Seed Audio/dubbing
  prose is removed (it now lives only in the scoped skills).

### 7. Model exposure and parameter hints

- Tool models (generation/understanding/processing) are chosen per call by the
  agent (`capability` + `provider/model` or `role`), constrained by the surface
  allowlist and guided by `vivat_models` (`protocolParams`, `modes`,
  `mediaTransports`, `limitations`, `usageSkills`).
- The driver (text) model is fixed per prompt turn and switched only by the
  control plane (CLI `--provider/--model`, REPL `/model`, spec `model`, HTTP
  body); switches are recorded in the composition.
- `protocol.Parameter` gains optional `arg` (where to pass the value at the tool
  layer: top-level field, `provider_options.<ns>.<key>`, `extra.<key>`);
  `ManifestMode` gains optional `label`/`description`. Seed Audio's manifest
  annotates its parameters and four modes.
- `gen.ResolveTarget` now enforces a non-empty `providers.<id>.models` list for
  explicit targets too (empty list = any model accepted).

## Non-goals / deferred

- No Cordis-style full pluginization, dynamic code plugins, external MCP client,
  shell/bash tool, multi-agent or subagent.
- No provider-level defaults for arbitrary protocol fields beyond the typed
  `requestDefaults` fields (`aspectRatio/resolution/quality/duration/count/
  generateAudio/timeoutSeconds/providerOptions/extra`); unknown request-shaping
  knobs still go through `providerOptions`/`extra`.
- Skill catalog scanning is intentionally not cached across calls: plugin add /
  remove and skill-file edits take effect on the next load.
- WebUI agent selector is present on the Agent page and the NLE sidebar; a
  separate capabilities browser UI is deferred (CLI/HTTP exist).

## Additions (same day): closing the loop

### Provider request defaults

`config.Provider.RequestDefaults` (JSON `providers.<id>.requestDefaults`) adds
the provider layer of the defaults chain: manifest expression default <
provider request defaults < surface/model selection < explicit call arguments.
Fields: `aspectRatio`, `resolution`, `quality`, `duration`, `count`,
`generateAudio` (tri-state pointer), `timeoutSeconds`, `providerOptions`
(namespaced maps) and `extra` (recursive map merge). `gen.ApplyRequestDefaults`
fills only unset fields, deep-copies defaults (the config is never mutated
through a request) and runs at the top of `gen.Run`, and in the MCP/CLI
generation paths before `ReserveIdempotency`, so dry-run plans, idempotency keys
and background helpers all see the merged request. Set it with
`vivat config set providers.<id>.requestDefaults '{...}'`; provider views show
it. Explicit arguments always win.

### Plugin-contributed tools (`contributes.tools`)

Declarative tools in a plugin manifest wrap a **builtin** base tool:
`{name, pack?, title?, description?, policy?, baseTool, fixed?, map?, inputSchema?}`.
`fixed` arguments are deep-copied and overlaid by caller arguments mapped via
`map` (caller key → dotted path in the base tool's arguments, e.g.
`extra.audioVoice`; an empty map passes caller args through). Constraints:
`name` snake_case, unique, not colliding with a builtin; `baseTool` must be a
builtin tool; `policy` may only equal the base tool's policy kind (a spend
wrapper cannot claim read) so approvals and budgets cannot be relaxed; map
paths are safe dotted identifiers; `inputSchema.type` must be `object`.
`plugin validate/pack/add` enforce all of this; plugins may contribute skills
only, tools only, or both (provider-less manifests are valid).

Inventory and execution: `toolbox.Catalog()` merges valid contributed tools
(`source: "plugin"`, virtual pack `plugin:<id>` or the declared `pack`);
`PolicyOf` returns their policy; `Resolve` recognises the `plugin:<id>` pack and
direct tool names, but default packs (`all`) never include plugin tools
(explicit opt-in through a surface `tools.include` or an agent spec
`tools.include`). `mcp.BuildHandlers` / `BuildContentHandlers` wrap the base
handler (including rich content blocks), so CLI, MCP, HTTP `/api/tool` and the
built-in agent all dispatch contributed tools through one path. Budget
injection and dry-run detection follow the base tool (`IsGenerateTool`), so a
`vivat_generate` wrapper is still gated by `max_cost`/approval.

### WebUI selector

`web/src/pages/Agent.tsx` (options panel) and `web/src/nle/AgentSidebar.tsx`
load `GET /api/agent/agents` and send `agent` on `POST /api/agent/run`
(persisted in localStorage; the Agent page defaults to “session / default”, the
NLE sidebar defaults to `editor`); the embedded dist was rebuilt.

### Shared helpers

`skill.MatchingScoped` unifies scoped-skill matching in modelview, agentspec
selection and explain; `skill.MarkdownFor(home)` already renders the index;
`agentllm.ChatTarget` keeps model calls independent of the process surface.
