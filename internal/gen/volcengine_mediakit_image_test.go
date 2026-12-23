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

// volcengine-mediakit-image (AI MediaKit remove-image-background): a local
// image goes through the two-request MediaKit local upload flow
// (request-media-upload-url → PUT), then the synchronous remove-image-background
// tool receives mediakit://file_id and returns an ephemeral image URL.
func TestMediaKitImageCutoutEndToEnd(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	out := []byte("\x89PNG\r\n\x1a\nmk-cutout")
	var mu sync.Mutex
	var ticketCalls, putCalls, createCalls int
	var gotAuth string
	var gotUpload []byte
	var createBody map[string]any
	failNext := false
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tools-sync/request-media-upload-url":
			mu.Lock()
			ticketCalls++
			gotAuth = r.Header.Get("Authorization")
			mu.Unlock()
			_, _ = w.Write([]byte(`{"success":true,"task_id":"t1","task_type":"request-media-upload-url","result":{"file_id":"file-123","method":"PUT","upload_headers":[{"key":"X-Mk-Token","value":"ok"}],"upload_url":"` + srv.URL + `/put/file-123"},"request_id":"r1"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/put/file-123":
			mu.Lock()
			putCalls++
			mu.Unlock()
			data, _ := io.ReadAll(r.Body)
			mu.Lock()
			gotUpload = data
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tools-sync/remove-image-background":
			mu.Lock()
			createCalls++
			mu.Unlock()
			_ = json.NewDecoder(r.Body).Decode(&createBody)
			if failNext {
				_, _ = w.Write([]byte(`{"success":false,"request_id":"r2","error":{"code":"InvalidParameter","message":"The parameter scene is invalid.","type":"BadRequest"}}`))
				return
			}
			_, _ = fmt.Fprintf(w, `{"success":true,"task_id":"amk-tool-1","task_type":"remove-image-background","result":{"image_url":"%s/files/out.png","image_size":%d,"image_width":64,"image_height":64,"image_format":"png"},"request_id":"r3"}`, srv.URL, len(out))
		case r.URL.Path == "/files/out.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(out)
		default:
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"mk-cutout": {Protocol: "volcengine-mediakit-image", APIKey: "mk-key", BaseURL: srv.URL, Models: []string{"remove-image-background"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	req := Request{
		Capability: protocol.CapabilityImage,
		ProviderID: "mk-cutout",
		Model:      "remove-image-background",
		Timeout:    20 * time.Second,
		Images: []protocol.MediaReference{{
			Kind: "image", MIMEType: "image/png", Name: "photo.png",
			DataURL: EncodeDataURL("image/png", pngBytes),
		}},
		ProviderOptions: map[string]map[string]any{
			"volcengine-mediakit-remove-image-background": {
				"scene": "human", "need_contour": true, "contour_size": 5, "need_crop_background": true,
			},
		},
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
	if joined := strings.Join(dryRes.Plan.Notes, " | "); !strings.Contains(joined, "mediakit-upload") {
		t.Fatalf("dry-run notes = %v", dryRes.Plan.Notes)
	}
	if dryRes.Plan.URL != srv.URL+"/api/v1/tools-sync/remove-image-background" {
		t.Fatalf("dry-run URL = %q", dryRes.Plan.URL)
	}

	res, err := Run(context.Background(), cfg, req)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded || len(res.Assets) != 1 || res.Assets[0].MediaType != "image" {
		t.Fatalf("result = %+v", res)
	}
	mu.Lock()
	tickets, puts, creates, auth, upload := ticketCalls, putCalls, createCalls, gotAuth, append([]byte(nil), gotUpload...)
	mu.Unlock()
	if tickets != 1 || puts != 1 || creates != 1 {
		t.Fatalf("calls ticket=%d put=%d create=%d", tickets, puts, creates)
	}
	if auth != "Bearer mk-key" {
		t.Fatalf("auth = %q", auth)
	}
	if string(upload) != string(pngBytes) {
		t.Fatalf("uploaded bytes mismatch")
	}
	if createBody["image_url"] != "mediakit://file-123" {
		t.Fatalf("image_url = %#v", createBody["image_url"])
	}
	if createBody["scene"] != "human" || createBody["need_contour"] != true || createBody["need_crop_background"] != true || createBody["contour_size"] != float64(5) || createBody["contour_color"] != "#FFFFFF" || createBody["output_format"] != "png" {
		t.Fatalf("create body = %#v", createBody)
	}
	store := assets.NewStore(config.Home())
	data, err := store.Read(res.Assets[0].ID)
	if err != nil || string(data) != string(out) {
		t.Fatalf("stored asset bytes mismatch: %v", err)
	}

	failNext = true
	if _, err := Run(context.Background(), cfg, req); err == nil || !strings.Contains(err.Error(), "The parameter scene is invalid.") {
		t.Fatalf("business failure error = %v", err)
	}
}
