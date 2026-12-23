package protocol

import (
	"context"
	"net/http"
	"os"
	"testing"
)

func transcriptionRequest() GenerationRequest {
	return GenerationRequest{
		Capability: CapabilityTranscription,
		Model:      "whisper-large-v3",
		Audios:     []MediaReference{{DataURL: "data:audio/wav;base64,YXVkaW8=", MIMEType: "audio/wav", Name: "audio.wav"}},
		Extra:      map[string]any{"language": "zh", "idempotencyKey": "request-1"},
	}
}

func TestOpenAITranscriptionPackageBuildsMultipartRequest(t *testing.T) {
	manifest, err := os.ReadFile("../../plugin-packages/openai-transcription/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := LoadManifest(manifest)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: transcriptionRequest()})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path != "/v1/audio/transcriptions" || spec.ContentType != "multipart/form-data" {
		t.Fatalf("spec = %#v", spec)
	}
	body := spec.Body.(map[string]any)
	if body["model"] != "whisper-large-v3" || body["response_format"] != "verbose_json" || body["language"] != "zh" {
		t.Fatalf("body = %#v", body)
	}
	if len(spec.Files) != 1 || spec.Files[0].Name != "file" || spec.Files[0].Reference.DataURL != "data:audio/wav;base64,YXVkaW8=" {
		t.Fatalf("files = %#v", spec.Files)
	}
}

func TestWhisperCppTranscriptionPackageOmitsModelAndAuth(t *testing.T) {
	manifest, err := os.ReadFile("../../plugin-packages/whisper-cpp-transcription/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := LoadManifest(manifest)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: transcriptionRequest()})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path != "/inference" || spec.ContentType != "multipart/form-data" {
		t.Fatalf("spec = %#v", spec)
	}
	body := spec.Body.(map[string]any)
	if _, exists := body["model"]; exists {
		t.Fatalf("whisper.cpp body must omit model: %#v", body)
	}
	if body["response_format"] != "verbose_json" || body["language"] != "zh" {
		t.Fatalf("body = %#v", body)
	}
	if spec.Auth.Type != "none" {
		t.Fatalf("auth = %#v", spec.Auth)
	}
}

