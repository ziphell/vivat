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

type dubbingFixture struct {
	ark      *httptest.Server
	oss      *httptest.Server
	cfg      *config.Config
	arkCalls *int32
	mu       sync.Mutex
	auth     string
	bodies   []map[string]any
	puts     []ossPut
}

type ossPut struct {
	Path        string
	ContentType string
	Body        string
}

func newDubbingFixture(t *testing.T, respond func(base string) string) *dubbingFixture {
	t.Helper()
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("CANVAS_ALLOW_PRIVATE_UPSTREAMS", "true") // fake Ark + fake OSS on 127.0.0.1
	fx := &dubbingFixture{arkCalls: new(int32)}
	fx.ark = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/api/v3/contents/generations" {
			atomic.AddInt32(fx.arkCalls, 1)
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			fx.mu.Lock()
			fx.auth = r.Header.Get("Authorization")
			fx.bodies = append(fx.bodies, body)
			fx.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(respond("http://" + r.Host)))
			return
		}
		switch r.URL.Path {
		case "/files/dub.mp4", "/files/dub2.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = io.WriteString(w, "ID3video-dubbed")
		case "/files/dub.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = io.WriteString(w, "ID3dubbed-audio")
		case "/files/subs_en.srt":
			// served as text/plain on purpose: the protocol mapping knows it is an SRT
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, "1\n00:00:00,000 --> 00:00:01,000\nHello\n\n")
		case "/files/subs_zh.srt":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, "1\n00:00:00,000 --> 00:00:01,000\n你好\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(fx.ark.Close)
	fx.oss = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		fx.mu.Lock()
		fx.puts = append(fx.puts, ossPut{Path: r.URL.Path, ContentType: r.Header.Get("Content-Type"), Body: string(data)})
		fx.mu.Unlock()
		w.Header().Set("ETag", `"e"`)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(fx.oss.Close)
	fx.cfg = &config.Config{
		Providers: map[string]config.Provider{
			"dub": {Protocol: "volcengine-ark-video-dubbing", APIKey: "ark-key", BaseURL: fx.ark.URL, Models: []string{"doubao-seed-audio-1-5-261128"}},
		},
		Storage: config.Storage{Backend: "oss", OSS: &config.OSS{
			Provider: "aliyun", Bucket: "b", Endpoint: fx.oss.URL, AccessKeyID: "ak", AccessKeySecret: "sk",
			PublicBaseURL: "https://cdn.example.test", ObjectTTL: "24h",
		}},
	}
	if err := config.Save(fx.cfg); err != nil {
		t.Fatal(err)
	}
	return fx
}

