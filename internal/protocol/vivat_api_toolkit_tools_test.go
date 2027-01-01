package protocol

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVivatAPIToolkitToolProviders(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "manifests", "vivat-api", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	adapters, err := LoadInstalledProviders(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Adapter{}
	for _, a := range adapters {
		md := a.Metadata()
		if strings.Contains(strings.ToLower(md.ID+md.Name+md.Description), "mediakit") || strings.Contains(md.ID, "volcengine-mediakit") {
			t.Fatalf("vivat-api provider leaks MediaKit branding: %s / %s", md.ID, md.Name)
		}
		byID[md.ID] = a
	}
	for _, id := range []string{
		"vivat-api-toolkit-image-enhance", "vivat-api-toolkit-cutout",
		"vivat-api-toolkit-video-enhance", "vivat-api-toolkit-video-matte",
		"vivat-api-toolkit-separate-voice", "vivat-api-toolkit-video-depth",
	} {
		if byID[id] == nil {
			t.Fatalf("%s missing", id)
		}
	}
	cases := []struct {
		id, model string
		req       GenerationRequest
		wantModel string
		wantInput string
	}{
		{
			id: "vivat-api-toolkit-video-enhance", model: "vivat-api-toolkit-video-enhance",
			req: GenerationRequest{Capability: CapabilityVideo, Model: "vivat-api-toolkit-video-enhance", Prompt: "p",
				Videos: []MediaReference{{URL: "https://cdn.example/in.mp4"}}, Resolution: "1080P",
				ProviderOptions: map[string]map[string]any{"vivat-api-toolkit-video-enhance": {"fps": 30}}},
			wantModel: "vivat/toolkit-video-enhance", wantInput: "https://cdn.example/in.mp4",
		},
		{
			id: "vivat-api-toolkit-video-matte", model: "vivat-api-toolkit-video-matte",
			req: GenerationRequest{Capability: CapabilityVideo, Model: "vivat/toolkit-video-matte-portrait",
				Videos:          []MediaReference{{URL: "https://cdn.example/in.mp4"}},
				ProviderOptions: map[string]map[string]any{"vivat-api-toolkit-video-matte": {"format": "MOV"}}},
			wantModel: "vivat/toolkit-video-matte-portrait", wantInput: "https://cdn.example/in.mp4",
		},
		{
			id: "vivat-api-toolkit-separate-voice", model: "vivat-api-toolkit-separate-voice",
			req: GenerationRequest{Capability: CapabilityAudio, Model: "vivat/toolkit-voice-separate",
				Audios:          []MediaReference{{URL: "https://cdn.example/in.mp3"}},
				ProviderOptions: map[string]map[string]any{"vivat-api-toolkit-separate-voice": {"scene": "Drama"}}},
			wantModel: "vivat/toolkit-voice-separate", wantInput: "https://cdn.example/in.mp3",
		},
		{
			id: "vivat-api-toolkit-video-depth", model: "vivat-api-toolkit-video-depth",
			req: GenerationRequest{Capability: CapabilityVideo, Model: "vivat-api-toolkit-video-depth",
				Videos: []MediaReference{{URL: "https://cdn.example/in.mp4"}}},
			wantModel: "vivat/toolkit-video-depth", wantInput: "https://cdn.example/in.mp4",
		},
	}
	for _, c := range cases {
		spec, err := byID[c.id].BuildCreate(context.Background(), RequestContext{Request: c.req})
		if err != nil {
			t.Fatalf("%s build: %v", c.id, err)
		}
		if spec.Path != "/v1/tools/invoke" {
			t.Fatalf("%s path = %q", c.id, spec.Path)
		}
		body := manifestTestBody(t, spec)
		if body["model"] != c.wantModel {
			t.Fatalf("%s model = %#v, want %s", c.id, body["model"], c.wantModel)
		}
		input, _ := body["input"].(map[string]any)
		if input == nil {
			t.Fatalf("%s missing input: %#v", c.id, body)
		}
		found := false
		for _, v := range input {
			if s, ok := v.(string); ok && s == c.wantInput {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s input media = %#v", c.id, input)
		}
	}
}
