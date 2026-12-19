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

// minimax-video (MiniMax H3) declares a native upload: POST /v1/files/upload
// (multipart purpose=video_generation_input + file) → file.file_id, referenced
// in /v2/video_generation content as mm_file://{file_id}. With no object
// storage configured, an image reference must take that path.
func TestMiniMaxH3NativeFileUpload(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	mp4 := []byte("\x00\x00\x00\x18ftypmp42minimax-out")
	var mu sync.Mutex
	var uploadCalls int
	var purpose, uploadName string
	var uploaded []byte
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
				http.Error(w, "no file part: "+err.Error(), 400)
				return
			}
			data, _ := io.ReadAll(f)
			mu.Lock()
			uploadCalls++
			purpose = r.FormValue("purpose")
			uploadName = hdr.Filename
			uploaded = data
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"file":{"file_id":987654321,"bytes":123,"purpose":"video_generation_input","filename":"ref.png"},"base_resp":{"status_code":0,"status_msg":"success"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v2/video_generation":
			_ = json.NewDecoder(r.Body).Decode(&createBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"task":{"id":"task-77","status":"pending"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v2/query/video_generation/task-77":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"task":{"id":"task-77","status":"succeeded","content":{"url":"http://` + r.Host + `/files/out.mp4"}}}`))
		case r.URL.Path == "/files/out.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(mp4)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"mm": {Protocol: "minimax-video", APIKey: "k", BaseURL: srv.URL, Models: []string{"MiniMax-H3"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	req := Request{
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

	// dry-run: protocol default for all kinds is native upload; nothing is sent
	dryReq := req
	dryReq.DryRun = true
	dryRes, err := Run(context.Background(), cfg, dryReq)
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if dryRes.Plan.MediaTransports["image"] != protocol.MediaTransportUpload || dryRes.Plan.MediaTransports["video"] != protocol.MediaTransportUpload || dryRes.Plan.MediaTransports["audio"] != protocol.MediaTransportUpload {
		t.Fatalf("transports = %v", dryRes.Plan.MediaTransports)
	}
	joined := strings.Join(dryRes.Plan.Notes, " | ")
	if !strings.Contains(joined, "native upload") || !strings.Contains(joined, "POST /v1/files/upload") {
		t.Fatalf("dry-run notes = %v", dryRes.Plan.Notes)
	}
	if uploadCalls != 0 {
		t.Fatalf("dry-run uploaded %d times", uploadCalls)
	}

	res, err := Run(context.Background(), cfg, req)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded || len(res.Assets) != 1 || res.Assets[0].MediaType != "video" {
		t.Fatalf("result = %+v", res)
	}
	mu.Lock()
	calls, gotPurpose, gotName, gotBytes := uploadCalls, purpose, uploadName, string(uploaded)
	mu.Unlock()
	if calls != 1 {
		t.Fatalf("upload calls = %d, want 1", calls)
	}
	if gotPurpose != "video_generation_input" {
		t.Fatalf("upload purpose = %q", gotPurpose)
	}
	if gotName != "ref.png" {
		t.Fatalf("upload filename = %q", gotName)
	}
	if gotBytes != string(pngBytes) {
		t.Fatalf("uploaded bytes differ from the inline reference")
	}
	// create body: text block + image_url block whose url is mm_file://{file_id}
	content, _ := createBody["content"].([]any)
	if len(content) != 2 {
		t.Fatalf("content blocks = %v", createBody["content"])
	}
	imgBlock, _ := content[1].(map[string]any)
	imgURL, _ := imgBlock["image_url"].(map[string]any)
	if imgBlock["type"] != "image_url" || imgURL["url"] != "mm_file://987654321" {
		t.Fatalf("image block = %v", imgBlock)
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