func TestVideoDubbingAutoTranslate(t *testing.T) {
	fx := newDubbingFixture(t, func(base string) string {
		return `{"id":"cg-1","model":"doubao-seed-audio-1-5-261128","content":{` +
			`"video_url":"` + base + `/files/dub.mp4",` +
			`"audios":[{"url":"` + base + `/files/dub.mp3"}],` +
			`"subtitles":[{"format":"srt","url":"` + base + `/files/subs_en.srt"}],` +
			`"subtitles_source":[{"format":"srt","url":"` + base + `/files/subs_zh.srt"}]},` +
			`"usage":{"duration_ms":12000}}`
	})
	res, err := Run(context.Background(), fx.cfg, Request{
		Capability: protocol.CapabilityVideo,
		ProviderID: "dub",
		Model:      "doubao-seed-audio-1-5-261128",
		Videos:     []protocol.MediaReference{{Kind: "video", URL: "https://cdn.example.test/clip.mp4"}},
		ProviderOptions: map[string]map[string]any{
			"volcengine-ark-video-dubbing": {"target_language": "en", "dialogue_enhancement": "low"},
		},
		Timeout: 20 * time.Second,
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded {
		t.Fatalf("status = %s", res.Status)
	}
	fx.mu.Lock()
	auth := fx.auth
	body := fx.bodies[0]
	putCount := len(fx.puts)
	fx.mu.Unlock()
	if auth != "Bearer ark-key" {
		t.Fatalf("auth = %q", auth)
	}
	if putCount != 0 {
		t.Fatalf("a URL video must not be re-uploaded to OSS (%d puts)", putCount)
	}
	if body["model"] != "doubao-seed-audio-1-5-261128" || body["watermark"] != false {
		t.Fatalf("body = %v", body)
	}
	content, _ := body["content"].([]any)
	if len(content) != 1 {
		t.Fatalf("content = %v", content)
	}
	part, _ := content[0].(map[string]any)
	vu, _ := part["video_url"].(map[string]any)
	if part["type"] != "video_url" || part["role"] != "dubbing_video" || vu["url"] != "https://cdn.example.test/clip.mp4" {
		t.Fatalf("content[0] = %v", part)
	}
	cfg, _ := body["dubbing_config"].(map[string]any)
	if cfg["target_language"] != "en" || cfg["dialogue_enhancement"] != "low" {
		t.Fatalf("dubbing_config = %v", cfg)
	}
	if _, has := cfg["custom_subtitle"]; has {
		t.Fatalf("custom_subtitle should be omitted without --srt-ref: %v", cfg)
	}
	if _, has := cfg["glossaries"]; has {
		t.Fatalf("glossaries should be omitted: %v", cfg)
	}
	include, _ := body["include"].([]any)
	if len(include) != 3 || include[0] != "video_url" || include[1] != "subtitles.srt" || include[2] != "subtitles_source.srt" {
		t.Fatalf("include = %v", body["include"])
	}
	if _, has := body["audio_config"]; has {
		t.Fatalf("audio_config is not supported for dubbing and must not be sent: %v", body["audio_config"])
	}

	// Assets: dubbed video, dubbed audio, translated SRT, source SRT (in that order).
	if len(res.Assets) != 4 {
		t.Fatalf("assets = %+v", res.Assets)
	}
	want := []struct{ mediaType, mime string }{
		{"video", "video/mp4"}, {"audio", "audio/mpeg"}, {"text", assets.MimeSRT}, {"text", assets.MimeSRT},
	}
	for i, w := range want {
		a := res.Assets[i]
		if a.MediaType != w.mediaType || a.Mime != w.mime {
			t.Fatalf("asset %d = %+v, want mediaType=%s mime=%s", i, a, w.mediaType, w.mime)
		}
	}
	store := assets.NewStore(config.Home())
	if data, err := store.Read(res.Assets[2].ID); err != nil || string(data) != "1\n00:00:00,000 --> 00:00:01,000\nHello\n\n" {
		t.Fatalf("translated srt asset = %q, %v", data, err)
	}
	if data, err := store.Read(res.Assets[3].ID); err != nil || string(data) != "1\n00:00:00,000 --> 00:00:01,000\n你好\n\n" {
		t.Fatalf("source srt asset = %q, %v", data, err)
	}
	if res.Job == nil || len(res.Job.Assets) != 4 {
		t.Fatalf("job = %+v", res.Job)
	}
}

func TestVideoDubbingCustomSubtitleMaterializesToOSS(t *testing.T) {
	fx := newDubbingFixture(t, func(base string) string {
		return `{"id":"cg-2","content":{"video_url":"` + base + `/files/dub2.mp4","audios":[{"url":"` + base + `/files/dub.mp3"}]},"usage":{"duration_ms":8000}}`
	})
	srt := []byte("1\n00:00:00,500 --> 00:00:02,000\nこんにちは\n\n")
	srtAsset, err := assets.NewStore(config.Home()).PutBytes(srt, assets.MimeSRT, assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	srtRef, err := ResolveMediaRef("asset:"+srtAsset.ID, "subtitle")
	if err != nil {
		t.Fatal(err)
	}
	videoBytes := []byte("fake-mp4-input")
	videoRef := protocol.MediaReference{
		Kind: "video", MIMEType: "video/mp4", Name: "clip.mp4",
		DataURL:  EncodeDataURL("video/mp4", videoBytes),
		Metadata: map[string]any{protocol.MediaContentSHA256Key: shaOfBytes(videoBytes)},
	}
	res, err := Run(context.Background(), fx.cfg, Request{
		Capability: protocol.CapabilityVideo,
		ProviderID: "dub",
		Model:      "doubao-seed-audio-1-5-261128",
		Videos:     []protocol.MediaReference{videoRef},
		Subtitles:  []protocol.MediaReference{srtRef},
		ProviderOptions: map[string]map[string]any{
			"volcengine-ark-video-dubbing": {"target_language": "ja"},
		},
		Timeout: 20 * time.Second,
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	vsha := shaOfBytes(videoBytes)
	ssha := shaOfBytes(srt)
	wantVideoURL := "https://cdn.example.test/vivat/viv/" + vsha[:2] + "/" + vsha + ".mp4"
	wantSubtitleURL := "https://cdn.example.test/vivat/viv/" + ssha[:2] + "/" + ssha + ".srt"

	fx.mu.Lock()
	body := fx.bodies[0]
	puts := append([]ossPut(nil), fx.puts...)
	fx.mu.Unlock()
	if len(puts) != 2 {
		t.Fatalf("expected video + subtitle uploads, got %+v", puts)
	}
	if puts[0].Path != "/vivat/viv/"+vsha[:2]+"/"+vsha+".mp4" || puts[0].ContentType != "video/mp4" || puts[0].Body != string(videoBytes) {
		t.Fatalf("video put = %+v", puts[0])
	}
	if puts[1].Path != "/vivat/viv/"+ssha[:2]+"/"+ssha+".srt" || puts[1].ContentType != assets.MimeSRT || puts[1].Body != string(srt) {
		t.Fatalf("subtitle put = %+v", puts[1])
	}

	content, _ := body["content"].([]any)
	part, _ := content[0].(map[string]any)
	vu, _ := part["video_url"].(map[string]any)
	if vu["url"] != wantVideoURL {
		t.Fatalf("video url = %v, want %s", vu["url"], wantVideoURL)
	}
	cfg, _ := body["dubbing_config"].(map[string]any)
	custom, ok := cfg["custom_subtitle"].(map[string]any)
	if !ok || custom["format"] != "srt" || custom["url"] != wantSubtitleURL {
		t.Fatalf("custom_subtitle = %v (want url %s)", cfg["custom_subtitle"], wantSubtitleURL)
	}
	if cfg["target_language"] != "ja" {
		t.Fatalf("target_language = %v", cfg["target_language"])
	}
	if _, has := cfg["glossaries"]; has {
		t.Fatalf("glossaries must not be sent with custom_subtitle: %v", cfg)
	}
	// Output assets: dubbed video + dubbed audio (custom subtitle mode returns no subtitles).
	if res.Status != protocol.StatusSucceeded || len(res.Assets) != 2 || res.Assets[0].MediaType != "video" || res.Assets[1].MediaType != "audio" {
		t.Fatalf("assets = %+v status=%s", res.Assets, res.Status)
	}
}

func shaOfBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestVideoDubbingValidations(t *testing.T) {
	fx := newDubbingFixture(t, func(base string) string { return `{}` })
	video := protocol.MediaReference{Kind: "video", URL: "https://cdn.example.test/clip.mp4"}
	opts := func(kv map[string]any) map[string]map[string]any {
		return map[string]map[string]any{"volcengine-ark-video-dubbing": kv}
	}
	base := Request{Capability: protocol.CapabilityVideo, ProviderID: "dub", Model: "doubao-seed-audio-1-5-261128", Timeout: 10 * time.Second}
	cases := []struct {
		name    string
		mutate  func(*Request)
		wantErr string
	}{
		{"missing video", func(r *Request) { r.ProviderOptions = opts(map[string]any{"target_language": "en"}) }, "仅需要 1 段待翻配视频"},
		{"two videos", func(r *Request) {
			r.Videos = []protocol.MediaReference{video, video}
			r.ProviderOptions = opts(map[string]any{"target_language": "en"})
		}, "仅需要 1 段待翻配视频"},
		{"missing target_language", func(r *Request) { r.Videos = []protocol.MediaReference{video} }, "target_language"},
		{"unsupported target_language", func(r *Request) {
			r.Videos = []protocol.MediaReference{video}
			r.ProviderOptions = opts(map[string]any{"target_language": "xx"})
		}, "30 种语言"},
		{"prompt rejected", func(r *Request) {
			r.Videos = []protocol.MediaReference{video}
			r.Prompt = "make it english"
			r.ProviderOptions = opts(map[string]any{"target_language": "en"})
		}, "不接受文本提示词"},
		{"image rejected", func(r *Request) {
			r.Videos = []protocol.MediaReference{video}
			r.Images = []protocol.MediaReference{{Kind: "image", URL: "https://cdn.example.test/a.png"}}
			r.ProviderOptions = opts(map[string]any{"target_language": "en"})
		}, "不支持参考图片"},
		{"audio rejected", func(r *Request) {
			r.Videos = []protocol.MediaReference{video}
			r.Audios = []protocol.MediaReference{{Kind: "audio", URL: "https://cdn.example.test/a.mp3"}}
			r.ProviderOptions = opts(map[string]any{"target_language": "en"})
		}, "不支持参考音频"},
		{"two subtitles", func(r *Request) {
			r.Videos = []protocol.MediaReference{video}
			r.Subtitles = []protocol.MediaReference{{Kind: "subtitle", URL: "https://cdn.example.test/a.srt"}, {Kind: "subtitle", URL: "https://cdn.example.test/b.srt"}}
			r.ProviderOptions = opts(map[string]any{"target_language": "en"})
		}, "最多传入 1 份自定义字幕"},
		{"subtitle and glossaries conflict", func(r *Request) {
			r.Videos = []protocol.MediaReference{video}
			r.Subtitles = []protocol.MediaReference{{Kind: "subtitle", URL: "https://cdn.example.test/a.srt"}}
			r.ProviderOptions = opts(map[string]any{"target_language": "en", "glossaries": []any{map[string]any{"source": "a", "target": "b"}}})
		}, "互斥"},
	}
	for _, tc := range cases {
		req := base
		tc.mutate(&req)
		if _, err := Run(context.Background(), fx.cfg, req); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Fatalf("%s: err = %v, want containing %q", tc.name, err, tc.wantErr)
		}
	}
	if n := atomic.LoadInt32(fx.arkCalls); n != 0 {
		t.Fatalf("validation failures reached the Ark API (%d calls)", n)
	}

	// The inline-video case with the URL transport pinned to inline must be
	// rejected by the same URL-scheme validation (nothing to materialize).
	fx.cfg.Providers["dub-inline"] = config.Provider{
		Protocol: "volcengine-ark-video-dubbing", APIKey: "k", BaseURL: fx.ark.URL,
		Models: []string{"doubao-seed-audio-1-5-261128"}, Transport: map[string]string{"video": "inline"},
	}
	req := base
	req.ProviderID = "dub-inline"
	req.Videos = []protocol.MediaReference{{Kind: "video", DataURL: EncodeDataURL("video/mp4", []byte("x"))}}
	req.ProviderOptions = opts(map[string]any{"target_language": "en"})
	if _, err := Run(context.Background(), fx.cfg, req); err == nil || !strings.Contains(err.Error(), "必须是公网 HTTP(S) URL 或 TOS URI") {
		t.Fatalf("pinned inline video: err = %v", err)
	}
	// dry-run shows the subtitle transport decision
	fx2 := newDubbingFixture(t, func(base string) string { return `{}` })
	dry := base
	dry.Videos = []protocol.MediaReference{video}
	dry.ProviderOptions = opts(map[string]any{"target_language": "en"})
	dry.DryRun = true
	res, err := Run(context.Background(), fx2.cfg, dry)
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if res.Plan == nil || res.Plan.MediaTransports["subtitle"] != protocol.MediaTransportURL || res.Plan.MediaTransports["video"] != protocol.MediaTransportURL {
		t.Fatalf("plan transports = %+v", res.Plan)
	}
}

func TestVideoDubbingDryRunWithLocalRefs(t *testing.T) {
	fx := newDubbingFixture(t, func(base string) string { return `{}` })
	srtAsset, err := assets.NewStore(config.Home()).PutBytes([]byte("1\n00:00:00,000 --> 00:00:01,000\nhi\n\n"), assets.MimeSRT, assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	srtRef, err := ResolveMediaRef("asset:"+srtAsset.ID, "subtitle")
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), fx.cfg, Request{
		Capability: protocol.CapabilityVideo,
		ProviderID: "dub",
		Model:      "doubao-seed-audio-1-5-261128",
		Videos:     []protocol.MediaReference{{Kind: "video", MIMEType: "video/mp4", Name: "clip.mp4", DataURL: EncodeDataURL("video/mp4", []byte("fake-mp4"))}},
		Subtitles:  []protocol.MediaReference{srtRef},
		ProviderOptions: map[string]map[string]any{
			"volcengine-ark-video-dubbing": {"target_language": "en"},
		},
		DryRun:  true,
		Timeout: 20 * time.Second,
	})
	if err != nil {
		t.Fatalf("dry-run with local refs: %v", err)
	}
	if res.Plan == nil || res.Plan.MediaTransports["video"] != protocol.MediaTransportURL || res.Plan.MediaTransports["subtitle"] != protocol.MediaTransportURL {
		t.Fatalf("plan = %+v", res.Plan)
	}
	noted := false
	for _, note := range res.Plan.Notes {
		if strings.Contains(note, "would be uploaded to object storage on demand") && strings.Contains(note, "2 inline reference") {
			noted = true
		}
	}
	if !noted {
		t.Fatalf("dry-run notes missing materialization hint: %v", res.Plan.Notes)
	}
	body, _ := res.Plan.Body.(map[string]any)
	cfg, _ := body["dubbing_config"].(map[string]any)
	custom, _ := cfg["custom_subtitle"].(map[string]any)
	if custom["format"] != "srt" || !strings.HasPrefix(custom["url"].(string), "data:application/x-subrip;base64,") {
		t.Fatalf("dry-run custom_subtitle = %v", custom)
	}
	if atomic.LoadInt32(fx.arkCalls) != 0 || len(fx.puts) != 0 {
		t.Fatalf("dry-run must not call Ark or upload to OSS (ark=%d puts=%d)", *fx.arkCalls, len(fx.puts))
	}
}
