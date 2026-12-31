// Package skill renders vivat's agent-facing SKILL.md.
package skill

import (
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/version"
)

// Markdown returns the official vivat skill document without home-specific
// entries (bundled skills only).
func Markdown() string { return MarkdownFor("") }

// MarkdownFor returns the official vivat skill document (Claude Code compatible
// frontmatter + usage guidance). Backticks are written as « in the template
// and replaced at the end so the raw string stays readable. The model/provider
// skill index is generated from the skill catalog for home (bundled + plugin +
// user), so it never drifts from the actual skills.
func MarkdownFor(home string) string {
	md := fmt.Sprintf(`---
name: vivat
description: Generate, inspect and manage multimodal media with vivat — image, video, audio and transcription through configured providers, a local content-addressed asset library, and an MCP server. Use when the task involves generating or reusing media, inspecting assets/jobs, or configuring providers.
---

# vivat — multimodal media CLI for agents

vivat hides provider API differences (manifest-driven protocols for ~120 providers) behind one CLI and an MCP server, and turns every input/output into a reusable asset referenced by short id.

Version: %s

## Core rules

- **Assets are explicit outputs, not every file.** Generated results are stored in the asset library as «asset_<sha…>»; derived/inspection outputs default to scratch paths (use «--save» to keep them as assets). Pass assets as «asset:<id>» or files by path — never paste URLs, base64 blobs, or file bytes into prompts or tool arguments. The bare id printed by the dashboard / «vivat asset list» («asset_ab12cd34ef56») is accepted too, wherever a reference is expected: CLI «--ref» / «--video-ref» / «--audio-ref», MCP «image_refs» / «video_refs» / «audio_refs», WebUI image refs, timeline clip «src».
- **Import local files with «vivat asset add <file>»** (content-addressed, same bytes → same id; the WebUI Assets page and «POST /api/assets» do the same).
- **Where files live (资产库 vs 草稿 vs 缓存 vs 用户文件).** The asset library («$VIVAT_HOME/assets», Library, semantic index) is only for works and references that were explicitly kept: generation outputs, exports without «--out», «asset add»/uploads, and any tool called with «--save» (MCP save=true). Inspection/analysis outputs (recording frames/sheet, timeline snapshot/storyboard, motion test) and derived transforms (image resize/thumbnail/crop/rotate/convert/cutout; video trim/split/compress/crop/mute/extract-audio; recording audio/mute) go to scratch files by default («$VIVAT_HOME/tmp/<run>», expendable, cleaned by «vivat storage gc», never listed or indexed) and return their path; «--out <file>» writes the file only (not the library), «--save» (MCP save=true) stores it as a library asset. Export commands with «--out» write only that file (add «--save» to also keep an asset; without «--out» an export is stored as an asset). Internal evidence («understand» frames/audio/remux/transcript, ASR audio, vindex frames) lives in caches («$VIVAT_HOME/threads/prepared/<key>.d»), not the library. Local input files («--ref», «--file», media paths) are referenced in place and never copied into the library as a side effect. Promote any scratch file with «vivat asset add <file>».
- **Three dimensions — task / resource / asset (任务 / 资源 / 资产).** A *task* is one execution record («job_…» generation/transcription/index, «exp-…» export; «vivat task list|show|wait|cancel|prune»; MCP «vivat_task»): status, progress, cost, input/output refs — it owns no files; pruning a task never removes assets. A *resource* is anything reusable you work with: projects & timelines («vivat project», «vivat_timeline»), drafts («draft.json»), local models & runtimes («vivat asr|embed|cutout|ocr install|status|remove»), provider config/plugins («vivat provider|plugin|config»), scratch («vivat tmp», «$VIVAT_HOME/tmp»), caches (prepared evidence, «vectors/assets.idx», threads) and your local files — each managed by its own command/path and never listed as a Library work. An *asset* is an explicit, durable work or reference in the library («asset_<id>», «asset:<id>»; «vivat asset ls|show|search|add|get|delete|url», «vivat embed install|status|index|search»). Rule of thumb: tasks act on resources to produce assets; when in doubt whether something is an asset, it is a resource/scratch file until «--save», «asset add», generation or an export without «--out» makes it one. «vivat status» shows counts for all three; «vivat storage status» groups local usage the same way.
- **Semantic index is explicit.** The local embedding index («$VIVAT_HOME/vectors/assets.idx») is a cache built only when asked: «vivat embed index [--videos]» / MCP «vivat_asset action=index» / «POST /api/embed/index» / WebUI «建立嵌入索引». Installing the embedding model («vivat embed install»), uploading, generating or «asset add» never auto-index; semantic search («vivat asset search», WebUI 语义) needs a built index (empty → error tells you to run «vivat embed index»). Re-run the index after adding assets if you want them searchable (or opt in with «vivat config set embed.autoIndex true»: HTTP uploads, CLI gen outputs and asset add then start a background index sync; default off). Transcript index records point at the source audio/video asset when the transcription input was a library asset (job.inputAssets) instead of the generated text/SRT asset. Local PP-OCRv6 OCR cues («vivat ocr <video|asset> --save?», MCP «vivat_ocr») become transcript records with engine=ocr at the cue start time and coexist with ASR engine=asr transcripts for the same video (no cross-engine dedupe; source assets are shared); OCR never auto-indexes and «--hybrid» keyword matching also scans transcript/OCR snippets. Local ASR/embedding/cutout/OCR models can be listed and installed/removed with MCP «vivat_models» (action=install|remove, target=asr|embed|cutout|ocr) or from WebUI 设置 → 本地模型. Index syncs and asset deletions are serialized by a cross-process index lock; deleting an asset also prunes its vector records; «vivat embed status»/«vivat doctor» show index records + pending/orphaned counts. Search options: «--kind image|frame|prompt|text|transcript» filters kinds, «--min-score 0-1» drops weak vector hits, «--hybrid» fuses library keyword matches (metadata/prompt/name; keyword-only hits are marked keyword), «--image <ref>» is 以图搜图; the server caches the loaded index in memory (reloaded when the file changes). «--videos» can be narrowed with «--video <asset|name>» (repeatable, re-samples those videos) and «--video-sampling changes» picks motion-only frames. Frame search hits carry assetId (the video) + atSec; fetch that frame preview with GET /api/assets/<videoId>/frame?at=<atSec> (WebUI semantic frame tiles show it and clicking seeks the video player to atSec) or extract locally with «vivat recording frames <video> --time <atSec> --json». «vivat_models» also lists localModels (installed ASR/embed/cutout/ocr).
- **Script/story documents are explicit files (script-source@1).** One episode per directory: «script.xml» (scenes → beats → blocks: prose = novel, action/dialogue/transition = script, shot = storyboard; globally unique stable ids; symbolic «storyTime», never seconds), optional «ip.xml» (IP kernel canon, ip-source@1), «series.xml» (series-source@1 ordered episode list) and «shots.xml» (shots-source@1 shot production ledger, below). Sources are XML (attributes on hierarchy elements, explicit closing tags, line diffs; only XML is read); «vivat story create|show|apply|schema|check|export <dir|script.xml>» edits with atomic ops + revision CAS (like timeline apply; large batches via «--ops @file» — inline JSON over 30 KB exceeds the Windows command-line limit). The op vocabulary is machine-readable: «vivat story schema [--set script|shots|kernel|series|all] [--op name] --json» lists every op with field names, types, required flags and enums; «vivat story apply --help [--json]» prints the same ops list beside the flags; unknown op errors name the closest valid op and list every valid op. The optional script meta «expression» records the story's reason to exist (one sentence the author must say; «vivat story create --expression …» or «set_meta expression») — the «story-writing» skill's craft notes read the work through its own contract (expression as one entry point among several, AI clichés, names, prop plausibility, character wants). The «form» (script|novel|storyboard) is the primary form written directly; other forms are exports of the same units. «check» runs plot rules with no render host: heading, POV/speaker in cast, scene card (scene_spine_missing), scene turn-function beat, foreshadow/payoff ordering, storyboard shot coverage/duration; an empty document never passes check (story_empty / kernel_empty / series_empty are errors, so ok:false and a non-zero exit). When writing or revising a story/script, load the «story-writing» skill (POV packet → write → check → revise).
- **Story domain model.** Scene card: goal / conflict / outcome / valueShift + per-scene targetSeconds. Beat roles: setup, develop, obstacle, complication, decision, turn, reversal, reveal, payoff, hook, cliffhanger, resolve; beats may list their own cast (beat.characters). Dialogue blocks accept intent (what the speaker is after — subtext, not exported). Knowledge ledger (characters/facts/knowledge + block mentions/reveals) resolves per beat (a beat anchor from that beat, a scene anchor from the scene start; the latest anchor at or before a point wins; several entries per fact allowed for belief revision). Character core (want/need/lie/truth/wound), dynamic state (goal/mask/tension), growth arcs (empty arc core inherits the character core; a conflicting override is arc_core_conflict), relations (kind/stance), episodic memory (authored + derived stream, 24-entry salience cap). World flags + beat when/sets/clears replay through «vivat story simulate» (precondition_unmet, quest_chain_deadlock, flag_never_set, arc turns with arc_turn_idle). «vivat story pov <dir> --scene <id> [--character <id>] --json» returns the scene packet: scene card, cast, knows + learns, red-line secrets capped at the 30 most relevant (secretsTotal; «--all-secrets» for the full list), audience + dramatic irony, memories, relations, state, arcs — unknown facts never appear among what the character knows.
- **Story checks & scans.** «vivat story check <dir> --json» runs plot/writing rules (story_empty when the document has no scenes, heading, POV/speaker in cast, scene_spine_missing, scene turn function, foreshadow/payoff, storyboard coverage, knowledge_leak, reveal_not_recorded/fact_unestablished, cast_unknown, state_without_cause/relation_without_cause, arc_turn_missing/arc_core_conflict, memory_without_witness/memory_conflict, device rules, kernel anchoring, flag replay) and pacing when «targetSeconds» is set: episode_runtime (more than 15 percent off), opening_hook_missing / ending_hook_missing, scene_over_target (more than 25 percent over); the report carries runtime {totalSeconds, pages}; per-scene runtime.scenes only with «--runtime-scenes» (or «outline --seconds»), tune with set_meta «dialogueCps/actionCps/sceneBaseSeconds/shotSeconds» (defaults 4 / 8 / 0 / 2 chars·seconds — short-drama speech with pauses; lower dialogueCps to ~3–3.5 if drafts run over). Optional LLM scans: «vivat story leakscan» (issue knowledge_leak_llm; default min-confidence 0.75), «vivat story personascan» (issue persona_drift; skips one-field NPCs) and «vivat story plausibilityscan» (issue plausibility_llm; default min-confidence 0.7 — physics/technical hard errors, anachronism against the story's established period/place, internal logic contradictions; runs separately from check) — all send temperature 0 by default and cache the report per content+parameters under $VIVAT_HOME/cache/story-scan (a repeat returns the stored report without a model call; «--refresh» recomputes), so the same revision always answers the same.
- **Large story documents: read like a code repository.** «vivat story show» prints only a summary (revision, counts, outline scene window; «--full» prints the whole document — megabytes on a big script; the MCP show action is the same with full=true). «vivat story outline [--depth scene|beat] [--scene id] [--from N --limit N] [--seconds]» is the index (counts, cast, scene window with scene card, optional beat list, estimated seconds; truncated/nextFrom pages on); «vivat story read <id>» is go-to-definition for a scene, beat, block, character, fact, flag or arc (with containing scene card and prev/next ids); «vivat story grep <pattern> [--scene id] [--what kind]» searches scene fields, beat summaries, block text/intent and entity sheets; «vivat story refs <id>» is find-references (cast, POV, dialogue, knowledge, mentions/reveals, state, relation, memory, arc turns, payoff, flag when/sets/clears; anchored entries in discourse order). «story apply» returns changed + a line-level diff of script.xml (dry-run included) — check it like a code commit. MCP «vivat_story» exposes the same actions (outline/read/grep/refs); HTTP «/api/story/outline|read|grep|refs»; «vivat story series outline|grep» aggregate across episodes.
- **Shot production ledger (shots.xml).** A sidecar beside script.xml (shots-source@1, «vivat story shots --help») keyed by shot block id, storing decisions only — selected/approved takes, requirement overrides (prompt/refs/provider/model/durationSec), explicit takes (asset) or linked jobs, style anchors (stylePrompt/styleRefs) + default provider/model. Requirement fingerprint (derived from the block, scene context, style and overrides; shot.ref is not part of it) drives staleness; candidate takes derive from generation jobs tagged «--meta shot=<block> --meta script=<abs script.xml> --meta requirement=<fp>» (task list --meta filters) or jobs/assets attached in the ledger. Loop: «shots show --block <id>» (derived requirement + genPrompt + meta + command hints) → «shots produce <dir> <block> [--capability video|image]» (one-shot generation tagging meta) or an ordinary «vivat gen» followed by «shots attach <dir> <block> --job <id>» (or «--asset <ref>») → «shots apply» select/approve → «shots check --require approved» (shot_unproduced/shot_stale/shot_asset_missing/shot_block_missing/shot_not_shot_block; folded into story check as shotsCoverage when a ledger exists) → «to-timeline --refs auto» picks ledger selected → shot.ref → card. MCP actions shots_create|shots_show|shots_apply|shots_attach|shots_check|shots_produce; HTTP /api/story/shots*; the WebUI Story page has a 镜头 (Shots) tab (board, takes, select/approve, produce).
- **Series, IP kernel, narrative devices.** Series («series.xml», «vivat story series create|show|apply|check|outline|grep»): an episode listed in a series.xml (beside it or in a parent directory) inherits earlier episodes' ending ledgers on load (knowledge, last state, relations, memories, audience, facts); kernel coverage is graded across the whole series. IP kernel («ip.xml», «vivat story kernel create|show|apply|check»): shared canon characters/facts/events (canon + variant routes, requires); kernel facts are inherited without re-declaring; adaptations anchor via beat.covers (many-to-many) plus document omits/adds; check flags uncovered canon events, unknown events, missing participants and fact drift. Devices: builtin catalog (foreshadow, reveal, reversal, cliffhanger, hook, cold-open, red-herring, montage, quest-chain) + installed packs in $VIVAT_HOME/devices/*.json («vivat story devices add|remove|validate»); «vivat story instantiate <dir> --scene <id> --device <id> [--param k=v]» expands a device into beats as add_beat ops (check warns beat_unknown_device, device_reveal_unrecorded, quest_chain_incomplete/unresolved).
- **Model identity is «<provider>://<model>»** (e.g. «maas-chat://dashscope/qwen3.8-flash» — unambiguous even when the model id contains slashes). With an explicit «--provider», «--model» is the provider's model id verbatim (slashes allowed, e.g. gateway ids like «volcengine/doubao-seed-1-6»). «vivat models list --json» returns «id» (provider://model), «provider», and «model», compact by default (no «protocolParams» / «imageParameters» / description); add «--full» for the protocol metadata or «--brief» for only «provider://model» + capability. A bare model name only works when unambiguous.
- **Secrets stay out of arguments.** Prefer «--key-env <VAR>» (or MCP «key_env») over a literal key; vivat never echoes keys.
- **Dry-run first when guessing.** «vivat gen … --dry-run» prints the planned request (URL, summarized body) without sending anything.

%s
## Shell usage

«««bash
vivat status                                   # what is configured
vivat connect vivat-api                       # browser approval (or --key sk-vm-…): gateway mints the key, verify it, import catalog models + capability defaults
vivat provider add ark-main --protocol volcengine-ark-video --key-env ARK_API_KEY --model seedream-5-lite   # add --default text=<model> to also set models.defaults.text=<provider>/<model>
vivat provider test ark-main                   # protocol / credential / baseUrl checks
vivat provider disable ark-main                # local off switch: keep config, hide models, reject direct calls; enable to restore
vivat models disable ark-main/seedream-5-lite  # local model off switch (<provider>://<model> or two args); «vivat models list --all» shows disabled entries
vivat plugin init my-provider --capability text  # scaffold a declarative protocol plugin source
vivat plugin validate my-provider && vivat plugin pack my-provider --out my-provider.yingce-plugin
vivat plugin add my-provider.yingce-plugin     # installs to $VIVAT_HOME/plugins (auto-loaded; no upgrade)
vivat models list --json                       # configured models: id=<provider>://<model> (provider/model fields too)
vivat voices list --family tts-3.0 --search 中文   # preset Doubao voice ids (aliases: 2.0, 3.0, seed-audio-1.5; --json)

vivat embed install|status|index [--videos] [--kind image,frame,prompt,text,transcript]   # local EmbeddingGemma 2; install downloads only — the embedding index is EXPLICIT (never auto-built by uploads/gen); index --videos samples video frames into scratch
vivat ocr install|status|remove / vivat ocr <video|image|asset> [--mode subtitle|detailed] [--fps 2] [--out FILE] [--save]   # local PP-OCRv6 small hard-subtitle/visible-text OCR (50 languages incl. Japanese): draft SRT by default, --out file only, --save library subtitle asset; cues indexed as engine=ocr transcripts (explicit «vivat embed index»)
vivat asset search <query...> [--kind image|frame|prompt|text|transcript] [--limit N] [--json]   # semantic search over the explicit index (empty -> run vivat embed index); add --image <asset:<id>|path> for 以图搜图 (find similar)
vivat recording probe ./ref.mp4 --json                # metadata only (recording = programmatic inspection/analysis, independent of understand)
vivat recording frames ./ref.mp4 --sampling changes --threshold 0.03 --from 2s --to 8s --json   # movement-only frames (scratch files, NOT added to the asset library; --out <dir> picks the dir, --save stores them as assets)
vivat recording frames ./ref.mp4 --first --last --json               # exact first+last frames (scratch; --save → asset library with video parent + timestamp)
vivat video trim ./ref.mp4 --from 2 --to 6 --out cut.mp4 --json      # transforms: default scratch file; --out writes only that file; --save stores an asset (trim|split|compress|crop|mute|extract-audio)
vivat video compress ./ref.mp4 --width 720 --bitrate 2500 --quality medium --out small.mp4 --json
vivat video split ./ref.mp4 --at 5,12 --out ./segments --json        # lossless packet-copy remux by default (add --reencode for exact WebCodecs encode)
vivat video crop ./ref.mp4 --x 100 --y 0 --w 608 --h 1080 --json
vivat video mute ./ref.mp4 --out muted.mp4 --json                    # lossless audio-track removal (MediaBunny remux, no re-encode)
vivat video extract-audio ./ref.mp4 --from 2 --to 6 --out audio.mp3 --json   # windowed MP3 soundtrack (cut from 0)
# legacy aliases kept for compatibility: vivat recording audio|mute → prefer vivat video extract-audio|mute
vivat image resize asset:<id> --width 1280 --json    # image info|resize|thumbnail|crop|rotate|convert → scratch file (default; --out file only; --save → asset library)
vivat cutout install   # optional local cutout model BiRefNet-lite 512 mix (45.7MB, MIT) + ~15MB onnxruntime-web WASM runtime → $VIVAT_HOME/models/matting
vivat image cutout ./photo.png --json   # dedicated cutout: local model when installed (engine auto), else online cutout provider; transparent PNG (scratch default; --out file only; --save → asset); local engine adds --contour [--contour-color #FFFFFF] [--contour-size 10] / --crop-background (also MCP vivat_image action=cutout; «vivat cutout <ref>» is an alias)
vivat cutout config engine=auto|local|online localModel=birefnet-lite   # dedicated cutout config; local model runs offline in the system Chromium (512px alpha)
vivat provider add mk-cutout --protocol image-tools-remove-background --key-env WAVESPEED_API_KEY --model bria/remove-background   # optional online cutout provider example (any provider declaring actions works)
vivat gen image --action cutout --ref ./photo.png --json   # resolves the configured tool with action=cutout; ambiguous -> lists candidates, none -> lists bundled providers to configure
vivat gen image --action layer-decomposition --ref ./poster.png --json   # image actions: cutout, image-enhance, layer-decomposition
vivat gen image --action image-enhance --ref ./photo.jpg --json   # image quality enhancement (MediaKit enhance-image; optional --opt volcengine-mediakit-enhance-image.tool_version=professional --opt ...multiple=2)
vivat gen video --action video-matte-portrait --video-ref ./clip.mp4 --json   # video actions: video-matte, video-matte-portrait, video-matte-greenscreen, video-enhance, video-depth
vivat gen audio --action voice-separate --video-ref ./clip.mp4 --json   # audio separation (MediaKit separate-voice; alias audio-separate: 2 tracks Audio/Music, 3 tracks Drama/Narrate/Game; audio or video input)
vivat models list --action cutout --json   # configured candidates (id, provider/model, actions; add --full for protocolParams); pass --provider/--model (or --model <provider>://<model>) + --opt <provider-id>.* for non-default options
vivat understand asset:<id> --json                   # cloud-only understand: auto route, prepared evidence cached, returns text+facts+thread
vivat understand --project <project> --timeline <id> "review this cut" --json   # a timeline works by id (or timeline:<id>, project/timeline, or a path); frames rendered + sound mixed, no export
vivat understand asset:<id> --mode frames --sampling changes --from 0 --to 30 --frames 8 --json
vivat understand --thread uth-<handle> "What does the sign say?" --json   # thread follow-up (the thread's evidence replays)
vivat understand --thread uth-<handle> ./ref.mp4 --from 4.6 --to 5.6 --fps 10 --frames 12 --prompt "closer look" --json   # read new media into the same thread
vivat understand --thread uth-<handle> --from 4.6 --to 5.6 --fps 10 --frames 12 --prompt "closer look" --json   # re-read the thread's recorded source window
vivat ask "extract JSON fields" --file ./notes.txt --image asset:<id> --json   # secondary model subtask over files + images → text + thread (llm-…)
vivat ask --thread llm-<handle> "summarize the last answer" --json            # shared thread continuation (system/model fixed)
vivat config set models.capabilities.ds/deepseek-chat '{"inputs":["text","image","audio"],"audioMaxBytes":14000000,"audioMaxMs":1200000}'   # declare audio-capable cloud model
vivat gen image --provider ark-main --model seedream-5-lite --prompt "a cat" --json
vivat gen video --model ark-main/seedance-2.5 --prompt "..." --first-frame asset:<id> --dry-run
vivat gen text --provider ds --model deepseek-chat --prompt "summarize this" --system "be brief"   # text models
vivat gen text --provider gem --model gemini-2.5-flash --prompt "describe" --ref asset:<id>  # multimodal understanding (native upload)
vivat gen audio --model <audio-model> --prompt "…" --json   # audio/music/TTS — load audio-prompt + the model usage skill first (vivat models list --json → usageSkills; vivat skill show <name>)
vivat gen transcription --provider asr --model whisper-1 --audio-ref asset:<id> --srt subs.srt   # ASR → transcript + SRT asset (+ --srt file)

«--generate-audio» / «--no-generate-audio» (MCP «generate_audio») is tri-state: omit it to let the protocol/upstream default decide (Seedance/SeedAudio etc. default on), «--generate-audio=true» enables, «--generate-audio=false» or «--no-generate-audio» disables explicitly; request.generateAudio is absent from the manifest view when unset.
vivat gen video --prompt "a cat" --background --json   # return the background task job id immediately (default gen waits for the task)
vivat task list --json                         # generation jobs (status, stage, assets)
vivat task show job_<id> --json                # stage / remoteTaskId / error; a dead running job reads interrupted
vivat task wait job_<id> [--timeout 30m] --json  # block until succeeded (exit 0) / failed|canceled|interrupted (exit 1) / timeout (exit 5, job keeps running)
vivat task resume job_<id> --json              # continue polling the recorded remote task (never re-creates it)
vivat task cancel job_<id>                     # cancel remote task (best effort) / stop local helper; gateway non-stream request may still bill (see job.cancelNote)
vivat asset list --json                        # local asset library
vivat asset get asset_<id> --out out.png
vivat asset add ./ref.png --json               # import a local file into the library
vivat asset url asset_<id> --json              # materialize any asset (SRT / text / image / …) to object storage on demand → fetchable URL

# cost audit: per-job cost comes from local price packs ($VIVAT_HOME/prices/*.json) — plain data, no account
vivat price list|show [<provider>://<model>] --json       # installed price packs / entries
vivat price validate <pack.json> --json              # schema check before installing
vivat price add <pack.json>                          # install a price pack (validate + copy to $VIVAT_HOME/prices)
vivat price test <provider>://<model> --usage '{"duration_ms":90000}' --mode video_ref --json   # preview a computed cost
# price pack schema: entries["<protocol>/<model>" | "<model>"] → {tiers, estimateTiers?}
#   tiers         = 成本/结算公式（vivat-api 快照里就是网关售价，本地成本 == 网关售价；不是上游成本）
#   estimateTiers = 可选估价公式（仅 dry-run / --max-cost / 展示，按请求输入估算）；缺省时估价沿用 tiers
#   tier fields: selector / match.mode, currency (optional per-tier override so estimateTiers and tiers may use different currencies), perRequest, inputPerMillion + cached/output rates, meter + unit + unitPrice, inputImagePrice + freeInputImages
#   meters: audio_out_seconds, audio_in_seconds, video_in_seconds, video_out_seconds, video_total_seconds, track_seconds, images, chars, tts_chars (unit per_second|per_minute|per_item)
#   full reference: docs/pricing-packs/README.md; vivat connect / price refresh snapshots /api/catalog tiers (售价) + estimateTiers (估价)
vivat price rates                                     # primary currency (default USD) + USD-based rates (built-in 1 USD = 7.2 CNY)
vivat price currency CNY                              # set primary currency once; default budgets, quote equivalents and usage totals follow it
vivat price rate CNY 7.2                              # override a rate: always 1 USD = 7.2 CNY (no inverted decimals)
vivat gen … --dry-run --json                          # plan.quote: pre-run cost quote in the pack currency (+ usdCost and baseCost/baseCurrency in the primary currency)
vivat gen … --max-cost 1.5                            # cap is in the primary currency (default USD); quote (high bound) is converted first; needs a complete quote
vivat gen … --max-cost 1.5 --max-cost-currency CNY    # explicit budget currency (same as MCP max_cost_currency); converted through the USD anchor
vivat task show job_<id> --json                       # job.quote + job.billing (status computed|partial|unpriced, native cost/currency, mode, tier, normalized usage)
vivat usage [--month YYYY-MM] [--provider id] [--model id] --json   # monthly cost report: native per-currency items (+ usdCost) + totals in the primary currency

# draft: an optional draft.json in a working directory — no global project, the directory is the context
vivat draft init work --name cut
vivat draft add work asset_<id> --role ref --select
vivat draft add work ./notes.srt --role note     # plain files are imported into the asset library; the draft keeps no copies
vivat draft add work cut/                        # a timeline directory (stored relative to the draft)
vivat draft show work --json
vivat draft pick work d2
vivat draft rm work d2                           # removes the entry only; the asset stays in the library
vivat tmp --json                                 # create an expendable scratch run dir ($VIVAT_HOME/tmp or $VIVAT_TMP)
vivat storage status --json                      # local assets/jobs/export-jobs/tmp + object-storage cache
vivat storage gc --dry-run                       # OSS expired objects + tmp runs >24h + finished export jobs >7d

# project: named projects live in $VIVAT_HOME/projects and are addressed by name everywhere
vivat project create "我的短剧"                                # creates a named project with its initial timeline (generated opaque id, name 时间线 01); the first timeline in order is the default
vivat project list --json                                     # lists named projects (id, name, root, timelines)
vivat project show "我的短剧" --json
vivat project rename "我的短剧" --name "新名字"                 # rename a project; its id stays the same, names stay unique
vivat project timeline create "我的短剧" --name "竖版 9:16" --width 1080 --height 1920   # append at the end; id generated automatically
vivat project timeline duplicate "我的短剧" <from-id|name> --name "第 1 集"   # copy a timeline; new id generated automatically
vivat project timeline move "我的短剧" <id|name> --to 0      # reorder; position 0 makes it the default timeline
vivat project timeline rename "我的短剧" <id|name> --name "正片"   # name editable; timeline id never changes
vivat project timeline remove "我的短剧" <id|name>           # any timeline except the last remaining one
vivat project export "我的短剧" <id|name> vertical --out exports/      # named export by id or exact name; files <id>.mp4
vivat project export "我的短剧" --all --background --json         # all timelines as background jobs
vivat timeline state --project "我的短剧" --timeline <id|name> --json   # --project accepts project name or id

# script: story/script documents (script-source@1, one episode per script.xml; no render host needed)
vivat story create ep01 --name "雨夜" --form script --expression "删除一个东西，和失去一个人不是一回事。"   # --expression: one sentence why the story must be told (script meta expression; also set_meta expression)
vivat story apply ep01 --ops '[{"op":"add_scene","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT","pov":"lin","characters":["lin","mo"]},{"op":"add_beat","scene":"sc1","role":"setup","summary":"林发现有人盯梢","device":"foreshadow","payoff":"b2"},{"op":"add_beat","scene":"sc1","role":"reveal","summary":"纸条揭示盯梢者"},{"op":"add_block","beat":"b1","kind":"dialogue","character":"lin","text":"谁？"},{"op":"add_block","beat":"b1","kind":"shot","framing":"特写","movement":"缓推","durationSec":1.5,"text":"门缝滑进纸条"}]' --expected-revision 0
vivat story check ep01 --json                                 # plot rules + pacing (episode_runtime, hooks, scene_over_target when targetSeconds is set; runtime summary — --runtime-scenes adds the per-scene list) + shots coverage when shots.xml exists
vivat story series create "雨夜" --name "雨夜" && vivat story series apply "雨夜" --ops '[{"op":"add_episode","id":"ep01","path":"ep01"}]'   # series.xml: ordered episodes; listed episodes inherit earlier ledgers on load
vivat story series check "雨夜" --json                        # every episode checked in order with the carry
vivat story series outline "雨夜" --json                        # one line per episode (counts + estimated seconds); series grep "雨夜" <pattern> searches across episodes
vivat story pov ep01 --scene sc2 --json                       # scene packet for the scene's pov: scene card + cast + knows / learns / secrets (red lines, capped at 30 most relevant with secretsTotal; --all-secrets for all) + audience / irony + memories / relations / state / arcs; --character <id> overrides
vivat story export ep01 --form script --out ep01.fountain      # views of the same units: script (Fountain) | novel (Markdown) | storyboard (Markdown)
vivat story show ep01 --json                                  # summary: revision, counts + an outline scene window (--full for the whole document; --depth/--from/--limit narrow it)
vivat story outline ep01 --depth beat --seconds --json        # index for big scripts: counts, cast, scene window (+ beat list, estimated seconds); read <id> / grep <pattern> [--what kind] / refs <id> are the other navigation verbs
vivat story kernel create ep01 --name "IP 名" && vivat story kernel apply ep01 --ops '[{"op":"add_event","id":"e1","title":"雨夜结盟","characters":["lin"]},{"op":"add_event","id":"e2","title":"莫家背叛","requires":["e1"],"variant":false}]' --expected-revision 0
vivat story apply ep01 --ops '[{"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"结盟","covers":["e1"]},{"op":"set_meta","omits":["e2"]}]'   # beat.covers anchors to kernel events; omits records deliberate omissions
vivat story to-timeline ep01 --out cut-ep01 --width 1080 --height 1920 --fps 30 --json   # → cut-ep01/index.tlml.html (shot resolution: shots.xml selected → shot.ref → text card; captions + markers; run timeline check/snapshot next)
vivat story simulate ep01 --json                             # replay world flags (when/sets/clears) over beats: initial/final state, steps, precondition_unmet / quest_chain_deadlock / flag_never_set
vivat story leakscan ep01 --min-confidence 0.75 --json          # advisory LLM text-level leak scan (needs a configured text model): blocks vs each knower's secret facts; temperature 0 by default, report cached per content+parameters (--refresh to rescan)
vivat story devices --category pacing                        # built-in narrative devices: foreshadow, reveal, reversal, cliffhanger, hook, cold-open, red-herring, montage, quest-chain
vivat story instantiate ep01 --scene sc1 --device foreshadow --param subject=密信 --json   # adds foreshadow beats (setup with payoff link + payoff) via add_beat ops
vivat story shots show ep01 --json                           # shot production ledger shots.xml beside script.xml: per-shot status/takes/staleness/fingerprint; --block <id> → derived requirement + gen meta hint; apply/check via vivat story shots --help
vivat story shots produce ep01 s1 --dry-run --json             # generate a take from the shot requirement (prompt/refs/provider/model + --meta shot/script/requirement → take appears in shots show; then apply select/approve → to-timeline)
vivat story shots attach ep01 s1 --job job_abc --json            # link an ordinary generation (no shot meta) as a take after the fact; --asset <ref> attaches uploads/stock without a job

# timeline: timelines live inside projects ($VIVAT_HOME/projects/<project>/<timeline>/index.tlml.html, TLML timeline-source@1)
vivat timeline create cut --width 1080 --height 1920 --fps 30   # creates a single-timeline project cut (initial timeline: generated id, name 时间线 01)
vivat timeline create --project "我的短剧" --name "第 2 集"   # append a timeline to an existing project; id generated automatically
vivat timeline state cut --json                # bare project name → its default (first) timeline; project/timeline also works
vivat timeline state 我的短剧/<id|name> --json  # qualified project/timeline (same as --project 我的短剧 --timeline <id|name>)
vivat timeline apply cut --ops '[{"op":"add_clip","id":"c1","src":"asset:asset_<id>","at":0,"for":4},{"op":"add_overlay","text":"Hello","at":0,"for":2,"preset":"subtitle"}]' --expected-revision 1
vivat timeline apply cut --ops @ops.json --dry-run --json   # diff without writing
vivat timeline snapshot cut --at 1.5 --out frame.jpg       # one frame → scratch file (default; --save → asset library; or --clip c1 --edge first|last); 'poster' is an alias; --transparent keeps alpha; --format jpeg|png|webp picks the encoding
vivat timeline storyboard cut --every 1 --out sheet.png    # contact sheet → scratch file (default; --save → asset library)
vivat timeline analyze cut --fps 5 --json                  # measured cuts / motion peaks on rendered frames (no export)
vivat timeline export cut --out film.mp4 --preset vertical --from 2 --to 6   # --out writes only that file (add --save to also store an asset; no --out → asset); presets project|vertical|vertical-lite|square|landscape|sticker|sticker-small, --container mp4|webm|mp3|gif|webp (gif/webp = transparent animated sticker; webp keeps 8-bit alpha and is smaller; --container webm --transparent = transparent VP9/VP8 alpha video with sound, for keyed video overlays/virtual scenes; --preset sticker = 512×512 @15fps), --width/--height/--fps/--bitrate(kbps), range slice, --preset a,b for several files, --loudness LUFS (e.g. -14 short video, -16 podcast, -23 broadcast; gain-matched and peak-limited at -1 dBFS)
vivat timeline export cut --out film.mp4 --background             # detached render → job id; --status [job id] lists/polls, --cancel <job id> stops it
vivat timeline srt import cut subs.srt --offset 0.5        # SRT → caption cues (preset=subtitle; burned into snapshot/export)
vivat timeline srt import cut asset:asset_<id> --replace   # replace existing caption cues from an SRT asset
vivat timeline srt export cut --out subs.srt               # caption track → SRT (stdout without --out)
vivat timeline subtitles cut --track cap-2 --out subs.srt  # same, picking one caption track
vivat timeline check cut --json --render                    # validate: parse/issues/overlaps, font files + glyph coverage (when fonts/ exists), --render double-draws sample frames
vivat timeline vocabulary --json                            # TLML names + op list
vivat timeline preview cut [--background] [--json]          # serve on 127.0.0.1 (loopback HTTP: runtime, fonts, templates, media, assets); --background returns URL immediately
vivat timeline probe clip.mp4 --json                        # container metadata: duration / size / fps / frames / codec / audio
vivat timeline beats --src bgm.mp3 --json                   # tempo (BPM), onsets, beat grid, downbeats (Chromium WebAudio)
vivat timeline beats cut --clip bgm --json                  # beats of a clip's source mapped onto the timeline
vivat timeline loudness --src bgm.mp3 --json                # BS.1770 loudness: integrated LUFS, true peak dBTP, range (Chromium WebAudio); add --target -14 to check against a delivery target (±0.5 LU)
vivat recording loudness bgm.mp3 --json                     # the same measurement through the recording door
vivat timeline templates --category title --json           # 46 text templates (花字/字幕 looks: style, box, preset, animation)
vivat timeline fonts --json                                # 14 commercial-safe project fonts + default (noto-sans-sc)
vivat timeline fcpxml cut --out cut.fcpxml                 # FCPXML 1.9 (Final Cut Pro / Resolve / Premiere)
vivat timeline components cut --json                       # motion components (43 builtin motion components + templates/<id> + global plugins; see «vivat motion list --json»)
vivat motion list --json                                  # motion components: built-in + global plugins ($VIVAT_HOME/motion)
vivat motion scaffold acme/price-tag --out ./acme-price-tag   # new plugin starter (component.json + component.js; --three for WebGL)
vivat motion validate ./acme-price-tag                    # manifest schema + forbidden-API lint (deterministic only)
vivat motion test ./acme-price-tag --out preview.png      # storyboard test of default params (needs Chromium)
vivat motion test examples/motion-plugins/acme/video-card --out preview.png   # bundled asset-backed example plugin (image/video params; see examples/motion-plugins/README.md)
vivat motion install ./acme-price-tag                     # install dir or .zip into $VIVAT_HOME/motion/<id> (--force to replace)
vivat motion pack ./acme-price-tag --out acme-price-tag.zip   # package a validated component
vivat motion show acme/price-tag --json                   # inspect manifest/source
vivat motion guide                                        # full component authoring guide (host API, manifest, constraints, reference examples)
vivat motion show builtin/bar-chart --source              # read a built-in component.js as a working reference
vivat motion remove acme/price-tag                        # uninstall a global plugin
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/title-rise","at":0,"for":4,"params":{"headline":"标题","subline":"副标题","accent":"#3b82f6","rise":36}}]'   # motion component overlay (manifest default box; params from «timeline components --json»)
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/glass-card-three","at":0,"for":5,"params":{"title":"Glass","accent":"#38bdf8","spin":0.8}}]'
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/lower-third","at":0,"for":4,"params":{"name":"林小满","role":"首席内容官","accent":"#3b82f6"}}]'   # 下三分之一姓名条（position: left|center|right, width）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/count-up","at":0,"for":4,"params":{"label":"本月成交额","value":26888,"prefix":"¥","suffix":"","accent":"#f59e0b","duration":1.4}}]'   # 数字滚动（decimals）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/progress-bar","at":0,"for":4,"params":{"label":"目标完成度","value":78,"accent":"#22c55e","duration":1.2}}]'   # 进度条（showPercent）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/promo-badge","at":0,"for":4,"params":{"headline":"限时特惠","price":"¥99","accent":"#ef4444","pulse":true}}]'   # 促销角标（wobble）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/countdown-ring","at":0,"for":10,"params":{"label":"限时倒计时","seconds":10,"unit":"秒","accent":"#ef4444"}}]'   # 环形倒计时（随时间消耗）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/confetti-burst","at":0,"for":3,"params":{"title":"恭喜成交","accent":"#f59e0b","count":60}}]'   # 彩纸庆祝
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/karaoke-caption","at":0,"for":4,"params":{"text":"轻一点，快一点，让创作更简单","accent":"#fde047","mode":"box","duration":4}}]'   # 逐字高亮字幕（mode: box|color|pop, maxWidth; duration 必传）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/bar-chart","at":0,"for":4,"params":{"title":"季度销量","data":"一季度|128
二季度|186
三季度|242
四季度|310","unit":"万","accent":"#38bdf8","duration":1.6}}]'   # 动态柱状图（每行 标签|数值）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/ranking-list","at":0,"for":4,"params":{"title":"口碑 TOP 4","items":"星际漫游|9.6
长夜将明|9.2
海岸线|8.9","unit":"分","accent":"#f59e0b","duration":1.4}}]'   # 排行榜
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/line-chart","at":0,"for":4,"params":{"title":"增长趋势","data":"1月|120
2月|168
3月|210
4月|255","unit":"万","accent":"#22c55e","duration":1.8}}]'   # 折线趋势图
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/chat-bubble","at":0,"for":5,"params":{"prompt":"帮我把这段口播剪成 30 秒短视频","answer":"好的，已按节奏剪成 3 个镜头，并加上字幕与配乐。","userName":"我","aiName":"Vivat","accent":"#6366f1","duration":4.5}}]'   # AI 对话/打字机演示
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/kinetic-title","at":0,"for":4,"params":{"headline":"让创意自由生长","highlight":"自由","subline":"VIVAT · AI VIDEO AGENT","accent":"#f59e0b","mode":"mask","duration":1.2}}]'   # 逐词标题（mode: mask|slide|stagger）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/checklist","at":0,"for":4,"params":{"title":"今日要点","items":"要点一
要点二
要点三","accent":"#22c55e","marker":"check"}}]'   # 要点清单（marker: check|number|dot）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/quote-card","at":0,"for":4,"params":{"quote":"真正限制你的，
从来不是工具，
而是想象力。","author":"— 每日一句","accent":"#a78bfa","align":"left"}}]'   # 金句卡片（quote 换行保留为硬换行）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/annotation-callout","at":0,"for":4,"params":{"label":"看这里","accent":"#f59e0b","targetX":0.55,"targetY":0.42,"size":1}}]'   # 圈注箭头（targetX/Y 0-1 指向目标）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/waveform-visualizer","at":0,"for":5,"params":{"title":"正在播放","accent":"#a78bfa","bars":36,"style":"bars"}}]'   # 音频可视化（style: bars|mirror|circle）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/donut-chart","at":0,"for":4,"params":{"title":"渠道占比","data":"自然流量|45
搜索|30
社交媒体|25","unit":"%%","centerLabel":"总计","accent":"#38bdf8","duration":1.4,"thickness":0.28}}]'   # 环形占比图
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/vlog-stamp","at":0,"for":4,"params":{"date":"2026.12.23","time":"18:30","location":"上海 · 外滩","accent":"#f43f5e","rec":true,"duration":0.8}}]'   # 时间地点水印
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/neon-flicker-title","at":0,"for":4,"params":{"headline":"OPEN MIC","subline":"今晚 20:00","accent":"#22d3ee","flicker":true,"glitch":true}}]'   # 霓虹/故障标题
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/score-stars","at":0,"for":4,"params":{"title":"综合评分","score":4.6,"accent":"#fbbf24","max":5,"duration":1.2}}]'   # 评分星级
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/image-parallax","at":0,"for":4,"params":{"image":"asset:asset_<id>","background":"asset:asset_<id>","foreground":"asset:asset_<id>","move":"push-in","strength":1,"duration":2.5}}]'   # 2.5D 图片视差运镜（move: push-in|pull-out|pan-left|pan-right|drift）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/logo-reveal-3d","at":0,"for":4,"params":{"logo":"asset:asset_<id>","name":"VIVAT","tagline":"AI VIDEO AGENT","accent":"#38bdf8","duration":1.2}}]'   # 3D Logo 揭示（logo 为空时用 name 文字）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/photo-card-3d","at":0,"for":4,"params":{"image":"asset:asset_<id>","caption":"夏日海边 · 2026","motion":"float","accent":"#f59e0b"}}]'   # 3D 照片卡（motion: float|swing|flip）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/ranking-list","at":0,"for":4,"params":{"title":"口碑 TOP 3","items":"asset:asset_<id>|星际漫游|9.6\nvivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/product-stand","at":0,"for":4,"params":{"image":"asset:asset_<id>","title":"新品首发","price":"¥199","accent":"#38bdf8","mode":"float"}}]'   # 产品展示台（mode: float|pulse|swing）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/album-card","at":0,"for":5,"params":{"cover":"asset:asset_<id>","title":"Night Drive","artist":"VIVAT Radio","accent":"#f472b6","style":"vinyl"}}]'   # 专辑/音乐卡片（style: vinyl|bars|minimal）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/screen-mockup","at":0,"for":4,"params":{"image":"asset:asset_<id>","video":"asset:asset_<video id>","title":"vivat.ai","caption":"AI VIDEO AGENT","device":"browser","motion":"float"}}]'   # 设备屏幕样机（device: browser|phone|tablet；motion: float|sway|flip；video 优先于 image，可播视频纹理）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/before-after","at":0,"for":4,"params":{"before":"asset:asset_<id>","after":"asset:asset_<id>","beforeLabel":"BEFORE","afterLabel":"AFTER","mode":"slider","direction":"left-to-right","duration":3}}]'   # 前后对比（mode: wipe|slider；direction: left-to-right|right-to-left|top-to-bottom）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/photo-wall","at":0,"for":5,"params":{"images":"asset:asset_<id>|海边\nasset:asset_<id>|夜色\nasset:asset_<id>|人物","title":"MEMORIES","accent":"#38bdf8","motion":"orbit"}}]'   # 3D 照片墙（每行 图片|说明，最多 6 张；motion: orbit|pan|float）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/image-parallax","at":0,"for":4,"params":{"video":"asset:asset_<video id>","background":"asset:asset_<id>","foreground":"asset:asset_<id>","move":"push-in","strength":1,"duration":2.5}}]'   # 2.5D 视差运镜也可用视频主层（video 优先于 image）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/previz-shot","at":0,"for":4,"params":{"shot":"SHOT 01 · TRACKING","notes":"35mm · dolly in · previz","duration":4}}]'   # 3D 导演预演分镜（默认场景；scene/camera 可传 JSON：objects[name,shape=box|sphere|cylinder|cone|capsule|actor,color,at,size,anim], lights, ground, background；camera[{t,pos,look,fov}]）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/cta-endcard","at":0,"for":4,"params":{"name":"蓝蝶工作室","handle":"@vivat_studio","headline":"关注我，下期更精彩","cta":"关注","counts":"点赞|12.8w\n评论|3860\n分享|2.4w","accent":"#fe2c55"}}]'   # 片尾关注引导卡（avatar 可选；点赞/评论/分享图标；按钮点击后变“已关注”）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/comment-card","at":0,"for":4,"params":{"name":"@小蓝同学","text":"这期真的讲透了，已收藏！","meta":"2小时前 · 回复","likes":"1.2w","reply":"谢谢支持～下期见","accent":"#38bdf8","style":"dark"}}]'   # 评论/作者回复卡片（style: dark|light；avatar 可选；showLikes/showReply）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/chapter-card","at":0,"for":4,"params":{"background":"asset:asset_<id>","chapter":"第 01 章","title":"从零开始","subtitle":"先看清问题，再动手解决","points":"上一期：为什么总是三分钟热度\n本期看点：把目标拆到每天能完成","accent":"#38bdf8","align":"left"}}]'   # 章节标题 / 前情提要卡（背景图可选，自动压暗 + 慢推；points 每行一条）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/spec-table","at":0,"for":5,"params":{"title":"核心参数","columns":"项目|标准版|Pro","rows":"屏幕|6.1 英寸|6.7 英寸\n芯片|A18|A18 Pro\n续航|22 小时|29 小时\n起售价|¥5999|¥7999","accent":"#38bdf8","highlightColumn":2}}]'   # 参数对照表（每行 项目|值1|值2...；highlightColumn 高亮列，0 不高亮）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/kpi-dashboard","at":0,"for":5,"params":{"title":"2026 年度成绩单","metrics":"用户增长|120|万|+38%%\n内容播放|8.6|亿|+52%%\n创作者|3.2|万|+24%%\n满意度|98.6|%%|+1.2%%","accent":"#38bdf8","columns":2,"duration":2.2}}]'   # 数据看板 / 年度总结（每行 标签|数值|单位|变化；columns 1-4；background 可选）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/compare-vs","at":0,"for":4,"params":{"title":"怎么选？","leftImage":"asset:asset_<id>","rightImage":"asset:asset_<id>","leftName":"方案 A","rightName":"方案 B","features":"价格|¥399|¥299\n续航|30 天|14 天\n重量|180g|220g\n售后|1 年|2 年","accent":"#38bdf8","winner":"right"}}]'   # 双方案 VS 对比（features 每行 项目|左值|右值；winner: none|left|right）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/interview-split","at":0,"for":5,"params":{"leftVideo":"asset:asset_<id>","rightVideo":"asset:asset_<id>","leftImage":"asset:asset_<id>","rightImage":"asset:asset_<id>","leftName":"林小满","leftRole":"产品负责人","rightName":"陈一鸣","rightRole":"特邀主持","title":"圆桌对谈","speakers":"left:0-2.2,right:2.2-4.6,left:4.6-8","accent":"#38bdf8"}}]'   # 双人访谈 / 播客分屏（两路视频纹理；layout: auto|horizontal|vertical；highlight: schedule|left|right|none；无视频用兜底图）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/timeline-events","at":0,"for":5,"params":{"title":"品牌历程","events":"2021|工作室成立|从三个人开始做第一支片子\n2023|首款产品上线|半年积累 10 万用户\n2025|出海|进入 12 个国家和地区\n2026|AI 视频 Agent|一句话生成完整短片","accent":"#38bdf8","orientation":"auto","duration":2.4}}]'   # 时间轴 / 大事记（每行 时间|标题|说明；orientation: auto|horizontal|vertical；最多 6 条）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/particle-galaxy","at":0,"for":6,"params":{"title":"GALAXY","accent":"#22d3ee","accent2":"#a855f7","count":24000,"arms":4,"tilt":58,"duration":6}}]'   # 3D 银河粒子（差速自转 + 亮核 + 推镜；count 4000-60000, arms 2-8, tilt 0-90）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/particle-morph","at":0,"for":5,"params":{"shape":"knot","count":20000,"spin":0.6,"duration":5,"accent":"#22d3ee","accent2":"#a855f7"}}]'   # 3D 粒子几何体（shape: knot|sphere|heart|helix；散布汇聚 + 旋转）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/particle-burst","at":0,"for":2,"params":{"count":20000,"rings":true,"flare":true,"duration":1.6,"accent":"#22d3ee","accent2":"#a855f7"}}]'   # 冲击波粒子爆炸（指数飞散 + 扩散光环 + 中心闪光）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"builtin/particle-text","at":0,"for":4,"seed":7,"params":{"text":"VIVAT 3D","subline":"AI VIDEO AGENT","accent":"#22d3ee","accent2":"#a855f7","count":24000,"fontFamily":"noto-sans-sc","duration":4}}]'   # 粒子拼字（Canvas 采样汇聚 + 呼吸摆动，末尾散开；fontFamily 可用项目字体 id）
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"shape","shape":"ellipse","at":0,"for":3,"box":{"x":0.6,"y":0.2,"w":0.3,"h":0.3},"fill":"#ff8800","rotate":15}]'   # shape: rect|ellipse|line|arrow; fill/gradient/stroke/radius/rotate
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"text","text":"最高26888元","at":0,"for":3,"animation":{"preset":"slide-up","inDuration":0.5,"outDuration":0.3},"style":{"fontSize":64,"color":"#ffffff"}}]'   # text animation: fade|slide-left|slide-right|slide-up|slide-down|scale|typewriter
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"shape","shape":"ellipse","at":0,"for":4,"box":{"x":0.35,"y":0.3,"w":0.3,"h":0.3},"fill":"#ff8800","animation":{"preset":"slide-up","inDuration":0.4,"delay":0.2,"easing":"back","loop":"pulse","loopPeriod":1.5},"keyframes":[{"at":0,"scale":0.8},{"at":0.4,"scale":1,"easing":"back"},{"at":2,"rotate":25}]}]'   # any overlay kind animates; delay/easing/distance/loop + keyframes (local seconds)
vivat timeline jianying cut --out cut-draft                # 剪映/CapCut draft folder (draft_info.json, draft_meta_info.json, Resources/, scaffold); --install adds it to the editor's draft library; --flavor capcut
vivat timeline jianying-otio cut --out cut.otioz           # 剪映专业版 12.0+ OTIO exchange package (content.otio + media/)
vivat gen audio --model <tts> --prompt "欢迎收看" --json         # TTS is gen (orthogonal to timeline editing) → audio asset; place it with apply add_clip src asset:<id>
vivat gen transcription cut/voice.wav --format both --json      # ASR is gen → text + SRT assets; add cues with apply add_subtitles
vivat timeline apply cut --ops '[{"op":"add_subtitles","srt":"1
00:00:01,000 --> 00:00:02,000
你好
","sourceClipId":"c1"}]'   # source seconds clipped to the clip window & mapped through in/start/duration/speed
vivat timeline apply cut --ops '[{"op":"auto_edit","trackId":"video-1","beats":[...],"sources":["a.mp4","b.mp4"]}]'   # cut on beats / downbeats / segments
vivat timeline apply cut --ops '[{"op":"cut_on_beats","clipId":"c1","mode":"beats"},{"op":"apply_ducking","id":"bgm","sourceTrackId":"dialogue"}]'
«««

The timeline is rendered by the system Chromium (WebCodecs). If no browser resolves,
timeline tools are hidden from MCP and «vivat browser status» explains why.

«vivat serve» starts the local daemon + WebUI (assets / generate / tasks / timeline / config).
It prints a WebUI URL carrying «?token=…»; «/api/*» (except «/api/health») needs that token as
«Authorization: Bearer <token>», «X-Vivat-Token», «?token=» or the «vivat_token» cookie
(token file: «$VIVAT_HOME/serve-token»; override with «--token» / «VIVAT_SERVE_TOKEN»;
«--no-auth» disables it). Cross-origin browser requests and non-loopback «Host» headers
are refused.

WebUI pages and how they use the asset library:

- **Overview** — daemon status. **Config** — provider management (add / edit / test / delete) and settings (browser path/channel, storage/OSS with secrets write-only, tools allowConfig/disabled) plus the redacted effective config and tool catalog. Writes go through «POST /api/providers» / «PUT|DELETE /api/providers/<id>» / «POST /api/providers/<id>/test» and «PUT|PATCH /api/config» (secrets are never returned; blank or «<redacted>» keeps the stored value), with «GET /api/protocols» feeding the protocol picker.
- **Assets** — browse the library and **upload files** (file picker → «POST /api/assets»,
  multipart bytes from the browser or JSON «{"path": …}» for a file on this machine; content
  addressed and deduplicated).
- **Generate** — the form's image refs accept a path, a URL, «asset:<id>» or a bare
  «asset_<id>». Below the image refs there is an **image asset picker** (image assets from
  the library) with **«+ add as image ref»**, which appends «asset:<id>» to the list — so a
  picture uploaded on the Assets page (or produced by an earlier generation) is used as a
  reference without typing ids by hand. «dry run» previews the plan.
- **Tasks** — generation jobs. **Timeline** — preview only: enter a timeline path and the page plays it
  in an iframe with the browser runtime («/api/timeline/preview»); editing, check, snapshot and export
  are CLI / MCP / «/api/timeline/*».

Every WebUI action is the same API the CLI uses («/api/assets», «/api/generate»,
«/api/timeline/*»), so anything visible in the dashboard is scriptable.

**Reference media transport.** Each media kind (image / video / audio) reaches a provider one of three ways:
«upload» — the protocol declares a native Files API / asset library (its manifest has an
«upload» block): vivat posts the media there first and the request references the returned id
(no object storage involved); «url» — the protocol requires public media URLs
(«requiresPublicUrl»): inline references are uploaded to the configured object storage **only
for those requests, on demand** (content-addressed, uploaded once per sha256, TTL-managed);
«inline» — the data URL stays in the request. «vivat protocol show <id>» lists «uploadKinds»
and the per-kind «mediaTransports» defaults; «vivat gen … --dry-run» prints the resolved
«mediaTransports» and notes. A provider instance can override per kind (or for all kinds via
«transport.media»): «vivat config set providers.<id>.transport.image url|inline|upload» —
this is how a third-party gateway that does not implement the upstream Files API is pinned to
«url» (object storage) or «inline». Object storage config: «vivat config set storage.backend oss»,
«storage.oss.provider/.bucket/.endpoint/.accessKeyId/.accessKeySecret» (optionally
«.publicBaseUrl», «.pathPrefix», «.objectTtl» — default never expire («0»), set e.g. «7d» to opt into expiry). The local asset
library is the authority; bucket objects are a disposable cache: an expired entry is
re-uploaded on next use, and «vivat storage gc [--dry-run]» deletes expired objects (best
effort — pair it with a bucket lifecycle rule on «<pathPrefix>/viv/»). «vivat storage status»
lists the materialized objects and their expiry, together with a local section (assets, jobs,
export-jobs, tmp runs and their sizes). «storage gc» also prunes locally: scratch runs under
$VIVAT_HOME/tmp (or $VIVAT_TMP) older than «--tmp-max-age» (default 24h) and finished
export-job records/logs older than «--export-jobs-max-age» (default 168h); running export jobs,
generation jobs, assets and anything a draft or timeline references are never touched.
Without native upload or storage, pass an
http(s) URL yourself or the request is refused with a clear error. Drafts and scratch (no global project): there is no project/canvas registry — the working
directory is the context, and external callers address work by path or asset/job/timeline ids.
An optional «draft.json» (vivat draft init|show|add|pick|rm [dir]) lists entries with roles,
notes and one selected item: asset ids, job ids, timeline directories (relative) or plain files
(imported into the asset library when added — the draft stores no media copies). Removing an
entry never deletes the asset. Scratch files get a home from «vivat tmp» (a fresh run directory
under $VIVAT_HOME/tmp or $VIVAT_TMP); they are expendable and not referenced by drafts or
timelines — promote one with «vivat asset add» when it should survive.
Provider-side upload ids
are cached per tenant — protocol + endpoint + a credential fingerprint (HMAC of the keys with a
local salt, never the key itself; provider names are not part of it) — so the same asset is
uploaded once per account and reused until the protocol's declared upload TTL runs out; rotating
a key starts a fresh scope and re-uploads automatically.

Every command supports «--json» (stable «vivat.cli-*@1» envelopes) and stable exit codes:
0 ok · 1 error · 2 usage · 3 auth · 4 approval · 5 timeout · 6 capability missing.

## Cloud media tool routing (image / video / audio)

Local deterministic ops are free and need no provider: «vivat image» (info/resize/thumbnail/crop/rotate/convert), «vivat video» (probe/trim/split/compress/crop/mute/extract-audio), and timeline ops (crops, masks, overlays).

Cloud media tools are configured providers with «kind=processing» and manifest media «actions». Do not assume a provider by name — discover what this user actually has configured:

- **Gateway scope:** the vivat-api gateway is a curated subset of common models/tools and does not proxy every protocol. Many processing tools (e.g. AI MediaKit cutout / image-enhance / video matte / video enhance / video depth / voice-separate) are direct-channel providers configured with the vendor's own API key via «vivat provider add --protocol <provider-id>»; «vivat connect vivat-api» only imports what the gateway catalog exposes. An empty «models list --action <action>» means configure a direct provider (or pass «--provider/--model»); never assume gateway support for an action.

- «vivat models list --action <action>» / MCP «vivat_models action=<action>» lists configured candidates (id/provider/model fields, actions, description; CLI «--full» adds protocolParams/imageParameters); when none are configured it also returns «bundledProviders» declaring that action so the agent can tell the user how to configure one.
- Fixed processing tools without a model parameter (e.g. MediaKit «volcengine-mediakit-enhance-video», «volcengine-mediakit-video-depth») auto-register an implicit model equal to the provider id on «vivat provider add» — no «--model» flag needed; use «--action video-enhance» / «--action video-depth».
- «vivat gen image|video|audio --action <action> [--ref|--video-ref|--audio-ref …]» / MCP «vivat_generate action=<action>» resolves the configured candidate: one candidate runs; multiple return an ambiguity error listing every candidate (then pass «--provider/--model»); none returns the bundled providers declaring that action and how to configure one.
- Action calls use default parameters. For non-default options inspect the candidate with «vivat models list --action <action> --full --json» (option namespace is «--opt <provider-protocol-id>.<key>=…» as shown in protocolParams), then call it with «--provider <p> --model <m>».
- Audio separation choice: for a standard 2/3-track split (vocals / background music / sfx) from an audio or video file, prefer the action «voice-separate» (alias «audio-separate»; MediaKit separate-voice, fixed scenes, cheap per input minute). For prompt-defined custom tracks (specific speakers / up to 6 tracks / composite) use Seed Audio 1.5 audio separation (provider protocol «volcengine-ark-audio-separate» / gateway «vivat-api-seed-audio-separate», load skill «seed-audio-separate», no action); if the user has not configured a voice-separate provider, «--action voice-separate» lists how to configure «volcengine-mediakit-separate-voice» (MediaKit API Key, model «separate-voice»).

| Need | Action | Notes |
| --- | --- | --- |
| Image cutout / background removal | «cutout» / dedicated «vivat image cutout <ref>» | dedicated engine: local model when installed («vivat cutout install» → BiRefNet-lite 512 mix 45.7MB), otherwise online provider; «--action cutout» selects a configured provider explicitly |
| Image quality enhancement / upscale | «image-enhance» | MediaKit enhance-image (sync); optional «--opt volcengine-mediakit-enhance-image.tool_version=standard|professional|max», «multiple», «target_width/height» |
| Generative layer decomposition | «layer-decomposition» | redraws transparent PNG layers (not a faithful cutout) |
| Video matting | «video-matte» | generic; specific actions «video-matte-portrait» / «video-matte-greenscreen» |
| Video enhance | «video-enhance» | local resize/compress is «vivat video compress» (free, deterministic) |
| Video depth | «video-depth» | — |
| Audio separation (vocals / background / music / sfx) | «voice-separate» (alias «audio-separate») | MediaKit separate-voice: fixed scenes «Audio»/«Music» (2 tracks), «Drama»/«Narrate»/«Game» (3 tracks); audio or video input; 0.07 CNY/min input duration. Prompt-driven up to 6 tracks/speaker split → Seed Audio 1.5 «seed-audio-separate» (no action). |

No bundled cloud mask / multi-entity segmentation / erase / smart-crop / expand tools: CVProcess and the AI MediaKit erase/smart-crop/expand image tools were removed (duplicated local/built-in tools, weaker quality). For plain cutout, «vivat cutout» uses the local BiRefNet mix model by default; optionally configure the MediaKit cutout provider: vivat provider add mk-cutout --protocol volcengine-mediakit-remove-image-background --key-env MEDIAKIT_API_KEY --model remove-image-background, then vivat cutout config engine=online provider=mk-cutout model=remove-image-background (or --engine online --provider mk-cutout). For mask/multi-entity/erase/expand use a generation edit provider or a third-party plugin; plain rectangle crop is local «vivat image crop» (free).

Each tool's concrete options, limits and price live in its manifest docs («vivat protocol show <protocol-id>»; protocolParams in «vivat models list --full --json»), not in this skill. If an action resolves to an ambiguity, compare candidates' protocolParams/description and pick explicitly. Use «--dry-run» on a resolved action call before spending.

## MCP usage

Attach vivat to an agent over stdio MCP (default pack «core»: generate / understand / recording / image / task / asset / models / timeline):

«««bash
vivat mcp --print-config claude     # JSON snippet (also codex / cursor / json)
vivat mcp --install claude          # write the client config for you
vivat mcp --pack all                # expose every tool (adds config, doctor)
vivat mcp --list-tools              # what would be exposed
«««

### Surfaces (named exposure presets)

A surface is a named, persisted narrowing of the tool and model plane. Installing plugins or
providers only adds to the inventory; a surface decides what this entry point may use.

«««bash
vivat surface set video-editor --packs video-editor --exclude vivat_config \
  --providers ark-main,deepseek --models 'seedream-5-lite,seedance-*,deepseek-chat' \
  --default image=ark-main/seedream-5-lite --max-schema-bytes 20000
vivat surface list --json                     # all surfaces
vivat surface show video-editor --json        # definition
vivat surface resolve video-editor --json     # what it exposes right now (tools, bytes, models)
vivat mcp --surface video-editor --install claude   # bind it into the MCP client config line
vivat gen image --surface video-editor --prompt "…"  # CLI: --surface or VIVAT_SURFACE
«««

A bound surface is enforced, not just advertised: tools outside it are refused, providers/models
outside it fail resolution (errors list what is allowed), and «vivat_config» writes follow
«tools.allowConfig && surface.policy.allowConfig». «--pack»/«--tools» only narrow a bound
surface. «vivat tools ls --surface <name>» previews the enabled set and its schema byte budget.

MCP tools: «vivat_generate», «vivat_understand», «vivat_ask», «vivat_recording», «vivat_image», «vivat_video», «vivat_ocr», «vivat_task», «vivat_asset», «vivat_models», «vivat_voices», «vivat_project», «vivat_timeline» (core; «vivat_ask» is the call_llm-style subtask door over text files + images sharing the same immutable thread store (llmthread) as understand; «vivat_asset» action=add imports local files, action=delete removes an asset and prunes its vector records; «vivat_understand» is the cloud-only high-level workflow — routes auto|native-video|frames-audio|audio|frames|transcript|transcript-frames (auto order: frames-audio > audio > transcript-frames > frames > transcript; native video is opt-in via --mode native-video and never picked by auto because provider-side video processing often samples fixed low fps; explicit --mode native-video supports --from/--to via lossless trim, --no-audio via lossless mute, and --fps as provider-side video sampling mapped to protocol request.videoFps / video part.fps, but rejects --sampling/--frames), sampling auto|timeline|changes, fps, from/to window, frames 0-24|off (auto default grows with length: one per 3s, 6-24; explicit up to 24; identical consecutive frames are collapsed and reported, first+last kept), audio, thread; route selection uses facts + model inputCaps (vivat_models: manifest referenceInputs image/video/audio, source manifest:<protocol>|config:<key>|protocol-default, overridden by models.capabilities.<provider>://<model> inputs text|image|audio|video, maxImages, audioMaxBytes, audioMaxMs; maxImages only appears when configured), refusing explicit modes that do not fit with the missing reasons; prepared evidence (frames/audio/remux/transcript) is cached by signature under $VIVAT_HOME/threads/prepared — cache files, never asset-library entries — and thread handles replay/branch history; «vivat_recording» is the local source inspector (read-only): probe (metadata), frames (timeline/changes/auto, threshold, fps, from/to, first/last, include_ends, max_edge), analyze (local picture-change measurement: candidate windows with windowMs/peakMs/score/needsVerification/suggestedFollowUp, heuristic hints heuristicType/hintOnly/hintCuts only; data timelines colorTimeline/changeTimeline (<=60 buckets) and best-effort audioEnergyTimeline (<=120 rms points); fps 0.1-10 (default 2 = 0.5s/sample), from/to, max_samples (default 600, 10-1000), max_edge, threshold, window closed [from,to]), sheet, beats; legacy aliases audio/mute remain for compatibility but are deprecated in favour of vivat_video; «vivat_image» local image ops: info, resize, thumbnail, crop, rotate, convert; «vivat_ocr» local PP-OCRv6 small subtitle/visible-text OCR on a video or image (mode subtitle|detailed, fps, max_frames, from/to, min_score, min_duration, max_edge, out, format, save; draft by default, save=true stores an SRT subtitle asset with Source.kind=ocr + Parent source asset; needs the system Chromium render host and an installed OCR model: vivat_models install target=ocr); «vivat_video» deterministic single-file media transforms without a timeline: probe (alias), trim (from/to seconds; lossless packet-copy remux by default, reencode=true for exact WebCodecs encode), split (at[] cut times; lossless by default), compress (width/height preserving aspect, fps, bitrate kbps, quality, container mp4|webm), crop (x/y/w/h source pixels + optional width/height), mute (lossless remux), extract_audio (MP3, optional from/to) — outputs default to scratch files, save=true stores a library asset (asset id + blob path); the same save rule applies to vivat_image transforms/cutout and vivat_recording save=true; non-probe actions need Chromium;
«vivat_project» manages named vivat projects (stored in $VIVAT_HOME/projects; a folder holding «vivat.project.json» with timelines and shared «media/», «fonts/», «templates/», «notes/»): actions «list» (all named projects), «create» (new project by «project», initial timeline with generated opaque id and name «时间线 01»), «project_rename» (existing «project» + «new_name»; the project id stays the same and names stay unique), «state», «timeline_create» (project + optional name; id generated automatically), «timeline_duplicate» (from id/name + optional name; new id generated), «timeline_rename», «timeline_remove», «timeline_move» (id/name + position; 0 = default), «export» (named export: «timelines» array of ids/names or «all» + export options; background=true launches one detached job per timeline/preset). Timelines are ordered: the first timeline is the project's default. Every timeline can be renamed (name only; ids are generated as random short strings and never change) and reordered; only the last remaining timeline cannot be removed. Pass the project name/id as «project» in «vivat_project» and «vivat_timeline» (e.g. «project: "我的短剧", timeline: "ep01"»); the active project/timeline ids also arrive in the Agent context prompt as «vivat_project», «vivat_timeline» and «vivat_timelines». «vivat_timeline» is always advertised (rendering actions need the system Chromium; pure actions work without it); its schema requires only action — path is required for timeline actions (or use project + timeline) but not for vocabulary/templates/fonts/components. Actions «state», «check», «vocabulary», «preview»,
«apply» (atomic ops batch + revision guard + diff), «snapshot» and «storyboard» return image blocks, «analyze» measures cuts/motion peaks on rendered frames (JSON), «export» renders mp4/webm/mp3/gif/webp into an asset);
«vivat_config» (provider list/show/test/add/remove — writes need tools.allowConfig=true),
«vivat_doctor» (all pack).
Results never hand you file bytes. The shared audio prompt-writing rules live in the capability skill «audio-prompt» (listed in the usageSkills of every capability=audio model); model/provider-specific usage (Seed Audio 1.5 T2A/TA2A/TI2A/video_ref, dubbing, separation, Doubao TTS voices and subtitles, and plugin-contributed workflows) lives in scoped skills: «vivat skill list», «vivat skill show <name>»; each model in «vivat models list --json» names its «usageSkills» and «limitations».

Transcription and subtitles: «vivat gen transcription --audio-ref <audio|asset:<id>>» (openai-transcription /
whisper-cpp-transcription / volcengine-transcription / minimax-transcription) returns the timed segments
in «transcription», plain text in «text», and by default («--format both») stores two assets: the transcript as
«text/plain; charset=utf-8» and as an SRT asset («application/x-subrip», mediaType text; «--srt file.srt» also
writes the SRT locally). «--format text» stores only the text asset, «--format srt» only the SRT asset
(MCP: «transcript_format»). SRT ↔ timeline:
«vivat timeline srt import <cut> <file.srt|asset:<id>|-> [--offset seconds] [--replace] [--preset subtitle]
[--expected-revision N] [--dry-run]» adds caption overlays (ids «cue_N», flattened to one line, revision +1,
same diff/guard as apply) and «vivat timeline srt export <cut> [--out file.srt]» writes the caption track
back to SRT. MCP: «vivat_timeline» actions «srt_import» ({srt | srt_path | asset, offset, replace, preset,
expected_revision, dry_run}) and «srt_export» (returns the SRT as an asset + file:// resource_link).
Captions are burned into snapshot/storyboard/export frames through the caption track.

Audio prompt writing: every capability=audio model lists «audio-prompt» in usageSkills (shared prompt norm) alongside its own dialect skill. Dubbing, audio separation and plugin-specific workflows: load the model usage skill («vivat skill show seed-audio-dubbing» / «seed-audio-separate»; installed plugins may contribute their own skills). When a protocol needs public media URLs («mediaTransports.<kind>=url» or «requiresPublicMediaUrls»), configure «storage.oss» so local/asset references are materialized, or pass http(s) URLs; «vivat models list --json» reports each model's «mediaTransports», «publicUrlMaterialization» and «limitations».

Asset → object-storage URL for remote APIs (video dubbing / translation takes a subtitle URL):
Generation jobs are tracked across restarts: each job record (jobs/<id>.json) stores the pid,
last stage, upstream remoteTaskId/resultId and a sanitized resume context (provider, protocol,
model, prompt/options/extra, media roles only — no payloads). «vivat task list|show» reports
status running / succeeded / failed / canceled / interrupted (a running job whose process is gone
reads interrupted); failures keep the error message and any partially stored assets. «vivat task
resume <id>» continues polling that remote task (same task id, no new create) and stores its
result; «vivat task cancel <id>» asks the provider to cancel when the protocol supports it and
marks the job canceled. For a vivat-api gateway provider with an in-flight non-stream request, local cancel stops only
the helper/wait; the gateway request is detached from the client connection and may still complete and bill actual
usage — job.cancelNote records this warning (there is no gateway-side non-stream cancel/refund). MCP: «vivat_task» actions list / show / wait / resume / cancel; list returns compact summaries (id/status/capability/model/createdAt/assets) with limit (default 20) / offset / since (RFC3339, YYYY-MM-DD, 24h) / full=true (complete records; details also via show).
Every non-dry-run generation is a task: «vivat gen …» (and MCP «vivat_generate») reserves a job id, writes a request spec and launches a detached helper («gen <capability> --request-file … --job-id … --json»), then waits for the terminal job record and prints its result. Because the helper owns the HTTP call, a caller timeout or disconnect never loses a paid synchronous response (e.g. MiniMax H3 image): the helper finishes, stores assets and the result payload on the job, and «vivat task show <id>» / «vivat task wait <id>» / MCP «vivat_task» retrieve it. With «--background» (MCP background=true) the command returns the running job id immediately. «vivat task wait <id> [--timeout 30m] [--poll-interval 1s] [--json]» blocks until terminal: exit 0 succeeded, exit 1 failed/canceled/interrupted, exit 5 timeout (the job keeps running; nothing is cancelled). Default upstream timeout is 30m for generation (gen/resume and MCP timeout_seconds default 1800; pass a larger --timeout when needed). For protocols that accept an idempotency/cache key (manifest request.extra.idempotencyKey, e.g. Idempotency-Key / X-Api-Request-Id / X-Api-Resource request id), pass «--idempotency-key <key>» (MCP idempotency_key); value «auto» derives a stable key from the request content (same inputs → same key) so a retry can hit the provider cache instead of paying twice. The key is recorded on the job and in a local ledger ($VIVAT_HOME/idempotency, 7 days): submitting the same key with the same request returns the existing job instead of calling the provider again, while the same key with a different request is rejected as an idempotency conflict; omit the key (or pass a new one) to force a fresh generation. Background and dry-run cannot be combined. Upstream-async jobs stay resumable via task resume; a synchronous job whose helper died can only be retried manually (reuse the same --idempotency-key so the provider may return the cached result).
«vivat asset url <asset_<id>> [--json]» (MCP «vivat_asset {action:"url", id}») uploads the asset blob on
demand to the configured object storage — content-addressed, extension preserved (<sha>.srt /
<sha>.txt / …), governed by storage.oss.objectTtl, re-uploaded after expiry, «vivat storage gc»
cleans expired objects; the local asset library stays the authority. Works for any kind, e.g.
ASR SRT asset → URL → dubbing API. Needs object storage configured (storage.backend=oss; otherwise
it exits with the capability code and an actionable message).

«vivat_timeline» «snapshot» / «storyboard» / «export» answer with
a text JSON block (carries «asset» and «path») plus a «resource_link» content block whose
«uri» is a «file://» path to the stored blob (and whose description names «asset:<id>») — pass
that path to tools that read files, or pass «asset:<id>» back to vivat commands.
Snapshot and storyboard are the same: text + «resource_link»; their pictures live at
the linked file — vivat never returns image or file bytes (no «image» blocks, no
base64) over MCP. To look at a frame, open the linked path with your own image tool.
Asset metadata/paths are available through «vivat_asset» (show now includes the local blob path; list / url); image transforms return info describing the new asset (source in source) and ask marks content-deduplicated results with reused/reusedAssets. CLI gen/understand/ask accept --quiet (answer text, or one asset id per line). MCP exposes tools only (no resources surface).

## Built-in agent («vivat agent»)

vivat has a built-in media agent (CLI + WebUI Agent tab). It uses only vivat's own tools (surface/pack
filtered), asks for approval before paid/write calls, honours a step cap and a run budget, and keeps its
state as plain files under «$VIVAT_HOME»: «sessions/*.jsonl», «MEMORY.md», «USER.md», «skills/<name>/SKILL.md».

«««bash
vivat agent "生成一张海边落日图并告诉我 asset id"            # one-shot (quote multi-word prompts)
vivat agent "用 vivat_models 列出模型" --json --max-steps 3  # NDJSON events + vivat.cli-agent@1 envelope
vivat agent --session sess-… "继续"                         # resume a session (--resume = latest)
vivat agent --resume                                        # interactive REPL in a terminal (/help lists slash commands)
vivat agent --yes "…" --max-cost 0.5                        # auto-approve; --max-cost is in the primary currency (default USD) and needs a matching price pack
vivat agent --yes "…" --max-cost 5 --max-cost-currency CNY  # explicit budget currency for the run
vivat session list | show <id> | tree <id> | fork <id> --entry <eid> | clone <id> | rm <id>
vivat memory show | append "…" | edit --text "…" | clear [--user]
vivat skill list | show <name> | new <name> [--description "…"]
«««

Notes: session entries record per-step token usage («vivat session show» prints tokens with
«reported»/«estimated»); «vivat usage» sums job billing only (agent text steps are not included).
Money: price packs keep their own currency; exchange rates are USD-anchored (1 USD = rates[X] X, built-in
CNY = 7.2). «--max-cost»/«max_cost», the agent run budget and usage totals default to the primary currency
(config pricing.currency, default USD; see «vivat price rates --json»), or an explicit currency via
«--max-cost-currency» / MCP «max_cost_currency» (converted through USD). CLI JSON results (gen / task / usage /
agent final event) carry «baseCurrency» (the primary currency); switch it once with «vivat price currency CNY»
and it takes effect on the next call — no restart and no cached tool/schema change.
Tool policy classes: read/local run automatically, write/spend require confirmation («--yes» in
non-interactive runs; the WebUI pauses the run and shows an approve-once / always-for-this-run /
reject card). No external MCP client or shell tool is available to the built-in agent.
Debug upstream exchanges with «vivat gen ... --trace» or «VIVAT_TRACE=1»: each HTTP call is appended to «$VIVAT_HOME/traces/<job>.jsonl» as JSONL (Authorization/API-key headers and credential fields replaced; media data URLs/base64 kept verbatim so sent frames are inspectable; long non-media text truncated; non-JSON binary bodies summarized; status/duration/response summary kept); the gen result prints «trace: <path>» (JSON field «trace»). Traces therefore contain media content — treat them as private.
«vivat agent --help» lists all flags (multi-line prompts: pipe on stdin or end a REPL line with «\»).

## Progressive disclosure

- L0 (cheap): «vivat models list --json», «vivat tools ls --json».
- L1 (help): «vivat gen image -h», «vivat tools packs --json».
- L2 (contract): «vivat protocol show <id> --json» (parameters, requiresPublicUrl, docs length),
  «vivat config show --json» (redacted).
- Protocol discovery: «vivat protocol list [--capability text,image,video,audio,transcription] [--kind generation|processing] [--provider <id|glob>] [--vendor <text>] [--search <text>] [--requires-public-url] [--by-provider] --json»; filters combine with AND, filters accept comma-separated/repeated values, «--by-provider» returns provider-level rows/details (each provider's own capabilities/kind/requiresPublicUrl).

## Workflows

1. **Generate an image**: pick a «<provider>://<model>» ref from «vivat models list» →
   «vivat gen image --model <provider>://<model> --prompt "…" --json» → read «assets[0].id».
2. **Image-to-video**: «vivat gen video --first-frame asset:<id> [--last-frame asset:<last>] --prompt "…"» — first/last frames get media roles «first_frame» / «last_frame»; plain «--ref» images are «reference_image» (prefix form «--ref first_frame=<ref>» also works; the colon form «first_frame:<ref>» is accepted too). MCP «vivat_generate»: «first_frame_ref» / «last_frame_ref», or «image_refs» entries prefixed «first_frame=» / «last_frame=».
   **Text / understanding**: «vivat gen text --provider <p> --model <m> --prompt "…" [--ref asset:<id>] [--system "…"] --json» — the model output comes back in «text» (and «reasoning» where the protocol returns it) and is also stored as a text asset; multimodal-looking protocols (Gemini generateContent, Ark Responses, Qwen native, Kimi/DeepSeek/MiniMax chat) take image/video refs as «--ref»/«--video-ref».
3. **Reuse / inspect**: «vivat asset show asset_<id> --json», «vivat task show <job>».
4. **Video replication without the shell**: «vivat_recording probe <ref>» (facts; optionally «vivat_recording analyze <ref>» for candidate change windows — heuristicType/hintOnly and hintCuts are heuristic hints, not final verdicts; a closer look at a candidate can use «vivat_understand from/to fps=8-10» — recording stays independent of understand) → «vivat_understand <ref>» (default replication analysis: shot list, style, audio, per-shot generation prompts + timeline plan; when strong candidates exist (score>=0.60 or hist>=0.30) the result is marked preliminary=true (text starts with "Preliminary, unverified:") and includes motionCandidates/needsFollowUp/followUps; --mode native-video is opt-in (model must declare video input; supports from/to trim and no-audio mute), otherwise frames/audio/ASR routes; follow-up questions via thread) → generate assets with «vivat_generate» (image/video/audio/transcription) → «vivat_timeline» action «create» (MCP) / «vivat timeline create <name>» (auto-creates a single-timeline project) → «apply» clips/overlays/audio/subtitles → «check» → «snapshot»/«storyboard» → «export» (mp4/webm/mp3) → handoff «jianying_otio»/«fcpxml» if needed. No shell is needed: asset ids flow between tools, frames/audio are extracted locally by Chromium, and all model work (ASR/vision via configured cloud providers; hard-subtitle OCR can run locally with «vivat ocr» — PP-OCRv6, explicit draft/--save — or via a vision prompt).
5. **Edit a timeline**: «vivat timeline state <dir> --json» → «vivat timeline apply <dir> --ops '[…]' --expected-revision N --dry-run» → apply for real → «vivat timeline check <dir>» → «vivat timeline snapshot <dir> --at <s>» (or «storyboard») to check the frame → «vivat timeline preview <dir>» plays it in a browser. Always pass «--expected-revision» and re-read «state» on a revision conflict. On a long timeline narrow «state» with «--track <id|index>», «--kind <track kind>», «--from/--to» (overlap window, seconds), «--limit N» and «--no-text» (omit caption bodies) — the tracks index stays complete and the filtered answer echoes «filter» plus «clipsTotal/overlaysTotal» and truncation flags; «vivat timeline read <id>» shows one clip / overlay / track / marker in full (transform, crop, opacity, effect, keyframes, speed, transition, style, box, animation, component, shape … — the fields state leaves out) with prev/next ids in its track; «vivat timeline grep <pattern> [--what clip|overlay|marker|track]» searches overlay/caption text, sources, clip generation payloads and marker names; «vivat timeline at <t>» lists every clip and overlay playing at a time (offset, remaining, clip sourceAt = in + offset × speed); «vivat timeline refs <id|asset:…|src>» finds where an entity, asset or source path is used; the MCP timeline tool has the same actions (state filters, read, grep, at, refs) and HTTP has /api/timeline/read|grep|at|refs. Timeline ops: tracks «add_track» (kind, language, style, at — without at it lands above its own kind: video above video, graphics between video and captions, caption/text above their kind, sound last; later tracks paint above earlier ones) / «remove_track» / «move_track» (trackId, index) / «set_track» (language, style, locked, hidden — hides only a track's picture; sound is controlled by muted/solo/volume, so a hidden video track or hidden graphics media overlay keeps its sound unless muted; a legacy hidden audio track is treated as silent — muted, solo) / «set_track_audio» (muted, solo, volume, fadeIn, fadeOut); clips «add_clip» (src, start, duration, in, trackId, volume, muted, fadeIn, fadeOut) / «move_clip» (start) / «trim_clip» (head, tail | in, duration) / «split_clip» / «remove_clip» / «duplicate_clip» / «cut_at» (times[]) / «ripple_delete» / «close_gap» / «remove_gaps» / «freeze_frame» (at, duration, ripple) / «set_speed» (ripple default true); picture «set_transform» / «set_opacity» / «set_crop» (x,y,w,h | clear) / «set_blend_mode» / «set_effect» (preset, brightness, contrast, saturation, hue, blur, regions[], clearRegions, key {color, similarity?, softness?, spill?}, clearKey, outline {color?, width?}, clearOutline) / «set_keyframes» / «clear_keyframes» / «set_mask» (clip, shape rectangle|ellipse|polygon, x,y,w,h, feather, expansion, inverted, opacity, points, keyframes) / «clear_mask»; sound «set_audio» (volume, muted; clip or media overlay) / «set_fade» (fadeIn, fadeOut) / «set_audio_transition» (kind crossfade, duration; incoming clip at a same-track cut) / «clear_audio_transition» / «set_master_fade» (fadeIn, fadeOut; whole-cut mix) / «set_automation» (points[{time,value}]) / «set_audio_effect» (highpass, bass, mid, treble, compress, normalize, denoise, clear) / «clear_ducking»; text «add_overlay» (flat fields or nested overlay{kind,start,duration,…}; preset subtitle without kind → caption) / «update_overlay» / «remove_overlay» / «move_overlay» (trackId) / subtitle batches «add_subtitles» (srt | path | cues[{start,end,text}], trackId, preset, style, box, opacity, replace, sourceClipId — source-file seconds clipped to that clip's window and mapped through its in/start/duration/speed) / «clear_subtitles» / «shift_subtitles» (by, from, to, trackId) / «replace_subtitle_text» (find, replace, matchCase, wholeWords) / «dedupe_subtitles» (window) / «style_subtitles» (style, preset, range); transitions «set_transition» / «clear_transition» / «set_audio_transition» / «clear_audio_transition» / «set_master_fade»; «add_clip_take» / «set_clip_take» / «remove_clip_take» / «set_generation» / «add_clip_marker» / «update_clip_marker» / «remove_clip_marker»; «add_marker» (time, name) / «rename_marker» / «remove_marker» / «rename» / «set_settings». Time is seconds; durations accept for/duration and positions at/start. TLML also carries fade/volume/muted/blend/crop/effect/audio-effect/automation/ducking/takes/clip-markers/generation/keyframes/masks/markers, and «<title>» + «timeline-runtime.js» so the file previews as-is. Text templates («add_overlay» / «add_subtitles» accept template=<id> from «timeline templates»; unknown → error) and the font policy («style.fontFamily» must be one of the 14 project fonts by id/alias; restricted commercial families like 微软雅黑/苹方/方正/华文/东丽 and unknown names are rejected on write and reported by «check» as restricted-font / bad-font-family). Overlay animation (any overlay kind — caption/text/media/motion/shape): «add_overlay» / «update_overlay» accept animation{preset (fade|slide-left|slide-right|slide-up|slide-down|scale|typewriter), inDuration, outDuration, delay, easing (ease-out default|linear|ease-in|ease-in-out|back), distance (slide fraction, default 0.2), loop (none|pulse|float|sway|spin), loopPeriod (seconds, default 2)}; typewriter reveals characters on text/caption and fades other kinds. «set_overlay_animation» (id, preset | animation | clear). Explicit overlay timelines: overlays also accept keyframes [{at (seconds from the overlay start), x, y (box fractions), scale, rotate (deg), opacity (0..1), easing (per segment, default linear)}] via add_overlay/update_overlay or «set_overlay_keyframes» (id, keyframes | clear); keyframes compose with the preset motion (offsets/rotate add, scale/opacity multiply). TLML spells the tuning attrs «animation-delay / animation-distance / animation-easing / animation-loop / animation-loop-period» and keyframes as a JSON attribute «keyframes="[{…}]"». Also available: «auto_edit» (beats/downbeats/segments → arrangeOnCutPoints; probes source durations), «cut_on_beats» (Chromium WebAudio envelope → beats → cut), «apply_ducking» (trigger-track RMS → baked volume keyframes; presets subtle|moderate|aggressive|podcast), «detach_audio», «set_clip_animation» (fade-in/fade-out/fade/slide-*/scale-in/slow-zoom → keyframes; inDuration/outDuration/distance/easing), «set_overlay_frame» (media overlay frame width/color/radius, TLML frame-*).

TLML semantics (transitions, chroma key, masks, keyframes, overlays, state/check/export behaviour) are in the vocabulary JSON under «reference» (also docs/tlml-reference.md) and in each op's «commandCatalog[].notes». Commands «timeline probe <file> [--json]», «timeline beats --src <file> | <timeline> --clip <id> [--json]», «timeline loudness --src <file> [--json]», «timeline templates [--category c] [--json]», «timeline fonts [--json]», «timeline fcpxml <dir> [--out cut.fcpxml] [--json]», «timeline subtitles <dir> [--track <caption track>] [--out subs.srt]»; «timeline create <name>» auto-creates a single-timeline project whose timeline is also named <name> («--name» overrides the timeline name; project name is the global key, timeline id generated automatically), «timeline create --project <name> --name "<name>"» appends a timeline to an existing project (id generated automatically), and both write timeline-runtime.js beside index.tlml.html so the file opens directly from disk; timeline targets resolve by explicit dir/index.tlml.html path, project/timeline, a unique timeline id/name, or a project name for its default timeline (ambiguous names list the qualified candidates); each subcommand prints its flags with --help (or «vivat timeline help <cmd>»); «--no-save» on snapshot/storyboard/export skips adding render outputs to the asset library (export needs --out); «storyboard» supports --at t1,t2,... (exact times), --every with --from/--to/--offset, --format png|jpeg (or --out .jpg/.jpeg), up to 100 frames; «check --render» samples 6 frames across the whole timeline by default plus motion probes and accepts --from/--to/--every/--at/--samples (max 64); MCP actions «probe» (src) / «beats» (src or clip) / «loudness» (src) / «templates» (category) / «fonts» / «fcpxml» (FCPXML asset + resource_link) / «analyze» and «srt_export» takes track. Speech stays orthogonal to the timeline tool: synthesize with «gen audio» (MCP vivat_generate, audio capability) and place the audio asset with «add_clip src asset:<id>»; transcribe with «gen transcription» (MCP vivat_generate, transcription capability; «--format srt» gives an SRT asset) and add the cues with «add_subtitles» — pass «sourceClipId» to map the source file's seconds through that clip's window, start and speed; retake a lane with «clear_subtitles» then «add_subtitles». «add_clip» may omit duration when a probe is available. FCPXML carries the spine (first video track), gaps, other video/audio tracks as connected clips (lanes ±1..), speed/freeze timeMaps; transitions, overlays, effects, fades and volume are not carried. «jianying» returns the draft JSON (content, meta, media, warnings; flavor, name, os) and «jianying_otio» returns the .otioz as an asset + resource_link (name, cover).

Motion plugins: custom components can be installed globally under $VIVAT_HOME/motion/<namespace>/<name>/ (component.json + component.js, id must be <namespace>/<name>; builtin/ is reserved) with «vivat motion scaffold|validate|test|install|remove|pack|list|show|dir». Global components are discovered by «timeline components», «check», preview, snapshot, storyboard and export; precedence is builtin > timeline templates/ > project templates/ > global plugins. component.json adds "id" (plus version/three/fontFamily/defaultDuration/defaultBox/contentParams/params), component.js registers window.TimelineMotion.define({async mount(host,params), renderFrame(time), dispose()}); host = {canvas (OffscreenCanvas), width, height, fontFamily, loadImage(ref), videoFrame(ref, time), resolveAsset(ref), THREE?} where width/height are document pixels (not the overlay box), the canvas starts transparent (clearRect each frame), time is seconds since the overlay started, and overlay animation/keyframes apply outside renderFrame. It must be deterministic — validation rejects eval, new Function, fetch, XMLHttpRequest, WebSocket, EventSource, importScripts, Date, performance.now, requestAnimationFrame, setInterval/setTimeout, Math.random and localStorage/sessionStorage. Run «vivat motion guide» for the full authoring contract and «vivat motion show builtin/<id> --source» to read reference implementations. Graphics tracks take «<motion component="builtin/title-rise" at for [x y w h seed version]><param name value/></motion>» (built-in components: title-rise 标题上浮, glass-card-three 3D 毛玻璃卡片, lower-third 下三分之一姓名条, count-up 数字滚动, progress-bar 进度条, promo-badge 促销角标, countdown-ring 环形倒计时, confetti-burst 彩纸庆祝, karaoke-caption 逐字高亮字幕, bar-chart 动态柱状图, ranking-list 排行榜, line-chart 折线趋势图, chat-bubble AI 对话/打字机演示, kinetic-title 逐词遮罩/错位大标题, checklist 要点清单, quote-card 金句卡片, annotation-callout 圈注箭头, waveform-visualizer 音频可视化, donut-chart 环形占比图, vlog-stamp 时间地点水印, neon-flicker-title 霓虹/故障标题, score-stars 评分星级, image-parallax 图片2.5D视差运镜, logo-reveal-3d Logo 3D揭示, photo-card-3d 3D照片卡, product-stand 产品展示台, album-card 专辑/音乐卡片, screen-mockup 设备屏幕样机, before-after 前后对比, photo-wall 3D照片墙, previz-shot 3D导演预演分镜（scene/camera JSON + 镜头 HUD）, chapter-card 章节/前情提要卡, comment-card 评论/作者回复卡, cta-endcard 片尾关注引导卡, compare-vs 双方案VS对比, kpi-dashboard 数据看板/年度总结, spec-table 参数对照表, interview-split 双人访谈/播客分屏, timeline-events 时间轴/大事记; ranking-list items also accept «图片|名称|数值» where 图片 is asset:<id>/plugin-relative path; asset params accept asset:<id>, plugin-relative file, or http(s)/data URL: images load via host.loadImage(ref) in mount, videos load per frame via await host.videoFrame(ref, time) in an async renderFrame (ImageBitmap, close after use; snapshot/export/preview supported; image-parallax and screen-mockup take a video param too); component ids/params/default boxes from «timeline components --json»; manifest default box applies when x/y/w/h are omitted; params are typed by the component manifest, defaults merged by the host) and «<shape at for x y w h shape="rect|ellipse|line|arrow" fill gradient stroke radius rotate opacity blend/>» (gradient="linear-gradient(90deg, #a, #b 50%%)", stroke="6px #ffffff"). Ops: «add_overlay» kind=motion (component, params, seed, version) / kind=shape (shape, fill, gradient, stroke, radius, rotate) and «update_overlay» can retune them. «add_overlay» without a track picks the first track of the matching kind (graphics for media/motion/shape, text for text, caption for caption) that has no overlapping item in [at, at+for), and inserts a new track of that kind when every lane is busy — overlapping graphics/text items stack automatically instead of failing «check» with item-overlap; pass trackId (or 0-based track) to place an overlay on an explicit track (the kind must match). «check» reports unknown-motion-component / unknown-motion-param / bad-motion-param / bad-shape. Snapshot/export/storyboard pass the motion component sources (built-ins + <dir>/templates/<id>/component.js + component.json, Three.js for three:true) to the Canvas2D/Three.js motion host. «timeline jianying» builds the 剪映 / CapCut draft (flavor jianying|capcut, name, os): picture/sound tracks with per-clip volume/mute/fade/automation/transform/opacity, one text track per overlapping text lane, microsecond timing and UUID ids; «--out <dir>» writes a complete draft folder (Resources/ copies with rewritten absolute paths, draft_info.json, draft_content.json, draft_meta_info.json, draft_agency_config.json, draft_biz_config.json, draft_settings, performance_opt_info.json, timeline_layout.json and the scaffold dirs) and «--install» writes it into the editor's draft library and registers root_meta_info.json; without either it prints the draft JSON (content/meta/media/warnings). «timeline jianying-otio» writes a 剪映专业版 OTIO (.otioz) zip: content.otio (Timeline.1 with metadata.jianying) plus every referenced media file under media/ (stored uncompressed); cover is declared as an extra media reference. What neither carries (transitions, effects/filters, text animations, picture-in-picture, masks, timeline markers, unsupported keyframe curves…) is reported in warnings.

Export delivery: «--preset» (project|vertical|vertical-lite|square|landscape|sticker|sticker-small), «--container mp4|webm|mp3|gif|webp» (gif = transparent animated sticker with 1-bit alpha; webp = the same animation with 8-bit alpha, smoother and smaller; «--preset sticker» = 512×512 @ 15fps; a keyed + outlined clip is the classic 表情包 recipe), «--container webm --transparent» keeps the alpha channel as WebM VP9/VP8 alpha side data (sound included) — keyed footage/characters become an overlay layer for virtual scenes and compositing, and can be placed back on an upper track (ffmpeg/Chrome read the alpha; players that ignore WebM alpha show black), explicit «--width --height --fps --bitrate» (kbps) win over the preset, «--from/--to» slices the cut from 0; export jobs carry clip volume/mute/fades/volume automation/audio effects. Exports can run in the background (CLI and MCP): «--background» / action export with background=true starts a detached helper (job records under $VIVAT_HOME/export-jobs, one per preset), «timeline export --status [<job id>]» / status arg lists or polls (running/succeeded/failed/canceled with asset/out bytes and progress), «--cancel <job id>» / cancel arg stops it. Project fonts found in <parent of timeline>/fonts or <timeline>/fonts are served as @font-face rules (project id, catalog family name and aliases all map to the same file) and the snapshot/export page waits for document.fonts before its script runs, so canvas text and motion components draw with the font files; font load failures surface as render warnings. Font interception: restricted or unknown font families are refused by check / snapshot / storyboard / export always; a catalog font resolves from a project file (fonts/<id>.ttf|otf beside or inside the timeline) or the same commercial-safe font installed on this machine (noto-sans-sc / 思源黑体, 思源宋体, 得意黑…); only when neither exists is missing-font reported and snapshot / storyboard / export refuse — pass «--allow-font-fallback» (MCP allow_font_fallback) to draw with the fallback stack instead (restricted families still refused). Missing glyphs in a project font file are refused; an installed system copy has no file to check.

«preview» (CLI «vivat timeline preview <dir> [--ttl 1h] [--json]», MCP action preview) returns a signed preview link served by the «vivat serve» daemon on its own port (auto-starting vivat serve when none is running), or — with --ephemeral — starts a one-off loopback HTTP preview server (127.0.0.1; --port/--background/--ttl; foreground serves until Ctrl-C; the MCP action preview has no ephemeral fallback — it errors when no daemon can be started). A daemon link looks like «<serve>/api/timeline/preview/<folder>/bundle/index.tlml.html?preview=<hmac-token>»: the HMAC token is scoped to that folder and short-lived (--ttl), accepted only by the preview bundle routes and the media referenced by that timeline (/api/media?path=…&preview=…), so it opens without a session cookie and is reachable wherever serve is (LAN/反代/隧道). In both modes the page is rendered on request with asset:<id> rewritten to vivat-asset/<id>, and the embedded runtime, project fonts, custom motion templates (<dir>/templates/…), local media and asset blobs are served same-origin; nothing is written into the timeline directory and no file:// page is loaded (file:// remains only for MCP resource_link URIs and FCPXML media-rep paths). WebUI preview mounts the same bundle under /api/timeline/preview/<token>/bundle/ (so the runtime's ../fonts/ resolution stays inside the token prefix) and serves project fonts under /api/timeline/preview/<token>/fonts/ through the same ServePreviewResource; no fonts are embedded in preview pages. The MCP vivat_timeline tool is advertised even without Chromium: pure actions (state, apply, check, preview, probe, templates, fonts, components, fcpxml, jianying, jianying_otio, export status/cancel) run without it; rendering actions (snapshot, storyboard, analyze, export, beats, loudness, check with render=true) return a clear error when no browser resolves. Batch edits snap timeline times to the frame grid (quantizeDocument; source in stays as written); «apply --label» echoes a label. Interchange exports (fcpxml, jianying, jianying-otio) include a fidelity report (native/approximable/opaque counts; «--json» field fidelity, text appended). «check» validates project font files under <parent of timeline>/fonts or <timeline>/fonts when that directory exists (missing-font, bad-font, missing-glyph via sfnt/TTC cmap parsing; skipped when no fonts dir so fallback rendering deployments still pass) and «check --render» draws sample frames twice (render-failed / render-component-failed / render-nondeterministic / render-blank), spread across the whole timeline by default. «snapshot --clip <id> --edge first|last», «poster» alias, «fonts [dir] --json» adds installed status.

Frontend (WebUI Timeline) is preview-only; the full timeline tool surface is implemented (notPorted is empty).

## Pitfalls

- «ambiguous model …»: prefix the provider («<provider>://<model>») or set «models.defaults.<capability>».
- Provider not configured: «vivat provider add <id> --protocol <protocol> --key-env <VAR> --model <m>».
- Provider/model disabled locally: «vivat provider enable <id>» / «vivat models enable <provider>://<model>» (see «vivat models list --all» / «vivat provider show <id>»); disabling keeps credentials and model allowlist intact.

- Some protocols require a public media URL («requiresPublicUrl»); most accept inline data URLs from local files or assets.
- When a command fails, read stderr / the «--json» «error» field; do not retry billed generation blindly.
`, version.Version, skillIndex(home))
	md = strings.ReplaceAll(md, "«", "`")
	md = strings.ReplaceAll(md, "»", "`")
	return md
}

