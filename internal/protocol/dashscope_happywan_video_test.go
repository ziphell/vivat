package protocol

import (
	"context"
	"strings"
	"testing"
)

func TestDashscopeHappyWanVideoCreateAndLifecycle(t *testing.T) {
	adapter := officialPackageAdapter(t, "dashscope-happywan-video.yingce-plugin", "dashscope-happywan-video")
	base := "https://ws-demo.cn-beijing.maas.aliyuncs.com"
	create, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model: "happywan-prime", Prompt: "月光下的屋顶，小猫奔跑", Duration: 5, AspectRatio: "16:9", Resolution: "1080p",
		GenerateAudio: testBoolPtr(true), Watermark: true,
		Inputs: []MediaReference{
			{URL: "https://cdn.example/audio.mp3", Kind: "audio", Role: "reference_audio", Order: 3},
			{URL: "https://cdn.example/image.png", Kind: "image", Role: "reference_image", Order: 1},
			{URL: "https://cdn.example/video.mp4", Kind: "video", Role: "reference_video", Order: 2},
		},
		ProviderOptions: map[string]map[string]any{"dashscope-happywan-video": {
			"reference_task_type": "reference", "dynamic_range": "SDR", "return_last_frame": true, "output_format": "mov",
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if create.Method != "POST" || create.Path != "/api/v1/services/aigc/video-generation/video-synthesis" || !create.OriginPath || create.Headers["X-DashScope-Async"] != "enable" {
		t.Fatalf("create = %#v", create)
	}
	body := manifestTestBody(t, create)
	input, _ := body["input"].(map[string]any)
	media, _ := input["media"].([]any)
	if input["prompt"] != "月光下的屋顶，小猫奔跑" || len(media) != 3 {
		t.Fatalf("input = %#v", input)
	}
	first := media[0].(map[string]any)
	second := media[1].(map[string]any)
	third := media[2].(map[string]any)
	if first["type"] != "reference_image" || first["url"] != "https://cdn.example/image.png" ||
		second["type"] != "reference_video" || third["type"] != "reference_audio" {
		t.Fatalf("media = %#v", media)
	}
	parameters, _ := body["parameters"].(map[string]any)
	if parameters["resolution"] != "1080P" || parameters["ratio"] != "16:9" || parameters["duration"] != float64(5) ||
		parameters["audio"] != true || parameters["watermark"] != true || parameters["reference_task_type"] != "reference" ||
		parameters["dynamic_range"] != "sdr" || parameters["return_last_frame"] != true || parameters["output_format"] != "mov" {
		t.Fatalf("parameters = %#v", parameters)
	}

	keyframes, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model: "happywan", Prompt: "首尾帧",
		Images: []MediaReference{
			{URL: "https://cdn.example/last.png", Role: "last_frame", Order: 2},
			{URL: "https://cdn.example/first.png", Role: "first_frame", Order: 1},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	keyMedia, _ := manifestTestBody(t, keyframes)["input"].(map[string]any)["media"].([]any)
	if len(keyMedia) != 2 || keyMedia[0].(map[string]any)["type"] != "first_frame" || keyMedia[1].(map[string]any)["type"] != "last_frame" {
		t.Fatalf("keyframes = %#v", keyMedia)
	}

	// 4K is only allowed on happywan-prime / happywan-prime-us.
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{Model: "happywan", Prompt: "x", Resolution: "4k"}}); err == nil {
		t.Fatal("4K accepted for standard happywan")
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{Model: "happywan-prime", Prompt: "x", Resolution: "4k", AspectRatio: "uhd"}}); err != nil {
		t.Fatalf("4K on prime rejected: %v", err)
	}

	// Edit/extend constraints and media exclusivity.
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model: "happywan", Prompt: "edit", AspectRatio: "16:9", Duration: 5,
		Videos:          []MediaReference{{URL: "https://cdn.example/v.mp4", Role: "reference_video"}},
		ProviderOptions: map[string]map[string]any{"dashscope-happywan-video": {"reference_task_type": "edit"}},
	}}); err == nil {
		t.Fatal("edit accepted with ratio != adaptive")
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model: "happywan", AspectRatio: "adaptive", Duration: -1,
		Videos:          []MediaReference{{URL: "https://cdn.example/v.mp4", Role: "reference_video"}},
		ProviderOptions: map[string]map[string]any{"dashscope-happywan-video": {"reference_task_type": "extend"}},
	}}); err != nil {
		t.Fatalf("extend with reference_video only rejected: %v", err)
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model: "happywan", Prompt: "x", AspectRatio: "adaptive", Duration: -1,
		Images:          []MediaReference{{URL: "https://cdn.example/i.png", Role: "first_frame"}},
		Videos:          []MediaReference{{URL: "https://cdn.example/v.mp4", Role: "reference_video"}},
		ProviderOptions: map[string]map[string]any{"dashscope-happywan-video": {"reference_task_type": "extend"}},
	}}); err == nil {
		t.Fatal("extend accepted with non-video media")
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model: "happywan", Prompt: "x",
		Images: []MediaReference{{URL: "https://cdn.example/i.png", Role: "first_frame"}},
		Videos: []MediaReference{{URL: "https://cdn.example/v.mp4", Role: "reference_video"}},
	}}); err == nil {
		t.Fatal("first_frame combined with reference_video accepted")
	}
	// Edit requires reference_video; text / first-last-frame tasks must stay auto.
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model: "happywan", Prompt: "edit", AspectRatio: "adaptive", Duration: -1,
		ProviderOptions: map[string]map[string]any{"dashscope-happywan-video": {"reference_task_type": "edit"}},
	}}); err == nil || !strings.Contains(err.Error(), "必须提供参考视频") {
		t.Fatalf("edit without reference_video should fail, got %v", err)
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model: "happywan", Prompt: "x",
		ProviderOptions: map[string]map[string]any{"dashscope-happywan-video": {"reference_task_type": "reference"}},
	}}); err == nil || !strings.Contains(err.Error(), "必须为 auto") {
		t.Fatalf("text-only reference task should fail, got %v", err)
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model: "happywan", Prompt: "x",
		Images:          []MediaReference{{URL: "https://cdn.example/i.png", Role: "first_frame"}},
		ProviderOptions: map[string]map[string]any{"dashscope-happywan-video": {"reference_task_type": "reference"}},
	}}); err == nil || !strings.Contains(err.Error(), "必须为 auto") {
		t.Fatalf("first_frame reference task should fail, got %v", err)
	}
	// UHD/DCI require 4K and are not supported for first/last-frame image-to-video.
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model: "happywan-prime", Prompt: "x", Resolution: "1080P", AspectRatio: "UHD",
	}}); err == nil || !strings.Contains(err.Error(), "resolution=4K") {
		t.Fatalf("UHD without 4K should fail, got %v", err)
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{
		Model: "happywan-prime", Prompt: "x", Resolution: "4K", AspectRatio: "UHD",
		Images: []MediaReference{{URL: "https://cdn.example/i.png", Role: "first_frame"}},
	}}); err == nil || !strings.Contains(err.Error(), "图生视频") {
		t.Fatalf("first_frame UHD should fail, got %v", err)
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{Model: "happywan"}}); err == nil {
		t.Fatal("empty prompt and media accepted")
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{Model: "wan3.0-video", Prompt: "x"}}); err == nil {
		t.Fatal("wan3.0-video accepted by HappyWan plugin")
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{BaseURL: base, Request: GenerationRequest{Model: "happywan", Prompt: "x", Duration: 46}}); err == nil {
		t.Fatal("duration 46 accepted")
	}

	created, err := adapter.ParseCreate(context.Background(), []byte(`{"output":{"task_id":"hw-task-1","task_status":"PENDING"},"request_id":"req-1"}`))
	if err != nil || created.TaskID != "hw-task-1" || created.Status != StatusPending {
		t.Fatalf("create result = %#v err=%v", created, err)
	}
	poll, err := adapter.BuildPoll(context.Background(), PollContext{BaseURL: base, TaskID: created.TaskID})
	if err != nil || poll.Path != "/api/v1/tasks/hw-task-1" || !poll.OriginPath {
		t.Fatalf("poll = %#v err=%v", poll, err)
	}
	succeeded, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: created.TaskID}, []byte(`{"output":{"task_id":"hw-task-1","task_status":"SUCCEEDED","video_url":"https://dashscope-result.example/happywan.mp4"},"usage":{"video_count":1,"duration":5.0,"fps":24,"SR":1080}}`))
	if err != nil || succeeded.Status != StatusSucceeded || len(succeeded.Result.Videos) != 1 || !succeeded.Result.Videos[0].Ephemeral {
		t.Fatalf("success = %#v err=%v", succeeded, err)
	}
	unknown, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: created.TaskID}, []byte(`{"output":{"task_id":"hw-task-1","task_status":"UNKNOWN"}}`))
	if err != nil || unknown.Status != StatusFailed {
		t.Fatalf("unknown = %#v err=%v", unknown, err)
	}
}
