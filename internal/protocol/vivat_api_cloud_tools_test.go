package protocol

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVivatAPICloudToolProviders(t *testing.T) {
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
		"vivat-api-cloud-image-enhance", "vivat-api-cloud-cutout",
		"vivat-api-cloud-video-enhance", "vivat-api-cloud-video-matte",
		"vivat-api-cloud-separate-voice", "vivat-api-cloud-video-depth",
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
			id: "vivat-api-cloud-video-enhance", model: "vivat-api-cloud-video-enhance",
			req: GenerationRequest{Capability: CapabilityVideo, Model: "vivat-api-cloud-video-enhance", Prompt: "p",
				Videos: []MediaReference{{URL: "https://cdn.example/in.mp4"}}, Resolution: "1080P",
				ProviderOptions: map[string]map[string]any{"vivat-api-cloud-video-enhance": {"fps": 30}}},
			wantModel: "vivat/cloud-video-enhance", wantInput: "https://cdn.example/in.mp4",
		},
		{
			id: "vivat-api-cloud-video-matte", model: "vivat-api-cloud-video-matte",
			req: GenerationRequest{Capability: CapabilityVideo, Model: "vivat/cloud-video-matte-portrait",
				Videos:          []MediaReference{{URL: "https://cdn.example/in.mp4"}},
				ProviderOptions: map[string]map[string]any{"vivat-api-cloud-video-matte": {"format": "MOV"}}},
			wantModel: "vivat/cloud-video-matte-portrait", wantInput: "https://cdn.example/in.mp4",
		},
		{
			id: "vivat-api-cloud-separate-voice", model: "vivat-api-cloud-separate-voice",
			req: GenerationRequest{Capability: CapabilityAudio, Model: "vivat/cloud-voice-separate",
				Audios:          []MediaReference{{URL: "https://cdn.example/in.mp3"}},
				ProviderOptions: map[string]map[string]any{"vivat-api-cloud-separate-voice": {"scene": "Drama"}}},
			wantModel: "vivat/cloud-voice-separate", wantInput: "https://cdn.example/in.mp3",
		},
		{
			id: "vivat-api-cloud-video-depth", model: "vivat-api-cloud-video-depth",
			req: GenerationRequest{Capability: CapabilityVideo, Model: "vivat-api-cloud-video-depth",
				Videos: []MediaReference{{URL: "https://cdn.example/in.mp4"}}},
			wantModel: "vivat/cloud-video-depth", wantInput: "https://cdn.example/in.mp4",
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
