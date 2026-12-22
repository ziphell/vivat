package server

import (
	"fmt"
	"strings"
)

// agentTimelineContext lets the WebUI NLE tell the built-in agent which
// timeline the person is looking at, at which revision and selection.
type agentTimelineContext struct {
	Path      string         `json:"path"`
	Revision  int            `json:"revision"`
	Selection map[string]any `json:"selection,omitempty"`
	Playhead  *float64       `json:"playhead,omitempty"`
}

// formatTimelineContext renders a compact prompt prefix. It returns "" when
// no timeline context was provided.
func formatTimelineContext(ctx *agentTimelineContext) string {
	if ctx == nil || strings.TrimSpace(ctx.Path) == "" {
		return ""
	}
	lines := []string{
		"[Timeline context]",
		"path: " + strings.TrimSpace(ctx.Path),
		fmt.Sprintf("revision: %d", ctx.Revision),
	}
	if sel := formatTimelineSelection(ctx.Selection); sel != "" {
		lines = append(lines, "selected: "+sel)
	}
	if ctx.Playhead != nil {
		lines = append(lines, fmt.Sprintf("playhead: %.2fs", *ctx.Playhead))
	}
	lines = append(lines,
		"Use vivat_timeline with this path; pass expected_revision or re-read state on revision conflict.",
	)
	return strings.Join(lines, "\n")
}

func formatTimelineSelection(selection map[string]any) string {
	if len(selection) == 0 {
		return ""
	}
	text := func(key string) string {
		if v, ok := selection[key]; ok {
			if s, ok := v.(string); ok {
				return strings.TrimSpace(s)
			}
			if v != nil {
				return fmt.Sprint(v)
			}
		}
		return ""
	}
	kind := text("type")
	if kind == "" {
		kind = text("kind")
	}
	id := text("id")
	trackID := text("trackId")
	if trackID == "" {
		trackID = text("track")
	}
	var out string
	switch {
	case kind != "" && id != "":
		out = kind + " " + id
	case id != "":
		out = id
	case kind != "":
		out = kind
	default:
		return ""
	}
	if trackID != "" {
		out += " on track " + trackID
	}
	if name := text("text"); name != "" {
		out += " (" + name + ")"
	}
	return out
}
