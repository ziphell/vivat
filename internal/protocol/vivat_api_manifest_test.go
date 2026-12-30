package protocol

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVivatAPIMinimaxPromptExpansionMapping(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "manifests", "vivat-api", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	adapters, err := LoadInstalledProviders(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	var adapter Adapter
	for _, a := range adapters {
		if a.Metadata().ID == "vivat-api-minimax-video" {
			adapter = a
			break
		}
	}
	if adapter == nil {
		t.Fatal("vivat-api-minimax-video not found")
	}
	// The protocol parameter documents the actual providerOptions namespace.
	foundParam := false
	for _, p := range adapter.Metadata().Parameters {
		if p.Name == "promptExpansionMode" {
			foundParam = true
			if p.Mapping != "providerOptions.vivat-api-minimax-video.prompt_expansion_mode" {
				t.Fatalf("promptExpansionMode mapping = %q", p.Mapping)
			}
		}
	}
	if !foundParam {
		t.Fatal("promptExpansionMode parameter missing")
	}

	// providerOptions path (namespaced model id).
	create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3-Max", Prompt: "a cat", Duration: 5,
		ProviderOptions: map[string]map[string]any{"vivat-api-minimax-video": {"prompt_expansion_mode": "disabled"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	body := manifestTestBody(t, create)
	extra, _ := body["extra"].(map[string]any)
	if extra["prompt_expansion_mode"] != "disabled" {
		t.Fatalf("body.extra = %#v", body["extra"])
	}

	// --extra prompt_expansion_mode fallback also works.
	createExtra, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3-Max", Prompt: "a cat", Duration: 5,
		Extra: map[string]any{"prompt_expansion_mode": "quality"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	extraBody := manifestTestBody(t, createExtra)
	if e, _ := extraBody["extra"].(map[string]any); e["prompt_expansion_mode"] != "quality" {
		t.Fatalf("extra fallback body.extra = %#v", extraBody["extra"])
	}

	// Without the option no extra is sent.
	plain, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3-Max", Prompt: "a cat", Duration: 5,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, has := manifestTestBody(t, plain)["extra"]; has {
		t.Fatalf("plain body should omit extra: %#v", manifestTestBody(t, plain))
	}

	// Invalid value and non-Max models are rejected.
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3-Max", Prompt: "a cat", Duration: 5,
		Extra: map[string]any{"prompt_expansion_mode": "off"},
	}}); err == nil || !strings.Contains(err.Error(), "prompt_expansion_mode") {
		t.Fatalf("invalid prompt_expansion_mode accepted: %v", err)
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3", Prompt: "a cat", Duration: 5,
		Extra: map[string]any{"prompt_expansion_mode": "disabled"},
	}}); err == nil {
		t.Fatal("prompt_expansion_mode accepted on non-Max model")
	}
}

