package timeline

import (
	"strings"
	"testing"
)

func TestRenderClipsHiddenTrackSemantics(t *testing.T) {
	doc := &Document{
		Width: 640, Height: 360, FPS: 30,
		Tracks: []Track{
			{ID: "base", Kind: "video", Clips: []Clip{{ID: "blue", Src: "blue.mp4", At: 0, For: 1}}},
			{ID: "top", Kind: "video", Hidden: true, Clips: []Clip{{ID: "red", Src: "red.mp4", At: 0, For: 1}}},
			{ID: "music", Kind: "audio", Hidden: true, Clips: []Clip{{ID: "bgm", Src: "music.mp3", At: 0, For: 3}}},
			{ID: "g", Kind: "graphics", Hidden: true, Overlays: []Overlay{{ID: "pip", Kind: "media", Src: "pip.mp4", At: 0, For: 1}}},
			{ID: "cap", Kind: "caption", Overlays: []Overlay{{ID: "q1", Kind: "caption", Text: "hi", At: 0, For: 1}}},
		},
	}
	clips := doc.RenderClips("")
	if len(clips) != 3 {
		t.Fatalf("clips = %d", len(clips))
	}
	// A hidden video track keeps its sound; only its picture is dropped.
	if clips[1]["hidden"] != true || clips[1]["muted"] != nil {
		t.Fatalf("hidden video clip = %v", clips[1])
	}
	// A hidden sound track has nothing else to drop, so it is silent.
	if clips[2]["hidden"] != true || clips[2]["muted"] != true {
		t.Fatalf("hidden audio clip = %v", clips[2])
	}
	overlays := doc.RenderOverlays("")
	if len(overlays) != 1 || overlays[0]["id"] != "q1" {
		t.Fatalf("overlays = %+v", overlays)
	}
	// Hidden overlay tracks drop their picture only; a hidden PiP still offers its sound.
	audioOverlays := doc.RenderAudioOverlays("")
	if len(audioOverlays) != 1 || audioOverlays[0]["id"] != "pip" {
		t.Fatalf("audioOverlays = %+v", audioOverlays)
	}
}

func TestFontPolicySkipsHiddenTracks(t *testing.T) {
	doc := &Document{
		Width: 640, Height: 360, FPS: 30,
		Tracks: []Track{
			{Kind: "video", Clips: []Clip{{ID: "blue", Src: "blue.mp4", At: 0, For: 1}}},
			{Kind: "caption", Hidden: true, Style: map[string]any{"fontFamily": "微软雅黑"},
				Overlays: []Overlay{{ID: "q1", Kind: "caption", Text: "隐藏字幕", At: 0, For: 1, Style: map[string]any{"fontFamily": "微软雅黑"}}}},
		},
	}
	if err := FontPolicyError(doc, t.TempDir(), false); err != nil {
		t.Fatalf("hidden track must not block export: %v", err)
	}
	// Unhiding brings the same font error back.
	doc.Tracks[1].Hidden = false
	if err := FontPolicyError(doc, t.TempDir(), false); err == nil || !strings.Contains(err.Error(), "restricted") {
		t.Fatalf("visible restricted font err = %v", err)
	}
}
