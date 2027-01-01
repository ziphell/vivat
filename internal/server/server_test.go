package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func newImageServer(t *testing.T) (*httptest.Server, []byte) {
	t.Helper()
	png := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}
	png = append(png, []byte("server-image")...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/generations":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"url":"http://` + r.Host + `/files/out.png"}]}`))
		case "/files/out.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		default:
			http.NotFound(w, r)
		}
	}))
	return srv, png
}

func TestHealthStatusAndUI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("health: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"version"`) {
		t.Fatalf("status: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<title>vivat</title>") {
		t.Fatalf("ui: %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown api path: %d", rec.Code)
	}
}

func TestGenerateAssetsAndTasksAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_GEN_INLINE", "1")
	upstream, png := newImageServer(t)
	defer upstream.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"fake": {Protocol: "openai-images", APIKey: "secret-key", BaseURL: upstream.URL, Models: []string{"gpt-image-1"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	srv := New()

	body, _ := json.Marshal(map[string]any{
		"capability": "image", "provider": "fake", "model": "gpt-image-1", "prompt": "hi",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/generate", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("generate: %d %s", rec.Code, rec.Body.String())
	}
	var genResp struct {
		Status string `json:"status"`
		Assets []struct {
			ID        string `json:"id"`
			MediaType string `json:"mediaType"`
		} `json:"assets"`
		Job struct {
			ID string `json:"id"`
		} `json:"job"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &genResp); err != nil {
		t.Fatalf("bad generate json: %v", err)
	}
	if genResp.Status != "succeeded" || len(genResp.Assets) != 1 {
		t.Fatalf("generate resp = %+v", genResp)
	}
	assetID := genResp.Assets[0].ID

	// asset metadata
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/assets/"+assetID, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), assetID) {
		t.Fatalf("asset show: %d %s", rec.Code, rec.Body.String())
	}
	// asset blob
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/assets/"+assetID+"/blob", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rec.Body.Bytes(), png) {
		t.Fatalf("asset blob: %d %q (%d bytes)", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
	}
	// asset list
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/assets", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), assetID) {
		t.Fatalf("asset list: %d %s", rec.Code, rec.Body.String())
	}
	// tasks
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/tasks", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), genResp.Job.ID) {
		t.Fatalf("tasks: %d %s", rec.Code, rec.Body.String())
	}
	// models
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/models?capability=image", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "fake://gpt-image-1") {
		t.Fatalf("models: %d %s", rec.Code, rec.Body.String())
	}
	// providers must not leak the key
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/providers", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "fake") || strings.Contains(rec.Body.String(), "secret-key") {
		t.Fatalf("providers: %d %s", rec.Code, rec.Body.String())
	}
	// config must not leak the key
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "secret-key") {
		t.Fatalf("config leaked: %d %s", rec.Code, rec.Body.String())
	}
	// dry-run does not call upstream and reports a plan
	body, _ = json.Marshal(map[string]any{
		"capability": "image", "provider": "fake", "model": "gpt-image-1", "prompt": "hi", "dry_run": true,
	})
	req = httptest.NewRequest(http.MethodPost, "/api/generate", bytes.NewReader(body))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"dryRun":true`) {
		t.Fatalf("dry-run: %d %s", rec.Code, rec.Body.String())
	}
	// unknown capability → 400
	body, _ = json.Marshal(map[string]any{"capability": "nope"})
	req = httptest.NewRequest(http.MethodPost, "/api/generate", bytes.NewReader(body))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad capability: %d", rec.Code)
	}
}

func TestDoctorAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("CANVAS_PROVIDER_CATALOG_URL", "")
	rec := httptest.NewRecorder()
	New().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/doctor", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("doctor: %d %s", rec.Code, rec.Body.String())
	}
}
