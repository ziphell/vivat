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

// volcengine-mediakit-matte-greenscreen-video: local video upload (mediakit-upload
// flow) → async matte task → poll completed → transient video_url downloaded and
// stored as a video asset.
func TestMediaKitVideoMattingEndToEnd(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	source := []byte("\x00\x00\x00\x18ftypmp42source-video")
	out := []byte("\x1aE\xdf\xa3webm-matted")
	var mu sync.Mutex
	var ticketCalls, putCalls, createCalls, pollCalls int
	var gotAuth string
	var gotUpload []byte
	var createBody map[string]any
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tools-sync/request-media-upload-url":
			mu.Lock()
			ticketCalls++
			gotAuth = r.Header.Get("Authorization")
			mu.Unlock()
			_, _ = w.Write([]byte(`{"success":true,"task_id":"t1","task_type":"request-media-upload-url","result":{"file_id":"file-v1","method":"PUT","upload_headers":[{"key":"X-Mk-Token","value":"ok"}],"upload_url":"` + srv.URL + `/put/file-v1"},"request_id":"r1"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/put/file-v1":
			mu.Lock()
			putCalls++
			mu.Unlock()
			data, _ := io.ReadAll(r.Body)
			mu.Lock()
			gotUpload = data
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tools/matte-greenscreen-video":
			mu.Lock()
			createCalls++
			mu.Unlock()
			_ = json.NewDecoder(r.Body).Decode(&createBody)
			_, _ = w.Write([]byte(`{"success":true,"task_id":"amk-tool-matte-greenscreen-video-9","request_id":"r2"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/tasks/amk-tool-matte-greenscreen-video-9":
			mu.Lock()
			pollCalls++
			mu.Unlock()
			_, _ = fmt.Fprintf(w, `{"success":true,"task_id":"amk-tool-matte-greenscreen-video-9","task_type":"matte-greenscreen-video","status":"completed","result":{"video_url":"%s/files/matted.webm","resolution":"1080p","duration":12.5,"expires_at":1785494704}}`, srv.URL)
		case r.URL.Path == "/files/matted.webm":
			w.Header().Set("Content-Type", "video/webm")
			_, _ = w.Write(out)
		default:
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"mk-video": {
			Protocol: "volcengine-mediakit-matte-greenscreen-video", APIKey: "mk-key", BaseURL: srv.URL,
			Models: []string{"matte-greenscreen-video"},
		},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	req := Request{
		Capability:   protocol.CapabilityVideo,
		ProviderID:   "mk-video",
		Model:        "matte-greenscreen-video",
		Timeout:      20 * time.Second,
		PollInterval: 5 * time.Millisecond,
		Videos: []protocol.MediaReference{{
			Kind: "video", MIMEType: "video/mp4", Name: "green.mp4",
			DataURL: EncodeDataURL("video/mp4", source),
		}},
		ProviderOptions: map[string]map[string]any{
			"volcengine-mediakit-matte-greenscreen-video": {"format": "MOV"},
		},
	}

	dryReq := req
	dryReq.DryRun = true
	dryRes, err := Run(context.Background(), cfg, dryReq)
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if dryRes.Plan.MediaTransports["video"] != protocol.MediaTransportUpload || dryRes.Plan.URL != srv.URL+"/api/v1/tools/matte-greenscreen-video" {
		t.Fatalf("dry-run plan = %#v", dryRes.Plan)
	}
	if joined := strings.Join(dryRes.Plan.Notes, " | "); !strings.Contains(joined, "mediakit-upload") {
		t.Fatalf("dry-run notes = %v", dryRes.Plan.Notes)
	}

	res, err := Run(context.Background(), cfg, req)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded || len(res.Assets) != 1 || res.Assets[0].MediaType != "video" {
		t.Fatalf("result = %+v", res)
	}
	mu.Lock()
	tickets, puts, creates, polls, auth, upload := ticketCalls, putCalls, createCalls, pollCalls, gotAuth, append([]byte(nil), gotUpload...)
	mu.Unlock()
	if tickets != 1 || puts != 1 || creates != 1 || polls < 1 {
		t.Fatalf("calls ticket=%d put=%d create=%d poll=%d", tickets, puts, creates, polls)
	}
	if auth != "Bearer mk-key" || string(upload) != string(source) {
		t.Fatalf("upload auth=%q bytes=%d", auth, len(upload))
	}
	if createBody["video_url"] != "mediakit://file-v1" || createBody["format"] != "MOV" {
		t.Fatalf("create body = %#v", createBody)
	}
	for _, key := range []string{"background_color", "media_output_destination"} {
		if _, ok := createBody[key]; ok {
			t.Fatalf("create body leaked %s: %#v", key, createBody)
		}
	}
	store := assets.NewStore(config.Home())
	data, err := store.Read(res.Assets[0].ID)
	if err != nil || string(data) != string(out) {
		t.Fatalf("stored asset bytes mismatch: %v", err)
	}
}
