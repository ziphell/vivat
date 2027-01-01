package protocol

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestSeedance26OfficialPlugin(t *testing.T) {
	adapter := officialPackageAdapter(t, "volcengine-ark-seedance-26.yingce-plugin", "volcengine-ark-seedance-26")
	yes := true

	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "doubao-seedance-2-6-261215", Prompt: "seedance 2.6", Resolution: "4K", AspectRatio: "16:9", Duration: 12, GenerateAudio: &yes, Watermark: true,
		Images: []MediaReference{{Kind: "image", Role: "reference_image", URL: "https://example.test/ref.png"}},
		Videos: []MediaReference{{Kind: "video", Role: "reference_video", URL: "https://example.test/ref.mp4"}},
		Audios: []MediaReference{{Kind: "audio", Role: "reference_audio", URL: "https://example.test/ref.mp3"}},
		ProviderOptions: map[string]map[string]any{"volcengine-ark-seedance-26": {
			"omni_reference_task_type": "reference",
			"output_format":            "mov",
			"return_last_frame":        true,
			"priority":                 3,
			"execution_expires_after":  7200,
			"safety_identifier":        "hash-user",
		}},
	}})
	if err != nil {
		t.Fatalf("v26 build: %v", err)
	}
	if spec.Path != "/api/v3/contents/generations/tasks" {
		t.Fatalf("v26 path = %q", spec.Path)
	}
	body := manifestTestBody(t, spec)
	if body["model"] != "doubao-seedance-2-6-261215" || body["resolution"] != "4k" || body["ratio"] != "16:9" || body["duration"] != float64(12) {
		t.Fatalf("v26 base body = %#v", body)
	}
	if body["generate_audio"] != true || body["watermark"] != true || body["omni_reference_task_type"] != "reference" || body["output_format"] != "mov" || body["return_last_frame"] != true {
		t.Fatalf("v26 options body = %#v", body)
	}
	if body["priority"] != float64(3) || body["execution_expires_after"] != float64(7200) || body["safety_identifier"] != "hash-user" {
		t.Fatalf("v26 task options = %#v", body)
	}
	if _, hasDraft := body["draft"]; hasDraft {
		t.Fatalf("v26 must not send draft: %#v", body)
	}
	contents, _ := body["content"].([]any)
	if len(contents) != 4 {
		t.Fatalf("v26 content = %#v", contents)
	}
	seen := map[string]bool{}
	for _, raw := range contents {
		if m, ok := raw.(map[string]any); ok {
			if typ, _ := m["type"].(string); typ != "" {
				seen[typ] = true
			}
		}
	}
	if !seen["text"] || !seen["image_url"] || !seen["video_url"] || !seen["audio_url"] {
		t.Fatalf("v26 content types = %#v", seen)
	}

	// Flash supports 1080p, but rejects 4k; standard rejects 480p.
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "doubao-seedance-2-6-flash-261215", Prompt: "flash", Resolution: "1080P",
	}}); err != nil {
		t.Fatalf("flash 1080p build: %v", err)
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "doubao-seedance-2-6-flash-261215", Prompt: "flash", Resolution: "4k",
	}}); err == nil || !strings.Contains(err.Error(), "480p/720p/1080p") {
		t.Fatalf("flash 4k error = %v", err)
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "doubao-seedance-2-6-261215", Prompt: "std", Resolution: "480p",
	}}); err == nil || !strings.Contains(err.Error(), "720p/1080p/4k") {
		t.Fatalf("standard 480p error = %v", err)
	}

	// Flash image cap is 10; standard allows more than 10.
	flashImages := make([]MediaReference, 11)
	for i := range flashImages {
		flashImages[i] = MediaReference{Kind: "image", Role: "reference_image", URL: "https://example.test/i.png"}
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "doubao-seedance-2-6-flash-261215", Prompt: "flash", Images: flashImages,
	}}); err == nil || !strings.Contains(err.Error(), "Flash 10 张") {
		t.Fatalf("flash image limit error = %v", err)
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "doubao-seedance-2-6-261215", Prompt: "std", Images: flashImages,
	}}); err != nil {
		t.Fatalf("standard 11 images should pass: %v", err)
	}

	// 2.6 does not support draft mode.
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "doubao-seedance-2-6-261215", Prompt: "draft",
		ProviderOptions: map[string]map[string]any{"volcengine-ark-seedance-26": {"draft": true}},
	}}); err == nil || !strings.Contains(err.Error(), "不支持样片模式") {
		t.Fatalf("v26 draft error = %v", err)
	}

	// Edit forces adaptive ratio and -1 duration.
	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "doubao-seedance-2-6-261215", Prompt: "edit video", AspectRatio: "16:9", Duration: 10,
		Videos:          []MediaReference{{Kind: "video", Role: "reference_video", URL: "https://example.test/in.mp4"}},
		ProviderOptions: map[string]map[string]any{"volcengine-ark-seedance-26": {"omni_reference_task_type": "edit"}},
	}})
	if err != nil {
		t.Fatalf("v26 edit build: %v", err)
	}
	body = manifestTestBody(t, spec)
	if body["ratio"] != "adaptive" || body["duration"] != float64(-1) {
		t.Fatalf("v26 edit body = %#v", body)
	}

	pollSpec, err := adapter.BuildPoll(context.Background(), PollContext{TaskID: "t-1"})
	if err != nil || pollSpec.Path != "/api/v3/contents/generations/tasks/t-1" {
		t.Fatalf("v26 poll = %+v err=%v", pollSpec, err)
	}
	cancelSpec, err := adapter.BuildCancel(context.Background(), PollContext{TaskID: "t-1"})
	if err != nil || cancelSpec.Method != "DELETE" || cancelSpec.Path != "/api/v3/contents/generations/tasks/t-1" {
		t.Fatalf("v26 cancel = %+v err=%v", cancelSpec, err)
	}
	parsed, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "t-1"}, []byte(`{"id":"t-1","status":"succeeded","content":{"video_url":"https://cdn.example/v.mp4","last_frame_url":"https://cdn.example/f.png"},"usage":{"completion_tokens":10}}`))
	if err != nil || parsed.Status != StatusSucceeded || parsed.Result == nil || len(parsed.Result.Videos) != 1 || len(parsed.Result.Images) != 1 || parsed.Result.Videos[0].URL != "https://cdn.example/v.mp4" {
		t.Fatalf("v26 poll parse = %+v err=%v", parsed, err)
	}
}

