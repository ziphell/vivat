package gen

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func createImageURL(t *testing.T, body map[string]any) string {
	t.Helper()
	content, _ := body["content"].([]any)
	if len(content) < 2 {
		t.Fatalf("create content = %v", body["content"])
	}
	block, _ := content[1].(map[string]any)
	img, _ := block["image_url"].(map[string]any)
	url, _ := img["url"].(string)
	return url
}

// The same asset generated twice with the same credential must upload once:
// the cached provider media id (mm_file://<file_id>) is reused. Rotating the
// API key changes the tenant scope, so the next generation must upload again
// (a file id from the old credential is never sent with the new one).
func TestMiniMaxH3ReusesUploadedFileIDPerCredential(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	mp4 := []byte("\x00\x00\x00\x18ftypmp42cache")
	var mu sync.Mutex
	uploadCalls := 0
	var createBodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/files/upload":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			if _, _, err := r.FormFile("file"); err != nil {
				http.Error(w, "no file: "+err.Error(), 400)
				return
			}
			mu.Lock()
			uploadCalls++
			call := uploadCalls
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"file":{"file_id":%d,"purpose":"video_generation_input"},"base_resp":{"status_code":0,"status_msg":"success"}}`, 1000+call)
		case r.Method == http.MethodPost && r.URL.Path == "/v2/video_generation":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			createBodies = append(createBodies, body)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"task":{"id":"task-1","status":"pending"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v2/query/video_generation/task-1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"task":{"id":"task-1","status":"succeeded","content":{"url":"http://` + r.Host + `/files/out.mp4"}}}`))
		case r.URL.Path == "/files/out.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(mp4)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"mm": {Protocol: "minimax-video", APIKey: "key-one", BaseURL: srv.URL, Models: []string{"MiniMax-H3"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	newReq := func() Request {
		return Request{
			Capability:   protocol.CapabilityVideo,
			ProviderID:   "mm",
			Model:        "MiniMax-H3",
			Prompt:       "a cat",
			Duration:     6,
			PollInterval: 10 * time.Millisecond,
			Timeout:      20 * time.Second,
			Images: []protocol.MediaReference{{
				Kind: "image", MIMEType: "image/png", Name: "ref.png",
				DataURL: EncodeDataURL("image/png", pngBytes),
			}},
		}
	}
	run := func() {
		t.Helper()
		if res, err := Run(context.Background(), cfg, newReq()); err != nil || res.Status != protocol.StatusSucceeded {
			t.Fatalf("run: %v %+v", err, res)
		}
	}
	uploadCount := func() int {
		mu.Lock()
		defer mu.Unlock()
		return uploadCalls
	}
	lastURL := func() string {
		mu.Lock()
		defer mu.Unlock()
		return createImageURL(t, createBodies[len(createBodies)-1])
	}
	scopeFiles := func() []string {
		entries, _ := os.ReadDir(filepath.Join(config.Home(), "remote"))
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".json") {
				names = append(names, e.Name())
			}
		}
		return names
	}

	run()
	if got := uploadCount(); got != 1 {
		t.Fatalf("first run uploads = %d, want 1", got)
	}
	if got := lastURL(); got != "mm_file://1001" {
		t.Fatalf("first create url = %q", got)
	}

	// same credential, same asset → cached id reused, no second upload
	run()
	if got := uploadCount(); got != 1 {
		t.Fatalf("second run uploads = %d, want 1 (cache hit)", got)
	}
	if got := lastURL(); got != "mm_file://1001" {
		t.Fatalf("second create url = %q, want cached mm_file://1001", got)
	}
	if files := scopeFiles(); len(files) != 1 {
		t.Fatalf("scope files = %v, want 1", files)
	}
	// the cache files never contain the raw key
	rawFiles, _ := os.ReadDir(filepath.Join(config.Home(), "remote"))
	for _, f := range rawFiles {
		raw, _ := os.ReadFile(filepath.Join(config.Home(), "remote", f.Name()))
		if strings.Contains(string(raw), "key-one") || strings.Contains(string(raw), "key-two") {
			t.Fatalf("cache file %s leaked a raw api key", f.Name())
		}
	}

	// rotate the credential: a different tenant scope → fresh upload, new id
	cfg.Providers["mm"] = config.Provider{Protocol: "minimax-video", APIKey: "key-two", BaseURL: srv.URL, Models: []string{"MiniMax-H3"}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	run()
	if got := uploadCount(); got != 2 {
		t.Fatalf("after key rotation uploads = %d, want 2", got)
	}
	if got := lastURL(); got != "mm_file://1002" {
		t.Fatalf("after rotation create url = %q, want mm_file://1002", got)
	}
	if files := scopeFiles(); len(files) != 2 {
		t.Fatalf("scope files after rotation = %v, want 2", files)
	}
	// back to the first credential: its cached id is still there, no upload
	cfg.Providers["mm"] = config.Provider{Protocol: "minimax-video", APIKey: "key-one", BaseURL: srv.URL, Models: []string{"MiniMax-H3"}}
	run()
	if got := uploadCount(); got != 2 {
		t.Fatalf("back to first key uploads = %d, want 2 (first scope still cached)", got)
	}
	if got := lastURL(); got != "mm_file://1001" {
		t.Fatalf("back to first key create url = %q", got)
	}
}
