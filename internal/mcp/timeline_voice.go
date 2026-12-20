package mcp

import (
	"context"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/timelinegen"
)

func timelineVoiceMCP(ctx context.Context, path string, args map[string]any) ([]map[string]any, bool) {
	cfg, err := config.Load()
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	opts := timelinegen.VoiceOptions{
		Text:            argString(args, "text"),
		Provider:        argString(args, "provider"),
		Model:           argString(args, "model"),
		Voice:           argString(args, "voice"),
		Language:        argString(args, "language"),
		Instructions:    argString(args, "instructions"),
		Track:           argString(args, "track"),
		SubtitleTrack:   argString(args, "subtitle_track"),
		Subtitles:       argBool(args, "subtitles"),
		Replace:         argBool(args, "replace"),
		SrtPath:         argString(args, "srt"),
		ProviderOptions: argProviderOptions(args),
	}
	if _, ok := args["speed"]; ok {
		opts.Speed = argFloat(args, "speed", 0)
		opts.SpeedSet = true
	}
	if _, ok := args["at"]; ok {
		opts.At = argFloat(args, "at", 0)
		opts.AtSet = true
	}
	result, verr := timelinegen.Voice(ctx, cfg, path, opts)
	if verr != nil {
		return timelineText(map[string]any{"ok": false, "error": verr.Error()}, true)
	}
	fields := map[string]any{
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
		fields["voice"] = result.Voice
	}
	if result.SubtitleTrackID != "" {
		fields["subtitleTrackId"] = result.SubtitleTrackID
	}
	if result.SrtPath != "" {
		fields["srt"] = result.SrtPath
	}
	if len(result.Cues) > 0 {
		fields["cues"] = result.Cues
	}
	return timelineText(fields, false)
}

func timelineSubtitlesAutoMCP(ctx context.Context, path string, args map[string]any) ([]map[string]any, bool) {
	cfg, err := config.Load()
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	src := argString(args, "src")
	_, hasSrc := args["src"]
	result, serr := timelinegen.SubtitlesAuto(ctx, cfg, path, timelinegen.SubtitlesAutoOptions{
		Src: src, HasSrc: hasSrc, Clip: argString(args, "clip"),
		Provider: argString(args, "provider"), Model: argString(args, "model"),
		Language: argString(args, "language"), Preset: argString(args, "preset"),
		Track: argString(args, "track"), Replace: argBool(args, "replace"),
	})
	if serr != nil {
		return timelineText(map[string]any{"ok": false, "error": serr.Error()}, true)
	}
	fields := map[string]any{
		"ok":       true,
		"path":     result.Path,
		"revision": result.Revision,
		"source":   result.Source,
		"cues":     len(result.Cues),
		"cueList":  result.Cues,
		"trackId":  result.TrackID,
		"provider": result.Provider,
		"model":    result.Model,
	}
	if result.ClipID != "" {
		fields["clip"] = result.ClipID
	}
	return timelineText(fields, false)
}
