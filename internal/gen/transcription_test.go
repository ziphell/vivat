package gen

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestTranscriptionStoresSRTAsset(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var formModel, filename string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" {
			http.NotFound(w, r)
			return
		}
		if err := r.ParseMultipartForm(8 << 20); err == nil {
			formModel = r.FormValue("model")
			if f, h, err := r.FormFile("file"); err == nil {
				filename = h.Filename
				_, _ = io.Copy(io.Discard, f)
				_ = f.Close()
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"task":"transcribe","language":"zh","text":"大家好欢迎","segments":[{"id":0,"start":0.0,"end":2.015,"text":"大家好"},{"id":1,"start":2.5,"end":4.25,"text":"欢迎"}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"asr": {Protocol: "openai-transcription", APIKey: "k", BaseURL: srv.URL, Models: []string{"whisper-1"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), cfg, Request{
		Capability: protocol.CapabilityTranscription,
		ProviderID: "asr",
		Model:      "whisper-1",
		Audios: []protocol.MediaReference{{
			Kind: "audio", MIMEType: "audio/wav", Name: "hello.wav",
			DataURL: EncodeDataURL("audio/wav", []byte("RIFF....WAVEfmt ")),
		}},
		Timeout: 20 * time.Second,
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded {
		t.Fatalf("status = %s", res.Status)
	}
	if formModel != "whisper-1" || filename == "" {
		t.Fatalf("multipart: model=%q file=%q", formModel, filename)
	}
	if res.Transcription == nil || res.Transcription.Language != "zh" || len(res.Transcription.Segments) != 2 {
		t.Fatalf("transcription = %+v", res.Transcription)
	}
	if seg := res.Transcription.Segments[0]; seg.StartMs != 0 || seg.EndMs != 2015 || seg.Text != "大家好" {
		t.Fatalf("segment 0 = %+v", seg)
	}
	if seg := res.Transcription.Segments[1]; seg.StartMs != 2500 || seg.EndMs != 4250 || seg.Text != "欢迎" {
		t.Fatalf("segment 1 = %+v", seg)
	}
	if res.Text != "大家好\n欢迎" {
		t.Fatalf("text = %q", res.Text)
	}
	if len(res.Assets) != 2 {
		t.Fatalf("assets = %+v", res.Assets)
	}
	// default transcript_format=both: plain text asset first, then the SRT asset
	textAsset, srtAsset := res.Assets[0], res.Assets[1]
	if textAsset.Mime != "text/plain; charset=utf-8" || textAsset.MediaType != "text" {
		t.Fatalf("text asset = %+v", textAsset)
	}
	if plain, err := assets.NewStore(config.Home()).Read(textAsset.ID); err != nil || string(plain) != "大家好\n欢迎" {
		t.Fatalf("text asset content = %q, %v", plain, err)
	}
	if srtAsset.Mime != assets.MimeSRT || srtAsset.MediaType != "text" {
		t.Fatalf("srt asset = %+v", srtAsset)
	}
	data, err := assets.NewStore(config.Home()).Read(srtAsset.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := "1\n00:00:00,000 --> 00:00:02,015\n大家好\n\n2\n00:00:02,500 --> 00:00:04,250\n欢迎\n\n"
	if string(data) != want {
		t.Fatalf("srt asset =\n%q\nwant\n%q", data, want)
	}
	if res.Job == nil || len(res.Job.Assets) != 2 || res.Job.Assets[0] != textAsset.ID || res.Job.Assets[1] != srtAsset.ID {
		t.Fatalf("job = %+v", res.Job)
	}
	// The SRT asset is readable directly as an asset (kind text, .srt extension).
	store := assets.NewStore(config.Home())
	if path, err := store.BlobPath(srtAsset.ID); err != nil || path == "" || !strings.Contains(path, "assets") {
		t.Fatalf("blob path = %q, %v", path, err)
	}
	if ext := assets.ExtForMime(assets.MimeSRT); ext != ".srt" {
		t.Fatalf("ExtForMime(srt) = %q", ext)
	}
}

func TestDashscopeQwenAsrStoresTextAndSrtAssets(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var seenPath, seenSSE, seenAuth string
	var seenBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath = r.URL.Path
		seenSSE = r.Header.Get("X-DashScope-SSE")
		seenAuth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &seenBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"output":{"text":"今天天气很好，我们一起去公园散步吧。下午可以去图书馆看书，晚上回家做一顿丰盛的晚餐。","sentences":[{"sentence_id":1,"begin_time":400,"end_time":3600,"text":"今天天气很好，我们一起去公园散步吧。","speaker_id":0,"sentence_end":true},{"sentence_id":2,"begin_time":4800,"end_time":6800,"text":"下午可以去图书馆看书，","speaker_id":0,"sentence_end":true},{"sentence_id":3,"begin_time":8160,"end_time":10400,"text":"晚上回家做一顿丰盛的晚餐。","speaker_id":0,"sentence_end":true}]},"usage":{"duration":10,"input_tokens":132,"output_tokens":72,"total_tokens":204}}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"asr": {Protocol: "dashscope-qwen-asr", APIKey: "k", BaseURL: srv.URL, Models: []string{"qwen-audio-3.1-asr-flash"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	dataURL := EncodeDataURL("audio/wav", []byte("RIFF....WAVEfmt "))
	runRequest := Request{
		Capability: protocol.CapabilityTranscription,
		ProviderID: "asr",
		Model:      "qwen-audio-3.1-asr-flash",
		Audios: []protocol.MediaReference{{
			Kind: "audio", MIMEType: "audio/wav", Name: "sample.wav", DataURL: dataURL,
		}},
		Timeout: 20 * time.Second,
	}
	res, err := Run(context.Background(), cfg, runRequest)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if seenPath != "/api/v1/services/aigc/multimodal-generation/generation" || seenSSE != "disable" || seenAuth != "Bearer k" {
		t.Fatalf("request = %q sse=%q auth=%q", seenPath, seenSSE, seenAuth)
	}
	if seenBody["model"] != "qwen-audio-3.1-asr-flash" {
		t.Fatalf("body model = %#v", seenBody["model"])
	}
	parameters := seenBody["parameters"].(map[string]any)
	if parameters["format"] != "wav" || parameters["sample_rate"] != "16000" || parameters["speaker_diarization_enabled"] != true {
		t.Fatalf("parameters = %#v", parameters)
	}
	content := seenBody["input"].(map[string]any)["messages"].([]any)[0].(map[string]any)["content"].([]any)
	if content[0].(map[string]any)["input_audio"].(map[string]any)["data"] != dataURL {
		t.Fatalf("input_audio = %#v", content[0])
	}
	if res.Status != protocol.StatusSucceeded {
		t.Fatalf("status = %s", res.Status)
	}
	if res.Transcription == nil || len(res.Transcription.Segments) != 3 {
		t.Fatalf("transcription = %+v", res.Transcription)
	}
	if seg := res.Transcription.Segments[0]; seg.StartMs != 400 || seg.EndMs != 3600 || seg.Text != "今天天气很好，我们一起去公园散步吧。" {
		t.Fatalf("segment 0 = %+v", seg)
	}
	if res.Text != "今天天气很好，我们一起去公园散步吧。下午可以去图书馆看书，晚上回家做一顿丰盛的晚餐。" {
		t.Fatalf("text = %q", res.Text)
	}
	if len(res.Assets) != 2 {
		t.Fatalf("assets = %+v", res.Assets)
	}
	textAsset, srtAsset := res.Assets[0], res.Assets[1]
	if textAsset.Mime != "text/plain; charset=utf-8" || srtAsset.Mime != assets.MimeSRT {
		t.Fatalf("assets = %+v", res.Assets)
	}
	store := assets.NewStore(config.Home())
	if plain, err := store.Read(textAsset.ID); err != nil || !strings.Contains(string(plain), "下午可以去图书馆看书，") {
		t.Fatalf("text asset = %q, %v", plain, err)
	}
	srt, err := store.Read(srtAsset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(srt), "00:00:00,400 --> 00:00:03,600") || !strings.Contains(string(srt), "晚上回家做一顿丰盛的晚餐。") {
		t.Fatalf("srt = %q", srt)
	}

	// --format srt stores only the subtitle asset, not a stray text asset from textPaths.
	srtRequest := runRequest
	srtRequest.TranscriptFormat = "srt"
	srtOnly, err := Run(context.Background(), cfg, srtRequest)
	if err != nil {
		t.Fatalf("run srt: %v", err)
	}
	if len(srtOnly.Assets) != 1 || srtOnly.Assets[0].Mime != assets.MimeSRT {
		t.Fatalf("srt-only assets = %+v", srtOnly.Assets)
	}
}

func TestTranscriptionMultipartLabelsMp3(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var filename, contentType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(8 << 20); err == nil {
			if f, h, err := r.FormFile("file"); err == nil {
				filename = h.Filename
				contentType = h.Header.Get("Content-Type")
				_, _ = io.Copy(io.Discard, f)
				_ = f.Close()
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"language":"en","text":"hi","segments":[{"start":0,"end":1,"text":"hi"}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"asr": {Protocol: "openai-transcription", APIKey: "k", BaseURL: srv.URL, Models: []string{"whisper-1"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	refs, err := ResolveMediaRefs([]string{"https://example.test/clip.mp3"}, "audio")
	if err != nil {
		t.Fatal(err)
	}
	if refs[0].MIMEType != "audio/mpeg" || refs[0].Name != "clip.mp3" {
		t.Fatalf("url ref inference = %+v", refs[0])
	}
	if _, err := Run(context.Background(), cfg, Request{
		Capability: protocol.CapabilityTranscription,
		ProviderID: "asr",
		Model:      "whisper-1",
		Audios: []protocol.MediaReference{{
			Kind: "audio", MIMEType: "audio/mpeg", Name: "clip.mp3",
			DataURL: EncodeDataURL("audio/mpeg", []byte("ID3fake-mp3")),
		}},
		Timeout: 20 * time.Second,
	}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if filename != "clip.mp3" || contentType != "audio/mpeg" {
		t.Fatalf("multipart file = %q (%q), want clip.mp3 (audio/mpeg)", filename, contentType)
	}
}
