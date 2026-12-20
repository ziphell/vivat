package gen

import (
	"context"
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

// Seed Audio 1.5 (doubao-seed-audio-1-5-261128) generate: prompt + optional
// voice (speaker://), reference audios (data URLs) and one reference image →
// POST /api/v3/contents/generations; the returned audio URL is downloaded into
// the asset library.
func TestSeedAudioGenerate(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	mp3 := []byte("ID3seed-audio-out-bytes")
	refAudio := []byte("ID3ref-audio-bytes")
	var mu sync.Mutex
	var calls int
	var auth string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/contents/generations":
			mu.Lock()
			calls++
			auth = r.Header.Get("Authorization")
			mu.Unlock()
			_ = json.NewDecoder(r.Body).Decode(&body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"content":{"audios":[{"url":"http://` + r.Host + `/files/out.mp3"}]},"usage":{"duration_ms":12000}}`))
		case r.URL.Path == "/files/out.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write(mp3)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"snd": {Protocol: "volcengine-ark-audio", APIKey: "ark-key", BaseURL: srv.URL, Models: []string{"doubao-seed-audio-1-5-261128"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	req := Request{
		Capability: protocol.CapabilityAudio,
		ProviderID: "snd",
		Model:      "doubao-seed-audio-1-5-261128",
		Prompt:     "有声书场景。旁白（@音频1）说：\"故事开始了。\"",
		Audios: []protocol.MediaReference{{
			Kind: "audio", MIMEType: "audio/mpeg", Name: "ref.mp3",
			DataURL: EncodeDataURL("audio/mpeg", refAudio),
		}},
		ProviderOptions: map[string]map[string]any{
			"volcengine-ark-audio": {"voice": "zh_female_vv_uranus_bigtts", "output_format": "wav", "speech_rate": 10},
		},
		Timeout: 20 * time.Second,
	}

	// Reference image cannot be mixed with reference audio / voice.
	bad := req
	bad.Images = []protocol.MediaReference{{Kind: "image", MIMEType: "image/png", Name: "ref.png", DataURL: EncodeDataURL("image/png", pngBytes)}}
	if _, err := Run(context.Background(), cfg, bad); err == nil || !strings.Contains(err.Error(), "参考图片不能与参考视频、参考音频") {
		t.Fatalf("mixed image+audio err = %v", err)
	}
	if calls != 0 {
		t.Fatalf("validation failure still called the API (%d calls)", calls)
	}

	res, err := Run(context.Background(), cfg, req)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded || len(res.Assets) != 1 || res.Assets[0].MediaType != "audio" {
		t.Fatalf("result = %+v", res)
	}
	store := assets.NewStore(config.Home())
	if data, err := store.Read(res.Assets[0].ID); err != nil || string(data) != string(mp3) {
		t.Fatalf("stored audio mismatch: %v", err)
	}
	mu.Lock()
	c, a := calls, auth
	mu.Unlock()
	if c != 1 || a != "Bearer ark-key" {
		t.Fatalf("calls=%d auth=%q", c, a)
	}
	if body["model"] != "doubao-seed-audio-1-5-261128" || body["output_format"] != "wav" || body["watermark"] != false {
		t.Fatalf("body = %v", body)
	}
	ac, _ := body["audio_config"].(map[string]any)
	if ac["speech_rate"] != float64(10) || len(ac) != 1 {
		t.Fatalf("audio_config = %v", ac)
	}
	content, _ := body["content"].([]any)
	if len(content) != 3 {
		t.Fatalf("content = %v", content)
	}
	textPart, _ := content[0].(map[string]any)
	if textPart["type"] != "text" || !strings.Contains(textPart["text"].(string), "故事开始了") {
		t.Fatalf("content[0] = %v", textPart)
	}
	voicePart, _ := content[1].(map[string]any)
	voiceURL, _ := voicePart["audio_url"].(map[string]any)
	if voicePart["type"] != "audio_url" || voicePart["role"] != "reference_audio" || voiceURL["url"] != "speaker://zh_female_vv_uranus_bigtts" {
		t.Fatalf("content[1] = %v", voicePart)
	}
	refPart, _ := content[2].(map[string]any)
	refURL, _ := refPart["audio_url"].(map[string]any)
	if refPart["role"] != "reference_audio" || !strings.HasPrefix(refURL["url"].(string), "data:audio/mpeg;base64,") {
		t.Fatalf("content[2] = %v", refPart)
	}
}

// Seed Audio 1.5 audio separation: one recording in (role separate_audio), up
// to six tracks out — each returned audio URL becomes an audio asset.
func TestSeedAudioSeparate(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var mu sync.Mutex
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/contents/generations":
			_ = json.NewDecoder(r.Body).Decode(&body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"content":{"audios":[{"url":"http://` + r.Host + `/files/speaker.mp3","type":"speaker","description":"male voice"},{"url":"http://` + r.Host + `/files/bgm.mp3","type":"bgm","description":"piano bgm"}]},"usage":{"duration_ms":30000}}`))
		case r.URL.Path == "/files/speaker.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = io.WriteString(w, "ID3speaker-track")
		case r.URL.Path == "/files/bgm.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = io.WriteString(w, "ID3bgm-track")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"sep": {Protocol: "volcengine-ark-audio-separate", APIKey: "ark-key", BaseURL: srv.URL, Models: []string{"doubao-seed-audio-1-5-261128"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	audioRef := protocol.MediaReference{Kind: "audio", MIMEType: "audio/mpeg", Name: "mix.mp3", DataURL: EncodeDataURL("audio/mpeg", []byte("ID3the-mix"))}
	newReq := func(audios ...protocol.MediaReference) Request {
		return Request{
			Capability: protocol.CapabilityAudio,
			ProviderID: "sep",
			Model:      "doubao-seed-audio-1-5-261128",
			Prompt:     "从原音频分出两条音轨：①男性说话人的全部人声；②纯器乐背景配乐",
			Audios:     audios,
			ProviderOptions: map[string]map[string]any{
				"volcengine-ark-audio-separate": {"sample_rate": 44100},
			},
			Timeout: 20 * time.Second,
		}
	}
	// exactly one audio is required
	if _, err := Run(context.Background(), cfg, newReq()); err == nil || !strings.Contains(err.Error(), "恰好 1 段待分轨音频") {
		t.Fatalf("missing audio err = %v", err)
	}
	if _, err := Run(context.Background(), cfg, newReq(audioRef, audioRef)); err == nil || !strings.Contains(err.Error(), "恰好 1 段待分轨音频") {
		t.Fatalf("two audios err = %v", err)
	}

	res, err := Run(context.Background(), cfg, newReq(audioRef))
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded || len(res.Assets) != 2 {
		t.Fatalf("result = %+v", res)
	}
	for _, a := range res.Assets {
		if a.MediaType != "audio" {
			t.Fatalf("asset = %+v", a)
		}
	}
	store := assets.NewStore(config.Home())
	var first, second string
	d0, _ := store.Read(res.Assets[0].ID)
	d1, _ := store.Read(res.Assets[1].ID)
	first, second = string(d0), string(d1)
	if first != "ID3speaker-track" || second != "ID3bgm-track" {
		t.Fatalf("tracks = %q / %q", first, second)
	}
	mu.Lock()
	defer mu.Unlock()
	content, _ := body["content"].([]any)
	if len(content) != 2 {
		t.Fatalf("content = %v", content)
	}
	part, _ := content[1].(map[string]any)
	au, _ := part["audio_url"].(map[string]any)
	if part["type"] != "audio_url" || part["role"] != "separate_audio" || !strings.HasPrefix(au["url"].(string), "data:audio/mpeg;base64,") {
		t.Fatalf("content[1] = %v", part)
	}
	ac, _ := body["audio_config"].(map[string]any)
	if ac["sample_rate"] != float64(44100) {
		t.Fatalf("audio_config = %v", ac)
	}
}
