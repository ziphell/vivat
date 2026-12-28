package cli

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/exportjob"
	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/renderhost"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// projectExport renders one or more timelines named by id/name (or --all) in
// a vivat project. It shares the same export flags and background job queue as
// `vivat timeline export`; when several timelines or presets are selected
// --out is a directory and files are named <timeline-id>[-<preset>].<ext>.
func projectExport(e *env, args []string) int {
	pos, vals, bools, err := parseProjectFlags(args,
		map[string]bool{
			"container": true, "quality": true, "video-bitrate": true, "preset": true,
			"width": true, "height": true, "fps": true, "bitrate": true, "loudness": true,
			"from": true, "to": true, "out": true, "timeout": true,
		},
		map[string]bool{
			"json": true, "all": true, "audio-only": true, "allow-font-fallback": true,
			"background": true, "save": true, "transparent": true,
		})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if bools["help"] {
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	}
	asJSON := bools["json"]
	failUsage := func(msg string) int {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-project-export@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitUsage
	}
	fail := func(msg string) int {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-project-export@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, "export failed:", msg)
		}
		return ExitError
	}

	if len(pos) == 0 {
		return failUsage("usage: vivat project export <project> <timeline...> [--all] [--container mp4|webm|mp3|gif|webp] [--preset ...] [--transparent] [--out PATH] [--background] [--json]")
	}
	root := strings.TrimSpace(pos[0])
	if _, perr := project.ResolveStoredProject(root); perr != nil {
		return failUsage(perr.Error())
	}
	names := pos[1:]
	if bools["all"] && len(names) > 0 {
		return failUsage("pass timeline names or --all, not both")
	}
	if !bools["all"] && len(names) == 0 {
		return failUsage("usage: vivat project export <project> <timeline...> [--all] [--container mp4|webm|mp3|gif|webp] [--preset ...] [--transparent] [--out PATH] [--background] [--json]")
	}
	refs, warnings, nerr := project.ResolveNamedTimelines(root, names, bools["all"])
	if nerr != nil {
		return failUsage(nerr.Error())
	}
	if len(refs) == 0 {
		return failUsage("no timelines selected")
	}

	presetIDs := make([]string, 0, 2)
	for _, raw := range strings.Split(vals["preset"], ",") {
		if id := strings.ToLower(strings.TrimSpace(raw)); id != "" {
			presetIDs = append(presetIDs, id)
		}
	}
	if len(presetIDs) == 0 {
		presetIDs = []string{"project"}
	}
	presets := make([]timeline.ExportPreset, 0, len(presetIDs))
	for _, id := range presetIDs {
		preset, ok := timeline.FindExportPreset(id)
		if !ok {
			ids := make([]string, 0)
			for _, p := range timeline.ExportPresets() {
				ids = append(ids, p.ID)
			}
			return failUsage(fmt.Sprintf("unknown --preset %s. Choose one of: %s.", id, strings.Join(ids, ", ")))
		}
		presets = append(presets, preset)
	}

	// Parse the export settings once, validating them before any render starts.
	type exportOverrides struct {
		width, height     int
		fps               float64
		bitrate           float64
		videoBitrate      int
		quality           string
		loudness          float64
		hasWidth          bool
		hasHeight         bool
		hasFPS            bool
		hasBitrate        bool
		hasVideoBitrate   bool
		hasQuality        bool
		hasLoudness       bool
		from, to          float64
		hasFrom, hasTo    bool
		audioOnly         bool
		transparent       bool
		allowFontFallback bool
		background        bool
		save              bool
		timeout           time.Duration
		out               string
	}
	var ov exportOverrides
	ov.out = strings.TrimSpace(vals["out"])
	ov.audioOnly = bools["audio-only"]
	ov.transparent = bools["transparent"]
	ov.allowFontFallback = bools["allow-font-fallback"]
	ov.background = bools["background"]
	ov.save = bools["save"]
	ov.timeout = 30 * time.Minute
	if raw, ok := vals["timeout"]; ok {
		d, derr := time.ParseDuration(strings.TrimSpace(raw))
		if derr != nil || d <= 0 {
			return failUsage("--timeout must be a positive duration such as 30m")
		}
		ov.timeout = d
	}
	if raw, ok := vals["width"]; ok {
		v, perr := strconv.Atoi(strings.TrimSpace(raw))
		if perr != nil {
			return failUsage("--width must be an integer")
		}
		if v < 2 {
			return failUsage("--width must be at least 2 pixels")
		}
		ov.width, ov.hasWidth = v, true
	}
	if raw, ok := vals["height"]; ok {
		v, perr := strconv.Atoi(strings.TrimSpace(raw))
		if perr != nil {
			return failUsage("--height must be an integer")
		}
		if v < 2 {
			return failUsage("--height must be at least 2 pixels")
		}
		ov.height, ov.hasHeight = v, true
	}
	if raw, ok := vals["fps"]; ok {
		v, perr := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if perr != nil || v < 1 || v > 240 {
			return failUsage("--fps must be between 1 and 240")
		}
		ov.fps, ov.hasFPS = v, true
	}
	if raw, ok := vals["bitrate"]; ok {
		v, perr := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if perr != nil || v <= 0 {
			return failUsage("--bitrate is in kbps and must be positive")
		}
		ov.bitrate, ov.hasBitrate = v, true
	}
	if raw, ok := vals["video-bitrate"]; ok {
		v, perr := strconv.Atoi(strings.TrimSpace(raw))
		if perr != nil || v <= 0 {
			return failUsage("--video-bitrate must be a positive integer")
		}
		ov.videoBitrate, ov.hasVideoBitrate = v, true
	}
	if raw, ok := vals["quality"]; ok {
		q := strings.ToLower(strings.TrimSpace(raw))
		if q != "low" && q != "medium" && q != "high" && q != "very-high" {
			return failUsage("--quality must be low, medium, high or very-high")
		}
		ov.quality, ov.hasQuality = q, true
	}
	if raw, ok := vals["loudness"]; ok {
		v, perr := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if perr != nil || math.IsNaN(v) || v < -40 || v > -5 {
			return failUsage("--loudness is an integrated loudness target in LUFS, between -40 and -5 (e.g. -14)")
		}
		ov.loudness, ov.hasLoudness = v, true
	}
	if raw, ok := vals["from"]; ok {
		v, perr := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if perr != nil || v < 0 {
			return failUsage("--from must be a non-negative number of seconds")
		}
		ov.from, ov.hasFrom = v, true
	}
	if raw, ok := vals["to"]; ok {
		v, perr := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if perr != nil || v <= 0 {
			return failUsage("--to must be a positive number of seconds")
		}
		ov.to, ov.hasTo = v, true
	}
	if ov.hasFrom && ov.hasTo && ov.to <= ov.from {
		return failUsage("an export range needs 0 <= --from < --to (seconds)")
	}

	singleResult := len(refs) == 1 && len(presets) == 1
	outIsDir := !singleResult
	if outIsDir && ov.out == "" {
		outIsDir = false
	}
	if singleResult && ov.out != "" {
		if st, statErr := os.Stat(ov.out); statErr == nil && st.IsDir() {
			outIsDir = true
		} else if strings.HasSuffix(ov.out, "/") || strings.HasSuffix(ov.out, string(os.PathSeparator)) {
			outIsDir = true
		}
	}
	container := strings.ToLower(strings.TrimSpace(vals["container"]))
	if container == "" {
		ext := strings.ToLower(filepath.Ext(ov.out))
		if singleResult && !outIsDir && (ext == ".webm" || ext == ".mp3" || ext == ".gif" || ext == ".webp") {
			container = strings.TrimPrefix(ext, ".")
		} else {
			container = "mp4"
		}
	}
	if container != "mp4" && container != "webm" && container != "mp3" && container != "gif" && container != "webp" {
		return failUsage("--container must be mp4, webm, mp3, gif or webp")
	}
	audioOnlyEffective := ov.audioOnly || container == "mp3"
	if (container == "gif" || container == "webp") && audioOnlyEffective {
		return failUsage("--container " + container + " renders a picture; drop --audio-only")
	}
	if ov.transparent && container != "webm" {
		if container == "gif" || container == "webp" {
			return failUsage("--container " + container + " is already transparent — drop --transparent")
		}
		return failUsage("--transparent keeps alpha — export with --container webm (VP9/VP8 alpha); MP4 has no alpha channel")
	}
	if audioOnlyEffective && container == "webm" {
		container = "mp4"
	}
	if audioOnlyEffective && len(presets) > 1 {
		return failUsage("an audio-only render is one file — pass one --preset")
	}
	if outIsDir && ov.out != "" {
		if st, statErr := os.Stat(ov.out); statErr == nil && !st.IsDir() {
			return failUsage("--out must be a directory when exporting several timelines or presets")
		}
		if mkErr := os.MkdirAll(ov.out, 0o755); mkErr != nil {
			return fail(mkErr.Error())
		}
	}
	multiPreset := len(presets) > 1
	outPathFor := func(ref project.TimelineRef, presetID string) string {
		if ov.out == "" {
			return ""
		}
		if !outIsDir {
			return ov.out
		}
		name := ref.Entry.ID
		if multiPreset {
			name += "-" + presetID
		}
		return filepath.Join(ov.out, name+"."+container)
	}

	// Resolve the per-timeline range (the end defaults to each timeline's
	// duration, so named timelines of different lengths each export fully).
	ranges := make(map[string]*timeline.ExportRange, len(refs))
	if ov.hasFrom || ov.hasTo {
		for _, ref := range refs {
			to := ov.to
			if !ov.hasTo {
				doc, _, lerr := timeline.Load(ref.SourcePath)
				if lerr != nil {
					return fail(lerr.Error())
				}
				to = doc.Duration()
			}
			if !(ov.from < to) {
				return failUsage(fmt.Sprintf("timeline %s: export range needs 0 <= --from < end (%.3fs)", ref.Entry.ID, to))
			}
			ranges[ref.Entry.ID] = &timeline.ExportRange{From: ov.from, To: to}
		}
	}

	if ov.background {
		common := make([]string, 0, 12)
		if ov.hasWidth {
			common = append(common, "--width", strconv.Itoa(ov.width))
		}
		if ov.hasHeight {
			common = append(common, "--height", strconv.Itoa(ov.height))
		}
		if ov.hasFPS {
			common = append(common, "--fps", strconv.FormatFloat(ov.fps, 'f', -1, 64))
		}
		if ov.hasBitrate {
			common = append(common, "--bitrate", strconv.FormatFloat(ov.bitrate, 'f', -1, 64))
		}
		if ov.hasVideoBitrate {
			common = append(common, "--video-bitrate", strconv.Itoa(ov.videoBitrate))
		}
		if ov.hasQuality {
			common = append(common, "--quality", ov.quality)
		}
		if ov.hasLoudness {
			common = append(common, "--loudness", strconv.FormatFloat(ov.loudness, 'f', -1, 64))
		}
		if audioOnlyEffective {
			common = append(common, "--audio-only")
		}
		if ov.transparent {
			common = append(common, "--transparent")
		}
		if ov.timeout > 0 {
			common = append(common, "--timeout", ov.timeout.String())
		}
		if ov.allowFontFallback {
			common = append(common, "--allow-font-fallback")
		}
		jobs := make([]map[string]any, 0, len(refs)*len(presets))
		for _, ref := range refs {
			for _, preset := range presets {
				outPath := outPathFor(ref, preset.ID)
				forwarded := append([]string(nil), common...)
				if r := ranges[ref.Entry.ID]; r != nil {
					forwarded = append(forwarded, "--from", strconv.FormatFloat(r.From, 'f', -1, 64), "--to", strconv.FormatFloat(r.To, 'f', -1, 64))
				}
				if outPath != "" {
					forwarded = append(forwarded, "--out", outPath)
					if ov.save {
						forwarded = append(forwarded, "--save")
					}
				}
				job, jerr := exportjob.Launch(ref.SourcePath, preset.ID, container, forwarded, outPath)
				if jerr != nil {
					return fail(jerr.Error())
				}
				job["timelineId"] = ref.Entry.ID
				job["timelineTitle"] = ref.Entry.Name
				job["timelinePath"] = ref.SourcePath
				jobs = append(jobs, job)
			}
		}
		fields := map[string]any{"ok": true, "project": refs[0].ProjectRoot, "count": len(jobs), "jobs": jobs}
		if len(warnings) > 0 {
			fields["warnings"] = warnings
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-project-export-jobs@1", fields)
			return ExitOK
		}
		for _, job := range jobs {
			fmt.Fprintf(e.out, "export started: %s/%s job %v (%v → %v, log %v)\n",
				job["timelineId"], job["preset"], job["id"], job["preset"], job["container"], job["log"])
		}
		fmt.Fprintln(e.out, "ask `vivat timeline export --status <job id>` for the result")
		return ExitOK
	}

	// The warm render daemon is tried per export; a local browser is only
	// started when the daemon is unavailable.
	var localHost *render.Host
	defer func() {
		if localHost != nil {
			localHost.Close()
		}
	}()
	localExport := func(opts timeline.ExportOptions) (*timeline.ExportResult, error) {
		if localHost == nil {
			h, herr := render.New()
			if herr != nil {
				return nil, herr
			}
			localHost = h
		}
		return timeline.Export(context.Background(), localHost, opts)
	}
	outputs := make([]map[string]any, 0, len(refs)*len(presets))
	failures := make([]map[string]any, 0)
	for _, ref := range refs {
		for _, preset := range presets {
			settings := preset.Settings
			if ov.hasWidth {
				settings.Width = ov.width
			}
			if ov.hasHeight {
				settings.Height = ov.height
			}
			if ov.hasFPS {
				settings.FPS = ov.fps
			}
			if ov.hasBitrate {
				settings.Bitrate = int(math.Round(ov.bitrate * 1000))
			}
			if ov.hasVideoBitrate {
				settings.Bitrate = ov.videoBitrate
			}
			if ov.hasQuality {
				settings.Quality = ov.quality
			}
			if ov.hasLoudness {
				settings.LoudnessTarget = ov.loudness
			}
			tmpPath, terr := timeline.NewExportTempPath(filepath.Join(config.Home(), "tmp"))
			if terr != nil {
				return fail(terr.Error())
			}
			exportOpts := timeline.ExportOptions{
				DocumentPath:      ref.SourcePath,
				Container:         container,
				Settings:          settings,
				Range:             ranges[ref.Entry.ID],
				AudioOnly:         audioOnlyEffective,
				Transparent:       ov.transparent,
				Timeout:           ov.timeout,
				AllowFontFallback: ov.allowFontFallback,
				OutFile:           tmpPath,
			}
			res, handled, xerr := renderhost.TryExport(context.Background(), exportOpts)
			if !handled {
				res, xerr = localExport(exportOpts)
			}
			if xerr != nil {
				_ = os.Remove(tmpPath)
				failures = append(failures, map[string]any{
					"timelineId": ref.Entry.ID, "timelineTitle": ref.Entry.Name, "preset": preset.ID,
					"error": xerr.Error(),
				})
				continue
			}
			if strings.TrimSpace(res.Path) == "" {
				res.Path = tmpPath
			}
			outPath := outPathFor(ref, preset.ID)
			// --out names a destination: write only those files unless --save also
			// asks for library assets (same rule as timeline export).
			fileOnly := outPath != "" && !ov.save
			var asset assets.Asset
			if fileOnly {
				if perr := timeline.PlaceExport(res, outPath); perr != nil {
					_ = os.Remove(tmpPath)
					return fail(perr.Error())
				}
				_ = os.Remove(tmpPath)
			} else {
				a, aerr := timeline.SaveExport(res, outPath, assets.Source{Kind: "render"})
				_ = os.Remove(tmpPath)
				if aerr != nil {
					return fail(aerr.Error())
				}
				asset = a
			}
			entry := map[string]any{
				"timelineId": ref.Entry.ID, "timelineTitle": ref.Entry.Name, "timelinePath": ref.SourcePath,
				"preset": preset.ID, "container": res.Container, "mime": res.Mime,
				"bytes": res.Bytes, "chunks": res.Chunks, "duration": res.Duration,
				"width": res.Width, "height": res.Height, "fps": res.FPS,
				"saved": asset.ID != "",
			}
			if asset.ID != "" {
				entry["asset"] = asset
			}
			if res.Bitrate > 0 {
				entry["bitrate"] = res.Bitrate
			}
			if res.Quality != "" {
				entry["quality"] = res.Quality
			}
			if res.Loudness != nil {
				entry["loudness"] = res.Loudness
			}
			if len(res.Warnings) > 0 {
				entry["warnings"] = res.Warnings
			}
			if outPath != "" {
				entry["out"] = outPath
			}
			if r := ranges[ref.Entry.ID]; r != nil {
				entry["range"] = r
			}
			outputs = append(outputs, entry)
		}
	}
	fields := map[string]any{"ok": len(failures) == 0, "project": refs[0].ProjectRoot, "count": len(outputs), "outputs": outputs}
	if len(failures) > 0 {
		fields["error"] = fmt.Sprintf("%d timeline export(s) failed", len(failures))
		fields["errors"] = failures
	}
	if len(warnings) > 0 {
		fields["warnings"] = warnings
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-project-export@1", fields)
		if len(failures) > 0 {
			return ExitError
		}
		return ExitOK
	}
	for _, o := range outputs {
		target := "file " + fmt.Sprint(o["out"])
		if a, ok := o["asset"].(assets.Asset); ok && a.ID != "" {
			target = "asset " + a.ID
		}
		fmt.Fprintf(e.out, "export %s/%s: %v %v (%v bytes, %v chunks, %vx%v @ %v fps) → %v\n",
			o["timelineId"], o["preset"], o["container"], o["mime"], o["bytes"], o["chunks"],
			o["width"], o["height"], trimFloatCLI(o["fps"].(float64)), target)
		if out, _ := o["out"].(string); out != "" && !strings.HasPrefix(target, "file ") {
			fmt.Fprintf(e.out, "  out: %s\n", out)
		}
	}
	for _, f := range failures {
		fmt.Fprintf(e.err, "export failed %v/%v: %v\n", f["timelineId"], f["preset"], f["error"])
	}
	if len(failures) > 0 {
		return ExitError
	}
	return ExitOK
}