func TestVivatAPIMinimaxVideoV2CreateOptionsAndLimits(t *testing.T) {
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
		byID[a.Metadata().ID] = a
	}
	old := byID["vivat-api-minimax-video"]
	v2 := byID["vivat-api-minimax-video-v2"]
	if old == nil || v2 == nil {
		t.Fatalf("missing providers: old=%v v2=%v", old != nil, v2 != nil)
	}

	// The old provider keeps the official constraints: 768P/2K only and 4-15s.
	if _, err := old.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3", Prompt: "a cat", Duration: 5, Resolution: "480P", AspectRatio: "16:9",
	}}); err == nil || !strings.Contains(err.Error(), "768P、2K") {
		t.Fatalf("old provider should reject 480P, got %v", err)
	}
	if _, err := old.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3", Prompt: "a cat", Duration: 16, Resolution: "768P", AspectRatio: "16:9",
	}}); err == nil || !strings.Contains(err.Error(), "4-15") {
		t.Fatalf("old provider should reject 16s, got %v", err)
	}

	// v2 accepts 480p/768P/1080p/2K and up to 30s (2K capped at 15s); the wire
	// casing is canonical: 480p / 1080p lowercase p, 768P / 2K uppercase.
	for _, tc := range []struct {
		res  string
		dur  int
		want string
	}{
		{"480P", 30, "480p"},
		{"1080P", 30, "1080p"},
		{"768p", 15, "768P"},
		{"2k", 15, "2K"},
	} {
		spec, err := v2.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
			Model: "minimax/MiniMax-H3", Prompt: "a cat", Duration: tc.dur, Resolution: tc.res, AspectRatio: "16:9",
		}})
		if err != nil {
			t.Fatalf("v2 resolution %s duration %d rejected: %v", tc.res, tc.dur, err)
		}
		if got := manifestTestBody(t, spec)["resolution"]; got != tc.want {
			t.Fatalf("v2 resolution %s -> %v, want %s", tc.res, got, tc.want)
		}
	}
	if _, err := v2.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3", Prompt: "a cat", Duration: 31, Resolution: "768P", AspectRatio: "16:9",
	}}); err == nil || !strings.Contains(err.Error(), "4-30") {
		t.Fatalf("v2 duration 31 should be rejected, got %v", err)
	}
	if _, err := v2.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3", Prompt: "a cat", Duration: 16, Resolution: "2K", AspectRatio: "16:9",
	}}); err == nil || !strings.Contains(err.Error(), "2K") {
		t.Fatalf("v2 2K duration 16 should be rejected, got %v", err)
	}

	// v2 optional flags map to top-level body fields; fast_mode/generate_tail_frame are omitted when unset,
	// context_ir_enabled defaults to false (overrides upstream/console default).
	spec, err := v2.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3", Prompt: "a cat", Duration: 5, Resolution: "480P", AspectRatio: "16:9",
		ProviderOptions: map[string]map[string]any{"vivat-api-minimax-video-v2": {
			"fast_mode":           true,
			"context_ir_enabled":  false,
			"generate_tail_frame": true,
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	body := manifestTestBody(t, spec)
	if body["fast_mode"] != true || body["generate_tail_frame"] != true || body["context_ir_enabled"] != false {
		t.Fatalf("v2 option fields missing in body: %#v", body)
	}
	plain, err := v2.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3", Prompt: "a cat", Duration: 5, Resolution: "768P", AspectRatio: "16:9",
	}})
	if err != nil {
		t.Fatal(err)
	}
	plainBody := manifestTestBody(t, plain)
	if plainBody["context_ir_enabled"] != false {
		t.Fatalf("context_ir_enabled default = %#v, want false", plainBody["context_ir_enabled"])
	}
	for _, key := range []string{"fast_mode", "generate_tail_frame"} {
		if v, ok := plainBody[key]; ok && v != nil {
			t.Fatalf("%s should be omitted when unset: %#v", key, plainBody[key])
		}
	}
	enabled, err := v2.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3", Prompt: "a cat", Duration: 5, Resolution: "768P", AspectRatio: "16:9",
		ProviderOptions: map[string]map[string]any{"vivat-api-minimax-video-v2": {"context_ir_enabled": true}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if enabledBody := manifestTestBody(t, enabled); enabledBody["context_ir_enabled"] != true {
		t.Fatalf("context_ir_enabled override = %#v, want true", enabledBody["context_ir_enabled"])
	}
}

