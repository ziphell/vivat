package timeline

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/render"
)

func TestExportSettingsPresets(t *testing.T) {
	doc := &Document{Width: 1920, Height: 1080, FPS: 30}
	resolved := ResolveExportSettings(doc, ExportSettings{})
	if resolved.Width != 1920 || resolved.Height != 1080 || resolved.FPS != 30 || resolved.Bitrate != 0 {
		t.Fatalf("defaults = %+v", resolved)
	}
	vertical, ok := FindExportPreset("vertical")
	if !ok || vertical.Settings.Width != 1080 || vertical.Settings.Height != 1920 || vertical.Settings.Bitrate != 6_000_000 {
		t.Fatalf("vertical preset = %+v", vertical)
	}
	resolved = ResolveExportSettings(doc, vertical.Settings)
	if resolved.Width != 1080 || resolved.Height != 1920 || resolved.FPS != 30 || resolved.Bitrate != 6_000_000 {
		t.Fatalf("resolved vertical = %+v", resolved)
	}
	// explicit numbers win; odd sizes snap to even; extremes clamp
	resolved = ResolveExportSettings(doc, ExportSettings{Width: 123, Height: 1, FPS: 999, Bitrate: 5_000_000_000})
	if resolved.Width != 124 || resolved.Height != 2 || resolved.FPS != 240 || resolved.Bitrate != exportMaxBitrate {
		t.Fatalf("clamped = %+v", resolved)
	}
	if _, ok := FindExportPreset("nope"); ok {
		t.Fatal("unknown preset must not resolve")
	}
	if len(ExportPresets()) != 7 {
		t.Fatalf("presets = %d", len(ExportPresets()))
	}
	// Loudness target travels on resolved settings, clamped to a deliverable range.
	if got := ResolveExportSettings(doc, ExportSettings{}).LoudnessTarget; got != 0 {
		t.Fatalf("default loudness target = %v", got)
	}
	if got := ResolveExportSettings(doc, ExportSettings{LoudnessTarget: -14}).LoudnessTarget; got != -14 {
		t.Fatalf("loudness target = %v", got)
	}
	if got := ResolveExportSettings(doc, ExportSettings{LoudnessTarget: 20}).LoudnessTarget; got != exportMaxLoudness {
		t.Fatalf("high loudness target = %v", got)
	}
	if got := ResolveExportSettings(doc, ExportSettings{LoudnessTarget: -120}).LoudnessTarget; got != exportMinLoudness {
		t.Fatalf("low loudness target = %v", got)
	}
	if got := ResolveExportSettings(doc, ExportSettings{LoudnessTarget: -14.26}).LoudnessTarget; got != -14.3 {
		t.Fatalf("rounded loudness target = %v", got)
	}
}

