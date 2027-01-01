package protocol

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKlingOfficialPluginV3AndOmni(t *testing.T) {
	adapter := officialPackageAdapter(t, "kling-video.yingce-plugin", "kling-video")
	yes := true
	// v3 text-to-video with native audio
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-3.0", Prompt: "city at dawn", Resolution: "1080P", AspectRatio: "16:9", Duration: 5, GenerateAudio: &yes,
	}})
	if err != nil {
		t.Fatalf("t2v build: %v", err)
	}
	if spec.Path != "/text-to-video/kling-3.0" {
		t.Fatalf("t2v path = %q", spec.Path)
	}
	body := manifestTestBody(t, spec)
	if body["prompt"] != "city at dawn" {
		t.Fatalf("t2v body = %#v", body)
	}
	if _, hasModel := body["model"]; hasModel {
		t.Fatalf("official Kling body must not send model: %#v", body)
	}
	settings, _ := body["settings"].(map[string]any)
	if settings["resolution"] != "1080p" || settings["aspect_ratio"] != "16:9" || settings["duration"] != float64(5) || settings["audio"] != "native" || settings["multi_shot"] != true || settings["enhance_prompt"] != false {
		t.Fatalf("t2v settings = %#v", settings)
	}
	opts, _ := body["options"].(map[string]any)
	wm, _ := opts["watermark_info"].(map[string]any)
	if wm["enabled"] != false {
		t.Fatalf("t2v watermark options = %#v", body["options"])
	}

	// v3 image-to-video: first + last frame into contents, no aspect_ratio.
	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-3.0", Prompt: "pan slowly", Resolution: "720p", Duration: 5,
		Images: []MediaReference{
			{Kind: "image", Role: "first_frame", URL: "https://example.test/first.png"},
			{Kind: "image", Role: "last_frame", URL: "https://example.test/last.png"},
		},
	}})
	if err != nil {
		t.Fatalf("i2v build: %v", err)
	}
	if spec.Path != "/image-to-video/kling-3.0" {
		t.Fatalf("i2v path = %q", spec.Path)
	}
	body = manifestTestBody(t, spec)
	if _, hasPrompt := body["prompt"]; hasPrompt {
		t.Fatalf("i2v should use contents prompt: %#v", body)
	}
	contents, _ := body["contents"].([]any)
	if len(contents) != 3 {
		t.Fatalf("i2v contents = %#v", contents)
	}
	if first, _ := contents[0].(map[string]any); first["type"] != "prompt" || first["text"] != "pan slowly" {
		t.Fatalf("i2v prompt content = %#v", contents[0])
	}
	if first, _ := contents[1].(map[string]any); first["type"] != "first_frame" || first["url"] != "https://example.test/first.png" {
		t.Fatalf("i2v first frame = %#v", contents[1])
	}
	if last, _ := contents[2].(map[string]any); last["type"] != "last_frame" || last["url"] != "https://example.test/last.png" {
		t.Fatalf("i2v last frame = %#v", contents[2])
	}
	settings, _ = body["settings"].(map[string]any)
	if _, hasAspect := settings["aspect_ratio"]; hasAspect {
		t.Fatalf("i2v must omit aspect_ratio: %#v", settings)
	}
	if settings["audio"] != "off" || settings["enhance_prompt"] != false {
		t.Fatalf("i2v defaults = %#v", settings)
	}

	// o3 Omni: refer image + feature video + native audio.
	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-3.0-omni", Prompt: "move with reference video", Resolution: "1080p", AspectRatio: "16:9", Duration: 5, GenerateAudio: &yes,
		Images: []MediaReference{{Kind: "image", Role: "refer_image", URL: "https://example.test/ref.png"}},
		Videos: []MediaReference{{Kind: "video", Role: "feature_video", URL: "https://example.test/ref.mp4"}},
	}})
	if err != nil {
		t.Fatalf("omni build: %v", err)
	}
	if spec.Path != "/omni-video/kling-3.0-omni" {
		t.Fatalf("omni path = %q", spec.Path)
	}
	body = manifestTestBody(t, spec)
	contents, _ = body["contents"].([]any)
	seen := map[string]bool{}
	for _, raw := range contents {
		if m, ok := raw.(map[string]any); ok {
			if typ, _ := m["type"].(string); typ != "" {
				seen[typ] = true
			}
		}
	}
	if !seen["prompt"] || !seen["refer_image"] || !seen["feature_video"] {
		t.Fatalf("omni contents = %#v", contents)
	}
	settings, _ = body["settings"].(map[string]any)
	if settings["resolution"] != "1080p" || settings["audio"] != "native" || settings["aspect_ratio"] != "16:9" || settings["enhance_prompt"] != false {
		t.Fatalf("omni settings = %#v", settings)
	}

	// Prompt enhancement is opt-in; watermark flag overrides the default no-watermark output.
	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-3.0", Prompt: "enhanced", Watermark: true,
		ProviderOptions: map[string]map[string]any{"kling-video": {"enhance_prompt": true}},
	}})
	if err != nil {
		t.Fatalf("enhance build: %v", err)
	}
	body = manifestTestBody(t, spec)
	settings, _ = body["settings"].(map[string]any)
	opts, _ = body["options"].(map[string]any)
	wm, _ = opts["watermark_info"].(map[string]any)
	if settings["enhance_prompt"] != true || wm["enabled"] != true {
		t.Fatalf("enhance/watermark override body = %#v", body)
	}

	// Reference video requires omni model.
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-3.0", Prompt: "bad", Videos: []MediaReference{{Kind: "video", Role: "feature_video", URL: "https://example.test/ref.mp4"}},
	}}); err == nil || !strings.Contains(err.Error(), "kling-3.0-omni") {
		t.Fatalf("non-omni video ref error = %v", err)
	}

	// Create/poll response mapping: data.id then data[0].outputs[type=video].url.
	created, err := adapter.ParseCreate(context.Background(), []byte(`{"code":0,"message":"success","data":{"id":"kling-task-1","status":"submitted"}}`))
	if err != nil || created.TaskID != "kling-task-1" {
		t.Fatalf("create parse = %+v err=%v", created, err)
	}
	polled, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "kling-task-1"}, []byte(`{"code":0,"message":"success","data":[{"id":"kling-task-1","status":"succeeded","outputs":[{"type":"video","url":"https://cdn.example/out.mp4","duration":"5"}]}]}`))
	if err != nil || polled.Status != StatusSucceeded || polled.Result == nil || len(polled.Result.Videos) != 1 || polled.Result.Videos[0].URL != "https://cdn.example/out.mp4" {
		t.Fatalf("poll parse = %+v err=%v", polled, err)
	}
}

