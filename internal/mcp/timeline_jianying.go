package mcp

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func timelineHasClipsMCP(doc *timeline.Document) bool {
	for _, track := range doc.Tracks {
		if len(track.Clips) > 0 {
			return true
		}
	}
	return false
}

func timelineHasItemsMCP(doc *timeline.Document) bool {
	for _, track := range doc.Tracks {
		if len(track.Overlays) > 0 {
			return true
		}
	}
	return false
}

func timelineJianyingMCP(path string, args map[string]any) ([]map[string]any, bool) {
	doc, _, err := timeline.Load(path)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	if !timelineHasClipsMCP(doc) {
		return timelineText(map[string]any{"ok": false, "error": "this timeline has no clips to export yet"}, true)
	}
	flavor := timeline.JianyingFlavor(strings.ToLower(strings.TrimSpace(argString(args, "flavor"))))
	if flavor == "" {
		flavor = timeline.JianyingFlavorJianying
	}
	if flavor != timeline.JianyingFlavorJianying && flavor != timeline.JianyingFlavorCapCut {
		return timelineText(map[string]any{"ok": false, "error": "--flavor must be jianying or capcut"}, true)
	}
	draft := timeline.ToJianyingDraft(doc, timeline.JianyingOptions{
		DraftName: strings.TrimSpace(argString(args, "name")),
		Flavor:    flavor,
		OS:        strings.ToLower(strings.TrimSpace(argString(args, "os"))),
	})
	return timelineText(map[string]any{
		"ok":        true,
		"flavor":    string(flavor),
		"draftName": draft.Meta["draft_name"],
		"warnings":  draft.Warnings,
		"media":     draft.Media,
		"content":   draft.Content,
		"meta":      draft.Meta,
		"fidelity":  timeline.TimelineFidelity(doc),
	}, false)
}

func timelineJianyingOtioMCP(ctx context.Context, path string, args map[string]any) ([]map[string]any, bool) {
	_ = ctx
	_, dir, rerr := timeline.ResolveSource(path)
	if rerr != nil {
		return timelineText(map[string]any{"ok": false, "error": rerr.Error()}, true)
	}
	doc, _, err := timeline.Load(path)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	if !timelineHasClipsMCP(doc) && !timelineHasItemsMCP(doc) {
		return timelineText(map[string]any{"ok": false, "error": "this timeline has no clips or text to export yet"}, true)
	}
	coverPath := ""
	if raw := strings.TrimSpace(argString(args, "cover")); raw != "" {
		// asset:<id> (e.g. an image uploaded via a remote MCP upload_required
		// hint) resolves through the asset store; a path stays path-based.
		coverPath = timeline.ResolveSrc(dir, raw)
		if _, serr := os.Stat(coverPath); serr != nil {
			return timelineText(map[string]any{"ok": false, "error": fmt.Sprintf("cover %q: %v", raw, serr)}, true)
		}
	}
	pkg := timeline.ToJianyingOtio(doc, timeline.JianyingOtioOptions{Name: strings.TrimSpace(argString(args, "name")), Cover: coverPath})
	entries := make([]timeline.OtiozMediaEntry, 0, len(pkg.Media))
	zipPaths := make([]string, 0, len(pkg.Media))
	for _, file := range pkg.Media {
		srcPath := file.Src
		if coverPath != "" && file.Src == coverPath {
			srcPath = coverPath
		} else {
			srcPath = timeline.ResolveSrc(dir, file.Src)
		}
		data, rerr := os.ReadFile(srcPath)
		if rerr != nil {
			return timelineText(map[string]any{"ok": false, "error": fmt.Sprintf("could not read media %s: %v", file.Src, rerr)}, true)
		}
		entries = append(entries, timeline.OtiozMediaEntry{ZipPath: file.ZipPath, Data: data})
		zipPaths = append(zipPaths, file.ZipPath)
	}
	zipData, zerr := timeline.BuildOtioz(pkg.Content, entries)
	if zerr != nil {
		return timelineText(map[string]any{"ok": false, "error": zerr.Error()}, true)
	}
	asset, aerr := assets.NewStore(config.Home()).PutBytes(zipData, "application/zip", assets.Source{Kind: "export"})
	if aerr != nil {
		return timelineText(map[string]any{"ok": false, "error": aerr.Error()}, true)
	}
	text := jsonPayload("vivat.mcp-timeline@1", map[string]any{
		"ok": true, "name": pkg.Content["name"], "asset": asset, "path": assetFilePath(asset.ID),
		"bytes": asset.Size, "media": zipPaths, "warnings": pkg.Warnings, "fidelity": timeline.TimelineFidelity(doc),
	})
	return []map[string]any{
		{"type": "text", "text": text},
		assetLinkBlock(asset, ".otioz", "vivat jianying otio export", int(asset.Size)),
	}, false
}
