package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/timelinegen"
)

// timelineVoice synthesizes text with the configured TTS model (capability
// audio), stores the audio as an asset, places it on an audio track and —
// when asked — lays the timings down as caption cues (and optionally an SRT
// file). One revision bump for the whole take.
func timelineVoice(e *env, args []string) int {
	fs := newFlagSet("timeline voice")
	textFlag := fs.String("text", "", "the script to speak")
	textFile := fs.String("text-file", "", "read the script from a file")
	model := fs.String("model", "", "audio model id or <provider>/<model> (default: configured audio model)")
	provider := fs.String("provider", "", "provider instance id")
	voice := fs.String("voice", "", "voice id (see `vivat voices`)")
	speed := fs.Float64("speed", 0, "speaking speed 0.5-2.0")
	language := fs.String("language", "", "language hint where the protocol reads it")
	instructions := fs.String("instructions", "", "voice style instructions (comma-separated)")
	at := fs.Float64("at", 0, "timeline start in seconds (default: after the last clip on the target audio track)")
	trackFlag := fs.String("track", "", "audio track id to place the voice-over on (default: first audio track, or a new one)")
	subtitlesFlag := fs.Bool("subtitles", false, "lay the spoken timings down as caption cues")
	subtitleTrack := fs.String("subtitle-track", "", "caption track id, or \"new\" (default: first caption track)")
	replace := fs.Bool("replace", false, "with --subtitles: clear that caption track before adding the new cues")
	srtPath := fs.String("srt", "", "write the spoken timings to this .srt file")
	asJSON := fs.Bool("json", false, "JSON output")
	var opts stringList
	fs.Var(&opts, "opt", "provider option ns.key=value (repeatable)")
	// `--srt` may be given bare (auto-name beside the timeline): rewrite it to
	// `--srt=auto` when no path follows.
	processed := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "--srt" && (i+1 >= len(args) || strings.HasPrefix(args[i+1], "-")) {
			processed = append(processed, "--srt=auto")
			continue
		}
		processed = append(processed, args[i])
	}
	rest, err := parseWithLeadingPositional(fs, processed)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	atSet, speedSet := false, false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "at":
			atSet = true
		case "speed":
			speedSet = true
		}
	})
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline voice <dir|index.tlml.html> --text \"…\" | --text-file <path> [--voice <id>] [--speed 0.5-2] [--at <s>] [--track <audio track>] [--subtitles [--subtitle-track <id|new>] [--replace]] [--srt <file.srt>] [--model <m>] [--json]")
		return ExitUsage
	}
	if atSet && *at < 0 {
		fmt.Fprintln(e.err, "--at must be seconds on the timeline")
		return ExitUsage
	}
	if speedSet && (*speed < 0.5 || *speed > 2) {
		fmt.Fprintln(e.err, "--speed must be between 0.5 and 2.0")
		return ExitUsage
	}
	spoken := strings.TrimSpace(*textFlag)
	if strings.TrimSpace(*textFile) != "" {
		data, rerr := os.ReadFile(*textFile)
		if rerr != nil {
			fmt.Fprintln(e.err, rerr)
			return ExitError
		}
		spoken = strings.TrimSpace(string(data))
	}
	if spoken == "" {
		fmt.Fprintln(e.err, "voice needs --text \"…\" or --text-file <path>")
		return ExitUsage
	}
	providerOptions, perr := parseProviderOptions(opts)
	if perr != nil {
		fmt.Fprintln(e.err, perr)
		return ExitUsage
	}
	if strings.TrimSpace(*subtitleTrack) != "" && !*subtitlesFlag {
		fmt.Fprintln(e.err, "--subtitle-track needs --subtitles")
		return ExitUsage
	}
	if sp := strings.TrimSpace(*srtPath); sp != "" && sp != "auto" && !strings.HasSuffix(strings.ToLower(sp), ".srt") {
		fmt.Fprintln(e.err, "--srt writes SubRip — name the file .srt")
		return ExitUsage
	}
	cfg, cerr := config.Load()
	if cerr != nil {
		fmt.Fprintln(e.err, cerr)
		return ExitError
	}
	result, verr := timelinegen.Voice(context.Background(), cfg, rest[0], timelinegen.VoiceOptions{
		Text: spoken, Provider: *provider, Model: *model, Voice: *voice,
		Language: *language, Instructions: *instructions,
		Speed: *speed, SpeedSet: speedSet, At: *at, AtSet: atSet,
		Track: *trackFlag, SubtitleTrack: *subtitleTrack,
		Subtitles: *subtitlesFlag, Replace: *replace, SrtPath: *srtPath,
		ProviderOptions: providerOptions,
	})
	if verr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-error@1", map[string]any{"error": verr.Error()})
		} else {
			fmt.Fprintln(e.err, "error:", verr)
		}
		return ExitError
	}
	if *asJSON {
		payload := map[string]any{
			"ok":       true,
			"path":     result.Path,
			"revision": result.Revision,
			"audio":    result.Audio.ID,
			"asset":    result.Audio,
			"format":   result.Format,
			"provider": result.Provider,
			"model":    result.Model,
			"trackId":  result.TrackID,
			"clipId":   result.ClipID,
			"start":    result.Start,
			"duration": result.Duration,
			"end":      result.End,
		}
		if result.Voice != "" {
			payload["voice"] = result.Voice
		}
		if result.SubtitleTrackID != "" {
			payload["subtitleTrackId"] = result.SubtitleTrackID
		}
		if result.SrtPath != "" {
			payload["srt"] = result.SrtPath
		}
		if len(result.Cues) > 0 {
			payload["cues"] = result.Cues
		}
		_ = writeJSON(e.out, "vivat.cli-timeline-voice@1", payload)
		return ExitOK
	}
	fmt.Fprintf(e.out, "voice-over %.2fs on %s at %.2fs (clip %s, asset %s) → %s, now revision %d\n", result.Duration, result.TrackID, result.Start, result.ClipID, result.Audio.ID, result.Path, result.Revision)
	if result.SubtitleTrackID != "" {
		fmt.Fprintf(e.out, "  %d caption cue(s) on %s\n", len(result.Cues), result.SubtitleTrackID)
	}
	if result.SrtPath != "" {
		fmt.Fprintf(e.out, "  srt: %s\n", result.SrtPath)
	}
	return ExitOK
}

