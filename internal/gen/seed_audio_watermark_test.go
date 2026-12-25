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

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// Seed Audio 1.5 watermark is a top-level request flag (CLI --watermark, MCP
// watermark): off by default, forwarded as `watermark: true` for all three
// tasks — audio generation, audio separation and video dubbing.
func TestSeedAudioWatermarkOptIn(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("CANVAS_ALLOW_PRIVATE_UPSTREAMS", "true")

	var mu sync.Mutex
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && (r.URL.Path == "/api/v3/contents/generations" || r.URL.Path == "/v3/contents/generations") {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			bodies = append(bodies, body)
			mu.Unlock()
			base := "http://" + r.Host
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"content":{`+
				`"audios":[{"url":"`+base+`/files/out.mp3","type":"speaker","description":"voice"}],`+
				`"video_url":"`+base+`/files/dub.mp4",`+
				`"subtitles":[{"format":"srt","url":"`+base+`/files/subs_en.srt"}],`+
				`"subtitles_source":[{"format":"srt","url":"`+base+`/files/subs_zh.srt"}]},`+
				`"usage":{"duration_ms":12000}}`)
			return
		}
		switch r.URL.Path {
		case "/files/out.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = io.WriteString(w, "ID3seed-audio-out")
		case "/files/dub.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = io.WriteString(w, "ID3video-dubbed")
		case "/files/subs_en.srt":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, "1\n00:00:00,000 --> 00:00:01,000\nHello\n\n")
		case "/files/subs_zh.srt":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, "1\n00:00:00,000 --> 00:00:01,000\n你好\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"snd": {Protocol: "volcengine-ark-audio", APIKey: "ark-key", BaseURL: srv.URL, Models: []string{"doubao-seed-audio-1-5-261128"}},
		"sep": {Protocol: "volcengine-ark-audio-separate", APIKey: "ark-key", BaseURL: srv.URL, Models: []string{"doubao-seed-audio-1-5-261128"}},
		"dub": {Protocol: "volcengine-ark-video-dubbing", APIKey: "ark-key", BaseURL: srv.URL, Models: []string{"doubao-seed-audio-1-5-261128"}},
		// TokenDance gateway Seed Audio providers (same request.watermark mapping).
		"td-snd": {Protocol: "tokendance-seed-audio-1-5", APIKey: "td-key", BaseURL: srv.URL, Models: []string{"doubao-seed-audio-1-5-261128"}},
		"td-sep": {Protocol: "tokendance-seed-audio-separate", APIKey: "td-key", BaseURL: srv.URL, Models: []string{"doubao-seed-audio-1-5-261128"}},
		"td-dub": {Protocol: "tokendance-video-dubbing", APIKey: "td-key", BaseURL: srv.URL, Models: []string{"doubao-seed-audio-1-5-261128"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}

	audioRef := protocol.MediaReference{Kind: "audio", MIMEType: "audio/mpeg", Name: "mix.mp3", DataURL: EncodeDataURL("audio/mpeg", []byte("ID3the-mix"))}
	cases := []struct {
		name string
		req  Request
	}{
		{"generate", Request{
			Capability: protocol.CapabilityAudio, ProviderID: "snd", Model: "doubao-seed-audio-1-5-261128",
			Prompt: "旁白（年轻女声）说道：“你好。”", Timeout: 20 * time.Second,
		}},
		{"separate", Request{
			Capability: protocol.CapabilityAudio, ProviderID: "sep", Model: "doubao-seed-audio-1-5-261128",
			Prompt: "分出人声一轨", Audios: []protocol.MediaReference{audioRef}, Timeout: 20 * time.Second,
		}},
		{"dubbing", Request{
			Capability: protocol.CapabilityVideo, ProviderID: "dub", Model: "doubao-seed-audio-1-5-261128",
			Videos: []protocol.MediaReference{{Kind: "video", URL: "https://cdn.example.test/clip.mp4"}},
			ProviderOptions: map[string]map[string]any{
				"volcengine-ark-video-dubbing": {"target_language": "en"},
			},
			Timeout: 20 * time.Second,
		}},
		{"td-generate", Request{
			Capability: protocol.CapabilityAudio, ProviderID: "td-snd", Model: "doubao-seed-audio-1-5-261128",
			Prompt: "旁白（年轻女声）说道：“你好。”", Timeout: 20 * time.Second,
		}},
		{"td-separate", Request{
			Capability: protocol.CapabilityAudio, ProviderID: "td-sep", Model: "doubao-seed-audio-1-5-261128",
			Prompt: "分出人声一轨", Audios: []protocol.MediaReference{audioRef}, Timeout: 20 * time.Second,
		}},
		{"td-dubbing", Request{
			Capability: protocol.CapabilityVideo, ProviderID: "td-dub", Model: "doubao-seed-audio-1-5-261128",
			Videos: []protocol.MediaReference{{Kind: "video", URL: "https://cdn.example.test/clip.mp4"}},
			ProviderOptions: map[string]map[string]any{
				"tokendance-video-dubbing": {"target_language": "en"},
			},
			Timeout: 20 * time.Second,
		}},
	}
	for _, tc := range cases {
		for _, wm := range []bool{false, true} {
			req := tc.req
			req.Watermark = wm
			if _, err := Run(context.Background(), cfg, req); err != nil {
				t.Fatalf("%s watermark=%v: %v", tc.name, wm, err)
			}
			mu.Lock()
			body := bodies[len(bodies)-1]
			mu.Unlock()
			got, ok := body["watermark"].(bool)
			if !ok || got != wm {
				t.Fatalf("%s watermark=%v: body watermark = %v (body=%v)", tc.name, wm, body["watermark"], body)
			}
			// The flag must not be duplicated into provider_options / audio_config.
			if ac, ok := body["audio_config"].(map[string]any); ok && strings.Contains(toJSON(ac), "watermark") {
				t.Fatalf("%s: watermark leaked into audio_config: %v", tc.name, ac)
			}
		}
	}
}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
