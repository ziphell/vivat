package timeline

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const richTLML = `<!doctype html>
<meta charset="utf-8">
<title>rich</title>
<script src="timeline-runtime.js"></script>
<script type="text/tlml" id="timeline-source">
<timeline width="1920" height="1080" fps="30" revision="2">
  <track kind="video" id="v1" name="Main" muted="true">
    <clip id="c1" src="a.mp4" at="0s" in="1s" for="4s" speed="1.5" volume="0.8" fade-in="0.5s" fade-out="1s" x="10%" scale="1.2" rotate="5deg" border-radius="5%" opacity="0.9" crop-x="0.1" crop-y="0.1" crop-w="0.8" crop-h="0.8" blend="screen" transition="crossfade 0.4s">
      <take src="b.mp4"/>
      <clip-marker id="cm-1" at="1.5s" name="回头" color="red" comment="note"/>
      <generation model="seedream" prompt="cat" params='{"seed":42}' references='["r.png"]'/>
      <keyframe at="0s" scale="1.1" easing="ease-in"/>
      <keyframe at="100%" scale="1" opacity="0.5"/>
      <automation><gain at="0s" value="0.2"/><gain at="1s" value="1"/></automation>
      <ducking source-track="v2" threshold="-28" reduction="0.7" attack="0.1" release="0.3" hold-time="0.2"/>
      <effect preset="cinema" brightness="1.1"><region x="0.1" y="0.1" w="0.3" h="0.2" mode="mosaic" strength="10"/></effect>
      <audio-effect highpass="100" bass="3" compress="true"/>
    </clip>
  </track>
  <track kind="audio" id="v2"><clip id="bgm" src="music.mp3" at="0s" for="10s" volume="0.4"/></track>
  <track kind="caption" id="cap1" lang="zh"><cue id="q1" at="0s" for="2s" preset="subtitle" color="#fff" background-color="#00000080" bold="true">你好</cue></track>
  <marker id="m1" at="2s" name="chorus"/>
  <mask id="mk1" clip="c1" shape="ellipse" x="0.1" y="0.1" w="0.5" h="0.5" feather="6" expansion="2" inverted="true" opacity="0.8"/>
  <mask id="mk2" clip="c1" shape="polygon" w="0.4" h="0.4"><point x="0" y="0.5"/><point x="0.5" y="0"/><point x="1" y="0.5"/><mask-keyframe at="0s" x="0" y="0" w="0.5" h="0.5"/><mask-keyframe at="2s" x="0.1" y="0.1" w="0.4" h="0.4" easing="ease-out"/></mask>
</timeline>
</script>
`

