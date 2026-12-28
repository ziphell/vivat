package protocol

import (
	"context"
	"strings"
	"testing"
)

func TestDashscopeQwenAudioTTSCreateAndLifecycle(t *testing.T) {
	adapter := officialPackageAdapter(t, "dashscope-qwen-audio-tts.yingce-plugin", "dashscope-qwen-audio-tts")
	base := "https://ws-demo.cn-beijing.maas.aliyuncs.com"

	req := GenerationRequest{
		Model:  "qwen-audio-3.1-tts-flash",
		Prompt: "欢迎使用百炼语音合成。",
		Extra:  map[string]any{"audioVoice": "longanhuan_v3.1"},
		ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-tts": {
			"format":                 "wav",
			"sample_rate":            24000,
			"volume":                 60,
			"rate":                   1.2,
			"pitch":                  1.1,
			"enable_ssml":            true,
			"seed":                   7,
			"language_hints":         []any{"zh"},
			"instruction":            "温暖自然",
			"enable_aigc_tag":        true,
			"enable_llm_tn":          false,
			"enable_markdown_filter": true,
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
	if body["model"] != "qwen-audio-3.1-tts-flash" {
		t.Fatalf("model = %#v", body["model"])
	}
	input, _ := body["input"].(map[string]any)
	if input["text"] != "欢迎使用百炼语音合成。" || input["voice"] != "longanhuan_v3.1" ||
		input["format"] != "wav" || input["sample_rate"] != float64(24000) ||
		input["volume"] != float64(60) || input["rate"] != 1.2 || input["pitch"] != 1.1 ||
		input["enable_ssml"] != true || input["seed"] != float64(7) || input["instruction"] != "温暖自然" ||
		input["enable_aigc_tag"] != true || input["enable_llm_tn"] != false || input["enable_markdown_filter"] != true {
		t.Fatalf("input = %#v", input)
	}
	if hints, ok := input["language_hints"].([]any); !ok || len(hints) != 1 || hints[0] != "zh" {
		t.Fatalf("language_hints = %#v", input["language_hints"])
	}

	// Voice via providerOptions and default format (mp3) without optional fields.
	plain, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model:  "qwen-audio-3.0-tts-plus",
		Prompt: "你好",
		ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-tts": {
			"voice": "longanhuan_v3.1",
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	plainInput, _ := manifestTestBody(t, plain)["input"].(map[string]any)
	if plainInput["voice"] != "longanhuan_v3.1" || plainInput["format"] != "mp3" || plainInput["enable_llm_tn"] != true {
		t.Fatalf("plain input = %#v", plainInput)
	}
	if _, has := plainInput["sample_rate"]; has {
		t.Fatalf("optional sample_rate should be omitted: %#v", plainInput)
	}

	// Validation failures.
	for _, tc := range []struct {
		name string
		req  GenerationRequest
	}{
		{"bad model", GenerationRequest{Model: "qwen3.8-flash", Prompt: "x", Extra: map[string]any{"audioVoice": "v"}}},
		{"empty prompt", GenerationRequest{Model: "qwen-audio-3.0-tts-flash", Prompt: "  ", Extra: map[string]any{"audioVoice": "v"}}},
		{"missing voice", GenerationRequest{Model: "qwen-audio-3.0-tts-flash", Prompt: "x"}},
		{"bad format", GenerationRequest{Model: "qwen-audio-3.0-tts-flash", Prompt: "x", Extra: map[string]any{"audioVoice": "v"}, ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-tts": {"format": "ogg"}}}},
		{"rate out of range", GenerationRequest{Model: "qwen-audio-3.0-tts-flash", Prompt: "x", Extra: map[string]any{"audioVoice": "v"}, ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-tts": {"rate": 2.5}}}},
		{"pitch out of range", GenerationRequest{Model: "qwen-audio-3.0-tts-flash", Prompt: "x", Extra: map[string]any{"audioVoice": "v"}, ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-tts": {"pitch": 0.4}}}},
		{"volume out of range", GenerationRequest{Model: "qwen-audio-3.0-tts-flash", Prompt: "x", Extra: map[string]any{"audioVoice": "v"}, ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-tts": {"volume": 101}}}},
		{"bad sample rate", GenerationRequest{Model: "qwen-audio-3.0-tts-flash", Prompt: "x", Extra: map[string]any{"audioVoice": "v"}, ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-tts": {"sample_rate": 12345}}}},
		{"opus sample rate", GenerationRequest{Model: "qwen-audio-3.0-tts-flash", Prompt: "x", Extra: map[string]any{"audioVoice": "v"}, ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-tts": {"format": "opus", "sample_rate": 22050}}}},
		{"bad bit rate", GenerationRequest{Model: "qwen-audio-3.0-tts-flash", Prompt: "x", Extra: map[string]any{"audioVoice": "v"}, ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-tts": {"bit_rate": 700}}}},
		{"bad seed", GenerationRequest{Model: "qwen-audio-3.0-tts-flash", Prompt: "x", Extra: map[string]any{"audioVoice": "v"}, ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-tts": {"seed": 70000}}}},
	} {
		if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: tc.req}); err == nil {
			t.Fatalf("%s accepted", tc.name)
		}
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model: "qwen-audio-3.1-tts-plus", Prompt: "x", Extra: map[string]any{"audioVoice": "v"},
		ProviderOptions: map[string]map[string]any{"dashscope-qwen-audio-tts": {"format": "opus", "sample_rate": 24000, "bit_rate": 64}},
	}}); err != nil {
		t.Fatalf("valid opus rejected: %v", err)
	}

	response := []byte(`{"output":{"finish_reason":"stop","audio":{"data":"","id":"audio_1","expires_at":1795794025,"url":"https://example.com/output.wav"}},"usage":{"input_tokens":11,"output_tokens":30,"total_tokens":41,"characters":21},"request_id":"req-1"}`)
	aware, ok := adapter.(RequestAwareCreateParser)
	if !ok {
		t.Fatal("manifest adapter does not expose ParseCreateWithRequest")
	}
	created, err := aware.ParseCreateWithRequest(context.Background(), req, response)
	if err != nil || created.Status != StatusSucceeded || created.Result == nil || len(created.Result.Audios) != 1 {
		t.Fatalf("created = %#v err=%v", created, err)
	}
	audio := created.Result.Audios[0]
	if audio.URL != "https://example.com/output.wav" || !audio.Ephemeral || audio.MIMEType != "audio/wav" {
		t.Fatalf("audio = %#v", audio)
	}
	if created.Result.Usage["characters"] != float64(21) {
		t.Fatalf("usage = %#v", created.Result.Usage)
	}
	failed, err := adapter.ParseCreate(context.Background(), []byte(`{"request_id":"req-2","code":"InvalidParameter","message":"text is required"}`))
	if err != nil || failed.Status != StatusFailed {
		t.Fatalf("failed = %#v err=%v", failed, err)
	}

	// Long prompt still produces a valid request (no artificial cap in manifest).
	long := GenerationRequest{Model: "qwen-audio-3.1-tts-flash", Prompt: strings.Repeat("字", 200), Extra: map[string]any{"audioVoice": "v"}}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: long}); err != nil {
		t.Fatalf("long prompt rejected: %v", err)
	}
}
