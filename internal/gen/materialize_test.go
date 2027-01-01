package gen

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/materialize"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func publicVideoRequest(dryRun bool) Request {
	return Request{
		Capability: protocol.CapabilityVideo,
		ProviderID: "fake",
		Model:      "wan2.2-kf2v-flash",
		Prompt:     "a cat",
		Duration:   5,
		DryRun:     dryRun,
		Images: []protocol.MediaReference{{
			Kind: "image", MIMEType: "image/png", Name: "a.png",
			DataURL: EncodeDataURL("image/png", pngBytes),
		}},
	}
}

func publicVideoConfig() *config.Config {
	return &config.Config{Providers: map[string]config.Provider{
		"fake": {Protocol: "dashscope-wan-video", APIKey: "k", BaseURL: "http://127.0.0.1:1", Models: []string{"wan2.2-kf2v-flash"}},
	}}
}

// The dashscope-wan-video protocol declares requiresPublicMediaURLs. With no object
// storage configured, a real run must fail before anything is sent, and a
// dry-run must still work and say that materialization would happen.
func TestRequiresPublicRefsNeedObjectStorage(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := publicVideoConfig()

	_, err := Run(context.Background(), cfg, publicVideoRequest(false))
	if err == nil || !strings.Contains(err.Error(), "needs your own object storage (storage.oss)") || !strings.Contains(err.Error(), "third-party providers require your own object storage") {
		t.Fatalf("unconfigured run err = %v", err)
	}

	res, err := Run(context.Background(), cfg, publicVideoRequest(true))
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if res.Plan == nil || len(res.Plan.Notes) == 0 || !strings.Contains(res.Plan.Notes[0], "would be uploaded to object storage on demand") {
		t.Fatalf("dry-run plan notes = %+v", res.Plan)
	}

	// A request without inline references (prompt only) needs no storage at all.
	req := publicVideoRequest(true)
	req.Images = nil
	res, err = Run(context.Background(), cfg, req)
	if err != nil || res.Plan == nil || len(res.Plan.Notes) != 0 {
		t.Fatalf("prompt-only dry-run: %v %+v", err, res)
	}
}

func TestMaterializeRefsUsesConfiguredStorage(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	endpoint := "https://oss-cn-hangzhou.aliyuncs.com"
	cfg := &config.Config{Storage: config.Storage{Backend: "oss", OSS: &config.OSS{
		Provider: "aliyun", Bucket: "b", Endpoint: endpoint, AccessKeyID: "ak", AccessKeySecret: "sk",
	}}}
	// Pre-seed the materialize index so PublicURL finds the object already
	// uploaded (no network): the key is deterministic from sha256 + mime.
	sum := sha256.Sum256(pngBytes)
	sha := hex.EncodeToString(sum[:])
	key := "vivat/viv/" + sha[:2] + "/" + sha + ".png"
	probe, err := materialize.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	profile := probe.Profile()
	idxPath := filepath.Join(config.Home(), "storage", "materialized.json")
	if err := os.MkdirAll(filepath.Dir(idxPath), 0o700); err != nil {
		t.Fatal(err)
	}
	index := `{"version":2,"entries":{"` + profile + `|` + sha + `":{"key":"` + key + `","uploadedAt":"` + time.Now().UTC().Format(time.RFC3339) + `"}}}`
	if err := os.WriteFile(idxPath, []byte(index), 0o600); err != nil {
		t.Fatal(err)
	}
	up, err := materialize.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	req := publicVideoRequest(false)
	req.Images = append(req.Images, protocol.MediaReference{Kind: "image", URL: "https://example.com/already-public.png"})
	if err := materializeRefs(context.Background(), up, &req, false); err != nil {
		t.Fatal(err)
	}
	first := req.Images[0]
	if first.URL == "" || first.DataURL != "" {
		t.Fatalf("inline ref not materialized: %+v", first)
	}
	if !strings.Contains(first.URL, key) || !strings.Contains(first.URL, "Signature=") {
		t.Fatalf("materialized URL = %q", first.URL)
	}
	if first.Metadata["materialized"] != true {
		t.Fatalf("metadata = %v", first.Metadata)
	}
	if req.Images[1].URL != "https://example.com/already-public.png" || req.Images[1].DataURL != "" {
		t.Fatalf("public URL ref should be untouched: %+v", req.Images[1])
	}
}
