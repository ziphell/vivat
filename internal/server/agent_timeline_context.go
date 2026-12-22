package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// agentVivatProject names the vivat project container in an agent context.
type agentVivatProject struct {
	Root            string `json:"root"`
	Name            string `json:"name,omitempty"`
	Manifest        string `json:"manifest,omitempty"`
	DefaultTimeline string `json:"default_timeline,omitempty"`
}

type agentVivatTimeline struct {
	ID       string `json:"id"`
	Title    string `json:"title,omitempty"`
	Path     string `json:"path,omitempty"`
	Revision int    `json:"revision"`
}

type agentVivatTimelineSummary struct {
	ID       string `json:"id"`
	Title    string `json:"title,omitempty"`
	Revision int    `json:"revision"`
}

// agentTimelineContext lets the WebUI NLE tell the built-in agent which
// timeline the person is looking at, at which revision and selection, and
// (inside a project) the project + sibling timelines.
type agentTimelineContext struct {
	Path           string                      `json:"path"`
	Revision       int                         `json:"revision"`
	Selection      map[string]any              `json:"selection,omitempty"`
	Playhead       *float64                    `json:"playhead,omitempty"`
	VivatProject   *agentVivatProject          `json:"vivat_project,omitempty"`
	VivatTimeline  *agentVivatTimeline         `json:"vivat_timeline,omitempty"`
	VivatTimelines []agentVivatTimelineSummary `json:"vivat_timelines,omitempty"`
}

// formatTimelineContext renders a compact prompt prefix. It returns "" when
// no timeline context was provided.
func formatTimelineContext(ctx *agentTimelineContext) string {
	if ctx == nil {
		return ""
	}
	path := strings.TrimSpace(ctx.Path)
	if ctx.VivatTimeline != nil && strings.TrimSpace(ctx.VivatTimeline.Path) != "" {
		path = strings.TrimSpace(ctx.VivatTimeline.Path)
	}
	if path == "" && ctx.VivatProject == nil {
		return ""
	}
	lines := make([]string, 0, 12)
	if ctx.VivatProject != nil && strings.TrimSpace(ctx.VivatProject.Root) != "" {
		lines = append(lines, "[Vivat project]")
		lines = append(lines, "root: "+strings.TrimSpace(ctx.VivatProject.Root))
		manifest := strings.TrimSpace(ctx.VivatProject.Manifest)
		if manifest == "" {
			manifest = "vivat.project.json"
		}
		lines = append(lines, "manifest: "+manifest)
		if name := strings.TrimSpace(ctx.VivatProject.Name); name != "" {
			lines = append(lines, "name: "+name)
		}
		if tl := ctx.VivatTimeline; tl != nil && strings.TrimSpace(tl.ID) != "" {
			label := strings.TrimSpace(tl.ID)
			if title := strings.TrimSpace(tl.Title); title != "" {
				label += fmt.Sprintf(" %q", title)
			}
			rev := tl.Revision
			if rev == 0 {
				rev = ctx.Revision
			}
			lines = append(lines, fmt.Sprintf("active timeline: %s (rev %d)", label, rev))
		}
		if len(ctx.VivatTimelines) > 0 {
			parts := make([]string, 0, len(ctx.VivatTimelines))
			for _, tl := range ctx.VivatTimelines {
				part := strings.TrimSpace(tl.ID)
				if title := strings.TrimSpace(tl.Title); title != "" {
					part += fmt.Sprintf(" %q", title)
				}
				part += fmt.Sprintf(" (rev %d)", tl.Revision)
				parts = append(parts, part)
			}
			lines = append(lines, "timelines: "+strings.Join(parts, "; "))
		}
		if notesPath, excerpt, truncated := projectNotesExcerpt(ctx.VivatProject.Root); notesPath != "" {
			lines = append(lines, "project notes: "+notesPath)
			if excerpt != "" {
				lines = append(lines, "project notes excerpt:")
				lines = append(lines, excerpt)
				if truncated {
					lines = append(lines, "(truncated)")
				}
			}
		}
	} else {
		lines = append(lines, "[Timeline context]")
		lines = append(lines, "path: "+path)
		lines = append(lines, fmt.Sprintf("revision: %d", ctx.Revision))
	}
	if sel := formatTimelineSelection(ctx.Selection); sel != "" {
		lines = append(lines, "selected: "+sel)
	}
	if ctx.Playhead != nil {
		lines = append(lines, fmt.Sprintf("playhead: %.2fs", *ctx.Playhead))
	}
	if ctx.VivatProject != nil {
		if name := strings.TrimSpace(ctx.VivatProject.Name); name != "" {
			lines = append(lines, fmt.Sprintf("Use vivat_project and vivat_timeline with project %q and timeline ids (never the folder path as project); pass expected_revision or re-read state on revision conflict.", name))
		} else {
			lines = append(lines, "Use vivat_project and vivat_timeline with the project name/id and timeline ids (never the folder path as project); pass expected_revision or re-read state on revision conflict.")
		}
	} else {
		lines = append(lines, "Use vivat_timeline with this path; pass expected_revision or re-read state on revision conflict.")
	}
	return strings.Join(lines, "\n")
}

const maxProjectNotesBytes = 2400

// projectNotesExcerpt returns the path and a bounded excerpt of
// <project>/notes/MEMORY.md when that file exists.
func projectNotesExcerpt(root string) (path, excerpt string, truncated bool) {
	root = strings.TrimSpace(root)
	if root == "" {
		return "", "", false
	}
	path = filepath.Join(root, "notes", "MEMORY.md")
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return "", "", false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return path, "", false
	}
	text := strings.TrimSpace(string(data))
	if len(text) <= maxProjectNotesBytes {
		return path, text, false
	}
	cut := maxProjectNotesBytes
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return path, strings.TrimSpace(text[:cut]) + "…", true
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