func TestRichTLMLParseAndRoundTrip(t *testing.T) {
	doc, warnings, err := ParseTLML(richTLML)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v", warnings)
	}
	if doc.Name != "rich" || doc.Revision != 2 {
		t.Fatalf("doc name/revision = %q/%d", doc.Name, doc.Revision)
	}
	v1 := doc.Tracks[0]
	if v1.ID != "v1" || !v1.Muted {
		t.Fatalf("track v1 = %+v", v1)
	}
	c1 := v1.Clips[0]
	if c1.ID != "c1" || c1.Speed != 1.5 || c1.Volume == nil || *c1.Volume != 0.8 || c1.Muted || c1.Fade == nil || c1.Fade.FadeIn != 0.5 || c1.Fade.FadeOut != 1 {
		t.Fatalf("clip basics = %+v", c1)
	}
	if c1.BlendMode != "screen" || c1.Crop["w"] != 0.8 || len(c1.Takes) != 1 || c1.Takes[0] != "b.mp4" {
		t.Fatalf("clip look = %+v", c1)
	}
	if len(c1.Markers) != 1 || c1.Markers[0].Name != "回头" || c1.Markers[0].Color != "red" || c1.Markers[0].Time != 1.5 {
		t.Fatalf("clip markers = %+v", c1.Markers)
	}
	if c1.Generation["model"] != "seedream" || c1.Generation["prompt"] != "cat" {
		t.Fatalf("generation = %+v", c1.Generation)
	}
	if len(c1.Keyframes) != 2 || c1.Keyframes[0]["easing"] != "ease-in" || c1.Keyframes[1]["time"] != 4.0 {
		t.Fatalf("keyframes = %+v", c1.Keyframes)
	}
	if len(c1.Automation) != 2 || c1.Automation[0].Value != 0.2 || c1.Automation[1].Time != 1 {
		t.Fatalf("automation = %+v", c1.Automation)
	}
	if c1.Ducking == nil || c1.Ducking.SourceTrackID != "v2" || c1.Ducking.Threshold != -28 || c1.Ducking.Reduction != 0.7 {
		t.Fatalf("ducking = %+v", c1.Ducking)
	}
	if c1.Effect == nil || c1.Effect["preset"] != "cinema" || c1.Effect["brightness"] != 1.1 {
		t.Fatalf("effect = %+v", c1.Effect)
	}
	if regions, _ := c1.Effect["regions"].([]any); len(regions) != 1 {
		t.Fatalf("effect regions = %+v", c1.Effect["regions"])
	}
	if c1.AudioEffect == nil || c1.AudioEffect["highpass"] != 100.0 || c1.AudioEffect["compress"] != true {
		t.Fatalf("audio effect = %+v", c1.AudioEffect)
	}
	if doc.Tracks[1].ID != "v2" || doc.Tracks[2].Language != "zh" {
		t.Fatalf("tracks = %+v / %+v", doc.Tracks[1], doc.Tracks[2])
	}
	q1 := doc.Tracks[2].Overlays[0]
	if q1.Preset != "subtitle" || q1.Style["color"] != "#fff" || q1.Style["bold"] != true || q1.Style["backgroundColor"] != "#00000080" {
		t.Fatalf("cue = %+v", q1)
	}
	if len(doc.Markers) != 1 || doc.Markers[0].Name != "chorus" || doc.Markers[0].At != 2 {
		t.Fatalf("markers = %+v", doc.Markers)
	}
	if len(doc.Masks) != 2 {
		t.Fatalf("masks = %+v", doc.Masks)
	}
	if m := doc.Masks[0]; m.Shape != "ellipse" || m.Feather != 6 || m.Expansion != 2 || !m.Inverted || m.Opacity != 0.8 || m.ClipID != "c1" {
		t.Fatalf("mask0 = %+v", m)
	}
	if m := doc.Masks[1]; m.Shape != "polygon" || len(m.Points) != 3 || len(m.Keyframes) != 2 || m.Keyframes[1]["easing"] != "ease-out" {
		t.Fatalf("mask1 = %+v", m)
	}
	if len(doc.MasksForClip("c1")) != 2 {
		t.Fatalf("masks for clip = %+v", doc.MasksForClip("c1"))
	}

	printed := PrintTLML(doc)
	if strings.Contains(printed, `name="Main"`) {
		t.Fatalf("legacy track name was re-emitted: %s", printed)
	}
	for _, want := range []string{
		`<title>rich</title>`, `timeline-runtime.js`, `<take src="b.mp4"/>`, `<clip-marker`, `<generation model="seedream"`,
		`<automation>`, `<gain at="0s" value="0.2"/>`, `<ducking source-track="v2"`, `<effect preset="cinema"`,
		`<region x="0.1" y="0.1" w="0.3" h="0.2" mode="mosaic" strength="10"/>`, `<audio-effect highpass="100" bass="3" compress="true"/>`,
		`<marker id="m1" at="2s" name="chorus"/>`, `<mask id="mk1"`, `<point x="0" y="0.5"/>`, `<mask-keyframe at="2s"`,
		`volume="0.8"`, `fade-in="0.5s"`, `blend="screen"`, `crop-x="0.1"`, `speed="1.5"`,
	} {
		if !strings.Contains(printed, want) {
			t.Fatalf("printed TLML missing %q:\n%s", want, printed)
		}
	}
	again, _, err := ParseTLML(printed)
	if err != nil {
		t.Fatalf("reparse: %v\n%s", err, printed)
	}
	if !reflect.DeepEqual(again, doc) {
		t.Fatalf("round trip mismatch:\n--- again ---\n%+v\n--- doc ---\n%+v", again, doc)
	}
}

