package timeline

import (
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func overlayDoc() *Document {
	return &Document{
		Width: 1080, Height: 1920, FPS: 30, Revision: 1,
		Tracks: []Track{{
			ID: "text-1", Kind: "text",
			Overlays: []Overlay{{
				ID: "ov-1", Kind: "title", Text: "旧标题", At: 0, For: 2,
				Box:   &Box{X: 0.1, Y: 0.1, W: 0.5, H: 0.2},
				Style: map[string]any{"fontSize": 48.0},
			}},
		}},
	}
}

// update_overlay accepts the documented change{...} patch: box and style edits
// must actually land in the document.
func TestUpdateOverlayChangePatchApplies(t *testing.T) {
	doc := overlayDoc()
	next, _, err := Apply(doc, []Op{{
		"op": "update_overlay", "id": "ov-1",
		"change": map[string]any{
			"box":   map[string]any{"x": 0.04, "y": 0.032, "w": 0.92, "h": 0.125},
			"style": map[string]any{"fontSize": 96.0},
			"text":  "新标题",
			"at":    0.5,
		},
	}})
	if err != nil {
		t.Fatalf("update_overlay change: %v", err)
	}
	ov := next.Tracks[0].Overlays[0]
	if ov.Text != "新标题" || ov.At != 0.5 || ov.Box == nil || math.Abs(ov.Box.W-0.92) > 1e-9 || ov.Box.X != 0.04 {
		t.Fatalf("overlay after change = %+v box=%+v", ov, ov.Box)
	}
	if got, _ := ov.Style["fontSize"].(float64); got != 96 {
		t.Fatalf("style.fontSize = %v, want 96", ov.Style["fontSize"])
	}
}

// start/duration are accepted as aliases of at/for inside change{...}.
func TestUpdateOverlayAliasesAndUnknownField(t *testing.T) {
	doc := overlayDoc()
	next, _, err := Apply(doc, []Op{{
		"op": "update_overlay", "id": "ov-1",
		"change": map[string]any{"start": 1.0, "duration": 3.0},
	}})
	if err != nil {
		t.Fatalf("alias change: %v", err)
	}
	if ov := next.Tracks[0].Overlays[0]; ov.At != 1.0 || ov.For != 3.0 {
		t.Fatalf("aliases not applied: at=%v for=%v", ov.At, ov.For)
	}
	if _, _, err := Apply(doc, []Op{{"op": "update_overlay", "id": "ov-1", "change": map[string]any{"boxs": map[string]any{"x": 0}}}}); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("unknown field err = %v", err)
	}
	// Setting values that already match is refused instead of reporting applied.
	if _, _, err := Apply(doc, []Op{{"op": "update_overlay", "id": "ov-1", "change": map[string]any{"text": "旧标题"}}}); err == nil || !strings.Contains(err.Error(), "no field changed") {
		t.Fatalf("no-op err = %v", err)
	}
	// A whole batch that changes nothing is refused as well (no revision bump).
	if _, _, err := Apply(doc, []Op{{"op": "update_overlay", "id": "ov-1", "text": "旧标题"}}); err == nil || !strings.Contains(err.Error(), "no field changed") {
		t.Fatalf("no-op batch err = %v", err)
	}
}

// state echoes transition, effect, masks and keyframes instead of null.
func TestSummaryEchoesTransitionEffectMasks(t *testing.T) {
	doc := &Document{
		Width: 1080, Height: 1920, FPS: 30, Revision: 3,
		Tracks: []Track{{
			ID: "video-1", Kind: "video",
			Clips: []Clip{
				{ID: "a", Src: "a.mp4", At: 0, For: 2},
				{ID: "b", Src: "b.mp4", At: 2, For: 2, Transition: map[string]any{"kind": "wipe-left", "duration": 0.3},
					Effect: map[string]any{"key": map[string]any{"color": "#008549", "similarity": 0.18}}},
			},
		}},
		Masks: []Mask{{ID: "mask-1", ClipID: "b", Shape: "rectangle", X: 0, Y: 0, W: 1, H: 0.9, Combine: "subtract"}},
	}
	s := doc.Summary()
	if s.Masks == nil || len(s.Masks) != 1 || s.Masks[0].ID != "mask-1" {
		t.Fatalf("summary.masks = %+v", s.Masks)
	}
	var b ClipSummary
	for _, c := range s.Clips {
		if c.ID == "b" {
			b = c
		}
	}
	if b.Transition == nil || b.Transition["kind"] != "wipe-left" || b.Effect == nil || len(b.Masks) != 1 {
		t.Fatalf("clip b summary lacks fields: %+v", b)
	}
	raw, _ := json.Marshal(s)
	if strings.Contains(string(raw), `"masks":null`) {
		t.Fatalf("state JSON has null masks: %s", raw)
	}
}

