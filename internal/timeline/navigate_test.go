package timeline

import (
	"strings"
	"testing"
)

func navTimelineDoc(t *testing.T) *Document {
	t.Helper()
	d := &Document{Width: 1080, Height: 1920, FPS: 30, Tracks: []Track{}}
	next, _, err := Apply(d, []Op{
		{"op": "add_track", "kind": "video", "id": "v1"},
		{"op": "add_track", "kind": "caption", "id": "c1"},
		{"op": "add_track", "kind": "text", "id": "t1"},
		{"op": "add_clip", "src": "asset:asset_a1", "at": 0, "for": 4, "trackId": "v1", "id": "clip-1"},
		{"op": "add_clip", "src": "asset:asset_a1", "at": 4, "for": 6, "trackId": "v1", "id": "clip-2", "speed": 2},
		{"op": "add_clip", "src": "intro.mp4", "at": 10, "for": 5, "trackId": "v1", "id": "clip-3"},
		{"op": "set_transform", "id": "clip-3", "x": 0.5},
		{"op": "set_effect", "id": "clip-3", "brightness": 0.1},
		{"op": "set_keyframes", "id": "clip-3", "keyframes": []any{
			map[string]any{"time": 0.0, "transform": map[string]any{"x": 0.0}},
			map[string]any{"time": 1.0, "transform": map[string]any{"x": 1.0}},
		}},
		{"op": "add_overlay", "kind": "caption", "id": "cap-1", "text": "第一句：倒计时开始了", "at": 0, "for": 2, "trackId": "c1", "preset": "subtitle"},
		{"op": "add_overlay", "kind": "caption", "id": "cap-2", "text": "第二句：别回头", "at": 2, "for": 2, "trackId": "c1"},
		{"op": "add_overlay", "kind": "text", "id": "txt-1", "text": "花字：警告", "at": 4, "for": 3, "trackId": "t1",
			"style": map[string]any{"color": "#fff"}, "box": map[string]any{"x": 0.1, "y": 0.1, "w": 0.5, "h": 0.2}},
		{"op": "add_marker", "id": "mk-1", "time": 5, "name": "广告点"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return next
}

func TestSummaryWithOptions(t *testing.T) {
	doc := navTimelineDoc(t)
	base := doc.Summary()
	if len(base.Tracks) != 3 || len(base.Clips) != 3 || len(base.Overlays) != 3 || base.Filter != nil || base.ClipsTotal != 0 {
		t.Fatalf("base summary = %+v", base)
	}
	// track by id and by index
	byID, err := doc.SummaryWithOptions(SummaryOptions{Track: "v1"})
	if err != nil || len(byID.Clips) != 3 || len(byID.Overlays) != 0 || byID.Filter == nil || byID.Filter.Track != "v1" || byID.ClipsTotal != 3 {
		t.Fatalf("track v1 = %+v %v", byID, err)
	}
	byIdx, err := doc.SummaryWithOptions(SummaryOptions{Track: "1"})
	if err != nil || len(byIdx.Clips) != 0 || len(byIdx.Overlays) != 2 || len(byIdx.Tracks) != 3 {
		t.Fatalf("track index 1 = %+v %v", byIdx, err)
	}
	if _, err := doc.SummaryWithOptions(SummaryOptions{Track: "nope"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("bad track: %v", err)
	}
	if _, err := doc.SummaryWithOptions(SummaryOptions{Track: "9"}); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Fatalf("bad track index: %v", err)
	}
	// kind filter (track kind)
	capOnly, err := doc.SummaryWithOptions(SummaryOptions{Kind: "caption"})
	if err != nil || len(capOnly.Clips) != 0 || len(capOnly.Overlays) != 2 {
		t.Fatalf("kind caption = %+v %v", capOnly, err)
	}
	if _, err := doc.SummaryWithOptions(SummaryOptions{Kind: "weird"}); err == nil || !strings.Contains(err.Error(), "kind") {
		t.Fatalf("bad kind: %v", err)
	}
	// time window overlap: clip-1 [0,4), clip-2 [4,10), clip-3 [10,15); cap-1 [0,2), cap-2 [2,4), txt-1 [4,7)
	win, err := doc.SummaryWithOptions(SummaryOptions{From: 2, To: 4})
	if err != nil {
		t.Fatal(err)
	}
	var clips, ovs []string
	for _, c := range win.Clips {
		clips = append(clips, c.ID)
	}
	for _, o := range win.Overlays {
		ovs = append(ovs, o.ID)
	}
	if strings.Join(clips, ",") != "clip-1" || strings.Join(ovs, ",") != "cap-2" {
		t.Fatalf("window [2,4) = clips %v overlays %v", clips, ovs)
	}
	if _, err := doc.SummaryWithOptions(SummaryOptions{From: 5, To: 3}); err == nil || !strings.Contains(err.Error(), "to must be greater") {
		t.Fatalf("inverted window: %v", err)
	}
	if _, err := doc.SummaryWithOptions(SummaryOptions{From: -1}); err == nil {
		t.Fatal("negative from should fail")
	}
	// limit caps both lists and reports totals / truncation
	lim, err := doc.SummaryWithOptions(SummaryOptions{Limit: 1})
	if err != nil || len(lim.Clips) != 1 || len(lim.Overlays) != 1 || lim.ClipsTotal != 3 || lim.OverlaysTotal != 3 || !lim.ClipsTruncated || !lim.OverlaysTruncated {
		t.Fatalf("limit = %+v %v", lim, err)
	}
	// no-text drops overlay text bodies
	noText, err := doc.SummaryWithOptions(SummaryOptions{NoText: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range noText.Overlays {
		if o.Text != "" {
			t.Fatalf("no-text kept %q", o.Text)
		}
	}
}

func TestReadEntity(t *testing.T) {
	doc := navTimelineDoc(t)
	c3, err := ReadEntity(doc, "clip-3")
	if err != nil || c3.Kind != "clip" || c3.Clip == nil || c3.Track != 0 || c3.TrackID != "v1" || c3.TrackKind != "video" {
		t.Fatalf("clip-3 = %+v %v", c3, err)
	}
	if c3.Clip.Transform["x"] != 0.5 || c3.Clip.Effect["brightness"] != 0.1 || len(c3.Clip.Keyframes) != 2 || c3.Clip.Src != "intro.mp4" {
		t.Fatalf("clip-3 detail = %+v", c3.Clip)
	}
	if c3.Prev != "clip-2" || c3.Next != "" {
		t.Fatalf("clip-3 neighbours = %q %q", c3.Prev, c3.Next)
	}
	c1, err := ReadEntity(doc, "clip-1")
	if err != nil || c1.Prev != "" || c1.Next != "clip-2" {
		t.Fatalf("clip-1 neighbours = %+v %v", c1, err)
	}
	ov, err := ReadEntity(doc, "cap-2")
	if err != nil || ov.Kind != "overlay" || ov.Overlay == nil || ov.Track != 1 || ov.TrackID != "c1" || ov.Overlay.Text != "第二句：别回头" || ov.Prev != "cap-1" || ov.Next != "" {
		t.Fatalf("cap-2 = %+v %v", ov, err)
	}
	txt, err := ReadEntity(doc, "txt-1")
	if err != nil || txt.Overlay == nil || txt.Overlay.Style["color"] != "#fff" || txt.Overlay.Box == nil || txt.Overlay.Box.W != 0.5 {
		t.Fatalf("txt-1 = %+v %v", txt, err)
	}
	tr, err := ReadEntity(doc, "v1")
	if err != nil || tr.Kind != "track" || tr.Track != 0 || tr.TrackInfo == nil || tr.TrackInfo.Kind != "video" || tr.TrackInfo.Clips != 3 {
		t.Fatalf("track v1 = %+v %v", tr, err)
	}
	trIdx, err := ReadEntity(doc, "1")
	if err != nil || trIdx.Kind != "track" || trIdx.TrackID != "c1" || trIdx.TrackInfo.Overlays != 2 {
		t.Fatalf("track index = %+v %v", trIdx, err)
	}
	mk, err := ReadEntity(doc, "mk-1")
	if err != nil || mk.Kind != "marker" || mk.Marker == nil || mk.Marker.At != 5 || mk.Marker.Name != "广告点" {
		t.Fatalf("marker = %+v %v", mk, err)
	}
	if _, err := ReadEntity(doc, "nope"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown id: %v", err)
	}
}

func TestGrepTimeline(t *testing.T) {
	doc := navTimelineDoc(t)
	// overlay text
	r, err := GrepTimeline(doc, TimelineGrepOptions{Pattern: "倒计时"})
	if err != nil || r.Total != 1 || r.Matches[0].Kind != "overlay" || r.Matches[0].ID != "cap-1" || r.Matches[0].Field != "text" {
		t.Fatalf("text grep = %+v %v", r, err)
	}
	// src (both clips share the asset), case-insensitive by default
	r, err = GrepTimeline(doc, TimelineGrepOptions{Pattern: "ASSET_A1"})
	if err != nil || r.Total != 2 || r.Matches[0].ID != "clip-1" || r.Matches[0].Field != "src" {
		t.Fatalf("src grep = %+v %v", r, err)
	}
	// what filter
	r, _ = GrepTimeline(doc, TimelineGrepOptions{Pattern: "asset_a1", Kind: "overlay"})
	if r.Total != 0 {
		t.Fatalf("overlay-only grep = %+v", r)
	}
	if _, err := GrepTimeline(doc, TimelineGrepOptions{Pattern: "x", Kind: "nope"}); err == nil {
		t.Fatal("bad kind should fail")
	}
	// marker name
	r, _ = GrepTimeline(doc, TimelineGrepOptions{Pattern: "广告"})
	if r.Total != 1 || r.Matches[0].Kind != "marker" || r.Matches[0].ID != "mk-1" {
		t.Fatalf("marker grep = %+v", r)
	}
	// case sensitivity
	ci, _ := GrepTimeline(doc, TimelineGrepOptions{Pattern: "INTRO"})
	cs, _ := GrepTimeline(doc, TimelineGrepOptions{Pattern: "INTRO", CaseSensitive: true})
	if ci.Total != 1 || cs.Total != 0 {
		t.Fatalf("case grep = %+v / %+v", ci, cs)
	}
	// limit + truncated
	lim, _ := GrepTimeline(doc, TimelineGrepOptions{Pattern: "asset_a1", Limit: 1})
	if lim.Returned != 1 || lim.Total != 2 || !lim.Truncated {
		t.Fatalf("limit grep = %+v", lim)
	}
	if _, err := GrepTimeline(doc, TimelineGrepOptions{Pattern: "  "}); err == nil {
		t.Fatal("empty pattern should fail")
	}
}

func TestItemsAt(t *testing.T) {
	doc := navTimelineDoc(t)
	at := func(ts float64) *AtResult {
		res, err := ItemsAt(doc, ts)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	byID := func(res *AtResult) map[string]AtItem {
		m := map[string]AtItem{}
		for _, it := range res.Items {
			m[it.ID] = it
		}
		return m
	}
	// t=0: clip-1 + cap-1
	m := byID(at(0))
	if len(m) != 2 || m["clip-1"].Kind != "clip" || m["cap-1"].Kind != "overlay" || m["clip-1"].Remaining != 4 {
		t.Fatalf("at 0 = %+v", m)
	}
	// t=4: clip-1 ended (half-open), clip-2 starts, txt-1 starts, cap-2 ended
	m = byID(at(4))
	if _, ok := m["clip-1"]; ok {
		t.Fatalf("clip-1 should have ended at 4: %+v", m)
	}
	if _, ok := m["cap-2"]; ok {
		t.Fatalf("cap-2 should have ended at 4: %+v", m)
	}
	if m["clip-2"].Offset != 0 || m["txt-1"].Kind != "overlay" || m["txt-1"].Text != "花字：警告" {
		t.Fatalf("at 4 = %+v", m)
	}
	// t=6: clip-2 is 2s in, speed 2 → sourceAt = 4
	m = byID(at(6))
	if m["clip-2"].Offset != 2 || m["clip-2"].Remaining != 4 || m["clip-2"].SourceAt != 4 {
		t.Fatalf("at 6 clip-2 = %+v", m["clip-2"])
	}
	// t=10: clip-3 only
	m = byID(at(10))
	if len(m) != 1 || m["clip-3"].At != 10 || m["clip-3"].For != 5 {
		t.Fatalf("at 10 = %+v", m)
	}
	if len(at(100).Items) != 0 {
		t.Fatal("at 100 should be empty")
	}
	if _, err := ItemsAt(doc, -1); err == nil {
		t.Fatal("negative time should fail")
	}
}

func TestBuildTimelineRefs(t *testing.T) {
	doc := navTimelineDoc(t)
	res, err := BuildTimelineRefs(doc, "asset_a1")
	if err != nil || res.Matched != "src" || len(res.Refs) != 2 || res.Refs[0].ID != "clip-1" || res.Refs[1].ID != "clip-2" {
		t.Fatalf("asset refs = %+v %v", res, err)
	}
	if res.Refs[0].Track != 0 || res.Refs[0].TrackKind != "video" || res.Refs[0].For != 4 {
		t.Fatalf("asset ref item = %+v", res.Refs[0])
	}
	ent, err := BuildTimelineRefs(doc, "clip-3")
	if err != nil || ent.Matched != "entity" || len(ent.Refs) != 1 || ent.Refs[0].Kind != "clip" || ent.Refs[0].At != 10 || ent.Refs[0].Src != "intro.mp4" {
		t.Fatalf("entity refs = %+v %v", ent, err)
	}
	track, _ := BuildTimelineRefs(doc, "v1")
	if track.Matched != "entity" || len(track.Refs) != 1 || track.Refs[0].Kind != "track" {
		t.Fatalf("track refs = %+v", track)
	}
	none, err := BuildTimelineRefs(doc, "nothing-matches")
	if err != nil || none.Matched != "src" || len(none.Refs) != 0 {
		t.Fatalf("no refs = %+v %v", none, err)
	}
	if _, err := BuildTimelineRefs(doc, " "); err == nil {
		t.Fatal("empty target should fail")
	}
}
