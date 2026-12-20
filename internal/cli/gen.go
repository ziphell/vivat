package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/subtitles"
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

func cmdGen(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat gen image|video|audio|transcription|text [flags]")
		return ExitUsage
	}
	capability, ok := capabilityForGenKind(args[0])
	if !ok {
		fmt.Fprintf(e.err, "unknown generation capability %q (image|video|audio|transcription|text)\n", args[0])
		return ExitUsage
	}
	fs := newFlagSet("gen " + args[0])
	provider := fs.String("provider", "", "provider instance id (from `vivat provider list`)")
	model := fs.String("model", "", "model id, or <provider>/<model>")
	prompt := fs.String("prompt", "", "prompt text")
	promptFile := fs.String("prompt-file", "", "read prompt text from a file")
	system := fs.String("system", "", "system instructions (text capability, where the protocol supports it)")
	aspectRatio := fs.String("aspect-ratio", "", "aspect ratio, e.g. 16:9")
	resolution := fs.String("resolution", "", "resolution tier, e.g. 1080p / 2K")
	quality := fs.String("quality", "", "quality tier")
	duration := fs.Int("duration", 0, "video/audio duration in seconds")
	count := fs.Int("count", 0, "image count")
	generateAudio := fs.Bool("generate-audio", false, "generate audio track (video)")
	watermark := fs.Bool("watermark", false, "request watermark (where supported)")
	dryRun := fs.Bool("dry-run", false, "print the outgoing request plan and exit")
	srtOut := fs.String("srt", "", "write a transcription result as an SRT file to this path")
	transcriptFormat := ""
	fs.StringVar(&transcriptFormat, "format", "", "transcription output artifacts: both (default: text asset + SRT asset) | text | srt")
	fs.StringVar(&transcriptFormat, "transcript-format", "", "alias of --format")
	asJSON := fs.Bool("json", false, "JSON output")
	_ = fs.Bool("wait", false, "accepted for compatibility (local runs wait by default)")
	timeout := fs.Duration("timeout", 0, "overall timeout, e.g. 10m")
	pollInterval := fs.Duration("poll-interval", 0, "delay between polls, e.g. 2s")
	var refs, videoRefs, audioRefs, srtRefs, opts, extras stringList
	fs.Var(&refs, "ref", "image reference: path | URL | asset:<id> (repeatable)")
	fs.Var(&videoRefs, "video-ref", "video reference: path | URL | asset:<id> (repeatable)")
	fs.Var(&audioRefs, "audio-ref", "audio reference: path | URL | asset:<id> (repeatable)")
	fs.Var(&srtRefs, "srt-ref", "subtitle reference (SRT): path | URL | asset:<id> (repeatable; materialized to a public URL for protocols that need it)")
	fs.Var(&srtRefs, "subtitle-ref", "alias of --srt-ref")
	fs.Var(&opts, "opt", "provider option ns.key=value (repeatable)")
	fs.Var(&extras, "extra", "request extra k=v (repeatable)")
	if err := fs.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return ExitOK
		}
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(fs.Args()) > 0 {
		fmt.Fprintf(e.err, "unexpected positional arguments: %s\n", strings.Join(fs.Args(), " "))
		return ExitUsage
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
	imageRefs, err := gen.ResolveMediaRefs(refs, "image")
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	videoRefList, err := gen.ResolveMediaRefs(videoRefs, "video")
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	audioRefList, err := gen.ResolveMediaRefs(audioRefs, "audio")
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	subtitleRefList, err := gen.ResolveMediaRefs(srtRefs, "subtitle")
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

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	providerID, modelID, err := gen.ResolveTarget(cfg, capability, *provider, *model)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	result, err := gen.Run(context.Background(), cfg, gen.Request{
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
		GenerateAudio:    *generateAudio,
		Watermark:        *watermark,
		ProviderOptions:  providerOptions,
		Extra:            extra,
		DryRun:           *dryRun,
		TranscriptFormat: transcriptFormat,
		PollInterval:     *pollInterval,
		Timeout:          *timeout,
	})
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-error@1", map[string]any{"error": err.Error(), "job": resultJob(result)})
		} else {
			fmt.Fprintln(e.err, "error:", err)
		}
		return ExitError
	}
	if *dryRun {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-gen-plan@1", map[string]any{"plan": result.Plan})
			return ExitOK
		}
		fmt.Fprintf(e.out, "plan: %s %s\n", result.Plan.Method, result.Plan.URL)
		fmt.Fprintf(e.out, "provider=%s protocol=%s model=%s capability=%s\n",
			result.Plan.Provider, result.Plan.Protocol, result.Plan.Model, result.Plan.Capability)
		if len(result.Plan.MediaTransports) > 0 {
			parts := make([]string, 0, len(result.Plan.MediaTransports))
			for _, kind := range protocol.MediaKinds {
				if t, ok := result.Plan.MediaTransports[kind]; ok {
					parts = append(parts, kind+"="+t)
				}
			}
			fmt.Fprintf(e.out, "mediaTransports: %s\n", strings.Join(parts, " "))
		}
		for _, note := range result.Plan.Notes {
			fmt.Fprintf(e.out, "note: %s\n", note)
		}
		if body, err := json.MarshalIndent(result.Plan.Body, "  ", "  "); err == nil {
			fmt.Fprintf(e.out, "  body: %s\n", string(body))
		}
		return ExitOK
	}
	if *srtOut != "" {
		var writeErr error
		if result.Transcription == nil {
			writeErr = fmt.Errorf("--srt: this result has no transcription")
		} else {
			cues := make([]subtitles.Cue, 0, len(result.Transcription.Segments))
			for _, seg := range result.Transcription.Segments {
				cues = append(cues, subtitles.Cue{StartMs: seg.StartMs, EndMs: seg.EndMs, Text: seg.Text})
			}
			srt := subtitles.FormatSRT(cues)
			if srt == "" {
				writeErr = fmt.Errorf("--srt: the transcription has no timed segments to write")
			} else {
				writeErr = os.WriteFile(*srtOut, []byte(srt), 0o644)
			}
		}
		if writeErr != nil {
			fmt.Fprintln(e.err, writeErr)
			return ExitError
		}
	}
	if *asJSON {
		payload := map[string]any{
			"status": string(result.Status),
			"job":    result.Job,
			"assets": result.Assets,
		}
		if result.Text != "" {
			payload["text"] = result.Text
		}
		if result.Reasoning != "" {
			payload["reasoning"] = result.Reasoning
		}
		if result.Transcription != nil {
			payload["transcription"] = result.Transcription
		}
		if *srtOut != "" {
			payload["srt"] = *srtOut
		}
		if len(result.Usage) > 0 {
			payload["usage"] = result.Usage
		}
		_ = writeJSON(e.out, "vivat.cli-gen@1", payload)
		return ExitOK
	}
	if result.Text != "" {
		fmt.Fprintln(e.out, result.Text)
	}
	if result.Job != nil {
		fmt.Fprintf(e.out, "job %s: %s\n", result.Job.ID, result.Status)
	}
	for _, a := range result.Assets {
		fmt.Fprintf(e.out, "  %s  %-10s %s  %d bytes\n", a.ID, a.MediaType, a.Mime, a.Size)
	}
	if *srtOut != "" {
		fmt.Fprintf(e.out, "srt: %s\n", *srtOut)
	}
	if len(result.Assets) > 0 {
		fmt.Fprintf(e.out, "next: vivat asset get %s --out <file>\n", result.Assets[0].ID)
	}
	return ExitOK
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
			return nil, fmt.Errorf("invalid --opt %q (want ns.key=value)", raw)
		}
		ns, name, ok := strings.Cut(key, ".")
		if !ok || strings.TrimSpace(ns) == "" || strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("invalid --opt %q (want ns.key=value)", raw)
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
		out[strings.TrimSpace(key)] = parseJSONOrString(value)
	}
	return out, nil
}