func TestVivatAPIH3V2FamilyProviders(t *testing.T) {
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
		byID[a.Metadata().ID] = a
	}

	// Context IR (async text)
	ir := byID["vivat-api-minimax-context-ir-v2"]
	if ir == nil {
		t.Fatal("vivat-api-minimax-context-ir-v2 missing")
	}
	spec, err := ir.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3", Prompt: "a cat walks", Duration: 5, AspectRatio: "16:9",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path != "/v1/h3/context-ir" {
		t.Fatalf("context-ir create path = %q", spec.Path)
	}
	body := manifestTestBody(t, spec)
	if body["duration"] != float64(5) || body["ratio"] != "16:9" || body["model"] != "minimax/MiniMax-H3" {
		t.Fatalf("context-ir body = %#v", body)
	}
	poll, err := ir.BuildPoll(context.Background(), PollContext{TaskID: "t-1"})
	if err != nil || poll.Path != "/v1/h3/tasks/t-1" {
		t.Fatalf("context-ir poll = %#v err=%v", poll, err)
	}
	irPoll, err := ir.ParsePoll(context.Background(), PollContext{TaskID: "t-1"}, []byte(`{"task":{"id":"t-1","status":"succeeded","content":{"prompt":"enhanced prompt"}}}`))
	if err != nil || irPoll.Status != StatusSucceeded || irPoll.Result == nil || irPoll.Result.Text != "enhanced prompt" {
		t.Fatalf("context-ir poll parse = %#v err=%v", irPoll, err)
	}

	// 2K regeneration (source_task_id mode)
	regen := byID["vivat-api-minimax-regeneration-v2"]
	if regen == nil {
		t.Fatal("vivat-api-minimax-regeneration-v2 missing")
	}
	spec, err = regen.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model:           "minimax/MiniMax-H3",
		ProviderOptions: map[string]map[string]any{"vivat-api-minimax-regeneration-v2": {"source_task_id": "src-1"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path != "/v1/h3/video-regeneration" {
		t.Fatalf("regen create path = %q", spec.Path)
	}
	body = manifestTestBody(t, spec)
	if body["source_task_id"] != "src-1" || body["resolution"] != "2K" {
		t.Fatalf("regen body = %#v", body)
	}
	if _, hasContent := body["content"]; hasContent {
		t.Fatalf("source_task_id mode should omit content: %#v", body)
	}
	regenPoll, err := regen.ParsePoll(context.Background(), PollContext{TaskID: "t-2"}, []byte(`{"task":{"id":"t-2","status":"succeeded","content":{"url":"https://cdn.example/2k.mp4"}}}`))
	if err != nil || regenPoll.Result == nil || len(regenPoll.Result.Videos) != 1 || regenPoll.Result.Videos[0].URL != "https://cdn.example/2k.mp4" {
		t.Fatalf("regen poll parse = %#v err=%v", regenPoll, err)
	}

	// H3-Image (async image)
	img := byID["vivat-api-minimax-image-v2"]
	if img == nil {
		t.Fatal("vivat-api-minimax-image-v2 missing")
	}
	spec, err = img.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3-Image", Prompt: "a paper boat",
		ProviderOptions: map[string]map[string]any{"vivat-api-minimax-image-v2": {"size": "2048x1152", "output_format": "png"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path != "/v1/h3/images" {
		t.Fatalf("image create path = %q", spec.Path)
	}
	body = manifestTestBody(t, spec)
	if body["model"] != "minimax/MiniMax-H3-Image" || body["size"] != "2048x1152" || body["output_format"] != "png" {
		t.Fatalf("image body = %#v", body)
	}
	imgPoll, err := img.ParsePoll(context.Background(), PollContext{TaskID: "t-3"}, []byte(`{"task":{"id":"t-3","status":"succeeded","content":{"url":"https://cdn.example/img.png","filename":"img.png"}}}`))
	if err != nil || imgPoll.Result == nil || len(imgPoll.Result.Images) != 1 || imgPoll.Result.Images[0].URL != "https://cdn.example/img.png" {
		t.Fatalf("image poll parse = %#v err=%v", imgPoll, err)
	}
}

func TestVivatAPIDashscopeSplitProviders(t *testing.T) {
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
		byID[a.Metadata().ID] = a
	}
	if byID["vivat-api-dashscope-video"] != nil {
		t.Fatal("combined vivat-api-dashscope-video should be removed")
	}
	wan := byID["vivat-api-dashscope-wan3-video"]
	happy := byID["vivat-api-dashscope-happywan-video"]
	if wan == nil || happy == nil {
		t.Fatalf("split dashscope providers missing: wan=%v happy=%v", wan != nil, happy != nil)
	}

	// Wan3.0
	spec, err := wan.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "dashscope/wan3.0-video", Prompt: "a cat", Duration: 5, Resolution: "480p", AspectRatio: "16:9",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path != "/v1/videos" {
		t.Fatalf("wan3 create path = %q", spec.Path)
	}
	body := manifestTestBody(t, spec)
	params, _ := body["parameters"].(map[string]any)
	if params["resolution"] != "480P" || params["duration"] != float64(5) || params["ratio"] != "16:9" {
		t.Fatalf("wan3 body = %#v", body)
	}
	if _, err := wan.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "dashscope/happywan", Prompt: "a cat", Duration: 5, AspectRatio: "16:9",
	}}); err == nil || !strings.Contains(err.Error(), "Wan 3.0 Video 仅支持") {
		t.Fatalf("wan3 should reject happywan model: %v", err)
	}
	if _, err := wan.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "dashscope/wan3.0-video", Prompt: "a cat", Duration: 31, AspectRatio: "16:9",
	}}); err == nil || !strings.Contains(err.Error(), "2-30") {
		t.Fatalf("wan3 should reject 31s: %v", err)
	}
	if _, err := wan.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "dashscope/wan3.0-video", Prompt: "a cat", Duration: 5, Resolution: "4K", AspectRatio: "16:9",
	}}); err == nil || !strings.Contains(err.Error(), "480P、720P、1080P") {
		t.Fatalf("wan3 should reject 4K: %v", err)
	}

	// HappyWan (prime supports 4K/HDR, duration up to 45s)
	spec, err = happy.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "dashscope/happywan-prime", Prompt: "a cat", Duration: 45, Resolution: "4K", AspectRatio: "16:9",
		ProviderOptions: map[string]map[string]any{"vivat-api-dashscope-happywan-video": {"dynamic_range": "hdr"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path != "/v1/videos" {
		t.Fatalf("happywan create path = %q", spec.Path)
	}
	body = manifestTestBody(t, spec)
	params, _ = body["parameters"].(map[string]any)
	if params["resolution"] != "4K" || params["duration"] != float64(45) || params["dynamic_range"] != "hdr" {
		t.Fatalf("happywan body = %#v", body)
	}
	if _, err := happy.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "dashscope/happywan", Prompt: "a cat", Duration: 5, Resolution: "4K", AspectRatio: "16:9",
	}}); err == nil || !strings.Contains(err.Error(), "4K") {
		t.Fatalf("happywan standard should reject 4K: %v", err)
	}
	if _, err := happy.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "dashscope/happywan", Prompt: "a cat", Duration: 50, AspectRatio: "16:9",
	}}); err == nil || !strings.Contains(err.Error(), "2-45") {
		t.Fatalf("happywan should reject 50s: %v", err)
	}
	// HappyWan task modes: edit requires reference_video and carries the duration hint.
	if _, err := happy.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "dashscope/happywan", Prompt: "edit", AspectRatio: "adaptive", Duration: -1,
		ProviderOptions: map[string]map[string]any{"vivat-api-dashscope-happywan-video": {"reference_task_type": "edit"}},
	}}); err == nil || !strings.Contains(err.Error(), "必须提供参考视频") {
		t.Fatalf("gateway happywan edit without video should fail, got %v", err)
	}
	spec, err = happy.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "dashscope/happywan", Prompt: "edit", AspectRatio: "adaptive", Duration: -1,
		Videos:          []MediaReference{{URL: "https://cdn.example/v.mp4", Kind: "video", Role: "reference_video", Metadata: map[string]any{MediaDurationSecondsKey: 12.5}}},
		ProviderOptions: map[string]map[string]any{"vivat-api-dashscope-happywan-video": {"reference_task_type": "edit"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	body = manifestTestBody(t, spec)
	if body["reference_video_duration"] != 12.5 {
		t.Fatalf("gateway happywan hint = %#v (body=%#v)", body["reference_video_duration"], body)
	}
	if _, err := happy.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "dashscope/happywan-prime", Prompt: "x", Resolution: "1080P", AspectRatio: "UHD",
	}}); err == nil || !strings.Contains(err.Error(), "resolution=4K") {
		t.Fatalf("gateway happywan UHD without 4K should fail, got %v", err)
	}
}

