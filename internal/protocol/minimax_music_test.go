package protocol

import (
	"context"
	"strings"
	"testing"
)

func TestMiniMaxMusicCreateAndLifecycle(t *testing.T) {
	adapter := officialPackageAdapter(t, "minimax-music.yingce-plugin", "minimax-music")
	base := adapter.Metadata().Name // just a value; BaseURL from manifest is used below explicitly
	_ = base
	baseURL := "https://api.minimax.cn"

	req := GenerationRequest{
		Model:  "music-3.0",
		Prompt: "独立民谣,忧郁,内省,渴望,独自漫步,咖啡馆",
		ProviderOptions: map[string]map[string]any{"minimax-music": {
			"lyrics":          "[verse]\n街灯微亮晚风轻抚\n影子拉长独自漫步",
			"output_format":   "url",
			"aigc_watermark":  true,
			"audio_setting":   map[string]any{"format": "wav", "sample_rate": 44100, "bitrate": 256000},
			"is_instrumental": false,
		}},
	}
	create, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: baseURL, Request: req})
	if err != nil {
		t.Fatal(err)
	}
	if create.Method != "POST" || create.Path != "/v1/music_generation" {
		t.Fatalf("create = %#v", create)
	}
	body := manifestTestBody(t, create)
	if body["model"] != "music-3.0" || body["stream"] != false || body["output_format"] != "url" ||
		body["aigc_watermark"] != true || body["is_instrumental"] != false || body["lyrics_optimizer"] != false {
		t.Fatalf("body = %#v", body)
	}
	if !strings.Contains(body["prompt"].(string), "独立民谣") || !strings.Contains(body["lyrics"].(string), "[verse]") {
		t.Fatalf("prompt/lyrics = %#v / %#v", body["prompt"], body["lyrics"])
	}
	audioSetting, _ := body["audio_setting"].(map[string]any)
	if audioSetting["format"] != "wav" || audioSetting["sample_rate"] != float64(44100) || audioSetting["bitrate"] != float64(256000) {
		t.Fatalf("audio_setting = %#v", audioSetting)
	}
	if _, has := body["audio_url"]; has {
		t.Fatalf("non-cover body should omit audio_url: %#v", body)
	}

	// Instrumental via --extra is_instrumental=true with empty lyrics.
	instrumental, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: baseURL, Request: GenerationRequest{
		Model: "music-3.0", Prompt: "一段 30 秒的钢琴纯音乐",
		Extra: map[string]any{"is_instrumental": true},
	}})
	if err != nil {
		t.Fatal(err)
	}
	instBody := manifestTestBody(t, instrumental)
	if instBody["is_instrumental"] != true {
		t.Fatalf("is_instrumental = %#v", instBody["is_instrumental"])
	}
	if _, has := instBody["lyrics"]; has {
		t.Fatalf("instrumental body should omit lyrics: %#v", instBody)
	}
	// Default format/bitrate/output_format.
	if instBody["output_format"] != "url" {
		t.Fatalf("default output_format = %#v", instBody["output_format"])
	}
	if as := instBody["audio_setting"].(map[string]any); as["format"] != "mp3" || as["sample_rate"] != float64(44100) || as["bitrate"] != float64(256000) {
		t.Fatalf("default audio_setting = %#v", as)
	}

	// lyrics_optimizer lets vocal songs omit lyrics.
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: baseURL, Request: GenerationRequest{
		Model: "music-2.6", Prompt: "流行,快乐",
		ProviderOptions: map[string]map[string]any{"minimax-music": {"lyrics_optimizer": true}},
	}}); err != nil {
		t.Fatalf("lyrics_optimizer rejected: %v", err)
	}

	// music-cover with a public URL audio reference.
	coverURL, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: baseURL, Request: GenerationRequest{
		Model: "music-cover", Prompt: "改成轻快的民谣风格，加入木吉他和口琴",
		Audios: []MediaReference{{URL: "https://cdn.example/ref.mp3", Kind: "audio", Order: 1}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	coverBody := manifestTestBody(t, coverURL)
	if coverBody["audio_url"] != "https://cdn.example/ref.mp3" || coverBody["model"] != "music-cover" {
		t.Fatalf("cover body = %#v", coverBody)
	}
	if _, has := coverBody["is_instrumental"]; has {
		t.Fatalf("cover body should omit is_instrumental: %#v", coverBody)
	}
	if _, has := coverBody["audio_base64"]; has {
		t.Fatalf("cover body should omit audio_base64: %#v", coverBody)
	}

	// music-cover with an inline/local audio reference maps to audio_base64 payload.
	coverInline, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: baseURL, Request: GenerationRequest{
		Model: "music-cover", Prompt: "改成轻快的民谣风格，加入木吉他和口琴",
		Audios: []MediaReference{{DataURL: "data:audio/wav;base64,QUJD", Kind: "audio", Order: 1}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	inlineBody := manifestTestBody(t, coverInline)
	if inlineBody["audio_base64"] != "QUJD" {
		t.Fatalf("cover inline audio_base64 = %#v", inlineBody["audio_base64"])
	}
	if _, has := inlineBody["audio_url"]; has {
		t.Fatalf("inline cover should omit audio_url: %#v", inlineBody)
	}

	// music-cover with cover_feature_id requires lyrics.
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: baseURL, Request: GenerationRequest{
		Model: "music-cover", Prompt: "改成轻快的民谣风格，加入木吉他和口琴",
		ProviderOptions: map[string]map[string]any{"minimax-music": {"cover_feature_id": "feat_123"}},
	}}); err == nil {
		t.Fatal("cover_feature_id without lyrics accepted")
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: baseURL, Request: GenerationRequest{
		Model: "music-cover", Prompt: "改成轻快的民谣风格，加入木吉他和口琴",
		ProviderOptions: map[string]map[string]any{"minimax-music": {"cover_feature_id": "feat_123", "lyrics": "[verse]\n这是一段足够长的歌词内容"}},
	}}); err != nil {
		t.Fatalf("cover_feature_id with lyrics rejected: %v", err)
	}

	// Validation failures.
	for _, tc := range []struct {
		name string
		req  GenerationRequest
	}{
		{"bad model", GenerationRequest{Model: "music-3.0-free", Prompt: "x", ProviderOptions: map[string]map[string]any{"minimax-music": {"lyrics": "x"}}}},
		{"missing lyrics", GenerationRequest{Model: "music-3.0", Prompt: "x"}},
		{"instrumental empty prompt", GenerationRequest{Model: "music-3.0", Extra: map[string]any{"is_instrumental": true}}},
		{"prompt too long", GenerationRequest{Model: "music-3.0", Prompt: strings.Repeat("歌", 2001), Extra: map[string]any{"is_instrumental": true}}},
		{"lyrics too long", GenerationRequest{Model: "music-3.0", Prompt: "x", ProviderOptions: map[string]map[string]any{"minimax-music": {"lyrics": strings.Repeat("词", 3501)}}}},
		{"cover prompt short", GenerationRequest{Model: "music-cover", Prompt: "太短", Audios: []MediaReference{{URL: "https://cdn.example/ref.mp3"}}}},
		{"cover no audio", GenerationRequest{Model: "music-cover", Prompt: "改成轻快的民谣风格歌曲"}},
		{"cover audio conflict", GenerationRequest{Model: "music-cover", Prompt: "改成轻快的民谣风格歌曲", Audios: []MediaReference{{URL: "https://cdn.example/ref.mp3"}}, ProviderOptions: map[string]map[string]any{"minimax-music": {"audio_url": "https://cdn.example/other.mp3"}}}},
		{"non-cover with audio", GenerationRequest{Model: "music-3.0", Prompt: "x", Audios: []MediaReference{{URL: "https://cdn.example/ref.mp3"}}, ProviderOptions: map[string]map[string]any{"minimax-music": {"lyrics": "x"}}}},
		{"bad format", GenerationRequest{Model: "music-3.0", Prompt: "x", Extra: map[string]any{"is_instrumental": true}, ProviderOptions: map[string]map[string]any{"minimax-music": {"audio_setting": map[string]any{"format": "ogg"}}}}},
		{"bad sample rate", GenerationRequest{Model: "music-3.0", Prompt: "x", Extra: map[string]any{"is_instrumental": true}, ProviderOptions: map[string]map[string]any{"minimax-music": {"audio_setting": map[string]any{"sample_rate": 48000}}}}},
		{"bad bitrate", GenerationRequest{Model: "music-3.0", Prompt: "x", Extra: map[string]any{"is_instrumental": true}, ProviderOptions: map[string]map[string]any{"minimax-music": {"audio_setting": map[string]any{"bitrate": 128}}}}},
		{"bad output_format", GenerationRequest{Model: "music-3.0", Prompt: "x", Extra: map[string]any{"is_instrumental": true}, ProviderOptions: map[string]map[string]any{"minimax-music": {"output_format": "base64"}}}},
	} {
		if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: baseURL, Request: tc.req}); err == nil {
			t.Fatalf("%s accepted", tc.name)
		}
	}

	// Response: URL mode.
	successURL := []byte(`{"data":{"audio":"https://example.com/song.mp3","status":2},"trace_id":"trace-1","extra_info":{"music_duration":25364,"music_sample_rate":44100,"music_channel":2,"bitrate":256000,"music_size":813651},"base_resp":{"status_code":0,"status_msg":"success"}}`)
	aware, ok := adapter.(RequestAwareCreateParser)
	if !ok {
		t.Fatal("manifest adapter does not expose ParseCreateWithRequest")
	}
	parsed, err := aware.ParseCreateWithRequest(context.Background(), req, successURL)
	if err != nil || parsed.Status != StatusSucceeded || parsed.Result == nil || len(parsed.Result.Audios) != 1 {
		t.Fatalf("parsed URL = %#v err=%v", parsed, err)
	}
	audio := parsed.Result.Audios[0]
	if audio.URL != "https://example.com/song.mp3" || !audio.Ephemeral || audio.MIMEType != "audio/wav" {
		t.Fatalf("URL audio = %#v", audio)
	}
	if parsed.Result.Usage["music_duration"] != float64(25364) {
		t.Fatalf("usage = %#v", parsed.Result.Usage)
	}

	// Response: hex mode (converted to an inline data URL).
	hexReq := GenerationRequest{
		Model: "music-3.0", Prompt: "x",
		Extra: map[string]any{"is_instrumental": true},
		ProviderOptions: map[string]map[string]any{"minimax-music": {
			"output_format": "hex", "audio_setting": map[string]any{"format": "wav"},
		}},
	}
	hexResp := []byte(`{"data":{"audio":"52494646","status":2},"base_resp":{"status_code":0,"status_msg":"success"}}`)
	parsedHex, err := aware.ParseCreateWithRequest(context.Background(), hexReq, hexResp)
	if err != nil || parsedHex.Status != StatusSucceeded || len(parsedHex.Result.Audios) != 1 {
		t.Fatalf("parsed hex = %#v err=%v", parsedHex, err)
	}
	hexAudio := parsedHex.Result.Audios[0]
	if hexAudio.DataURL != "data:audio/wav;base64,UklGRg==" || hexAudio.MIMEType != "audio/wav" {
		t.Fatalf("hex audio = %#v", hexAudio)
	}

	// Error response.
	failed, err := adapter.ParseCreate(context.Background(), []byte(`{"base_resp":{"status_code":1008,"status_msg":"insufficient balance"}}`))
	if err != nil || failed.Status != StatusFailed {
		t.Fatalf("error response = %#v err=%v", failed, err)
	}
	// Missing audio with success code is treated as failed.
	empty, err := adapter.ParseCreate(context.Background(), []byte(`{"data":{"status":1},"base_resp":{"status_code":0,"status_msg":"success"}}`))
	if err != nil || empty.Status != StatusFailed {
		t.Fatalf("empty audio response = %#v err=%v", empty, err)
	}
}
