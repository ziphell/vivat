# 0021 — `vivat_story` MCP tool and the story pack

Status: **implemented (2026-12-25)** — toolbox `story` pack + `vivat_story` MCP handler
(`internal/mcp/story.go`) + policy classification. A WebUI story page is deferred (the
embedded WebUI dist is being modified by concurrent work).

## Context

- The story document family (0016–0020) is reachable from the CLI (`vivat story …`).
  Agents reach vivat through MCP, whose default surface is the `core` pack — without a
  tool here the whole story workflow is invisible to them.
- One tool keeps the JSON-RPC surface small, mirroring the CLI group: `vivat_story`
  with an `action` enum covering documents, narrative devices and the IP kernel.

## Decision

1. **Toolbox:** new core pack `story` = `{vivat_story}`; `story` joins the composite packs
   `core`, `video-editor` and `all` (mcp default `core` now exposes 14 tools; `all` 16
   with browser). Schema: `action` (required) +
   `path, name, form, force, ops, expected_revision, dry_run, scene, character, out,
   width, height, fps, shot_seconds, device, params, category`.
2. **Policy:** default `KindWrite`; read-only actions (`show`, `check`, `pov`, `devices`,
   `device`, `kernel_show`, `kernel_check`) are `KindRead`.
3. **Handler `handleStory`** (`internal/mcp/story.go`, payload format `vivat.mcp-story@1`):
   - documents: `create` (name/form/force), `show`, `apply` (atomic ops + revision CAS +
     dry_run; `ops` accepts an array, `{ops:[…]}`, a single op object, or a JSON string),
     `check` (report payload: `ok` is the report verdict, findings in `issues`; a failed
     check is a valid tool result, not a transport error), `pov` (scene or beat,
     optional character), `export` (form, optional out), `to_timeline` (out dir,
     width/height/fps/shot_seconds/force), `instantiate` (scene, device, params map;
     expected_revision/dry_run);
   - devices: `devices` (category filter), `device` (id);
   - kernel: `kernel_create` (name/force), `kernel_show`, `kernel_apply` (ops + CAS +
     dry_run), `kernel_check`.
   Action failures return `{"ok":false,"error":…}` with `isError:true`.
4. **Not in this rung:** WebUI story page/API; surfaces referencing the story pack
   (the `story` core pack is resolvable by name already).

## Verification

- `internal/mcp/story_test.go`: handler registered; devices/device/unknown action;
  document flow — create (duplicate without force fails), apply ledger ops + stale
  revision conflict, clean check, POV packet excludes the secret for Mo and includes it
  for Lin, leak mentions → check `ok:false` + `knowledge_leak` (still `isError:false`),
  fix clears it, export script contains the heading/dialogue, instantiate foreshadow
  with params, to_timeline writes index.tlml.html with captions/duration; kernel flow —
  kernel_create/apply/check/show, anchored script check reports `kernel: ip.xml`,
  unknown kernel event fails check.
- `internal/toolbox/toolbox_test.go` (core tools 14), `internal/mcp/server_test.go`
  (core pack lists 14 tools), `internal/cli/cli_test.go` (tools counts 13/15 without
  browser, 14/16 with), `internal/skill/skill_test.go` (SKILL.md mentions
  `vivat_story`).
- `go test ./...`.