func TestTokendanceSeedance26Provider(t *testing.T) {
	data, err := os.ReadFile("../../plugin-packages/tokendance/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	adapters, err := LoadInstalledProviders(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Adapter{}
	for _, a := range adapters {
		byID[a.Metadata().ID] = a
	}
	td := byID["tokendance-seedance-26"]
	if td == nil {
		t.Fatal("missing tokendance-seedance-26")
	}
	yes := true
	spec, err := td.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "seedance-2.6", Prompt: "td seedance 2.6", Resolution: "1080P", AspectRatio: "16:9", Duration: 8, GenerateAudio: &yes, Watermark: false,
		Images: []MediaReference{{Kind: "image", Role: "reference_image", URL: "https://example.test/i.png"}},
		ProviderOptions: map[string]map[string]any{"tokendance-seedance-26": {
			"output_format":            "mp4",
			"return_last_frame":        true,
			"omni_reference_task_type": "reference",
		}},
	}})
	if err != nil {
		t.Fatalf("td v26 build: %v", err)
	}
	if spec.Path != "/v3/generations/tasks" {
		t.Fatalf("td v26 path = %q", spec.Path)
	}
	body := manifestTestBody(t, spec)
	if body["model"] != "seedance-2.6" || body["resolution"] != "1080p" || body["ratio"] != "16:9" || body["duration"] != float64(8) || body["generate_audio"] != true || body["watermark"] != false {
		t.Fatalf("td v26 body = %#v", body)
	}
	if body["output_format"] != "mp4" || body["return_last_frame"] != true || body["omni_reference_task_type"] != "reference" {
		t.Fatalf("td v26 options = %#v", body)
	}
	contents, _ := body["content"].([]any)
	if len(contents) != 2 {
		t.Fatalf("td v26 content = %#v", contents)
	}
	if _, hasDraft := body["draft"]; hasDraft {
		t.Fatalf("td v26 must not send draft: %#v", body)
	}
	pollSpec, err := td.BuildPoll(context.Background(), PollContext{TaskID: "t-9"})
	if err != nil || pollSpec.Path != "/v3/generations/tasks/t-9" {
		t.Fatalf("td v26 poll = %+v err=%v", pollSpec, err)
	}
	cancelSpec, err := td.BuildCancel(context.Background(), PollContext{TaskID: "t-9"})
	if err != nil || cancelSpec.Method != "DELETE" || cancelSpec.Path != "/v3/generations/tasks/t-9" {
		t.Fatalf("td v26 cancel = %+v err=%v", cancelSpec, err)
	}
	if _, err := td.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "seedance-2.6-flash", Prompt: "bad", Resolution: "4k",
	}}); err == nil || !strings.Contains(err.Error(), "TokenDance Seedance 2.6") {
		t.Fatalf("td v26 flash 4k error = %v", err)
	}
	if _, err := td.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "seedance-2.6", Prompt: "bad",
		ProviderOptions: map[string]map[string]any{"tokendance-seedance-26": {"draft": true}},
	}}); err == nil || !strings.Contains(err.Error(), "不支持样片模式") {
		t.Fatalf("td v26 draft error = %v", err)
	}
}
