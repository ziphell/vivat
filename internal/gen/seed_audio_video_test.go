package gen

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestSeedAudioReferenceVideoMode(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("CANVAS_ALLOW_PRIVATE_UPSTREAMS", "true")
	var arkCalls int32
	var mu sync.Mutex
	var body map[string]any
	var puts []ossPut
	ark := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/api/v3/contents/generations" {
			atomic.AddInt32(&arkCalls, 1)
			var got map[string]any
			_ = json.NewDecoder(r.Body).Decode(&got)
			mu.Lock()
			body = got
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			base := "http://" + r.Host
			_, _ = w.Write([]byte(`{"content":{` +
				`"audios":[{"url":"` + base + `/files/out.mp3"}],` +
				`"video_url":"` + base + `/files/out.mp4",` +
				`"subtitles":[{"format":"srt","url":"` + base + `/files/subs.srt"}]},` +
				`"usage":{"duration_ms":8000}}`))
			return
		}
		switch r.URL.Path {
		case "/files/out.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = io.WriteString(w, "ID3voicemp3")
		case "/files/out.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = io.WriteString(w, "ID3dubbedvideo")
		case "/files/subs.srt":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, "1\n00:00:00,000 --> 00:00:01,000\n你好\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer ark.Close()
	oss := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		mu.Lock()
		puts = append(puts, ossPut{Path: r.URL.Path, ContentType: r.Header.Get("Content-Type"), Body: string(data)})
		mu.Unlock()
		w.Header().Set("ETag", `"e"`)
		w.WriteHeader(http.StatusOK)
	}))
	defer oss.Close()
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"ark-audio": {Protocol: "volcengine-ark-audio", APIKey: "k", BaseURL: ark.URL, Models: []string{"doubao-seed-audio-1-5-261128"}},
		},
		Storage: config.Storage{Backend: "oss", OSS: &config.OSS{
			Provider: "aliyun", Bucket: "b", Endpoint: oss.URL, AccessKeyID: "ak", AccessKeySecret: "sk",
			PublicBaseURL: "https://cdn.example.test", ObjectTTL: "24h",
		}},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}

	audioBytes := []byte("RIFFref-audio")
	videoBytes := []byte("fake-mp4-video")
	vsha := sha256.Sum256(videoBytes)
	vhex := hex.EncodeToString(vsha[:])
	res, err := Run(context.Background(), cfg, Request{
		Capability: protocol.CapabilityAudio,
		ProviderID: "ark-audio",
		Model:      "doubao-seed-audio-1-5-261128",
		Prompt:     "用参考视频里的角色音色和参考音频的节奏，配一句轻快的旁白，背景音乐轻快。",
		Audios: []protocol.MediaReference{{
			Kind: "audio", MIMEType: "audio/wav", Name: "ref.wav",
			DataURL: EncodeDataURL("audio/wav", audioBytes),
		}},
		Videos: []protocol.MediaReference{{
			Kind: "video", MIMEType: "video/mp4", Name: "clip.mp4",
			DataURL: EncodeDataURL("video/mp4", videoBytes),
		}},
		Timeout: 20 * time.Second,
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded {
		t.Fatalf("status = %s", res.Status)
	}
	mu.Lock()
	gotBody := body
	gotPuts := append([]ossPut(nil), puts...)
	mu.Unlock()
	if len(gotPuts) != 1 {
		t.Fatalf("only the video should be materialized to OSS (audio stays inline): %+v", gotPuts)
	}
	wantVideoURL := "https://cdn.example.test/vivat/viv/" + vhex[:2] + "/" + vhex + ".mp4"
	if gotPuts[0].Path != "/vivat/viv/"+vhex[:2]+"/"+vhex+".mp4" || gotPuts[0].ContentType != "video/mp4" || gotPuts[0].Body != string(videoBytes) {
		t.Fatalf("video put = %+v", gotPuts[0])
	}
	content, _ := gotBody["content"].([]any)
	if len(content) != 3 {
		t.Fatalf("content = %v", content)
	}
	textPart, _ := content[0].(map[string]any)
	if textPart["type"] != "text" || !strings.Contains(textPart["text"].(string), "旁白") {
		t.Fatalf("content[0] = %v", textPart)
	}
	audioPart, _ := content[1].(map[string]any)
	au, _ := audioPart["audio_url"].(map[string]any)
	if audioPart["type"] != "audio_url" || audioPart["role"] != "reference_audio" || !strings.HasPrefix(au["url"].(string), "data:audio/wav;base64,") {
		t.Fatalf("content[1] = %v", audioPart)
	}
	videoPart, _ := content[2].(map[string]any)
	vu, _ := videoPart["video_url"].(map[string]any)
	if videoPart["type"] != "video_url" || videoPart["role"] != "reference_video" || vu["url"] != wantVideoURL {
		t.Fatalf("content[2] = %v (want url %s)", videoPart, wantVideoURL)
	}
	include, _ := gotBody["include"].([]any)
	if len(include) != 2 || include[0] != "video_url" || include[1] != "subtitles.srt" {
		t.Fatalf("include = %v, want [video_url subtitles.srt]", gotBody["include"])
	}
	// Assets: generated video (video_url), audio, subtitle SRT.
	if len(res.Assets) != 3 {
		t.Fatalf("assets = %+v", res.Assets)
	}
	want := []struct{ mediaType, mime, content string }{
		{"video", "video/mp4", "ID3dubbedvideo"},
		{"audio", "audio/mpeg", "ID3voicemp3"},
		{"text", assets.MimeSRT, "1\n00:00:00,000 --> 00:00:01,000\n你好\n\n"},
	}
	store := assets.NewStore(config.Home())
	for i, w := range want {
		a := res.Assets[i]
		if a.MediaType != w.mediaType || a.Mime != w.mime {
			t.Fatalf("asset %d = %+v, want %s/%s", i, a, w.mediaType, w.mime)
		}
		if data, err := store.Read(a.ID); err != nil || string(data) != w.content {
			t.Fatalf("asset %d content = %q, %v", i, data, err)
		}
	}

	// Validations (no extra Ark calls): image cannot mix with video, at most one
	// video, and a pinned-inline local video is rejected by the URL scheme check.
	base := Request{Capability: protocol.CapabilityAudio, ProviderID: "ark-audio", Model: "doubao-seed-audio-1-5-261128", Prompt: "描述", Timeout: 10 * time.Second}
	errCases := []struct {
		name    string
		mutate  func(*Request)
		wantErr string
	}{
		{"image+video", func(r *Request) {
			r.Videos = []protocol.MediaReference{{Kind: "video", URL: "https://cdn.example.test/clip.mp4"}}
			r.Images = []protocol.MediaReference{{Kind: "image", URL: "https://cdn.example.test/a.png"}}
		}, "参考图片不能与参考视频"},
		{"two videos", func(r *Request) {
			r.Videos = []protocol.MediaReference{{Kind: "video", URL: "https://cdn.example.test/a.mp4"}, {Kind: "video", URL: "https://cdn.example.test/b.mp4"}}
		}, "最多支持 1 段参考视频"},
	}
	for _, tc := range errCases {
		req := base
		tc.mutate(&req)
		if _, err := Run(context.Background(), cfg, req); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Fatalf("%s: err = %v, want %q", tc.name, err, tc.wantErr)
		}
	}
	cfg.Providers["ark-inline"] = config.Provider{
		Protocol: "volcengine-ark-audio", APIKey: "k", BaseURL: ark.URL,
		Models: []string{"doubao-seed-audio-1-5-261128"}, Transport: map[string]string{"video": "inline"},
	}
	pinned := base
	pinned.ProviderID = "ark-inline"
	pinned.Videos = []protocol.MediaReference{{Kind: "video", DataURL: EncodeDataURL("video/mp4", []byte("x"))}}
	if _, err := Run(context.Background(), cfg, pinned); err == nil || !strings.Contains(err.Error(), "参考视频地址必须是公网 HTTP(S) URL 或 TOS URI") {
		t.Fatalf("pinned inline video: err = %v", err)
	}
	if atomic.LoadInt32(&arkCalls) != 1 {
		t.Fatalf("ark calls = %d, want 1", arkCalls)
	}

	// Dry-run with a local video: video is planned as url transport, audio stays inline.
	dry := base
	dry.DryRun = true
	dry.Videos = []protocol.MediaReference{{Kind: "video", MIMEType: "video/mp4", DataURL: EncodeDataURL("video/mp4", []byte("x"))}}
	plan, err := Run(context.Background(), cfg, dry)
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if plan.Plan.MediaTransports["video"] != protocol.MediaTransportURL || plan.Plan.MediaTransports["audio"] != protocol.MediaTransportInline {
		t.Fatalf("plan transports = %v", plan.Plan.MediaTransports)
	}
	noted := false
	for _, n := range plan.Plan.Notes {
		if strings.Contains(n, "would be uploaded to object storage on demand") {
			noted = true
		}
	}
	if !noted {
		t.Fatalf("dry-run notes = %v", plan.Plan.Notes)
	}
}