func TestSliceDocument(t *testing.T) {
	doc := &Document{
		Name: "Cut", Width: 1920, Height: 1080, FPS: 30,
		Markers: []Marker{{ID: "m0", At: 0.5, Name: "early"}, {ID: "m1", At: 4, Name: "mid"}, {ID: "m2", At: 9}},
		Masks:   []Mask{{ID: "mask1", ClipID: "c2", Shape: "rect", Opacity: 1, Keyframes: []map[string]any{{"time": 0.0}, {"time": 1.5}, {"time": 3.0}}}},
		Tracks: []Track{
			{Kind: "video", Clips: []Clip{
				{ID: "c1", Src: "a.mp4", At: 0, For: 3, In: 0}, // ends before the range
				{ID: "c2", Src: "b.mp4", At: 2, For: 6, In: 1, Speed: 2,
					Fade: &Fade{FadeIn: 1.2, FadeOut: 0.5}, Volume: f64p(0.8),
					Automation: []VolumePoint{{Time: 0, Value: 1}, {Time: 1, Value: 0.5}, {Time: 4, Value: 0.2}, {Time: 5, Value: 0.1}},
					Keyframes:  []map[string]any{{"time": 0.0, "transform": map[string]any{"x": 0.0}}, {"time": 1.0, "transform": map[string]any{"x": 0.5}}, {"time": 4.0, "transform": map[string]any{"x": 1.0}}},
					Transition: map[string]any{"kind": "crossfade", "duration": 0.4},
				},
				{ID: "c3", Src: "c.mp4", At: 5, For: 4, In: 0, Transition: map[string]any{"kind": "crossfade", "duration": 0.4}},
			}},
			{Kind: "caption", Overlays: []Overlay{
				{ID: "o1", Kind: "caption", Text: "early", At: 0, For: 2},
				{ID: "o2", Kind: "caption", Text: "mid", At: 2.5, For: 2},
				{ID: "o3", Kind: "caption", Text: "late", At: 7, For: 2},
			}},
		},
	}
	sliced := SliceDocument(doc, 3, 8)
	if sliced.Name != "Cut" || sliced.Width != 1920 {
		t.Fatalf("doc fields = %+v", sliced)
	}
	clips := sliced.Tracks[0].Clips
	if len(clips) != 2 {
		t.Fatalf("sliced clips = %+v", clips)
	}
	c2, c3 := clips[0], clips[1]
	// c2: overlap 3..8, head 1, tail 0, speed 2 → at 0, for 5, in 1+1*2=3, transition dropped (head cut)
	if c2.ID != "c2" || c2.At != 0 || c2.For != 5 || c2.In != 3 {
		t.Fatalf("c2 = %+v", c2)
	}
	if c2.Transition != nil {
		t.Fatal("transition must be dropped when the head is cut")
	}
	if c2.Fade == nil || math.Abs(c2.Fade.FadeIn-0.2) > 1e-9 || c2.Fade.FadeOut != 0.5 {
		t.Fatalf("c2 fade = %+v", c2.Fade)
	}
	if len(c2.Automation) != 3 || c2.Automation[0].Time != 0 || c2.Automation[0].Value != 0.5 || c2.Automation[1].Time != 3 || c2.Automation[2].Time != 4 {
		t.Fatalf("c2 automation = %+v", c2.Automation)
	}
	if len(c2.Keyframes) != 2 || math.Abs(toFloat(c2.Keyframes[0]["time"])) > 1e-9 || math.Abs(toFloat(c2.Keyframes[1]["time"])-3.0) > 1e-9 {
		t.Fatalf("c2 keyframes = %+v", c2.Keyframes)
	}
	// c3: overlap 5..8, head 0, in 0, for 3, keeps its transition
	if c3.ID != "c3" || c3.At != 2 || c3.For != 3 || c3.Transition == nil {
		t.Fatalf("c3 = %+v", c3)
	}
	// overlays: early ends at 2 (dropped), mid 2.5..4.5 → 0..1.5, late 7..8 → 4..5
	ovs := sliced.Tracks[1].Overlays
	if len(ovs) != 2 || ovs[0].ID != "o2" || ovs[0].At != 0 || ovs[0].For != 1.5 || ovs[1].ID != "o3" || ovs[1].At != 4 || ovs[1].For != 1 {
		t.Fatalf("overlays = %+v", ovs)
	}
	// markers: m1 at 4 → 1; m0 filtered; m2 filtered
	if len(sliced.Markers) != 1 || sliced.Markers[0].ID != "m1" || sliced.Markers[0].At != 1 {
		t.Fatalf("markers = %+v", sliced.Markers)
	}
	// mask keyframes reanchored by head=1: 0 dropped, 1.5→0.5, 3→2
	if len(sliced.Masks) != 1 || len(sliced.Masks[0].Keyframes) != 2 || math.Abs(toFloat(sliced.Masks[0].Keyframes[0]["time"])-0.5) > 1e-9 || math.Abs(toFloat(sliced.Masks[0].Keyframes[1]["time"])-2.0) > 1e-9 {
		t.Fatalf("masks = %+v", sliced.Masks)
	}
	// original untouched
	if len(doc.Tracks[0].Clips) != 3 || doc.Tracks[0].Clips[1].For != 6 || doc.Tracks[0].Clips[1].In != 1 {
		t.Fatalf("original mutated: %+v", doc.Tracks[0].Clips[1])
	}
}

