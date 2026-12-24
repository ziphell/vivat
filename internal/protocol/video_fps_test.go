package protocol

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestManifestVideoFPSMapping(t *testing.T) {
	req := GenerationRequest{
		Capability: CapabilityText, Model: "m", Prompt: "describe the clip",
		VideoFPS: 2,
		Videos:   []MediaReference{{Kind: "video", URL: "https://example.test/a.mp4"}},
	}
	vals := manifestRequestValues(req)
	if vals["videoFps"] != float64(2) {
		t.Fatalf("request.videoFps = %#v, want 2", vals["videoFps"])
	}
	textInput, _ := vals["textInput"].(map[string]any)
	if textInput["videoFps"] != float64(2) {
		t.Fatalf("textInput.videoFps = %#v", textInput["videoFps"])
	}
	parts, _ := textInput["parts"].([]any)
	foundFPS := false
	for _, raw := range parts {
		part, _ := raw.(map[string]any)
		if part["type"] == "video" && part["fps"] == float64(2) {
			foundFPS = true
		}
	}
	if !foundFPS {
		t.Fatalf("video part missing fps: %#v", parts)
	}
	if got := manifestRequestValues(GenerationRequest{Capability: CapabilityText, Model: "m"})["videoFps"]; got != nil {
		t.Fatalf("unset videoFps = %#v, want nil", got)
	}
}

func TestManifestVideoFPSBodyMapping(t *testing.T) {
	a := mappingTestAdapter(ManifestOperation{
		Method: "POST", Path: "/v1/analyze", ContentType: "application/json",
		Body: map[string]any{
			"model": map[string]any{"$ref": "request.model"},
			"fps":   map[string]any{"$omitEmpty": map[string]any{"$ref": "request.videoFps"}},
			"parts": map[string]any{"$ref": "request.textInput.parts"},
		},
	}, CapabilityText)
	req := GenerationRequest{
		Capability: CapabilityText, Model: "m", Prompt: "describe",
		VideoFPS: 1.5,
		Videos:   []MediaReference{{Kind: "video", URL: "https://example.test/a.mp4"}},
	}
	spec, err := a.BuildCreate(context.Background(), RequestContext{Request: req})
	if err != nil {
		t.Fatal(err)
	}
	body := manifestTestBody(t, spec)
	if body["fps"] != 1.5 {
		t.Fatalf("mapped fps = %#v, want 1.5 (body %#v)", body["fps"], body)
	}
	bodyJSON, _ := json.Marshal(body)
	if !strings.Contains(string(bodyJSON), `"fps":1.5`) {
		t.Fatalf("body json missing fps: %s", bodyJSON)
	}
	req.VideoFPS = 0
	spec, err = a.BuildCreate(context.Background(), RequestContext{Request: req})
	if err != nil {
		t.Fatal(err)
	}
	body = manifestTestBody(t, spec)
	if _, exists := body["fps"]; exists {
		t.Fatalf("unset videoFps should be omitted: %#v", body["fps"])
	}
}
