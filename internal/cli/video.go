package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/renderhost"
	"github.com/vivat-ai/vivat/internal/timeline"
	"github.com/vivat-ai/vivat/internal/videoops"
)

const videoUsage = `usage: vivat video <action> <media> [flags]

actions:
  probe <media>                                        Inspect a video (metadata, duration, dimensions)
  trim <media> --from S --to S                         Cut a time range (lossless packet copy by default; --reencode for exact WebCodecs encode)
  split <media> --at S[,S...]                          Cut at time points into multiple videos (lossless by default)
  compress <media> [--width W --height H --fps N] [--bitrate KBPS] [--quality low|medium|high|very-high] [--container mp4|webm]
  crop <media> --x X --y Y --w W --h H [--width W --height H]  Crop a pixel rectangle
  mute <media> [--container mp4|webm]                  Remove the audio track losslessly (no video re-encode)
  extract_audio <media> [--from S --to S]              Extract the soundtrack as MP3

common flags: --out <file|dir> (write files there only) --save (store output as library asset) --timeout 30m --json
(outputs default to scratch files under $VIVAT_HOME/tmp; not added to the asset library)`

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

func parseFloatList(values []string) ([]float64, error) {
	out := make([]float64, 0, len(values))
	for _, raw := range values {
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			v, err := strconv.ParseFloat(part, 64)
			if err != nil {
				return nil, fmt.Errorf("invalid time %q", part)
			}
			out = append(out, v)
		}
	}
	return out, nil
}

func resultLabel(assetID string) string {
	if assetID != "" {
		return assetID
	}
	return "scratch"
}

func printVideoScratchHint(e *env, written string) {
	if strings.TrimSpace(written) != "" {
		fmt.Fprintln(e.out, "file only — not in the asset library (--save also stores it)")
		return
	}
	fmt.Fprintln(e.out, "scratch file — not in the asset library (--save stores it; --out picks a path; `vivat asset add <file>` promotes it)")
}

func writeVideoOut(srcPath, outPath string) error {
	if strings.TrimSpace(outPath) == "" {
		return nil
	}
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if merr := os.MkdirAll(dir, 0o755); merr != nil {
			return merr
		}
	}
	dst, err := os.Create(outPath)
	if err != nil {
		return err
	}
	if _, cerr := io.Copy(dst, src); cerr != nil {
		_ = dst.Close()
		_ = os.Remove(outPath)
		return cerr
	}
	if cerr := dst.Close(); cerr != nil {
		_ = os.Remove(outPath)
		return cerr
	}
	return nil
}