func applyOps(t *testing.T, doc *Document, ops ...Op) *Document {
	t.Helper()
	next, _, err := Apply(doc, ops)
	if err != nil {
		t.Fatalf("apply %v: %v", ops, err)
	}
	return next
}

func TestNewTimelineOps(t *testing.T) {
	// baseDoc: video-1 [hook 0..2s, clip at 2s in=1 for=3s], caption-1 [q1 at .5 for 2s]
	doc := baseDoc(t)
	if doc.Tracks[0].ID != "video-1" || doc.Tracks[1].ID != "caption-1" {
		t.Fatalf("auto track ids = %q / %q", doc.Tracks[0].ID, doc.Tracks[1].ID)
	}
	// cut_at + ripple_delete + remove_gaps
	cut := applyOps(t, doc, Op{"op": "cut_at", "times": []any{1.0}})
	if len(cut.Tracks[0].Clips) != 3 {
		t.Fatalf("clips after cut_at = %d", len(cut.Tracks[0].Clips))
	}
	rightID := cut.Tracks[0].Clips[1].ID
	if cut.Tracks[0].Clips[1].At != 1 || cut.Tracks[0].Clips[1].For != 1 || cut.Tracks[0].Clips[1].In != 1 {
		t.Fatalf("right half = %+v", cut.Tracks[0].Clips[1])
	}
	rippled := applyOps(t, cut, Op{"op": "ripple_delete", "id": rightID})
	c := rippled.Tracks[0].Clips[1]
	if c.At != 1 || c.In != 1 || c.For != 3 {
		t.Fatalf("after ripple_delete = %+v", c)
	}
	spread := applyOps(t, rippled, Op{"op": "move_clip", "id": c.ID, "start": 4})
	gapped := applyOps(t, spread, Op{"op": "remove_gaps", "trackId": "video-1"})
	if gapped.Tracks[0].Clips[1].At != 1 {
		t.Fatalf("remove_gaps = %+v", gapped.Tracks[0].Clips)
	}
	closed := applyOps(t, applyOps(t, spread, Op{"op": "move_clip", "id": c.ID, "start": 6}), Op{"op": "close_gap", "id": c.ID})
	if closed.Tracks[0].Clips[1].At != 1 {
		t.Fatalf("close_gap = %v", closed.Tracks[0].Clips[1].At)
	}
	// freeze_frame (ripple all shifts later clips and captions)
	frozen := applyOps(t, doc, Op{"op": "freeze_frame", "id": "hook", "at": 1, "duration": 0.5})
	if len(frozen.Tracks[0].Clips) != 4 {
		t.Fatalf("clips after freeze = %+v", frozen.Tracks[0].Clips)
	}
	fz := frozen.Tracks[0].Clips[1]
	if !fz.Freeze || !fz.Muted || fz.At != 1 || fz.For != 0.5 {
		t.Fatalf("freeze clip = %+v", fz)
	}
	if frozen.Tracks[0].Clips[2].At != 1.5 {
		t.Fatalf("tail after freeze at = %v", frozen.Tracks[0].Clips[2].At)
	}
	if lit := frozen.Tracks[0].Clips[3]; lit.At != 2.5 {
		t.Fatalf("next clip after freeze at = %v", lit.At)
	}
	if frozen.Tracks[1].Overlays[0].At != 0.5 {
		t.Fatalf("caption before the hold must stay put: %v", frozen.Tracks[1].Overlays[0].At)
	}
}

