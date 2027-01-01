package editing

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/renderhost"
	"github.com/vivat-ai/vivat/internal/timeline"
)

var errExportNoDuration = errors.New("timeline has no duration to export")

type exportTarget struct {
	path string
	id   string
	name string
}

// exportTargets resolves a batch export selection (timelines list or all) from
// the current project. batch is false when only the regular timeline selector
// applies.
func (s *loopState) exportTargets(args map[string]any) (targets []exportTarget, batch bool, err error) {
	sel := stringListArg(args, "timelines")
	all := boolArg(args, "all")
	if len(sel) == 1 && (strings.EqualFold(sel[0], "all") || sel[0] == "*") {
		all = true
		sel = nil
	}
	if !all && len(sel) == 0 {
		return nil, false, nil
	}
	if strings.TrimSpace(s.projectRoot) == "" {
		return nil, true, fmt.Errorf("batch export requires a project context")
	}
	p, err := project.Load(s.projectRoot)
	if err != nil {
		return nil, true, err
	}
	if all {
		for _, e := range p.Manifest.Timelines {
			ref, rerr := p.Timeline(e.ID)
			if rerr != nil {
				return nil, true, rerr
			}
			targets = append(targets, exportTarget{path: absPath(ref.SourcePath), id: e.ID, name: e.Name})
		}
		if len(targets) == 0 {
			return nil, true, fmt.Errorf("project %s has no timelines to export", p.Manifest.Name)
		}
		return targets, true, nil
	}
	for _, name := range sel {
		ref, rerr := p.TimelineByName(name)
		if rerr != nil {
			return nil, true, fmt.Errorf("%w (use timeline_list to see timelines in project %s)", rerr, p.Manifest.Name)
		}
		targets = append(targets, exportTarget{path: absPath(ref.SourcePath), id: ref.Entry.ID, name: ref.Entry.Name})
	}
	return targets, true, nil
}

// toolExport renders the active/selected timeline or a batch of project
// timelines to media files through the same export pipeline as
// `vivat timeline export`, stores them in the asset library and optionally
// copies a single result to out. It is synchronous inside the editing loop;
// long renders are bounded by the per-call timeout.
func (s *loopState) toolExport(args map[string]any) toolOutcome {
	targets, batch, terr := s.exportTargets(args)
	if terr != nil {
		return errorOutcome("%s", terr.Error())
	}
	outPath := strings.TrimSpace(strArg(args, "out"))
	save := true
	if _, set := args["save"]; set {
		save = boolArg(args, "save")
	}
	if !save && outPath == "" {
		return errorOutcome("out is required when save=false")
	}
	if batch {
		if outPath != "" {
			return errorOutcome("out is only supported for a single-timeline export; batch export stores each result as an asset")
		}
		if !save {
			return errorOutcome("save=false is not supported for a batch export")
		}
		outputs := make([]map[string]any, 0, len(targets))
		var exported []assets.Asset
		skipped := 0
		for _, t := range targets {
			payload, asset, _, xerr := s.exportTimeline(t, args)
			if xerr != nil {
				if errors.Is(xerr, errExportNoDuration) {
					skipped++
					outputs = append(outputs, map[string]any{
						"ok": true, "skipped": true,
						"timeline": map[string]any{"id": t.id, "name": t.name, "path": t.path},
						"reason":   xerr.Error(),
					})
					continue
				}
				return errorOutcome("%s: %s", t.name, xerr)
			}
			outputs = append(outputs, payload)
			if asset != nil {
				exported = append(exported, *asset)
			}
		}
		if boolArg(args, "dry_run") {
			return toolOutcome{ok: true, result: map[string]any{"ok": true, "dryRun": true, "batch": true, "count": len(outputs), "exported": len(outputs) - skipped, "skipped": skipped, "outputs": outputs}, summary: fmt.Sprintf("export plan for %d timeline(s)", len(outputs))}
		}
		if len(outputs) == skipped {
			return errorOutcome("no timeline had duration to export")
		}
		summary := fmt.Sprintf("exported %d timeline(s)", len(outputs)-skipped)
		if skipped > 0 {
			summary += fmt.Sprintf(", skipped %d empty", skipped)
		}
		if len(exported) > 0 {
			summary += fmt.Sprintf(" into %d asset(s)", len(exported))
		}
		return toolOutcome{ok: true, result: map[string]any{"ok": true, "batch": true, "count": len(outputs), "exported": len(outputs) - skipped, "skipped": skipped, "saved": true, "outputs": outputs}, exportAssets: exported, summary: summary}
	}

	tpath, tid, tname, terr := s.resolveToolTimeline(args)
	if terr != nil {
		return errorOutcome("%s", terr.Error())
	}
	target := exportTarget{path: tpath, id: tid, name: tname}
	payload, asset, revision, xerr := s.exportTimeline(target, args)
	if xerr != nil {
		return errorOutcome("%s", xerr)
	}
	var exported []assets.Asset
	if asset != nil {
		exported = []assets.Asset{*asset}
	}
	container, _ := payload["container"].(string)
	if container == "" {
		container = "mp4"
	}
	summary := fmt.Sprintf("export plan for %q (%s)", tname, container)
	if !boolArg(args, "dry_run") {
		bytes, _ := payload["bytes"].(int)
		duration, _ := payload["duration"].(float64)
		summary = fmt.Sprintf("exported %q as %s (%d bytes, %.2fs)", tname, container, bytes, duration)
		if asset != nil {
			summary += " to asset " + asset.ID
		}
		if outPath != "" {
			if p, _ := payload["out"].(string); p != "" {
				summary += " at " + p
			}
		}
	}
	return toolOutcome{ok: true, result: payload, revision: revision, exportAssets: exported, summary: summary}
}

