# 0009 — Surfaces: named exposure for the tool and model plane

Status: **proposed** (2026-12-21).

## Context

The supply side is unbounded. Protocol manifests exist as 123+ bundled plugins plus runtime
`.yingce-plugin` packages under `$VIVAT_HOME/plugins`; tool definitions are moving the same
way (`contributes.tools` in a plugin package, host-side declarative recipes or external MCP
servers). Every installed plugin widens what vivat *can* do.

The exposure side must converge. Today the only convergence controls are global or
per-platform:

- `internal/toolbox`: `corePacks` / `compositePacks` / `DefaultPlatformPacks` — one global
  pack table, `Resolve(packs, disabled)` and `ResolveAvailable` (capability `Gate`).
- `config.Tools`: `PlatformPacks` keyed by `cli | mcp | webui`, global `Disabled`, global
  `AllowConfig`.
- `vivat mcp --pack / --tools` — an ephemeral intersection on the command line, not a named
  reusable unit and not carried into the installed MCP client config.
- Model side: `Provider.Models` allowlist (per provider instance) and `Models.Defaults /
  Aliases / Capabilities` — no way to say "this entry point may use these providers and
  models".

What is missing is a **named, persisted, bindable exposure unit** — the gateway-key idea:
a key binds which upstream channels and models it can route to, without holding the
upstream credentials. An agent that only has `vivat mcp` doesn't need 12 tools and 123
protocols; it needs a decisive, small surface.

Naming: `surface` (vivat's own term — ADR 0005 "the surface exposed to agents",
CHANGELOG "Tool surface & MCP"). `pack` already means a reusable tool grouping, `channel`
already means a provider instance (影策 "channel"), `profile` implies switching whole
configurations, `scope` is the run-time `Scope` predicate. A surface *references* packs; it
does not replace them.

## Decision

### 1. A surface is a named exposure preset

Persisted in `config.json` under `surfaces`. It is a **narrowing view** over the inventory
(builtin tools, plugin-contributed tools, configured providers): it can only filter, never
add capability. It holds **no secrets** — model entries reference provider instance ids;
API keys stay in `providers`.

```jsonc
// ~/.vivat/config.json
"surfaces": {
  "video-editor": {
    "description": "video editing agent",           // one line, shown by `surface list`
    "tools": {
      "packs":   ["video-editor"],                  // core/composite packs (incl. plugin packs)
      "include": ["vivat_generate"],                // tool names added on top of the packs
      "exclude": ["vivat_config", "vivat_doctor"]   // subtracted last
    },
    "models": {
      "providers": ["ark-main", "deepseek"],        // provider instance ids
      "allow":     ["seedream-5-lite", "seedance-*", "deepseek-chat"],
      "defaults":  { "text": "deepseek-chat", "image": "ark-main/seedream-5-lite" }
    },
    "policy": {
      "allowConfig": false,
      "maxSchemaBytes": 20000
    }
  }
}
```

Semantics:

- `tools.packs` / `include` / `exclude` — pack expansion via existing `toolbox.Resolve`
  (`include` may name any tool; `exclude` wins over everything).
- `models.providers` — omitted = all configured providers; present = intersection.
  A surface cannot reference a provider that is not configured.
- `models.allow` — glob patterns matched against `<provider>/<model>` and `<model>`
  (omitted = any model of the allowed providers). Provider-level `Provider.Models`
  allowlists still apply (intersection).
- `models.defaults` — per-capability defaults that **override** `Models.Defaults` when the
  surface is bound. `Models.Aliases` still expand; an alias pointing outside the surface is
  rejected after expansion.
- `policy.allowConfig` — optional override that can only narrow: effective = global
  `Tools.AllowConfig` AND (`policy.allowConfig` if set, else true). A surface can switch
  config editing off, never on; `vivat_config` is advertised/callable only when effective
  is true.
- `policy.maxSchemaBytes` — optional budget: `toolbox.SchemaBytes` sum of the resolved
  tool set. Exceeding is a resolve error (`surface "…" advertises 25310 bytes of tool
  schema, over maxSchemaBytes 20000 — narrow packs/include`).

A surface is valid config even if a referenced plugin pack is not installed *yet*? No:
`surface set` validates against the current catalog and errors on unknown packs/tools;
`surface resolve` and entry binding re-validate, so a plugin removed later fails loudly
with the surface name and the missing name.

### 2. Layered resolution — every layer only narrows

Tool set for a bound entry:

