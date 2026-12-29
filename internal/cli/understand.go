package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/understand"
)

// parseFramesFlag reads --frames: auto unset, off=0, or an explicit count clamped to MaxFrames.
func parseFramesFlag(raw string) (int, bool, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" || v == "auto" {
		return 0, false, nil
	}
	if v == "off" {
		return 0, true, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, false, fmt.Errorf("--frames takes 0..%d or off", understand.MaxFrames)
	}
	if n > understand.MaxFrames {
		n = understand.MaxFrames
	}
	return n, true, nil
}

func cmdUnderstand(e *env, args []string) int {
	fs := newFlagSet("understand")
	prompt := fs.String("prompt", "", "question/task (default on a fresh call: structured replication analysis)")
	system := fs.String("system", "", "extra system instructions")
	thread := fs.String("thread", "", "earlier answer handle to continue / branch from (with media and --prompt, read new media into the thread; media options alone re-read the thread's source)")
	mode := fs.String("mode", "auto", "route: auto | native-video | frames-audio | audio | frames | transcript | transcript-frames")
	sampling := fs.String("sampling", "auto", "fallback frame sampling when local change measurement finds no strong window: auto | timeline | changes (changes is frame selection, not cut detection)")
	fps := fs.Float64("fps", 0, "frames route: frame density, one frame every 1/fps seconds (0.1-10; measurement default 2 = 0.5s/sample, also the local change measurement rate; ignored when the route reads no frames); --mode native-video: provider-side video sampling fps mapped to protocol request.videoFps")
	from := fs.Float64("from", 0, "inspection window start in seconds, decimals OK; both boundary moments are included (closed [from,to], unlike a half-open clip range)")
	to := fs.Float64("to", 0, "inspection window end in seconds, decimals OK (0 = to the end); the closing moment is included (closed [from,to])")
	framesFlag := fs.String("frames", "auto", "frames to read: auto (grows with length, one per 3s, 6-24) | 0-24 | off; explicit up to 24 for dense action/cuts")
	audio := fs.Bool("audio", true, "use the soundtrack (false ignores audio)")
	maxEdge := fs.Int("max-edge", 768, "cap sampled frame size")
	var images stringList
	fs.Var(&images, "image", "image reference for multi-image understanding (repeatable; max = model maxImages)")
	projectFlag := fs.String("project", "", "project name/id when the subject is a timeline id")
	timelineFlag := fs.String("timeline", "", "timeline id/name inside --project, or a unique timeline id/name / project name / project/timeline in the project store; resolves the subject without a path")
	provider := fs.String("provider", "", "vision/text provider (default: models.defaults.text / provider defaults)")
	model := fs.String("model", "", "vision/text model id, <provider>://<model>")
	asrProvider := fs.String("asr-provider", "", "transcription provider (default: models.defaults.transcription)")
	asrModel := fs.String("asr-model", "", "transcription model id, <provider>://<model>")
	timeout := fs.Duration("timeout", 0, "overall timeout per model call (default 30m), e.g. 45m")
	asJSON := fs.Bool("json", false, "JSON output")
	quiet := fs.Bool("quiet", false, "print only the answer text (for scripts)")
	trailingJSON := false
	filtered := make([]string, 0, len(args))
	for _, a := range args {
		if a == "--json" {
			trailingJSON = true
			continue
		}
		filtered = append(filtered, a)
	}
	rest, err := parseWithLeadingPositional(fs, filtered)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if trailingJSON {
		*asJSON = true
	}
	frames, framesSet, ferr := parseFramesFlag(*framesFlag)
	if ferr != nil {
		fmt.Fprintln(e.err, ferr)
		return ExitUsage
	}
	ref := ""
	var refs []string
	p := strings.TrimSpace(*prompt)
	threadSet := strings.TrimSpace(*thread) != ""
	timelineID := strings.TrimSpace(*timelineFlag)
	if threadSet {
		// Follow-up on an earlier answer: positionals are the question, unless --prompt already
		// states it — then leading positionals name new media to read into the thread.
		for _, im := range images {
			refs = append(refs, im)
		}
		if timelineID != "" {
			refs = append(refs, "timeline:"+timelineID)
		}
		if p != "" {
			refs = append(refs, rest...)
		} else if len(rest) > 0 {
			p = strings.Join(rest, " ")
		}
		if p == "" {
			fmt.Fprintln(e.err, "usage: vivat understand --thread <handle> \"<question>\" [--json]")
			fmt.Fprintln(e.err, "       vivat understand --thread <handle> <media> --prompt \"<question>\" [--json]")
			return ExitUsage
		}
	} else if timelineID != "" {
		// --timeline names the subject by id; any trailing words are the question unless --prompt
		// was given explicitly.
		if p == "" && len(rest) > 0 {
			p = strings.Join(rest, " ")
		}
		refs = append(refs, "timeline:"+timelineID)
	} else if len(images) > 0 {
		refs = append(refs, []string(images)...)
		if p == "" && len(rest) > 0 {
			p = strings.Join(rest, " ")
		}
	} else {
		if len(rest) < 1 {
			fmt.Fprintln(e.err, "usage: vivat understand <media> [prompt...] [--mode auto|native-video|frames-audio|audio|frames|transcript|transcript-frames] [--sampling auto|timeline|changes] [--frames N|off] [--from S --to S] [--json]")
			fmt.Fprintln(e.err, "       vivat understand --image a.png --image b.png [--prompt \"...\"] [--json]")
			return ExitUsage
		}
		refs = []string{rest[0]}
		if p == "" && len(rest) > 1 {
			p = strings.Join(rest[1:], " ")
		}
	}
	if len(refs) == 1 {
		ref = refs[0]
		refs = nil
	} else if len(refs) == 0 && !threadSet {
		fmt.Fprintln(e.err, "media is required")
		return ExitUsage
	}
	cfg, cerr := surface.Load()
	if cerr != nil {
		fmt.Fprintln(e.err, cerr)
		return ExitError
	}
	res, uerr := understand.Run(context.Background(), cfg, understand.Options{
		Ref: ref, Refs: refs, Project: *projectFlag, Prompt: p, Instructions: *system, Thread: strings.TrimSpace(*thread),
		Mode: *mode, Sampling: *sampling, FPS: *fps, From: *from, To: *to,
		Frames: frames, FramesSet: framesSet, NoAudio: !*audio, MaxEdge: *maxEdge,
		Provider: *provider, Model: *model, ASRProvider: *asrProvider, ASRModel: *asrModel,
		Timeout: *timeout, Progress: func(stage string) {
			if !*asJSON && !*quiet {
				fmt.Fprintln(e.err, "[understand]", stage)
			}
		},
	})
	if uerr != nil {
		if *asJSON {
			payload := map[string]any{"ok": false, "error": uerr.Error()}
			if res != nil {
				payload["text"] = res.Text
				payload["media"] = res.MediaType
				payload["route"] = res.Route
				payload["frames"] = res.Frames
				payload["facts"] = res.Facts
				payload["job"] = res.Job
				payload["transcriptJob"] = res.TranscriptJob
			}
			_ = writeJSON(e.out, "vivat.cli-understand@1", payload)
		} else {
			fmt.Fprintln(e.err, "error:", uerr)
		}
		return ExitError
	}
	if *quiet {
		if res.Text != "" {
			fmt.Fprintln(e.out, res.Text)
		}
		return ExitOK
	}
	if *asJSON {
		payload := map[string]any{
			"ok": true, "text": res.Text, "media": res.MediaType, "ref": res.Ref, "route": res.Route,
			"provider": res.Provider, "model": res.Model, "facts": res.Facts,
			"assets": res.Assets, "warnings": res.Warnings, "cached": res.Cached,
		}
		if res.AssetID != "" {
			payload["assetId"] = res.AssetID
		}
		if len(res.Refs) > 0 {
			payload["refs"] = res.Refs
		}
		if res.Thread != "" {
			payload["thread"] = res.Thread
		}
		if res.ParentThread != "" {
			payload["parentThread"] = res.ParentThread
		}
		if len(res.Frames) > 0 {
			payload["frames"] = res.Frames
		}
		if res.Transcript != "" {
			payload["transcript"] = res.Transcript
		}
		if len(res.TranscriptAssets) > 0 {
			payload["transcriptAssets"] = res.TranscriptAssets
		}
		if res.ExtractedAudio != nil {
			payload["extractedAudio"] = res.ExtractedAudio
		}
		if res.TranscriptJob != nil {
			payload["transcriptJob"] = res.TranscriptJob
		}
		if res.Job != nil {
			payload["job"] = res.Job
		}
		if len(res.Usage) > 0 {
			payload["usage"] = res.Usage
		}
		if len(res.MotionCandidates) > 0 {
			payload["motionCandidates"] = res.MotionCandidates
		}
		if res.NeedsFollowUp {
			payload["needsFollowUp"] = true
		}
		if res.Preliminary {
			payload["preliminary"] = true
		}
		if len(res.FollowUps) > 0 {
			payload["followUps"] = res.FollowUps
		}
		_ = writeJSON(e.out, "vivat.cli-understand@1", payload)
		return ExitOK
	}
	if res.Text != "" {
		fmt.Fprintln(e.out, res.Text)
	}
	if res.Facts != "" {
		fmt.Fprintf(e.out, "\n— %s.\n", res.Facts)
	}
	if res.NeedsFollowUp && len(res.FollowUps) > 0 {
		parts := make([]string, 0, len(res.FollowUps))
		for _, f := range res.FollowUps {
			parts = append(parts, fmt.Sprintf("fromMs=%d toMs=%d (understand from=%.2f to=%.2f) fps=%g frames=%d",
				f.FromMs, f.ToMs, float64(f.FromMs)/1000, float64(f.ToMs)/1000, f.FPS, f.Frames))
		}
		fmt.Fprintf(e.out, "— verify candidate windows: %s\n", strings.Join(parts, "; "))
	}
	if res.Thread != "" {
		fmt.Fprintf(e.out, "— thread %s\n", res.Thread)
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(e.out, "warning:", w)
	}
	if res.Job != nil {
		fmt.Fprintf(e.out, "job %s: %s\n", res.Job.ID, res.Job.Status)
	}
	return ExitOK
}
