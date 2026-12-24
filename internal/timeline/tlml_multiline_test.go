package timeline

import (
	"strings"
	"testing"
)

func TestTLMLMultilineAttrRoundTrip(t *testing.T) {
	multiline := "一季度|128\n二季度|186\n三季度|242\n四季度|310"
	doc := &Document{
		Width: 1080, Height: 1920, FPS: 30, Revision: 1,
		Tracks: []Track{{
			Kind: "graphics",
			Overlays: []Overlay{{
				ID: "chart", Kind: "motion", ComponentID: "builtin/bar-chart", At: 0, For: 4,
				Params: map[string]any{"title": "A & B <\"quoted\">", "data": multiline},
			}},
		}},
	}
	printed := PrintTLML(doc)
	if strings.Contains(printed, "\n    二季度") || strings.Contains(printed, "\n    三季度") {
		t.Fatalf("multiline attribute value got serializer indentation inserted:\n%s", printed)
	}
	if !strings.Contains(printed, "&#10;") {
		t.Fatalf("expected newlines encoded as &#10; in TLML:\n%s", printed)
	}
	parsed, _, err := ParseTLML(printed)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parsed.Tracks) != 1 || len(parsed.Tracks[0].Overlays) != 1 {
		t.Fatalf("parsed document = %+v", parsed)
	}
	got := parsed.Tracks[0].Overlays[0].Params
	if got["data"] != multiline {
		t.Fatalf("multiline param = %q, want %q", got["data"], multiline)
	}
	if got["title"] != `A & B <"quoted">` {
		t.Fatalf("title param = %q", got["title"])
	}
}
