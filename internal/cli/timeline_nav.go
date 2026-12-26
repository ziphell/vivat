package cli

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/vivat-ai/vivat/internal/timeline"
)

const timelineNavUsage = `usage: vivat timeline read <dir|index.tlml.html> <id> [--json]
       vivat timeline grep <dir|index.tlml.html> <pattern> [--what clip|overlay|marker|track] [--case-sensitive] [--limit N] [--json]
       vivat timeline at <dir|index.tlml.html> <seconds> [--json]
       vivat timeline refs <dir|index.tlml.html> <id|asset|src> [--json]

navigation for agents on a timeline: state is the index (narrow it with --track/--kind/--from/--to/
--limit/--no-text); read shows one clip / overlay / track / marker in full (transform, crop,
opacity, effect, keyframes, style, box, animation, … — what the summary leaves out) with
prev/next in its track; grep searches overlay text, sources, generation payloads and marker
names; at lists what plays at a time (offset, remaining, clip sourceAt); refs finds where a
clip/overlay id, asset or source path is used.`

func timelineFieldEmpty(v any) bool {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return true
	}
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface:
		return rv.IsNil()
	case reflect.String, reflect.Slice, reflect.Map:
		return rv.Len() == 0
	case reflect.Bool:
		return !rv.Bool()
	case reflect.Float32, reflect.Float64:
		return rv.Float() == 0
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int() == 0
	case reflect.Struct:
		return rv.IsZero()
	}
	return false
}

func timelinePrintFields(e *env, fields [][2]any) {
	for _, f := range fields {
		v := f[1]
		if timelineFieldEmpty(v) {
			continue
		}
		if s, ok := v.(string); ok {
			fmt.Fprintf(e.out, "  %s: %s\n", f[0], s)
			continue
		}
		if b, err := json.Marshal(v); err == nil {
			fmt.Fprintf(e.out, "  %s: %s\n", f[0], b)
		}
	}
}

func timelineRead(e *env, args []string) int {
	fs := newFlagSet("timeline read")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 2 {
		fmt.Fprintln(e.err, timelineNavUsage)
		return ExitUsage
	}
	doc, _, lerr := timeline.Load(rest[0])
	if lerr != nil {
		fmt.Fprintln(e.err, lerr)
		return ExitError
	}
	view, rerr := timeline.ReadEntity(doc, rest[1])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-read@1", map[string]any{"ok": true, "result": view})
		return ExitOK
	}
	switch view.Kind {
	case "clip":
		c := view.Clip
		head := fmt.Sprintf("clip %s · track %d", c.ID, view.Track)
		if view.TrackID != "" {
			head += " (" + view.TrackID + ", " + view.TrackKind + ")"
		} else {
			head += " (" + view.TrackKind + ")"
		}
		head += fmt.Sprintf(" · at %gs for %gs", c.At, c.For)
		if c.In > 0 {
			head += fmt.Sprintf(" in %gs", c.In)
		}
		if view.Prev != "" || view.Next != "" {
			head += fmt.Sprintf(" · prev %s · next %s", orDash(view.Prev), orDash(view.Next))
		}
		fmt.Fprintln(e.out, head)
		timelinePrintFields(e, [][2]any{
			{"src", c.Src}, {"takes", c.Takes}, {"speed", c.Speed}, {"freeze", c.Freeze},
			{"volume", c.Volume}, {"muted", c.Muted}, {"fade", c.Fade},
			{"blendMode", c.BlendMode}, {"opacity", c.Opacity},
			{"transform", c.Transform}, {"crop", c.Crop}, {"effect", c.Effect},
			{"audioEffect", c.AudioEffect}, {"transition", c.Transition}, {"audioTransition", c.AudioTransition},
			{"keyframes", c.Keyframes}, {"automation", c.Automation}, {"ducking", c.Ducking},
			{"generation", c.Generation}, {"markers", c.Markers},
		})
	case "overlay":
		o := view.Overlay
		head := fmt.Sprintf("overlay %s (%s) · track %d", o.ID, o.Kind, view.Track)
		if view.TrackID != "" {
			head += " (" + view.TrackID + ", " + view.TrackKind + ")"
		} else {
			head += " (" + view.TrackKind + ")"
		}
		head += fmt.Sprintf(" · at %gs for %gs", o.At, o.For)
		if o.In > 0 {
			head += fmt.Sprintf(" in %gs", o.In)
		}
		if view.Prev != "" || view.Next != "" {
			head += fmt.Sprintf(" · prev %s · next %s", orDash(view.Prev), orDash(view.Next))
		}
		fmt.Fprintln(e.out, head)
		timelinePrintFields(e, [][2]any{
			{"text", o.Text}, {"src", o.Src}, {"preset", o.Preset}, {"box", o.Box}, {"style", o.Style},
			{"opacity", o.Opacity}, {"blendMode", o.BlendMode}, {"volume", o.Volume}, {"muted", o.Muted},
			{"animation", o.Animation}, {"keyframes", o.Keyframes}, {"frame", o.Frame},
			{"componentId", o.ComponentID}, {"params", o.Params},
			{"shape", o.Shape}, {"fill", o.Fill}, {"gradient", o.Gradient}, {"stroke", o.Stroke},
			{"radius", o.Radius}, {"rotate", o.Rotate},
		})
	case "track":
		ti := view.TrackInfo
		head := fmt.Sprintf("track %d (%s)", view.Track, ti.Kind)
		if ti.ID != "" {
			head += " · id " + ti.ID
		}
		head += fmt.Sprintf(" · clips=%d overlays=%d", ti.Clips, ti.Overlays)
		fmt.Fprintln(e.out, head)
		timelinePrintFields(e, [][2]any{
			{"language", ti.Language}, {"style", ti.Style}, {"hidden", ti.Hidden}, {"muted", ti.Muted},
			{"solo", ti.Solo}, {"locked", ti.Locked}, {"volume", ti.Volume}, {"fade", ti.Fade},
		})
	case "marker":
		m := view.Marker
		fmt.Fprintf(e.out, "marker %s · at %gs", m.ID, m.At)
		if m.Name != "" {
			fmt.Fprintf(e.out, " · %q", m.Name)
		}
		fmt.Fprintln(e.out)
	}
	return ExitOK
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func timelineGrep(e *env, args []string) int {
	fs := newFlagSet("timeline grep")
	what := fs.String("what", "", "only this entity kind: clip | overlay | marker | track (default all)")
	caseSensitive := fs.Bool("case-sensitive", false, "case-sensitive match")
	limit := fs.Int("limit", 50, "maximum matches to return (max 500)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 2 {
		fmt.Fprintln(e.err, timelineNavUsage)
		return ExitUsage
	}
	doc, _, lerr := timeline.Load(rest[0])
	if lerr != nil {
		fmt.Fprintln(e.err, lerr)
		return ExitError
	}
	res, gerr := timeline.GrepTimeline(doc, timeline.TimelineGrepOptions{
		Pattern: rest[1], Kind: *what, CaseSensitive: *caseSensitive, Limit: *limit,
	})
	if gerr != nil {
		fmt.Fprintln(e.err, gerr)
		return ExitUsage
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-grep@1", map[string]any{"ok": true, "result": res})
		return ExitOK
	}
	for _, m := range res.Matches {
		loc := fmt.Sprintf("track %d", m.Track)
		if m.TrackKind != "" {
			loc += " " + m.TrackKind
		}
		if m.At > 0 || m.For > 0 {
			loc += fmt.Sprintf(" @%.2fs", m.At)
		}
		field := m.Kind
		if m.Field != "" {
			field += "." + m.Field
		}
		fmt.Fprintf(e.out, "%-16s %-10s %-22s %s\n", field, m.ID, loc, m.Snippet)
	}
	if res.Total == 0 {
		fmt.Fprintf(e.out, "no match for %q\n", res.Pattern)
		return ExitOK
	}
	if res.Truncated {
		fmt.Fprintf(e.out, "%d of %d matches shown (use --limit or --what to narrow)\n", res.Returned, res.Total)
	} else {
		fmt.Fprintf(e.out, "%d match(es)\n", res.Total)
	}
	return ExitOK
}

