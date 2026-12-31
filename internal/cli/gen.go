package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/genbg"
	"github.com/vivat-ai/vivat/internal/indexbg"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/timefmt"
	"github.com/vivat-ai/vivat/internal/vindex"
)

func capabilityForGenKind(kind string) (protocol.Capability, bool) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "image":
		return protocol.CapabilityImage, true
	case "video":
		return protocol.CapabilityVideo, true
	case "audio", "tts":
		return protocol.CapabilityAudio, true
	case "transcription", "asr":
		return protocol.CapabilityTranscription, true
	case "text", "chat", "llm":
		return protocol.CapabilityText, true
	default:
		return "", false
	}
}

const genUsageText = `usage: vivat gen image|video|audio|transcription|text [flags]

Generate media, speech, transcripts or text through a configured provider.
Target: --provider <id> --model <model> (or --action <name>).

Examples:
  vivat gen image --provider ark --model seedream-5-lite --prompt "a cat" --aspect-ratio 9:16 --json
  vivat gen image --provider google --model gemini-3-pro-image --prompt "..." --ref ref.png --count 2 --json
  vivat gen image --provider <id> --model <model> --prompt "..." --layer-decomposition --layer-size 2K --max-images 8 --json
  vivat gen image --provider <id> --model <model> --prompt "..." --sequential --max-images 4 --json
  vivat gen video --provider ark --model seedance-2-0 --first-frame work/img/00a.png --prompt-file work/prompts/base.txt --duration 5 --resolution 1080P --aspect-ratio 9:16 --json
  vivat gen video --provider ark --model seedance-2-0 --ref first_frame=asset:asset_<id> --ref last_frame=asset:asset_<id> --prompt "..." --dry-run --json
  vivat gen video --provider <id> --model <model> --mode edit --video-ref clip.mp4 --prompt "change the sign" --json
  vivat gen video --provider <id> --model <model> --ref image=face.png --ref video=street.mp4 --ref audio=bgm.mp3 --prompt "图1 走进 视频1 的场景" --json
  vivat gen audio --provider minimax-music --model music-3.0 --prompt "upbeat" --duration 18 --json
  vivat gen transcription --provider ark --model doubao-seed-asr --audio-ref voice.mp3 --format srt --json

Common flags:
  --provider <id>  --model <model>  --action <name>
  --prompt "..." | --prompt-file <file>  --system "..."
  --ref <path|URL|asset:<id>>  (repeatable; kind prefix image= video= audio= srt= or role prefix first_frame= last_frame= reference_image=)
  --first-frame <ref>  --last-frame <ref>  --video-ref <ref>  --audio-ref <ref>  --srt-ref <ref>
  --aspect-ratio/--size  --resolution  --quality  --duration  --count  --generate-audio
  --layer-decomposition  --layer-size  --max-images  --sequential/--group  --text-recognition
  --mode <auto|generate|reference|edit|extend>  task mode: the protocol fills mode defaults
      (e.g. edit → reference_task_type=edit, duration=-1, ratio=adaptive) and validates constraints
  --opt <protocol-id>.<key>=<value>  --extra k=v  --meta k=v
  --dry-run  --json  --quiet  --background  --idempotency-key  --max-cost  --max-cost-currency  --timeout  --trace

Every flag for a capability is listed by: vivat gen <image|video|audio|transcription|text> --help
`

