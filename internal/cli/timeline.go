package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

const timelineUsage = `usage: vivat timeline create <dir> [--width 1080] [--height 1920] [--fps 30] [--force]
       vivat timeline state <dir|index.tlml.html> [--json]
       vivat timeline apply <dir|index.tlml.html> --ops <json|@file> [--expected-revision N] [--dry-run] [--json]
       vivat timeline snapshot <dir|index.tlml.html> --at <seconds> [--out frame.jpg] [--max-edge N] [--json]
       vivat timeline storyboard <dir|index.tlml.html> [--every 1] [--start 0] [--end D] [--columns 4] [--tile-width 320] [--out sheet.png] [--json]
       vivat timeline export <dir|index.tlml.html> [--container mp4|webm|mp3] [--quality high] [--video-bitrate N] [--audio-only] [--out film.mp4] [--timeout 10m] [--json]
       vivat timeline srt import <dir|index.tlml.html> <file.srt|asset:<id>|-> [--offset 0] [--replace] [--preset subtitle] [--expected-revision N] [--dry-run] [--json]
       vivat timeline srt export <dir|index.tlml.html> [--out subs.srt] [--json]
       vivat timeline check <dir|index.tlml.html> [--json]
       vivat timeline vocabulary [--json]
       vivat timeline preview <dir|index.tlml.html> [--json]
       vivat timeline probe <file> [--json]
       vivat timeline beats --src <file> | <dir|index.tlml.html> --clip <id> [--json]
       vivat timeline templates [--category <c>] [--json]
       vivat timeline fonts [--json]
       vivat timeline fcpxml <dir|index.tlml.html> [--out cut.fcpxml] [--json]
       vivat timeline jianying <dir> [--flavor jianying|capcut] [--name <draft>] [--out <draft dir> | --install] [--json]
       vivat timeline jianying-otio <dir> [--out cut.otioz] [--name <name>] [--cover <image>] [--json]
       vivat timeline components [dir] [--json]
       vivat timeline subtitles <dir|index.tlml.html> [--track <caption track id>] [--out subs.srt] [--json]
       vivat timeline subtitles <dir> --auto (--src <media> | --clip <id>) [--model <m>] [--language zh] [--preset name] [--track <caption track>] [--replace] [--json]
       vivat timeline voice <dir> (--text "…" | --text-file <path>) [--voice <id>] [--speed 0.5-2] [--at <s>] [--track <audio track>] [--subtitles [--subtitle-track <id|new>] [--replace]] [--srt file.srt] [--model <m>] [--json]`

func cmdTimeline(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, timelineUsage)
		return ExitUsage
	}
	switch args[0] {
	case "create", "new", "init":
		return timelineCreate(e, args[1:])
	case "state":
		return timelineState(e, args[1:])
	case "apply":
		return timelineApply(e, args[1:])
	case "storyboard", "sheet":
		return timelineStoryboard(e, args[1:])
	case "export", "render":
		return timelineExport(e, args[1:])
	case "snapshot", "shot":
		return timelineSnapshot(e, args[1:])
	case "srt", "subtitle":
		return timelineSRT(e, args[1:])
	case "subtitles":
		return timelineSRTExport(e, args[1:])
	case "check", "validate":
		return timelineCheck(e, args[1:])
	case "vocabulary", "vocab":
		return timelineVocabulary(e, args[1:])
	case "preview":
		return timelinePreview(e, args[1:])
	case "probe":
		return timelineProbe(e, args[1:])
	case "beats":
		return timelineBeats(e, args[1:])
	case "templates", "template":
		return timelineTemplates(e, args[1:])
	case "fonts", "font":
		return timelineFonts(e, args[1:])
	case "fcpxml":
		return timelineFcpxml(e, args[1:])
	case "jianying":
		return timelineJianying(e, args[1:])
	case "jianying-otio", "jianying_otio":
		return timelineJianyingOtio(e, args[1:])
	case "voice":
		return timelineVoice(e, args[1:])
	case "components", "component":
		return timelineComponents(e, args[1:])
	default:
		fmt.Fprintf(e.err, "unknown timeline subcommand %q\n%s\n", args[0], timelineUsage)
		return ExitUsage
	}
}

