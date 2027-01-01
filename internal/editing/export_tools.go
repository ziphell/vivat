package editing

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/renderhost"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// toolExport renders the active (or selected) timeline to a media file through
// the same export pipeline as `vivat timeline export`, stores it in the asset
// library and optionally copies it to out. It is synchronous inside the editing
// loop; long renders are bounded by the per-call timeout.
func (s *loopState) toolExport(args map[string]any) toolOutcome {
	tpath, tid, tname, terr := s.resolveToolTimeline(args)
	if terr != nil {
		return errorOutcome("%s", terr.Error())
	}
	doc, _, err := timeline.Load(tpath)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	if err := doc.Validate(); err != nil {
		return errorOutcome("%s", err.Error())
	}
	total := doc.Duration()
	if total <= 0 {
		return errorOutcome("timeline %q has no duration to export", tname)
	}

	container := strings.ToLower(strings.TrimSpace(strArg(args, "container")))
	if container == "" {
		container = "mp4"
	}
	switch container {
	case "mp4", "webm", "mp3", "gif", "webp":
	default:
		return errorOutcome("unknown container %q (mp4|webm|mp3|gif|webp)", container)
	}
	presetID := strings.TrimSpace(strArg(args, "preset"))
	if presetID == "" {
		presetID = "project"
	}
	preset, ok := timeline.FindExportPreset(presetID)
	if !ok {
		return errorOutcome("unknown preset %q (project|vertical|vertical-lite|square|landscape|sticker|sticker-small)", presetID)
	}
	settings := preset.Settings
	if w, ok := intArgOK(args, "width"); ok && w > 0 {
		settings.Width = w
	}
	if h, ok := intArgOK(args, "height"); ok && h > 0 {
		settings.Height = h
	}
	if f := floatArg(args, "fps", 0); f > 0 {
		settings.FPS = f
	}
	if kbps := floatArg(args, "bitrate", 0); kbps > 0 {
		settings.Bitrate = int(math.Round(kbps * 1000))
	}
	if vb := intArg(args, "video_bitrate"); vb > 0 {
		settings.Bitrate = vb
	}
	if q := strings.TrimSpace(strArg(args, "quality")); q != "" {
		settings.Quality = q
	}
	if _, ok := args["loudness"]; ok {
		settings.LoudnessTarget = floatArg(args, "loudness", 0)
	}
	audioOnly := boolArg(args, "audio_only")
	transparent := boolArg(args, "transparent")
	if transparent && container != "webm" {
		return errorOutcome("transparent export needs container webm")
	}
	var exportRange *timeline.ExportRange
	if _, hasFrom := args["from"]; hasFrom {
		from := floatArg(args, "from", 0)
		to := floatArg(args, "to", 0)
		if !(from >= 0) || !(from < to) {
			return errorOutcome("an export range needs 0 <= from < to (seconds)")
		}
		if from >= total {
			return errorOutcome("from %.2fs is past the end of timeline %q (%.2fs)", from, tname, total)
		}
		exportRange = &timeline.ExportRange{From: from, To: to}
	}
	resolved := timeline.ResolveExportSettings(doc, settings)
	resolvedInfo := map[string]any{
		"width": resolved.Width, "height": resolved.Height, "fps": resolved.FPS,
	}
	if resolved.Bitrate > 0 {
		resolvedInfo["bitrate"] = resolved.Bitrate
	}
	if resolved.Quality != "" {
		resolvedInfo["quality"] = resolved.Quality
	}
	if resolved.LoudnessTarget != 0 {
		resolvedInfo["loudnessTarget"] = resolved.LoudnessTarget
	}
	outPath := strings.TrimSpace(strArg(args, "out"))
	save := true
	if _, set := args["save"]; set {
		save = boolArg(args, "save")
	}
	if !save && outPath == "" {
		return errorOutcome("out is required when save=false")
	}
	if outPath != "" {
		if abs, aerr := filepath.Abs(outPath); aerr == nil {
			outPath = abs
		}
	}
	dryRun := boolArg(args, "dry_run")
	if dryRun {
		payload := map[string]any{
			"ok": true, "dryRun": true, "saved": false,
			"timeline": map[string]any{"id": tid, "name": tname, "path": tpath},
			"preset":   preset.ID, "container": container, "settings": resolvedInfo,
			"duration": total,
		}
		if exportRange != nil {
			payload["range"] = exportRange
		}
		if outPath != "" {
			payload["out"] = outPath
		}
		return toolOutcome{ok: true, result: payload, revision: doc.Revision, summary: fmt.Sprintf("export plan for %q (%s, %dx%d @ %.2ffps)", tname, container, resolved.Width, resolved.Height, resolved.FPS)}
	}

	tmpPath, terr := timeline.NewExportTempPath(filepath.Join(config.Home(), "tmp"))
	if terr != nil {
		return errorOutcome("%s", terr.Error())
	}
	cleanup := func() { _ = os.Remove(tmpPath) }
	exportOpts := timeline.ExportOptions{
		DocumentPath:      tpath,
		Container:         container,
		Settings:          settings,
		Range:             exportRange,
		AudioOnly:         audioOnly,
		Transparent:       transparent,
		Timeout:           toolTimeout(args, s.timeout),
		AllowFontFallback: boolArg(args, "allow_font_fallback"),
		OutFile:           tmpPath,
	}
	res, handled, xerr := renderhost.TryExport(s.ctx, exportOpts)
	if !handled {
		host, herr := render.New()
		if herr != nil {
			cleanup()
			return errorOutcome("%s", herr.Error())
		}
		defer host.Close()
		res, xerr = timeline.Export(s.ctx, host, exportOpts)
	}
	if xerr != nil {
		cleanup()
		return errorOutcome("%s", xerr.Error())
	}
	if strings.TrimSpace(res.Path) == "" {
		res.Path = tmpPath
	}
	payload := map[string]any{
		"ok":        true,
		"timeline":  map[string]any{"id": tid, "name": tname, "path": tpath},
		"preset":    preset.ID,
		"container": res.Container,
		"mime":      res.Mime,
		"bytes":     res.Bytes,
		"chunks":    res.Chunks,
		"duration":  res.Duration,
		"width":     res.Width,
		"height":    res.Height,
		"fps":       res.FPS,
	}
	if res.Bitrate > 0 {
		payload["bitrate"] = res.Bitrate
	}
	if res.Quality != "" {
		payload["quality"] = res.Quality
	}
	if res.Loudness != nil {
		payload["loudness"] = res.Loudness
	}
	if len(res.Warnings) > 0 {
		payload["warnings"] = res.Warnings
	}
	if exportRange != nil {
		payload["range"] = exportRange
	}
	var exportAsset *assets.Asset
	if save {
		asset, aerr := timeline.SaveExport(res, outPath, assets.Source{Kind: "render", JobID: ""})
		cleanup()
		if aerr != nil {
			return errorOutcome("%s", aerr.Error())
		}
		exportAsset = &asset
		payload["saved"] = true
		payload["asset"] = asset
	} else {
		if perr := timeline.PlaceExport(res, outPath); perr != nil {
			cleanup()
			return errorOutcome("%s", perr.Error())
		}
		cleanup()
		payload["saved"] = false
	}
	if outPath != "" {
		payload["out"] = outPath
	}
	summary := fmt.Sprintf("exported %q as %s (%d bytes, %.2fs)", tname, res.Container, res.Bytes, res.Duration)
	if exportAsset != nil {
		summary += " to asset " + exportAsset.ID
	}
	if outPath != "" {
		summary += " at " + outPath
	}
	var exported []assets.Asset
	if exportAsset != nil {
		exported = []assets.Asset{*exportAsset}
	}
	return toolOutcome{ok: true, result: payload, revision: doc.Revision, exportAssets: exported, summary: summary}
}