func cmdGen(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(e.err, genUsageText)
		return ExitUsage
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(e.out, genUsageText)
		return ExitOK
	}
	capability, ok := capabilityForGenKind(args[0])
	if !ok {
		fmt.Fprintf(e.err, "unknown generation capability %q (image|video|audio|transcription|text)\n", args[0])
		return ExitUsage
	}
	fs := newFlagSet("gen " + args[0])
	provider := fs.String("provider", "", "provider instance id (from `vivat provider list`)")
	model := fs.String("model", "", "model id, or <provider>://<model>")
	action := fs.String("action", "", "resolve a configured processing tool by media action (e.g. cutout, image-enhance, layer-decomposition, video-matte, video-enhance, video-depth, voice-separate, audio-separate); cannot be combined with --provider/--model")
	prompt := fs.String("prompt", "", "prompt text")
	promptFile := fs.String("prompt-file", "", "read prompt text from a file")
	system := fs.String("system", "", "system instructions (text capability, where the protocol supports it)")
	aspectRatio := fs.String("aspect-ratio", "", "aspect ratio (e.g. 16:9) or explicit pixel size (e.g. 1024x1024); maps to request.aspectRatio")
	sizeAlias := fs.String("size", "", "alias of --aspect-ratio for protocols whose size field accepts a ratio or WxH pixels (e.g. 3:4 or 1024x1024)")
	resolution := fs.String("resolution", "", "resolution tier, e.g. 1K / 2K / 1080p (protocol-specific)")
	quality := fs.String("quality", "", "quality tier (protocol-specific)")
	duration := fs.Int("duration", 0, "video/audio duration in seconds (-1 = smart duration where the protocol supports it)")
	count := fs.Int("count", 0, "image count")
	layerDecomposition := fs.Bool("layer-decomposition", false, "image: enable layer decomposition (图层拆分); requires protocol/model support")
	sequential := fs.Bool("sequential", false, "image: enable sequential group image generation (组图模式); requires protocol/model support")
	fs.BoolVar(sequential, "group", false, "alias of --sequential")
	maxImages := fs.Int("max-images", 0, "image: maximum output images for layer decomposition or group mode")
	layerSize := fs.String("layer-size", "", "image: layer decomposition output size (1K / 1.5K / 2K / auto)")
	textRecognition := fs.Bool("text-recognition", false, "image: recognize text while decomposing layers")
	mode := fs.String("mode", "", "task mode (auto | generate | reference | edit | extend ...); protocols declare mode presets (e.g. edit fills reference_task_type=edit, duration=-1, ratio=adaptive) and validate constraints before sending; see `vivat models list --json` modes")
	var generateAudio *bool
	fs.Var(optBoolFlag{value: &generateAudio}, "generate-audio", "generate audio track (video): omit to use the protocol/upstream default, --generate-audio or =true enables, =false disables")
	fs.Var(negBoolFlag{value: &generateAudio}, "no-generate-audio", "disable audio generation explicitly (same as --generate-audio=false)")
	watermark := fs.Bool("watermark", false, "request provider watermark (default: off; only sent when enabled where supported)")
	muteVideoRef := fs.Bool("mute-video-ref", false, "strip audio from reference videos before sending (lossless MediaBunny remux; needed for SeedAudio TV2A/TAV2A so the original speech is not reproduced)")
	dryRun := fs.Bool("dry-run", false, "print the outgoing request plan and exit")
	srtOut := fs.String("srt", "", "write a transcription result as an SRT file to this path")
	transcriptFormat := ""
	fs.StringVar(&transcriptFormat, "format", "", "transcription output artifacts: both (default: text asset + SRT asset) | text | srt")
	fs.StringVar(&transcriptFormat, "transcript-format", "", "alias of --format")
	asJSON := fs.Bool("json", false, "JSON output")
	quiet := fs.Bool("quiet", false, "print only the result: answer text for text requests, otherwise one asset id per line; with --background prints only the job id")
	background := fs.Bool("background", false, "return the job id immediately instead of waiting for the result (the helper keeps running; use `vivat task wait <id>` or `vivat task show <id>`)")
	idempotencyKey := fs.String("idempotency-key", "", "idempotency key: the same key + same request replays the existing job locally (7d) and is sent as request.extra.idempotencyKey where the protocol supports it; a different request with the same key fails; 'auto' derives a stable key from the request content; omit to always run a new job")
	jobIDFlag := fs.String("job-id", "", "")
	requestFile := fs.String("request-file", "", "")
	_ = fs.Bool("wait", false, "accepted for compatibility (local runs wait by default)")
	timeout := fs.Duration("timeout", 0, "overall timeout for the upstream call (default 30m, minimum 30m is recommended), e.g. 45m")
	maxCost := fs.Float64("max-cost", 0, "refuse to run if the pre-execution cost quote exceeds this amount (in --max-cost-currency, default the primary currency; see `vivat price rates`); requires a complete quote from an installed price pack")
	maxCostCurrency := fs.String("max-cost-currency", "", "currency code of --max-cost (e.g. USD or CNY); omit to use the primary currency")
	traceFlag := fs.Bool("trace", false, "write redacted raw upstream request/response trace JSONL to $VIVAT_HOME/traces/<job>.jsonl (same as VIVAT_TRACE=1)")
	traceMedia := fs.String("trace-media", "", "with --trace/VIVAT_TRACE=1: media payload mode full (default) | summary | omit (or env VIVAT_TRACE_MEDIA)")
	pollInterval := fs.Duration("poll-interval", 0, "delay between polls, e.g. 2s")
	var refs []string
	var videoRefs, audioRefs, srtRefs, opts, extras, metaList stringList
	fs.Var(roleRefFlag{values: &refs}, "ref", "media reference: path | URL | asset:<id> (repeatable; kind prefix image=|video=|audio=|srt= routes it, else image; role prefix first_frame=|last_frame=|reference_image= sets the media role, e.g. --ref first_frame=./start.png or --ref video=clip.mp4)")
	fs.Var(roleRefFlag{values: &refs, role: gen.MediaRoleFirstFrame}, "first-frame", "first-frame image reference (path | URL | asset:<id>; repeatable; shorthand for --ref first_frame=<ref>)")
	fs.Var(roleRefFlag{values: &refs, role: gen.MediaRoleLastFrame}, "last-frame", "last-frame image reference (path | URL | asset:<id>; repeatable; shorthand for --ref last_frame=<ref>)")
	fs.Var(&videoRefs, "video-ref", "video reference: path | URL | asset:<id> (repeatable)")
	fs.Var(&audioRefs, "audio-ref", "audio reference: path | URL | asset:<id> (repeatable)")
	fs.Var(&srtRefs, "srt-ref", "subtitle reference (SRT): path | URL | asset:<id> (repeatable; materialized to a public URL for protocols that need it)")
	fs.Var(&srtRefs, "subtitle-ref", "alias of --srt-ref")
	fs.Var(&opts, "opt", "provider option <protocol-id>.<key>=<value> (repeatable; namespace must match the protocol, e.g. --opt vivat-api-minimax-video.prompt_expansion_mode=disabled)")
	fs.Var(&extras, "extra", "request extra k=v (repeatable; a dotted key like dubbing.targetLanguage=en builds nested objects)")
	fs.Var(&metaList, "meta", "job metadata key=value persisted on the task record (repeatable; never sent to the provider), e.g. --meta batch=rain --meta scene=alley")
	printHelp := func() {
		fs.SetOutput(e.out)
		fmt.Fprintf(e.out, "usage: vivat gen %s [flags]\n\nExamples:\n", args[0])
		switch capability {
		case protocol.CapabilityImage:
			fmt.Fprintln(e.out, "  vivat gen image --provider <id> --model <model> --prompt \"a cat\" --aspect-ratio 9:16 --json")
			fmt.Fprintln(e.out, "  vivat gen image --provider <id> --model <model> --prompt \"...\" --ref ref.png --count 2 --dry-run --json")
			fmt.Fprintln(e.out, "  vivat gen image --provider <id> --model <model> --prompt \"...\" --layer-decomposition --layer-size 2K --max-images 8 --json")
			fmt.Fprintln(e.out, "  vivat gen image --provider <id> --model <model> --prompt \"...\" --sequential --max-images 4 --json")
		case protocol.CapabilityVideo:
			fmt.Fprintln(e.out, "  vivat gen video --provider <id> --model <model> --first-frame work/img/00a.png --prompt-file work/prompts/base.txt --duration 5 --resolution 1080P --aspect-ratio 9:16 --json")
			fmt.Fprintln(e.out, "  vivat gen video --provider <id> --model <model> --ref first_frame=asset:asset_<id> --ref last_frame=asset:asset_<id> --prompt \"...\" --dry-run --json")
			fmt.Fprintln(e.out, "  vivat gen video --provider <id> --model <model> --mode edit --video-ref clip.mp4 --prompt \"...\" --json")
			fmt.Fprintln(e.out, "  vivat gen video --provider <id> --model <model> --ref image=face.png --ref video=street.mp4 --ref audio=bgm.mp3 --prompt \"...\" --dry-run --json")
			fmt.Fprintln(e.out, "  (--mode values, reference roles and limits: `vivat models list --json` / `vivat capabilities show <provider>://<model>`)")
			fmt.Fprintln(e.out, "  (relative paths in --first-frame/--last-frame/--ref resolve against the current directory, like gen image --ref)")
		case protocol.CapabilityAudio:
			fmt.Fprintln(e.out, "  vivat gen audio --provider <id> --model <model> --prompt \"upbeat synth\" --duration 18 --json")
			fmt.Fprintln(e.out, "  (when a protocol has no duration field upstream, --duration trims the returned audio locally)")
		case protocol.CapabilityTranscription:
			fmt.Fprintln(e.out, "  vivat gen transcription --provider <id> --model <model> --audio-ref voice.mp3 --format srt --json")
		case protocol.CapabilityText:
			fmt.Fprintln(e.out, "  vivat gen text --provider <id> --model <model> --prompt \"...\" --json")
		}
		fmt.Fprintln(e.out, "\nFlags:")
		fs.PrintDefaults()
		fmt.Fprintf(e.out, "\n--max-cost currency: %s (primary currency; change: vivat price currency <CODE>; table: vivat price rates)\n", currentCurrency())
	}
	for _, a := range args[1:] {
		if a == "--" {
			break
		}
		if a == "-h" || a == "--help" || a == "-help" {
			printHelp()
			return ExitOK
		}
	}
	if err := parseFlagSet(fs, args[1:]); err != nil {
		if err == flag.ErrHelp {
			printHelp()
			return ExitOK
		}
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(fs.Args()) > 0 {
		fmt.Fprintf(e.err, "unexpected positional arguments: %s\n", strings.Join(fs.Args(), " "))
		return ExitUsage
	}
	if *traceFlag {
		_ = os.Setenv("VIVAT_TRACE", "1")
	}
	if strings.TrimSpace(*traceMedia) != "" {
		mode := strings.ToLower(strings.TrimSpace(*traceMedia))
		switch mode {
		case "full", "summary", "omit":
			_ = os.Setenv("VIVAT_TRACE_MEDIA", mode)
		default:
			fmt.Fprintln(e.err, "--trace-media must be full, summary, or omit")
			return ExitUsage
		}
	}
	if *background && *dryRun {
		fmt.Fprintln(e.err, "--dry-run cannot be combined with --background")
		return ExitUsage
	}
	if strings.TrimSpace(*aspectRatio) != "" && strings.TrimSpace(*sizeAlias) != "" {
		fmt.Fprintln(e.err, "--size and --aspect-ratio are aliases; pass only one")
		return ExitUsage
	}
	if v := strings.TrimSpace(*sizeAlias); v != "" {
		*aspectRatio = v
	}
	if *maxCost < 0 {
		fmt.Fprintln(e.err, "--max-cost must be zero or positive")
		return ExitUsage
	}
	if *layerDecomposition && *sequential {
		fmt.Fprintln(e.err, "--layer-decomposition and --sequential cannot be combined")
		return ExitUsage
	}
	if *maxImages < 0 {
		fmt.Fprintln(e.err, "--max-images must be zero or positive")
		return ExitUsage
	}
	if *textRecognition && !*layerDecomposition {
		fmt.Fprintln(e.err, "--text-recognition requires --layer-decomposition")
		return ExitUsage
	}
	if strings.TrimSpace(*layerSize) != "" && !*layerDecomposition {
		fmt.Fprintln(e.err, "--layer-size requires --layer-decomposition")
		return ExitUsage
	}
	if capability != protocol.CapabilityImage && (*layerDecomposition || *sequential || *maxImages > 0 || strings.TrimSpace(*layerSize) != "" || *textRecognition) {
		fmt.Fprintln(e.err, "--layer-decomposition/--sequential/--max-images/--layer-size/--text-recognition require the image capability")
		return ExitUsage
	}
	maxCostCur := strings.ToUpper(strings.TrimSpace(*maxCostCurrency))
	if maxCostCur != "" && !validCurrencyCode(maxCostCur) {
		fmt.Fprintf(e.err, "--max-cost-currency %q is invalid (want an ISO-style currency code like USD or CNY)\n", *maxCostCurrency)
		return ExitUsage
	}
	if *background && *jobIDFlag != "" {
		fmt.Fprintln(e.err, "--background and --job-id are internal combinations that cannot be used together")
		return ExitUsage
	}
	if strings.TrimSpace(*requestFile) != "" {
		return runGenFromRequestFile(e, capability, *requestFile, *jobIDFlag, *asJSON, *srtOut)
	}
	text := strings.TrimSpace(*prompt)
	if strings.TrimSpace(*promptFile) != "" {
		data, err := os.ReadFile(*promptFile)
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		text = strings.TrimSpace(string(data))
	}
	// Route --ref values by kind prefix (image= video= audio= srt=); plain
	// --ref paths and role-prefixed images stay image references.
	imageRaw := make([]string, 0, len(refs))
	videoRaw := append([]string{}, []string(videoRefs)...)
	audioRaw := append([]string{}, []string(audioRefs)...)
	srtRaw := append([]string{}, []string(srtRefs)...)
	for _, raw := range refs {
		kind, value, ok := gen.SplitRefKind(raw)
		if !ok {
			imageRaw = append(imageRaw, raw)
			continue
		}
		switch kind {
		case "video":
			videoRaw = append(videoRaw, value)
		case "audio":
			audioRaw = append(audioRaw, value)
		case "subtitle":
			srtRaw = append(srtRaw, value)
		default:
			imageRaw = append(imageRaw, value)
		}
	}
	imageRefs, err := gen.ResolveMediaRefs(imageRaw, "image")
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	videoRefList, err := gen.ResolveMediaRefs(videoRaw, "video")
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	audioRefList, err := gen.ResolveMediaRefs(audioRaw, "audio")
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	subtitleRefList, err := gen.ResolveMediaRefs(srtRaw, "subtitle")
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	providerOptions, err := parseProviderOptions(opts)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	extra, err := parseExtra(extras)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	meta, err := parseMetaPairs(metaList)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	providerID, modelID, err := surface.ResolveTarget(cfg, capability, *provider, *model)
	if strings.TrimSpace(*action) != "" {
		if strings.TrimSpace(*provider) != "" || strings.TrimSpace(*model) != "" {
			fmt.Fprintln(e.err, "--action cannot be combined with --provider/--model")
			return ExitUsage
		}
		providerID, modelID, err = surface.ResolveAction(cfg, capability, *action)
	}
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	imageParams := map[string]any{}
	if *layerDecomposition {
		imageParams["layerDecomposition"] = true
	}
	if *sequential {
		imageParams["sequential"] = true
	}
	if *maxImages > 0 {
		imageParams["maxImages"] = *maxImages
	}
	if v := strings.TrimSpace(*layerSize); v != "" {
		imageParams["layerSize"] = v
	}
	if *textRecognition {
		imageParams["textRecognition"] = true
	}
	var imageParameters map[string]any
	if len(imageParams) > 0 {
		imageParameters = imageParams
	}
	req := gen.Request{
		Capability:       capability,
		ProviderID:       providerID,
		Model:            modelID,
		Prompt:           text,
		Instructions:     strings.TrimSpace(*system),
		Images:           imageRefs,
		Videos:           videoRefList,
		Audios:           audioRefList,
		Subtitles:        subtitleRefList,
		AspectRatio:      strings.TrimSpace(*aspectRatio),
		Resolution:       strings.TrimSpace(*resolution),
		Quality:          strings.TrimSpace(*quality),
		Duration:         *duration,
		ImageCount:       *count,
		GenerateAudio:    generateAudio,
		Watermark:        *watermark,
		Mode:             strings.TrimSpace(*mode),
		ProviderOptions:  providerOptions,
		ImageParameters:  imageParameters,
		Extra:            extra,
		Meta:             meta,
		IdempotencyKey:   strings.TrimSpace(*idempotencyKey),
		DryRun:           *dryRun,
		MaxCostMicros:    int64(math.Round(*maxCost * 1_000_000)),
		MaxCostCurrency:  maxCostCur,
		TranscriptFormat: transcriptFormat,
		PollInterval:     *pollInterval,
		Timeout:          *timeout,
		JobID:            *jobIDFlag,
		Trace:            *traceFlag,
	}
	if *muteVideoRef {
		if req.Extra == nil {
			req.Extra = map[string]any{}
		}
		req.Extra["muteVideoRefs"] = true
	}
	if derr := gen.ApplyRequestDefaults(cfg, &req); derr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-error@1", map[string]any{"error": derr.Error()})
		} else {
			fmt.Fprintln(e.err, "error:", derr)
		}
		return ExitUsage
	}
	if !*dryRun {
		reservation, rerr := gen.ReserveIdempotency(&req)
		if rerr != nil {
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-error@1", map[string]any{"error": rerr.Error()})
			} else {
				fmt.Fprintln(e.err, "error:", rerr)
			}
			return ExitError
		}
		if reservation != nil && reservation.Replayed {
			return replayGenResult(e, req, reservation, *asJSON, *srtOut, *background, *quiet)
		}
	}
	if *dryRun || genbg.InlineMode() {
		return runGenAndPrint(e, cfg, req, *asJSON, *srtOut, *quiet)
	}
	protocolID := cfg.Providers[providerID].Protocol
	if protocolID == "" {
		protocolID = providerID
	}
	spec := genbg.Spec{
		Capability: string(capability), Surface: surface.Active(), Protocol: protocolID,
		Provider: providerID, Model: modelID,
		Prompt: text, Instructions: strings.TrimSpace(*system),
		ImageRefs: gen.AbsRefPaths(imageRaw), VideoRefs: gen.AbsRefPaths(videoRaw),
		AudioRefs: gen.AbsRefPaths(audioRaw), SrtRefs: gen.AbsRefPaths(srtRaw),
		AspectRatio: req.AspectRatio, Resolution: req.Resolution, Quality: req.Quality,
		Duration: req.Duration, Count: req.ImageCount,
		GenerateAudio: req.GenerateAudio, Watermark: req.Watermark, Mode: req.Mode, Trace: req.Trace,
		ProviderOptions: providerOptions, ImageParameters: imageParameters, Extra: extra,
		Meta:             req.Meta,
		IdempotencyKey:   req.IdempotencyKey,
		TranscriptFormat: transcriptFormat, SrtOut: *srtOut,
		TimeoutSeconds: timeout.Seconds(), PollIntervalSecs: pollInterval.Seconds(),
		MaxCostMicros: req.MaxCostMicros, MaxCostCurrency: req.MaxCostCurrency,
	}
	return startGenTask(e, req, spec, *asJSON, *srtOut, *background, *quiet)
}