func timelineCreate(e *env, args []string) int {
	fs := newFlagSet("timeline create")
	width := fs.Int("width", 1080, "frame width in pixels")
	height := fs.Int("height", 1920, "frame height in pixels")
	fps := fs.Float64("fps", 30, "frames per second")
	force := fs.Bool("force", false, "overwrite an existing index.tlml.html")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline create <dir> [--width 1080] [--height 1920] [--fps 30] [--force]")
		return ExitUsage
	}
	dir := rest[0]
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	file := filepath.Join(dir, timeline.DefaultSourceFile)
	if _, err := os.Stat(file); err == nil && !*force {
		fmt.Fprintf(e.err, "%s already exists (use --force to overwrite)\n", file)
		return ExitError
	}
	doc := &timeline.Document{
		Width: *width, Height: *height, FPS: *fps, Revision: 1,
		Tracks: []timeline.Track{
			{Kind: "video", Name: "main"},
			{Kind: "caption"},
		},
	}
	if err := doc.Validate(); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if err := os.WriteFile(file, []byte(timeline.PrintTLML(doc)), 0o644); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-create@1", map[string]any{
			"ok": true, "path": file, "revision": doc.Revision,
			"width": doc.Width, "height": doc.Height, "fps": doc.FPS,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "created timeline %s (%dx%d @%vfps, revision %d)\n", file, doc.Width, doc.Height, doc.FPS, doc.Revision)
	return ExitOK
}

func timelineState(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline state <dir|index.tlml.html> [--json]")
		return ExitUsage
	}
	doc, warnings, err := timeline.Load(rest[0])
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	for _, w := range warnings {
		fmt.Fprintln(e.err, "warning:", w)
	}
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
	clipList := make([]clipSummary, 0)
	overlayList := make([]overlaySummary, 0)
	for ti, t := range doc.Tracks {
		tracks = append(tracks, trackSummary{Kind: t.Kind, Name: t.Name, Clips: len(t.Clips), Overlays: len(t.Overlays), Hidden: t.Hidden})
		for _, c := range t.Clips {
			clipList = append(clipList, clipSummary{ID: c.ID, Src: c.Src, At: c.At, For: c.For, Track: ti})
		}
		for _, o := range t.Overlays {
			overlayList = append(overlayList, overlaySummary{ID: o.ID, Kind: o.Kind, Text: o.Text, At: o.At, For: o.For, Track: ti})
		}
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-state@1", map[string]any{
			"width":        doc.Width,
			"height":       doc.Height,
			"fps":          doc.FPS,
			"revision":     doc.Revision,
			"duration":     doc.Duration(),
			"clips":        clipList,
			"overlays":     overlayList,
			"tracks":       tracks,
			"capabilities": timelineCapabilities(),
			"warnings":     warnings,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "%dx%d @%vfps  duration %.2fs  revision %d\n", doc.Width, doc.Height, doc.FPS, doc.Duration(), doc.Revision)
	for ti, t := range tracks {
		fmt.Fprintf(e.out, "  track %d %-9s clips=%d overlays=%d hidden=%v\n", ti, t.Kind, t.Clips, t.Overlays, t.Hidden)
	}
	for _, c := range clipList {
		fmt.Fprintf(e.out, "    clip %-10s at=%gs for=%gs src=%s\n", c.ID, c.At, c.For, c.Src)
	}
	for _, o := range overlayList {
		fmt.Fprintf(e.out, "    %s %-10s at=%gs for=%gs %q\n", o.Kind, o.ID, o.At, o.For, o.Text)
	}
	return ExitOK
}

func timelineCapabilities() []string {
	return []string{
		"create", "state", "apply", "snapshot", "storyboard", "export",
		"ops:add_track,remove_track,move_track,add_clip,move_clip,trim_clip,split_clip,remove_clip,duplicate_clip,set_transform,set_opacity,set_speed,set_transition,clear_transition,add_overlay,update_overlay,remove_overlay,set_settings",
	}
}

