package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

func TestAssetURLCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("CANVAS_ALLOW_PRIVATE_UPSTREAMS", "true") // let the fake OSS on 127.0.0.1 through
	type put struct {
		method, path, contentType, body string
	}
	var mu sync.Mutex
	var puts []put
	oss := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		mu.Lock()
		puts = append(puts, put{method: r.Method, path: r.URL.Path, contentType: r.Header.Get("Content-Type"), body: string(data)})
		mu.Unlock()
		w.Header().Set("ETag", `"abc"`)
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
	srt := []byte("1\n00:00:00,000 --> 00:00:01,500\nHola\n\n")
	asset, err := assets.NewStore(config.Home()).PutBytes(srt, assets.MimeSRT, assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(srt)
	sha := hex.EncodeToString(sum[:])
	wantKey := "vivat/viv/" + sha[:2] + "/" + sha + ".srt"
	wantURL := "https://cdn.example.com/" + wantKey

	var out, errb bytes.Buffer
	if code := run([]string{"asset", "url", asset.ID, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("asset url: code=%d stderr=%s stdout=%s", code, errb.String(), out.String())
	}
	var payload struct {
		Format    string       `json:"format"`
		OK        bool         `json:"ok"`
		URL       string       `json:"url"`
		Uploaded  bool         `json:"uploaded"`
		ObjectTTL string       `json:"objectTtl"`
		Asset     assets.Asset `json:"asset"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if payload.Format != "vivat.cli-asset-url@1" || !payload.OK || payload.URL != wantURL || !payload.Uploaded || payload.ObjectTTL != "24h0m0s" || payload.Asset.ID != asset.ID {
		t.Fatalf("payload = %+v", payload)
	}
	mu.Lock()
	if len(puts) != 1 {
		t.Fatalf("puts = %+v", puts)
	}
	first := puts[0]
	mu.Unlock()
	if first.method != http.MethodPut || first.path != "/"+wantKey || first.contentType != assets.MimeSRT || first.body != string(srt) {
		t.Fatalf("put = %+v", first)
	}

	// second call reuses the fresh index entry (no upload); text mode prints the URL alone
	out.Reset()
	errb.Reset()
	if code := run([]string{"asset", "url", "asset:" + asset.ID}, &out, &errb); code != ExitOK {
		t.Fatalf("asset url text: code=%d stderr=%s", code, errb.String())
	}
	if got := strings.TrimSpace(out.String()); got != wantURL {
		t.Fatalf("text output = %q, want %q", got, wantURL)
	}
	mu.Lock()
	n := len(puts)
	mu.Unlock()
	if n != 1 {
		t.Fatalf("second call re-uploaded (%d puts)", n)
	}

	// importing a .srt file keeps the SRT MIME (not text/plain), so its URL ends in .srt
	srtPath := filepath.Join(t.TempDir(), "imported.srt")
	if err := os.WriteFile(srtPath, srt, 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"asset", "add", srtPath, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("asset add srt: code=%d err=%s", code, errb.String())
	}
	var added struct {
		Asset assets.Asset `json:"asset"`
	}
	if err := json.Unmarshal(out.Bytes(), &added); err != nil {
		t.Fatalf("asset add json: %v\n%s", err, out.String())
	}
	if added.Asset.Mime != assets.MimeSRT || added.Asset.ID != asset.ID {
		t.Fatalf("imported srt asset = %+v", added.Asset)
	}

	// unknown asset
	out.Reset()
	errb.Reset()
	if code := run([]string{"asset", "url", "asset_nope"}, &out, &errb); code != ExitError {
		t.Fatalf("unknown asset: code=%d err=%s", code, errb.String())
	}

	// storage not configured → capability error (exit 6), JSON carries ok:false
	if err := config.Save(&config.Config{}); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"asset", "url", asset.ID, "--json"}, &out, &errb); code != ExitCapability {
		t.Fatalf("unconfigured: code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), `"ok": false`) || !strings.Contains(out.String(), "object storage is not configured") {
		t.Fatalf("unconfigured payload = %s", out.String())
	}
}
