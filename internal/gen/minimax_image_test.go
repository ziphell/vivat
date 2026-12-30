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

// MiniMax H3-Image edits (minimax-image) declare purpose=image_generation_input
// uploads and reference them as mm_file://{file_id} in images[].image_url.
func TestMiniMaxH3ImageEditUpload(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	out := []byte("\x89PNG\r\n\x1a\nminimax-image-out")
	var mu sync.Mutex
	var uploadCalls int
	var purpose, upName string
	var upBytes []byte
	var createPath string
	var createBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/files/upload":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			f, hdr, err := r.FormFile("file")
			if err != nil {
				http.Error(w, "no file: "+err.Error(), 400)
				return
			}
			data, _ := io.ReadAll(f)
			mu.Lock()
			uploadCalls++
			purpose = r.FormValue("purpose")
			upName = hdr.Filename
			upBytes = data
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"file":{"file_id":555444,"purpose":"image_generation_input"},"base_resp":{"status_code":0,"status_msg":"success"}}`))
		case r.Method == http.MethodPost && (r.URL.Path == "/v1/images/edits" || r.URL.Path == "/v1/images/generations"):
			mu.Lock()
			createPath = r.URL.Path
			mu.Unlock()
			_ = json.NewDecoder(r.Body).Decode(&createBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"url":"http://` + r.Host + `/files/out.png"}],"base_resp":{"status_code":0,"status_msg":"success"}}`))
		case r.URL.Path == "/files/out.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(out)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"mmi": {Protocol: "minimax-image", APIKey: "k", BaseURL: srv.URL, Models: []string{"MiniMax-H3-Image"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	newReq := func() Request {
		return Request{
			Capability:  protocol.CapabilityImage,
			ProviderID:  "mmi",
			Model:       "MiniMax-H3-Image",
			Prompt:      "make it red",
			AspectRatio: "1:1",
			Timeout:     20 * time.Second,
			Images: []protocol.MediaReference{{
				Kind: "image", MIMEType: "image/png", Name: "ref.png",
				DataURL: EncodeDataURL("image/png", pngBytes),
			}},
		}
	}
	res, err := Run(context.Background(), cfg, newReq())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded || len(res.Assets) != 1 {
		t.Fatalf("result = %+v", res)
	}
	mu.Lock()
	calls, p, n, ub, path := uploadCalls, purpose, upName, string(upBytes), createPath
	body := createBody
	mu.Unlock()
	if calls != 1 || p != "image_generation_input" || n != "ref.png" || ub != string(pngBytes) {
		t.Fatalf("upload: calls=%d purpose=%q name=%q bytes=%d", calls, p, n, len(ub))
	}
	if path != "/v1/images/edits" {
		t.Fatalf("create path = %q, want /v1/images/edits", path)
	}
	images, _ := body["images"].([]any)
	if len(images) != 1 {
		t.Fatalf("create images = %v", body["images"])
	}
	first, _ := images[0].(map[string]any)
	if first["image_url"] != "mm_file://555444" {
		t.Fatalf("images[0].image_url = %v, want mm_file://555444", first["image_url"])
	}
	if bodyStr, _ := json.Marshal(body); strings.Contains(string(bodyStr), "data:image") {
		t.Fatalf("create body leaked a data URL: %s", bodyStr)
	}
	// second run reuses the cached upload id
	if _, err := Run(context.Background(), cfg, newReq()); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if uploadCalls != 1 {
		t.Fatalf("second run uploaded again (%d uploads)", uploadCalls)
	}
}