func TestVivatAPIMinimaxOfficialImageProvider(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "manifests", "vivat-api", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	adapters, err := LoadInstalledProviders(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	var adapter Adapter
	for _, a := range adapters {
		if a.Metadata().ID == "vivat-api-minimax-image" {
			adapter = a
			break
		}
	}
	if adapter == nil {
		t.Fatal("vivat-api-minimax-image missing")
	}

	// 文生图：官方同步 /v1/images/generations，保留原生 size/aspect_ratio/area/n。
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityImage, Model: "minimax/MiniMax-H3-Image", Prompt: "窗台上晒太阳的橘猫",
		AspectRatio: "16:9", Resolution: "2k", ImageCount: 2,
		ProviderOptions: map[string]map[string]any{"vivat-api-minimax-image": {"output_format": "png", "disable_prompt_enhanced": true}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Method != "POST" || spec.Path != "/v1/images/generations" || spec.ContentType != "application/json" {
		t.Fatalf("official H3-Image create spec = %#v", spec)
	}
	body := manifestTestBody(t, spec)
	if body["model"] != "minimax/MiniMax-H3-Image" || body["n"] != float64(2) ||
		body["size"] != "auto" || body["aspect_ratio"] != "16:9" || body["area"] != "2K" ||
		body["output_format"] != "png" || body["disable_prompt_enhanced"] != true || body["response_format"] != "url" {
		t.Fatalf("official H3-Image body = %#v", body)
	}
	for _, forbidden := range []string{"quality", "background", "stream"} {
		if _, present := body[forbidden]; present {
			t.Fatalf("official H3-Image body should omit %s: %#v", forbidden, body)
		}
	}

	// 图片编辑：有参考图时走 /v1/images/edits，images[].image_url 按 order 下发。
	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityImage, Model: "minimax/MiniMax-H3-Image", Prompt: "把猫换成柴犬",
		AspectRatio: "auto", Resolution: "4K", ImageCount: 1,
		ProviderOptions: map[string]map[string]any{"vivat-api-minimax-image": {"disable_prompt_enhanced": false}},
		Images: []MediaReference{
			{URL: "https://cdn.example/dog.png", Order: 2},
			{URL: "https://cdn.example/cat.png", Order: 1},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path != "/v1/images/edits" {
		t.Fatalf("official H3-Image edit path = %q", spec.Path)
	}
	body = manifestTestBody(t, spec)
	images, _ := body["images"].([]any)
	if len(images) != 2 {
		t.Fatalf("official H3-Image edit images = %#v", body["images"])
	}
	if first, _ := images[0].(map[string]any); first["image_url"] != "https://cdn.example/cat.png" {
		t.Fatalf("official H3-Image edit first image = %#v", images[0])
	}
	if body["size"] != "auto" || body["area"] != "4K" {
		t.Fatalf("official H3-Image edit body = %#v", body)
	}

	// 同步响应：部分图片失败仍按成功返回可用图片。
	res, err := adapter.ParseCreate(context.Background(), []byte(`{"created":1792308678,"data":[
		{"url":"https://cdn.example/h3-image/out-0.jpg","size":"2720x1536"},
		{"error":{"code":"1027","message":"content safety"}},
		{"b64_json":"QUJD","size":"2720x1536"}
	],"output_format":"jpeg","usage":{"generated_images":2,"total_tokens":7254}}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusSucceeded || res.Result == nil || len(res.Result.Images) != 2 ||
		res.Result.Images[0].URL != "https://cdn.example/h3-image/out-0.jpg" ||
		res.Result.Images[1].DataURL != "data:image/jpeg;base64,QUJD" {
		t.Fatalf("official H3-Image parse = %#v", res)
	}

	// 空模型 ID 在客户端直接拒绝（网关侧再校验具体模型）。
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityImage, Model: "  ", Prompt: "x",
	}}); err == nil || !strings.Contains(err.Error(), "需要模型 ID") {
		t.Fatalf("empty model err = %v", err)
	}
}

func TestVivatAPIMinimaxOfficialImageContextIRProvider(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "manifests", "vivat-api", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	adapters, err := LoadInstalledProviders(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	var adapter Adapter
	for _, a := range adapters {
		if a.Metadata().ID == "vivat-api-minimax-image-context-ir" {
			adapter = a
			break
		}
	}
	if adapter == nil {
		t.Fatal("vivat-api-minimax-image-context-ir missing")
	}
	// 文生图提示词增强（无参考图）：不在 body 里发送 images。
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityText, Model: "minimax/MiniMax-H3-Image", Prompt: "一只橘猫趴在窗台上晒太阳，午后暖光",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Method != "POST" || spec.Path != "/v1/images/context-ir" || spec.ContentType != "application/json" {
		t.Fatalf("official H3-Image context-ir spec = %#v", spec)
	}
	body := manifestTestBody(t, spec)
	if body["model"] != "minimax/MiniMax-H3-Image" || body["prompt"] != "一只橘猫趴在窗台上晒太阳，午后暖光" {
		t.Fatalf("official H3-Image context-ir body = %#v", body)
	}
	if _, present := body["images"]; present {
		t.Fatalf("context-ir without reference images should omit images: %#v", body)
	}
	if body["size"] != "auto" || body["area"] != "2K" {
		t.Fatalf("context-ir default sizing = %#v", body)
	}
	if _, present := body["aspect_ratio"]; present {
		t.Fatalf("context-ir auto ratio should omit aspect_ratio: %#v", body)
	}
	// 显式比例 + 分辨率：与官方文档 size/aspect_ratio/area 组合一致。
	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityText, Model: "minimax/MiniMax-H3-Image", Prompt: "夜晚氛围",
		AspectRatio: "16:9", Resolution: "4k",
	}})
	if err != nil {
		t.Fatal(err)
	}
	body = manifestTestBody(t, spec)
	if body["size"] != "auto" || body["aspect_ratio"] != "16:9" || body["area"] != "4K" {
		t.Fatalf("context-ir ratio sizing = %#v", body)
	}
	// 像素尺寸只发送 size（不发送 aspect_ratio/area）。
	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityText, Model: "minimax/MiniMax-H3-Image", Prompt: "夜晚氛围",
		AspectRatio: "2720x1536", Resolution: "4K",
	}})
	if err != nil {
		t.Fatal(err)
	}
	body = manifestTestBody(t, spec)
	if body["size"] != "2720x1536" {
		t.Fatalf("context-ir pixel size = %#v", body)
	}
	for _, forbidden := range []string{"aspect_ratio", "area"} {
		if _, present := body[forbidden]; present {
			t.Fatalf("context-ir pixel size should omit %s: %#v", forbidden, body)
		}
	}
	// 带参考图增强：images[].image_url 按 order 下发。
	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityText, Model: "minimax/MiniMax-H3-Image", Prompt: "换成夜晚氛围",
		Images: []MediaReference{
			{URL: "https://cdn.example/room.png", Order: 2},
			{URL: "https://cdn.example/cat.png", Order: 1},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	body = manifestTestBody(t, spec)
	images, _ := body["images"].([]any)
	if len(images) != 2 {
		t.Fatalf("context-ir images = %#v", body["images"])
	}
	if first, _ := images[0].(map[string]any); first["image_url"] != "https://cdn.example/cat.png" {
		t.Fatalf("context-ir first image = %#v", images[0])
	}
	// 同步响应：revised_prompt 映射为 text，usage 透传。
	res, err := adapter.ParseCreate(context.Background(), []byte(`{"revised_prompt":"一只橘猫趴在窗台上晒太阳，温暖的午后阳光洒在它身上，胶片质感","aspect_ratio":"16:9","usage":{"total_tokens":120,"input_tokens":120}}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusSucceeded || res.Result == nil || res.Result.Text != "一只橘猫趴在窗台上晒太阳，温暖的午后阳光洒在它身上，胶片质感" {
		t.Fatalf("official H3-Image context-ir parse = %#v", res)
	}
	if res.Result.Metadata == nil || res.Result.Metadata["aspect_ratio"] != "16:9" {
		t.Fatalf("official H3-Image context-ir metadata = %#v", res.Result.Metadata)
	}
	// 空提示词 / 超 16 张参考图在客户端拒绝。
	tooMany := make([]MediaReference, 17)
	for i := range tooMany {
		tooMany[i] = MediaReference{URL: "https://cdn.example/ref.png", Order: i}
	}
	for _, req := range []GenerationRequest{
		{Capability: CapabilityText, Model: "minimax/MiniMax-H3-Image", Prompt: "   "},
		{Capability: CapabilityText, Model: "minimax/MiniMax-H3-Image", Prompt: "x", Images: tooMany},
		{Capability: CapabilityText, Model: "minimax/MiniMax-H3-Image-Highspeed", Prompt: "x"},
	} {
		if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: req}); err == nil {
			t.Fatalf("expected validation error for %+v", req)
		}
	}
}

func TestVivatAPIVolcengineASRProvider(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "manifests", "vivat-api", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	adapters, err := LoadInstalledProviders(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	var adapter Adapter
	for _, a := range adapters {
		if a.Metadata().ID == "vivat-api-volcengine-asr" {
			adapter = a
			break
		}
	}
	if adapter == nil {
		t.Fatal("vivat-api-volcengine-asr missing")
	}
	// 提交：网关内置工具路由 /api/tools/volcengine/asr/tasks。
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityTranscription,
		Model:      "volcengine/volcengine-asr",
		Prompt:     "zh-CN",
		Audios:     []MediaReference{{URL: "https://cdn.example/recording.mp3", MIMEType: "audio/mpeg"}},
		ProviderOptions: map[string]map[string]any{
			"vivat-api-volcengine-asr": {
				"enable_itn": true, "enable_punc": true, "enable_speaker_info": true,
				"vad_segment": false, "end_window_size": 1000,
			},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Method != "POST" || spec.Path != "/api/tools/volcengine/asr/tasks" || spec.ContentType != "application/json" {
		t.Fatalf("volcengine asr create spec = %#v", spec)
	}
	body := manifestTestBody(t, spec)
	audio, _ := body["audio"].(map[string]any)
	reqObj, _ := body["request"].(map[string]any)
	if audio["url"] != "https://cdn.example/recording.mp3" || audio["format"] != "mp3" || audio["language"] != "zh-CN" {
		t.Fatalf("volcengine asr audio body = %#v", audio)
	}
	if reqObj["model_name"] != "bigmodel" || reqObj["show_utterances"] != true ||
		reqObj["enable_itn"] != true || reqObj["enable_punc"] != true ||
		reqObj["enable_speaker_info"] != true || reqObj["vad_segment"] != false ||
		reqObj["end_window_size"] != float64(1000) {
		t.Fatalf("volcengine asr request body = %#v", reqObj)
	}
	for _, forbidden := range []string{"callback", "callback_data"} {
		if _, present := body[forbidden]; present {
			t.Fatalf("volcengine asr body should omit %s: %#v", forbidden, body)
		}
	}

	// 提交响应：任务 pending，task_id 透传。
	created, err := adapter.ParseCreate(context.Background(), []byte(`{"task_id":"volc-asr-1","status_code":"20000000","message":"OK","log_id":"log-1"}`))
	if err != nil || created.TaskID != "volc-asr-1" || created.Status != StatusPending {
		t.Fatalf("volcengine asr create parse = %#v err=%v", created, err)
	}
	// 查询：POST JSON {task_id}。
	poll, err := adapter.BuildPoll(context.Background(), PollContext{TaskID: "volc-asr-1"})
	if err != nil || poll.Method != "POST" || poll.Path != "/api/tools/volcengine/asr/tasks/query" || poll.ContentType != "application/json" {
		t.Fatalf("volcengine asr poll spec = %#v err=%v", poll, err)
	}
	if pb, ok := poll.Body.(map[string]any); !ok || pb["task_id"] != "volc-asr-1" {
		t.Fatalf("volcengine asr poll body = %#v", poll.Body)
	}
	// 未完成查询：无 result，仍为处理中。
	pending, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "volc-asr-1"}, []byte(`{"task_id":"volc-asr-1","status_code":"20000001","message":"processing"}`))
	if err != nil || pending.Status == StatusSucceeded || pending.Status == StatusFailed {
		t.Fatalf("volcengine asr pending poll = %#v err=%v", pending, err)
	}
	// 成功查询：result.text + utterances → transcription segments。
	done, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "volc-asr-1"}, []byte(`{"task_id":"volc-asr-1","status_code":"20000000","message":"OK","audio_info":{"duration":"6312"},"result":{"additions":{"duration":"6312"},"text":"你好","utterances":[{"start_time":"480","end_time":"5880","text":"你好"}]}}`))
	if err != nil || done.Status != StatusSucceeded || done.Result == nil || done.Result.Transcription == nil || len(done.Result.Transcription.Segments) != 1 {
		t.Fatalf("volcengine asr done poll = %#v err=%v", done, err)
	}
	seg := done.Result.Transcription.Segments[0]
	if seg.StartMs != 480 || seg.EndMs != 5880 || seg.Text != "你好" {
		t.Fatalf("volcengine asr segment = %#v", seg)
	}
	// 空音频客户端拒绝。
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityTranscription, Model: "volcengine/volcengine-asr", Prompt: "x",
	}}); err == nil || !strings.Contains(err.Error(), "音频") {
		t.Fatalf("empty audio err = %v", err)
	}
}
