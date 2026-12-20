package gen

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// Seed Audio 1.5 generate requests subtitles.srt by default and stores the
// returned SRT as an asset next to the audio.
func TestSeedAudioGenerateSubtitles(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srtText := "1\n00:00:00,000 --> 00:00:01,200\n你好，世界\n\n"
	var mu sync.Mutex
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/contents/generations":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			bodies = append(bodies, body)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"content":{"audios":[{"url":"http://` + r.Host + `/files/out.mp3"}],"subtitles":[{"format":"srt","url":"http://` + r.Host + `/files/subs.srt"}]},"usage":{"duration_ms":1200}}`))
		case r.URL.Path == "/files/out.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = io.WriteString(w, "ID3seed-audio")
		case r.URL.Path == "/files/subs.srt":
			w.Header().Set("Content-Type", "text/plain") // declared MIME must win
			_, _ = io.WriteString(w, srtText)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"snd": {Protocol: "volcengine-ark-audio", APIKey: "k", BaseURL: srv.URL, Models: []string{"doubao-seed-audio-1-5-261128"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), cfg, Request{
		Capability: protocol.CapabilityAudio,
		ProviderID: "snd",
		Model:      "doubao-seed-audio-1-5-261128",
		Prompt:     "旁白平静地说：你好，世界。",
		Timeout:    20 * time.Second,
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	mu.Lock()
	body := bodies[0]
	mu.Unlock()
	include, _ := body["include"].([]any)
	if len(include) != 1 || include[0] != "subtitles.srt" {
		t.Fatalf("include = %v, want [subtitles.srt]", body["include"])
	}
	if len(res.Assets) != 2 || res.Assets[0].MediaType != "audio" || res.Assets[1].Mime != assets.MimeSRT || res.Assets[1].MediaType != "text" {
		t.Fatalf("assets = %+v", res.Assets)
	}
	data, err := assets.NewStore(config.Home()).Read(res.Assets[1].ID)
	if err != nil || string(data) != srtText {
		t.Fatalf("srt asset = %q, %v", data, err)
	}

	// include=[] turns the subtitle request off (no subtitles in the response → audio asset only).
	off := Request{
		Capability:      protocol.CapabilityAudio,
		ProviderID:      "snd",
		Model:           "doubao-seed-audio-1-5-261128",
		Prompt:          "纯音乐，无人声。",
		ProviderOptions: map[string]map[string]any{"volcengine-ark-audio": {"include": []any{}}},
		DryRun:          true,
		Timeout:         10 * time.Second,
	}
	plan, err := Run(context.Background(), cfg, off)
	if err != nil {
		t.Fatalf("dry-run off: %v", err)
	}
	pb, _ := plan.Plan.Body.(map[string]any)
	if inc, ok := pb["include"].([]any); !ok || len(inc) != 0 {
		t.Fatalf("dry-run include = %v, want []", pb["include"])
	}
}

func b64(data string) string { return base64.StdEncoding.EncodeToString([]byte(data)) }

// Doubao TTS 3.0: enable_subtitle defaults to true; alignment events become a
// sentence SRT asset next to the audio.
func TestDoubaoTTS3Subtitles(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	audioData := b64("ID3tts3-audio")
	var mu sync.Mutex
	var body map[string]any
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Unlock()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		lines := []string{
			`{"event":"ready","session_id":"s"}`,
			`{"event":"audio","audio":"` + audioData + `"}`,
			`{"event":"alignment","text":"你好，欢迎使用语音合成。","words":[{"word":"你","startTime":0.195,"endTime":0.335},{"word":"好，","startTime":0.335,"endTime":0.725}]}`,
			`{"event":"alignment","text":"第二句。","words":[{"word":"第","startTime":1.0,"endTime":1.2},{"word":"二","startTime":1.2,"endTime":1.5},{"word":"句。","startTime":1.5,"endTime":1.9}]}`,
			`{"event":"final","is_final":true,"reason":"TTS_STREAM_FINAL_REASON_CLOSED"}`,
		}
		_, _ = io.WriteString(w, strings.Join(lines, "\n")+"\n")
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"tts3": {Protocol: "doubao-voice-tts-3-0", APIKey: "k", BaseURL: srv.URL, Models: []string{"doubao-seed-tts-3.0"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), cfg, Request{
		Capability: protocol.CapabilityAudio,
		ProviderID: "tts3",
		Model:      "doubao-seed-tts-3.0",
		Prompt:     "你好，欢迎使用语音合成。第二句。",
		Extra:      map[string]any{"audioVoice": "multi_female_tuanzi_v3_uranus_bigtts"},
		Timeout:    20 * time.Second,
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	mu.Lock()
	captured, gotPath := body, path
	mu.Unlock()
	if gotPath != "/api/v3/text-to-speech/multi_female_tuanzi_v3_uranus_bigtts/streaming" {
		t.Fatalf("path = %q", gotPath)
	}
	if captured["enable_subtitle"] != true {
		t.Fatalf("enable_subtitle = %v, want true by default", captured["enable_subtitle"])
	}
	if len(res.Assets) != 2 || res.Assets[0].Mime != "audio/mpeg" || res.Assets[1].Mime != assets.MimeSRT {
		t.Fatalf("assets = %+v", res.Assets)
	}
	store := assets.NewStore(config.Home())
	if data, err := store.Read(res.Assets[0].ID); err != nil || string(data) != "ID3tts3-audio" {
		t.Fatalf("audio = %q, %v", data, err)
	}
	wantSRT := "1\n00:00:00,195 --> 00:00:00,725\n你好，欢迎使用语音合成。\n\n2\n00:00:01,000 --> 00:00:01,900\n第二句。\n\n"
	if data, err := store.Read(res.Assets[1].ID); err != nil || string(data) != wantSRT {
		t.Fatalf("srt = %q, %v\nwant %q", data, err, wantSRT)
	}

	// opt out with extra audioSubtitle=false
	plan, err := Run(context.Background(), cfg, Request{
		Capability: protocol.CapabilityAudio,
		ProviderID: "tts3",
		Model:      "doubao-seed-tts-3.0",
		Prompt:     "hi",
		Extra:      map[string]any{"audioVoice": "multi_female_tuanzi_v3_uranus_bigtts", "audioSubtitle": false},
		DryRun:     true,
		Timeout:    10 * time.Second,
	})
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	pb, _ := plan.Plan.Body.(map[string]any)
	if pb["enable_subtitle"] != false {
		t.Fatalf("enable_subtitle opt-out = %v, want false", pb["enable_subtitle"])
	}
}

// Doubao TTS 2.0 unidirectional: enable_subtitle defaults to true; JSON frames
// carrying a `sentence` object (word times) become an SRT asset.
func TestDoubaoTTS2Subtitles(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	chunk1 := b64("ID3tts2-a")
	chunk2 := b64("ID3tts2-b")
	var mu sync.Mutex
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		frames := []string{
			`{"code":0,"message":"OK","data":"` + chunk1 + `","sentence":{"phonemes":[],"text":"你好，语音测试","words":[{"word":"你","startTime":0.195,"endTime":0.335},{"word":"好，","startTime":0.335,"endTime":0.725},{"word":"语音测试","startTime":0.985,"endTime":1.695}]}}`,
			`{"code":0,"message":"OK","data":"` + chunk2 + `","sentence":{"phonemes":[],"text":"第二句","words":[{"word":"第","startTime":1.9,"endTime":2.1},{"word":"二句","startTime":2.1,"endTime":2.4}]}}`,
			`{"code":0,"message":"OK","data":null,"usage":{"text_words":10}}`,
		}
		_, _ = io.WriteString(w, strings.Join(frames, "\n"))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"tts2": {Protocol: "doubao-voice-tts-2-0", APIKey: "k", BaseURL: srv.URL, Models: []string{"seed-tts-2.0"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), cfg, Request{
		Capability: protocol.CapabilityAudio,
		ProviderID: "tts2",
		Model:      "seed-tts-2.0",
		Prompt:     "你好，语音测试。第二句。",
		Extra:      map[string]any{"audioVoice": "zh_female_vv_uranus_bigtts"},
		Timeout:    20 * time.Second,
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	mu.Lock()
	captured := body
	mu.Unlock()
	reqParams, _ := captured["req_params"].(map[string]any)
	audioParams, _ := reqParams["audio_params"].(map[string]any)
	if audioParams["enable_subtitle"] != true || reqParams["speaker"] != "zh_female_vv_uranus_bigtts" {
		t.Fatalf("req_params = %v", reqParams)
	}
	if len(res.Assets) != 2 || res.Assets[0].Mime != "audio/mpeg" || res.Assets[1].Mime != assets.MimeSRT {
		t.Fatalf("assets = %+v", res.Assets)
	}
	store := assets.NewStore(config.Home())
	if data, err := store.Read(res.Assets[0].ID); err != nil || string(data) != "ID3tts2-aID3tts2-b" {
		t.Fatalf("audio = %q, %v", data, err)
	}
	wantSRT := "1\n00:00:00,195 --> 00:00:01,695\n你好，语音测试\n\n2\n00:00:01,900 --> 00:00:02,400\n第二句\n\n"
	if data, err := store.Read(res.Assets[1].ID); err != nil || string(data) != wantSRT {
		t.Fatalf("srt = %q, %v\nwant %q", data, err, wantSRT)
	}
}
