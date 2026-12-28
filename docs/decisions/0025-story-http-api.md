# 0025 — HTTP story API (`/api/story/*`)

Status: **implemented (2026-12-25)** in `internal/server/story_api.go` (registered by
`Server.storyRoutes()`). Backs a future WebUI story page and scriptable HTTP clients;
no frontend changes in this rung (the WebUI dist is under concurrent work).

Later additions to the same route table: `/api/story/outline|read|grep|refs` (0038),
`/api/story/instantiate` (0035), `/api/story/shots`, `/shots/create`, `/shots/apply`,
`/shots/check`, `/shots/produce` (0042). `check` accepts `runtime_scenes=1` (0040).

## Context

- The story document family (0016–0024) has CLI (`vivat story …`) and MCP
  (`vivat_story`) surfaces; `/api/tool/vivat_story` already exists as the generic tool
  bridge. A dedicated REST group makes the WebUI story page straightforward (single
  GET for doc/source/check/pov/simulate/export/devices/kernel, POST for edits and
  projection) and keeps the same status-code conventions as the timeline API.
- All handlers wrap `internal/story` directly (same validation, CAS, XML source); the
  daemon's existing token auth / origin guards cover `/api/*`.

## Decision

1. **Routes** (registered in `server.routes()`):
   - `GET  /api/story/doc?path=` → `{ok, path, counts, document}`;
   - `GET  /api/story/source?path=` → `{ok, path, revision, source}` (raw XML);
   - `POST /api/story/create` `{path, name?, form?, force?}` → 200 / 409 if exists
     without force;
   - `POST /api/story/apply` `{path, ops, expected_revision?, dry_run?}` → ops accept
     array / `{ops:[…]}` / single op / JSON string; 409 on revision conflict (with
     `revision` + `expectedRevision`), 400 on invalid ops;
   - `GET  /api/story/check?path=` → `CheckReport` (200 even when `ok:false`);
   - `GET  /api/story/simulate?path=` → replay report (initial/final, reachable/
     unreachable, issues, steps);
   - `GET  /api/story/pov?path=&scene=&character=` → POV context packet;
   - `GET  /api/story/export?path=&form=` → `{ok, path, form, content}`;
   - `POST /api/story/to-timeline` `{path, out, width?, height?, fps?,
     shot_seconds?, refs?, force?}` → projection result (passes `BaseDir` = story dir;
     409 when the target exists without force);
   - `GET  /api/story/devices?category=` and `GET /api/story/device?id=` (404 unknown);
   - `GET  /api/story/kernel?path=`, `GET /api/story/kernel/check?path=`,
     `POST /api/story/kernel/create` `{path, name?, force?}`,
     `POST /api/story/kernel/apply` `{path, ops, expected_revision?, dry_run?}`.
2. **Conventions:** GET-only / POST-only handlers return 405 otherwise; missing
   `path`/`scene`/`id` → 400; load/parse/op errors → 400; save errors → 500; revision
   conflicts and existing targets without force → 409. JSON bodies are `{...}`
   (mirroring timeline APIs), errors are `{"error": "..."}`.
3. **Not in this rung:** WebUI story page (React + dist rebuild, deferred until the
   concurrent frontend work lands); per-endpoint surface policy beyond the daemon token.

## Verification

- `internal/server/story_api_test.go`:
  - `TestStoryAPI`: method guard, create/duplicate/force, apply + CAS conflict,
    doc/counts, source XML, check, POV for Mo (1 known fact) and Lin (secret present) +
    unknown scene 400, leak check `ok:false` + `knowledge_leak`, simulate (steps) and
    unmet flag (`ok:false`, unreachable 1), export script heading, devices category
    filter, device foreshadow + unknown 404, to-timeline result + overwrite 409 + force.
  - `TestStoryKernelAPI`: kernel create/apply/conflict/show/check, script in the same
    dir anchored check reports `kernel: ip.xml` and `ok:true`.
- `go test ./...`.
