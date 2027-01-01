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

// dashscope-wan-video requires public media URLs and declares no native upload, so the
// protocol default for images is "url". Pinning the provider to inline/base64
// must skip object storage entirely.
func TestTransportOverrideInlineSkipsObjectStorage(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := publicVideoConfig()
	p := cfg.Providers["fake"]
	p.Transport = map[string]string{"image": "base64"}
	cfg.Providers["fake"] = p

	res, err := Run(context.Background(), cfg, publicVideoRequest(true))
	if err != nil {
		t.Fatalf("dry-run with inline override: %v", err)
	}
	if res.Plan == nil || res.Plan.MediaTransports["image"] != protocol.MediaTransportInline {
		t.Fatalf("transports = %+v", res.Plan)
	}
	for _, note := range res.Plan.Notes {
		if strings.Contains(note, "object storage") {
			t.Fatalf("inline override should not mention object storage: %v", res.Plan.Notes)
		}
	}

	// A real run with the inline override never asks for object storage; it
	// fails at the (unreachable) provider instead.
	_, err = Run(context.Background(), cfg, publicVideoRequest(false))
	if err == nil {
		t.Fatal("expected provider connection error")
	}
	if strings.Contains(err.Error(), "object storage") {
		t.Fatalf("inline override still demanded object storage: %v", err)
	}
}

func TestTransportOverrideUploadNeedsDeclaration(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := publicVideoConfig()
	p := cfg.Providers["fake"]
	p.Transport = map[string]string{"video": "native"}
	cfg.Providers["fake"] = p
	req := publicVideoRequest(true)
	req.Capability = protocol.CapabilityVideo
	_, err := Run(context.Background(), cfg, req)
	if err == nil || !strings.Contains(err.Error(), "transport.video=upload") || !strings.Contains(err.Error(), "declares no native upload") {
		t.Fatalf("err = %v", err)
	}
}

// The seedance-mini1 protocol declares a native upload for images
// (ManifestUpload): POST /v1/uploads/images (multipart) → response.data[0].url,
// and its create template references media.uploadId. With no object storage
// configured at all, an inline image reference must go through that upload and
// the create body must carry the upload id — not a data URL.
func TestNativeUploadReplacesObjectStorage(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	mp4 := []byte("\x00\x00\x00\x18ftypmp42fake-video-bytes")
	var mu sync.Mutex
	var uploadCalls int
	var uploaded []byte
	var createBody map[string]any
	uploadURL := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/uploads/images":
			// multipart with a file part "image"
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			f, _, err := r.FormFile("image")
			if err != nil {
				http.Error(w, "no image part: "+err.Error(), 400)
				return
			}
			data, _ := io.ReadAll(f)
			mu.Lock()
			uploadCalls++
			uploaded = data
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"url":"` + uploadURL + `"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/videos":
			_ = json.NewDecoder(r.Body).Decode(&createBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"task-1","status":"queued"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/videos/task-1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"succeeded","url":"http://` + r.Host + `/files/out.mp4"}`))
		case r.URL.Path == "/files/out.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(mp4)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	uploadURL = srv.URL + "/uploads/up1.png"

	// No storage configured: native upload must be enough.
	cfg := &config.Config{Providers: map[string]config.Provider{
		"sd": {Protocol: "seedance-mini1", APIKey: "k", BaseURL: srv.URL, Models: []string{"seedance-mini-1"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	req := Request{
		Capability:   protocol.CapabilityVideo,
		ProviderID:   "sd",
		Model:        "seedance-mini-1",
		Prompt:       "a cat",
		Duration:     5,
		PollInterval: 10 * time.Millisecond,
		Timeout:      20 * time.Second,
		Images: []protocol.MediaReference{{
			Kind: "image", MIMEType: "image/png", Name: "ref.png",
			DataURL: EncodeDataURL("image/png", pngBytes),
		}},
	}

	// Dry-run first: transports are visible and no upload happens.
	dryReq := req
	dryReq.DryRun = true
	dryRes, err := Run(context.Background(), cfg, dryReq)
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if dryRes.Plan == nil || dryRes.Plan.MediaTransports["image"] != protocol.MediaTransportUpload || dryRes.Plan.MediaTransports["video"] != protocol.MediaTransportInline {
		t.Fatalf("transports = %+v", dryRes.Plan)
	}
	joined := strings.Join(dryRes.Plan.Notes, " | ")
	if !strings.Contains(joined, "native upload") || !strings.Contains(joined, "POST /v1/uploads/images") {
		t.Fatalf("dry-run notes = %v", dryRes.Plan.Notes)
	}
	if uploadCalls != 0 {
		t.Fatalf("dry-run must not upload, got %d upload calls", uploadCalls)
	}

	res, err := Run(context.Background(), cfg, req)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded || len(res.Assets) != 1 || res.Assets[0].MediaType != "video" {
		t.Fatalf("result = %+v", res)
	}
	mu.Lock()
	calls, bytes := uploadCalls, string(uploaded)
	mu.Unlock()
	if calls != 1 {
		t.Fatalf("upload calls = %d, want 1", calls)
	}
	if bytes != string(pngBytes) {
		t.Fatalf("uploaded bytes differ from the inline reference (%d vs %d)", len(bytes), len(pngBytes))
	}
	refs, _ := createBody["reference_images"].([]any)
	if len(refs) != 1 || refs[0] != uploadURL {
		t.Fatalf("create reference_images = %v (want the upload id %s)", createBody["reference_images"], uploadURL)
	}
	if bodyStr, _ := json.Marshal(createBody); strings.Contains(string(bodyStr), "data:image") {
		t.Fatalf("create body leaked a data URL: %s", bodyStr)
	}
	store := assets.NewStore(config.Home())
	data, err := store.Read(res.Assets[0].ID)
	if err != nil || string(data) != string(mp4) {
		t.Fatalf("stored asset bytes mismatch: %v", err)
	}
}
