package timeline

import (
	"encoding/json"
	"testing"

	"github.com/vivat-ai/vivat/internal/subtitles"
)

// clone() is a deep struct copy (no JSON round trip): it serializes exactly
// like the original and shares no slice / map / pointer storage with it.
func TestDocumentCloneIsDeepAndJSONEquivalent(t *testing.T) {
	vol := 0.8
	op := 0.5
	doc := &Document{
		Width: 1080, Height: 1920, FPS: 30, Revision: 2,
		Tracks: []Track{
			{
				ID: "v1", Kind: "video",
				Clips: []Clip{{
					ID: "c1", Src: "a.mp4", At: 0, For: 4,
					Takes:     []string{"take1"},
					Markers:   []ClipMarker{{ID: "m1", Time: 1, Name: "beat"}},
					Volume:    &vol,
					Fade:      &Fade{FadeIn: 0.5, FadeOut: 0.25},
					Keyframes: []map[string]any{{"at": 1.0, "scale": 1.2}},
				}},
			},
			{
				ID: "tx", Kind: "text",
				Style: map[string]any{"font": "Noto Sans", "size": 32},
				Overlays: []Overlay{{
					ID: "o1", Kind: "motion", At: 0, For: 3, ComponentID: "builtin/bar-chart",
					Opacity: &op,
					Params:  map[string]any{"label": "目标", "value": 78, "nested": map[string]any{"x": 1}},
					Style:   map[string]any{"accent": "#22c55e"},
				}},
			},
		},
		Markers: []Marker{{ID: "mk1", At: 1.5, Name: "beat"}},
		Masks:   []Mask{{ID: "mask1", ClipID: "c1", Shape: "polygon", Points: []MaskPoint{{X: 0.1, Y: 0.2}}}},
	}
	before, _ := json.Marshal(doc)
	c := doc.clone()
	after, _ := json.Marshal(c)
	if string(before) != string(after) {
		t.Fatalf("clone JSON differs from the original:\n%s\n%s", before, after)
	}
	if c == doc || &c.Tracks[0] == &doc.Tracks[0] {
		t.Fatal("clone shares the document or track slice")
	}

	// Mutate every kind of nested storage on the clone; the original must not move.
	c.Tracks[0].Clips[0].Takes = append(c.Tracks[0].Clips[0].Takes, "t2")
	*c.Tracks[0].Clips[0].Volume = 0.1
	c.Tracks[0].Clips[0].Fade.FadeIn = 9
	c.Tracks[0].Clips[0].Keyframes[0]["scale"] = 2.0
	c.Tracks[0].Clips[0].Markers[0].Name = "MUTATED"
	c.Tracks[1].Style["font"] = "MUTATED"
	*c.Tracks[1].Overlays[0].Opacity = 0.9
	params := c.Tracks[1].Overlays[0].Params
	params["value"] = 0
	params["nested"].(map[string]any)["x"] = 99
	c.Markers[0].Name = "MUTATED"
	c.Masks[0].Points[0].X = 0.9

	again, _ := json.Marshal(doc)
	if string(again) != string(before) {
		t.Fatalf("mutating the clone changed the original:\n%s\n%s", again, before)
	}
}

// Apply / ImportCues build on a clone and leave the caller's document untouched.
func TestApplyAndImportCuesLeaveInputUntouched(t *testing.T) {
	doc := srtTestDoc()
	before, _ := json.Marshal(doc)
	next, _, err := Apply(doc, []Op{{"op": "add_track", "kind": "text", "id": "tx"}})
	if err != nil {
		t.Fatal(err)
	}
	if after, _ := json.Marshal(doc); string(after) != string(before) {
		t.Fatalf("Apply mutated its input:\n%s\n%s", before, after)
	}
	next.Tracks[0].Clips[0].Src = "MUTATED"
	if doc.Tracks[0].Clips[0].Src != "asset_abc" {
		t.Fatal("Apply result shares clip storage with the input")
	}

	imported, _, err := ImportCues(doc, []subtitles.Cue{{StartMs: 100, EndMs: 900, Text: "你好\n世界"}}, ImportCuesOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if after, _ := json.Marshal(doc); string(after) != string(before) {
		t.Fatalf("ImportCues mutated its input:\n%s\n%s", before, after)
	}
	imported.Tracks[0].Clips[0].Src = "MUTATED"
	if doc.Tracks[0].Clips[0].Src != "asset_abc" {
		t.Fatal("ImportCues result shares clip storage with the input")
	}
}
