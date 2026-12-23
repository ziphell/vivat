package timeline

import (
	"strings"
	"testing"
)

func baseDoc(t *testing.T) *Document {
	t.Helper()
	doc, _, err := ParseTLML(sampleTLML)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestApplyAddClipAppendsAndBumpsRevision(t *testing.T) {
	doc := baseDoc(t)
	next, notes, err := Apply(doc, []Op{
		{"op": "add_clip", "src": "other.png", "for": 1.5},
		{"op": "add_clip", "src": "other.png", "for": 1.0, "at": 10, "transform": map[string]any{"scale": 1.2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if next.Revision != doc.Revision+1 {
		t.Fatalf("revision = %d, want %d", next.Revision, doc.Revision+1)
	}
	if doc.Revision != 3 || len(doc.Tracks[0].Clips) != 2 {
		t.Fatal("original document was mutated")
	}
	clips := next.Tracks[0].Clips
	if len(clips) != 4 {
		t.Fatalf("clips = %d", len(clips))
	}
	// appended after last end (2 + 3 = 5)
	if clips[2].At != 5 || clips[2].For != 1.5 || clips[2].ID == "" {
		t.Fatalf("clip2 = %+v", clips[2])
	}
	if clips[3].At != 10 || clips[3].Transform["scale"] != 1.2 {
		t.Fatalf("clip3 = %+v", clips[3])
	}
	if len(notes) != 2 || !strings.Contains(notes[0], clips[2].ID) {
		t.Fatalf("notes = %v", notes)
	}
}

func TestApplySplitTrimMoveRemove(t *testing.T) {
	doc := baseDoc(t)
	next, notes, err := Apply(doc, []Op{
		{"op": "split_clip", "id": "hook", "at": 0.5},
	})
	if err != nil {
		t.Fatal(err)
	}
	clips := next.Tracks[0].Clips
	if len(clips) != 3 {
		t.Fatalf("clips after split = %d", len(clips))
	}
	if clips[0].ID != "hook" || clips[0].For != 0.5 || clips[0].At != 0 {
		t.Fatalf("left = %+v", clips[0])
	}
	right := clips[1]
	if right.At != 0.5 || right.For != 1.5 || right.In != 0.5 || right.ID == "hook" || right.ID == "" {
		t.Fatalf("right = %+v", right)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], right.ID) {
		t.Fatalf("notes = %v", notes)
	}

	next2, _, err := Apply(next, []Op{
		{"op": "trim_clip", "id": right.ID, "for": 1.0, "in": 0.25},
		{"op": "move_clip", "id": right.ID, "at": 3},
		{"op": "set_transform", "id": "hook", "x": 0.1, "rotate": 15, "border-radius": 0.05},
		{"op": "set_opacity", "id": "hook", "opacity": 0.5},
		{"op": "set_speed", "id": "hook", "speed": 2, "ripple": false},
		{"op": "set_transition", "id": "hook", "kind": "dip-black", "duration": 0.3},
	})
	if err != nil {
		t.Fatal(err)
	}
	r2 := next2.Tracks[0].Clips[1]
	if r2.At != 3 || r2.For != 1.0 || r2.In != 0.25 {
		t.Fatalf("trimmed/moved = %+v", r2)
	}
	h := next2.Tracks[0].Clips[0]
	if h.Transform["x"] != 0.1 || h.Transform["rotation"] != 15.0 || h.Transform["radius"] != 0.05 {
		t.Fatalf("transform = %v", h.Transform)
	}
	if h.Opacity == nil || *h.Opacity != 0.5 || h.Speed != 2 {
		t.Fatalf("hook = %+v", h)
	}
	if h.Transition["kind"] != "dip-black" || h.Transition["duration"] != 0.3 {
		t.Fatalf("transition = %v", h.Transition)
	}

	next3, _, err := Apply(next2, []Op{
		{"op": "duplicate_clip", "id": "hook"},
		{"op": "remove_clip", "id": right.ID},
		{"op": "clear_transition", "id": "hook"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(next3.Tracks[0].Clips) != 3 {
		t.Fatalf("clips after dup/remove = %d", len(next3.Tracks[0].Clips))
	}
	if next3.Tracks[0].Clips[0].Transition != nil {
		t.Fatal("clear_transition did not clear")
	}
	if _, _, err := findClip(next3, right.ID); err == nil {
		t.Fatal("removed clip still present")
	}
}

func TestApplyOverlays(t *testing.T) {
	doc := baseDoc(t)
	next, notes, err := Apply(doc, []Op{
		{"op": "add_overlay", "kind": "text", "text": "Title Card", "at": 0.0, "for": 1.5, "preset": "title", "box": map[string]any{"x": 0.1, "y": 0.1, "w": 0.8, "h": 0.2}, "style": map[string]any{"color": "#ffcc00", "fontSize": 64}},
		{"op": "add_overlay", "text": "Subtitle line", "at": 1, "for": 2},
		{"op": "update_overlay", "id": "ov-3", "text": "Subtitle updated", "style": map[string]any{"bold": true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// tracks: video, caption-1 (existing cue), caption-2 (new cue overlaps the existing cue), text
	if len(next.Tracks) != 4 {
		t.Fatalf("tracks = %d, want video + two caption lanes + text track", len(next.Tracks))
	}
	textTrack := next.Tracks[3]
	if textTrack.Kind != "text" || len(textTrack.Overlays) != 1 {
		t.Fatalf("text track = %+v", textTrack)
	}
	ov := textTrack.Overlays[0]
	if ov.Kind != "text" || ov.Text != "Title Card" || ov.Preset != "title" || ov.Box == nil || ov.Box.W != 0.8 {
		t.Fatalf("title overlay = %+v", ov)
	}
	capTrack := next.Tracks[1]
	cap2 := next.Tracks[2]
	if cap2.Kind != "caption" || len(capTrack.Overlays) != 1 || len(cap2.Overlays) != 1 {
		t.Fatalf("caption lanes = %+v / %+v, want the overlapping cue on a second caption track", capTrack.Overlays, cap2.Overlays)
	}
	upd := cap2.Overlays[0]
	if upd.Text != "Subtitle updated" || upd.Style["bold"] != true {
		t.Fatalf("updated overlay = %+v", upd)
	}
	if len(notes) != 2 {
		t.Fatalf("notes = %v", notes)
	}
	next2, _, err := Apply(next, []Op{{"op": "remove_overlay", "id": upd.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(next2.Tracks[2].Overlays) != 0 {
		t.Fatalf("overlays after remove = %d", len(next2.Tracks[2].Overlays))
	}
}

func TestApplyIsAtomicOnFailure(t *testing.T) {
	doc := baseDoc(t)
	_, _, err := Apply(doc, []Op{
		{"op": "add_clip", "src": "x.png", "for": 1},
		{"op": "remove_clip", "id": "nope"},
	})
	if err == nil || !strings.Contains(err.Error(), "operation 2") {
		t.Fatalf("err = %v", err)
	}
	if len(doc.Tracks[0].Clips) != 2 || doc.Revision != 3 {
		t.Fatal("failed batch mutated the document")
	}
	if _, _, err := Apply(doc, []Op{{"op": "bogus"}}); err == nil || !strings.Contains(err.Error(), "unknown op") {
		t.Fatalf("unknown op err = %v", err)
	}
	many := make([]Op, MaxOpsPerApply+1)
	for i := range many {
		many[i] = Op{"op": "set_settings", "fps": 30}
	}
	if _, _, err := Apply(doc, many); err == nil || !strings.Contains(err.Error(), "too many") {
		t.Fatalf("limit err = %v", err)
	}
}

func TestApplySettingsAndTrackOps(t *testing.T) {
	doc := baseDoc(t)
	next, _, err := Apply(doc, []Op{
		{"op": "set_settings", "width": 1920, "height": 1080, "fps": 24},
		{"op": "add_track", "kind": "audio"},
		{"op": "move_track", "from": 2, "to": 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if next.Width != 1920 || next.Height != 1080 || next.FPS != 24 {
		t.Fatalf("settings = %dx%d @%v", next.Width, next.Height, next.FPS)
	}
	if next.Tracks[0].Kind != "audio" || len(next.Tracks) != 3 {
		t.Fatalf("tracks = %+v", next.Tracks)
	}
	next2, _, err := Apply(next, []Op{{"op": "remove_track", "index": 0}})
	if err != nil {
		t.Fatal(err)
	}
	if len(next2.Tracks) != 2 || next2.Tracks[0].Kind != "video" {
		t.Fatalf("tracks after remove = %+v", next2.Tracks)
	}
}

func TestAddTrackDefaultLayerPlacement(t *testing.T) {
	doc, _, err := ParseTLML(`<timeline width="320" height="200">` +
		`<track id="video-1" kind="video"/><track id="caption-1" kind="caption"/><track id="text-1" kind="text"/>` +
		`</timeline>`)
	if err != nil {
		t.Fatal(err)
	}
	next, _, err := Apply(doc, []Op{
		{"op": "add_track", "kind": "video"},
		{"op": "add_track", "kind": "audio"},
		{"op": "add_track", "kind": "graphics"},
		{"op": "add_track", "kind": "caption"},
		{"op": "add_track", "kind": "text"},
	})
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(next.Tracks))
	for _, tr := range next.Tracks {
		ids = append(ids, tr.ID)
	}
	want := []string{"video-1", "video-2", "graphics-1", "caption-1", "caption-2", "text-1", "text-2", "audio-1"}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("tracks = %v, want %v", ids, want)
	}

	// An explicit `at` still wins over the default layer.
	pinned, _, err := Apply(doc, []Op{{"op": "add_track", "kind": "video", "at": 2}})
	if err != nil {
		t.Fatal(err)
	}
	kinds := make([]string, 0, len(pinned.Tracks))
	for _, tr := range pinned.Tracks {
		kinds = append(kinds, tr.Kind)
	}
	if strings.Join(kinds, ",") != "video,caption,video,text" {
		t.Fatalf("pinned track kinds = %v", kinds)
	}

	// Tracks created on demand land at the same default layer: graphics between the
	// picture and captions/titles, never on top of the words.
	onlyVideo, _, err := ParseTLML(`<timeline width="320" height="200"><track id="video-1" kind="video"/></timeline>`)
	if err != nil {
		t.Fatal(err)
	}
	auto, _, err := Apply(onlyVideo, []Op{
		{"op": "add_overlay", "kind": "text", "text": "Title", "at": 0, "for": 1},
		{"op": "add_overlay", "kind": "media", "src": "pip.png", "at": 0, "for": 1},
		{"op": "add_overlay", "kind": "caption", "text": "Hi", "at": 0, "for": 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	autoKinds := make([]string, 0, len(auto.Tracks))
	for _, tr := range auto.Tracks {
		autoKinds = append(autoKinds, tr.Kind)
	}
	if strings.Join(autoKinds, ",") != "video,graphics,caption,text" {
		t.Fatalf("auto-created tracks = %v, want video,graphics,caption,text", autoKinds)
	}
}

func TestDiffLines(t *testing.T) {
	a := "one\ntwo\nthree\nfour\n"
	b := "one\n2\nthree\nfour\nfive\n"
	d := DiffLines(a, b)
	if !strings.Contains(d, "-two") || !strings.Contains(d, "+2") || !strings.Contains(d, "+five") {
		t.Fatalf("diff = %q", d)
	}
	if DiffLines(a, a) != "" {
		t.Fatal("identical inputs should produce empty diff")
	}
}