// skillIndex renders the auto-generated model/provider skills index for the
// external SKILL.md (from the live skill catalog for home).
func skillIndex(home string) string {
	list := List(home)
	if len(list) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## Model & provider skills (auto index)\n\n")
	b.WriteString("Load with `vivat skill show <name>` (built-in agent: the `skill` tool). Scoped skills apply to specific protocols/models or whole capabilities (e.g. `audio-prompt` for every capability=audio model).\n\n")
	for _, sk := range list {
		line := "- `" + sk.Name + "`"
		if sk.AppliesTo.Scoped() {
			line += " [" + scopeIndexHint(sk.AppliesTo) + "]"
		}
		if sk.Requires2() != "" {
			line += " (requires " + sk.Requires2() + ")"
		}
		if sk.Description != "" {
			line += " — " + sk.Description
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n")
	return b.String()
}

// Requires2 renders the skill's declared preconditions as a short list.
func (s Summary) Requires2() string { return strings.Join(s.Requires, ", ") }

func scopeIndexHint(sc Scope) string {
	var parts []string
	add := func(label string, vals []string) {
		if len(vals) > 0 {
			parts = append(parts, label+"="+strings.Join(vals, ","))
		}
	}
	add("protocols", sc.Protocols)
	add("models", sc.Models)
	add("providers", sc.Providers)
	add("capabilities", sc.Capabilities)
	add("modes", sc.Modes)
	return strings.Join(parts, " ")
}