func timelineApply(e *env, args []string) int {
	fs := newFlagSet("timeline apply")
	opsFlag := fs.String("ops", "", "operations as JSON: an array, {\\\"ops\\\":[...]}, a single op object, or @file")
	expected := fs.Int("expected-revision", -1, "abort unless the file is at this revision")
	dryRun := fs.Bool("dry-run", false, "print the diff without writing the file")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 || strings.TrimSpace(*opsFlag) == "" {
		fmt.Fprintln(e.err, "usage: vivat timeline apply <dir|index.tlml.html> --ops <json|@file> [--expected-revision N] [--dry-run] [--json]")
		return ExitUsage
	}
	file, _, err := timeline.ResolveSource(rest[0])
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	info, err := os.Stat(file)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	beforeBytes, err := os.ReadFile(file)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	doc, warnings, err := timeline.ParseTLML(string(beforeBytes))
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	for _, w := range warnings {
		fmt.Fprintln(e.err, "warning:", w)
	}
	if *expected >= 0 && doc.Revision != *expected {
		fail := func(msg string) int {
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-timeline-apply@1", map[string]any{
					"ok": false, "error": msg, "revision": doc.Revision, "expectedRevision": *expected, "path": file,
				})
			} else {
				fmt.Fprintln(e.err, msg)
			}
			return ExitError
		}
		return fail(fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, doc.Revision, *expected))
	}
	raw := strings.TrimSpace(*opsFlag)
	if strings.HasPrefix(raw, "@") {
		path := strings.TrimSpace(strings.TrimPrefix(raw, "@"))
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			fmt.Fprintln(e.err, "read ops file:", rerr)
			return ExitError
		}
		raw = strings.TrimSpace(string(data))
	}
	var ops []timeline.Op
	if strings.HasPrefix(raw, "[") {
		if err := json.Unmarshal([]byte(raw), &ops); err != nil {
			fmt.Fprintln(e.err, "parse ops:", err)
			return ExitUsage
		}
	} else {
		var obj map[string]any
		if err := json.Unmarshal([]byte(raw), &obj); err != nil {
			fmt.Fprintln(e.err, "parse ops:", err)
			return ExitUsage
		}
		if inner, ok := obj["ops"].([]any); ok {
			for _, item := range inner {
				m, ok := item.(map[string]any)
				if !ok {
					fmt.Fprintln(e.err, "parse ops: every element of ops must be an object")
					return ExitUsage
				}
				ops = append(ops, timeline.Op(m))
			}
		} else if _, ok := obj["op"].(string); ok {
			ops = []timeline.Op{timeline.Op(obj)}
		} else {
			fmt.Fprintln(e.err, "parse ops: expected an array of operations, {\"ops\":[...]}, or a single {\"op\":...} object")
			return ExitUsage
		}
	}
	applyOpts, closeHost := timeline.ApplyServices(filepath.Dir(file))
	defer closeHost()
	next, notes, err := timeline.ApplyWithOptions(doc, ops, applyOpts)
	if err != nil {
		msg := err.Error()
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-apply@1", map[string]any{"ok": false, "error": msg, "revision": doc.Revision, "path": file})
		} else {
			fmt.Fprintln(e.err, "apply failed:", msg)
		}
		return ExitError
	}
	after := timeline.PrintTLML(next)
	diff := timeline.DiffLines(string(beforeBytes), after)
	written := false
	if !*dryRun {
		if err := os.WriteFile(file, []byte(after), info.Mode().Perm()); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		written = true
	}
	if *asJSON {
		payload := map[string]any{
			"ok":               true,
			"path":             file,
			"applied":          len(ops),
			"notes":            notes,
			"previousRevision": doc.Revision,
			"revision":         next.Revision,
			"dryRun":           *dryRun,
			"written":          written,
			"changed":          diff != "",
		}
		if diff != "" {
			payload["diff"] = diff
		}
		_ = writeJSON(e.out, "vivat.cli-timeline-apply@1", payload)
		return ExitOK
	}
	mode := "applied"
	if *dryRun {
		mode = "dry-run"
	}
	fmt.Fprintf(e.out, "%s %d op(s): revision %d → %d\n", mode, len(ops), doc.Revision, next.Revision)
	for _, n := range notes {
		fmt.Fprintf(e.out, "  %s\n", n)
	}
	if diff != "" {
		fmt.Fprint(e.out, diff)
	}
	if !written {
		fmt.Fprintln(e.out, "(dry-run: file not written)")
	}
	return ExitOK
}