// Quantization snaps a shared cut as one edge: touching clips never overlap by
// a frame after apply.
func TestQuantizeKeepsTouchingClipsJoined(t *testing.T) {
	// 2.77s and 3.12s don't sit on 30fps frames: before the fix independent
	// rounding pushed the first clip's end past the second clip's start.
	doc := &Document{
		Width: 1080, Height: 1920, FPS: 30, Revision: 1,
		Tracks: []Track{{
			ID: "video-1", Kind: "video",
			Clips: []Clip{
				{ID: "c1", Src: "a.mp4", At: 0.5, For: 2.27},
				{ID: "c2", Src: "b.mp4", At: 2.77, For: 0.35},
				{ID: "c3", Src: "c.mp4", At: 3.12, For: 0.88},
			},
		}},
	}
	q := QuantizeDocument(doc)
	clips := q.Tracks[0].Clips
	for i := 1; i < len(clips); i++ {
		prevEnd := clips[i-1].At + clips[i-1].For
		if clips[i].At < prevEnd-1e-6 {
			t.Fatalf("clip %s starts %.6f before %s ends %.6f", clips[i].ID, clips[i].At, clips[i-1].ID, prevEnd)
		}
		if math.Abs(clips[i].At-prevEnd) > 1e-6 {
			t.Fatalf("touching clips drifted apart: gap %.6f", clips[i].At-prevEnd)
		}
	}
}

// Overlap warnings state the overlap in frames and seconds.
func TestCheckOverlapReportsFrames(t *testing.T) {
	doc := &Document{
		Width: 64, Height: 64, FPS: 30, Revision: 1,
		Tracks: []Track{{
			ID: "video-1", Kind: "video",
			Clips: []Clip{
				{ID: "c1", Src: "a.mp4", At: 0, For: 2},
				{ID: "c2", Src: "b.mp4", At: 2 - 1.0/30.0, For: 1},
			},
		}},
	}
	file := filepath.Join(t.TempDir(), DefaultSourceFile)
	if err := os.WriteFile(file, []byte(PrintTLML(doc)), 0o644); err != nil {
		t.Fatal(err)
	}
	report := CheckFile(file)
	found := false
	for _, issue := range report.Issues {
		if issue.Code == "clip-overlap" {
			found = true
			if !strings.Contains(issue.Message, "1 frame") || !strings.Contains(issue.Message, "0.033s") {
				t.Fatalf("overlap message lacks frame count: %s", issue.Message)
			}
		}
	}
	if !found {
		t.Fatalf("no clip-overlap issue in %+v", report.Issues)
	}
}

// Beat analysis reports continuous strengths, a low-confidence warning and
// coarse energy sections with drop times on a synthetic loud section.
func TestBeatsStrengthWarningAndSections(t *testing.T) {
	// 8 seconds at 50ms buckets: quiet 0-2s, rising 2-3s, loud 3-7s, quiet 7-8s.
	step := 0.05
	count := int(8 / step)
	levels := make([]float64, count)
	for i := range levels {
		at := float64(i) * step
		amp := 0.1
		switch {
		case at >= 7:
			amp = 0.15
		case at >= 3:
			amp = 1.0
		case at >= 2:
			amp = 0.4
		}
		// accent every 0.5s (120 bpm)
		phase := math.Mod(at, 0.5)
		if phase < step/2 {
			amp *= 1.0
		} else {
			amp *= 0.35
		}
		levels[i] = amp
	}
	a := AnalyzeBeats(levels, BeatAnalyzeOptions{BucketSeconds: step})
	if len(a.Beats) == 0 {
		t.Fatal("no beats")
	}
	distinct := map[float64]bool{}
	for _, b := range a.Beats {
		distinct[b.Strength] = true
		if b.Strength < 0 || b.Strength > 1 {
			t.Fatalf("strength out of range: %v", b.Strength)
		}
	}
	if len(distinct) < 2 {
		t.Fatalf("beat strengths are not continuous: %v", distinct)
	}
	if a.Warning == "" {
		t.Fatalf("expected a warning when confidence is low (confidence=%v)", a.Confidence)
	}
	if len(a.Drops) == 0 || len(a.Sections) == 0 {
		t.Fatalf("expected sections/drops, got %+v / %+v", a.Sections, a.Drops)
	}
	if a.Drops[0] < 2 || a.Drops[0] > 4.5 {
		t.Fatalf("drop at %v, want near 3s", a.Drops[0])
	}
}

// A picture clip far below the canvas resolution is reported by check.
func TestCheckWarnsWhenSourceBelowCanvas(t *testing.T) {
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "small.png")
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	f, err := os.Create(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	doc := &Document{
		Width: 1080, Height: 1920, FPS: 30, Revision: 1,
		Tracks: []Track{{ID: "video-1", Kind: "video", Clips: []Clip{{ID: "c1", Src: "small.png", At: 0, For: 2}}}},
	}
	file := filepath.Join(dir, DefaultSourceFile)
	if err := os.WriteFile(file, []byte(PrintTLML(doc)), 0o644); err != nil {
		t.Fatal(err)
	}
	report := CheckFile(file)
	found := false
	for _, issue := range report.Issues {
		if issue.Code == "clip-upscale" {
			found = true
			if !strings.Contains(issue.Message, "64x64") || !strings.Contains(issue.Message, "below the canvas 1080x1920") {
				t.Fatalf("upscale message = %s", issue.Message)
			}
		}
	}
	if !found {
		t.Fatalf("no clip-upscale warning in %+v", report.Issues)
	}
}
