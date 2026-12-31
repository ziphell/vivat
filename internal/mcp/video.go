package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/videoops"
)

func structFields(v any) map[string]any {
	raw, err := json.Marshal(v)
	if err != nil {
		return map[string]any{}
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func argNumberSlice(args map[string]any, key string) []float64 {
	if raw, ok := args[key].(string); ok {
		out := make([]float64, 0)
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			var f float64
			if _, err := fmt.Sscanf(part, "%f", &f); err == nil {
				out = append(out, f)
			}
		}
		return out
	}
	return argFloatSlice(args, key)
}

func normalizeVideoAction(raw string) string {
	a := strings.ToLower(strings.TrimSpace(raw))
	a = strings.ReplaceAll(a, "-", "_")
	switch a {
	case "audio", "extractaudio", "extract":
		return "extract_audio"
	case "resize":
		return "compress"
	}
	return a
}

func handleVideo(ctx context.Context, args map[string]any) (string, bool) {
	action := normalizeVideoAction(argString(args, "action"))
	if action == "" {
		action = "probe"
	}
	if action == "info" {
		action = "probe"
	}
	ref := argString(args, "media")
	if ref == "" {
		ref = argString(args, "ref")
	}
	if ref == "" {
		return jsonPayload("vivat.mcp-video@1", map[string]any{"ok": false, "action": action, "error": "media (asset:<id> or local path) is required"}), true
	}
	if payload, ok := remotePathProblem(ctx, "attachment", "", ref); ok {
		return payload, true
	}
	fail := func(err error) (string, bool) {
		return jsonPayload("vivat.mcp-video@1", map[string]any{"ok": false, "action": action, "media": ref, "error": err.Error()}), true
	}
	save := argBool(args, "save")
	outPath := strings.TrimSpace(argString(args, "out"))
	renderOpts := videoops.RenderOptions{
		Container:   argString(args, "container"),
		Width:       argInt(args, "width"),
		Height:      argInt(args, "height"),
		FPS:         argFloat(args, "fps", 0),
		BitrateKbps: argInt(args, "bitrate"),
		Quality:     argString(args, "quality"),
		Reencode:    argBool(args, "reencode"),
		Timeout:     timeoutSecondsFrom(args, 0),
		Save:        save,
	}
	mark := func(payload map[string]any) map[string]any {
		saved := false
		if _, ok := payload["asset"]; ok {
			saved = true
		}
		if segs, ok := payload["segments"].([]any); ok && len(segs) > 0 {
			if s0, ok := segs[0].(map[string]any); ok {
				if _, has := s0["asset"]; has {
					saved = true
				}
			}
		}
		payload["saved"] = saved
		payload["scratch"] = !saved
		if !saved {
			payload["note"] = "result is a scratch file (not in the asset library); re-run with save=true to store it as an asset"
		}
		return payload
	}
	withHost := func() (*render.Host, error) { return render.Shared() }
	applyOut := func(payload map[string]any, srcPath string) error {
		if outPath == "" {
			return nil
		}
		if err := copyFileTo(srcPath, outPath); err != nil {
			return err
		}
		payload["out"] = outPath
		payload["path"] = outPath
		payload["scratch"] = false
		return nil
	}
	switch action {
	case "probe":
		p, err := recording.ProbeMedia(ref)
		if err != nil && p == nil {
			return fail(err)
		}
		payload := map[string]any{"ok": err == nil, "action": "probe", "media": ref, "probe": p}
		if err != nil {
			payload["error"] = err.Error()
		}
		return jsonPayload("vivat.mcp-video@1", payload), err != nil

	case "trim":
		host, herr := withHost()
		if herr != nil {
			return fail(herr)
		}
		defer host.Close()
		res, err := videoops.Trim(ctx, host, ref, videoops.TrimOptions{
			From: argFloat(args, "from", 0), To: argFloat(args, "to", 0), RenderOptions: renderOpts,
		})
		if err != nil {
			return fail(err)
		}
		payload := mark(structFields(res))
		if oerr := applyOut(payload, res.Path); oerr != nil {
			return fail(oerr)
		}
		payload["ok"] = true
		payload["action"] = action
		payload["media"] = ref
		return jsonPayload("vivat.mcp-video@1", payload), false

	case "compress":
		host, herr := withHost()
		if herr != nil {
			return fail(herr)
		}
		defer host.Close()
		res, err := videoops.Compress(ctx, host, ref, renderOpts)
		if err != nil {
			return fail(err)
		}
		payload := mark(structFields(res))
		if oerr := applyOut(payload, res.Path); oerr != nil {
			return fail(oerr)
		}
		payload["ok"] = true
		payload["action"] = action
		payload["media"] = ref
		return jsonPayload("vivat.mcp-video@1", payload), false

	case "crop":
		host, herr := withHost()
		if herr != nil {
			return fail(herr)
		}
		defer host.Close()
		res, err := videoops.Crop(ctx, host, ref, videoops.CropOptions{
			X: argInt(args, "x"), Y: argInt(args, "y"), W: argInt(args, "w"), H: argInt(args, "h"),
			RenderOptions: renderOpts,
		})
		if err != nil {
			return fail(err)
		}
		payload := mark(structFields(res))
		if oerr := applyOut(payload, res.Path); oerr != nil {
			return fail(oerr)
		}
		payload["ok"] = true
		payload["action"] = action
		payload["media"] = ref
		return jsonPayload("vivat.mcp-video@1", payload), false

	case "split":
		cuts := argNumberSlice(args, "at")
		host, herr := withHost()
		if herr != nil {
			return fail(herr)
		}
		defer host.Close()
		res, err := videoops.Split(ctx, host, ref, videoops.SplitOptions{At: cuts, RenderOptions: renderOpts})
		if err != nil {
			return fail(err)
		}
		payload := mark(structFields(res))
		if outPath != "" {
			if oerr := os.MkdirAll(outPath, 0o755); oerr != nil {
				return fail(oerr)
			}
			outs := make([]string, 0, len(res.Segments))
			for _, seg := range res.Segments {
				ext := seg.Container
				if ext == "" {
					ext = "mp4"
				}
				dst := filepath.Join(outPath, fmt.Sprintf("segment-%02d.%s", seg.Index, ext))
				if cerr := copyFileTo(seg.Path, dst); cerr != nil {
					return fail(cerr)
				}
				outs = append(outs, dst)
			}
			payload["out"] = outPath
			payload["outFiles"] = outs
			payload["scratch"] = false
		}
		payload["ok"] = true
		payload["action"] = action
		payload["media"] = ref
		return jsonPayload("vivat.mcp-video@1", payload), false

	case "mute":
		host, herr := withHost()
		if herr != nil {
			return fail(herr)
		}
		defer host.Close()
		res, err := recording.Mute(ctx, host, ref, recording.MuteOptions{
			Container: argString(args, "container"), Timeout: timeoutSecondsFrom(args, 0), Save: save,
		})
		if err != nil {
			return fail(err)
		}
		payload := mark(structFields(res))
		if oerr := applyOut(payload, res.Path); oerr != nil {
			return fail(oerr)
		}
		payload["ok"] = true
		payload["action"] = action
		payload["media"] = ref
		return jsonPayload("vivat.mcp-video@1", payload), false

	case "extract_audio":
		host, herr := withHost()
		if herr != nil {
			return fail(herr)
		}
		defer host.Close()
		res, err := recording.AudioWithOptions(ctx, host, ref, recording.AudioOptions{
			From: argFloat(args, "from", 0), To: argFloat(args, "to", 0), Save: save,
		})
		if err != nil {
			return fail(err)
		}
		payload := mark(structFields(res))
		if oerr := applyOut(payload, res.Path); oerr != nil {
			return fail(oerr)
		}
		payload["ok"] = true
		payload["action"] = action
		payload["media"] = ref
		return jsonPayload("vivat.mcp-video@1", payload), false

	default:
		return jsonPayload("vivat.mcp-video@1", map[string]any{
			"ok": false, "action": action,
			"error": fmt.Sprintf("unknown action %q (probe|trim|split|compress|crop|mute|extract_audio)", action),
		}), true
	}
}

// copyFileTo streams a scratch/asset file to a user path (creating parent dirs)
// so large videos do not need to fit in memory.
func copyFileTo(srcPath, dstPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()
	if dir := filepath.Dir(dstPath); dir != "" && dir != "." {
		if merr := os.MkdirAll(dir, 0o755); merr != nil {
			return merr
		}
	}
	dst, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	if _, cerr := io.Copy(dst, src); cerr != nil {
		_ = dst.Close()
		_ = os.Remove(dstPath)
		return cerr
	}
	if cerr := dst.Close(); cerr != nil {
		_ = os.Remove(dstPath)
		return cerr
	}
	return nil
}