func resultJob(r *gen.Result) *jobs.Job {
	if r == nil {
		return nil
	}
	return r.Job
}

func parseJSONOrString(value string) any {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	var parsed any
	if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
		return parsed
	}
	return trimmed
}

func parseProviderOptions(values []string) (map[string]map[string]any, error) {
	if len(values) == 0 {
		return nil, nil
	}
	out := map[string]map[string]any{}
	for _, raw := range values {
		key, value, ok := strings.Cut(raw, "=")
		if !ok {
			return nil, fmt.Errorf("invalid --opt %q (want <protocol-id>.<key>=<value>, e.g. --opt vivat-api-minimax-video.prompt_expansion_mode=disabled)", raw)
		}
		ns, name, ok := strings.Cut(key, ".")
		if !ok || strings.TrimSpace(ns) == "" || strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("invalid --opt %q (want <protocol-id>.<key>=<value>; namespace is required and must match the protocol id, e.g. --opt vivat-api-minimax-video.prompt_expansion_mode=disabled)", raw)
		}
		if out[ns] == nil {
			out[ns] = map[string]any{}
		}
		out[ns][strings.TrimSpace(name)] = parseJSONOrString(value)
	}
	return out, nil
}

func parseExtra(values []string) (map[string]any, error) {
	if len(values) == 0 {
		return nil, nil
	}
	out := map[string]any{}
	for _, raw := range values {
		key, value, ok := strings.Cut(raw, "=")
		if !ok || strings.TrimSpace(key) == "" {
			return nil, fmt.Errorf("invalid --extra %q (want k=v)", raw)
		}
		parts := strings.Split(strings.TrimSpace(key), ".")
		cur := out
		for i, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				return nil, fmt.Errorf("invalid --extra key %q (empty path segment)", strings.TrimSpace(key))
			}
			if i == len(parts)-1 {
				cur[part] = parseJSONOrString(value)
				break
			}
			existing, exists := cur[part]
			if !exists {
				next := map[string]any{}
				cur[part] = next
				cur = next
				continue
			}
			next, isMap := existing.(map[string]any)
			if !isMap {
				return nil, fmt.Errorf("invalid --extra %q: %q is already set to a non-object value", raw, strings.Join(parts[:i+1], "."))
			}
			cur = next
		}
	}
	return out, nil
}

