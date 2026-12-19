// Package skill renders vivat's agent-facing SKILL.md.
package skill

import (
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/version"
)

// Markdown returns the official vivat skill document (Claude Code compatible
// frontmatter + usage guidance). Backticks are written as « in the template
// and replaced at the end so the raw string stays readable.
func Markdown() string {
	md := fmt.Sprintf(`---
name: vivat
description: Generate, inspect and manage multimodal media with vivat — image, video, audio and transcription through configured providers, a local content-addressed asset library, and an MCP server. Use when the task involves generating or reusing media, inspecting assets/jobs, or configuring providers.
---

# vivat — multimodal media CLI for agents

vivat hides provider API differences (manifest-driven protocols for ~120 providers) behind one CLI and an MCP server, and turns every input/output into a reusable asset referenced by short id.

Version: %s

## Core rules

- **Assets are the currency.** Every generated result is stored locally and returned as «asset_<sha…>». Pass assets to later calls as «asset:<id>» — never paste URLs, base64 blobs, or file bytes into prompts or tool arguments.
- **Model identity is «<provider>/<model>»** (e.g. «ark-main/seedream-5-lite»). A bare model name only works when unambiguous.
- **Secrets stay out of arguments.** Prefer «--key-env <VAR>» (or MCP «key_env») over a literal key; vivat never echoes keys.
- **Dry-run first when guessing.** «vivat gen … --dry-run» prints the planned request (URL, summarized body) without sending anything.

## Shell usage

«««bash
vivat status                                   # what is configured
vivat provider add ark-main --protocol volcengine-ark-video --key-env ARK_API_KEY --model seedream-5-lite
vivat provider test ark-main                   # protocol / credential / baseUrl checks
vivat models list --json                       # configured models: <provider>/<model>

vivat gen image --provider ark-main --model seedream-5-lite --prompt "a cat" --json
vivat gen video --model ark-main/seedance-2.5 --prompt "..." --image-ref asset:<id> --dry-run

vivat task list --json                         # generation jobs
vivat asset list --json                        # local asset library
vivat asset get asset_<id> --out out.png
«««

Every command supports «--json» (stable «vivat.cli-*@1» envelopes) and stable exit codes:
0 ok · 1 error · 2 usage · 3 auth · 4 approval · 5 timeout · 6 capability missing.

## MCP usage

Attach vivat to an agent over stdio MCP (default pack «core»: generate / task / asset / models):

«««bash
vivat mcp --print-config claude     # JSON snippet (also codex / cursor / json)
vivat mcp --install claude          # write the client config for you
vivat mcp --pack all                # expose every tool (adds config, doctor)
vivat mcp --list-tools              # what would be exposed
«««

MCP tools: «vivat_generate», «vivat_task», «vivat_asset», «vivat_models» (core);
«vivat_config» (provider list/show/test/add/remove — writes need tools.allowConfig=true),
«vivat_doctor» (all pack).

## Progressive disclosure

- L0 (cheap): «vivat models list --json», «vivat tools ls --json».
- L1 (help): «vivat gen image -h», «vivat tools packs --json».
- L2 (contract): «vivat protocol show <id> --json» (parameters, requiresPublicUrl, docs length),
  «vivat config show --json» (redacted).

## Workflows

1. **Generate an image**: pick a «<provider>/<model>» from «vivat models list» →
   «vivat gen image --model <provider>/<model> --prompt "…" --json» → read «assets[0].id».
2. **Image-to-video**: «vivat gen video --image-ref asset:<id> --prompt "…"».
3. **Reuse / inspect**: «vivat asset show asset_<id> --json», «vivat task show <job>».

## Pitfalls

- «ambiguous model …»: prefix the provider («<provider>/<model>») or set «models.defaults.<capability>».
- Provider not configured: «vivat provider add <id> --protocol <protocol> --key-env <VAR> --model <m>».
- Some protocols require a public media URL («requiresPublicUrl»); most accept inline data URLs from local files or assets.
- When a command fails, read stderr / the «--json» «error» field; do not retry billed generation blindly.
`, version.Version)
	return strings.ReplaceAll(md, "«", "`")
}
