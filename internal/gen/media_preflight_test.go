package gen

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func pngDataURL(extra int) string {
	body := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, bytes.Repeat([]byte{7}, extra)...)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(body)
}

// Text protocols must reject media kinds they cannot encode (previously a
// video or audio part was silently relabeled as an image_url / video block and
// only failed upstream).
func TestTextProtocolUnsupportedMediaRejected(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"must not be called"}}`))
	}))
	defer srv.Close()

	video := protocol.MediaReference{Kind: "video", MIMEType: "video/mp4", Name: "v.mp4", DataURL: EncodeDataURL("video/mp4", []byte("fake-video-bytes"))}
	audio := protocol.MediaReference{Kind: "audio", MIMEType: "audio/mpeg", Name: "a.mp3", DataURL: EncodeDataURL("audio/mpeg", []byte("ID3fake-audio"))}
	cases := []struct {
		name, proto, model, wantErr string
		req                         Request
	}{
		{"minimax video", "minimax-text-native", "MiniMax-M3", "minimax-text-native 仅支持文本与图片", Request{Videos: []protocol.MediaReference{video}}},
		{"minimax audio", "minimax-text-native", "MiniMax-M3", "minimax-text-native 仅支持文本与图片", Request{Audios: []protocol.MediaReference{audio}}},
		{"dashscope audio", "dashscope-qwen-native", "qwen-vl-max", "dashscope-qwen-native 仅支持文本、图片与视频", Request{Audios: []protocol.MediaReference{audio}}},
	}
	for i, tc := range cases {
		cfg := &config.Config{Providers: map[string]config.Provider{
			"p" + string(rune('a'+i)): {Protocol: tc.proto, APIKey: "k", BaseURL: srv.URL, Models: []string{tc.model}},
		}}
		if err := config.Save(cfg); err != nil {
			t.Fatal(err)
		}
		req := tc.req
		req.Capability = protocol.CapabilityText
		req.ProviderID = "p" + string(rune('a'+i))
		req.Model = tc.model
		req.Prompt = "describe this"
		req.Timeout = 5 * time.Second
		_, err := Run(context.Background(), cfg, req)
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Fatalf("%s: err = %v, want containing %q", tc.name, err, tc.wantErr)
		}
	}
	if n := atomic.LoadInt32(&hits); n != 0 {
		t.Fatalf("unsupported media still reached the provider (%d requests)", n)
	}
}

// Supported kinds still map to the protocol's own block shape after the
// explicit type switch.
func TestTextProtocolImageMappingIntact(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	img := protocol.MediaReference{Kind: "image", MIMEType: "image/png", Name: "i.png", DataURL: pngDataURL(16)}
	cfg := &config.Config{Providers: map[string]config.Provider{
		"mm": {Protocol: "minimax-text-native", APIKey: "k", BaseURL: "http://127.0.0.1:1", Models: []string{"MiniMax-M3"}},
		"qw": {Protocol: "dashscope-qwen-native", APIKey: "k", BaseURL: "http://127.0.0.1:1", Models: []string{"qwen-vl-max"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}

	base := Request{Capability: protocol.CapabilityText, Prompt: "what is this", Images: []protocol.MediaReference{img}, DryRun: true, Timeout: 5 * time.Second}

	mm := base
	mm.ProviderID, mm.Model = "mm", "MiniMax-M3"
	res, err := Run(context.Background(), cfg, mm)
	if err != nil {
		t.Fatalf("minimax dry-run: %v", err)
	}
	mmBody, _ := res.Plan.Body.(map[string]any)
	messages, _ := mmBody["messages"].([]any)
	if len(messages) == 0 {
		t.Fatalf("minimax messages = %v", mmBody["messages"])
	}
	last, _ := messages[len(messages)-1].(map[string]any)
	content, _ := last["content"].([]any)
	sawImage := false
	for _, raw := range content {
		block, _ := raw.(map[string]any)
		switch block["type"] {
		case "image_url":
			u, _ := block["image_url"].(map[string]any)
			if !strings.HasPrefix(u["url"].(string), "data:image/png;base64,") {
				t.Fatalf("minimax image block url = %v", u["url"])
			}
			sawImage = true
		case "text":
		default:
			t.Fatalf("minimax unexpected block %v", block)
		}
	}
	if !sawImage {
		t.Fatalf("minimax content missing image_url: %v", content)
	}

	qw := base
	qw.ProviderID, qw.Model = "qw", "qwen-vl-max"
	res, err = Run(context.Background(), cfg, qw)
	if err != nil {
		t.Fatalf("dashscope dry-run: %v", err)
	}
	qwBody, _ := res.Plan.Body.(map[string]any)
	in, _ := qwBody["input"].(map[string]any)
	messages, _ = in["messages"].([]any)
	if len(messages) == 0 {
		t.Fatalf("dashscope messages = %v", in)
	}
	last, _ = messages[len(messages)-1].(map[string]any)
	content, _ = last["content"].([]any)
	sawImage = false
	for _, raw := range content {
		block, _ := raw.(map[string]any)
		if _, ok := block["video"]; ok {
			t.Fatalf("dashscope image mapped to video block: %v", block)
		}
		if image, ok := block["image"]; ok {
			if !strings.HasPrefix(image.(string), "data:image/png;base64,") {
				t.Fatalf("dashscope image value = %v", image)
			}
			sawImage = true
		}
	}
	if !sawImage {
		t.Fatalf("dashscope content missing image block: %v", content)
	}
}

// Inline references that would blow past the request budget fail before the
// provider is called (dry-run only notes it); upload/url transports are not
// counted.
func TestInlineBudgetPreflight(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	old := inlineBudgetBytes
	inlineBudgetBytes = 64 << 10
	t.Cleanup(func() { inlineBudgetBytes = old })

	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"must not be called"}}`))
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
		"gm": {Protocol: "gemini-generate-content", APIKey: "k", BaseURL: srv.URL, Models: []string{"gemini-2.5-flash"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	big := protocol.MediaReference{Kind: "image", MIMEType: "image/png", Name: "big.png", DataURL: pngDataURL(120 << 10)}
	req := Request{
		Capability: protocol.CapabilityText,
		ProviderID: "ds",
		Model:      "deepseek-chat",
		Prompt:     "describe this",
		Images:     []protocol.MediaReference{big},
		Timeout:    5 * time.Second,
	}

	if _, err := Run(context.Background(), cfg, req); err == nil || !strings.Contains(err.Error(), "inline media payload") || !strings.Contains(err.Error(), "exceeds") || !strings.Contains(err.Error(), "image") {
		t.Fatalf("oversized inline err = %v", err)
	}
	if n := atomic.LoadInt32(&hits); n != 0 {
		t.Fatalf("oversized inline request reached the provider (%d)", n)
	}

	dry := req
	dry.DryRun = true
	res, err := Run(context.Background(), cfg, dry)
	if err != nil {
		t.Fatalf("dry-run should not fail the budget check: %v", err)
	}
	noted := false
	for _, note := range res.Plan.Notes {
		if strings.Contains(note, "inline media payload") && strings.Contains(note, "exceeds") {
			noted = true
		}
	}
	if !noted {
		t.Fatalf("dry-run notes missing inline budget warning: %v", res.Plan.Notes)
	}

	// gemini-generate-content uploads image/video/audio natively: no inline payload.
	gem := Request{
		Capability: protocol.CapabilityText,
		ProviderID: "gm",
		Model:      "gemini-2.5-flash",
		Prompt:     "describe this",
		Images:     []protocol.MediaReference{big},
		DryRun:     true,
		Timeout:    5 * time.Second,
	}
	res, err = Run(context.Background(), cfg, gem)
	if err != nil {
		t.Fatalf("gemini dry-run: %v", err)
	}
	for _, note := range res.Plan.Notes {
		if strings.Contains(note, "inline media payload") {
			t.Fatalf("upload-transport reference was counted as inline: %v", res.Plan.Notes)
		}
	}
	if res.Plan.MediaTransports["image"] != protocol.MediaTransportUpload {
		t.Fatalf("gemini image transport = %q", res.Plan.MediaTransports["image"])
	}
}
