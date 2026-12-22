package protocol

import (
	"os"
	"testing"
)

func TestResolveModeSeedAudio(t *testing.T) {
	data, err := os.ReadFile("../../plugin-packages/volcengine-ark-audio/manifest.json")
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	adapter, err := LoadManifest(data)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	modes := adapter.Metadata().Modes
	if len(modes) != 4 {
		t.Fatalf("modes = %+v, want 4", modes)
	}
	audio := MediaReference{URL: "https://example.com/a.mp3", Kind: "audio"}
	image := MediaReference{URL: "https://example.com/a.png", Kind: "image"}
	video := MediaReference{URL: "https://example.com/a.mp4", Kind: "video"}
	cases := []struct {
		name string
		req  GenerationRequest
		want string
	}{
		{"text only", GenerationRequest{Capability: CapabilityAudio, Prompt: "hello"}, "t2a"},
		{"ref audio", GenerationRequest{Capability: CapabilityAudio, Prompt: "x", Audios: []MediaReference{audio}}, "ta2a"},
		{"ref image", GenerationRequest{Capability: CapabilityAudio, Prompt: "x", Images: []MediaReference{image}}, "ti2a"},
		{"ref video", GenerationRequest{Capability: CapabilityAudio, Prompt: "x", Videos: []MediaReference{video}}, "video_ref"},
		{"audio+video", GenerationRequest{Capability: CapabilityAudio, Prompt: "x", Audios: []MediaReference{audio}, Videos: []MediaReference{video}}, "video_ref"},
		{"voice option", GenerationRequest{
			Capability:      CapabilityAudio,
			Prompt:          "x",
			ProviderOptions: map[string]map[string]any{"volcengine-ark-audio": {"voice": "zh_female"}},
		}, "ta2a"},
	}
	for _, tc := range cases {
		if got := ResolveMode(modes, tc.req); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestResolveModeDefaultAndSeparate(t *testing.T) {
	for _, tc := range []struct {
		file string
		want string
	}{
		{"volcengine-ark-audio-separate", "separate"},
		{"volcengine-ark-video-dubbing", "dubbing"},
	} {
		data, err := os.ReadFile("../../plugin-packages/" + tc.file + "/manifest.json")
		if err != nil {
			t.Fatalf("read %s: %v", tc.file, err)
		}
		adapter, err := LoadManifest(data)
		if err != nil {
			t.Fatalf("load %s: %v", tc.file, err)
		}
		if got := ResolveMode(adapter.Metadata().Modes, GenerationRequest{Capability: CapabilityAudio}); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.file, got, tc.want)
		}
	}
	if got := ResolveMode(nil, GenerationRequest{}); got != "" {
		t.Fatalf("no modes: got %q, want empty", got)
	}
}

func TestResolveModeWithEstimate(t *testing.T) {
	data, err := os.ReadFile("../../plugin-packages/volcengine-ark-video-dubbing/manifest.json")
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	adapter, err := LoadManifest(data)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	id, estimate := ResolveModeWithEstimate(adapter.Metadata().Modes, GenerationRequest{Capability: CapabilityVideo})
	if id != "dubbing" || estimate["audio_out_seconds"] != "video_in_seconds" {
		t.Fatalf("mode = %q estimate = %v", id, estimate)
	}

	separate, err := os.ReadFile("../../plugin-packages/volcengine-ark-audio-separate/manifest.json")
	if err != nil {
		t.Fatalf("read separate manifest: %v", err)
	}
	sepAdapter, err := LoadManifest(separate)
	if err != nil {
		t.Fatalf("load separate manifest: %v", err)
	}
	id, estimate = ResolveModeWithEstimate(sepAdapter.Metadata().Modes, GenerationRequest{Capability: CapabilityAudio})
	if id != "separate" || estimate["track_seconds"] != "audio_in_seconds" {
		t.Fatalf("separate mode = %q estimate = %v", id, estimate)
	}
}
