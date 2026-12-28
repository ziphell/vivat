package mcp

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
	"github.com/vivat-ai/vivat/internal/timeline"
)

// argStringList reads a JSON array of strings (or a single string) from args.
func argStringList(args map[string]any, key string) []string {
	out := make([]string, 0)
	switch v := args[key].(type) {
	case string:
		if s := strings.TrimSpace(v); s != "" {
			out = append(out, s)
		}
	case []string:
		for _, item := range v {
			if s := strings.TrimSpace(item); s != "" {
				out = append(out, s)
			}
		}
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	}
	return out
}

// handleProjectExport renders one or more named timelines in a vivat project,
// returning the resulting assets (or background export jobs).
func handleProjectExport(ctx context.Context, root string, args map[string]any) (string, bool) {
	fail := func(msg string) (string, bool) {
		return jsonPayload("vivat.mcp-project@1", map[string]any{"ok": false, "error": msg}), true
	}
	names := argStringList(args, "timelines")
	if single := strings.TrimSpace(argString(args, "timeline")); single != "" {
		names = append(names, single)
	}
	all := argBool(args, "all")
	if all && len(names) > 0 {
		return fail("pass timelines or all=true, not both")
	}
	if len(names) == 0 && !all {
		return fail("export needs timelines (one or more timeline ids or exact names) or all=true")
	}
	refs, warnings, rerr := project.ResolveNamedTimelines(root, names, all)
	if rerr != nil {
		return fail(rerr.Error())
	}
	if len(refs) == 0 {
		return fail("no timelines selected")
	}
	if !timelineBrowserAvailable() {
		return fail("project export needs the system Chromium for rendering (none found — see `vivat browser status`)")
	}

	presetIDs := make([]string, 0, 1)
	for _, raw := range strings.Split(argString(args, "preset"), ",") {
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
			return fail(fmt.Sprintf("unknown preset %q (choose: %s)", id, strings.Join(ids, ", ")))
		}
		presets = append(presets, preset)
	}
	container := strings.ToLower(strings.TrimSpace(argString(args, "container")))
	if container == "" {
		container = "mp4"
	}
	if container != "mp4" && container != "webm" && container != "mp3" && container != "gif" && container != "webp" {
		return fail("container must be mp4, webm, mp3, gif or webp")
	}
	if q := strings.ToLower(strings.TrimSpace(argString(args, "quality"))); q != "" && q != "low" && q != "medium" && q != "high" && q != "very-high" {
		return fail("quality must be low, medium, high or very-high")
	}
	audioOnly := argBool(args, "audio_only") || container == "mp3"
	if (container == "gif" || container == "webp") && audioOnly {
		return fail("container " + container + " renders a picture; drop audio_only")
	}
	transparent := argBool(args, "transparent")
	if transparent && container != "webm" {
		if container == "gif" || container == "webp" {
			return fail("container " + container + " is already transparent; drop transparent")
		}
		return fail("transparent keeps alpha — use container webm (VP9/VP8 alpha); MP4 has no alpha channel")
	}
	if audioOnly && container == "webm" {
		container = "mp4"
	}
	if audioOnly && len(presets) > 1 {
		return fail("an audio-only render is one file — pass one preset")
	}
	allowFontFallback := argBool(args, "allow_font_fallback")
	background := argBool(args, "background")
	outDir := strings.TrimSpace(argString(args, "out"))
	save := argBool(args, "save")
	if outDir != "" {
		if st, err := os.Stat(outDir); err == nil && !st.IsDir() {
			return fail("out must be a directory for project export")
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fail(err.Error())
		}
	}
	multiPreset := len(presets) > 1
	outPathFor := func(ref project.TimelineRef, presetID string) string {
		if outDir == "" {
			return ""
		}
		name := ref.Entry.ID
		if multiPreset {
			name += "-" + presetID
		}
		return filepath.Join(outDir, name+"."+container)
	}

	var ranges map[string]*timeline.ExportRange
	_, hasFrom := args["from"]
	_, hasTo := args["to"]
	if hasFrom || hasTo {
		from := argFloat(args, "from", 0)
		if from < 0 {
			return fail("from must be a non-negative number of seconds")
		}
		to := argFloat(args, "to", 0)
		if hasTo && to <= 0 {
			return fail("to must be a positive number of seconds")
		}
		if hasTo && to <= from {
			return fail("export range needs 0 <= from < to (seconds)")
		}
		ranges = map[string]*timeline.ExportRange{}
		for _, ref := range refs {
			end := to
			if !hasTo {
				doc, _, lerr := timeline.Load(ref.SourcePath)
				if lerr != nil {
					return fail(lerr.Error())
				}
				end = doc.Duration()
			}
			if !(from < end) {
				return fail(fmt.Sprintf("timeline %s: export range needs 0 <= from < end (%.3fs)", ref.Entry.ID, end))
			}
			ranges[ref.Entry.ID] = &timeline.ExportRange{From: from, To: end}
		}
	}

	width := argInt(args, "width")
	height := argInt(args, "height")
	fps := argFloat(args, "fps", 0)
	bitrate := argFloat(args, "bitrate", 0)
	videoBitrate := argInt(args, "video_bitrate")
	quality := strings.ToLower(strings.TrimSpace(argString(args, "quality")))
	loudness := argFloat(args, "loudness", 0)
	_, hasWidth := args["width"]
	_, hasHeight := args["height"]
	_, hasFPS := args["fps"]
	_, hasBitrate := args["bitrate"]
	if hasWidth && width < 2 {
		return fail("width must be at least 2 pixels")
	}
	if hasHeight && height < 2 {
		return fail("height must be at least 2 pixels")
	}
	if hasFPS && (fps < 1 || fps > 240) {
		return fail("fps must be between 1 and 240")
	}
	if hasBitrate && bitrate <= 0 {
		return fail("bitrate is in kbps and must be positive")
	}

	if background {
		common := []string{}
		if hasWidth {
			common = append(common, "--width", strconv.Itoa(width))
		}
		if hasHeight {
			common = append(common, "--height", strconv.Itoa(height))
		}
		if hasFPS {
			common = append(common, "--fps", strconv.FormatFloat(fps, 'f', -1, 64))
		}
		if hasBitrate {
			common = append(common, "--bitrate", strconv.FormatFloat(bitrate, 'f', -1, 64))
		}
		if videoBitrate > 0 {
			common = append(common, "--video-bitrate", strconv.Itoa(videoBitrate))
		}
		if quality != "" {
			common = append(common, "--quality", quality)
		}
		if loudness != 0 {
			common = append(common, "--loudness", strconv.FormatFloat(loudness, 'f', -1, 64))
		}
		if audioOnly {
			common = append(common, "--audio-only")
		}
		if transparent {
			common = append(common, "--transparent")
		}
		if allowFontFallback {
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
					if save {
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
		fields := map[string]any{"ok": true, "mode": "background", "project": refs[0].ProjectRoot, "count": len(jobs), "jobs": jobs}
		if len(warnings) > 0 {
			fields["warnings"] = warnings
		}
		return jsonPayload("vivat.mcp-project@1", fields), false
	}

	host, herr := render.Shared()
	if herr != nil {
		return fail(herr.Error())
	}
	defer host.Close()
	// Respect ctx cancellation while rendering each named timeline.
	outputs := make([]map[string]any, 0, len(refs)*len(presets))
	failures := make([]map[string]any, 0)
	for _, ref := range refs {
		if err := ctx.Err(); err != nil {
			return fail(err.Error())
		}
		for _, preset := range presets {
			settings := preset.Settings
			if hasWidth {
				settings.Width = width
			}
			if hasHeight {
				settings.Height = height
			}
			if hasFPS {
				settings.FPS = fps
			}
			if hasBitrate {
				settings.Bitrate = int(math.Round(bitrate * 1000))
			}
			if videoBitrate > 0 {
				settings.Bitrate = videoBitrate
			}
			if quality != "" {
				settings.Quality = quality
			}
			if loudness != 0 {
				settings.LoudnessTarget = loudness
			}
			tmpPath, terr := timeline.NewExportTempPath(filepath.Join(config.Home(), "tmp"))
			if terr != nil {
				return fail(terr.Error())
			}
			res, xerr := timeline.Export(ctx, host, timeline.ExportOptions{
				DocumentPath:      ref.SourcePath,
				Container:         container,
				Settings:          settings,
				Range:             ranges[ref.Entry.ID],
				AudioOnly:         audioOnly,
				Transparent:       transparent,
				Timeout:           30 * time.Minute,
				AllowFontFallback: allowFontFallback,
				OutFile:           tmpPath,
			})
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
			fileOnly := outPath != "" && !save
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
				entry["path"] = assetFilePath(asset.ID)
			} else {
				entry["path"] = outPath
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
			if outPath != "" {
				entry["out"] = outPath
			}
			if r := ranges[ref.Entry.ID]; r != nil {
				entry["range"] = r
			}
			outputs = append(outputs, entry)
		}
	}
	fields := map[string]any{"ok": len(failures) == 0, "mode": "foreground", "project": refs[0].ProjectRoot, "count": len(outputs), "outputs": outputs}
	if len(failures) > 0 {
		fields["error"] = fmt.Sprintf("%d timeline export(s) failed", len(failures))
		fields["errors"] = failures
	}
	if len(warnings) > 0 {
		fields["warnings"] = warnings
	}
	return jsonPayload("vivat.mcp-project@1", fields), len(failures) > 0
}
