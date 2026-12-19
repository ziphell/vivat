package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// BuildContentHandlers returns the tools that answer with rich MCP content
// blocks (text + image) instead of a single text block.
func BuildContentHandlers() map[string]ContentHandler {
	return map[string]ContentHandler{
		"vivat_timeline": handleTimeline,
	}
}

func timelineText(fields map[string]any, isError bool) ([]map[string]any, bool) {
	return []map[string]any{{"type": "text", "text": jsonPayload("vivat.mcp-timeline@1", fields)}}, isError
}

func argFloat(args map[string]any, key string, def float64) float64 {
	switch v := args[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case json.Number:
		if f, err := v.Float64(); err == nil {
			return f
		}
	}
	return def
}

func handleTimeline(ctx context.Context, args map[string]any) ([]map[string]any, bool) {
	action := strings.ToLower(argString(args, "action"))
	path := argString(args, "path")
	if path == "" {
		return timelineText(map[string]any{"ok": false, "error": "path is required (timeline directory or index.tlml.html)"}, true)
	}
	switch action {
	case "state":
		return timelineStateMCP(path)
	case "apply":
		return timelineApplyMCP(path, args)
	case "snapshot":
		return timelineSnapshotMCP(ctx, path, args)
	case "storyboard":
		return timelineStoryboardMCP(ctx, path, args)
	case "export":
		return timelineExportMCP(ctx, path, args)
	default:
		return timelineText(map[string]any{"ok": false, "error": fmt.Sprintf("unknown action %q (state|apply|snapshot|storyboard|export)", action)}, true)
	}
}

func timelineSummary(doc *timeline.Document) map[string]any {
	type clipSummary struct {
		ID    string  `json:"id"`
		Src   string  `json:"src"`
		At    float64 `json:"at"`
		For   float64 `json:"for"`
		Track int     `json:"track"`
	}
	type overlaySummary struct {
		ID    string  `json:"id"`
		Kind  string  `json:"kind"`
		Text  string  `json:"text,omitempty"`
		At    float64 `json:"at"`
		For   float64 `json:"for"`
		Track int     `json:"track"`
	}
	type trackSummary struct {
		Kind     string `json:"kind"`
		Name     string `json:"name,omitempty"`
		Clips    int    `json:"clips"`
		Overlays int    `json:"overlays"`
		Hidden   bool   `json:"hidden,omitempty"`
	}
	tracks := make([]trackSummary, 0, len(doc.Tracks))
	clips := make([]clipSummary, 0)
	overlays := make([]overlaySummary, 0)
	for ti, t := range doc.Tracks {
		tracks = append(tracks, trackSummary{Kind: t.Kind, Name: t.Name, Clips: len(t.Clips), Overlays: len(t.Overlays), Hidden: t.Hidden})
		for _, c := range t.Clips {
			clips = append(clips, clipSummary{ID: c.ID, Src: c.Src, At: c.At, For: c.For, Track: ti})
		}
		for _, o := range t.Overlays {
			overlays = append(overlays, overlaySummary{ID: o.ID, Kind: o.Kind, Text: o.Text, At: o.At, For: o.For, Track: ti})
		}
	}
	return map[string]any{
		"width":    doc.Width,
		"height":   doc.Height,
		"fps":      doc.FPS,
		"revision": doc.Revision,
		"duration": doc.Duration(),
		"tracks":   tracks,
		"clips":    clips,
		"overlays": overlays,
	}
}

func timelineStateMCP(path string) ([]map[string]any, bool) {
	doc, warnings, err := timeline.Load(path)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	fields := timelineSummary(doc)
	fields["ok"] = true
	if len(warnings) > 0 {
		fields["warnings"] = warnings
	}
	return timelineText(fields, false)
}

func timelineApplyMCP(path string, args map[string]any) ([]map[string]any, bool) {
	file, _, err := timeline.ResolveSource(path)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	info, err := os.Stat(file)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	before, err := os.ReadFile(file)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	doc, warnings, err := timeline.ParseTLML(string(before))
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	rawOps, ok := args["ops"].([]any)
	if !ok || len(rawOps) == 0 {
		return timelineText(map[string]any{"ok": false, "error": "ops is required for action apply (array of operation objects)"}, true)
	}
	ops := make([]timeline.Op, 0, len(rawOps))
	for i, item := range rawOps {
		m, ok := item.(map[string]any)
		if !ok {
			return timelineText(map[string]any{"ok": false, "error": fmt.Sprintf("ops[%d] is not an object", i)}, true)
		}
		ops = append(ops, timeline.Op(m))
	}
	if _, has := args["expected_revision"]; has {
		expected := argInt(args, "expected_revision")
		if doc.Revision != expected {
			return timelineText(map[string]any{
				"ok": false, "error": fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, doc.Revision, expected),
				"revision": doc.Revision, "expectedRevision": expected,
			}, true)
		}
	}
	next, notes, err := timeline.Apply(doc, ops)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error(), "revision": doc.Revision}, true)
	}
	after := timeline.PrintTLML(next)
	diff := timeline.DiffLines(string(before), after)
	dryRun := argBool(args, "dry_run")
	written := false
	if !dryRun {
		if err := os.WriteFile(file, []byte(after), info.Mode().Perm()); err != nil {
			return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
		}
		written = true
	}
	fields := map[string]any{
		"ok":               true,
		"path":             file,
		"applied":          len(ops),
		"notes":            notes,
		"previousRevision": doc.Revision,
		"revision":         next.Revision,
		"dryRun":           dryRun,
		"written":          written,
		"changed":          diff != "",
	}
	if diff != "" {
		fields["diff"] = diff
	}
	if len(warnings) > 0 {
		fields["warnings"] = warnings
	}
	return timelineText(fields, false)
}

