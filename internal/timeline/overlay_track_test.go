package timeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddOverlayStacksOverlappingItemsOnTheirOwnTracks(t *testing.T) {
	doc, _, err := ParseTLML(`<timeline width="1280" height="720" fps="30">` +
		`<track kind="video"></track><track kind="caption"></track></timeline>`)
	if err != nil {
		t.Fatal(err)
	}
	next, _, err := Apply(doc, []Op{
		{"op": "add_overlay", "kind": "motion", "component": "builtin/title-rise", "at": 0.0, "for": 3.0, "params": map[string]any{"headline": "A"}},
		{"op": "add_overlay", "kind": "shape", "shape": "ellipse", "at": 0.0, "for": 3.0, "fill": "#ff8800"},
		{"op": "add_overlay", "kind": "motion", "component": "builtin/glass-card-three", "at": 0.0, "for": 3.0},
		// same track 1 is free again after 3s, so this one reuses it
		{"op": "add_overlay", "kind": "shape", "shape": "rect", "at": 3.0, "for": 1.5, "fill": "#00ff00"},
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	seen := map[string]int{}
	for ti, track := range next.Tracks {
		if track.Kind != "graphics" {
			continue
		}
		for _, ov := range track.Overlays {
			if prev, dup := seen[ov.ID]; dup {
				t.Fatalf("overlay %s appears twice (tracks %d and %d)", ov.ID, prev, ti)
			}
			seen[ov.ID] = ti
		}
	}
	if len(seen) != 4 {
		t.Fatalf("overlays = %d, want 4", len(seen))
	}
	// the three items at 0-3s must be on three different graphics tracks
	if seen["ov-1"] == seen["ov-2"] || seen["ov-1"] == seen["ov-3"] || seen["ov-2"] == seen["ov-3"] {
		t.Fatalf("overlapping overlays share a track: %v", seen)
	}
	// the 3-4.5s item fits on the first graphics track again
	if seen["ov-4"] != seen["ov-1"] {
		t.Fatalf("non-overlapping overlay landed on track %d, want %d", seen["ov-4"], seen["ov-1"])
	}
	// track order: graphics tracks stay above video and below captions
	kinds := make([]string, len(next.Tracks))
	for i, track := range next.Tracks {
		kinds[i] = track.Kind
	}
	want := "video,graphics,graphics,graphics,caption"
	if strings.Join(kinds, ",") != want {
		t.Fatalf("track kinds = %s, want %s", strings.Join(kinds, ","), want)
	}

	// the written timeline must pass check (no item-overlap)
	file := filepath.Join(t.TempDir(), "index.tlml.html")
	if err := os.WriteFile(file, []byte(PrintTLML(next)), 0o644); err != nil {
		t.Fatal(err)
	}
	if report := CheckFile(file); !report.OK {
		t.Fatalf("check failed: %+v", report.Issues)
	}
}

func TestAddOverlayHonorsExplicitTrack(t *testing.T) {
	doc, _, err := ParseTLML(`<timeline width="1280" height="720" fps="30">` +
		`<track kind="video"></track><track kind="graphics" id="g1"></track><track kind="graphics" id="g2"></track><track kind="caption" id="cap"></track></timeline>`)
	if err != nil {
		t.Fatal(err)
	}
	next, _, err := Apply(doc, []Op{
		{"op": "add_overlay", "kind": "shape", "shape": "ellipse", "at": 0.0, "for": 2.0, "track": 1, "fill": "#ff0000"},
		{"op": "add_overlay", "kind": "shape", "shape": "rect", "at": 0.0, "for": 2.0, "trackId": "g2", "fill": "#00ff00"},
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if len(next.Tracks[1].Overlays) != 1 || len(next.Tracks[2].Overlays) != 1 {
		t.Fatalf("overlays per explicit track = %d / %d, want 1 / 1", len(next.Tracks[1].Overlays), len(next.Tracks[2].Overlays))
	}
	if next.Tracks[1].Overlays[0].Fill != "#ff0000" || next.Tracks[2].Overlays[0].Fill != "#00ff00" {
		t.Fatalf("overlays landed on wrong tracks: %+v / %+v", next.Tracks[1].Overlays[0], next.Tracks[2].Overlays[0])
	}
	// a graphics overlay cannot be put on a caption track, and out-of-range indexes fail
	if _, _, err := Apply(doc, []Op{{"op": "add_overlay", "kind": "shape", "at": 0.0, "for": 1.0, "track": 3}}); err == nil || !strings.Contains(err.Error(), "graphics track") {
		t.Fatalf("wrong track kind err = %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "add_overlay", "kind": "shape", "at": 0.0, "for": 1.0, "track": 99}}); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Fatalf("out of range track err = %v", err)
	}
	// matching overlay kind on a caption track still works and keeps lanes separate
	next2, _, err := Apply(doc, []Op{
		{"op": "add_overlay", "kind": "caption", "text": "one", "at": 0.0, "for": 2.0},
		{"op": "add_overlay", "kind": "caption", "text": "two", "at": 0.0, "for": 2.0},
	})
	if err != nil {
		t.Fatalf("caption apply: %v", err)
	}
	if len(next2.Tracks) != 5 || next2.Tracks[3].Kind != "caption" || next2.Tracks[4].Kind != "caption" {
		kinds := make([]string, len(next2.Tracks))
		for i, tr := range next2.Tracks {
			kinds[i] = tr.Kind
		}
		t.Fatalf("caption lanes = %v, want a second caption track for the overlapping cue", kinds)
	}
}