func TestRenderClipsAudioFields(t *testing.T) {
	doc := &Document{
		Width: 100, Height: 100, FPS: 30,
		Tracks: []Track{
			{Kind: "video", Muted: true, Clips: []Clip{{ID: "v1", Src: "a.mp4", At: 0, For: 2, Volume: f64p(0.5)}}},
			{Kind: "audio", Clips: []Clip{{
				ID: "a1", Src: "music.mp3", At: 1, For: 3, Volume: f64p(0.8),
				Fade: &Fade{FadeIn: 0.5, FadeOut: 0.25}, Automation: []VolumePoint{{Time: 0, Value: 1}, {Time: 1, Value: 0.5}},
				AudioEffect: map[string]any{"highpass": 80.0, "normalize": true},
			}}},
		},
	}
	clips := doc.RenderClips("")
	video, audio := clips[0], clips[1]
	if video["muted"] != true || video["volume"] != 0.5 {
		t.Fatalf("video clip = %v", video)
	}
	if audio["volume"] != 0.8 || audio["fadeIn"] != 0.5 || audio["fadeOut"] != 0.25 || audio["muted"] != nil {
		t.Fatalf("audio clip = %v", audio)
	}
	if _, ok := audio["automation"].([]VolumePoint); !ok {
		t.Fatalf("audio automation = %T", audio["automation"])
	}
	if ae, ok := audio["audioEffect"].(map[string]any); !ok || ae["normalize"] != true {
		t.Fatalf("audioEffect = %v", audio["audioEffect"])
	}
	// solo on another track silences non-soloed tracks
	doc.Tracks = append(doc.Tracks, Track{Kind: "video", Solo: true, Clips: []Clip{{ID: "v2", Src: "b.mp4", At: 0, For: 1}}})
	clips = doc.RenderClips("")
	if clips[1]["muted"] != true {
		t.Fatalf("non-soloed audio must be muted while something is soloed: %v", clips[1])
	}
	if clips[2]["muted"] != nil {
		t.Fatalf("soloed clip must stay audible: %v", clips[2])
	}

	// media overlay mute is tri-state: omitted stays silent, explicit false plays
	mutedTrue := true
	mutedFalse := false
	doc2 := &Document{Width: 100, Height: 100, Tracks: []Track{{Kind: "graphics", Overlays: []Overlay{
		{ID: "o1", Kind: "media", Src: "p.mp4", At: 0, For: 1, Volume: f64p(0.5)},
		{ID: "o2", Kind: "media", Src: "p.mp4", At: 2, For: 1, Muted: &mutedFalse, Volume: f64p(0.7)},
		{ID: "o3", Kind: "media", Src: "p.mp4", At: 4, For: 1, Muted: &mutedTrue},
	}}}}
	ovs := doc2.RenderOverlays("")
	if _, has := ovs[0]["muted"]; has {
		t.Fatalf("omitted muted must stay omitted: %v", ovs[0])
	}
	if ovs[1]["muted"] != false || ovs[1]["volume"] != 0.7 {
		t.Fatalf("explicit muted:false = %v", ovs[1])
	}
	if ovs[2]["muted"] != true {
		t.Fatalf("explicit muted:true = %v", ovs[2])
	}
}

func TestExportRangeValidation(t *testing.T) {
	doc := &Document{Width: 32, Height: 32, FPS: 30, Tracks: []Track{{Kind: "video", Clips: []Clip{{Src: "a.png", At: 0, For: 4}}}}}
	host := &render.Host{}
	if _, err := Export(context.Background(), host, ExportOptions{Doc: doc, Range: &ExportRange{From: -1, To: 2}}); err == nil || !strings.Contains(err.Error(), "0 <= from < to") {
		t.Fatalf("negative from err = %v", err)
	}
	if _, err := Export(context.Background(), host, ExportOptions{Doc: doc, Range: &ExportRange{From: 5, To: 6}}); err == nil || !strings.Contains(err.Error(), "past the end") {
		t.Fatalf("past-end err = %v", err)
	}
	if _, err := Export(context.Background(), host, ExportOptions{Doc: doc, Range: &ExportRange{From: 3.99, To: 4.0}}); err == nil || !strings.Contains(err.Error(), "covers no clips") {
		t.Fatalf("empty range err = %v", err)
	}
}