func timelineStoryboard(e *env, args []string) int {
	fs := newFlagSet("timeline storyboard")
	every := fs.Float64("every", 1, "seconds between frames")
	start := fs.Float64("start", 0, "first frame time in seconds")
	end := fs.Float64("end", 0, "last frame time in seconds (0 = document duration)")
	columns := fs.Int("columns", 4, "grid columns")
	tileWidth := fs.Int("tile-width", 320, "longest edge of each tile in pixels")
	out := fs.String("out", "", "write the PNG sheet to this path")
	timeout := fs.Duration("timeout", 60*time.Second, "per-frame render timeout")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline storyboard <dir|index.tlml.html> [--every 1] [--start 0] [--end D] [--columns 4] [--tile-width 320] [--out sheet.png] [--json]")
		return ExitUsage
	}
	host, err := render.New()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	defer host.Close()
	res, err := timeline.Storyboard(context.Background(), host, timeline.StoryboardOptions{
		DocumentPath: rest[0], Every: *every, Start: *start, End: *end,
		Columns: *columns, TileWidth: *tileWidth, Timeout: *timeout,
	})
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-storyboard@1", map[string]any{"ok": false, "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, "storyboard failed:", err)
		}
		return ExitError
	}
	asset, aerr := assets.NewStore(config.Home()).PutBytes(res.Image, res.Mime, assets.Source{Kind: "render", JobID: ""})
	if aerr != nil {
		fmt.Fprintln(e.err, aerr)
		return ExitError
	}
	if *out != "" {
		if werr := os.WriteFile(*out, res.Image, 0o644); werr != nil {
			fmt.Fprintln(e.err, werr)
			return ExitError
		}
	}
	if *asJSON {
		payload := map[string]any{
			"ok":      true,
			"frames":  len(res.Times),
			"times":   res.Times,
			"columns": res.Columns,
			"width":   res.Width,
			"height":  res.Height,
			"mime":    res.Mime,
			"bytes":   len(res.Image),
			"asset":   asset,
			"out":     *out,
		}
		if len(res.Warnings) > 0 {
			payload["warnings"] = res.Warnings
		}
		_ = writeJSON(e.out, "vivat.cli-timeline-storyboard@1", payload)
		return ExitOK
	}
	fmt.Fprintf(e.out, "storyboard: %d frames %dx%d %s (%d bytes) → asset %s\n", len(res.Times), res.Width, res.Height, res.Mime, len(res.Image), asset.ID)
	for i, t := range res.Times {
		if i%res.Columns == 0 {
			fmt.Fprintf(e.out, "  t=%.2fs", t)
		} else {
			fmt.Fprintf(e.out, " %.2fs", t)
		}
		if i%res.Columns == res.Columns-1 || i == len(res.Times)-1 {
			fmt.Fprintln(e.out)
		}
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(e.err, "warning:", w)
	}
	return ExitOK
}

