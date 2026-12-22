package protocol

import (
	"context"
	"encoding/base64"
	"os"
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
