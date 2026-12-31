// Package cli implements the vivat command line client.
//
// The CLI is a thin client over the daemon; commands that are purely local
// (version, help, protocol inspection, doctor) run in-process for now.
package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/vivat-ai/vivat/internal/renderhost"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/timefmt"
	"github.com/vivat-ai/vivat/internal/version"
)

// Exit codes are a stable contract for agents and scripts.
const (
	ExitOK         = 0
	ExitError      = 1
	ExitUsage      = 2
	ExitAuth       = 3
	ExitApproval   = 4
	ExitTimeout    = 5
	ExitCapability = 6
)

type env struct {
	out io.Writer
	err io.Writer
	// surface is the surface bound to this invocation ("" = none).
	surface string
}

// Run executes the CLI with the given arguments and returns the process exit code.
func Run(args []string) int { return run(args, os.Stdout, os.Stderr) }

func run(args []string, stdout, stderr io.Writer) (code int) {
	defer func() {
		if r := recover(); r != nil {
			if h, ok := r.(helpRequest); ok {
				fmt.Fprint(stdout, h.text)
				code = ExitOK
				return
			}
			panic(r)
		}
	}()
	args = normalizeCLIArgs(args)
	e := &env{out: stdout, err: stderr}
	if len(args) == 0 {
		printHelp(e.err)
		return ExitUsage
	}
	// --surface is a global flag: extract it from anywhere in the arguments
	// (everything after "--" is left alone).
	surfaceFlag, rest := surface.FromArgs(args)
	args = rest
	// --utc / --timezone are global too: they only change human-readable text
	// timestamps (machine output is always UTC).
	timeFlag, rest := extractTimeFlags(args)
	args = rest
	prevTime := timefmt.Snapshot()
	defer timefmt.Restore(prevTime)
	if err := applyTimePolicy(timeFlag); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(args) == 0 {
		printHelp(e.err)
		return ExitUsage
	}
	switch args[0] {
	case "-h", "--help", "help":
		printHelp(e.out)
		return ExitOK
	case "version", "-v", "--version":
		return cmdVersion(e, args[1:])
	case "__render-host":
		// Hidden entry point for the warm render daemon (see internal/renderhost).
		return renderhost.Serve()
	}
	if name := surface.ActiveFromEnv(surfaceFlag); name != "" {
		if err := surface.Bind(name); err != nil {
			fmt.Fprintln(e.err, err)
			if surface.IsUnknownSurface(err) {
				return ExitUsage
			}
			return ExitError
		}
		e.surface = name
		defer surface.Reset()
	}
	switch args[0] {
	case "-h", "--help", "help":
		printHelp(e.out)
		return ExitOK
	case "version", "-v", "--version":
		return cmdVersion(e, args[1:])
	case "time":
		return cmdTime(e, args[1:])
	case "update":
		return cmdUpdate(e, args[1:])
	case "doctor":
		return cmdDoctor(e, args[1:])
	case "status":
		return cmdStatus(e, args[1:])
	case "init", "setup":
		return cmdInit(e, args[1:])
	case "connect", "login":
		return cmdConnect(e, args[1:])
	case "skill":
		return cmdSkill(e, args[1:])
	case "protocol":
		return cmdProtocol(e, args[1:])
	case "plugin":
		return cmdPlugin(e, args[1:])
	case "price":
		return cmdPrice(e, args[1:])
	case "provider":
		return cmdProvider(e, args[1:])
	case "config":
		return cmdConfig(e, args[1:])
	case "tools":
		return cmdTools(e, args[1:])
	case "surface":
		return cmdSurface(e, args[1:])
	case "mcp":
		return cmdMCP(e, args[1:])
	case "serve":
		return cmdServe(e, args[1:])
	case "ui":
		return cmdUI(e, args[1:])
	case "browser":
		return cmdBrowser(e, args[1:])
	case "project":
		return cmdProject(e, args[1:])
	case "timeline":
		return cmdTimeline(e, args[1:])
	case "story":
		return cmdStory(e, args[1:])
	case "motion":
		return cmdMotion(e, args[1:])
	case "storage":
		return cmdStorage(e, args[1:])
	case "cloud", "drive":
		return cmdCloud(e, args[1:])
	case "draft":
		return cmdDraft(e, args[1:])
	case "tmp":
		return cmdTmp(e, args[1:])
	case "models":
		return cmdModels(e, args[1:])
	case "voices", "voice":
		return cmdVoices(e, args[1:])
	case "gen":
		return cmdGen(e, args[1:])
	case "understand":
		return cmdUnderstand(e, args[1:])
	case "ask":
		return cmdAsk(e, args[1:])
	case "recording":
		return cmdRecording(e, args[1:])
	case "image":
		return cmdImage(e, args[1:])
	case "cutout":
		return cmdCutout(e, args[1:])
	case "asr":
		return cmdASR(e, args[1:])
	case "ocr":
		return cmdOCR(e, args[1:])
	case "embed":
		return cmdEmbed(e, args[1:])
	case "video":
		return cmdVideo(e, args[1:])
	case "task":
		return cmdTask(e, args[1:])
	case "usage":
		return cmdUsage(e, args[1:])
	case "asset":
		return cmdAsset(e, args[1:])
	case "agent":
		return cmdAgent(e, args[1:])
	case "agents":
		return cmdAgents(e, args[1:])
	case "capabilities", "capability":
		return cmdCapabilities(e, args[1:])
	case "session":
		return cmdSession(e, args[1:])
	case "memory":
		return cmdMemory(e, args[1:])
	default:
		fmt.Fprintf(e.err, "vivat: unknown command %q\n\n", args[0])
		printHelp(e.err)
		return ExitUsage
	}
}

