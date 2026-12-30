package protocol

import (
	"context"
	"strings"
	"testing"
)

func mediaKitSeparateVoiceAdapter(t *testing.T) Adapter {
	t.Helper()
	return officialPackageAdapter(t, "volcengine-mediakit-audio.yingce-plugin", "volcengine-mediakit-separate-voice")
}

func TestVolcengineMediaKitSeparateVoiceBuildsCreateRequest(t *testing.T) {
	adapter := mediaKitSeparateVoiceAdapter(t)
	md := adapter.Metadata()
	if !md.Kind.IsProcessing() || md.RequiresPublicMediaURLs {
		t.Fatalf("metadata = %#v", md)
	}
	found := false
	for _, action := range md.Actions {
		if action == "voice-separate" {
			found = true
		}
	}
	if !found {
		t.Fatalf("actions = %#v", md.Actions)
	}
	// Video input + Drama scene options.
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model:  "separate-voice",
		Videos: []MediaReference{{URL: "https://cdn.example/drama.mp4"}},
		ProviderOptions: map[string]map[string]any{
			"volcengine-mediakit-separate-voice": {
				"scene": "Drama", "output_format": "mp3", "queue_id": "q1", "callback_url": "https://cb.example/hook", "callback_args": "abc",
			},
		},
		Extra: map[string]any{"idempotencyKey": "sep-1"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Method != "POST" || spec.Path != "/api/v1/tools/separate-voice" || spec.ContentType != "application/json" {
		t.Fatalf("create spec = %#v", spec)
	}
	body := manifestTestBody(t, spec)
	want := map[string]any{
		"video_url": "https://cdn.example/drama.mp4", "scene": "Drama", "output_format": "mp3",
		"queue_id": "q1", "callback_url": "https://cb.example/hook", "callback_args": "abc", "client_token": "sep-1",
	}
	for k, v := range want {
		if body[k] != v {
			t.Fatalf("%s = %#v, want %#v (body=%#v)", k, body[k], v, body)
		}
	}
	if _, ok := body["audio_url"]; ok {
		t.Fatalf("video input should not send audio_url: %#v", body)
	}
	if _, ok := body["media_output_destination"]; ok {
		t.Fatalf("unset media_output_destination must be omitted: %#v", body)
	}
	// Audio input with local mediakit upload id and default scene/format.
	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model:  "separate-voice",
		Audios: []MediaReference{{URL: "local.wav", Metadata: map[string]any{MediaUploadIDKey: "mediakit://file-9"}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	body = manifestTestBody(t, spec)
	if body["audio_url"] != "mediakit://file-9" || body["scene"] != "Audio" || body["output_format"] != "aac" {
		t.Fatalf("audio body = %#v", body)
	}
	if _, ok := body["video_url"]; ok {
		t.Fatalf("audio input should not send video_url: %#v", body)
	}
	// Both present: video_url wins over audio_url (per MediaKit docs).
	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model:  "separate-voice",
		Videos: []MediaReference{{URL: "https://cdn.example/v.mp4"}},
		Audios: []MediaReference{{URL: "https://cdn.example/a.wav"}},
	}})
	if err != nil {
		t.Fatalf("both inputs rejected: %v", err)
	}
	body = manifestTestBody(t, spec)
	if body["video_url"] != "https://cdn.example/v.mp4" {
		t.Fatalf("video_url should win: %#v", body)
	}
	if _, ok := body["audio_url"]; ok {
		t.Fatalf("audio_url must be omitted when video present: %#v", body)
	}
}

func TestVolcengineMediaKitSeparateVoiceValidation(t *testing.T) {
	adapter := mediaKitSeparateVoiceAdapter(t)
	valid := func() GenerationRequest {
		return GenerationRequest{Model: "separate-voice", Audios: []MediaReference{{URL: "https://cdn.example/a.wav"}}}
	}
	tests := []struct {
		name    string
		mutate  func(*GenerationRequest)
		message string
	}{
		{"no input", func(r *GenerationRequest) { r.Audios = nil }, "1 个音频或视频"},
		{"two audio inputs", func(r *GenerationRequest) {
			r.Audios = append(r.Audios, MediaReference{URL: "https://cdn.example/b.wav"})
		}, "至多 1 个"},
		{"two video inputs", func(r *GenerationRequest) {
			r.Audios = nil
			r.Videos = []MediaReference{{URL: "https://cdn.example/a.mp4"}, {URL: "https://cdn.example/b.mp4"}}
		}, "至多 1 个"},
		{"bad scene", func(r *GenerationRequest) {
			r.ProviderOptions = map[string]map[string]any{"volcengine-mediakit-separate-voice": {"scene": "Movie"}}
		}, "scene"},
		{"bad output format", func(r *GenerationRequest) {
			r.ProviderOptions = map[string]map[string]any{"volcengine-mediakit-separate-voice": {"output_format": "ogg"}}
		}, "output_format"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := valid()
			tt.mutate(&req)
			if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: req}); err == nil || !strings.Contains(err.Error(), tt.message) {
				t.Fatalf("err = %v, want %q", err, tt.message)
			}
		})
	}
}

