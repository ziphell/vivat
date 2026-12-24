package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/imageops"
	"github.com/vivat-ai/vivat/internal/matting"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/renderhost"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/timeline"
	"github.com/vivat-ai/vivat/internal/understand"
)

func timeoutSecondsFrom(args map[string]any, def float64) time.Duration {
	sec := def
	if raw, ok := args["timeout_seconds"]; ok && raw != nil {
		sec = argFloat(args, "timeout_seconds", def)
	}
	if sec <= 0 {
		return 0
	}
	return time.Duration(sec * float64(time.Second))
}

func argFloatSlice(args map[string]any, key string) []float64 {
	raw, ok := args[key].([]any)
	if !ok {
		if list, ok := args[key].([]float64); ok {
			return list
		}
		return nil
	}
	out := make([]float64, 0, len(raw))
	for _, item := range raw {
		switch v := item.(type) {
		case float64:
			out = append(out, v)
		case int:
			out = append(out, float64(v))
		}
	}
	return out
}

// parseFramesArg reads the understand `frames` argument: omitted = auto (unset),
// "off" or 0 = ignore the picture, 1..12 = frame count.
func parseFramesArg(args map[string]any) (int, bool, error) {
	raw, present := args["frames"]
	if !present || raw == nil {
		return 0, false, nil
	}
	switch v := raw.(type) {
	case string:
		s := strings.ToLower(strings.TrimSpace(v))
		if s == "" || s == "auto" {
			return 0, false, nil
		}
		if s == "off" {
			return 0, true, nil
		}
		return 0, false, fmt.Errorf("frames must be 0..%d or \"off\"", understand.MaxFrames)
	case float64:
		n := int(v)
		if n < 0 {
			return 0, false, fmt.Errorf("frames must be 0..%d or \"off\"", understand.MaxFrames)
		}
		if n > understand.MaxFrames {
			n = understand.MaxFrames
		}
		return n, true, nil
	case int:
		if v < 0 {
			return 0, false, fmt.Errorf("frames must be 0..%d or \"off\"", understand.MaxFrames)
		}
		if v > understand.MaxFrames {
			v = understand.MaxFrames
		}
		return v, true, nil
	default:
		return 0, false, fmt.Errorf("frames must be 0..%d or \"off\"", understand.MaxFrames)
	}
}

func mediaRefsFromArgs(args map[string]any) []string {
	out := make([]string, 0, 4)
	collect := func(raw any) {
		switch v := raw.(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				out = append(out, s)
			}
		case []any:
			for _, item := range v {
				if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
					out = append(out, strings.TrimSpace(s))
				}
			}
		case []string:
			for _, s := range v {
				if s = strings.TrimSpace(s); s != "" {
					out = append(out, s)
				}
			}
		}
	}
	collect(args["media"])
	collect(args["refs"])
	collect(args["images"])
	if len(out) == 0 {
		if r := argString(args, "ref"); r != "" {
			out = append(out, r)
		}
	}
	return out
}