func printHelp(w io.Writer) {
	fmt.Fprint(w, `vivat — the AI video agent CLI

Usage:
  vivat <command> [flags]

Dimensions:
  assets     explicit, durable works & references in the library (asset_<id> · asset:<id>; vivat asset ...; listed, searchable, uploadable)
  resources  reusable inputs/environments/intermediates: projects & timelines, drafts, local models/runtimes, provider config/plugins,
             scratch ($VIVAT_HOME/tmp), caches (prepared evidence, vectors), your local files — never listed as Library works
  tasks      execution records only (job_<id> / exp-<id>; vivat task ...): status, progress, cost, output refs — they own no files

Core commands:
  version [--json]          Print version information
  time [--json]             Print the CLI's now (UTC) and display time zone — for "today/yesterday" reasoning
  update [--check]          Self-update from dl.vivat-ai.com (--channel stable|next, --json)
  doctor [--json]           Check the local environment and report problems
  status [--json]           Summary of version, config, providers and the three dimensions (assets / tasks / resources)
  init [--non-interactive]  Initialize ~/.vivat and optionally configure a provider
  connect [vivat-api]      Connect a catalog provider: browser approval (or --key), verify key, import models + defaults
  config show|get|set|path  Inspect or edit the redacted local config
  skill print|install|list|show [name]|new <name>   Print/install the vivat SKILL.md for coding agents; list/show/new manage catalog skills ($VIVAT_HOME/skills + bundled)
  agent [prompt...] [--agent <id|file.json>] [--session id|--resume|--new] [--provider p --model m] [--max-steps N] [--max-cost x] [--max-cost-currency CODE] [--yes] [--json]   Built-in media agent (one-shot, or interactive REPL when no prompt)
  agents ls|show <id>|new <id> [--from id]|explain [<id|file>]|rm <id>   Agent definitions ($VIVAT_HOME/agents/*.json: tools/skills/instructions/limits/policy; built-in default, editor, analyst)
  capabilities ls|show <name> [--kind tool|skill|model] [--available] [--for <provider>://<model>] [--json]   Discover tools, skills and configured models with source, policy, availability and reasons
  session list|show|tree|resume|fork|clone|rm   Inspect and branch local agent sessions ($VIVAT_HOME/sessions)
  memory show|edit|append|clear [--user]   Inspect or edit agent memory files (MEMORY.md / USER.md)
  protocol list|show <id>   Inspect generation protocols (bundled + $VIVAT_HOME/plugins); list filters: --capability --kind --provider --vendor --search --requires-public-url --by-provider
  plugin list|add|remove    Manage runtime protocol plugins (add a .yingce-plugin or manifest.json; auto-loaded from $VIVAT_HOME/plugins)
  provider add|list|show|enable|disable|test|remove   Configure BYOK providers ("channels"); enable/disable switches a provider off locally without deleting it
  config show [--json]      Show the redacted local config
  tools ls|size|packs [--json]   Inspect the tool catalog and packs (platform: mcp|cli|webui)
  surface list|show|resolve|set|rm   Named exposure presets: which tools, models and policies an entry point may use (bind with --surface <name> or VIVAT_SURFACE)
  mcp [--pack <name>] [--surface <name>]   Run the MCP stdio server (--print-config claude|codex|cursor|json)
  browser status|path|smoke|shot|install   Resolve/probe the system Chromium, render HTML to an image, or download CfT
  project create|list|show|timeline ...|export   Manage named vivat projects ($VIVAT_HOME/projects; address by name: --project <name>, project timeline <name> ..., project export <name> ...)
  timeline create|state|apply|snapshot|storyboard|export|bake|srt|check|vocabulary|preview|probe|beats|loudness|templates|fonts|fcpxml|jianying|jianying-otio|components|subtitles <dir>|--project DIR --timeline ID   Edit a TLML timeline, render/export/bake, subtitles, validate, preview, probe/beats/loudness, templates/fonts, FCPXML, draft/OTIO
  story create|show|apply|schema|check|export <dir|script.xml> [--form script|novel|storyboard] [--expression <text>]   Edit a script-source@1 story document (scenes → beats → typed blocks: prose/action/dialogue/shot) with ops+CAS; «story schema --json» lists every op with fields/types/required/enums; check plot rules; export Fountain/novel/storyboard views
  motion list|show|scaffold|validate|test|install|remove|pack|dir   Manage global motion plugins ($VIVAT_HOME/motion/<namespace>/<name>; component.json + component.js; available to every timeline)
  storage status|gc [--dry-run]   Local usage grouped by dimension (assets / tasks / resources) + object-storage cache; gc expires objects past objectTtl and prunes old scratch runs / finished export-job records (never assets)
  cloud status|ls|push|pull|rm|trash   Cloud Drive: private cloud library for assets + project folders + sessions (content-addressed blobs + CAS manifests; rm moves cloud items to a 30-day trash; needs storage.vivat / vivat-api credentials)
  draft init|show|add|pick|rm [dir]   Optional draft.json manifest in a working directory (items reference asset/job ids or a timeline; no global project name)
  tmp [--root]              Create a scratch run directory under $VIVAT_HOME/tmp (or $VIVAT_TMP); expendable, removed by storage gc
  serve [--addr host:port]  Start the local daemon (HTTP API + embedded WebUI; --background/--status/--stop manage it)
  ui [--port N]             Same as serve, and open the WebUI in the browser
  models list [--full|--brief] [--all] [--json] | enable|disable <provider>://<model>  List models on configured providers (compact default; --all includes locally disabled entries; enable/disable switches a model locally without removing it)
  voices [list] [--family tts-2.0|tts-3.0] [--search <text>]   List preset Doubao TTS voice ids
  gen image|video|audio|transcription|text [flags]  Generate media (text: chat / multimodal understanding; transcription: ASR → text + SRT assets, --format both|text|srt, --srt file; video dubbing: --video-ref + --srt-ref; --background returns a job id immediately)
  task list|show|wait|resume|cancel|prune   Tasks = execution records (generation, transcription, export, index; --kind all|generate|export|index, --status, --provider, --model, --capability, --limit): status/stage/progress/output refs/cost; wait blocks until finished; resume keeps polling the recorded remote task; cancel stops it (index syncs stop cooperatively); prune removes finished task records older than --older-than (default 7d); tasks own no files
  understand <media> [prompt...]   High-level media understanding: probe + sampled frames + ASR + vision analysis (default: structured replication plan)
  ask <prompt...> [--thread <handle>]   Ask a secondary text/vision model over text files + images; answers carry a thread handle for follow-ups
  recording probe|frames|analyze|sheet|beats|loudness <media>   Inspect source media: metadata, frames, measured picture-change analysis, contact sheet, beat analysis, loudness measurement (independent of understand); legacy aliases: audio, mute (prefer vivat video extract-audio / mute)
  image info|resize|thumbnail|crop|rotate|convert|cutout <ref>   Local image inspection/transforms and dedicated background removal (cutout: local BiRefNet-lite model when installed, else online --action cutout); outputs are scratch files by default (--out writes a file only; --save stores library assets)
  cutout install|models|remove|config   Manage the cutout feature: install the local model (+ WASM runtime), list/remove models, show/set cutout config (vivat cutout <ref> is an alias of vivat image cutout <ref>)
  asr install|status|remove   Built-in local ASR (SenseVoice-Small int8 + Silero VAD, runs in the render host): install/status/remove; once installed it is the default transcription model (cloud via models.defaults.transcription)
  ocr <video|image|asset>|install|status|remove   Local PP-OCRv6 hard-subtitle / visible-text OCR (install models with 'vivat ocr install'; draft SRT by default, --out file, --save library subtitle asset; cues are indexed as engine=ocr transcripts alongside ASR engine=asr)
  embed install|status|remove   Built-in local embedding model (EmbeddingGemma 2 q4 text+vision, WebGPU in the render host): download/status/remove (installing never builds the index)
  embed index [--videos] [--video <asset|name>] [--video-sampling timeline|changes|auto] [--video-frames N]   Explicitly build/sync the local semantic index (explicit by default; opt-in embed.autoIndex for auto syncs; --videos samples 1 fps + tail frame, capped at 12 frames per video)
  embed query|text|image|search   Embed text/image or run semantic search (alias of vivat asset search; --image for 以图搜图, --hybrid/--min-score)
  video probe|trim|split|compress|crop|mute|extract-audio <media>   Single-file media transforms: trim/split (lossless packet copy by default), compress, crop, mute, extract-audio; outputs are scratch files by default (--out writes a file only; --save stores library assets)
  asset ls|search|show|get|add|delete|url|index   Asset library — explicit works & references only: ls (keyword filter/paging), search (semantic: query or --image, --kind/--min-score/--hybrid), show/get, add, delete (also prunes vector records), url (materialize to object storage), index (explicit embedding index sync)
  price list|show|validate|add|remove|dir|test|refresh|rates|rate|currency   Manage local price packs ($VIVAT_HOME/prices) for per-job cost audit; refresh pulls the vivat-api snapshot online; rates/rate/currency manage USD-anchored exchange rates and the primary display/budget currency
  usage [--month YYYY-MM] [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--provider id] [--model id] [--json]   Sum the local job billing records (cost audit report)
  help                      Show this help

Environment:
  VIVAT_HOME              Data directory (default ~/.vivat)
  VIVAT_SURFACE           Surface bound to this invocation (same as --surface <name>)
  VIVAT_TZ                Display time zone for text output: local | utc | IANA name (e.g. Asia/Shanghai)

Global flags (anywhere on the command line):
  --utc                   Render text timestamps in UTC (default: local zone); --json is always UTC
  --timezone <zone>       Display zone for text timestamps: local | utc | IANA name (alias: --tz)

Time rules: machine output (--json, MCP) and records on disk are always UTC RFC 3339
(2026-12-29T07:00:00Z); timestamps passed to flags must carry an explicit offset
(2026-12-29T15:00:00+08:00 or 2026-12-29T07:00:00Z) — bare local times are refused.

Exit codes: 0 ok, 1 error, 2 usage, 3 auth, 4 approval, 5 timeout, 6 capability
`)
}