func TestNewLookAndAudioOps(t *testing.T) {
	doc := baseDoc(t)
	next := applyOps(t, doc,
		Op{"op": "trim_clip", "id": "hook", "head": 0.25},
		Op{"op": "set_crop", "id": "hook", "x": 0.1, "y": 0.1, "w": 0.8, "h": 0.8},
		Op{"op": "set_blend_mode", "id": "hook", "mode": "multiply"},
		Op{"op": "set_effect", "id": "hook", "preset": "cinema", "brightness": 1.1, "regions": []any{map[string]any{"x": 0.2, "y": 0.2, "w": 0.3, "h": 0.3, "mode": "mosaic", "strength": 8}}},
		Op{"op": "set_keyframes", "id": "hook", "keyframes": []any{
			map[string]any{"time": 0.0, "transform": map[string]any{"scale": 1.1}, "easing": "ease-in"},
			map[string]any{"time": 5.0, "transform": map[string]any{"scale": 1.0}, "opacity": 0.5},
		}},
		Op{"op": "set_audio", "id": "hook", "volume": 0.6, "muted": true},
		Op{"op": "set_fade", "id": "hook", "fadeIn": 0.3, "fadeOut": 0.5},
		Op{"op": "set_automation", "id": "hook", "points": []any{map[string]any{"time": 1.0, "value": 0.2}, map[string]any{"time": 0.0, "value": 1.0}}},
		Op{"op": "set_audio_effect", "id": "hook", "highpass": 120, "bass": 3, "compress": true},
		Op{"op": "set_mask", "clip": "hook", "shape": "ellipse", "x": 0.1, "y": 0.1, "w": 0.5, "h": 0.5, "feather": 4, "keyframes": []any{map[string]any{"time": 0, "x": 0.1, "y": 0.1, "width": 0.5, "height": 0.5}, map[string]any{"time": 1, "x": 0.2, "y": 0.2, "width": 0.3, "height": 0.3, "easing": "ease-in"}}},
	)
	h := next.Tracks[0].Clips[0]
	if h.At != 0.25 || h.For != 1.75 || h.In != 0.25 {
		t.Fatalf("trim head = %+v", h)
	}
	if h.Crop == nil || h.Crop["w"] != 0.8 || h.Crop["x"] != 0.1 {
		t.Fatalf("crop = %v", h.Crop)
	}
	if h.BlendMode != "multiply" {
		t.Fatalf("blend = %q", h.BlendMode)
	}
	if h.Effect == nil || h.Effect["preset"] != "cinema" || h.Effect["brightness"] != 1.1 {
		t.Fatalf("effect = %v", h.Effect)
	}
	if regions, _ := h.Effect["regions"].([]any); len(regions) != 1 {
		t.Fatalf("regions = %v", h.Effect["regions"])
	}
	if len(h.Keyframes) != 2 || h.Keyframes[1]["time"] != 1.75 || h.Keyframes[1]["opacity"] != 0.5 {
		t.Fatalf("keyframes (clamped to clip) = %+v", h.Keyframes)
	}
	if h.Volume == nil || *h.Volume != 0.6 || !h.Muted {
		t.Fatalf("audio = %+v", h)
	}
	if h.Fade == nil || h.Fade.FadeIn != 0.3 || h.Fade.FadeOut != 0.5 {
		t.Fatalf("fade = %+v", h.Fade)
	}
	if len(h.Automation) != 2 || h.Automation[0].Time != 0 || h.Automation[1].Value != 0.2 {
		t.Fatalf("automation sorted = %+v", h.Automation)
	}
	if h.AudioEffect["highpass"] != 120.0 || h.AudioEffect["bass"] != 3.0 || h.AudioEffect["compress"] != true {
		t.Fatalf("audio effect = %+v", h.AudioEffect)
	}
	masks := next.MasksForClip("hook")
	if len(masks) != 1 || masks[0].Shape != "ellipse" || masks[0].Feather != 4 || len(masks[0].Keyframes) != 2 || masks[0].Keyframes[1]["easing"] != "ease-in" {
		t.Fatalf("mask = %+v", masks)
	}
	cleared := applyOps(t, next,
		Op{"op": "clear_keyframes", "id": "hook"},
		Op{"op": "set_effect", "id": "hook", "clearRegions": true, "contrast": 1.2},
		Op{"op": "clear_mask", "clip": "hook"},
		Op{"op": "set_crop", "id": "hook", "clear": true},
		Op{"op": "set_audio_effect", "id": "hook", "clear": true},
		Op{"op": "set_blend_mode", "id": "hook", "mode": "normal"},
	)
	h2 := cleared.Tracks[0].Clips[0]
	if h2.Keyframes != nil || h2.Crop != nil || h2.AudioEffect != nil || h2.BlendMode != "" || h2.Effect["regions"] != nil || h2.Effect["contrast"] != 1.2 || h2.Effect["preset"] != "cinema" {
		t.Fatalf("cleared = %+v effect=%v", h2, h2.Effect)
	}
	if len(cleared.MasksForClip("hook")) != 0 {
		t.Fatalf("mask not cleared: %+v", cleared.Masks)
	}
}

