package gen

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// volcengine-image-seg (CVProcess via the API key gateway): one synchronous
// POST /api/common/v3/process with req_key=saliency_seg; the transparent BGRA
// result comes back base64-encoded and is stored as a normal image asset.
func TestVolcengineImageSegCutoutEndToEnd(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	out := []byte("\x89PNG\r\n\x1a\ncutout-alpha")
	var gotPath, gotAuth string
	var gotBody map[string]any
	failNext := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		if failNext {
			_, _ = w.Write([]byte(`{"code":61003,"data":null,"message":"Invalid Input Image: Image do not contain segment object","status":61003}`))
			return
		}
		_, _ = fmt.Fprintf(w, `{"code":10000,"data":{"algorithm_base_resp":{"status_code":0,"status_message":"Success"},"binary_data_base64":[%q]},"message":"Success","request_id":"req-1","status":10000}`, base64.StdEncoding.EncodeToString(out))
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"volc-seg": {Protocol: "volcengine-image-seg", APIKey: "cv-key", BaseURL: srv.URL, Models: []string{"saliency_seg", "entity_seg"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	req := Request{
		Capability: protocol.CapabilityImage,
		ProviderID: "volc-seg",
		Model:      "saliency_seg",
		Timeout:    20 * time.Second,
		Images: []protocol.MediaReference{{
			Kind: "image", MIMEType: "image/png", Name: "photo.png",
			DataURL: EncodeDataURL("image/png", pngBytes),
		}},
		ProviderOptions: map[string]map[string]any{
			"volcengine-image-seg": {"refine_mask": 2},
		},
	}

	dryReq := req
	dryReq.DryRun = true
	dryRes, err := Run(context.Background(), cfg, dryReq)
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if dryRes.Plan.URL != srv.URL+"/api/common/v3/process" {
		t.Fatalf("dry-run URL = %q", dryRes.Plan.URL)
	}
	if dryRes.Plan.MediaTransports["image"] != protocol.MediaTransportInline {
		t.Fatalf("transports = %v", dryRes.Plan.MediaTransports)
	}

	res, err := Run(context.Background(), cfg, req)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded || len(res.Assets) != 1 || res.Assets[0].MediaType != "image" {
		t.Fatalf("result = %+v", res)
	}
	if gotPath != "/api/common/v3/process" || gotAuth != "Bearer cv-key" {
		t.Fatalf("request = %s auth=%q", gotPath, gotAuth)
	}
	if gotBody["req_key"] != "saliency_seg" {
		t.Fatalf("req_key = %#v", gotBody["req_key"])
	}
	if payload, _ := gotBody["binary_data_base64"].([]any); len(payload) != 1 || payload[0] != base64.StdEncoding.EncodeToString(pngBytes) {
		t.Fatalf("binary_data_base64 = %#v", gotBody["binary_data_base64"])
	}
	if gotBody["only_mask"] != float64(3) || gotBody["refine_mask"] != float64(2) {
		t.Fatalf("only_mask=%#v refine_mask=%#v", gotBody["only_mask"], gotBody["refine_mask"])
	}
	if bodyStr, _ := json.Marshal(gotBody); strings.Contains(string(bodyStr), "data:image") {
		t.Fatalf("request body leaked a data URL: %s", bodyStr)
	}
	store := assets.NewStore(config.Home())
	data, err := store.Read(res.Assets[0].ID)
	if err != nil || string(data) != string(out) {
		t.Fatalf("stored asset bytes mismatch: %v", err)
	}

	failNext = true
	if _, err := Run(context.Background(), cfg, req); err == nil || !strings.Contains(err.Error(), "Invalid Input Image") {
		t.Fatalf("upstream business failure error = %v", err)
	}
}
