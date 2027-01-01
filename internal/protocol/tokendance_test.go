package protocol

import (
	"context"
	"encoding/base64"
	"os"
	"strings"
	"testing"
)

func TestTokendanceProvidersParse(t *testing.T) {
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
	kling := byID["tokendance-kling-text2video"]
	if kling == nil {
		t.Fatal("missing kling adapter")
	}
	created, err := kling.ParsePoll(context.Background(), PollContext{TaskID: "task-1"}, []byte(`{"data":{"id":"task-1","status":"succeeded","outputs":[{"type":"video","url":"https://cdn.example/a.mp4"}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != StatusSucceeded || created.Result == nil || len(created.Result.Videos) != 1 || created.Result.Videos[0].URL != "https://cdn.example/a.mp4" {
		t.Fatalf("kling poll = %+v", created)
	}
	qwen := byID["tokendance-qwen-image"]
	img, err := qwen.ParseCreate(context.Background(), []byte(`{"output":{"choices":[{"message":{"content":[{"image":"https://cdn.example/a.png"}]}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if img.Status != StatusSucceeded || img.Result == nil || len(img.Result.Images) != 1 || img.Result.Images[0].URL != "https://cdn.example/a.png" {
		t.Fatalf("qwen create = %+v", img)
	}
}

func TestTokendanceTTSSSEAndJSONL(t *testing.T) {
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
	// Seed TTS 2.0: SSE data frames, terminal code 20000000 is success.
	first := base64.StdEncoding.EncodeToString([]byte("first"))
	second := base64.StdEncoding.EncodeToString([]byte("second"))
	body := []byte("data: {\"code\":0,\"data\":\"" + first + "\"}\ndata: {\"code\":0,\"data\":\"" + second + "\"}\ndata: {\"code\":20000000,\"message\":\"ok\"}\n")
	tts2 := byID["tokendance-ark-tts-2-0"]
	result, err := tts2.ParseCreate(context.Background(), body)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusSucceeded || result.Result == nil || len(result.Result.Audios) != 1 {
		t.Fatalf("tts2 result = %+v", result)
	}
	// Seed TTS 3.0: voice in path template.
	tts3 := byID["tokendance-ark-tts-3-0"]
	spec, err := tts3.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Capability: CapabilityAudio, Model: "seed-tts-3.0", Prompt: "hi", Extra: map[string]any{"audioVoice": "voice-1"}}})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path != "/v3/text-to-speech/voice-1/streaming" {
		t.Fatalf("tts3 path = %q", spec.Path)
	}
	// Kling TTS synchronous response.
	klingTTS := byID["tokendance-kling-tts"]
	audio, err := klingTTS.ParseCreate(context.Background(), []byte(`{"data":{"task_status":"succeed","task_result":{"audios":[{"id":"a1","url":"https://cdn.example/a.mp3"}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if audio.Status != StatusSucceeded || audio.Result == nil || len(audio.Result.Audios) != 1 || audio.Result.Audios[0].URL != "https://cdn.example/a.mp3" {
		t.Fatalf("kling tts = %+v", audio)
	}
}

func TestTokendanceASRProvidersParse(t *testing.T) {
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
	cases := []struct {
		id   string
		body string
		text string
	}{
		{"tokendance-qwen-asr", `{"output":{"text":"你好"}}`, "你好"},
		{"tokendance-qwen3-asr", `{"choices":[{"message":{"content":"你好"}}]}`, "你好"},
		{"tokendance-deepseek-asr", `{"text":"你好","duration_ms":1000}`, "你好"},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			res, err := byID[tc.id].ParseCreate(context.Background(), []byte(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			if res.Status != StatusSucceeded || res.Result == nil || res.Result.Text != tc.text {
				t.Fatalf("parsed = %+v", res)
			}
		})
	}
}

func TestTokendanceYinchaoMusicParse(t *testing.T) {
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
	song := byID["tokendance-yinchao-song"]
	created, err := song.ParseCreate(context.Background(), []byte(`{"id":"task-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	if created.TaskID != "task-1" || created.Status != StatusPending {
		t.Fatalf("song create = %+v", created)
	}
	streaming, err := song.ParsePoll(context.Background(), PollContext{TaskID: "task-1"}, []byte(`{"id":"task-1","choices":[{"status":"stream","pipe_url":"https://cdn/p.mp3"},{"status":"done","audio_url":"https://cdn/a.mp3"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if streaming.Status != StatusProcessing || streaming.Result == nil || len(streaming.Result.Audios) != 1 || streaming.Result.Audios[0].URL != "https://cdn/a.mp3" {
		t.Fatalf("song polling = %+v", streaming)
	}
	done, err := song.ParsePoll(context.Background(), PollContext{TaskID: "task-1"}, []byte(`{"id":"task-1","choices":[{"status":"done","audio_url":"https://cdn/a.mp3"},{"status":"done","audio_url":"https://cdn/b.mp3"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != StatusSucceeded || len(done.Result.Audios) != 2 {
		t.Fatalf("song done = %+v", done)
	}
	lyric := byID["tokendance-yinchao-lyric"]
	text, err := lyric.ParseCreate(context.Background(), []byte(`{"title":"半透明的薄雾","lyric":"[VERSE]\n赤脚踩碎细浪的光"}`))
	if err != nil {
		t.Fatal(err)
	}
	if text.Status != StatusSucceeded || text.Result == nil || text.Result.Text != "半透明的薄雾\n\n[VERSE]\n赤脚踩碎细浪的光" {
		t.Fatalf("lyric = %+v", text)
	}
}

func TestTokendanceKling30AudioWatermarkEnhanceAndOmni(t *testing.T) {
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
	yes := true
	t2v := byID["tokendance-kling-text2video"]
	if t2v == nil {
		t.Fatal("missing tokendance kling t2v")
	}
	spec, err := t2v.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-3.0", Prompt: "city", Resolution: "1080P", AspectRatio: "16:9", Duration: 5,
		GenerateAudio: &yes, Watermark: true,
		ProviderOptions: map[string]map[string]any{"tokendance-kling-text2video": {"enhance_prompt": true}},
	}})
	if err != nil {
		t.Fatalf("t2v build: %v", err)
	}
	if spec.Path != "/v1/text2video" {
		t.Fatalf("t2v path = %q", spec.Path)
	}
	body := manifestTestBody(t, spec)
	settings, _ := body["settings"].(map[string]any)
	if settings["resolution"] != "1080p" || settings["audio"] != "native" || settings["multi_shot"] != true || settings["enhance_prompt"] != true {
		t.Fatalf("t2v settings = %#v", settings)
	}
	opts, _ := body["options"].(map[string]any)
	wm, _ := opts["watermark_info"].(map[string]any)
	if wm["enabled"] != true {
		t.Fatalf("t2v watermark = %#v", body["options"])
	}

	omni := byID["tokendance-kling-omni-video"]
	if omni == nil {
		t.Fatal("missing tokendance kling omni provider")
	}
	spec, err = omni.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-3.0-omni", Prompt: "dancer", Resolution: "720p", AspectRatio: "16:9", Duration: 7, GenerateAudio: &yes,
		Images: []MediaReference{{Kind: "image", Role: "refer_image", URL: "https://example.test/img.png"}},
		Videos: []MediaReference{{Kind: "video", Role: "base_video", URL: "https://example.test/v.mp4"}},
	}})
	if err != nil {
		t.Fatalf("omni build: %v", err)
	}
	if spec.Path != "/v1/omni-video" {
		t.Fatalf("omni path = %q", spec.Path)
	}
	pollSpec, err := omni.BuildPoll(context.Background(), PollContext{TaskID: "t-123"})
	if err != nil {
		t.Fatalf("omni poll build: %v", err)
	}
	if pollSpec.Path != "/v1/omni-video/t-123" {
		t.Fatalf("omni poll path = %q", pollSpec.Path)
	}
	body = manifestTestBody(t, spec)
	contents, _ := body["contents"].([]any)
	seen := map[string]bool{}
	for _, raw := range contents {
		if m, ok := raw.(map[string]any); ok {
			if typ, _ := m["type"].(string); typ != "" {
				seen[typ] = true
			}
		}
	}
	if !seen["prompt"] || !seen["refer_image"] || !seen["base_video"] {
		t.Fatalf("omni contents = %#v", contents)
	}
	settings, _ = body["settings"].(map[string]any)
	if settings["resolution"] != "720p" || settings["duration"] != float64(7) || settings["audio"] != "on" || settings["enhance_prompt"] != false || settings["aspect_ratio"] != "16:9" {
		t.Fatalf("omni settings = %#v", settings)
	}
	opts, _ = body["options"].(map[string]any)
	wm, _ = opts["watermark_info"].(map[string]any)
	if wm["enabled"] != false {
		t.Fatalf("omni watermark = %#v", body["options"])
	}
}

func TestTokendanceKling40V2And45V3(t *testing.T) {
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

	// Kling 4.0 V2 text-to-video.
	v2t2v := byID["tokendance-kling-v2-text2video"]
	if v2t2v == nil {
		t.Fatal("missing tokendance kling v2 t2v")
	}
	spec, err := v2t2v.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-4.0", Prompt: "v2 city", Duration: 10, AspectRatio: "21:9", Resolution: "4K", Watermark: true,
		ProviderOptions: map[string]map[string]any{"tokendance-kling-v2-text2video": {"dynamic_range": "hdr"}},
	}})
	if err != nil {
		t.Fatalf("v2 t2v build: %v", err)
	}
	if spec.Path != "/v2/text2video" {
		t.Fatalf("v2 t2v path = %q", spec.Path)
	}
	body := manifestTestBody(t, spec)
	settings, _ := body["settings"].(map[string]any)
	if settings["resolution"] != "4k" || settings["aspect_ratio"] != "21:9" || settings["duration"] != float64(10) || settings["dynamic_range"] != "hdr" {
		t.Fatalf("v2 t2v settings = %#v", settings)
	}
	opts, _ := body["options"].(map[string]any)
	wm, _ := opts["watermark_info"].(map[string]any)
	if wm["enabled"] != true {
		t.Fatalf("v2 t2v watermark = %#v", body["options"])
	}
	pollSpec, err := v2t2v.BuildPoll(context.Background(), PollContext{TaskID: "t-1"})
	if err != nil || pollSpec.Path != "/v2/text2video/t-1" {
		t.Fatalf("v2 t2v poll = %q err=%v", pollSpec.Path, err)
	}

	// Kling 4.0 Flash V2 i2v defaults 720p, supports middle frame and HDR opt-in.
	v2i2v := byID["tokendance-kling-v2-image2video"]
	if v2i2v == nil {
		t.Fatal("missing tokendance kling v2 i2v")
	}
	spec, err = v2i2v.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-4.0-flash", Prompt: "flash frames",
		Images: []MediaReference{
			{Kind: "image", Role: "first_frame", URL: "https://example.test/f.png"},
			{Kind: "image", Role: "middle_frame", URL: "https://example.test/m.png"},
		},
	}})
	if err != nil {
		t.Fatalf("v2 i2v build: %v", err)
	}
	if spec.Path != "/v2/image2video" {
		t.Fatalf("v2 i2v path = %q", spec.Path)
	}
	body = manifestTestBody(t, spec)
	contents, _ := body["contents"].([]any)
	if len(contents) != 3 {
		t.Fatalf("v2 i2v contents = %#v", contents)
	}
	seen := map[string]bool{}
	for _, raw := range contents {
		if m, ok := raw.(map[string]any); ok {
			if typ, _ := m["type"].(string); typ != "" {
				seen[typ] = true
			}
		}
	}
	if !seen["prompt"] || !seen["first_frame"] || !seen["middle_frame"] {
		t.Fatalf("v2 i2v content types = %#v", seen)
	}
	settings, _ = body["settings"].(map[string]any)
	if settings["resolution"] != "720p" || settings["aspect_ratio"] != "16:9" {
		t.Fatalf("v2 i2v settings = %#v", settings)
	}
	if _, hasDuration := settings["duration"]; hasDuration {
		t.Fatalf("v2 i2v should omit unset duration: %#v", settings)
	}
	if _, hasDynamic := settings["dynamic_range"]; hasDynamic {
		t.Fatalf("v2 i2v should omit unset dynamic_range: %#v", settings)
	}

	// Kling 4.0 V2 Omni: native audio default, original override, adaptive ratio.
	v2omni := byID["tokendance-kling-v2-omni-video"]
	if v2omni == nil {
		t.Fatal("missing tokendance kling v2 omni")
	}
	spec, err = v2omni.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-4.0", Prompt: "v2 omni", Duration: 7,
		Images:          []MediaReference{{Kind: "image", Role: "refer_image", URL: "https://example.test/r.png"}},
		Videos:          []MediaReference{{Kind: "video", Role: "base_video", URL: "https://example.test/in.mp4"}},
		ProviderOptions: map[string]map[string]any{"tokendance-kling-v2-omni-video": {"audio": "original"}},
	}})
	if err != nil {
		t.Fatalf("v2 omni build: %v", err)
	}
	if spec.Path != "/v2/omni-video" {
		t.Fatalf("v2 omni path = %q", spec.Path)
	}
	body = manifestTestBody(t, spec)
	contents, _ = body["contents"].([]any)
	if len(contents) != 3 {
		t.Fatalf("v2 omni contents = %#v", contents)
	}
	seen = map[string]bool{}
	for _, raw := range contents {
		if m, ok := raw.(map[string]any); ok {
			if typ, _ := m["type"].(string); typ != "" {
				seen[typ] = true
			}
		}
	}
	if !seen["prompt"] || !seen["refer_image"] || !seen["base_video"] {
		t.Fatalf("v2 omni types = %#v", seen)
	}
	settings, _ = body["settings"].(map[string]any)
	if settings["audio"] != "original" || settings["resolution"] != "1080p" || settings["aspect_ratio"] != "adaptive" || settings["duration"] != float64(7) {
		t.Fatalf("v2 omni settings = %#v", settings)
	}

	// Kling 4.5 V3 text-to-video.
	v3t2v := byID["tokendance-kling-v3-text2video"]
	if v3t2v == nil {
		t.Fatal("missing tokendance kling v3 t2v")
	}
	spec, err = v3t2v.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-4.5-preview", Prompt: "v45 city", Resolution: "480P", AspectRatio: "9:16", Duration: 12,
		ProviderOptions: map[string]map[string]any{"tokendance-kling-v3-text2video": {"prompt_mode": "precision"}},
	}})
	if err != nil {
		t.Fatalf("v3 t2v build: %v", err)
	}
	if spec.Path != "/v3/text2video" {
		t.Fatalf("v3 t2v path = %q", spec.Path)
	}
	body = manifestTestBody(t, spec)
	settings, _ = body["settings"].(map[string]any)
	if settings["resolution"] != "480p" || settings["aspect_ratio"] != "9:16" || settings["duration"] != float64(12) || settings["prompt_mode"] != "precision" {
		t.Fatalf("v3 t2v settings = %#v", settings)
	}

	// Kling 4.5 V3 i2v: first/last frames; unset aspect omitted; default 1080p director.
	v3i2v := byID["tokendance-kling-v3-image2video"]
	if v3i2v == nil {
		t.Fatal("missing tokendance kling v3 i2v")
	}
	spec, err = v3i2v.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-4.5-preview", Prompt: "v45 frames",
		Images: []MediaReference{
			{ID: "start", Kind: "image", Role: "first_frame", URL: "https://example.test/f.png"},
			{ID: "end", Kind: "image", Role: "last_frame", URL: "https://example.test/l.png"},
		},
	}})
	if err != nil {
		t.Fatalf("v3 i2v build: %v", err)
	}
	if spec.Path != "/v3/image2video" {
		t.Fatalf("v3 i2v path = %q", spec.Path)
	}
	body = manifestTestBody(t, spec)
	contents, _ = body["contents"].([]any)
	if len(contents) != 3 {
		t.Fatalf("v3 i2v contents = %#v", contents)
	}
	seen = map[string]bool{}
	for _, raw := range contents {
		if m, ok := raw.(map[string]any); ok {
			if typ, _ := m["type"].(string); typ != "" {
				seen[typ] = true
				if typ == "first_frame" && m["id"] != "start" {
					t.Fatalf("v3 i2v first_frame id = %#v", m)
				}
			}
		}
	}
	if !seen["prompt"] || !seen["first_frame"] || !seen["last_frame"] {
		t.Fatalf("v3 i2v content types = %#v", seen)
	}
	settings, _ = body["settings"].(map[string]any)
	if settings["resolution"] != "1080p" || settings["prompt_mode"] != "director" {
		t.Fatalf("v3 i2v settings = %#v", settings)
	}
	if _, hasAspect := settings["aspect_ratio"]; hasAspect {
		t.Fatalf("v3 i2v should omit unset aspect_ratio: %#v", settings)
	}
	if _, hasDuration := settings["duration"]; hasDuration {
		t.Fatalf("v3 i2v should omit unset duration: %#v", settings)
	}

	// Kling 4.5 V3 draft-to-video.
	v3draft := byID["tokendance-kling-v3-draft2video"]
	if v3draft == nil {
		t.Fatal("missing tokendance kling v3 draft2video")
	}
	spec, err = v3draft.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model:           "kling-4.5-preview",
		ProviderOptions: map[string]map[string]any{"tokendance-kling-v3-draft2video": {"draft_id": "draft-123"}},
	}})
	if err != nil {
		t.Fatalf("v3 draft build: %v", err)
	}
	if spec.Path != "/v3/draft2video" {
		t.Fatalf("v3 draft path = %q", spec.Path)
	}
	body = manifestTestBody(t, spec)
	if body["draft_id"] != "draft-123" {
		t.Fatalf("v3 draft body = %#v", body)
	}
	settings, _ = body["settings"].(map[string]any)
	if settings["resolution"] != "1080p" {
		t.Fatalf("v3 draft settings = %#v", settings)
	}
	pollSpec, err = v3draft.BuildPoll(context.Background(), PollContext{TaskID: "t-9"})
	if err != nil || pollSpec.Path != "/v3/draft2video/t-9" {
		t.Fatalf("v3 draft poll = %q err=%v", pollSpec.Path, err)
	}
	if _, err := v3draft.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Model: "kling-4.5-preview"}}); err == nil || !strings.Contains(err.Error(), "draft_id") {
		t.Fatalf("v3 draft missing id error = %v", err)
	}
}