```
inventory (builtin catalog + plugin contributes.tools + future MCP tools)
  → pack expansion           toolbox.Resolve
  → surface.tools            packs + include − exclude
  → entry flags              --pack / --tools   (intersection)
  → config.Tools.Disabled    (global subtract)
  → runtime Gate             browser capability etc.
```

Model resolution for a bound entry: narrow a *view* of `config.Config` before
`gen.ResolveTarget(cfg, capability, providerFlag, modelFlag)`:

1. `cfg.Providers` restricted to `models.providers`;
2. `cfg.Models.Defaults` overlaid by `models.defaults`;
3. `ResolveTarget` runs unchanged (aliases, `<provider>/<model>`, unambiguous bare model);
4. post-resolution allow check against `models.allow`; failures name the surface and the
   allowed set:
   - `provider "ark-backup" is not allowed by surface "video-editor" (allowed: ark-main, deepseek)`
   - `model "seedance-pro" is not allowed by surface "video-editor" (allowed: seedream-5-lite, seedance-*, deepseek-chat)`

No surface bound (`--surface` absent, `VIVAT_SURFACE` unset) → behavior is exactly today's:
`PlatformPacks` → `DefaultPlatformPacks`, `Models.Defaults`, global `Disabled`/`AllowConfig`.

### 3. Binding is an authorization boundary, not a listing filter

The surface is enforced at every entry point that moves a call, not only when advertising:

| Entry | Bound by | Enforcement |
| --- | --- | --- |
| `vivat mcp` | `--surface <name>` | `tools/list` = exposed set only; `tools/call` for a non-exposed tool is refused; handlers receive the narrowed config view |
| `vivat serve` (WebUI `/api/*`) | `vivat serve --surface <name>` (later: token ↔ surface) | `/api/tools`, `/api/models` filtered; `/api/generate` etc. use the narrowed view |
| CLI (`gen`, `understand`, `ask`, `timeline`, …) | `--surface <name>` global flag or `VIVAT_SURFACE=<name>` | tool/model checks use the narrowed view; unbound = legacy |
| `vivat_config` tool | surface `policy.allowConfig` | provider/config mutation is refused when the bound surface disallows it |

Tool refusal is explicit in the local single-user product (better for agents debugging):
`tool "vivat_image" is not exposed by surface "video-editor" — run \`vivat surface show video-editor\``.
If `serve` later becomes multi-tenant, the remote refusal becomes an unknown-tool error (no
existence leak); the binding layer is the same.

Precedence of binding: explicit CLI flag > `VIVAT_SURFACE` env > none (legacy defaults).
`--pack` / `--tools` remain and intersect with the bound surface (they can never widen it).

### 4. Schema projection (parameter-level convergence)

Same tool definition, projected per bound surface — not a tool variant per scenario:

- `vivat_models` / `/api/models` list only the providers and models the surface allows,
  and show the surface's defaults.
- The `provider` / `model` / `*_provider` parameter descriptions of projected tools get a
  deterministic suffix naming the allowed providers/models and the surface default, e.g.
  `allowed: ark-main, deepseek; default image model: ark-main/seedream-5-lite`.
- Ordering stays catalog order; projection is deterministic so prompt caches hold.
- No enum rewrite of `provider`/`model` (model ids are open-ended per protocol); the
  enforcement check remains the authority.

### 5. CLI — agent-first, JSON everywhere

```
vivat surface list [--json]
vivat surface show <name> [--json]            # definition
vivat surface resolve <name> [--json]         # what it exposes right now: tools, bytes, models, gates
vivat surface set  <name> [--packs a,b] [--tools x,y] [--providers p,q]
                  [--models "seedream-5-lite,seedance-*"] [--default cap=target ...]
                  [--allow-config=true|false] [--max-schema-bytes n] [--description "…"] [--json]
vivat surface rm <name> [--json]
vivat tools ls --surface <name> [--json]      # existing command gains the flag
vivat mcp --surface <name> ...                # bind; --install <client> writes it into the client config line
vivat serve --surface <name>
vivat gen ... --surface <name>                # global flag (also VIVAT_SURFACE)
```

- `surface set` is an idempotent upsert; `--packs` etc. replace that field; omitted flags
  keep existing values on an update.
- JSON envelopes: `vivat.cli-surface@1` for list/show/set/rm, `vivat.cli-surface-resolve@1`
  for resolve (includes `bytes`, `maxSchemaBytes`, `tools[]` with `source` and `enabled`,
  `models`, `policy`).
- Help first line is the definition agents learn from:
  `surface — named exposure preset: which tools, models and policies an entry point may use.`
