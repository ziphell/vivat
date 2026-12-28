package protocol

import (
	"context"
	"strings"
	"testing"
)

func TestDashscopeHappyShrimpMusicCreateAndLifecycle(t *testing.T) {
	adapter := officialPackageAdapter(t, "dashscope-happyshrimp-music.yingce-plugin", "dashscope-happyshrimp-music")
	base := "https://ws-demo.cn-beijing.maas.aliyuncs.com"
	falseVal := false
	create, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model: "happyshrimp-2.0", Prompt: "写一首轻快的中文民谣，讲毕业后第一次回学校。木吉他指弹开场，女声演唱。",
		Audios: []MediaReference{{URL: "https://cdn.example/ref.mp3", Kind: "audio", Order: 1}},
		ProviderOptions: map[string]map[string]any{"dashscope-happyshrimp-music": {
			"lyrics": "[Verse]\n校门口的树叶落满了台阶", "title": "下次见面", "enable_aigc_watermark": falseVal,
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if create.Method != "POST" || create.Path != "/api/v1/services/aigc/music-generation/music-synthesis" || !create.OriginPath || create.Headers["X-DashScope-Async"] != "enable" {
		t.Fatalf("create = %#v", create)
	}
	body := manifestTestBody(t, create)
	if body["model"] != "happyshrimp-2.0" {
		t.Fatalf("model = %#v", body["model"])
	}
	input, _ := body["input"].(map[string]any)
	if input["prompt"] != "写一首轻快的中文民谣，讲毕业后第一次回学校。木吉他指弹开场，女声演唱。" ||
		input["lyrics"] != "[Verse]\n校门口的树叶落满了台阶" || input["title"] != "下次见面" {
		t.Fatalf("input = %#v", input)
	}
	refs, _ := input["ref_audios"].([]any)
	if len(refs) != 1 || refs[0].(map[string]any)["url"] != "https://cdn.example/ref.mp3" {
		t.Fatalf("ref_audios = %#v", input["ref_audios"])
	}
	parameters, _ := body["parameters"].(map[string]any)
	if parameters["enable_aigc_watermark"] != false {
		t.Fatalf("parameters = %#v", parameters)
	}

	// Text-to-music with no reference audio and no optional fields.
	plain, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model: "happyshrimp-2.0", Prompt: "一段 30 秒的纯音乐，钢琴与弦乐",
	}})
	if err != nil {
		t.Fatal(err)
	}
	plainInput, _ := manifestTestBody(t, plain)["input"].(map[string]any)
	if _, has := plainInput["ref_audios"]; has {
		t.Fatalf("plain input should omit ref_audios: %#v", plainInput)
	}

	// Validations.
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{Model: "wan3.0-video", Prompt: "x"}}); err == nil {
		t.Fatal("non-happyshrimp model accepted")
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{Model: "happyshrimp-2.0", Prompt: "  "}}); err == nil {
		t.Fatal("empty prompt accepted")
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{Model: "happyshrimp-2.0", Prompt: strings.Repeat("音", 5001)}}); err == nil {
		t.Fatal("prompt over 5000 chars accepted")
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model: "happyshrimp-2.0", Prompt: "x",
		Audios: []MediaReference{{URL: "a"}, {URL: "b"}, {URL: "c"}, {URL: "d"}},
	}}); err == nil {
		t.Fatal("more than 3 reference audios accepted")
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model: "happyshrimp-2.0", Prompt: "x",
		ProviderOptions: map[string]map[string]any{"dashscope-happyshrimp-music": {"title": strings.Repeat("长", 51)}},
	}}); err == nil {
		t.Fatal("title over 50 chars accepted")
	}

	created, err := adapter.ParseCreate(context.Background(), []byte(`{"output":{"task_id":"music-task-1","task_status":"PENDING"},"request_id":"req-1"}`))
	if err != nil || created.TaskID != "music-task-1" || created.Status != StatusPending {
		t.Fatalf("create result = %#v err=%v", created, err)
	}
	poll, err := adapter.BuildPoll(context.Background(), PollContext{BaseURL: base, TaskID: created.TaskID})
	if err != nil || poll.Path != "/api/v1/tasks/music-task-1" || !poll.OriginPath {
		t.Fatalf("poll = %#v err=%v", poll, err)
	}
	succeeded, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: created.TaskID}, []byte(`{"output":{"task_id":"music-task-1","task_status":"SUCCEEDED","audio_url":"https://example.com/result/song.mp3","raw_audio_url":"https://example.com/result/song.wav","title":"下次见面","lyrics":"[Verse]"},"usage":{"song_count":1,"output_audio_duration":152.4,"ref_audio_count":1}}`))
	if err != nil || succeeded.Status != StatusSucceeded || len(succeeded.Result.Audios) != 1 {
		t.Fatalf("success = %#v err=%v", succeeded, err)
	}
	if succeeded.Result.Audios[0].URL != "https://example.com/result/song.mp3" || !succeeded.Result.Audios[0].Ephemeral {
		t.Fatalf("audio result = %#v", succeeded.Result.Audios[0])
	}
	wavOnly, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: created.TaskID}, []byte(`{"output":{"task_id":"music-task-1","task_status":"SUCCEEDED","raw_audio_url":"https://example.com/result/song.wav"}}`))
	if err != nil || wavOnly.Status != StatusSucceeded || len(wavOnly.Result.Audios) != 1 || wavOnly.Result.Audios[0].URL != "https://example.com/result/song.wav" {
		t.Fatalf("wav fallback = %#v err=%v", wavOnly, err)
	}
	unknown, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: created.TaskID}, []byte(`{"output":{"task_id":"music-task-1","task_status":"UNKNOWN"}}`))
	if err != nil || unknown.Status != StatusFailed {
		t.Fatalf("unknown = %#v err=%v", unknown, err)
	}
}