func TestNewTrackMarkerAndSubtitleOps(t *testing.T) {
	doc := baseDoc(t)
	next := applyOps(t, doc,
		Op{"op": "add_track", "kind": "caption", "language": "en"},
		Op{"op": "set_track", "trackId": "video-1", "locked": true, "style": map[string]any{"color": "#fff"}},
		Op{"op": "set_track_audio", "trackId": "video-1", "muted": true, "solo": true},
		Op{"op": "rename", "name": "Episode 1"},
		Op{"op": "add_marker", "time": 1.5, "name": "cue"},
		Op{"op": "add_marker", "at": 0.5},
		Op{"op": "add_subtitles", "trackId": "caption-2", "srt": "1\n00:00:01,000 --> 00:00:02,500\nHello\n\n2\n00:00:03,000 --> 00:00:04,000\nWorld\n\n", "style": map[string]any{"fontSize": 32}},
		Op{"op": "style_subtitles", "trackId": "caption-2", "preset": "neon", "style": map[string]any{"color": "#ffcc00"}},
		Op{"op": "shift_subtitles", "trackId": "caption-2", "by": 0.5, "from": 3.0},
		Op{"op": "replace_subtitle_text", "trackId": "caption-2", "find": "world", "replace": "Vivat", "matchCase": false},
		Op{"op": "dedupe_subtitles", "trackId": "caption-2", "window": 0.02},
	)
	if next.Name != "Episode 1" {
		t.Fatalf("name = %q", next.Name)
	}
	v1 := next.Tracks[0]
	if !v1.Locked || !v1.Muted || !v1.Solo || v1.Style["color"] != "#fff" {
		t.Fatalf("set_track = %+v", v1)
	}
	if len(next.Markers) != 2 || next.Markers[0].At != 0.5 || next.Markers[1].Name != "cue" {
		t.Fatalf("markers = %+v", next.Markers)
	}
	var en Track
	for _, tr := range next.Tracks {
		if tr.ID == "caption-2" {
			en = tr
		}
	}
	if en.Kind != "caption" || en.Language != "en" || len(en.Overlays) != 2 {
		t.Fatalf("caption-2 = %+v", en)
	}
	first, second := en.Overlays[0], en.Overlays[1]
	if first.Text != "Hello" || first.At != 1 || first.For != 1.5 || first.Preset != "neon" || toFloat(first.Style["fontSize"]) != 32 || first.Style["color"] != "#ffcc00" {
		t.Fatalf("first cue = %+v", first)
	}
	if second.Text != "Vivat" || second.At != 3.5 || second.For != 1 {
		t.Fatalf("second cue = %+v", second)
	}

	// rename / remove marker, clear / dedupe subtitles
	cleaned := applyOps(t, next,
		Op{"op": "rename_marker", "id": next.Markers[0].ID, "name": "intro"},
		Op{"op": "remove_marker", "id": next.Markers[1].ID},
		Op{"op": "add_subtitles", "trackId": "caption-2", "cues": []any{map[string]any{"start": 3.51, "end": 4.5, "text": "Vivat"}}},
	)
	if len(cleaned.Markers) != 1 || cleaned.Markers[0].Name != "intro" {
		t.Fatalf("markers after rename/remove = %+v", cleaned.Markers)
	}
	deduped := applyOps(t, cleaned, Op{"op": "dedupe_subtitles", "trackId": "caption-2"})
	found2 := 0
	for _, tr := range deduped.Tracks {
		if tr.ID == "caption-2" {
			for _, o := range tr.Overlays {
				if o.Text == "Vivat" {
					found2++
				}
			}
		}
	}
	if found2 != 1 {
		t.Fatalf("dedupe kept %d Vivat cues", found2)
	}
	cleared := applyOps(t, deduped,
		Op{"op": "clear_subtitles", "trackId": "caption-2"},
		Op{"op": "remove_track", "trackId": "caption-2"},
	)
	for _, tr := range cleared.Tracks {
		if tr.ID == "caption-2" {
			t.Fatalf("track not removed: %+v", tr)
		}
	}
	if len(cleared.Tracks[1].Overlays) != 1 {
		t.Fatalf("other caption track untouched: %+v", cleared.Tracks[1].Overlays)
	}
}

