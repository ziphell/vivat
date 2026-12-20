package timeline

import (
	"math"
	"strings"
	"testing"
)

func TestSnapAndQuantizeDocument(t *testing.T) {
	if got := SnapToFrame(0.25, 30); math.Abs(got-8.0/30) > 1e-9 {
		t.Fatalf("half-frame snap = %v, want 8/30", got)
	}
	doc := &Document{
		Width: 100, Height: 100, FPS: 30,
		Markers: []Marker{{ID: "m", At: 0.51}},
		Masks:   []Mask{{ID: "mask", ClipID: "c1", Keyframes: []map[string]any{{"time": 0.01}, {"time": 0.04}}}},
		Tracks: []Track{{Kind: "video", Clips: []Clip{{
			ID: "c1", Src: "a.mp4", At: 0.11, For: 0.11, In: 0.13,
			Keyframes:  []map[string]any{{"time": 0.011, "transform": map[string]any{"x": 0.9}}, {"time": 0.012, "transform": map[string]any{"x": 0.1}}},
			Automation: []VolumePoint{{Time: 0.02, Value: 0.5}},
			Transition: map[string]any{"kind": "crossfade", "duration": 0.04},
		}}}, {Kind: "caption", Overlays: []Overlay{{ID: "o1", Kind: "caption", Text: "x", At: 0.11, For: 0.11}}}},
	}
	q := QuantizeDocument(doc)
	c := q.Tracks[0].Clips[0]
	if math.Abs(c.At-0.1) > 1e-9 || math.Abs(c.For-0.1) > 1e-9 {
		t.Fatalf("clip at/for = %v/%v, want 0.1/0.1", c.At, c.For)
	}
	if c.In != 0.13 {
		t.Fatalf("source in must stay untouched, got %v", c.In)
	}
	if len(c.Keyframes) != 1 || c.Keyframes[0]["transform"].(map[string]any)["x"] != 0.1 {
		t.Fatalf("keyframes = %+v (later point wins on the same frame)", c.Keyframes)
	}
	if len(c.Automation) != 1 || math.Abs(c.Automation[0].Time-1.0/30) > 1e-9 {
		t.Fatalf("automation = %+v", c.Automation)
	}
	if math.Abs(toFloat(c.Transition["duration"])-1.0/30) > 1e-9 {
		t.Fatalf("transition duration = %v", c.Transition["duration"])
	}
	if ov := q.Tracks[1].Overlays[0]; math.Abs(ov.At-0.1) > 1e-9 || math.Abs(ov.For-0.1) > 1e-9 {
		t.Fatalf("overlay = %v/%v", ov.At, ov.For)
	}
	if math.Abs(q.Markers[0].At-0.5) > 1e-9 {
		t.Fatalf("marker = %v", q.Markers[0].At)
	}
	if math.Abs(toFloat(q.Masks[0].Keyframes[0]["time"])-0.0) > 1e-9 || math.Abs(toFloat(q.Masks[0].Keyframes[1]["time"])-1.0/30) > 1e-9 {
		t.Fatalf("mask keyframes = %+v", q.Masks[0].Keyframes)
	}
	// idempotent + original untouched
	if again := PrintTLML(QuantizeDocument(q)); again != PrintTLML(q) {
		t.Fatalf("quantize not idempotent:\n%s\n---\n%s", PrintTLML(q), again)
	}
	if doc.Tracks[0].Clips[0].At != 0.11 {
		t.Fatal("original doc mutated")
	}
}

func TestTimelineFidelityReport(t *testing.T) {
	doc := &Document{
		Width: 1920, Height: 1080, FPS: 30,
		Markers: []Marker{{ID: "m", At: 1}},
		Masks:   []Mask{{ID: "mask", ClipID: "c1", Shape: "ellipse", Opacity: 1}},
		Tracks: []Track{
			{Kind: "video", Name: "Main", Clips: []Clip{{
				ID: "c1", Src: "a.mp4", At: 0, For: 4, Volume: f64p(0.5),
				Transform: map[string]any{"x": 0.1}, Effect: map[string]any{"preset": "cinema"},
				Transition: map[string]any{"kind": "crossfade", "duration": 0.4},
				Markers:    []ClipMarker{{ID: "cm", Time: 1}},
			}}},
			{Kind: "caption", Overlays: []Overlay{{ID: "o1", Kind: "caption", Text: "你好", At: 0, For: 1, Style: map[string]any{"typesetting": "vertical"}}}},
		},
	}
	report := TimelineFidelity(doc)
	byFeature := map[string]FidelityFeature{}
	for _, f := range report.Features {
		byFeature[f.Feature] = f
	}
	if byFeature["track names"].Count != 1 || byFeature["track names"].How != "native" {
		t.Fatalf("track names = %+v", byFeature["track names"])
	}
	if byFeature["clip sources"].Count != 1 || byFeature["clip sources"].How != "native" {
		t.Fatalf("clip sources = %+v", byFeature["clip sources"])
	}
	if byFeature["effects / grades"].Count != 1 || byFeature["effects / grades"].How != "opaque" {
		t.Fatalf("effects = %+v", byFeature["effects / grades"])
	}
	if byFeature["transitions"].How != "approximable" || byFeature["audio level / mute / fades / automation / ducking / tone"].Count != 1 {
		t.Fatalf("feature classification = %+v", byFeature)
	}
	if byFeature["vertical typesetting"].Count != 1 || byFeature["masks"].Count != 1 || byFeature["markers"].Count != 1 || byFeature["clip markers"].Count != 1 {
		t.Fatalf("feature counts = %+v", byFeature)
	}
	if report.Total != report.Native+report.Approximable+report.Opaque || report.Opaque == 0 || report.Native == 0 {
		t.Fatalf("totals = %+v", report)
	}
	text := FormatFidelity(report)
	if !strings.HasPrefix(text, "Fidelity — ") || !strings.Contains(text, "[opaque] effects / grades ×1") {
		t.Fatalf("format = %s", text)
	}
}
