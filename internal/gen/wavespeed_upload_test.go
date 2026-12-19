package gen

import (
	"context"
	"encoding/json"
	"fmt"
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

// image-tools (WaveSpeedAI) now declares a native upload: the legacy
// multipart endpoint POST /api/v3/media/upload/binary answers
// data.download_url, which is exactly the URL the model input takes. With no
// object storage configured, an image reference must take that path.
func TestWaveSpeedNativeUpload(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	out := []byte("\x89PNG\r\n\x1a\nremovebg-out")
	var mu sync.Mutex
	var uploadCalls int
	var uploaded []byte
	var uploadName string
	var createBody map[string]any
	var dataURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/media/upload/binary":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			f, hdr, err := r.FormFile("file")
			if err != nil {
				http.Error(w, "no file part: "+err.Error(), 400)
				return
			}
			data, _ := io.ReadAll(f)
			mu.Lock()
			uploadCalls++
			uploaded = data
			uploadName = hdr.Filename
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"code":200,"message":"success","data":{"type":"image","download_url":%q,"filename":"up1.png","size":%d}}`, dataURL, len(data))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/bria/remove-background":
			_ = json.NewDecoder(r.Body).Decode(&createBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":200,"data":{"id":"pred-1","status":"processing"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v3/predictions/pred-1/result":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":200,"data":{"id":"pred-1","status":"completed","outputs":["http://` + r.Host + `/files/out.png"]}}`))
		case r.URL.Path == "/files/out.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(out)
		default:
			t.Logf("unexpected request: %s %s", r.Method, r.URL.Path)
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, 404)
		}
	}))
	defer srv.Close()
	dataURL = srv.URL + "/media/images/up1.png"

	cfg := &config.Config{Providers: map[string]config.Provider{
		"ws": {Protocol: "image-tools-remove-background", APIKey: "k", BaseURL: srv.URL + "/api/v3", Models: []string{"bria/remove-background"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	req := Request{
		Capability:   protocol.CapabilityImage,
		ProviderID:   "ws",
		Model:        "bria/remove-background",
		PollInterval: 10 * time.Millisecond,
		Timeout:      20 * time.Second,
		Images: []protocol.MediaReference{{
			Kind: "image", MIMEType: "image/png", Name: "ref.png",
			DataURL: EncodeDataURL("image/png", pngBytes),
		}},
	}

	dryReq := req
	dryReq.DryRun = true
	dryRes, err := Run(context.Background(), cfg, dryReq)
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if dryRes.Plan.MediaTransports["image"] != protocol.MediaTransportUpload {
		t.Fatalf("transports = %v", dryRes.Plan.MediaTransports)
	}
	if joined := strings.Join(dryRes.Plan.Notes, " | "); !strings.Contains(joined, "POST /media/upload/binary") {
		t.Fatalf("dry-run notes = %v", dryRes.Plan.Notes)
	}
	if uploadCalls != 0 {
		t.Fatalf("dry-run uploaded %d times", uploadCalls)
	}

	res, err := Run(context.Background(), cfg, req)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded || len(res.Assets) != 1 || res.Assets[0].MediaType != "image" {
		t.Fatalf("result = %+v", res)
	}
	mu.Lock()
	calls, gotBytes, gotName := uploadCalls, string(uploaded), uploadName
	mu.Unlock()
	if calls != 1 || gotBytes != string(pngBytes) || gotName != "ref.png" {
		t.Fatalf("upload: calls=%d name=%q bytes=%d", calls, gotName, len(gotBytes))
	}
	if createBody["image"] != dataURL {
		t.Fatalf("create body image = %v, want %s", createBody["image"], dataURL)
	}
	if bodyStr, _ := json.Marshal(createBody); strings.Contains(string(bodyStr), "data:image") {
		t.Fatalf("create body leaked a data URL: %s", bodyStr)
	}
	store := assets.NewStore(config.Home())
	data, err := store.Read(res.Assets[0].ID)
	if err != nil || string(data) != string(out) {
		t.Fatalf("stored asset bytes mismatch: %v", err)
	}
}