// splitJSON pulls the boolean --json flag out of an argument list and returns
// the remaining positional arguments.
func splitJSON(args []string) (rest []string, asJSON bool) {
	for _, a := range args {
		if a == "--json" {
			asJSON = true
			continue
		}
		rest = append(rest, a)
	}
	return rest, asJSON
}

// writeJSON emits a versioned machine-readable payload: every object carries
// a top-level "format" field such as "vivat.cli-version@1".
func writeJSON(w io.Writer, format string, fields map[string]any) error {
	if fields == nil {
		fields = map[string]any{}
	}
	fields["format"] = format
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(fields)
}

func cmdVersion(e *env, args []string) int {
	_, asJSON := splitJSON(args)
	info := version.Current()
	if asJSON {
		if err := writeJSON(e.out, "vivat.cli-version@1", map[string]any{
			"version":   info.Version,
			"commit":    info.Commit,
			"date":      info.Date,
			"goVersion": info.GoVersion,
			"platform":  info.Platform,
		}); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		return ExitOK
	}
	line := "vivat " + info.Version
	if info.Commit != "" {
		line += " (" + info.Commit + ")"
	}
	fmt.Fprintf(e.out, "%s\n", line)
	fmt.Fprintf(e.out, "  platform %s · %s\n", info.Platform, info.GoVersion)
	return ExitOK
}
