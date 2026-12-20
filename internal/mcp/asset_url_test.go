package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

func TestAssetURLTool(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("CANVAS_ALLOW_PRIVATE_UPSTREAMS", "true") // fake OSS on 127.0.0.1
	var puts int32
	oss := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		atomic.AddInt32(&puts, 1)
		w.Header().Set("ETag", `"x"`)
		w.WriteHeader(http.StatusOK)
	}))
	defer oss.Close()
	cfg := &config.Config{Storage: config.Storage{Backend: "oss", OSS: &config.OSS{
		Provider: "aliyun", Bucket: "b", Endpoint: oss.URL, AccessKeyID: "ak", AccessKeySecret: "sk",
		PublicBaseURL: "https://cdn.example.com", ObjectTTL: "24h",
	}}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	srt := []byte("1\n00:00:00,000 --> 00:00:01,000\nHello\n\n")
	asset, err := assets.NewStore(config.Home()).PutBytes(srt, assets.MimeSRT, assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(srt)
	sha := hex.EncodeToString(sum[:])
	wantURL := "https://cdn.example.com/vivat/viv/" + sha[:2] + "/" + sha + ".srt"

	text, isErr := callTool(t, []string{"core"}, "vivat_asset", map[string]any{"action": "url", "id": asset.ID})
	if isErr {
		t.Fatalf("asset url failed: %s", text)
	}
	if !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"url":"`+wantURL+`"`) || !strings.Contains(text, `"uploaded":true`) || !strings.Contains(text, `"objectTtl":"24h0m0s"`) {
		t.Fatalf("asset url payload = %s", text)
	}
	if atomic.LoadInt32(&puts) != 1 {
		t.Fatalf("puts = %d", puts)
	}
	// second call: reused from the materialized index, no new upload; asset: prefix accepted
	text, isErr = callTool(t, []string{"core"}, "vivat_asset", map[string]any{"action": "url", "id": "asset:" + asset.ID})
	if isErr || !strings.Contains(text, `"uploaded":false`) || atomic.LoadInt32(&puts) != 1 {
		t.Fatalf("second call: %s (puts=%d)", text, puts)
	}
	// unconfigured storage → tool error, not a transport failure
	if err := config.Save(&config.Config{}); err != nil {
		t.Fatal(err)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_asset", map[string]any{"action": "url", "id": asset.ID})
	if !isErr || !strings.Contains(text, "object storage is not configured") {
		t.Fatalf("unconfigured: isErr=%v %s", isErr, text)
	}
}
