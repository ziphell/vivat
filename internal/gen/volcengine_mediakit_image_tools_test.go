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

// volcengine-mediakit-erase-image with two local images: source + mask both go
// through mediakit-upload; the sync erase-image request receives
// image_url=mediakit://file-1 and mask_url=mediakit://file-2 for
// standard_scene=selected_area_erase, then the result image_url is stored.
func TestMediaKitEraseImageTwoImagesEndToEnd(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	source := []byte("\x89PNG\r\n\x1a\nsource")
	mask := []byte("\x89PNG\r\n\x1a\nmask")
	out := []byte("\x89PNG\r\n\x1a\nerased")
	var mu sync.Mutex
	var ticketCalls, putCalls, createCalls int
	var createBody map[string]any
	var uploaded [][]byte
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tools-sync/request-media-upload-url":
			mu.Lock()
			ticketCalls++
			n := ticketCalls
			mu.Unlock()
			_, _ = fmt.Fprintf(w, `{"success":true,"task_id":"t%d","task_type":"request-media-upload-url","result":{"file_id":"file-%d","method":"PUT","upload_headers":[{"key":"X-Mk-Token","value":"ok"}],"upload_url":"%s/put/file-%d"},"request_id":"r"}`, n, n, srv.URL, n)
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/put/file-"):
			mu.Lock()
			putCalls++
			mu.Unlock()
			data, _ := io.ReadAll(r.Body)
			mu.Lock()
			uploaded = append(uploaded, data)
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tools-sync/erase-image":
			mu.Lock()
			createCalls++
			mu.Unlock()
			_ = json.NewDecoder(r.Body).Decode(&createBody)
			_, _ = fmt.Fprintf(w, `{"success":true,"task_id":"amk-tool-erase-image-1","task_type":"erase-image","result":{"image_url":"%s/files/out.png","image_size":%d,"image_width":64,"image_height":64,"image_format":"png"},"request_id":"r"}`, srv.URL, len(out))
		case r.URL.Path == "/files/out.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(out)
		default:
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"mk-erase": {Protocol: "volcengine-mediakit-erase-image", APIKey: "mk-key", BaseURL: srv.URL, Models: []string{"erase-image"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	req := Request{
		Capability: protocol.CapabilityImage,
		ProviderID: "mk-erase",
		Model:      "erase-image",
		Timeout:    20 * time.Second,
		Images: []protocol.MediaReference{
			{Kind: "image", MIMEType: "image/png", Name: "poster.png", DataURL: EncodeDataURL("image/png", source)},
			{Kind: "image", MIMEType: "image/png", Name: "mask.png", DataURL: EncodeDataURL("image/png", mask)},
		},
		ProviderOptions: map[string]map[string]any{
			"volcengine-mediakit-erase-image": {
				"standard_scene": "selected_area_erase",
				"selected_area":  map[string]any{"top_left_x": 0.1, "top_left_y": 0.1, "bottom_right_x": 0.4, "bottom_right_y": 0.3},
			},
		},
	}
	res, err := Run(context.Background(), cfg, req)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded || len(res.Assets) != 1 {
		t.Fatalf("result = %+v", res)
	}
	mu.Lock()
	tickets, puts, creates := ticketCalls, putCalls, createCalls
	uploads := append([][]byte(nil), uploaded...)
	mu.Unlock()
	if tickets != 2 || puts != 2 || creates != 1 {
		t.Fatalf("calls ticket=%d put=%d create=%d", tickets, puts, creates)
	}
	if len(uploads) != 2 || string(uploads[0]) != string(source) || string(uploads[1]) != string(mask) {
		t.Fatalf("uploaded bytes mismatch: %d uploads", len(uploads))
	}
	if createBody["image_url"] != "mediakit://file-1" || createBody["mask_url"] != "mediakit://file-2" {
		t.Fatalf("create media = %#v", createBody)
	}
	if createBody["standard_scene"] != "selected_area_erase" || createBody["tool_version"] != "standard" || createBody["output_format"] != "webp" {
		t.Fatalf("create body = %#v", createBody)
	}
	area, _ := createBody["selected_area"].(map[string]any)
	if area["top_left_x"] != 0.1 || area["bottom_right_y"] != 0.3 {
		t.Fatalf("selected_area = %#v", createBody["selected_area"])
	}
	store := assets.NewStore(config.Home())
	data, err := store.Read(res.Assets[0].ID)
	if err != nil || string(data) != string(out) {
		t.Fatalf("stored asset bytes mismatch: %v", err)
	}
}