func loadVivatAPIProvider(t *testing.T, id string) Adapter {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "manifests", "vivat-api", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	adapters, err := LoadInstalledProviders(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range adapters {
		if a.Metadata().ID == id {
			return a
		}
	}
	t.Fatalf("provider %s not found", id)
	return nil
}

func TestVivatAPIKlingProviders(t *testing.T) {
	yes := true
	t2v := loadVivatAPIProvider(t, "vivat-api-kling-3-0-t2v")
	spec, err := t2v.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling/kling-3.0-t2v", Prompt: "city", Resolution: "1080P", AspectRatio: "16:9", Duration: 6, GenerateAudio: &yes,
	}})
	if err != nil {
		t.Fatalf("t2v build: %v", err)
	}
	if spec.Path != "/v1/videos" {
		t.Fatalf("t2v path = %q", spec.Path)
	}
	body := manifestTestBody(t, spec)
	if body["model"] != "kling/kling-3.0-t2v" || body["prompt"] != "city" {
		t.Fatalf("t2v body = %#v", body)
	}
	settings, _ := body["settings"].(map[string]any)
	if settings["resolution"] != "1080p" || settings["aspect_ratio"] != "16:9" || settings["duration"] != float64(6) || settings["audio"] != "native" || settings["enhance_prompt"] != false {
		t.Fatalf("t2v settings = %#v", settings)
	}

	i2v := loadVivatAPIProvider(t, "vivat-api-kling-3-0-i2v")
	spec, err = i2v.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling/kling-3.0-i2v", Prompt: "move", Resolution: "720p", Duration: 5,
		Images: []MediaReference{{Kind: "image", Role: "first_frame", URL: "https://example.test/first.png"}},
	}})
	if err != nil {
		t.Fatalf("i2v build: %v", err)
	}
	body = manifestTestBody(t, spec)
	contents, _ := body["contents"].([]any)
	if body["model"] != "kling/kling-3.0-i2v" || len(contents) != 2 {
		t.Fatalf("i2v body = %#v", body)
	}
	if m, _ := contents[1].(map[string]any); m["type"] != "first_frame" {
		t.Fatalf("i2v image content = %#v", contents[1])
	}

	omni := loadVivatAPIProvider(t, "vivat-api-kling-3-0-omni")
	spec, err = omni.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling/kling-3.0-omni", Prompt: "edit", Resolution: "1080p", Duration: 5,
		Images: []MediaReference{{Kind: "image", Role: "refer_image", URL: "https://example.test/ref.png"}},
		Videos: []MediaReference{{Kind: "video", Role: "base_video", URL: "https://example.test/base.mp4"}},
	}})
	if err != nil {
		t.Fatalf("omni build: %v", err)
	}
	body = manifestTestBody(t, spec)
	contents, _ = body["contents"].([]any)
	seen := map[string]bool{}
	for _, raw := range contents {
		if m, ok := raw.(map[string]any); ok {
			if typ, _ := m["type"].(string); typ != "" {
				seen[typ] = true
			}
		}
	}
	if !seen["refer_image"] || !seen["base_video"] {
		t.Fatalf("omni contents = %#v", contents)
	}
	settings, _ = body["settings"].(map[string]any)
	if settings["audio"] != "off" || settings["enhance_prompt"] != false {
		t.Fatalf("omni default settings = %#v", settings)
	}
}

