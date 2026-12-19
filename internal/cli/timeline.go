package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func cmdTimeline(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat timeline state <timeline.json> | snapshot <timeline.json> --at <seconds> [--out frame.jpg] [--max-edge N]")
		return ExitUsage
	}
	switch args[0] {
	case "state":
		return timelineState(e, args[1:])
	case "snapshot", "shot":
		return timelineSnapshot(e, args[1:])
	default:
		fmt.Fprintf(e.err, "unknown timeline subcommand %q\n", args[0])
		return ExitUsage
	}
}

func timelineState(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline state <timeline.json> [--json]")
		return ExitUsage
	}
	doc, err := timeline.Load(rest[0])
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	type trackSummary struct {
		Kind     string `json:"kind"`
		Clips    int    `json:"clips"`
		Overlays int    `json:"overlays"`
		Hidden   bool   `json:"hidden,omitempty"`
	}
	tracks := make([]trackSummary, 0, len(doc.Tracks))
	clips, overlays := 0, 0
	for _, t := range doc.Tracks {
		tracks = append(tracks, trackSummary{Kind: t.Kind, Clips: len(t.Clips), Overlays: len(t.Overlays), Hidden: t.Hidden})
		clips += len(t.Clips)
		overlays += len(t.Overlays)
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-state@1", map[string]any{
			"width":    doc.Width,
			"height":   doc.Height,
			"fps":      doc.FPS,
			"revision": doc.Revision,
			"duration": doc.Duration(),
			"clips":    clips,
			"overlays": overlays,
			"tracks":   tracks,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "%dx%d @%vfps  duration %.2fs  revision %d\n", doc.Width, doc.Height, doc.FPS, doc.Duration(), doc.Revision)
	for _, t := range tracks {
		fmt.Fprintf(e.out, "  track %-9s clips=%d overlays=%d hidden=%v\n", t.Kind, t.Clips, t.Overlays, t.Hidden)
	}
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
		fmt.Fprintln(e.err, "usage: vivat timeline snapshot <timeline.json> --at <seconds> [--out frame.jpg] [--max-edge N] [--json]")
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

var _ = json.Marshal