func cmdTask(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat task list [--kind all|generate|export|index] [--status ...] [--provider id] [--model id] [--capability c] [--limit N] [--meta k=v]... [--json]|show <id>|wait <id>|resume <id>|cancel <id>|prune [--older-than 7d]")
		return ExitUsage
	}
	if args[0] == "prune" {
		return taskPruneCmd(e, args[1:])
	}
	store := jobs.NewStore(config.Home())
	switch args[0] {
	case "list", "ls":
		return taskListCmd(e, store, args[1:])
	case "show", "status":
		rest, asJSON := splitJSON(args[1:])
		if len(rest) != 1 {
			fmt.Fprintln(e.err, "usage: vivat task show <id>")
			return ExitUsage
		}
		job, err := store.Load(rest[0])
		if err != nil {
			if code, handled := taskShowExport(e, rest[0], asJSON); handled {
				return code
			}
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-task@1", map[string]any{
				"task": job, "id": job.ID, "status": job.Status,
				"capability": job.Capability, "provider": job.Provider, "model": job.Model,
				"baseCurrency": currentCurrency(),
			})
			return ExitOK
		}
		fmt.Fprintf(e.out, "id:         %s\nstatus:     %s\ncapability: %s\nprovider:   %s\nmodel:      %s\nassets:     %s\n",
			job.ID, job.Status, job.Capability, job.Provider, job.Model, strings.Join(job.Assets, ", "))
		fmt.Fprintf(e.out, "created:    %s\nupdated:    %s\n", timefmt.Full(job.CreatedAt), timefmt.Full(job.UpdatedAt))
		if job.Billing != nil {
			fmt.Fprintf(e.out, "billing:    %s\n", formatJobBilling(job.Billing))
		}
		if job.Quote != nil {
			fmt.Fprintf(e.out, "quote:      %s\n", formatQuote(job.Quote))
			if v := quoteVariance(job.Billing, job.Quote); v != "" {
				fmt.Fprintf(e.out, "variance:   %s\n", v)
			}
		}
		if job.Stage != "" {
			fmt.Fprintf(e.out, "stage:      %s\n", job.Stage)
		}
		if job.RemoteTaskID != "" {
			fmt.Fprintf(e.out, "remoteTask: %s\n", job.RemoteTaskID)
		}
		if job.IdempotencyKey != "" {
			fmt.Fprintf(e.out, "idempotencyKey: %s\n", job.IdempotencyKey)
		}
		if len(job.Meta) > 0 {
			fmt.Fprintf(e.out, "meta:       %s\n", formatMetaPairs(job.Meta))
		}
		if len(job.Result) > 0 {
			var stored struct {
				Text string `json:"text"`
			}
			if json.Unmarshal(job.Result, &stored) == nil && stored.Text != "" {
				fmt.Fprintf(e.out, "text:       %s\n", stored.Text)
			}
		}
		if job.Error != "" {
			fmt.Fprintf(e.out, "error:      %s\n", job.Error)
		}
		if job.Status == jobs.StatusInterrupted {
			fmt.Fprintf(e.out, "resume:     vivat task resume %s\n", job.ID)
		}
		return ExitOK
	case "wait":
		fs := newFlagSet("task wait")
		timeout := fs.Duration("timeout", 30*time.Minute, "give up after this long (0 = wait forever)")
		pollInterval := fs.Duration("poll-interval", time.Second, "how often to check the job record")
		asJSON := fs.Bool("json", false, "JSON output")
		rest, err := parseWithLeadingPositional(fs, args[1:])
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		if len(rest) != 1 {
			fmt.Fprintln(e.err, "usage: vivat task wait <job id> [--timeout 30m] [--poll-interval 1s] [--json]")
			return ExitUsage
		}
		if *pollInterval <= 0 {
			*pollInterval = time.Second
		}
		if code, handled := taskWaitExport(e, store, rest[0], *timeout, *pollInterval, *asJSON); handled {
			return code
		}
		var deadline time.Time
		if *timeout > 0 {
			deadline = time.Now().Add(*timeout)
		}
		emit := func(ok bool, format string, payload map[string]any, textMsg string, code int) int {
			if *asJSON {
				_ = writeJSON(e.out, format, payload)
			} else if textMsg != "" {
				if ok {
					fmt.Fprintln(e.out, textMsg)
				} else {
					fmt.Fprintln(e.err, textMsg)
				}
			}
			return code
		}
		for {
			job, lerr := store.Load(rest[0])
			if lerr != nil {
				return emit(false, "vivat.cli-task-wait@1", map[string]any{"ok": false, "error": lerr.Error()}, lerr.Error(), ExitError)
			}
			switch job.Status {
			case jobs.StatusSucceeded:
				msg := fmt.Sprintf("task %s: succeeded", job.ID)
				for _, id := range job.Assets {
					msg += "\n  " + id
				}
				return emit(true, "vivat.cli-task-wait@1", map[string]any{"ok": true, "status": job.Status, "task": job}, msg, ExitOK)
			case jobs.StatusFailed, jobs.StatusCanceled, jobs.StatusInterrupted:
				detail := job.Error
				if detail == "" {
					detail = job.Status
				}
				msg := fmt.Sprintf("task %s: %s — %s", job.ID, job.Status, detail)
				if job.Status == jobs.StatusInterrupted {
					msg += fmt.Sprintf("\nresume: vivat task resume %s", job.ID)
				}
				return emit(false, "vivat.cli-task-wait@1", map[string]any{"ok": false, "status": job.Status, "error": detail, "task": job}, msg, ExitError)
			}
			if !deadline.IsZero() && !time.Now().Before(deadline) {
				msg := fmt.Sprintf("task %s is still %s after %s — it was not cancelled; check `vivat task show %s` or keep waiting", job.ID, job.Status, timeout.String(), job.ID)
				return emit(false, "vivat.cli-task-wait@1", map[string]any{"ok": false, "timedOut": true, "status": job.Status, "error": "timed out waiting for the job", "task": job}, msg, ExitTimeout)
			}
			time.Sleep(*pollInterval)
		}
	case "resume":
		fs := newFlagSet("task resume")
		pollInterval := fs.Duration("poll-interval", 0, "delay between polls, e.g. 2s")
		timeout := fs.Duration("timeout", 0, "overall timeout for the upstream call (default 30m), e.g. 45m")
		asJSON := fs.Bool("json", false, "JSON output")
		rest, err := parseWithLeadingPositional(fs, args[1:])
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		if len(rest) != 1 {
			fmt.Fprintln(e.err, "usage: vivat task resume <job id> [--poll-interval 2s] [--timeout 30m] [--json]")
			return ExitUsage
		}
		cfg, cerr := config.Load()
		if cerr != nil {
			fmt.Fprintln(e.err, cerr)
			return ExitError
		}
		res, rerr := gen.Resume(context.Background(), cfg, rest[0], gen.ResumeOptions{PollInterval: *pollInterval, Timeout: *timeout})
		if rerr != nil {
			if *asJSON {
				payload := map[string]any{"ok": false, "error": rerr.Error()}
				if res != nil && res.Job != nil {
					payload["task"] = res.Job
				}
				_ = writeJSON(e.out, "vivat.cli-task-resume@1", payload)
			} else {
				fmt.Fprintln(e.err, "resume failed:", rerr)
			}
			return ExitError
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-task-resume@1", map[string]any{
				"ok": true, "status": string(res.Status), "task": res.Job, "assets": res.Assets,
			})
			return ExitOK
		}
		fmt.Fprintf(e.out, "task %s: %s\n", res.Job.ID, res.Job.Status)
		for _, a := range res.Assets {
			line := fmt.Sprintf("  %s  %-10s %s  %d bytes", a.ID, a.MediaType, a.Mime, a.Size)
			if summary := assetProbeSummary(a); summary != "" {
				line += "  " + summary
			}
			fmt.Fprintln(e.out, line)
		}
		return ExitOK
	case "cancel":
		fs := newFlagSet("task cancel")
		asJSON := fs.Bool("json", false, "JSON output")
		rest, err := parseWithLeadingPositional(fs, args[1:])
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		if len(rest) != 1 {
			fmt.Fprintln(e.err, "usage: vivat task cancel <job id> [--json]")
			return ExitUsage
		}
		cfg, cerr := config.Load()
		if cerr != nil {
			fmt.Fprintln(e.err, cerr)
			return ExitError
		}
		job, xerr := gen.Cancel(context.Background(), cfg, rest[0])
		if xerr != nil {
			if code, handled := taskCancelExport(e, rest[0], *asJSON); handled {
				return code
			}
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-task-cancel@1", map[string]any{"ok": false, "error": xerr.Error()})
			} else {
				fmt.Fprintln(e.err, xerr)
			}
			return ExitError
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-task-cancel@1", map[string]any{"ok": true, "task": job})
			return ExitOK
		}
		fmt.Fprintf(e.out, "task %s is %s\n", job.ID, job.Status)
		if job.CancelNote != "" {
			fmt.Fprintf(e.out, "  note: %s\n", job.CancelNote)
		}
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown task subcommand %q\n", args[0])
		return ExitUsage
	}
}