func timelineExport(e *env, args []string) int {
	fs := newFlagSet("timeline export")
	container := fs.String("container", "mp4", "output container: mp4 | webm | mp3")
	quality := fs.String("quality", "", "encoding quality: low | medium | high | very-high")
	videoBitrate := fs.Int("video-bitrate", 0, "video bitrate in bits per second (overrides quality)")
	audioOnly := fs.Bool("audio-only", false, "render audio only")
	out := fs.String("out", "", "write the exported file to this path")
	timeout := fs.Duration("timeout", 10*time.Minute, "whole export timeout")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline export <dir|index.tlml.html> [--container mp4|webm|mp3] [--quality high] [--video-bitrate N] [--audio-only] [--out film.mp4] [--timeout 10m] [--json]")
		return ExitUsage
	}
	host, err := render.New()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	defer host.Close()
	res, err := timeline.Export(context.Background(), host, timeline.ExportOptions{
		DocumentPath: rest[0], Container: *container, Quality: *quality,
		VideoBitrate: *videoBitrate, AudioOnly: *audioOnly, Timeout: *timeout,
	})
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-export@1", map[string]any{"ok": false, "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, "export failed:", err)
		}
		return ExitError
	}
	asset, aerr := assets.NewStore(config.Home()).PutBytes(res.Data, res.Mime, assets.Source{Kind: "render", JobID: ""})
	if aerr != nil {
		fmt.Fprintln(e.err, aerr)
		return ExitError
	}
	if *out != "" {
		if werr := os.WriteFile(*out, res.Data, 0o644); werr != nil {
			fmt.Fprintln(e.err, werr)
			return ExitError
		}
	}
	if *asJSON {
		payload := map[string]any{
			"ok":        true,
			"container": res.Container,
			"mime":      res.Mime,
			"bytes":     res.Bytes,
			"chunks":    res.Chunks,
			"duration":  res.Duration,
			"asset":     asset,
			"out":       *out,
		}
		_ = writeJSON(e.out, "vivat.cli-timeline-export@1", payload)
		return ExitOK
	}
	fmt.Fprintf(e.out, "export: %s %s (%d bytes, %d chunks) → asset %s\n", res.Container, res.Mime, res.Bytes, res.Chunks, asset.ID)
	return ExitOK
}

func timelineSnapshot(e *env, args []string) int {
	fs := newFlagSet("timeline snapshot")
	at := fs.Float64("at", 0, "timeline time in seconds")
	out := fs.String("out", "", "write the JPEG to this path")
	maxEdge := fs.Int("max-edge", 0, "cap the longest edge of the picture")
	timeout := fs.Duration("timeout", 60*time.Second, "render timeout")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline snapshot <dir|index.tlml.html> --at <seconds> [--out frame.jpg] [--max-edge N] [--json]")
		return ExitUsage
	}
	host, err := render.New()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	defer host.Close()
	res, err := timeline.Snapshot(context.Background(), host, timeline.SnapshotOptions{
		DocumentPath: rest[0], At: *at, MaxEdge: *maxEdge, Timeout: *timeout,
	})
	if err != nil {
		if *asJSON {
			payload := map[string]any{"ok": false, "error": err.Error()}
			if res != nil && len(res.Warnings) > 0 {
				payload["warnings"] = res.Warnings
			}
			_ = writeJSON(e.out, "vivat.cli-timeline-snapshot@1", payload)
		} else {
			fmt.Fprintln(e.err, "snapshot failed:", err)
		}
		return ExitError
	}
	mime := res.Mime
	if mime == "" {
		mime = "image/jpeg"
	}
	asset, aerr := assets.NewStore(config.Home()).PutBytes(res.Image, mime, assets.Source{Kind: "render", JobID: ""})
	if aerr != nil {
		fmt.Fprintln(e.err, aerr)
		return ExitError
	}
	if *out != "" {
		if werr := os.WriteFile(*out, res.Image, 0o644); werr != nil {
			fmt.Fprintln(e.err, werr)
			return ExitError
		}
	}
	if *asJSON {
		payload := map[string]any{
			"ok":     true,
			"at":     res.At,
			"width":  res.Width,
			"height": res.Height,
			"mime":   mime,
			"bytes":  len(res.Image),
			"asset":  asset,
			"out":    *out,
		}
		if len(res.Warnings) > 0 {
			payload["warnings"] = res.Warnings
		}
		_ = writeJSON(e.out, "vivat.cli-timeline-snapshot@1", payload)
		return ExitOK
	}
	fmt.Fprintf(e.out, "snapshot at %.2fs: %dx%d %s (%d bytes) → asset %s\n", res.At, res.Width, res.Height, mime, len(res.Image), asset.ID)
	for _, w := range res.Warnings {
		fmt.Fprintln(e.err, "warning:", w)
	}
	return ExitOK
}

var _ = errors.New
