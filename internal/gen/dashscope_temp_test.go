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

// DashScope (Alibaba Model Studio) temporary storage: the manifest declares
// upload.flow=dashscope-temp (getPolicy → OSS form POST → oss://<key>), pinned
// to the model (perModel). With no object storage configured, an inline image
// reference must go through that flow and the create request must carry the
// oss:// URL plus the X-DashScope-OssResourceResolve header.
func TestDashScopeTempStorageUpload(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	out := []byte("\x89PNG\r\n\x1a\ndashscope-out")
	var mu sync.Mutex
	var policyCalls int
	var policyModel, policyAuth string
	var ossFields map[string]string
	var ossBytes []byte
	var ossName string
	var createBody map[string]any
	var resolveHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/uploads":
			mu.Lock()
			policyCalls++
			policyModel = r.URL.Query().Get("model")
			policyAuth = r.Header.Get("Authorization")
			mu.Unlock()
			if r.URL.Query().Get("action") != "getPolicy" {
				http.Error(w, "missing action=getPolicy", 400)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"upload_dir":"dashscope-instant/abc/2026-12-19/xyz","upload_host":"http://` + r.Host + `/oss-upload","oss_access_key_id":"AKID","signature":"SIG","policy":"POL","x_oss_object_acl":"private","x_oss_forbid_overwrite":"true"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/oss-upload":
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
			ossFields = map[string]string{
				"OSSAccessKeyId":         r.FormValue("OSSAccessKeyId"),
				"Signature":              r.FormValue("Signature"),
				"policy":                 r.FormValue("policy"),
				"x-oss-object-acl":       r.FormValue("x-oss-object-acl"),
				"x-oss-forbid-overwrite": r.FormValue("x-oss-forbid-overwrite"),
				"key":                    r.FormValue("key"),
				"success_action_status":  r.FormValue("success_action_status"),
			}
			ossBytes = data
			ossName = hdr.Filename
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/services/aigc/text2image/image-synthesis":
			mu.Lock()
			resolveHeader = r.Header.Get("X-DashScope-OssResourceResolve")
			mu.Unlock()
			_ = json.NewDecoder(r.Body).Decode(&createBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"output":{"task_id":"ds-1","task_status":"PENDING"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/tasks/ds-1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"output":{"task_id":"ds-1","task_status":"SUCCEEDED","results":[{"url":"http://` + r.Host + `/files/out.png"}]}}`))
		case r.URL.Path == "/files/out.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(out)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"ds": {Protocol: "dashscope-wanx-image", APIKey: "ds-key", BaseURL: srv.URL, Models: []string{"wan2.5-i2v-flash", "wanx-other"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	newReq := func(model string, dry bool) Request {
		return Request{
			Capability:   protocol.CapabilityImage,
			ProviderID:   "ds",
			Model:        model,
			Prompt:       "make it red",
			DryRun:       dry,
			PollInterval: 10 * time.Millisecond,
			Timeout:      20 * time.Second,
			Images: []protocol.MediaReference{{
				Kind: "image", MIMEType: "image/png", Name: "ref.png",
				DataURL: EncodeDataURL("image/png", pngBytes),
			}},
		}
	}

	// dry-run: upload transport + flow note, nothing sent
	dryRes, err := Run(context.Background(), cfg, newReq("wan2.5-i2v-flash", true))
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if dryRes.Plan.MediaTransports["image"] != protocol.MediaTransportUpload {
		t.Fatalf("transports = %v", dryRes.Plan.MediaTransports)
	}
	if joined := strings.Join(dryRes.Plan.Notes, " | "); !strings.Contains(joined, "native upload") || !strings.Contains(joined, "dashscope-temp") {
		t.Fatalf("dry-run notes = %v", dryRes.Plan.Notes)
	}
	if policyCalls != 0 {
		t.Fatalf("dry-run called getPolicy %d times", policyCalls)
	}

	res, err := Run(context.Background(), cfg, newReq("wan2.5-i2v-flash", false))
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded || len(res.Assets) != 1 || res.Assets[0].MediaType != "image" {
		t.Fatalf("result = %+v", res)
	}
	mu.Lock()
	pc, pm, pa := policyCalls, policyModel, policyAuth
	fields, upBytes, upName := ossFields, string(ossBytes), ossName
	body, hdr := createBody, resolveHeader
	mu.Unlock()
	if pc != 1 || pm != "wan2.5-i2v-flash" || pa != "Bearer ds-key" {
		t.Fatalf("getPolicy: calls=%d model=%q auth=%q", pc, pm, pa)
	}
	wantKey := "dashscope-instant/abc/2026-12-19/xyz/ref.png"
	wantFields := map[string]string{
		"OSSAccessKeyId": "AKID", "Signature": "SIG", "policy": "POL",
		"x-oss-object-acl": "private", "x-oss-forbid-overwrite": "true",
		"key": wantKey, "success_action_status": "200",
	}
	for k, want := range wantFields {
		if fields[k] != want {
			t.Fatalf("oss form field %s = %q, want %q", k, fields[k], want)
		}
	}
	if upName != "ref.png" || upBytes != string(pngBytes) {
		t.Fatalf("uploaded file name=%q bytes=%d", upName, len(upBytes))
	}
	if hdr != "enable" {
		t.Fatalf("create header X-DashScope-OssResourceResolve = %q", hdr)
	}
	input, _ := body["input"].(map[string]any)
	if input["ref_img"] != "oss://"+wantKey {
		t.Fatalf("create input.ref_img = %v, want oss://%s", input["ref_img"], wantKey)
	}
	if bodyStr, _ := json.Marshal(body); strings.Contains(string(bodyStr), "data:image") {
		t.Fatalf("create body leaked a data URL: %s", bodyStr)
	}
	store := assets.NewStore(config.Home())
	if data, err := store.Read(res.Assets[0].ID); err != nil || string(data) != string(out) {
		t.Fatalf("stored asset mismatch: %v", err)
	}

	// same credential + same model → cached oss:// id, no second getPolicy/upload
	if _, err := Run(context.Background(), cfg, newReq("wan2.5-i2v-flash", false)); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if policyCalls != 1 {
		t.Fatalf("second run called getPolicy %d times, want 1 (cache hit)", policyCalls)
	}

	// DashScope files are bound to the model → a different model uploads again
	if _, err := Run(context.Background(), cfg, newReq("wanx-other", false)); err != nil {
		t.Fatalf("other model run: %v", err)
	}
	if policyCalls != 2 {
		t.Fatalf("other model run called getPolicy %d times, want 2", policyCalls)
	}
}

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
			Capability: protocol.CapabilityImage,
			ProviderID: "mmi",
			Model:      "MiniMax-H3-Image",
			Prompt:     "make it red",
			Timeout:    20 * time.Second,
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
