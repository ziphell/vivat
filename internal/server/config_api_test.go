package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func doJSON(t *testing.T, srv *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func TestConfigAPIProviderCRUD(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("TEST_KEY_ENV", "env-secret-key")
	srv := New()

	// the embedded WebUI ships the React dashboard shell at /
	rec := doJSON(t, srv, http.MethodGet, "/", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `<title>vivat</title>`) || !strings.Contains(rec.Body.String(), `id="root"`) || !strings.Contains(rec.Body.String(), `/assets/`) {
		t.Fatalf("webui shell missing: %d %s", rec.Code, rec.Body.String())
	}
	// protocol catalog for the provider form
	rec = doJSON(t, srv, http.MethodGet, "/api/protocols", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"deepseek-chat"`) && !strings.Contains(rec.Body.String(), `"openai-image"`) {
		t.Fatalf("protocols = %d %s", rec.Code, rec.Body.String())
	}

	// new provider without key (auth required) fails
	rec = doJSON(t, srv, http.MethodPost, "/api/providers", map[string]any{"id": "p1", "protocol": "deepseek-chat"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("new provider without key = %d %s", rec.Code, rec.Body.String())
	}
	// invalid protocol fails
	rec = doJSON(t, srv, http.MethodPost, "/api/providers", map[string]any{"id": "p1", "protocol": "nope-protocol", "apiKey": "k"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid protocol = %d %s", rec.Code, rec.Body.String())
	}
	// create via keyEnv (key resolved server-side, never echoed)
	rec = doJSON(t, srv, http.MethodPost, "/api/providers", map[string]any{
		"id": "p1", "protocol": "deepseek-chat", "keyEnv": "TEST_KEY_ENV",
		"baseUrl": "https://api.example.com", "models": []string{"m1", " m2 ", "m1"},
		"headers": map[string]string{"X-Test": "1"}, "defaults": map[string]string{"text": "m1"},
	})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"created":true`) {
		t.Fatalf("create provider = %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "env-secret-key") {
		t.Fatalf("provider response leaked secret: %s", rec.Body.String())
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Providers["p1"].APIKey != "env-secret-key" || len(cfg.Providers["p1"].Models) != 2 || cfg.Providers["p1"].Headers["X-Test"] != "1" {
		t.Fatalf("stored provider = %+v", cfg.Providers["p1"])
	}
	// list hides secrets
	rec = doJSON(t, srv, http.MethodGet, "/api/providers", nil)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "env-secret-key") || !strings.Contains(rec.Body.String(), `"hasApiKey":true`) {
		t.Fatalf("list providers = %d %s", rec.Code, rec.Body.String())
	}
	// update without key keeps stored key; empty baseUrl clears; models replace
	rec = doJSON(t, srv, http.MethodPut, "/api/providers/p1", map[string]any{
		"models": []string{"m3"}, "baseUrl": "",
	})
	if rec.Code != 200 {
		t.Fatalf("update provider = %d %s", rec.Code, rec.Body.String())
	}
	cfg, _ = config.Load()
	p := cfg.Providers["p1"]
	if p.APIKey != "env-secret-key" || p.BaseURL != "" || len(p.Models) != 1 || p.Models[0] != "m3" || p.Protocol != "deepseek-chat" {
		t.Fatalf("updated provider = %+v", p)
	}
	// unknown field rejected
	rec = doJSON(t, srv, http.MethodPut, "/api/providers/p1", map[string]any{"bogus": true})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field = %d %s", rec.Code, rec.Body.String())
	}
	// restore baseUrl and test connectivity checks
	rec = doJSON(t, srv, http.MethodPut, "/api/providers/p1", map[string]any{"baseUrl": "https://api.example.com"})
	if rec.Code != 200 {
		t.Fatalf("set baseUrl = %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, srv, http.MethodPost, "/api/providers/p1/test", map[string]any{})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("provider test = %d %s", rec.Code, rec.Body.String())
	}
	// delete
	rec = doJSON(t, srv, http.MethodDelete, "/api/providers/p1", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"removed":"p1"`) {
		t.Fatalf("delete provider = %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, srv, http.MethodDelete, "/api/providers/p1", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing = %d", rec.Code)
	}
}

func TestConfigAPISettingsMergePreservesSecrets(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	initial := &config.Config{
		Browser: config.BrowserConfig{Path: "old-browser", Channel: "stable"},
		Storage: config.Storage{Backend: "oss", OSS: &config.OSS{
			Provider: "aliyun", Bucket: "old-bucket", AccessKeyID: "old-id", AccessKeySecret: "old-secret",
		}},
		Tools: config.ToolsConfig{
			PlatformPacks: map[string][]string{"webui": {"core"}},
			AllowConfig:   false,
		},
		Auxiliary: map[string]config.AuxRole{"text": {Model: "m", APIKey: "aux-secret"}},
	}
	if err := config.Save(initial); err != nil {
		t.Fatal(err)
	}
	srv := New()
	// unknown field / bad backend rejected
	if rec := doJSON(t, srv, http.MethodPut, "/api/config", map[string]any{"bogus": 1}); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown config field = %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(t, srv, http.MethodPut, "/api/config", map[string]any{"storage": map[string]any{"backend": "ftp"}}); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad backend = %d %s", rec.Code, rec.Body.String())
	}
	// partial update: blank OSS secrets keep stored values, platformPacks preserved
	rec := doJSON(t, srv, http.MethodPut, "/api/config", map[string]any{
		"browser": map[string]any{"path": "new-browser", "channel": "beta"},
		"storage": map[string]any{"backend": "oss", "oss": map[string]any{
			"provider": "aliyun", "bucket": "new-bucket", "accessKeyId": "", "accessKeySecret": "",
		}},
		"tools": map[string]any{"allowConfig": true, "disabled": []string{"x", "x", "y"}},
	})
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "old-secret") || strings.Contains(rec.Body.String(), "aux-secret") {
		t.Fatalf("update config = %d %s", rec.Code, rec.Body.String())
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Browser.Path != "new-browser" || cfg.Browser.Channel != "beta" {
		t.Fatalf("browser = %+v", cfg.Browser)
	}
	if cfg.Storage.Backend != "oss" || cfg.Storage.OSS.Bucket != "new-bucket" || cfg.Storage.OSS.AccessKeyID != "old-id" || cfg.Storage.OSS.AccessKeySecret != "old-secret" {
		t.Fatalf("oss = %+v", cfg.Storage.OSS)
	}
	if !cfg.Tools.AllowConfig || len(cfg.Tools.Disabled) != 2 || len(cfg.Tools.PlatformPacks["webui"]) != 1 {
		t.Fatalf("tools = %+v", cfg.Tools)
	}
	if cfg.Auxiliary["text"].APIKey != "aux-secret" {
		t.Fatalf("aux = %+v", cfg.Auxiliary)
	}
	// model input capabilities are editable through the config API
	rec = doJSON(t, srv, http.MethodPut, "/api/config", map[string]any{
		"models": map[string]any{
			"defaults": map[string]string{"text": "p/m"},
			"capabilities": map[string]any{
				"p/m": map[string]any{"inputs": []string{"text", "image", "audio"}, "audioMaxBytes": 1000000, "audioMaxMs": 600000},
			},
		},
	})
	if rec.Code != 200 {
		t.Fatalf("models config = %d %s", rec.Code, rec.Body.String())
	}
	cfg, _ = config.Load()
	if cfg.Models.Capabilities["p/m"].AudioMaxBytes != 1000000 || len(cfg.Models.Capabilities["p/m"].Inputs) != 3 {
		t.Fatalf("models caps = %+v", cfg.Models.Capabilities)
	}

	// auxiliary update with blank key preserves secret
	rec = doJSON(t, srv, http.MethodPut, "/api/config", map[string]any{
		"auxiliary": map[string]any{"text": map[string]any{"model": "m2", "apiKey": ""}},
	})
	if rec.Code != 200 {
		t.Fatalf("aux update = %d %s", rec.Code, rec.Body.String())
	}
	cfg, _ = config.Load()
	if cfg.Auxiliary["text"].Model != "m2" || cfg.Auxiliary["text"].APIKey != "aux-secret" {
		t.Fatalf("aux after = %+v", cfg.Auxiliary["text"])
	}
	// file permissions stay owner-only
	if runtime.GOOS != "windows" {
		st, err := os.Stat(config.Path())
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm()&0o077 != 0 {
			t.Fatalf("config mode = %v", st.Mode().Perm())
		}
	}
}