func cmdTask(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat task list|show <id>|resume <id>|cancel <id>")
		return ExitUsage
	}
	store := jobs.NewStore(config.Home())
	switch args[0] {
	case "list", "ls":
		_, asJSON := splitJSON(args[1:])
		list, err := store.List()
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-task-list@1", map[string]any{"count": len(list), "tasks": list})
			return ExitOK
		}
		if len(list) == 0 {
			fmt.Fprintln(e.out, "no tasks")
			return ExitOK
		}
		for _, j := range list {
			stage := ""
			if j.Status == jobs.StatusRunning && j.Stage != "" {
				stage = "  [" + j.Stage + "]"
			}
			fmt.Fprintf(e.out, "%-28s %-11s %-8s %-24s %s%s\n", j.ID, j.Status, j.Capability, j.Provider+"/"+j.Model, strings.Join(j.Assets, ","), stage)
		}
		return ExitOK
	case "show", "status":
		rest, asJSON := splitJSON(args[1:])
		if len(rest) != 1 {
			fmt.Fprintln(e.err, "usage: vivat task show <id>")
			return ExitUsage
		}
		job, err := store.Load(rest[0])
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-task@1", map[string]any{"task": job})
			return ExitOK
		}
		fmt.Fprintf(e.out, "id:         %s\nstatus:     %s\ncapability: %s\nprovider:   %s\nmodel:      %s\nassets:     %s\n",
			job.ID, job.Status, job.Capability, job.Provider, job.Model, strings.Join(job.Assets, ", "))
		if job.Stage != "" {
			fmt.Fprintf(e.out, "stage:      %s\n", job.Stage)
		}
		if job.RemoteTaskID != "" {
			fmt.Fprintf(e.out, "remoteTask: %s\n", job.RemoteTaskID)
		}
		if job.Error != "" {
			fmt.Fprintf(e.out, "error:      %s\n", job.Error)
		}
		if job.Status == jobs.StatusInterrupted {
			fmt.Fprintf(e.out, "resume:     vivat task resume %s\n", job.ID)
		}
		return ExitOK
	case "resume":
		fs := newFlagSet("task resume")
		pollInterval := fs.Duration("poll-interval", 0, "delay between polls, e.g. 2s")
		timeout := fs.Duration("timeout", 0, "overall timeout, e.g. 15m")
		asJSON := fs.Bool("json", false, "JSON output")
		rest, err := parseWithLeadingPositional(fs, args[1:])
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		if len(rest) != 1 {
			fmt.Fprintln(e.err, "usage: vivat task resume <job id> [--poll-interval 2s] [--timeout 15m] [--json]")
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
			fmt.Fprintf(e.out, "  %s  %-10s %s  %d bytes\n", a.ID, a.MediaType, a.Mime, a.Size)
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
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown task subcommand %q\n", args[0])
		return ExitUsage
	}
}