func handleUnderstand(ctx context.Context, args map[string]any) (string, bool) {
	refs := mediaRefsFromArgs(args)
	thread := argString(args, "thread")
	prompt := argString(args, "prompt")
	if thread == "" && len(refs) == 0 {
		return jsonPayload("vivat.mcp-understand@1", map[string]any{"error": "media (asset:<id>, local path, or array of images) is required unless thread is given"}), true
	}
	if thread != "" && prompt == "" {
		return jsonPayload("vivat.mcp-understand@1", map[string]any{"error": "prompt is required for a thread follow-up"}), true
	}
	frames, framesSet, ferr := parseFramesArg(args)
	if ferr != nil {
		return jsonPayload("vivat.mcp-understand@1", map[string]any{"error": ferr.Error()}), true
	}
	audio := true
	if _, ok := args["audio"]; ok {
		audio = argBool(args, "audio")
	}
	cfg, err := surface.LoadCtx(ctx)
	if err != nil {
		return jsonPayload("vivat.mcp-understand@1", map[string]any{"error": err.Error()}), true
	}
	optRef, optRefs := "", []string(nil)
	if len(refs) == 1 {
		optRef = refs[0]
	} else if len(refs) > 1 {
		optRefs = refs
	}
	res, uerr := understand.Run(ctx, cfg, understand.Options{
		Ref:          optRef,
		Refs:         optRefs,
		Prompt:       prompt,
		Instructions: argString(args, "instructions"),
		Thread:       thread,
		Mode:         argString(args, "mode"),
		Sampling:     argString(args, "sampling"),
		FPS:          argFloat(args, "fps", 0),
		From:         argFloat(args, "from", 0),
		To:           argFloat(args, "to", 0),
		Frames:       frames,
		FramesSet:    framesSet,
		NoAudio:      !audio,
		MaxEdge:      argInt(args, "max_edge"),
		Provider:     argString(args, "provider"),
		Model:        argString(args, "model"),
		ASRProvider:  argString(args, "asr_provider"),
		ASRModel:     argString(args, "asr_model"),
		Timeout:      timeoutSecondsFrom(args, 0),
	})
	payload := map[string]any{}
	if res != nil {
		payload["media"] = res.MediaType
		payload["ref"] = res.Ref
		payload["route"] = res.Route
		payload["facts"] = res.Facts
		if res.AssetID != "" {
			payload["assetId"] = res.AssetID
		}
		if len(res.Refs) > 0 {
			payload["refs"] = res.Refs
		}
		if res.Provider != "" {
			payload["provider"] = res.Provider
		}
		if res.Model != "" {
			payload["model"] = res.Model
		}
		if res.Text != "" {
			payload["text"] = res.Text
		}
		if res.Thread != "" {
			payload["thread"] = res.Thread
		}
		if res.ParentThread != "" {
			payload["parentThread"] = res.ParentThread
		}
		if res.Cached {
			payload["cached"] = true
		}
		if len(res.Assets) > 0 {
			payload["assets"] = res.Assets
		}
		if len(res.Frames) > 0 {
			payload["frames"] = res.Frames
		}
		if res.Motion != nil {
			payload["motion"] = res.Motion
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
		if len(res.Warnings) > 0 {
			payload["warnings"] = res.Warnings
		}
		if res.Job != nil {
			payload["job"] = res.Job
		}
		if res.TranscriptJob != nil {
			payload["transcriptJob"] = res.TranscriptJob
		}
		if len(res.Usage) > 0 {
			payload["usage"] = res.Usage
		}
	}
	if uerr != nil {
		payload["ok"] = false
		payload["error"] = uerr.Error()
		return jsonPayload("vivat.mcp-understand@1", payload), true
	}
	payload["ok"] = true
	return jsonPayload("vivat.mcp-understand@1", payload), false
}

func handleRecording(ctx context.Context, args map[string]any) (string, bool) {
	action := strings.ToLower(argString(args, "action"))
	if action == "" {
		action = "probe"
	}
	ref := argString(args, "media")
	if ref == "" {
		ref = argString(args, "ref")
	}
	if ref == "" {
		return jsonPayload("vivat.mcp-recording@1", map[string]any{"ok": false, "action": action, "error": "media (asset:<id> or local path) is required"}), true
	}
	fail := func(err error) (string, bool) {
		return jsonPayload("vivat.mcp-recording@1", map[string]any{"ok": false, "action": action, "error": err.Error()}), true
	}
	withHost := func() (*render.Host, error) { return render.Shared() }
	switch action {
	case "probe":
		p, err := recording.ProbeMedia(ref)
		if err != nil && p == nil {
			return fail(err)
		}
		payload := map[string]any{"ok": err == nil, "action": "probe", "probe": p}
		if err != nil {
			payload["error"] = err.Error()
		}
		if cfg, cerr := surface.LoadCtx(ctx); cerr == nil && p != nil {
			payload["routes"] = understand.ProbeRoutes(cfg, p)
		}
		return jsonPayload("vivat.mcp-recording@1", payload), err != nil
	case "frames":
		var host *render.Host
		if p, perr := recording.ProbeMedia(ref); perr == nil && p.MediaType != "image" {
			h, herr := withHost()
			if herr != nil {
				return fail(herr)
			}
			host = h
			defer host.Close()
		}
		frames, err := recording.Frames(ctx, host, ref, recording.FramesOptions{
			Times:       argFloatSlice(args, "times"),
			Count:       argInt(args, "count"),
			Every:       argFloat(args, "every", 0),
			FPS:         argFloat(args, "fps", 0),
			Sampling:    argString(args, "sampling"),
			Threshold:   argFloat(args, "threshold", 0),
			First:       argBool(args, "first"),
			Last:        argBool(args, "last"),
			Start:       argFloat(args, "from", 0),
			End:         argFloat(args, "to", 0),
			MaxEdge:     argInt(args, "max_edge"),
			Timeout:     timeoutSecondsFrom(args, 60),
			IncludeEnds: argBool(args, "include_ends"),
		})
		if err != nil {
			return fail(err)
		}
		return jsonPayload("vivat.mcp-recording@1", map[string]any{"ok": true, "action": "frames", "media": ref, "count": len(frames), "frames": frames}), false
	case "analyze":
		host, herr := withHost()
		if herr != nil {
			return fail(herr)
		}
		defer host.Close()
		analysis, err := recording.Analyze(ctx, host, ref, recording.MotionOptions{
			FPS:       argFloat(args, "fps", 0),
			Start:     argFloat(args, "from", 0),
			End:       argFloat(args, "to", 0),
			MaxEdge:   argInt(args, "max_edge"),
			Threshold: argFloat(args, "threshold", 0),
		})
		if err != nil {
			return fail(err)
		}
		return jsonPayload("vivat.mcp-recording@1", map[string]any{
			"ok": true, "action": "analyze", "media": ref, "analysis": analysis,
		}), false
	case "sheet":
		var host *render.Host
		if p, perr := recording.ProbeMedia(ref); perr == nil && p.MediaType != "image" {
			h, herr := withHost()
			if herr != nil {
				return fail(herr)
			}
			host = h
			defer host.Close()
		}
		res, err := recording.Sheet(ctx, host, ref, recording.SheetOptions{
			Every:     argFloat(args, "every", 0),
			Start:     argFloat(args, "from", 0),
			End:       argFloat(args, "to", 0),
			Columns:   argInt(args, "columns"),
			TileWidth: argInt(args, "tile_width"),
			Timeout:   timeoutSecondsFrom(args, 180),
		})
		if err != nil {
			return fail(err)
		}
		return jsonPayload("vivat.mcp-recording@1", map[string]any{
			"ok": true, "action": "sheet", "media": ref, "asset": res.Asset, "path": res.Path,
			"mime": res.Mime, "width": res.Width, "height": res.Height, "columns": res.Columns, "times": res.Times,
		}), false
	case "audio":
		host, herr := withHost()
		if herr != nil {
			return fail(herr)
		}
		defer host.Close()
		res, err := recording.AudioWithOptions(ctx, host, ref, recording.AudioOptions{
			From: argFloat(args, "from", 0), To: argFloat(args, "to", 0),
		})
		if err != nil {
			return fail(err)
		}
		return jsonPayload("vivat.mcp-recording@1", map[string]any{
			"ok": true, "action": "audio", "media": ref, "asset": res.Asset, "path": res.Path,
			"mime": res.Mime, "bytes": res.Bytes, "format": res.Format,
			"from": res.From, "to": res.To, "duration": res.Duration,
			"deprecated": true, "hint": "legacy alias: prefer vivat_video action=extract_audio",
		}), false
	case "mute":
		host, herr := withHost()
		if herr != nil {
			return fail(herr)
		}
		defer host.Close()
		res, err := recording.Mute(ctx, host, ref, recording.MuteOptions{
			Container: argString(args, "container"),
			Timeout:   timeoutSecondsFrom(args, 120),
		})
		if err != nil {
			return fail(err)
		}
		return jsonPayload("vivat.mcp-recording@1", map[string]any{
			"ok": true, "action": "mute", "media": ref, "asset": res.Asset, "path": res.Path,
			"mime": res.Mime, "container": res.Container, "bytes": res.Bytes,
			"width": res.Width, "height": res.Height, "duration": res.Duration,
			"deprecated": true, "hint": "legacy alias: prefer vivat_video action=mute",
		}), false
	case "beats":
		host, herr := withHost()
		if herr != nil {
			return fail(herr)
		}
		defer host.Close()
		res, err := recording.Beats(ctx, host, ref, argFloat(args, "bucket", 0), argFloat(args, "sensitivity", 0.5))
		if err != nil {
			return fail(err)
		}
		return jsonPayload("vivat.mcp-recording@1", map[string]any{
			"ok": true, "action": "beats", "media": ref, "duration": res.Duration, "analysis": res.Analysis,
		}), false
	default:
		return jsonPayload("vivat.mcp-recording@1", map[string]any{"ok": false, "action": action, "error": fmt.Sprintf("unknown action %q (probe|frames|analyze|sheet|beats; legacy aliases: audio, mute)", action)}), true
	}
}

func handleImage(ctx context.Context, args map[string]any) (string, bool) {
	action := strings.ToLower(argString(args, "action"))
	if action == "" {
		action = "info"
	}
	if action == "inspect" {
		action = "info"
	}
	ref := argString(args, "ref")
	if ref == "" {
		ref = argString(args, "media")
	}
	if ref == "" {
		return jsonPayload("vivat.mcp-image@1", map[string]any{"ok": false, "action": action, "error": "ref (asset:<id> or local path) is required"}), true
	}
	if action == "cutout" {
		cfg, err := config.Load()
		if err != nil {
			return jsonPayload("vivat.mcp-image@1", map[string]any{"ok": false, "action": action, "error": err.Error()}), true
		}
		opts := matting.Options{
			Engine:     argString(args, "engine"),
			LocalModel: argString(args, "local_model"),
			Provider:   argString(args, "provider"),
			Model:      argString(args, "model"),
			Timeout:    timeoutSecondsFrom(args, 300),
		}
		var res *matting.Result
		var cerr error
		if matting.UsesLocal(cfg, opts) {
			if out, handled, derr := renderhost.TryCutoutLocal(ctx, ref, opts); handled {
				res, cerr = out, derr
			}
		}
		if res == nil && cerr == nil {
			var host *render.Host
			if h, herr := render.Shared(); herr == nil {
				host = h
			}
			res, cerr = matting.Cutout(ctx, host, cfg, ref, opts)
		}
		if cerr != nil {
			return jsonPayload("vivat.mcp-image@1", map[string]any{"ok": false, "action": action, "error": cerr.Error()}), true
		}
		return jsonPayload("vivat.mcp-image@1", map[string]any{
			"ok": true, "action": action, "engine": res.Engine, "model": res.Model, "provider": res.Provider, "kind": res.Kind,
			"asset": res.Asset, "path": res.Path, "mime": res.Mime,
			"width": res.Width, "height": res.Height, "bytes": res.Bytes,
			"inputWidth": res.InputWidth, "inputHeight": res.InputHeight,
			"inferMs": res.InferMs, "sessionMs": res.SessionMs, "loadMs": res.LoadMs, "totalMs": res.TotalMs, "queuedMs": res.QueuedMs,
		}), false
	}
	if action == "info" {
		info, err := imageops.Inspect(ref)
		if err != nil {
			return jsonPayload("vivat.mcp-image@1", map[string]any{"ok": false, "action": action, "error": err.Error()}), true
		}
		return jsonPayload("vivat.mcp-image@1", map[string]any{"ok": true, "action": action, "info": info}), false
	}
	res, err := imageops.Apply(ref, imageops.Options{
		Op:      action,
		Width:   argInt(args, "width"),
		Height:  argInt(args, "height"),
		MaxEdge: argInt(args, "max_edge"),
		X:       argInt(args, "x"),
		Y:       argInt(args, "y"),
		W:       argInt(args, "w"),
		H:       argInt(args, "h"),
		Degrees: argInt(args, "degrees"),
		Format:  argString(args, "format"),
		Quality: argInt(args, "quality"),
	})
	if err != nil {
		return jsonPayload("vivat.mcp-image@1", map[string]any{"ok": false, "action": action, "error": err.Error()}), true
	}
	return jsonPayload("vivat.mcp-image@1", map[string]any{
		"ok": true, "action": res.Op, "asset": res.Asset, "path": res.Path,
		"width": res.Width, "height": res.Height, "info": res.Info,
	}), false
}

// timelineCreateMCP creates a new timeline skeleton (same as CLI create).
func timelineCreateMCP(args map[string]any) ([]map[string]any, bool) {
	path := argString(args, "path")
	if path == "" {
		return timelineText(map[string]any{"ok": false, "error": "path is required (timeline directory or index.tlml.html)"}, true)
	}
	dir := path
	file := path
	if strings.HasSuffix(strings.ToLower(path), ".tlml.html") {
		dir = filepath.Dir(path)
	} else {
		file = filepath.Join(path, timeline.DefaultSourceFile)
	}
	if abs, err := pathx.Abs(dir); err == nil {
		dir = abs
		if !strings.HasSuffix(strings.ToLower(path), ".tlml.html") {
			file = filepath.Join(abs, timeline.DefaultSourceFile)
		}
	}
	if absFile, err := pathx.Abs(file); err == nil {
		file = absFile
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	if _, statErr := os.Stat(file); statErr == nil && !argBool(args, "force") {
		return timelineText(map[string]any{"ok": false, "error": fmt.Sprintf("%s already exists (use force=true to overwrite)", file), "path": file}, true)
	}
	width := argInt(args, "width")
	if width <= 0 {
		width = 1080
	}
	height := argInt(args, "height")
	if height <= 0 {
		height = 1920
	}
	fps := argFloat(args, "fps", 0)
	if fps <= 0 {
		fps = 30
	}
	doc := &timeline.Document{
		Width: width, Height: height, FPS: fps, Revision: 1,
		Tracks: []timeline.Track{
			{Kind: "video"},
			{Kind: "caption"},
		},
	}
	if err := doc.Validate(); err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	if err := os.WriteFile(file, []byte(timeline.PrintTLML(doc)), 0o644); err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	return timelineText(map[string]any{
		"ok": true, "path": file, "revision": doc.Revision,
		"width": doc.Width, "height": doc.Height, "fps": doc.FPS,
	}, false)
}