func TestOverlayMoveAndTakesAndClipMarkers(t *testing.T) {
	doc := baseDoc(t)
	next := applyOps(t, doc,
		Op{"op": "add_track", "kind": "caption", "id": "caption-fr"},
		Op{"op": "move_overlay", "id": doc.Tracks[1].Overlays[0].ID, "trackId": "caption-fr"},
		Op{"op": "add_clip_take", "id": "hook", "src": "take2.mp4"},
		Op{"op": "add_clip_marker", "clipId": "hook", "time": 0.25, "name": "wave", "color": "green"},
		Op{"op": "set_generation", "id": "hook", "model": "seedream", "prompt": "a cat", "params": map[string]any{"seed": 1.0}},
	)
	var fr Track
	for _, tr := range next.Tracks {
		if tr.ID == "caption-fr" {
			fr = tr
		}
	}
	if len(fr.Overlays) != 1 || len(next.Tracks[1].Overlays) != 0 {
		t.Fatalf("move_overlay failed: fr=%+v src=%+v", fr.Overlays, next.Tracks[1].Overlays)
	}
	h := next.Tracks[0].Clips[0]
	if len(h.Takes) != 1 || h.Takes[0] != "take2.mp4" {
		t.Fatalf("takes = %v", h.Takes)
	}
	if len(h.Markers) != 1 || h.Markers[0].Name != "wave" || h.Markers[0].Color != "green" {
		t.Fatalf("clip markers = %+v", h.Markers)
	}
	if h.Generation == nil || h.Generation["model"] != "seedream" || h.Generation["prompt"] != "a cat" {
		t.Fatalf("generation = %+v", h.Generation)
	}
	switched := applyOps(t, next,
		Op{"op": "set_clip_take", "id": "hook", "src": "take2.mp4"},
		Op{"op": "update_clip_marker", "clipId": "hook", "markerId": h.Markers[0].ID, "name": "jump", "color": "blue"},
	)
	h2 := switched.Tracks[0].Clips[0]
	if h2.Src != "take2.mp4" || len(h2.Takes) != 1 || h2.Takes[0] != "green.png" {
		t.Fatalf("set_clip_take = %+v", h2)
	}
	if h2.Markers[0].Name != "jump" || h2.Markers[0].Color != "blue" {
		t.Fatalf("clip marker update = %+v", h2.Markers[0])
	}
	if _, ok := h2.Generation["prompt"]; !ok {
		t.Fatalf("generation must survive unrelated ops: %+v", h2.Generation)
	}
	final := applyOps(t, switched,
		Op{"op": "remove_clip_take", "id": "hook", "src": "green.png"},
		Op{"op": "remove_clip_marker", "clipId": "hook", "markerId": h.Markers[0].ID},
		Op{"op": "set_generation", "id": "hook", "clear": true},
	)
	h3 := final.Tracks[0].Clips[0]
	if h3.Takes != nil || h3.Markers != nil || h3.Generation != nil {
		t.Fatalf("final clip = %+v", h3)
	}
}