// exportTimeline renders one timeline. It validates options against that
// timeline's document (so a time range is checked per timeline).
func (s *loopState) exportTimeline(target exportTarget, args map[string]any) (payload map[string]any, exportAsset *assets.Asset, revision int, err error) {
	doc, _, lerr := timeline.Load(target.path)
	if lerr != nil {
		return nil, nil, 0, lerr
	}
	if verr := doc.Validate(); verr != nil {
		return nil, nil, 0, verr
	}
	total := doc.Duration()
	if total <= 0 {
		return nil, nil, 0, fmt.Errorf("%w: timeline %q", errExportNoDuration, target.name)
	}
	container := strings.ToLower(strings.TrimSpace(strArg(args, "container")))
	if container == "" {
		container = "mp4"
	}
	switch container {
	case "mp4", "webm", "mp3", "gif", "webp":
	default:
		return nil, nil, 0, fmt.Errorf("unknown container %q (mp4|webm|mp3|gif|webp)", container)
	}
	presetID := strings.TrimSpace(strArg(args, "preset"))
	if presetID == "" {
		presetID = "project"
	}
	preset, ok := timeline.FindExportPreset(presetID)
	if !ok {
		return nil, nil, 0, fmt.Errorf("unknown preset %q (project|vertical|vertical-lite|square|landscape|sticker|sticker-small)", presetID)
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
		return nil, nil, 0, fmt.Errorf("transparent export needs container webm")
	}
	var exportRange *timeline.ExportRange
	if _, hasFrom := args["from"]; hasFrom {
		from := floatArg(args, "from", 0)
		to := floatArg(args, "to", 0)
		if !(from >= 0) || !(from < to) {
			return nil, nil, 0, fmt.Errorf("an export range needs 0 <= from < to (seconds)")
		}
		if from >= total {
			return nil, nil, 0, fmt.Errorf("from %.2fs is past the end of timeline %q (%.2fs)", from, target.name, total)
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
	if outPath != "" {
		if abs, aerr := filepath.Abs(outPath); aerr == nil {
			outPath = abs
		}
	}
	dryRun := boolArg(args, "dry_run")
	timelineInfo := map[string]any{"id": target.id, "name": target.name, "path": target.path}
	if dryRun {
		payload = map[string]any{
			"ok": true, "dryRun": true, "saved": false,
			"timeline": timelineInfo,
			"preset":   preset.ID, "container": container, "settings": resolvedInfo,
			"duration": total,
		}
		if exportRange != nil {
			payload["range"] = exportRange
		}
		if outPath != "" {
			payload["out"] = outPath
		}
		return payload, nil, doc.Revision, nil
	}

	tmpPath, terr := timeline.NewExportTempPath(filepath.Join(config.Home(), "tmp"))
	if terr != nil {
		return nil, nil, 0, terr
	}
	cleanup := func() { _ = os.Remove(tmpPath) }
	exportOpts := timeline.ExportOptions{
		DocumentPath:      target.path,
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
			return nil, nil, 0, herr
		}
		defer host.Close()
		res, xerr = timeline.Export(s.ctx, host, exportOpts)
	}
	if xerr != nil {
		cleanup()
		return nil, nil, 0, xerr
	}
	if strings.TrimSpace(res.Path) == "" {
		res.Path = tmpPath
	}
	payload = map[string]any{
		"ok":        true,
		"timeline":  timelineInfo,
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
	if save {
		asset, aerr := timeline.SaveExport(res, outPath, assets.Source{Kind: "render", JobID: ""})
		cleanup()
		if aerr != nil {
			return nil, nil, 0, aerr
		}
		exportAsset = &asset
		payload["saved"] = true
		payload["asset"] = asset
	} else {
		if perr := timeline.PlaceExport(res, outPath); perr != nil {
			cleanup()
			return nil, nil, 0, perr
		}
		cleanup()
		payload["saved"] = false
	}
	if outPath != "" {
		payload["out"] = outPath
	}
	return payload, exportAsset, doc.Revision, nil
}