func timelineAt(e *env, args []string) int {
	fs := newFlagSet("timeline at")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 2 {
		fmt.Fprintln(e.err, timelineNavUsage)
		return ExitUsage
	}
	t, perr := strconv.ParseFloat(strings.TrimSpace(rest[1]), 64)
	if perr != nil {
		fmt.Fprintf(e.err, "time must be a number of seconds (got %q)\n", rest[1])
		return ExitUsage
	}
	doc, _, lerr := timeline.Load(rest[0])
	if lerr != nil {
		fmt.Fprintln(e.err, lerr)
		return ExitError
	}
	res, aerr := timeline.ItemsAt(doc, t)
	if aerr != nil {
		fmt.Fprintln(e.err, aerr)
		return ExitUsage
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-at@1", map[string]any{"ok": true, "result": res})
		return ExitOK
	}
	fmt.Fprintf(e.out, "at %.3fs · %d item(s)\n", res.Time, len(res.Items))
	for _, it := range res.Items {
		line := fmt.Sprintf("  track %d %-9s %-7s %-10s at=%gs for=%gs offset=%gs remaining=%gs", it.Track, it.TrackKind, it.Kind, it.ID, it.At, it.For, it.Offset, it.Remaining)
		if it.Kind == "clip" {
			line += fmt.Sprintf(" sourceAt=%gs src=%s", it.SourceAt, it.Src)
		} else if it.Src != "" {
			line += " src=" + it.Src
		}
		if it.Text != "" {
			line += fmt.Sprintf(" %q", it.Text)
		}
		fmt.Fprintln(e.out, line)
	}
	return ExitOK
}

func timelineRefs(e *env, args []string) int {
	fs := newFlagSet("timeline refs")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 2 {
		fmt.Fprintln(e.err, timelineNavUsage)
		return ExitUsage
	}
	doc, _, lerr := timeline.Load(rest[0])
	if lerr != nil {
		fmt.Fprintln(e.err, lerr)
		return ExitError
	}
	res, rerr := timeline.BuildTimelineRefs(doc, rest[1])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitUsage
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-refs@1", map[string]any{"ok": true, "result": res})
		return ExitOK
	}
	fmt.Fprintf(e.out, "refs for %s (%s) · %d ref(s)\n", res.Target, res.Matched, len(res.Refs))
	for _, r := range res.Refs {
		line := fmt.Sprintf("  %-8s %s", r.Kind, r.ID)
		if r.Kind == "clip" || r.Kind == "overlay" {
			line += fmt.Sprintf(" · track %d", r.Track)
			if r.TrackKind != "" {
				line += " " + r.TrackKind
			}
			line += fmt.Sprintf(" · at %gs for %gs", r.At, r.For)
			if r.Src != "" {
				line += " · " + r.Src
			}
		} else if r.Kind == "marker" && r.At > 0 {
			line += fmt.Sprintf(" · at %gs", r.At)
		}
		fmt.Fprintln(e.out, line)
	}
	return ExitOK
}
