package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/renderhost"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func cmdRecording(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat recording probe|frames|analyze|sheet|beats|loudness <media> [flags]   (legacy aliases: audio, mute — prefer `vivat video extract-audio|mute`)")
		return ExitUsage
	}
	action := strings.ToLower(strings.TrimSpace(args[0]))
	fs := newFlagSet("recording " + action)
	var times stringList
	fs.Var(&times, "time", "frame timestamp in seconds (repeatable; frames)")
	count := fs.Int("count", 0, "frames to sample when --every/--fps are not set (default 6)")
	every := fs.Float64("every", 0, "one frame every N seconds (frames/sheet)")
	fps := fs.Float64("fps", 0, "one frame every 1/fps seconds (frames 0.1-10; analyze 0.1-10, default 2 = 0.5s per sample; analyze window includes both endpoints, e.g. 0-4s at 2fps = 9 samples)")
	sampling := fs.String("sampling", "timeline", "frames sampling: timeline | changes | auto")
	threshold := fs.Float64("threshold", 0, "with sampling=changes: pixel change ratio in (0,1] (default 0.01); with analyze: minimum event score (default 0.3)")
	first := fs.Bool("first", false, "frames: the first frame only (with --last: both ends only)")
	last := fs.Bool("last", false, "frames: the last frame only (with --first: both ends only)")
	start := fs.Float64("from", 0, "window start in seconds (frames/sheet/audio)")
	end := fs.Float64("to", 0, "window end in seconds (frames/sheet/audio; 0 = to the end)")
	maxEdge := fs.Int("max-edge", 0, "cap the longest frame edge (frames/analyze)")
	maxSamples := fs.Int("max-samples", 0, "analyze: ceiling on analysed samples (default 600, 10..1000)")
	columns := fs.Int("columns", 4, "sheet columns (sheet)")
	tileWidth := fs.Int("tile-width", 320, "sheet tile width (sheet)")
	bucket := fs.Float64("bucket", 0.02, "beat analysis bucket seconds (beats)")
	sensitivity := fs.Float64("sensitivity", 0.5, "beat sensitivity 0-1 (beats)")
	outPath := fs.String("out", "", "frames/sheet: write files into this directory (scratch, not the asset library; default a new dir under $VIVAT_HOME/tmp); sheet also accepts an exact .png/.jpg/.jpeg/.webp file path; mute: also write the muted video to this path (it is stored as an asset either way)")
	saveFrames := fs.Bool("save", false, "frames/sheet/audio/mute: store the output in the asset library (default: scratch files only, not added to the library)")
	container := fs.String("container", "", "mute: output container mp4 | webm (default: keep the source container family)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args[1:])
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat recording probe|frames|analyze|sheet|beats|loudness <media> [flags]   (legacy aliases: audio, mute — prefer `vivat video extract-audio|mute`)")
		return ExitUsage
	}
	ref := rest[0]
	fail := func(err error) int {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-recording@1", map[string]any{"ok": false, "action": action, "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	ctx := context.Background()
	openHost := func() (*render.Host, error) { return render.New() }
	switch action {
	case "probe":
		p, perr := recording.ProbeMedia(ref)
		if perr != nil && p == nil {
			return fail(perr)
		}
		if *asJSON {
			raw, _ := json.Marshal(p)
			fields := map[string]any{}
			_ = json.Unmarshal(raw, &fields)
			fields["ok"] = perr == nil
			if perr != nil {
				fields["error"] = perr.Error()
			}
			_ = writeJSON(e.out, "vivat.cli-recording-probe@1", fields)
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
	case "frames":
		var parsedTimes []float64
		for _, raw := range times {
			for _, part := range strings.Split(raw, ",") {
				part = strings.TrimSpace(part)
				if part == "" {
					continue
				}
				v, herr := strconv.ParseFloat(part, 64)
				if herr != nil {
					return fail(fmt.Errorf("invalid --time %q", part))
				}
				parsedTimes = append(parsedTimes, v)
			}
		}
		outDir := ""
		if !*saveFrames {
			outDir = *outPath
			if outDir != "" {
				if abs, aerr := filepath.Abs(outDir); aerr == nil {
					outDir = abs
				}
			}
		}
		framesOpts := recording.FramesOptions{
			Times: parsedTimes, Count: *count, Every: *every, FPS: *fps,
			Sampling: *sampling, Threshold: *threshold, First: *first, Last: *last,
			Start: *start, End: *end, MaxEdge: *maxEdge,
			Save: *saveFrames, OutDir: outDir,
		}
		var frames []recording.Frame
		var ferr error
		handled := false
		if p, perr := recording.ProbeMedia(ref); perr == nil && p.MediaType != "image" {
			// The warm render daemon is tried first; a local browser is only
			// started when the daemon is unavailable.
			frames, handled, ferr = renderhost.TryRecordingFrames(ctx, ref, framesOpts)
			if !handled {
				h, herr := openHost()
				if herr != nil {
					return fail(herr)
				}
				defer h.Close()
				frames, ferr = recording.Frames(ctx, h, ref, framesOpts)
			}
		} else {
			frames, ferr = recording.Frames(ctx, nil, ref, framesOpts)
		}
		if ferr != nil {
			return fail(ferr)
		}
		if *asJSON {
			payload := map[string]any{"ok": true, "media": ref, "count": len(frames), "frames": frames, "saved": *saveFrames}
			if !*saveFrames {
				payload["scratch"] = true
				if len(frames) > 0 {
					payload["dir"] = filepath.Dir(frames[0].Path)
				}
			}
			_ = writeJSON(e.out, "vivat.cli-recording-frames@1", payload)
		} else {
			for _, fr := range frames {
				if fr.Asset.ID != "" {
					fmt.Fprintf(e.out, "%.2fs  %s  %dx%d  %s\n", fr.At, fr.Asset.ID, fr.Width, fr.Height, fr.Path)
				} else {
					fmt.Fprintf(e.out, "%.2fs  %dx%d  %s\n", fr.At, fr.Width, fr.Height, fr.Path)
				}
			}
			if !*saveFrames && len(frames) > 0 {
				fmt.Fprintf(e.out, "scratch: %s (not in the asset library; pass --save to store frames as assets, or `vivat asset add <file>`)\n", filepath.Dir(frames[0].Path))
			}
		}
		return ExitOK
	case "analyze":
		opts := recording.MotionOptions{
			FPS: *fps, Start: *start, End: *end, MaxEdge: *maxEdge, Threshold: *threshold, MaxSamples: *maxSamples,
		}
		analysis, handled, aerr := renderhost.TryRecordingAnalyze(ctx, ref, opts)
		if !handled {
			h, herr := openHost()
			if herr != nil {
				return fail(herr)
			}
			defer h.Close()
			analysis, aerr = recording.Analyze(ctx, h, ref, opts)
		}
		if aerr != nil {
			return fail(aerr)
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-recording-analyze@1", map[string]any{
				"ok": true, "action": "analyze", "media": ref, "analysis": analysis,
			})
		} else {
			fmt.Fprintf(e.out, "%.1fs · %d samples · %.1f fps — candidate windows to verify with frames (hints only, not verdicts)\n", float64(analysis.DurationMs)/1000, analysis.Samples, analysis.SampleFPS)
			for _, cut := range analysis.HintCuts {
				fmt.Fprintf(e.out, "cut?  peak=%.2fs  %-9s score=%.2f confidence=%.2f window=%.2f–%.2fs  followUp=%.2f–%.2fs @%gfps\n",
					float64(cut.PeakMs)/1000, cut.HeuristicType, cut.Score, cut.Confidence,
					float64(cut.WindowMs[0])/1000, float64(cut.WindowMs[1])/1000,
					float64(cut.SuggestedFollowUp.FromMs)/1000, float64(cut.SuggestedFollowUp.ToMs)/1000, cut.SuggestedFollowUp.FPS)
			}
			for _, peak := range analysis.Peaks {
				if recording.IsCutHint(peak) {
					continue
				}
				fmt.Fprintf(e.out, "motion peak=%.2fs  %-15s score=%.2f confidence=%.2f window=%.2f–%.2fs  followUp=%.2f–%.2fs @%gfps\n",
					float64(peak.PeakMs)/1000, peak.HeuristicType, peak.Score, peak.Confidence,
					float64(peak.WindowMs[0])/1000, float64(peak.WindowMs[1])/1000,
					float64(peak.SuggestedFollowUp.FromMs)/1000, float64(peak.SuggestedFollowUp.ToMs)/1000, peak.SuggestedFollowUp.FPS)
			}
			if len(analysis.HintCuts) == 0 && len(analysis.Peaks) == 0 {
				fmt.Fprintln(e.out, "no strong change candidates")
			}
			if len(analysis.HintCuts) == 0 && len(analysis.Peaks) == 0 {
				fmt.Fprintln(e.out, "no strong change candidates")
			}
			if analysis.Note != "" {
				fmt.Fprintln(e.out, "note:", analysis.Note)
			}
			if analysis.SamplingNote != "" {
				fmt.Fprintln(e.out, "sampling:", analysis.SamplingNote)
			}
		}
		return ExitOK
	case "sheet":
		sheetOutDir := ""
		if !*saveFrames {
			sheetOutDir = *outPath
			if sheetOutDir != "" {
				if abs, aerr := filepath.Abs(sheetOutDir); aerr == nil {
					sheetOutDir = abs
				}
			}
		}
		sheetOpts := recording.SheetOptions{
			Every: *every, Start: *start, End: *end, Columns: *columns, TileWidth: *tileWidth,
			Save: *saveFrames, OutDir: sheetOutDir,
		}
		var res *recording.SheetResult
		var serr error
		handled := false
		if p, perr := recording.ProbeMedia(ref); perr == nil && p.MediaType != "image" {
			res, handled, serr = renderhost.TryRecordingSheet(ctx, ref, sheetOpts)
			if !handled {
				h, herr := openHost()
				if herr != nil {
					return fail(herr)
				}
				defer h.Close()
				res, serr = recording.Sheet(ctx, h, ref, sheetOpts)
			}
		} else {
			res, serr = recording.Sheet(ctx, nil, ref, sheetOpts)
		}
		if serr != nil {
			return fail(serr)
		}
		if *asJSON {
			payload := map[string]any{
				"ok": true, "path": res.Path, "mime": res.Mime, "saved": *saveFrames,
				"width": res.Width, "height": res.Height, "columns": res.Columns, "times": res.Times,
			}
			if res.Asset.ID != "" {
				payload["asset"] = res.Asset
			} else {
				payload["scratch"] = true
			}
			_ = writeJSON(e.out, "vivat.cli-recording-sheet@1", payload)
		} else {
			if res.Asset.ID != "" {
				fmt.Fprintf(e.out, "%s  %dx%d  %s\n", res.Asset.ID, res.Width, res.Height, res.Path)
			} else {
				fmt.Fprintf(e.out, "%dx%d  %s\n", res.Width, res.Height, res.Path)
				fmt.Fprintln(e.out, "scratch sheet — not in the asset library (--save stores it; `vivat asset add <file>` promotes it)")
			}
			if len(res.Times) > 0 {
				parts := make([]string, 0, len(res.Times))
				for _, t := range res.Times {
					parts = append(parts, fmt.Sprintf("%.2fs", t))
				}
				fmt.Fprintf(e.out, "times: %s\n", strings.Join(parts, ", "))
			}
		}
		return ExitOK
	case "audio":
		audioOpts := recording.AudioOptions{From: *start, To: *end, Save: *saveFrames}
		res, handled, aerr := renderhost.TryRecordingAudio(ctx, ref, audioOpts)
		if !handled {
			h, herr := openHost()
			if herr != nil {
				return fail(herr)
			}
			defer h.Close()
			res, aerr = recording.AudioWithOptions(ctx, h, ref, audioOpts)
		}
		if aerr != nil {
			return fail(aerr)
		}
		if *asJSON {
			payload := map[string]any{
				"ok": true, "path": res.Path, "mime": res.Mime, "bytes": res.Bytes,
				"format": res.Format, "from": res.From, "to": res.To, "duration": res.Duration,
				"saved": res.Asset.ID != "", "scratch": res.Asset.ID == "",
			}
			if res.Asset.ID != "" {
				payload["asset"] = res.Asset
			}
			_ = writeJSON(e.out, "vivat.cli-recording-audio@1", payload)
		} else {
			label := res.Asset.ID
			if label == "" {
				label = "scratch"
			}
			fmt.Fprintf(e.out, "%s  %s  %d bytes\npath: %s\n", label, res.Mime, res.Bytes, res.Path)
			if res.Asset.ID == "" {
				fmt.Fprintln(e.out, "scratch file — not in the asset library (--save stores it)")
			}
		}
		return ExitOK
	case "mute":
		muteOpts := recording.MuteOptions{Container: *container, Save: *saveFrames}
		res, handled, merr := renderhost.TryRecordingMute(ctx, ref, muteOpts)
		if !handled {
			h, herr := openHost()
			if herr != nil {
				return fail(herr)
			}
			defer h.Close()
			res, merr = recording.Mute(ctx, h, ref, muteOpts)
		}
		if merr != nil {
			return fail(merr)
		}
		written := ""
		if strings.TrimSpace(*outPath) != "" {
			data, rerr := os.ReadFile(res.Path)
			if rerr != nil {
				return fail(rerr)
			}
			if werr := os.WriteFile(*outPath, data, 0o644); werr != nil {
				return fail(werr)
			}
			written = *outPath
		}
		if *asJSON {
			payload := map[string]any{
				"ok": true, "action": "mute", "media": ref, "path": res.Path,
				"mime": res.Mime, "container": res.Container, "bytes": res.Bytes,
				"width": res.Width, "height": res.Height, "duration": res.Duration,
				"saved": res.Asset.ID != "", "scratch": res.Asset.ID == "" && written == "",
			}
			if res.Asset.ID != "" {
				payload["asset"] = res.Asset
			}
			if written != "" {
				payload["out"] = written
			}
			_ = writeJSON(e.out, "vivat.cli-recording-mute@1", payload)
		} else {
			label := res.Asset.ID
			if label == "" {
				label = "scratch"
			}
			fmt.Fprintf(e.out, "%s  %s  %d bytes\npath: %s\n", label, res.Mime, res.Bytes, res.Path)
			if written != "" {
				fmt.Fprintf(e.out, "out: %s\n", written)
			}
			if res.Asset.ID == "" && written == "" {
				fmt.Fprintln(e.out, "scratch file — not in the asset library (--save stores it)")
			}
		}
		return ExitOK
	case "beats":
		res, handled, berr := renderhost.TryRecordingBeats(ctx, ref, *bucket, *sensitivity)
		if !handled {
			h, herr := openHost()
			if herr != nil {
				return fail(herr)
			}
			defer h.Close()
			res, berr = recording.Beats(ctx, h, ref, *bucket, *sensitivity)
		}
		if berr != nil {
			return fail(berr)
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-recording-beats@1", map[string]any{
				"ok": true, "media": ref, "duration": res.Duration, "analysis": res.Analysis,
				"bpm": res.Analysis.BPM, "confidence": res.Analysis.Confidence, "warning": res.Analysis.Warning,
			})
		} else {
			fmt.Fprintf(e.out, "bpm=%.1f confidence=%.2f duration=%.2fs beats=%d downbeats=%d\n",
				res.Analysis.BPM, res.Analysis.Confidence, res.Duration, len(res.Analysis.Beats), len(res.Analysis.Downbeats))
			if res.Analysis.Warning != "" {
				fmt.Fprintln(e.err, "warning:", res.Analysis.Warning)
			}
		}
		return ExitOK
	case "loudness":
		res, handled, lerr := renderhost.TryRecordingLoudness(ctx, ref, *start, *end)
		if !handled {
			h, herr := openHost()
			if herr != nil {
				return fail(herr)
			}
			defer h.Close()
			res, lerr = recording.Loudness(ctx, h, ref, timeline.LoudnessOptions{From: *start, To: *end})
		}
		if lerr != nil {
			return fail(lerr)
		}
		if *asJSON {
			payload := map[string]any{
				"ok": true, "action": "loudness", "media": ref, "duration": res.Duration, "loudness": res.Loudness,
			}
			if raw, jerr := json.Marshal(res.Loudness); jerr == nil {
				var flat map[string]any
				if json.Unmarshal(raw, &flat) == nil {
					for k, v := range flat {
						if _, exists := payload[k]; !exists {
							payload[k] = v
						}
					}
				}
			}
			_ = writeJSON(e.out, "vivat.cli-recording-loudness@1", payload)
		} else {
			fmt.Fprintln(e.out, describeLoudness(res.Loudness))
		}
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown recording action %q (probe|frames|analyze|sheet|beats|loudness; legacy aliases: audio, mute)\n", action)
		return ExitUsage
	}
}
