# 0010 — Embedded media agent (CLI-first)

Status: **accepted** (2026-12-22).

## Context

vivat has the parts of an agent but no loop: the protocol engine already declares
tool-capable text (`protocol.AgentAdapter`, `agent`/`agentResponse` in 121 manifests,
inherited unused), the toolbox carries 12 JSON-schema tools with shared MCP handlers
(also served at `POST /api/tool/<name>`), sessions/threads/assets/jobs are files under
`$VIVAT_HOME`, and pricing quotes/budget gates exist. Users without an external agent
could only drive multi-step media workflows (generate → understand → transcribe →
subtitle → timeline → export) one call at a time.

## Decision

1. **A small built-in media agent loop** (`internal/agent` + `internal/agentllm`),
   borrowing from Hermes Agent and Pi, with the bounded/evidence ideas from artemis.
   One core serves the CLI (`vivat agent`) and later the WebUI Agent page.
2. **CLI first**: `vivat agent [prompt...]` one-shot or interactive REPL
   (`/help /new /resume /session /tree /fork /clone /model /skills /skill:<name> /memory
   /reload /quit`), flags `--session/--resume/--new`, `--provider/--model`,
   `--max-steps` (default 30), `--max-cost`, `--timeout`, `--step-timeout`, `--yes`,
   `--json` (NDJSON events + final `vivat.cli-agent@1` envelope), `--quiet`.
3. **Tool surface is closed** — only vivat's own toolbox (filtered by surface /
   pack / capability gate, classified by `toolbox.Policy`: read / local / write /
   spend) plus a few built-in agent tools: `memory`, `skill`, `note`,
   `session_search`, `report`. No external MCP client, no shell/bash, no
   `vivat_agent` MCP tool.
4. **Everything is files under `$VIVAT_HOME`** — no project concept, no named profiles:
   - `sessions/<id>.jsonl` — append-only entries (`id`/`parentId` tree); `/tree`,
     `/fork` (new session from a prefix), `/clone`; `vivat session …`.
   - `MEMORY.md` (≤ 8000 chars) + `USER.md` (≤ 4000 chars) — injected into the prompt;
     the `memory` tool appends/replaces (limits enforced); no automatic extraction.
   - `skills/<name>/SKILL.md` (user) + embedded bundled skills (`vivat-workflow`,
     `timeline-editing`); catalog in the system prompt, body loaded on demand by the
     `skill` tool or `/skill:<name>`; `vivat skill list|show|new|print|install`.
5. **Model calls** reuse the protocol engine: canonical OpenAI-style messages/tools are
   expanded per manifest wire (`chatCompletion` / `claude` / `responses` / `gemini`),
   sent through `host.DoSpec` and parsed by `AgentAdapter.ParseAgent` into text + tool
   calls. Each manifest retains its own auth/endpoint/response mapping.
6. **Prompt stability**: the system prompt is assembled once per prompt turn (stable
   rules + skill catalog; context = memory; volatile = time/model/limits) and does not
   change mid-turn. Deterministic context management trims older tool results in the
   messages sent to the model (recent 8 stay full; `session_search` recalls details).
7. **Approvals and budget**: read/local tool calls run automatically; write and spend
   calls require confirmation (`[y/N/a]` on a TTY; `--yes` auto-approves; non-TTY
   without `--yes` denies with an explanatory tool result). `--max-cost` gates spend
   calls; the remaining budget is injected/clamped into `vivat_generate.max_cost` and
   accumulated from tool billing/quote records.
8. **Bounded**: `--max-steps` hard cap (status `max_steps`), `--max-cost`,
   `--timeout`/`--step-timeout`, context trimming, Ctrl-C interruption (session kept,
   resumable). Bounds are layered like artemis, never a single cap.
9. **Pluginization stays declarative**: future `contributes.tools` / `contributes.skills`
   in protocol manifests enter an inventory and need pack/surface opt-in; no dynamic
   code plugins, no dsh-style Cordis.

## Deferred

- WebUI Agent page + `/api/agent/*` streaming/approval endpoints and background
  `status/stop/inject` control (P2).
- Read-only verifier `--verify` (artemis Checker idea: read-only tool subset by policy,
  final-check attempts + repair quota).
- Manifest `contributes.tools` / `contributes.skills`.
- Token-level streaming output.