func TestKlingOfficialPluginTurbo(t *testing.T) {
	adapter := officialPackageAdapter(t, "kling-video.yingce-plugin", "kling-video")

	// Turbo text-to-video.
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-3.0-turbo", Prompt: "turbo city", Resolution: "1080P", AspectRatio: "9:16", Duration: 6, Watermark: true,
	}})
	if err != nil {
		t.Fatalf("turbo t2v build: %v", err)
	}
	if spec.Path != "/text-to-video/kling-3.0-turbo" {
		t.Fatalf("turbo t2v path = %q", spec.Path)
	}
	body := manifestTestBody(t, spec)
	if body["prompt"] != "turbo city" {
		t.Fatalf("turbo t2v body = %#v", body)
	}
	settings, _ := body["settings"].(map[string]any)
	if settings["resolution"] != "1080p" || settings["aspect_ratio"] != "9:16" || settings["duration"] != float64(6) {
		t.Fatalf("turbo t2v settings = %#v", settings)
	}
	if _, hasAudio := settings["audio"]; hasAudio {
		t.Fatalf("turbo must omit audio: %#v", settings)
	}
	if _, hasMulti := settings["multi_shot"]; hasMulti {
		t.Fatalf("turbo must omit multi_shot: %#v", settings)
	}
	if _, hasEnhance := settings["enhance_prompt"]; hasEnhance {
		t.Fatalf("turbo must omit enhance_prompt: %#v", settings)
	}
	opts, _ := body["options"].(map[string]any)
	wm, _ := opts["watermark_info"].(map[string]any)
	if wm["enabled"] != true {
		t.Fatalf("turbo watermark = %#v", body["options"])
	}

	// Turbo image-to-video: single first frame only, no aspect_ratio/audio.
	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-3.0-turbo", Prompt: "turbo move", Resolution: "720p", Duration: 5,
		Images: []MediaReference{{Kind: "image", URL: "https://example.test/first.png"}},
	}})
	if err != nil {
		t.Fatalf("turbo i2v build: %v", err)
	}
	if spec.Path != "/image-to-video/kling-3.0-turbo" {
		t.Fatalf("turbo i2v path = %q", spec.Path)
	}
	body = manifestTestBody(t, spec)
	contents, _ := body["contents"].([]any)
	if len(contents) != 2 {
		t.Fatalf("turbo i2v contents = %#v", contents)
	}
	if c, _ := contents[1].(map[string]any); c["type"] != "first_frame" || c["url"] != "https://example.test/first.png" {
		t.Fatalf("turbo i2v frame = %#v", contents[1])
	}
	settings, _ = body["settings"].(map[string]any)
	if settings["resolution"] != "720p" || settings["duration"] != float64(5) {
		t.Fatalf("turbo i2v settings = %#v", settings)
	}
	if _, hasAspect := settings["aspect_ratio"]; hasAspect {
		t.Fatalf("turbo i2v must omit aspect_ratio: %#v", settings)
	}
	if _, hasAudio := settings["audio"]; hasAudio {
		t.Fatalf("turbo i2v must omit audio: %#v", settings)
	}

	// Turbo constraints.
	yes := true
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-3.0-turbo", Prompt: "bad", GenerateAudio: &yes,
	}}); err == nil || !strings.Contains(err.Error(), "不支持生成音频") {
		t.Fatalf("turbo audio error = %v", err)
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-3.0-turbo", Prompt: "bad", Resolution: "4k",
	}}); err == nil || !strings.Contains(err.Error(), "720p / 1080p") {
		t.Fatalf("turbo 4k error = %v", err)
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-3.0-turbo", Prompt: "bad", Images: []MediaReference{
			{Kind: "image", Role: "first_frame", URL: "https://example.test/a.png"},
			{Kind: "image", Role: "last_frame", URL: "https://example.test/b.png"},
		},
	}}); err == nil {
		t.Fatalf("turbo should reject multiple frames")
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-3.0-turbo", Prompt: "bad", Images: []MediaReference{
			{Kind: "image", Role: "last_frame", URL: "https://example.test/b.png"},
		},
	}}); err == nil {
		t.Fatalf("turbo should reject last_frame")
	}
}