func TestVolcengineMediaKitSeparateVoicePollResponse(t *testing.T) {
	adapter := mediaKitSeparateVoiceAdapter(t)
	created, err := adapter.ParseCreate(context.Background(), []byte(`{"success":true,"task_id":"amk-tool-separate-voice-1","request_id":"req-1"}`))
	if err != nil || created.TaskID != "amk-tool-separate-voice-1" || created.Status == StatusFailed {
		t.Fatalf("created = %#v err=%v", created, err)
	}
	poll, err := adapter.BuildPoll(context.Background(), PollContext{TaskID: "amk-tool-separate-voice-1"})
	if err != nil || poll.Method != "GET" || poll.Path != "/api/v1/tasks/amk-tool-separate-voice-1" {
		t.Fatalf("poll spec = %#v err=%v", poll, err)
	}
	two, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "amk-tool-separate-voice-1"}, []byte(`{"success":true,"task_id":"amk-tool-separate-voice-1","task_type":"separate-voice","status":"completed","result":{"voice_audio_url":"https://out.example/voice.aac","background_audio_url":"https://out.example/bg.aac","duration":120.5}}`))
	if err != nil || two.Status != StatusSucceeded || two.Result == nil || len(two.Result.Audios) != 2 {
		t.Fatalf("two-track poll = %#v err=%v", two, err)
	}
	if two.Result.Audios[0].URL != "https://out.example/voice.aac" || two.Result.Audios[0].Name != "voice" || !two.Result.Audios[0].Ephemeral || two.Result.Audios[1].Name != "background" {
		t.Fatalf("two-track audios = %#v", two.Result.Audios)
	}
	if two.Result.Usage["outputDurationSeconds"] != float64(120.5) {
		t.Fatalf("usage = %#v", two.Result.Usage)
	}
	three, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "amk-tool-separate-voice-1"}, []byte(`{"success":true,"task_id":"amk-tool-separate-voice-1","status":"completed","result":{"voice_audio_url":"https://out.example/voice.aac","music_audio_url":"https://out.example/music.aac","sfx_audio_url":"https://out.example/sfx.aac","duration":30}}`))
	if err != nil || three.Status != StatusSucceeded || three.Result == nil || len(three.Result.Audios) != 3 {
		t.Fatalf("three-track poll = %#v err=%v", three, err)
	}
	if three.Result.Audios[1].Name != "music" || three.Result.Audios[2].Name != "sfx" {
		t.Fatalf("three-track audios = %#v", three.Result.Audios)
	}
	running, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "amk-tool-separate-voice-1"}, []byte(`{"success":true,"task_id":"amk-tool-separate-voice-1","status":"running"}`))
	if err != nil || running.Status == StatusSucceeded || running.Status == StatusFailed {
		t.Fatalf("running poll = %#v err=%v", running, err)
	}
	submitFailed, err := adapter.ParseCreate(context.Background(), []byte(`{"success":false,"task_id":"","error":{"code":"InvalidParameter","type":"BadRequest","message":"Either video_url or audio_url must be provided."}}`))
	if err != nil || submitFailed.Status != StatusFailed || !strings.Contains(submitFailed.Message, "Either video_url") {
		t.Fatalf("submit failed = %#v err=%v", submitFailed, err)
	}
	taskFailed, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "amk-tool-separate-voice-1"}, []byte(`{"success":true,"task_id":"amk-tool-separate-voice-1","status":"failed","error":{"code":"AbilityError","message":"processing failed"}}`))
	if err != nil || taskFailed.Status != StatusFailed || !strings.Contains(taskFailed.Message, "processing failed") {
		t.Fatalf("task failed = %#v err=%v", taskFailed, err)
	}
}
