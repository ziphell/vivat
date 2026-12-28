package protocol

import (
	"context"
	"strings"
	"testing"
)

func TestDashscopeQwenAudioGenerationCreateAndLifecycle(t *testing.T) {
	adapter := officialPackageAdapter(t, "dashscope-qwen-audio-generation.yingce-plugin", "dashscope-qwen-audio-generation")
	base := "https://ws-demo.cn-beijing.maas.aliyuncs.com"
	req := GenerationRequest{
		Model:  "qwen-audio-3.1-tts-next",
		Prompt: "@voice1 说：“今天阳光很好，一起去散步吧。”@voice2 回答：“好啊，我们去公园。”",
		Audios: []MediaReference{
			{URL: "https://cdn.example/ref2.wav", Kind: "audio", Order: 2},
			{URL: "https://cdn.example/ref1.wav", Kind: "audio", Order: 1},
		},
		Videos: []MediaReference{{URL: "https://cdn.example/video.mp4", Kind: "video", Order: 1}},
		ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-generation": {
			"format":             "mp3",
			"sample_rate":        48000,
			"channels":           2,
			"volume":             80,
			"enable_cbr":         true,
			"bit_rate":           128,
			"quality":            5,
			"rate":               1.2,
			"seed":               42,
			"enable_aigc_tag":    true,
			"additional_outputs": []any{"video"},
		}},
	}
	create, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: req})
	if err != nil {
		t.Fatal(err)
	}
	if create.Method != "POST" || create.Path != "/api/v1/services/audio/tts/SpeechSynthesizer" || !create.OriginPath {
		t.Fatalf("create = %#v", create)
	}
	body := manifestTestBody(t, create)
	if body["model"] != "qwen-audio-3.1-tts-next" {
		t.Fatalf("model = %#v", body["model"])
	}
	input, _ := body["input"].(map[string]any)
	if input["text_prompt"] != req.Prompt || input["format"] != "mp3" || input["sample_rate"] != float64(48000) ||
		input["channels"] != float64(2) || input["volume"] != float64(80) || input["enable_cbr"] != true ||
		input["bit_rate"] != float64(128) || input["quality"] != float64(5) || input["rate"] != 1.2 ||
		input["seed"] != float64(42) || input["enable_aigc_tag"] != true {
		t.Fatalf("input = %#v", input)
	}
	if outs, ok := input["additional_outputs"].([]any); !ok || len(outs) != 1 || outs[0] != "video" {
		t.Fatalf("additional_outputs = %#v", input["additional_outputs"])
	}
	refs, _ := input["references"].([]any)
	if len(refs) != 3 {
		t.Fatalf("references = %#v", refs)
	}
	first, _ := refs[0].(map[string]any)
	second, _ := refs[1].(map[string]any)
	third, _ := refs[2].(map[string]any)
	if first["audio"] != "https://cdn.example/ref1.wav" || second["audio"] != "https://cdn.example/ref2.wav" || third["video"] != "https://cdn.example/video.mp4" {
		t.Fatalf("references order/content = %#v", refs)
	}

	// Plain text-to-audio request omits empty references and optional fields.
	plain, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model:  "qwen-audio-3.1-tts-next",
		Prompt: "一位女性清晰地说：“你好，欢迎使用。”",
	}})
	if err != nil {
		t.Fatal(err)
	}
	plainInput, _ := manifestTestBody(t, plain)["input"].(map[string]any)
	if _, has := plainInput["references"]; has {
		t.Fatalf("plain input should omit references: %#v", plainInput)
	}
	if _, has := plainInput["additional_outputs"]; has {
		t.Fatalf("plain input should omit additional_outputs: %#v", plainInput)
	}
	if _, has := plainInput["format"]; has {
		t.Fatalf("plain input should omit format: %#v", plainInput)
	}

	// Validation failures.
	for _, tc := range []struct {
		name string
		req  GenerationRequest
	}{
		{"bad model", GenerationRequest{Model: "qwen-audio-3.0-tts-flash", Prompt: "x"}},
		{"empty prompt", GenerationRequest{Model: "qwen-audio-3.1-tts-next", Prompt: "   "}},
		{"too many audios", GenerationRequest{Model: "qwen-audio-3.1-tts-next", Prompt: "x", Audios: []MediaReference{{URL: "a"}, {URL: "b"}, {URL: "c"}, {URL: "d"}}}},
		{"too many videos", GenerationRequest{Model: "qwen-audio-3.1-tts-next", Prompt: "x", Videos: []MediaReference{{URL: "a"}, {URL: "b"}}}},
		{"bad format", GenerationRequest{Model: "qwen-audio-3.1-tts-next", Prompt: "x", ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-generation": {"format": "ogg"}}}},
		{"bad outputs", GenerationRequest{Model: "qwen-audio-3.1-tts-next", Prompt: "x", ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-generation": {"additional_outputs": []any{"audio"}}}}},
		{"bad channels", GenerationRequest{Model: "qwen-audio-3.1-tts-next", Prompt: "x", ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-generation": {"channels": 3}}}},
		{"bad quality", GenerationRequest{Model: "qwen-audio-3.1-tts-next", Prompt: "x", ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-generation": {"quality": 10}}}},
		{"bad sample rate", GenerationRequest{Model: "qwen-audio-3.1-tts-next", Prompt: "x", ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-generation": {"sample_rate": 22050}}}},
		{"bad rate", GenerationRequest{Model: "qwen-audio-3.1-tts-next", Prompt: "x", ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-generation": {"rate": 3}}}},
		{"bad volume", GenerationRequest{Model: "qwen-audio-3.1-tts-next", Prompt: "x", ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-generation": {"volume": 101}}}},
		{"bad bit rate", GenerationRequest{Model: "qwen-audio-3.1-tts-next", Prompt: "x", ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-generation": {"bit_rate": 500}}}},
		{"bad seed", GenerationRequest{Model: "qwen-audio-3.1-tts-next", Prompt: "x", ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-generation": {"seed": 65536}}}},
		{"prompt too long", GenerationRequest{Model: "qwen-audio-3.1-tts-next", Prompt: strings.Repeat("长", 10001)}},
	} {
		if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: tc.req}); err == nil {
			t.Fatalf("%s accepted", tc.name)
		}
	}

	audioResp := []byte(`{"request_id":"req-1","output":{"audio":{"data":"","id":"audio_1","expires_at":1798190542,"url":"https://example.com/generated.wav","duration":1.997},"finish_reason":"stop"},"usage":{"input_tokens":148,"output_tokens":86,"total_tokens":234,"duration":2}}`)
	aware, ok := adapter.(RequestAwareCreateParser)
	if !ok {
		t.Fatal("manifest adapter does not expose ParseCreateWithRequest")
	}
	created, err := aware.ParseCreateWithRequest(context.Background(), req, audioResp)
	if err != nil || created.Status != StatusSucceeded || created.Result == nil || len(created.Result.Audios) != 1 || len(created.Result.Videos) != 0 {
		t.Fatalf("created = %#v err=%v", created, err)
	}
	if created.Result.Audios[0].URL != "https://example.com/generated.wav" || !created.Result.Audios[0].Ephemeral || created.Result.Audios[0].MIMEType != "audio/mpeg" {
		t.Fatalf("audio = %#v", created.Result.Audios[0])
	}

	videoResp := []byte(`{"request_id":"req-2","output":{"audio":{"url":"https://example.com/generated.wav","id":"audio_2","expires_at":1798190590,"duration":5.364},"video":{"url":"https://example.com/generated.mp4","id":"video_2","expires_at":1798190590,"duration":5.367},"finish_reason":"stop"},"usage":{"input_tokens":336,"output_tokens":231,"total_tokens":567,"duration":5}}`)
	withVideo, err := aware.ParseCreateWithRequest(context.Background(), req, videoResp)
	if err != nil || withVideo.Status != StatusSucceeded || len(withVideo.Result.Audios) != 1 || len(withVideo.Result.Videos) != 1 {
		t.Fatalf("withVideo = %#v err=%v", withVideo, err)
	}
	if withVideo.Result.Videos[0].URL != "https://example.com/generated.mp4" || !withVideo.Result.Videos[0].Ephemeral {
		t.Fatalf("video = %#v", withVideo.Result.Videos[0])
	}

	failed, err := adapter.ParseCreate(context.Background(), []byte(`{"request_id":"req-3","code":"InvalidParameter","message":"text_prompt exceeds the maximum length"}`))
	if err != nil || failed.Status != StatusFailed {
		t.Fatalf("failed = %#v err=%v", failed, err)
	}
}
