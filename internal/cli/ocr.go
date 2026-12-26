package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/ocr"
	"github.com/vivat-ai/vivat/internal/renderhost"
	"github.com/vivat-ai/vivat/internal/subtitles"
)

func init() {
	// Route local OCR runs through the warm render daemon when available.
	ocr.DaemonRunner = func(ctx context.Context, ref string, opts ocr.Options) (*ocr.Result, bool, error) {
		return renderhost.TryOCR(ctx, ref, opts)
	}
}

const ocrUsage = `usage:
  vivat ocr <video|image|asset> [flags]          Recognize hard subtitles / visible text with the local PP-OCRv6 model
  vivat ocr install [pp-ocrv6-small] [--json]    Download the OCR model (PP-OCRv6 small, 50 languages incl. Japanese) + onnxruntime-web WebGPU runtime into $VIVAT_HOME/models/ocr
  vivat ocr status [--json]                       Show installed local OCR models and runtime
  vivat ocr remove [pp-ocrv6-small] [--json]     Remove the installed OCR model
  vivat ocr help

run flags:
  --model pp-ocrv6-small                 OCR model (default and only tier, ~30 MiB, 50 languages incl. Japanese)
  --mode subtitle|detailed               subtitle crops the bottom band (default); detailed reads the full frame
  --fps 2                                frames per second sampled for videos (0.1-10)
  --from S --to S                        optional time window
  --max-frames N                         sampling ceiling (default 1200; lower --fps or narrow the window)
  --min-score 0.5                        drop OCR lines below this confidence
  --min-duration 0.4                     drop cues shorter than this many seconds (transition noise)
  --max-edge 960                         cap extracted frame longest edge
  --out FILE                             write the subtitle file to FILE only (never auto-added to the library)
  --format srt|json|text                 output file format (default srt; --json prints structured JSON to stdout)
  --save                                 store the SRT as a library asset (Source.kind=ocr, Parent=source asset)
  --timeout 10m                          run timeout

By default the subtitle file is a draft under $VIVAT_HOME/tmp and is NOT added to the asset library.
OCR does NOT build the embedding index automatically: run 'vivat embed index' afterwards to make OCR
cues searchable (engine=ocr records coexist with ASR engine=asr transcripts for the same video).`

func cmdOCR(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, ocrUsage)
		return ExitUsage
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "install", "add":
		return ocrInstall(e, args[1:])
	case "status", "models", "list", "ls":
		return ocrStatus(e, args[1:])
	case "remove", "rm":
		return ocrRemove(e, args[1:])
	case "run":
		return ocrRunCmd(e, args[1:])
	case "help", "-h", "--help":
		fmt.Fprintln(e.out, ocrUsage)
		return ExitOK
	default:
		return ocrRunCmd(e, args)
	}
}

func ocrInstall(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) > 1 {
		fmt.Fprintln(e.err, ocrUsage)
		return ExitUsage
	}
	modelID := ocr.DefaultModel
	if len(rest) == 1 {
		modelID = strings.TrimSpace(rest[0])
	}
	home := config.Home()
	lastLine := ""
	progress := func(label string, done, total int64) {
		if asJSON {
			return
		}
		line := fmt.Sprintf("downloading %s", label)
		if total > 0 {
			line = fmt.Sprintf("downloading %s  %d/%d MiB (%d%%)", label, done>>20, total>>20, done*100/total)
		}
		if line != lastLine {
			fmt.Fprintf(e.out, "\r%s", line)
			lastLine = line
		}
	}
	spec, ierr := ocr.InstallModel(context.Background(), home, modelID, progress)
	if !asJSON && lastLine != "" {
		fmt.Fprintln(e.out)
	}
	if ierr != nil {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-ocr-install@1", map[string]any{"ok": false, "error": ierr.Error()})
		} else {
			fmt.Fprintln(e.err, ierr)
		}
		return ExitError
	}
	dir := ocr.ModelDir(home, spec.ID)
	if asJSON {
		files := make([]map[string]any, 0, len(spec.Files))
		for _, f := range spec.Files {
			files = append(files, map[string]any{"name": f.Name, "bytes": f.Bytes, "sha256": f.SHA256})
		}
		_ = writeJSON(e.out, "vivat.cli-ocr-install@1", map[string]any{
			"ok": true, "model": spec.ID, "path": dir, "bytes": spec.TotalBytes, "files": files,
			"license": spec.License, "runtimeDir": ocr.RuntimeDir(home), "runtimeVersion": ocr.RuntimeVersion,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "installed local OCR model %s (%d MiB, %s) at %s\n", spec.ID, spec.TotalBytes>>20, spec.License, dir)
	fmt.Fprintf(e.out, "runtime: onnxruntime-web %s WebGPU at %s\n", ocr.RuntimeVersion, ocr.RuntimeDir(home))
	fmt.Fprintln(e.out, "OCR never indexes automatically: run `vivat ocr <video>` when you need subtitles; run `vivat embed index` to make cues searchable")
	return ExitOK
}

func ocrStatus(e *env, args []string) int {
	_, asJSON := splitJSON(args)
	home := config.Home()
	models := ocr.Status(home)
	runtimeOK := ocr.RuntimeInstalled(home)
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-ocr-status@1", map[string]any{
			"models": models, "dir": ocr.Dir(home), "runtimeInstalled": runtimeOK, "runtimeDir": ocr.RuntimeDir(home),
			"default": ocr.DefaultModel, "available": ocr.ModelInstalled(home, ocr.DefaultModel) && runtimeOK,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "local OCR models (%s)  runtime=%v\n", ocr.Dir(home), runtimeOK)
	for _, m := range models {
		state := "not installed"
		if m.Installed {
			state = "installed"
		} else if len(ocr.MissingFiles(home, m.ID)) < len(m.Files) {
			state = "incomplete"
		}
		fmt.Fprintf(e.out, "  %-18s %-13s %6d MiB  license=%s\n", m.ID, state, m.Size>>20, m.License)
		fmt.Fprintf(e.out, "                     %s\n", m.Description)
		if !m.Installed {
			fmt.Fprintf(e.out, "                     missing: %s — run `vivat ocr install`\n", strings.Join(ocr.MissingFiles(home, m.ID), ", "))
		}
	}
	return ExitOK
}