func TestTranscriptionResponseMapsSegmentsAndLanguage(t *testing.T) {
	manifest := []byte(`{"apiVersion":"yingce.plugin/v2","id":"transcription-fixture","name":"Fixture","version":"1.0.0","author":"test","contributes":{"providers":[{"id":"transcription-fixture","label":"Fixture","capabilities":["transcription"],"scopes":["admin.system-channel"],"auth":{"type":"none","field":"apiKey"},"create":{"method":"POST","path":"/transcribe","contentType":"application/json"},"response":{"transcription":{"segments":{"$ref":"response.segments"},"language":{"$ref":"response.language"}}}}]}}`)
	adapter, err := LoadManifest(manifest)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"language":"zh","segments":[{"start":0.0,"end":2.015,"text":" 大家好 "},{"start":4.12,"end":6.121,"text":"今天天气不错"}]}`)
	result, err := adapter.ParseCreate(context.Background(), body)
	if err != nil {
		t.Fatal(err)
	}
	if result.Result == nil || result.Result.Transcription == nil {
		t.Fatalf("result = %#v", result)
	}
	transcription := result.Result.Transcription
	if transcription.Language != "zh" || len(transcription.Segments) != 2 {
		t.Fatalf("transcription = %#v", transcription)
	}
	if transcription.Segments[0].StartMs != 0 || transcription.Segments[0].EndMs != 2015 || transcription.Segments[0].Text != "大家好" {
		t.Fatalf("segment = %#v", transcription.Segments[0])
	}
}

func volcengineTranscriptionRequest() GenerationRequest {
	return GenerationRequest{
		Capability: CapabilityTranscription,
		Model:      "volc.seedasr.auc",
		Audios:     []MediaReference{{URL: "https://cdn.example.com/audio.wav", MIMEType: "audio/wav", Name: "audio.wav"}},
		Extra:      map[string]any{"language": "zh-CN", "idempotencyKey": "task-1", "audioFormat": "wav"},
	}
}

func loadVolcengineTranscriptionAdapter(t *testing.T) Adapter {
	t.Helper()
	manifest, err := os.ReadFile("../../plugin-packages/volcengine-transcription/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := LoadManifest(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if !adapter.Metadata().RequiresPublicMediaURLs {
		t.Fatal("volcengine transcription must require public media URLs")
	}
	return adapter
}

func TestVolcengineTranscriptionBuildsSubmitRequest(t *testing.T) {
	adapter := loadVolcengineTranscriptionAdapter(t)
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: volcengineTranscriptionRequest()})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Method != http.MethodPost || spec.Path != "/api/v3/auc/bigmodel/submit" {
		t.Fatalf("spec = %#v", spec)
	}
	if spec.Headers["X-Api-Resource-Id"] != "volc.seedasr.auc" || spec.Headers["X-Api-Request-Id"] != "task-1" || spec.Headers["X-Api-Sequence"] != "-1" {
		t.Fatalf("headers = %#v", spec.Headers)
	}
	if spec.Auth.Type != "header" || spec.Auth.Header != "X-Api-Key" {
		t.Fatalf("auth = %#v", spec.Auth)
	}
	body := spec.Body.(map[string]any)
	audio := body["audio"].(map[string]any)
	if audio["url"] != "https://cdn.example.com/audio.wav" || audio["format"] != "wav" {
		t.Fatalf("audio = %#v", audio)
	}
	request := body["request"].(map[string]any)
	if request["model_name"] != "bigmodel" || request["show_utterances"] != true || request["language"] != "zh-CN" {
		t.Fatalf("request = %#v", request)
	}
}

func TestVolcengineTranscriptionSubmitReadsStatusHeader(t *testing.T) {
	adapter := loadVolcengineTranscriptionAdapter(t)
	headers := http.Header{"X-Api-Status-Code": []string{"20000000"}, "X-Api-Message": []string{"OK"}}
	created, err := adapter.(HeaderAwareCreateParser).ParseCreateWithRequestAndHeaders(context.Background(), volcengineTranscriptionRequest(), headers, []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != StatusSucceeded || created.TaskID != "task-1" {
		t.Fatalf("created = %#v", created)
	}
	if created.Result != nil {
		t.Fatalf("submit response must not fabricate a transcription result: %#v", created.Result)
	}
}

func TestVolcengineTranscriptionQueryMapsUtterances(t *testing.T) {
	adapter := loadVolcengineTranscriptionAdapter(t)
	headers := http.Header{"X-Api-Status-Code": []string{"20000000"}, "X-Api-Message": []string{"OK"}}
	body := []byte(`{"audio_info":{"duration":6312},"result":{"text":"你好","utterances":[{"start_time":480,"end_time":5880,"text":" 你好 "},{"start_time":6000,"end_time":7000,"text":"世界"}]}}`)
	state, err := adapter.(HeaderAwarePollParser).ParsePollWithHeaders(context.Background(), PollContext{TaskID: "task-1", Request: volcengineTranscriptionRequest()}, headers, body)
	if err != nil {
		t.Fatal(err)
	}
	if state.Status != StatusSucceeded || state.Result == nil || state.Result.Transcription == nil {
		t.Fatalf("state = %#v", state)
	}
	segments := state.Result.Transcription.Segments
	if len(segments) != 2 || segments[0].StartMs != 480 || segments[0].EndMs != 5880 || segments[0].Text != "你好" {
		t.Fatalf("segments = %#v", segments)
	}
	if state.Result.Transcription.Language != "zh-CN" {
		t.Fatalf("language = %q", state.Result.Transcription.Language)
	}
}

func TestVolcengineTranscriptionQueryPendingAndFailedHeaders(t *testing.T) {
	adapter := loadVolcengineTranscriptionAdapter(t)
	poll := func(code, message string) PollResult {
		t.Helper()
		headers := http.Header{"X-Api-Status-Code": []string{code}, "X-Api-Message": []string{message}}
		state, err := adapter.(HeaderAwarePollParser).ParsePollWithHeaders(context.Background(), PollContext{TaskID: "task-1", Request: volcengineTranscriptionRequest()}, headers, []byte(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	if state := poll("20000002", "queued"); state.Status != StatusProcessing {
		t.Fatalf("queued state = %#v", state)
	}
	if state := poll("45000001", "invalid audio"); state.Status != StatusFailed || state.Message != "invalid audio" {
		t.Fatalf("failed state = %#v", state)
	}
}

func loadMiniMaxTranscriptionAdapter(t *testing.T) Adapter {
	t.Helper()
	manifest, err := os.ReadFile("../../plugin-packages/minimax-transcription/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := LoadManifest(manifest)
	if err != nil {
		t.Fatal(err)
	}
	return adapter
}

func TestMiniMaxTranscriptionBuildsMultipartRequest(t *testing.T) {
	adapter := loadMiniMaxTranscriptionAdapter(t)
	request := transcriptionRequest()
	request.Model = "asr-1.0"
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path != "/v1/speech_to_text" || spec.ContentType != "multipart/form-data" {
		t.Fatalf("spec = %#v", spec)
	}
	body := spec.Body.(map[string]any)
	if body["model"] != "asr-1.0" || body["response_format"] != "verbose_json" || body["timestamp_level"] != "sentence" {
		t.Fatalf("body = %#v", body)
	}
	if spec.Headers["language"] != "zh" {
		t.Fatalf("headers = %#v", spec.Headers)
	}
	if len(spec.Files) != 1 || spec.Files[0].Name != "file" || spec.Files[0].Reference.DataURL == "" {
		t.Fatalf("files = %#v", spec.Files)
	}
	if spec.Auth.Type != "bearer" {
		t.Fatalf("auth = %#v", spec.Auth)
	}
}

func TestMiniMaxTranscriptionMapsVerboseJSONSegments(t *testing.T) {
	adapter := loadMiniMaxTranscriptionAdapter(t)
	body := []byte(`{"text":"你好世界","duration":26.325,"n_speakers":2,"segments":[{"id":0,"start":0.48,"end":5.88,"speaker":"S1","text":" 你好 "},{"id":1,"start":6.0,"end":7.2,"speaker":"S2","text":"世界"}],"trace_id":"trace-1"}`)
	request := transcriptionRequest()
	request.Model = "asr-1.0"
	created, err := adapter.(RequestAwareCreateParser).ParseCreateWithRequest(context.Background(), request, body)
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != StatusSucceeded || created.Result == nil || created.Result.Transcription == nil {
		t.Fatalf("created = %#v", created)
	}
	segments := created.Result.Transcription.Segments
	if len(segments) != 2 || segments[0].StartMs != 480 || segments[0].EndMs != 5880 || segments[0].Text != "你好" {
		t.Fatalf("segments = %#v", segments)
	}
	if created.Result.Transcription.Language != "zh" {
		t.Fatalf("language = %q", created.Result.Transcription.Language)
	}
}

func TestMiniMaxTranscriptionBaseRespFailure(t *testing.T) {
	adapter := loadMiniMaxTranscriptionAdapter(t)
	body := []byte(`{"base_resp":{"status_code":1004,"status_msg":"invalid api key"}}`)
	created, err := adapter.ParseCreate(context.Background(), body)
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != StatusFailed || created.Message != "invalid api key" {
		t.Fatalf("created = %#v", created)
	}
}

func loadMaasQwenAsrAdapter(t *testing.T) Adapter {
	t.Helper()
	manifest, err := os.ReadFile("../../plugin-packages/dashscope-qwen-asr/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := LoadManifest(manifest)
	if err != nil {
		t.Fatal(err)
	}
	return adapter
}

func TestDashscopeQwenAsrBuildsSyncRequest(t *testing.T) {
	adapter := loadMaasQwenAsrAdapter(t)
	if adapter.Metadata().RequiresPublicMediaURLs {
		t.Fatal("dashscope-qwen-asr accepts Base64 Data URIs and must not require public URLs")
	}
	request := transcriptionRequest()
	request.Model = "qwen-audio-3.1-asr-flash"
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Method != http.MethodPost || spec.Path != "/api/v1/services/aigc/multimodal-generation/generation" {
		t.Fatalf("spec = %#v", spec)
	}
	if spec.ContentType != "application/json" || spec.Headers["X-DashScope-SSE"] != "disable" {
		t.Fatalf("contentType/headers = %q %#v", spec.ContentType, spec.Headers)
	}
	if spec.Auth.Type != "bearer" || spec.Auth.Field != "apiKey" {
		t.Fatalf("auth = %#v", spec.Auth)
	}
	body := spec.Body.(map[string]any)
	if body["model"] != "qwen-audio-3.1-asr-flash" {
		t.Fatalf("model = %#v", body["model"])
	}
	messages := body["input"].(map[string]any)["messages"].([]any)
	content := messages[0].(map[string]any)["content"].([]any)
	inputAudio := content[0].(map[string]any)["input_audio"].(map[string]any)
	if inputAudio["data"] != "data:audio/wav;base64,YXVkaW8=" {
		t.Fatalf("input_audio.data = %#v", inputAudio["data"])
	}
	parameters := body["parameters"].(map[string]any)
	if parameters["format"] != "wav" || parameters["sample_rate"] != "16000" {
		t.Fatalf("parameters = %#v", parameters)
	}
	if parameters["speaker_diarization_enabled"] != true {
		t.Fatalf("speaker_diarization_enabled = %#v", parameters["speaker_diarization_enabled"])
	}
	hints, ok := parameters["language_hints"].([]any)
	if !ok || len(hints) != 1 || hints[0] != "zh" {
		t.Fatalf("language_hints = %#v", parameters["language_hints"])
	}
}

func TestDashscopeQwenAsrDefaultsModelAndHonorsOverrides(t *testing.T) {
	adapter := loadMaasQwenAsrAdapter(t)
	request := transcriptionRequest()
	request.Model = ""
	request.Audios = []MediaReference{{DataURL: "data:audio/mpeg;base64,SUQz", MIMEType: "audio/mpeg", Name: "clip.mp3"}}
	request.Extra = nil
	request.ProviderOptions = map[string]map[string]any{
		"dashscope-qwen-asr": {
			"sample_rate":                 8000,
			"speaker_diarization_enabled": false,
			"keep_dialect":                true,
			"vocabulary_id":               "vocab-1",
			"vocabulary":                  map[string]any{"悬枢": 5},
			"format":                      "MP3",
		},
	}
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request})
	if err != nil {
		t.Fatal(err)
	}
	body := spec.Body.(map[string]any)
	if body["model"] != "qwen-audio-3.1-asr-flash" {
		t.Fatalf("default model = %#v", body["model"])
	}
	parameters := body["parameters"].(map[string]any)
	if parameters["format"] != "mp3" || parameters["sample_rate"] != "8000" {
		t.Fatalf("parameters = %#v", parameters)
	}
	if parameters["speaker_diarization_enabled"] != false {
		t.Fatalf("speaker_diarization_enabled = %#v", parameters["speaker_diarization_enabled"])
	}
	if parameters["keep_dialect"] != true || parameters["vocabulary_id"] != "vocab-1" {
		t.Fatalf("optional parameters = %#v", parameters)
	}
	if _, exists := parameters["language_hints"]; exists {
		t.Fatalf("language_hints must be omitted without a language: %#v", parameters)
	}
}

func TestDashscopeQwenAsrInfersFormatFromFileNameAndMime(t *testing.T) {
	adapter := loadMaasQwenAsrAdapter(t)
	cases := []struct {
		name  string
		audio MediaReference
		extra map[string]any
		want  string
	}{
		{"extension", MediaReference{DataURL: "data:application/octet-stream;base64,AAAA", Name: "voice.m4a"}, nil, "m4a"},
		{"mime", MediaReference{DataURL: "data:audio/mpeg;base64,AAAA", MIMEType: "audio/mpeg", Name: "audio"}, nil, "mp3"},
		{"extra", MediaReference{DataURL: "data:audio/wav;base64,AAAA", Name: "voice.wav"}, map[string]any{"audioFormat": "FLAC"}, "flac"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := transcriptionRequest()
			request.Audios = []MediaReference{tc.audio}
			request.Extra = tc.extra
			spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request})
			if err != nil {
				t.Fatal(err)
			}
			parameters := spec.Body.(map[string]any)["parameters"].(map[string]any)
			if parameters["format"] != tc.want {
				t.Fatalf("format = %#v, want %q", parameters["format"], tc.want)
			}
		})
	}
}

func TestDashscopeQwenAsrParsesRealResponse(t *testing.T) {
	adapter := loadMaasQwenAsrAdapter(t)
	body := []byte(`{"output":{"text":"今天天气很好，我们一起去公园散步吧。下午可以去图书馆看书，晚上回家做一顿丰盛的晚餐。","sentence":{"sentence_id":1,"begin_time":400,"end_time":10400,"text":"今天天气很好，我们一起去公园散步吧。下午可以去图书馆看书，晚上回家做一顿丰盛的晚餐。","sentence_end":true,"words":[]},"sentences":[{"sentence_id":1,"begin_time":400,"end_time":3600,"text":"今天天气很好，我们一起去公园散步吧。","channel_id":0,"speaker_id":0,"sentence_end":true,"words":[]},{"sentence_id":2,"begin_time":4800,"end_time":6800,"text":"下午可以去图书馆看书，","channel_id":0,"speaker_id":0,"sentence_end":true,"words":[]},{"sentence_id":3,"begin_time":8160,"end_time":10400,"text":"晚上回家做一顿丰盛的晚餐。","channel_id":0,"speaker_id":0,"sentence_end":true,"words":[]}],"request_id":"req-1"},"usage":{"duration":10,"input_tokens":132,"output_tokens":72,"total_tokens":204}}`)
	request := transcriptionRequest()
	request.Model = "qwen-audio-3.1-asr-flash"
	created, err := adapter.(RequestAwareCreateParser).ParseCreateWithRequest(context.Background(), request, body)
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != StatusSucceeded || created.Result == nil || created.Result.Transcription == nil {
		t.Fatalf("created = %#v", created)
	}
	if created.Result.Text != "今天天气很好，我们一起去公园散步吧。下午可以去图书馆看书，晚上回家做一顿丰盛的晚餐。" {
		t.Fatalf("text = %q", created.Result.Text)
	}
	segments := created.Result.Transcription.Segments
	if len(segments) != 3 || created.Result.Transcription.Language != "zh" {
		t.Fatalf("transcription = %#v", created.Result.Transcription)
	}
	if segments[0].StartMs != 400 || segments[0].EndMs != 3600 || segments[0].Text != "今天天气很好，我们一起去公园散步吧。" {
		t.Fatalf("segment 0 = %#v", segments[0])
	}
	if segments[1].StartMs != 4800 || segments[1].EndMs != 6800 || segments[2].StartMs != 8160 || segments[2].EndMs != 10400 {
		t.Fatalf("segments = %#v", segments)
	}
}

func TestDashscopeQwenAsrErrorPaths(t *testing.T) {
	adapter := loadMaasQwenAsrAdapter(t)
	for _, body := range []string{
		`{"error":{"code":"model_not_available","message":"model not available"}}`,
		`{"request_id":"r1","code":"UNSUPPORTED_FORMAT","message":"format is empty"}`,
	} {
		created, err := adapter.ParseCreate(context.Background(), []byte(body))
		if err != nil {
			t.Fatal(err)
		}
		if created.Status != StatusFailed || created.Message == "" {
			t.Fatalf("body %s produced %#v", body, created)
		}
	}
}

func TestYingceStyleResponseSegmentsMapToTranscription(t *testing.T) {
	manifest := []byte(`{"apiVersion":"yingce.plugin/v2","id":"yingce-segments-fixture","name":"Fixture","version":"1.0.0","author":"test","contributes":{"providers":[{"id":"yingce-segments-fixture","label":"Fixture","capabilities":["transcription"],"scopes":["admin.system-channel"],"auth":{"type":"bearer","field":"apiKey"},"create":{"method":"POST","path":"/transcribe","contentType":"application/json"},"response":{"textPaths":["output.text","text"],"segments":{"paths":["output.sentences","sentences"],"startPaths":["begin_time","startMs"],"endPaths":["end_time","endMs"],"textPaths":["text","content"],"unit":"milliseconds"},"errorPaths":["error.code","code"],"messagePaths":["error.message","message"]}}]}}`)
	adapter, err := LoadManifest(manifest)
	if err != nil {
		t.Fatal(err)
	}
	// 顶层 sentences 与 output.sentences 同值（maas 网关会平铺），只能取一个来源。
	body := []byte(`{"text":"你好。再见。","sentences":[{"begin_time":100,"end_time":900,"text":"你好。"},{"begin_time":1000,"end_time":1800,"text":"再见。"}],"output":{"text":"你好。再见。","sentences":[{"begin_time":100,"end_time":900,"text":"你好。"},{"begin_time":1000,"end_time":1800,"text":"再见。"}]}}`)
	created, err := adapter.ParseCreate(context.Background(), body)
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != StatusSucceeded || created.Result == nil || created.Result.Transcription == nil {
		t.Fatalf("created = %#v", created)
	}
	if created.Result.Text != "你好。再见。" {
		t.Fatalf("text = %q", created.Result.Text)
	}
	segments := created.Result.Transcription.Segments
	if len(segments) != 2 || segments[0].StartMs != 100 || segments[0].EndMs != 900 || segments[0].Text != "你好。" {
		t.Fatalf("segments = %#v", segments)
	}
}

func TestYingceStyleResponseSegmentsConvertSecondsUnit(t *testing.T) {
	manifest := []byte(`{"apiVersion":"yingce.plugin/v2","id":"yingce-seconds-fixture","name":"Fixture","version":"1.0.0","author":"test","contributes":{"providers":[{"id":"yingce-seconds-fixture","label":"Fixture","capabilities":["transcription"],"scopes":["admin.system-channel"],"auth":{"type":"none","field":"apiKey"},"create":{"method":"POST","path":"/transcribe","contentType":"application/json"},"response":{"segments":{"paths":["data.segments"],"startPaths":["start"],"endPaths":["end"],"textPaths":["content"],"unit":"seconds"}}}]}}`)
	adapter, err := LoadManifest(manifest)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"data":{"segments":[{"start":0.48,"end":5.88,"content":" 你好 "},{"start":6,"end":7.2,"content":"世界"}]}}`)
	created, err := adapter.ParseCreate(context.Background(), body)
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != StatusSucceeded || created.Result == nil || created.Result.Transcription == nil {
		t.Fatalf("created = %#v", created)
	}
	segments := created.Result.Transcription.Segments
	if len(segments) != 2 || segments[0].StartMs != 480 || segments[0].EndMs != 5880 || segments[0].Text != "你好" {
		t.Fatalf("segments = %#v", segments)
	}
}

func TestTranscriptionPackageRequiresAudio(t *testing.T) {
	manifest, err := os.ReadFile("../../plugin-packages/openai-transcription/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := LoadManifest(manifest)
	if err != nil {
		t.Fatal(err)
	}
	_, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Capability: CapabilityTranscription, Model: "whisper-large-v3"}})
	if err == nil || err.Error() == "" {
		t.Fatal("expected audio validation error")
	}
}
