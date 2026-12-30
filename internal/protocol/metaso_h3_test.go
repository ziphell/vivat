package protocol

import (
	"context"
	"strconv"
	"strings"
	"testing"
)

func TestMetasoH3VideoDurationRange(t *testing.T) {
	adapter := officialPackageAdapter(t, "metaso-h3.yingce-plugin", "metaso-h3")
	for seconds := 4; seconds <= 15; seconds++ {
		t.Run(strconv.Itoa(seconds), func(t *testing.T) {
			spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Model: "MiniMax-H3", Prompt: "a clip", Duration: seconds}})
			if err != nil {
				t.Fatal(err)
			}
			if spec.Path != "/api/minimax/v2/video_generation" {
				t.Fatalf("create path = %q", spec.Path)
			}
			if duration := manifestTestBody(t, spec)["duration"]; duration != float64(seconds) {
				t.Fatalf("upstream duration = %#v, want %d", duration, seconds)
			}
		})
	}
}

func TestMetasoH3NewGenerationFields(t *testing.T) {
	adapter := officialPackageAdapter(t, "metaso-h3.yingce-plugin", "metaso-h3")
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model:         "MiniMax-H3",
		Prompt:        "a fox",
		Duration:      10,
		Resolution:    "768p",
		AspectRatio:   "16:9",
		GenerateAudio: testBoolPtr(false),
		Watermark:     true,
		Images: []MediaReference{
			{URL: "https://cdn.example/ref.png", Role: "reference_image"},
		},
		Videos: []MediaReference{{URL: "https://cdn.example/ref.mp4"}},
		Audios: []MediaReference{{URL: "https://cdn.example/ref.mp3"}},
		ProviderOptions: map[string]map[string]any{
			"metaso-h3": {
				"fast_mode":           true,
				"context_ir_enabled":  true,
				"generate_tail_frame": true,
				"callback_url":        "https://cb.example/hook",
			},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	body := manifestTestBody(t, spec)
	if body["resolution"] != "768P" {
		t.Fatalf("resolution = %#v, want 768P", body["resolution"])
	}
	if body["ratio"] != "16:9" {
		t.Fatalf("ratio = %#v, want 16:9", body["ratio"])
	}
	if body["generate_audio"] != false {
		t.Fatalf("generate_audio = %#v, want false", body["generate_audio"])
	}
	if body["aigc_watermark"] != true {
		t.Fatalf("aigc_watermark = %#v, want true", body["aigc_watermark"])
	}
	for key, want := range map[string]any{
		"fast_mode":           true,
		"context_ir_enabled":  true,
		"generate_tail_frame": true,
		"callback_url":        "https://cb.example/hook",
	} {
		if body[key] != want {
			t.Fatalf("%s = %#v, want %#v", key, body[key], want)
		}
	}
	content, _ := body["content"].([]any)
	if len(content) != 4 {
		t.Fatalf("content len = %d, want 4: %#v", len(content), content)
	}
	wantRoles := map[string]string{
		"image_url": "reference_image",
		"video_url": "reference_video",
		"audio_url": "reference_audio",
	}
	for _, item := range content[1:] {
		obj, _ := item.(map[string]any)
		typ, _ := obj["type"].(string)
		if obj["role"] != wantRoles[typ] {
			t.Fatalf("%s role = %#v, want %s", typ, obj["role"], wantRoles[typ])
		}
	}
	cancel, err := adapter.BuildCancel(context.Background(), PollContext{TaskID: "task-42"})
	if err != nil {
		t.Fatal(err)
	}
	if cancel.Method != "DELETE" || cancel.Path != "/api/minimax/v2/video_generation/task-42" {
		t.Fatalf("cancel = %s %s", cancel.Method, cancel.Path)
	}
}

func TestMetasoH3ValidationsAndResolutionNormalization(t *testing.T) {
	adapter := officialPackageAdapter(t, "metaso-h3.yingce-plugin", "metaso-h3")
	for input, want := range map[string]string{
		"480p":  "480p",
		"768P":  "768P",
		"1080p": "1080p",
		"2k":    "2K",
	} {
		spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Model: "MiniMax-H3", Prompt: "a clip", Duration: 5, Resolution: input}})
		if err != nil {
			t.Fatalf("resolution %q: %v", input, err)
		}
		if got := manifestTestBody(t, spec)["resolution"]; got != want {
			t.Fatalf("resolution %q sent as %#v, want %q", input, got, want)
		}
	}
	cases := []struct {
		name string
		req  GenerationRequest
		want string
	}{
		{
			name: "bad resolution",
			req:  GenerationRequest{Model: "MiniMax-H3", Prompt: "x", Duration: 5, Resolution: "4K"},
			want: "分辨率仅支持",
		},
		{
			name: "duration over temporary 15s limit",
			req:  GenerationRequest{Model: "MiniMax-H3", Prompt: "x", Resolution: "768P", Duration: 16},
			want: "时长不能超过 15 秒",
		},
		{
			name: "2K duration over 15",
			req:  GenerationRequest{Model: "MiniMax-H3", Prompt: "x", Resolution: "2K", Duration: 16},
			want: "时长不能超过 15 秒",
		},
		{
			name: "pure text adaptive",
			req:  GenerationRequest{Model: "MiniMax-H3", Prompt: "x", Duration: 5, AspectRatio: "adaptive"},
			want: "纯文生视频不支持 adaptive",
		},
		{
			name: "frame mixed with video",
			req: GenerationRequest{
				Model:    "MiniMax-H3",
				Prompt:   "x",
				Duration: 5,
				Images:   []MediaReference{{URL: "https://cdn.example/f.png", Role: "first_frame"}},
				Videos:   []MediaReference{{URL: "https://cdn.example/v.mp4"}},
			},
			want: "首尾帧不可与参考视频或参考音频混用",
		},
		{
			name: "bad ratio",
			req:  GenerationRequest{Model: "MiniMax-H3", Prompt: "x", Duration: 5, AspectRatio: "2:1"},
			want: "ratio 仅支持",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := adapter.BuildCreate(context.Background(), RequestContext{Request: tc.req})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestMetasoH3ContextIRProvider(t *testing.T) {
	adapter := officialPackageAdapter(t, "metaso-h3.yingce-plugin", "metaso-h3-context-ir")
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "MiniMax-H3", Prompt: "raw prompt", Duration: 5, AspectRatio: "16:9",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path != "/api/minimax/v2/h3_context_ir" {
		t.Fatalf("create path = %q", spec.Path)
	}
	body := manifestTestBody(t, spec)
	if _, ok := body["resolution"]; ok {
		t.Fatalf("context ir must not send resolution: %#v", body)
	}
	if body["ratio"] != "16:9" {
		t.Fatalf("ratio = %#v", body["ratio"])
	}
	parse, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "ctx-1"}, []byte(`{"task":{"id":"ctx-1","status":"succeeded","task_type":"h3_context_ir","modality":"text","content":{"prompt":"enhanced prompt"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if parse.Status != StatusSucceeded || parse.Result == nil || parse.Result.Text != "enhanced prompt" {
		t.Fatalf("poll = %+v", parse)
	}
}

func TestMetasoH3RegenerationProvider(t *testing.T) {
	adapter := officialPackageAdapter(t, "metaso-h3.yingce-plugin", "metaso-h3-regeneration")
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model:           "MiniMax-H3",
		ProviderOptions: map[string]map[string]any{"metaso-h3-regeneration": {"source_task_id": "task-src"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path != "/api/minimax/v2/video_regeneration" {
		t.Fatalf("create path = %q", spec.Path)
	}
	body := manifestTestBody(t, spec)
	if body["source_task_id"] != "task-src" || body["resolution"] != "2K" {
		t.Fatalf("body = %#v", body)
	}
	if _, ok := body["content"]; ok {
		t.Fatalf("source_task_id mode must omit content: %#v", body)
	}

	contentSpec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model:  "MiniMax-H3",
		Prompt: "same prompt",
		Videos: []MediaReference{{URL: "https://cdn.example/768p.mp4"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	contentBody := manifestTestBody(t, contentSpec)
	if _, ok := contentBody["source_task_id"]; ok {
		t.Fatalf("content mode must omit source_task_id: %#v", contentBody)
	}
	content, _ := contentBody["content"].([]any)
	if len(content) != 2 {
		t.Fatalf("content = %#v", contentBody["content"])
	}
	video, _ := content[1].(map[string]any)
	if video["role"] != "base_video" {
		t.Fatalf("video role = %#v, want base_video", video["role"])
	}
}

func TestMetasoH3ImageProvider(t *testing.T) {
	adapter := officialPackageAdapter(t, "metaso-h3.yingce-plugin", "metaso-h3-image")
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model:  "MiniMax-H3-Image",
		Prompt: "a yellow paper boat",
		Images: []MediaReference{{URL: "https://cdn.example/ref.png"}},
		ProviderOptions: map[string]map[string]any{
			"metaso-h3-image": {
				"size":               "2720x1536",
				"output_format":      "png",
				"output_compression": 90,
				"enhance_prompt":     false,
			},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path != "/api/minimax/v2/image_generation" {
		t.Fatalf("create path = %q", spec.Path)
	}
	body := manifestTestBody(t, spec)
	if body["size"] != "2720x1536" || body["output_format"] != "png" || body["output_compression"] != float64(90) || body["enhance_prompt"] != false {
		t.Fatalf("body = %#v", body)
	}
	images, _ := body["images"].([]any)
	if len(images) != 1 {
		t.Fatalf("images = %#v", body["images"])
	}
	first, _ := images[0].(map[string]any)
	if first["image_url"] != "https://cdn.example/ref.png" {
		t.Fatalf("image = %#v", first)
	}
	parse, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "img-1"}, []byte(`{"task":{"id":"img-1","status":"succeeded","content":{"file_id":"f1","filename":"out.jpeg","url":"https://cdn.example/out.jpeg"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if parse.Status != StatusSucceeded || parse.Result == nil || len(parse.Result.Images) != 1 || parse.Result.Images[0].URL != "https://cdn.example/out.jpeg" {
		t.Fatalf("poll = %+v", parse)
	}
}

func TestMetasoH3UsageFields(t *testing.T) {
	adapter := officialPackageAdapter(t, "metaso-h3.yingce-plugin", "metaso-h3")
	parse, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "v1"}, []byte(`{"task":{"id":"v1","status":"succeeded","content":{"url":"https://cdn.example/out.mp4"},"usage":{"total_seconds":6,"input_seconds":2,"output_seconds":4,"input_image_count":2,"input_audio_seconds":3}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if parse.Result == nil || parse.Result.Usage == nil {
		t.Fatalf("parse = %+v", parse)
	}
	if parse.Result.Usage["total_seconds"] != float64(6) || parse.Result.Usage["input_seconds"] != float64(2) || parse.Result.Usage["output_seconds"] != float64(4) || parse.Result.Usage["input_image_count"] != float64(2) || parse.Result.Usage["input_audio_seconds"] != float64(3) {
		t.Fatalf("usage = %#v", parse.Result.Usage)
	}
}