- `--install claude --surface video-editor` writes `["mcp", "--surface", "video-editor"]`
  into the client config — the surface becomes the client's permanent binding (the "key"
  lands in the client, not in every invocation).
- Errors carry the way out: unknown surface → `unknown surface "x" (see vivat surface list)`;
  budget over → the narrow suggestion; unknown pack → `unknown pack "acme-upscale" —
  install the plugin or run vivat tools packs`.

### 6. Plugin tools & surfaces

- Plugins (protocol or tool) only contribute to the **inventory**. Installing a plugin
  never widens any surface or default: plugin-declared packs are never members of `core`,
  `image-studio`, `video-editor`, `all`.
- A surface is the opt-in: `--packs acme-upscale` (or `include: ["acme_upscale"]`).
- `vivat tools ls` marks plugin-contributed tools `source: plugin` (builtin = `builtin`),
  matching `protocol show` `source`.

## Implementation

New package `internal/surface`:

- types mirroring config (`config.Surface` + `SurfaceTools` / `SurfaceModels` /
  `SurfacePolicy` in `internal/config`), validation and JSON round-trip;
- `Resolve(cfg, name, caps)` → `Resolved{Tools []toolbox.Tool, Bytes int, Models, Policy}`;
- `NarrowConfig(cfg, name)` → `*config.Config` view (providers filtered, defaults overlaid)
  plus `CheckTarget(provider, model)` used after `gen.ResolveTarget`;
- `Active(cfg, flag)` — binding precedence (flag > `VIVAT_SURFACE` > none).

Touch points:

- `internal/config/config.go` — `Surfaces map[string]Surface`; load-time validation.
- `internal/toolbox` — `ResolveSurface` helper / `Source` on `Tool`; keep `Resolve` intact.
- `internal/gen/gen.go` — `ResolveTarget` gains a target check (or a `TargetPolicy` param)
  so every caller (CLI gen / ask / understand, MCP handlers, server `/api/generate`) gets
  the same enforcement; the narrowed view is passed where the cfg is already threaded.
- `internal/cli/mcp.go` — `--surface`; `--install` embeds it; dispatch check before handler.
- `internal/mcp/server.go` / `handlers.go` — expose only `Resolved.Tools`; refuse others;
  handlers use the narrowed cfg; `vivat_models` filtered; `vivat_config` per policy.
- `internal/cli/tools.go` — `--surface` on `ls`, plus `size`/`packs` awareness.
- `internal/cli/cli.go` — `surface` command group, global `--surface`, help text,
  `VIVAT_SURFACE`; `internal/cli/surface.go`.
- `internal/server/server.go` — `Options{Surface}`; `handleTools`, `handleModels`,
  `handleGenerate`, `WebuiPacks` use the resolved surface.
- Tests: config validation, precedence/narrowing (surface + `--pack` intersection),
  model allow/deny + defaults overlay + alias rejection, budget error, MCP list/call,
  CLI surface lifecycle, JSON envelopes; `go vet` / full suite.

Suggested order:

1. config + `internal/surface` + CLI `surface list/show/set/rm/resolve` + `tools ls --surface`
   (no behavior change anywhere else yet);
2. binding in `vivat mcp` (tools + models + dispatch refusal) and CLI global flag/env;
3. schema projection (`vivat_models` filter, parameter description suffix) and budget;
4. `vivat serve --surface`; error-message polish; projection parity with dsh-style
   per-scope `projectToolSchema`.

## Consequences

- The inventory can grow without bound (protocols, plugin tools, MCP) while every entry
  point stays small, cheap in prompt tokens and hard to misuse; `maxSchemaBytes` turns
  token cost into a validation gate.
- `Tools.PlatformPacks` / `Tools.Disabled` / `Tools.AllowConfig` keep working as implicit
  defaults; existing configs and flags are unchanged. No surface name is reserved; `default`
  is not special.
- Surface is **not** a credential and not a security boundary in the local single-user
  product; it is a stability, cost and misuse boundary that becomes an authorization
  boundary when `serve` binds a token to a surface.
- Out of scope for v1: per-surface credentials or provider overrides (a surface only
  references provider ids), rate limits / spend caps (can later layer onto ADR 0008 price
  packs), `policy.readOnly` (needs tool policy metadata from `contributes.tools` — tool
  Kind/approval — rather than a name table), per-surface storage buckets, extra config files.
- Open: whether `surface set` should accept names of not-yet-installed plugin packs (kept
  strict above: error; a surface is written after the plugin is added), and whether the
  global `Disabled` list should move into a synthesized `default` surface later.