func newRenderHost() (*render.Host, error) {
	return render.New()
}

func imageBlock(mime string, data []byte) map[string]any {
	return map[string]any{"type": "image", "data": base64.StdEncoding.EncodeToString(data), "mimeType": mime}
}

func timelineSnapshotMCP(ctx context.Context, path string, args map[string]any) ([]map[string]any, bool) {
	host, err := newRenderHost()
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	defer host.Close()
	at := argFloat(args, "at", 0)
	res, err := timeline.Snapshot(ctx, host, timeline.SnapshotOptions{
		DocumentPath: path, At: at, MaxEdge: argInt(args, "max_edge"), Timeout: 90 * time.Second,
	})
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	mime := res.Mime
	if mime == "" {
		mime = "image/jpeg"
	}
	asset, aerr := assets.NewStore(config.Home()).PutBytes(res.Image, mime, assets.Source{Kind: "render"})
	if aerr != nil {
		return timelineText(map[string]any{"ok": false, "error": aerr.Error()}, true)
	}
	fields := map[string]any{
		"ok": true, "at": res.At, "width": res.Width, "height": res.Height, "mime": mime,
		"bytes": len(res.Image), "asset": asset,
	}
	if len(res.Warnings) > 0 {
		fields["warnings"] = res.Warnings
	}
	text := jsonPayload("vivat.mcp-timeline@1", fields)
	return []map[string]any{
		{"type": "text", "text": text},
		imageBlock(mime, res.Image),
	}, false
}

func timelineExportMCP(ctx context.Context, path string, args map[string]any) ([]map[string]any, bool) {
	host, err := newRenderHost()
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	defer host.Close()
	res, err := timeline.Export(ctx, host, timeline.ExportOptions{
		DocumentPath: path,
		Container:    argString(args, "container"),
		Quality:      argString(args, "quality"),
		VideoBitrate: argInt(args, "video_bitrate"),
		AudioOnly:    argBool(args, "audio_only"),
		Timeout:      10 * time.Minute,
	})
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	asset, aerr := assets.NewStore(config.Home()).PutBytes(res.Data, res.Mime, assets.Source{Kind: "render"})
	if aerr != nil {
		return timelineText(map[string]any{"ok": false, "error": aerr.Error()}, true)
	}
	return timelineText(map[string]any{
		"ok": true, "container": res.Container, "mime": res.Mime, "bytes": res.Bytes,
		"chunks": res.Chunks, "duration": res.Duration, "asset": asset,
	}, false)
}

func timelineStoryboardMCP(ctx context.Context, path string, args map[string]any) ([]map[string]any, bool) {
	host, err := newRenderHost()
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	defer host.Close()
	res, err := timeline.Storyboard(ctx, host, timeline.StoryboardOptions{
		DocumentPath: path,
		Every:        argFloat(args, "every", 1),
		Start:        argFloat(args, "start", 0),
		End:          argFloat(args, "end", 0),
		Columns:      argInt(args, "columns"),
		TileWidth:    argInt(args, "tile_width"),
		Timeout:      90 * time.Second,
	})
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	asset, aerr := assets.NewStore(config.Home()).PutBytes(res.Image, res.Mime, assets.Source{Kind: "render"})
	if aerr != nil {
		return timelineText(map[string]any{"ok": false, "error": aerr.Error()}, true)
	}
	fields := map[string]any{
		"ok": true, "frames": len(res.Times), "times": res.Times, "columns": res.Columns,
		"width": res.Width, "height": res.Height, "mime": res.Mime, "bytes": len(res.Image), "asset": asset,
	}
	if len(res.Warnings) > 0 {
		fields["warnings"] = res.Warnings
	}
	text := jsonPayload("vivat.mcp-timeline@1", fields)
	return []map[string]any{
		{"type": "text", "text": text},
		imageBlock(res.Mime, res.Image),
	}, false
}