type subtitlesAutoOptions struct {
	src, clip, model, provider, language, preset, track string
	replace                                             bool
	asJSON                                              bool
}

// timelineSubtitlesAuto transcribes a media file (or a clip's source) and lays
// the cues on a caption track.
func timelineSubtitlesAuto(e *env, path string, opts subtitlesAutoOptions) int {
	fail := func(msg string) int {
		if opts.asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-subtitles@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	cfg, err := config.Load()
	if err != nil {
		return fail(err.Error())
	}
	result, aerr := timelinegen.SubtitlesAuto(context.Background(), cfg, path, timelinegen.SubtitlesAutoOptions{
		Src: opts.src, HasSrc: true, Clip: opts.clip, Provider: opts.provider, Model: opts.model,
		Language: opts.language, Preset: opts.preset, Track: opts.track, Replace: opts.replace,
	})
	if aerr != nil {
		return fail(aerr.Error())
	}
	if opts.asJSON {
		payload := map[string]any{
			"ok": true, "path": result.Path, "revision": result.Revision, "source": result.Source,
			"cues": len(result.Cues), "trackId": result.TrackID, "cueList": result.Cues,
			"provider": result.Provider, "model": result.Model,
		}
		if result.ClipID != "" {
			payload["clip"] = result.ClipID
		}
		_ = writeJSON(e.out, "vivat.cli-timeline-subtitles@1", payload)
		return ExitOK
	}
	mapped := ""
	if result.ClipID != "" {
		mapped = " mapped onto clip " + result.ClipID
	}
	fmt.Fprintf(e.out, "Transcribed %s into %d subtitle cue(s)%s → %s, now revision %d.\n", result.Source, len(result.Cues), mapped, result.Path, result.Revision)
	return ExitOK
}