func TestCheckAndPreview(t *testing.T) {
	dir := t.TempDir()
	doc, _, err := ParseTLML(richTLML)
	if err != nil {
		t.Fatal(err)
	}
	doc.Revision = 1
	// richTLML: mask mk2 shares c1 (valid); cue on caption track valid.
	file := filepath.Join(dir, DefaultSourceFile)
	if err := os.WriteFile(file, []byte(PrintTLML(doc)), 0o644); err != nil {
		t.Fatal(err)
	}
	report := CheckFile(dir)
	if !report.OK || report.Revision != 1 || report.Clips == 0 || report.Masks != 2 || len(report.Issues) != 0 {
		t.Fatalf("check report = %+v", report)
	}
	// overlapping items on one track
	overlap := baseDoc(t)
	overlap.Tracks[1].Overlays = append(overlap.Tracks[1].Overlays, Overlay{ID: "q2", Kind: "caption", Text: "x", At: 1, For: 2})
	bad := filepath.Join(t.TempDir(), DefaultSourceFile)
	if err := os.WriteFile(bad, []byte(PrintTLML(overlap)), 0o644); err != nil {
		t.Fatal(err)
	}
	rep2 := CheckFile(bad)
	if !rep2.OK || len(rep2.Issues) == 0 || rep2.Issues[0].Code != "item-overlap" || rep2.Issues[0].Severity != "warning" {
		t.Fatalf("overlap report = %+v", rep2)
	}
	// mask pointing at a missing clip
	missing := baseDoc(t)
	missing.Masks = []Mask{{ID: "m1", ClipID: "nope", Shape: "rectangle", W: 0.5, H: 0.5, Opacity: 1}}
	bad2 := filepath.Join(t.TempDir(), DefaultSourceFile)
	if err := os.WriteFile(bad2, []byte(PrintTLML(missing)), 0o644); err != nil {
		t.Fatal(err)
	}
	rep3 := CheckFile(bad2)
	if rep3.OK || len(rep3.Issues) == 0 || rep3.Issues[0].Code != "mask-clip-missing" {
		t.Fatalf("mask report = %+v", rep3)
	}

	// preview: served over loopback HTTP; runtime and assets are served by the Go server
	info, err := StartPreviewServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer info.Close()
	if !strings.HasPrefix(info.URL, "http://127.0.0.1:") || !strings.HasSuffix(info.URL, "/index.tlml.html") {
		t.Fatalf("preview info = %+v", info)
	}
	if _, err := os.Stat(filepath.Join(dir, RuntimeFile)); !os.IsNotExist(err) {
		t.Fatalf("preview must not write runtime files beside the source: %v", err)
	}
	resp, err := http.Get(info.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "timeline-runtime.js") {
		t.Fatalf("preview page = %d %s", resp.StatusCode, body)
	}
	legacyDir := t.TempDir()
	legacy := filepath.Join(legacyDir, DefaultSourceFile)
	if err := os.WriteFile(legacy, []byte(`<!doctype html><meta charset="utf-8">
<script type="text/tlml" id="timeline-source"><timeline width="10" height="10"><track kind="video"><clip src="a.png" for="1s"/></track></timeline></script>`), 0o644); err != nil {
		t.Fatal(err)
	}
	old, err := StartPreviewServer(legacyDir)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if !strings.HasSuffix(old.URL, "/index.tlml.html") {
		t.Fatalf("legacy preview info = %+v", old)
	}
	oldResp, err := http.Get(old.URL)
	if err != nil {
		t.Fatal(err)
	}
	wrapped, _ := io.ReadAll(oldResp.Body)
	oldResp.Body.Close()
	if oldResp.StatusCode != 200 || !strings.Contains(string(wrapped), `<script src="timeline-runtime.js"></script>`) {
		t.Fatalf("legacy preview page = %d %s", oldResp.StatusCode, wrapped)
	}
}

func TestRenderClipsIncludesMasksAndOverlayFields(t *testing.T) {
	doc, _, err := ParseTLML(richTLML)
	if err != nil {
		t.Fatal(err)
	}
	clips := doc.RenderClips("")
	if len(clips) == 0 {
		t.Fatal("no clips")
	}
	masks, _ := clips[0]["masks"].([]map[string]any)
	if len(masks) != 2 || masks[0]["shape"] != "ellipse" || masks[0]["width"] != 0.5 {
		t.Fatalf("render masks = %+v", clips[0]["masks"])
	}
	ovs := doc.RenderOverlays("")
	if len(ovs) != 1 || ovs[0]["text"] != "你好" {
		t.Fatalf("overlays = %+v", ovs)
	}
}