func cmdAsset(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat asset ls [--query <text>] [--type image|video|audio|text|other] [--kind <source kind>] [--scope library|attachment|project|all] [--sort newest|oldest|id] [--limit N] [--offset N] [--json] | search (<query...> | --image <ref>) [--limit N] [--kind image|frame|prompt|text|transcript|all] [--min-score 0-1] [--hybrid] [--json] | show|get <id> [--out <path>] | delete <id> | add <file> [--mime <type>] | url <id|path> | promote <id>")
		return ExitUsage
	}
	store := assets.NewStore(config.Home())
	switch args[0] {
	case "promote":
		rest, asJSON := splitJSON(args[1:])
		if len(rest) != 1 {
			fmt.Fprintln(e.err, "usage: vivat asset promote <asset_id> [--json]")
			return ExitUsage
		}
		asset, err := store.PromoteToLibrary(rest[0])
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-asset@1", map[string]any{"ok": true, "asset": asset})
			return ExitOK
		}
		fmt.Fprintf(e.out, "promoted asset:%s to the library (kind=%q)\n", asset.ID, asset.Kind)
		return ExitOK
	case "list", "ls":
		fs := newFlagSet("asset ls")
		query := fs.String("query", "", "keyword filter over id, mime, media type and source (kind/name/provider/model/jobId); whitespace-separated terms are ANDed")
		fs.StringVar(query, "q", "", "alias of --query")
		fs.StringVar(query, "search", "", "alias of --query")
		mediaType := fs.String("type", "", "category filter: image|video|audio|text|other")
		fs.StringVar(mediaType, "category", "", "alias of --type")
		kind := fs.String("kind", "", "source kind filter: generate|upload|render|recording|cutout|...")
		scope := fs.String("scope", "", "scope filter: library (default) | attachment | project | all")
		sortBy := fs.String("sort", "newest", "sort order: newest | oldest | id")
		limit := fs.Int("limit", 0, "page size (0 = all)")
		offset := fs.Int("offset", 0, "page offset")
		asJSON := fs.Bool("json", false, "JSON output")
		rest, perr := parseWithLeadingPositional(fs, args[1:])
		if perr != nil {
			fmt.Fprintln(e.err, perr)
			return ExitUsage
		}
		if len(rest) > 0 {
			fmt.Fprintln(e.err, "usage: vivat asset ls [--query <text>] [--type image|video|audio|text|other] [--kind <source kind>] [--sort newest|oldest|id] [--limit N] [--offset N] [--json]")
			return ExitUsage
		}
		normalizedSort := assets.NormalizeSort(*sortBy)
		if normalizedSort == "" {
			fmt.Fprintf(e.err, "unknown sort %q (use newest|oldest|id)\n", strings.TrimSpace(*sortBy))
			return ExitUsage
		}
		mt := assets.NormalizeMediaType(*mediaType)
		if !assets.ValidMediaType(mt) {
			fmt.Fprintf(e.err, "unknown category %q (use image|video|audio|text|other)\n", strings.TrimSpace(*mediaType))
			return ExitUsage
		}
		res, err := store.Search(assets.ListOptions{Query: *query, MediaType: mt, Kind: *kind, Scope: *scope, Sort: normalizedSort, Limit: *limit, Offset: *offset})
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-asset-list@1", map[string]any{
				"count": len(res.Assets), "total": res.Total, "offset": res.Offset, "limit": res.Limit,
				"hasMore": res.HasMore, "query": res.Query, "type": res.MediaType, "kind": res.Kind, "scope": res.Scope, "sort": res.Sort,
				"categories": res.Categories, "assets": res.Assets,
			})
			return ExitOK
		}
		filtered := res.Query != "" || res.MediaType != "" || res.Kind != "" || res.Limit > 0 || res.Offset > 0
		if len(res.Assets) == 0 {
			if filtered && res.Total == 0 {
				fmt.Fprintln(e.out, "no matching assets")
			} else if res.Total > 0 {
				fmt.Fprintf(e.out, "no assets on this page (total %d, offset %d)\n", res.Total, res.Offset)
			} else {
				fmt.Fprintln(e.out, "no assets")
			}
			return ExitOK
		}
		for _, a := range res.Assets {
			created := ""
			if !a.CreatedAt.IsZero() {
				created = "  " + timefmt.Full(a.CreatedAt)
			}
			line := fmt.Sprintf("%-26s %-6s %-16s %d bytes", a.ID, a.MediaType, a.Mime, a.Size)
			if summary := assetProbeSummary(a); summary != "" {
				line += "  " + summary
			}
			fmt.Fprintln(e.out, line+created)
		}
		if filtered {
			end := res.Offset + len(res.Assets)
			fmt.Fprintf(e.out, "showing %d-%d of %d  categories: %s\n", res.Offset+1, end, res.Total, formatCategoryCounts(res.Categories))
		}
		return ExitOK
	case "show":
		rest, asJSON := splitJSON(args[1:])
		if len(rest) != 1 {
			fmt.Fprintln(e.err, "usage: vivat asset show <id>")
			return ExitUsage
		}
		asset, err := store.Get(rest[0])
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		blobPath := ""
		if p, perr := store.BlobPath(asset.ID); perr == nil {
			if abs, aerr := pathx.Abs(p); aerr == nil {
				p = abs
			}
			blobPath = p
		}
		if asJSON {
			payload := map[string]any{"asset": asset}
			if blobPath != "" {
				payload["path"] = blobPath
			}
			_ = writeJSON(e.out, "vivat.cli-asset@1", payload)
			return ExitOK
		}
		data, _ := json.MarshalIndent(asset, "", "  ")
		fmt.Fprintln(e.out, string(data))
		if blobPath != "" {
			fmt.Fprintf(e.out, "path: %s\n", blobPath)
		}
		return ExitOK
	case "search", "find":
		return cmdAssetSearch(e, args[1:])
	case "url", "link":
		return cmdAssetURL(e, args[1:])
	case "delete", "rm", "remove":
		rest, asJSON := splitJSON(args[1:])
		if len(rest) != 1 {
			fmt.Fprintln(e.err, "usage: vivat asset delete <id> [--json]")
			return ExitUsage
		}
		id := strings.TrimPrefix(strings.TrimSpace(rest[0]), "asset:")
		if err := store.Delete(id); err != nil {
			if asJSON {
				_ = writeJSON(e.out, "vivat.cli-asset-delete@1", map[string]any{"ok": false, "error": err.Error()})
			} else {
				fmt.Fprintln(e.err, err)
			}
			return ExitError
		}
		removedRecords := 0
		if n, perr := vindex.PruneAsset(config.Home(), id); perr == nil {
			removedRecords = n
		} else if !asJSON {
			fmt.Fprintln(e.err, "note: vector index not pruned:", perr)
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-asset-delete@1", map[string]any{"ok": true, "removed": id, "indexRecordsRemoved": removedRecords})
			return ExitOK
		}
		fmt.Fprintf(e.out, "removed asset %s (index records removed: %d)\n", id, removedRecords)
		return ExitOK
	case "add", "import":
		fs := newFlagSet("asset add")
		mimeFlag := fs.String("mime", "", "MIME type override (default: sniffed or from the file extension)")
		asJSON := fs.Bool("json", false, "JSON output")
		rest, err := parseWithLeadingPositional(fs, args[1:])
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		if len(rest) != 1 {
			fmt.Fprintln(e.err, "usage: vivat asset add <file> [--mime <type>] [--json]")
			return ExitUsage
		}
		path := rest[0]
		f, err := os.Open(path)
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		defer f.Close()
		if info, serr := f.Stat(); serr == nil && info.IsDir() {
			fmt.Fprintf(e.err, "%s is a directory, not a file\n", path)
			return ExitError
		}
		head := make([]byte, 512)
		n, _ := io.ReadFull(f, head)
		head = head[:n]
		mimeType := assets.GuessMime(*mimeFlag, head, path)
		asset, err := store.PutReader(io.MultiReader(bytes.NewReader(head), f), mimeType, assets.Source{Kind: "file", Name: filepath.Base(path)})
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		indexbg.TriggerIfEnabled(config.Home())
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-asset-add@1", map[string]any{"ok": true, "asset": asset})
			return ExitOK
		}
		line := fmt.Sprintf("%s  %s %s %d bytes", asset.ID, asset.MediaType, asset.Mime, asset.Size)
		if summary := assetProbeSummary(asset); summary != "" {
			line += "  " + summary
		}
		fmt.Fprintf(e.out, "%s  (source: %s)\n", line, path)
		return ExitOK
	case "get":
		fs := newFlagSet("asset get")
		out := fs.String("out", "", "output file path")
		asJSON := fs.Bool("json", false, "JSON output")
		rest, err := parseWithLeadingPositional(fs, args[1:])
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		if len(rest) != 1 {
			fmt.Fprintln(e.err, "usage: vivat asset get <id> [--out <path>]")
			return ExitUsage
		}
		id := rest[0]
		asset, err := store.Get(id)
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		target := *out
		if target == "" {
			target = id + extensionForMime(asset.Mime)
		}
		data, err := store.Read(id)
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-asset-get@1", map[string]any{"id": id, "out": target, "bytes": len(data)})
			return ExitOK
		}
		fmt.Fprintf(e.out, "%s -> %s (%d bytes)\n", id, target, len(data))
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown asset subcommand %q\n", args[0])
		return ExitUsage
	}
}

// assetProbeSummary renders the probed media metadata stored on an asset for
// CLI text lines (dimensions, duration, fps, codecs, audio layout, alpha).
func assetProbeSummary(a assets.Asset) string {
	if a.Media == nil {
		return ""
	}
	return a.Media.Summary()
}

func extensionForMime(mimeType string) string {
	switch strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0])) {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "video/mp4":
		return ".mp4"
	case "audio/mpeg", "audio/mp3", "audio/x-mp3":
		return ".mp3"
	case "audio/wav", "audio/x-wav", "audio/wave", "audio/vnd.wave":
		return ".wav"
	case "text/plain":
		return ".txt"
	default:
		return ".bin"
	}
}