func cmdAsset(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat asset ls|show|get <id> [--out <path>] | add <file> [--mime <type>] | url <id> [--json]")
		return ExitUsage
	}
	store := assets.NewStore(config.Home())
	switch args[0] {
	case "list", "ls":
		_, asJSON := splitJSON(args[1:])
		list, err := store.List()
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-asset-list@1", map[string]any{"count": len(list), "assets": list})
			return ExitOK
		}
		if len(list) == 0 {
			fmt.Fprintln(e.out, "no assets")
			return ExitOK
		}
		for _, a := range list {
			fmt.Fprintf(e.out, "%-26s %-6s %-16s %d bytes\n", a.ID, a.MediaType, a.Mime, a.Size)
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
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-asset@1", map[string]any{"asset": asset})
			return ExitOK
		}
		data, _ := json.MarshalIndent(asset, "", "  ")
		fmt.Fprintln(e.out, string(data))
		return ExitOK
	case "url", "link":
		return cmdAssetURL(e, args[1:])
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
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-asset-add@1", map[string]any{"ok": true, "asset": asset})
			return ExitOK
		}
		fmt.Fprintf(e.out, "%s  %s %s %d bytes  (source: %s)\n", asset.ID, asset.MediaType, asset.Mime, asset.Size, path)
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
	case "audio/mpeg":
		return ".mp3"
	case "audio/wav", "audio/x-wav":
		return ".wav"
	case "text/plain":
		return ".txt"
	default:
		return ".bin"
	}
}