func ocrRemove(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) > 1 {
		fmt.Fprintln(e.err, "usage: vivat ocr remove [pp-ocrv6-small] [--json]")
		return ExitUsage
	}
	modelID := ocr.DefaultModel
	if len(rest) == 1 {
		modelID = strings.TrimSpace(rest[0])
	}
	if err := ocr.RemoveModel(config.Home(), modelID); err != nil {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-ocr-remove@1", map[string]any{"ok": false, "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-ocr-remove@1", map[string]any{"ok": true, "removed": modelID})
		return ExitOK
	}
	fmt.Fprintf(e.out, "removed local OCR model %s\n", modelID)
	return ExitOK
}

func ocrRunCmd(e *env, args []string) int {
	fs := newFlagSet("ocr")
	model := fs.String("model", ocr.DefaultModel, "OCR model: pp-ocrv6-small")
	mode := fs.String("mode", "subtitle", "subtitle | detailed")
	fps := fs.Float64("fps", 0, "video sampling fps (default 2)")
	maxFrames := fs.Int("max-frames", 0, "frame sampling ceiling (default 1200)")
	minScore := fs.Float64("min-score", 0, "drop OCR lines below this confidence (default 0.5)")
	minDuration := fs.Float64("min-duration", 0, "drop cues shorter than this many seconds (default 0.4)")
	maxEdge := fs.Int("max-edge", 0, "cap extracted frame longest edge (default 960)")
	from := fs.Float64("from", 0, "window start in seconds")
	to := fs.Float64("to", 0, "window end in seconds (0 = end)")
	out := fs.String("out", "", "write subtitle file to this path only")
	format := fs.String("format", "srt", "output format: srt | json | text")
	save := fs.Bool("save", false, "store the SRT as a library asset")
	timeout := fs.Duration("timeout", 0, "run timeout (default 10m)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil || len(rest) != 1 {
		fmt.Fprintln(e.err, ocrUsage)
		return ExitUsage
	}
	req := ocr.Request{
		Ref: rest[0], Model: *model, Mode: *mode, FPS: *fps, MaxFrames: *maxFrames,
		MinScore: *minScore, MinDuration: *minDuration, MaxEdge: *maxEdge, From: *from, To: *to,
		OutPath: *out, Format: *format, Save: *save, Timeout: *timeout,
	}
	res, rerr := ocr.Run(context.Background(), req)
	if rerr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-ocr@1", map[string]any{"ok": false, "error": rerr.Error()})
		} else {
			fmt.Fprintln(e.err, rerr)
		}
		return ExitError
	}
	if *asJSON {
		fields := map[string]any{
			"ok": true, "jobId": res.JobID, "engine": res.Engine, "model": res.Model, "mode": res.Mode,
			"source": res.Source, "sourceAssetId": res.SourceAssetID, "sourceName": res.SourceName,
			"cues": res.Cues, "text": res.Text, "srt": res.SRT, "duration": res.Duration, "frames": res.Frames,
			"timings": res.Timings, "queuedMs": res.QueuedMs, "format": res.Format,
			"subtitlePath": res.SubtitlePath, "scratch": res.Scratch, "saved": res.Saved,
			"subtitleAssetId": res.SubtitleAssetID, "indexNote": res.IndexNote,
		}
		_ = writeJSON(e.out, "vivat.cli-ocr@1", fields)
		return ExitOK
	}
	fmt.Fprintf(e.out, "OCR %s (%s): %d frame(s), %d cue(s)", res.Model, res.Mode, res.Frames, len(res.Cues))
	if res.Duration > 0 {
		fmt.Fprintf(e.out, ", %.1fs", res.Duration)
	}
	fmt.Fprintln(e.out)
	for _, c := range res.Cues {
		fmt.Fprintf(e.out, "%s --> %s  %s\n", subtitles.FormatTimestamp(c.StartMs), subtitles.FormatTimestamp(c.EndMs), subtitles.SingleLine(c.Text))
	}
	fmt.Fprintf(e.out, "job: %s\n", res.JobID)
	if res.Saved {
		fmt.Fprintf(e.out, "subtitle asset: %s\n", res.SubtitleAssetID)
	} else {
		fmt.Fprintln(e.out, "subtitle asset: not saved (use --save to add the SRT to the asset library)")
	}
	if res.SubtitlePath != "" {
		tag := "file"
		if res.Scratch {
			tag = "scratch"
		}
		fmt.Fprintf(e.out, "subtitle file (%s): %s\n", tag, res.SubtitlePath)
	}
	if res.IndexNote != "" && res.SourceAssetID != "" {
		fmt.Fprintf(e.out, "note: %s\n", res.IndexNote)
	}
	return ExitOK
}