func cmdVideo(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, videoUsage)
		return ExitUsage
	}
	if args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintln(e.out, videoUsage)
		return ExitOK
	}
	action := normalizeVideoAction(args[0])
	fs := newFlagSet("video " + action)
	var atTimes stringList
	fs.Var(&atTimes, "at", "split: cut time in seconds (repeatable or comma-separated, e.g. --at 5,12)")
	from := fs.Float64("from", 0, "trim/extract_audio: window start in seconds")
	to := fs.Float64("to", 0, "trim/extract_audio: window end in seconds (0 = to the end)")
	width := fs.Int("width", 0, "output width in pixels (preserves aspect when height is omitted)")
	height := fs.Int("height", 0, "output height in pixels (preserves aspect when width is omitted)")
	fps := fs.Float64("fps", 0, "output frame rate (compress/trim/split; 0 = source)")
	bitrate := fs.Int("bitrate", 0, "video bitrate in kbps (compress/trim/split)")
	quality := fs.String("quality", "", "quality: low | medium | high | very-high")
	container := fs.String("container", "", "output container: mp4 | webm (default: keep source container family)")
	x := fs.Int("x", 0, "crop: left edge in source pixels")
	y := fs.Int("y", 0, "crop: top edge in source pixels")
	w := fs.Int("w", 0, "crop: crop width in source pixels")
	h := fs.Int("h", 0, "crop: crop height in source pixels")
	outPath := fs.String("out", "", "write the output to this file only (split: a directory of segment files); without --save nothing is added to the asset library")
	save := fs.Bool("save", false, "store the output in the asset library (default: scratch file under $VIVAT_HOME/tmp; --out writes the file only)")
	reencode := fs.Bool("reencode", false, "trim/split: force WebCodecs re-encode instead of the lossless packet-copy remux")
	timeout := fs.Duration("timeout", 0, "whole operation timeout (default 30m)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args[1:])
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, videoUsage)
		return ExitUsage
	}
	ref := rest[0]
	fail := func(err error) int {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-video@1", map[string]any{"ok": false, "action": action, "media": ref, "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	emitJSON := func(fields map[string]any) int {
		fields["ok"] = true
		fields["action"] = action
		fields["media"] = ref
		if strings.TrimSpace(*outPath) != "" {
			fields["out"] = *outPath
		}
		_ = writeJSON(e.out, "vivat.cli-video@1", fields)
		return ExitOK
	}
	emitResultJSON := func(v any, out string) int {
		raw, _ := json.Marshal(v)
		fields := map[string]any{}
		_ = json.Unmarshal(raw, &fields)
		if out != "" {
			fields["out"] = out
		}
		_, hasAsset := fields["asset"]
		fields["saved"] = hasAsset
		fields["scratch"] = !hasAsset && out == ""
		return emitJSON(fields)
	}
	renderOpts := videoops.RenderOptions{
		Container: *container, Width: *width, Height: *height, FPS: *fps,
		BitrateKbps: *bitrate, Quality: *quality, Reencode: *reencode, Timeout: *timeout,
		Save: *save,
	}
	ctx := context.Background()
	var localHost *render.Host
	defer func() {
		if localHost != nil {
			localHost.Close()
		}
	}()
	ensureHost := func() (*render.Host, error) {
		if localHost != nil {
			return localHost, nil
		}
		h, herr := render.New()
		if herr != nil {
			return nil, herr
		}
		localHost = h
		return h, nil
	}
	engine := videoops.Engine{
		Save: *save,
		ExportFn: func(ctx context.Context, opts timeline.ExportOptions) (*timeline.ExportResult, error) {
			if res, handled, xerr := renderhost.TryExportDoc(ctx, opts); handled {
				return res, xerr
			}
			h, herr := ensureHost()
			if herr != nil {
				return nil, herr
			}
			return timeline.Export(ctx, h, opts)
		},
		RemuxFn: func(ctx context.Context, ref string, opts recording.RemuxOptions) (*recording.RemuxResult, error) {
			if res, handled, xerr := renderhost.TryRecordingRemux(ctx, ref, opts); handled {
				return res, xerr
			}
			h, herr := ensureHost()
			if herr != nil {
				return nil, herr
			}
			return recording.Remux(ctx, h, ref, opts)
		},
	}

	switch action {
	case "probe", "info":
		p, perr := recording.ProbeMedia(ref)
		if perr != nil && p == nil {
			return fail(perr)
		}
		if *asJSON {
			raw, _ := json.Marshal(p)
			fields := map[string]any{}
			_ = json.Unmarshal(raw, &fields)
			if perr != nil {
				fields["ok"] = false
				fields["action"] = action
				fields["error"] = perr.Error()
				_ = writeJSON(e.out, "vivat.cli-video@1", fields)
			} else {
				emitJSON(fields)
			}
		} else {
			fmt.Fprintf(e.out, "media: %s (%s)\npath: %s\n", p.MediaType, p.Mime, p.Path)
			if p.Duration != nil {
				fmt.Fprintf(e.out, "duration: %.3fs\n", *p.Duration)
			}
			if p.Width > 0 || p.Height > 0 {
				fmt.Fprintf(e.out, "size: %dx%d  fps=%.2f  codec=%s  audio=%v\n", p.Width, p.Height, p.FPS, p.Codec, p.HasAudio)
			} else {
				fmt.Fprintf(e.out, "audio: %v\n", p.HasAudio)
			}
		}
		if perr != nil {
			return ExitError
		}
		return ExitOK

	case "trim":
		res, rerr := engine.Trim(ctx, ref, videoops.TrimOptions{From: *from, To: *to, RenderOptions: renderOpts})
		if rerr != nil {
			return fail(rerr)
		}
		written := ""
		if strings.TrimSpace(*outPath) != "" {
			if werr := writeVideoOut(res.Path, *outPath); werr != nil {
				return fail(werr)
			}
			written = *outPath
		}
		if *asJSON {
			return emitResultJSON(res, written)
		}
		fmt.Fprintf(e.out, "%s  %s  %dx%d  %.2fs  %d bytes\npath: %s\n", resultLabel(res.Asset.ID), res.Mime, res.Width, res.Height, res.Duration, res.Bytes, res.Path)
		if written != "" {
			fmt.Fprintf(e.out, "out: %s\n", written)
		}
		if res.Asset.ID == "" {
			printVideoScratchHint(e, written)
		}
		return ExitOK

	case "compress":
		res, rerr := engine.Compress(ctx, ref, renderOpts)
		if rerr != nil {
			return fail(rerr)
		}
		written := ""
		if strings.TrimSpace(*outPath) != "" {
			if werr := writeVideoOut(res.Path, *outPath); werr != nil {
				return fail(werr)
			}
			written = *outPath
		}
		if *asJSON {
			return emitResultJSON(res, written)
		}
		fmt.Fprintf(e.out, "%s  %s  %dx%d  %.2ffps  %.2fs  %d bytes\npath: %s\n", resultLabel(res.Asset.ID), res.Mime, res.Width, res.Height, res.FPS, res.Duration, res.Bytes, res.Path)
		if written != "" {
			fmt.Fprintf(e.out, "out: %s\n", written)
		}
		if res.Asset.ID == "" {
			printVideoScratchHint(e, written)
		}
		return ExitOK

	case "crop":
		res, rerr := engine.Crop(ctx, ref, videoops.CropOptions{X: *x, Y: *y, W: *w, H: *h, RenderOptions: renderOpts})
		if rerr != nil {
			return fail(rerr)
		}
		written := ""
		if strings.TrimSpace(*outPath) != "" {
			if werr := writeVideoOut(res.Path, *outPath); werr != nil {
				return fail(werr)
			}
			written = *outPath
		}
		if *asJSON {
			return emitResultJSON(res, written)
		}
		fmt.Fprintf(e.out, "%s  %s  %dx%d  %.2fs  %d bytes\npath: %s\n", resultLabel(res.Asset.ID), res.Mime, res.Width, res.Height, res.Duration, res.Bytes, res.Path)
		if written != "" {
			fmt.Fprintf(e.out, "out: %s\n", written)
		}
		if res.Asset.ID == "" {
			printVideoScratchHint(e, written)
		}
		return ExitOK

	case "split":
		cuts, perr := parseFloatList(atTimes)
		if perr != nil {
			return fail(perr)
		}
		res, rerr := engine.Split(ctx, ref, videoops.SplitOptions{At: cuts, RenderOptions: renderOpts})
		if rerr != nil {
			return fail(rerr)
		}
		outDir := strings.TrimSpace(*outPath)
		written := make([]string, 0, len(res.Segments))
		if outDir != "" {
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return fail(err)
			}
			for _, seg := range res.Segments {
				name := fmt.Sprintf("segment-%02d.%s", seg.Index, seg.Container)
				if seg.Container == "" {
					name = fmt.Sprintf("segment-%02d.mp4", seg.Index)
				}
				dest := filepath.Join(outDir, name)
				if err := writeVideoOut(seg.Path, dest); err != nil {
					return fail(err)
				}
				written = append(written, dest)
			}
		}
		if *asJSON {
			raw, _ := json.Marshal(res)
			fields := map[string]any{}
			_ = json.Unmarshal(raw, &fields)
			if outDir != "" {
				fields["out"] = outDir
				fields["outFiles"] = written
			}
			savedSeg := false
			if len(res.Segments) > 0 && res.Segments[0].Asset.ID != "" {
				savedSeg = true
			}
			fields["saved"] = savedSeg
			fields["scratch"] = !savedSeg && outDir == ""
			return emitJSON(fields)
		}
		for _, seg := range res.Segments {
			fmt.Fprintf(e.out, "%d  %.2fs-%.2fs  %s  %s  %d bytes  %s\n", seg.Index, seg.From, seg.To, resultLabel(seg.Asset.ID), seg.Mime, seg.Bytes, seg.Path)
		}
		if len(res.Segments) > 0 && res.Segments[0].Asset.ID == "" {
			printVideoScratchHint(e, outDir)
		}
		if outDir != "" {
			fmt.Fprintf(e.out, "out: %s\n", outDir)
		}
		return ExitOK

	case "mute":
		muteOpts := recording.MuteOptions{Container: *container, Timeout: *timeout, Save: *save}
		res, handled, merr := renderhost.TryRecordingMute(ctx, ref, muteOpts)
		if !handled {
			host, herr := ensureHost()
			if herr != nil {
				return fail(herr)
			}
			res, merr = recording.Mute(ctx, host, ref, muteOpts)
		}
		if merr != nil {
			return fail(merr)
		}
		written := ""
		if strings.TrimSpace(*outPath) != "" {
			if werr := writeVideoOut(res.Path, *outPath); werr != nil {
				return fail(werr)
			}
			written = *outPath
		}
		if *asJSON {
			raw, _ := json.Marshal(res)
			fields := map[string]any{}
			_ = json.Unmarshal(raw, &fields)
			return emitResultJSON(fields, written)
		}
		fmt.Fprintf(e.out, "%s  %s  %d bytes\npath: %s\n", resultLabel(res.Asset.ID), res.Mime, res.Bytes, res.Path)
		if written != "" {
			fmt.Fprintf(e.out, "out: %s\n", written)
		}
		if res.Asset.ID == "" {
			printVideoScratchHint(e, written)
		}
		return ExitOK

	case "extract_audio":
		audioOpts := recording.AudioOptions{From: *from, To: *to, Save: *save}
		res, handled, aerr := renderhost.TryRecordingAudio(ctx, ref, audioOpts)
		if !handled {
			host, herr := ensureHost()
			if herr != nil {
				return fail(herr)
			}
			res, aerr = recording.AudioWithOptions(ctx, host, ref, audioOpts)
		}
		if aerr != nil {
			return fail(aerr)
		}
		written := ""
		if strings.TrimSpace(*outPath) != "" {
			if werr := writeVideoOut(res.Path, *outPath); werr != nil {
				return fail(werr)
			}
			written = *outPath
		}
		if *asJSON {
			return emitResultJSON(res, written)
		}
		fmt.Fprintf(e.out, "%s  %s  %d bytes\npath: %s\n", resultLabel(res.Asset.ID), res.Mime, res.Bytes, res.Path)
		if written != "" {
			fmt.Fprintf(e.out, "out: %s\n", written)
		}
		if res.Asset.ID == "" {
			printVideoScratchHint(e, written)
		}
		return ExitOK

	default:
		fmt.Fprintf(e.err, "unknown video action %q\n%s\n", action, videoUsage)
		return ExitUsage
	}
}
