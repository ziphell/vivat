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

func seedServerSurface(t *testing.T) {
	t.Helper()
	t.Setenv("VIVAT_HOME", t.TempDir())
	no, yes := false, true
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"ds":    {Protocol: "deepseek-chat", APIKey: "k1", Models: []string{"deepseek-chat"}},
			"other": {Protocol: "deepseek-chat", APIKey: "k2", Models: []string{"deepseek-chat"}},
		},
		Tools: config.ToolsConfig{AllowConfig: true},
		Surfaces: map[string]config.Surface{
			"s": {
				Tools:  config.SurfaceTools{Packs: []string{"generate", "models", "config"}},
				Models: config.SurfaceModels{Providers: []string{"ds"}, Allow: []string{"deepseek-chat"}},
				Policy: config.SurfacePolicy{AllowConfig: &no},
			},
			"open": {
				Tools:  config.SurfaceTools{Packs: []string{"generate", "models", "config"}},
				Models: config.SurfaceModels{Providers: []string{"ds"}, Allow: []string{"deepseek-chat"}},
				Policy: config.SurfacePolicy{AllowConfig: &yes},
			},
			"closed": {
				Tools:  config.SurfaceTools{Packs: []string{"generate", "models", "config"}},
				Models: config.SurfaceModels{Providers: []string{"ds"}, Allow: []string{"deepseek-chat"}},
			},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
}

func doSurfaceJSON(t *testing.T, srv *Server, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var payload map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &payload)
	return rec.Code, payload
}

func TestServerSurfaceNarrowing(t *testing.T) {
	seedServerSurface(t)
	srv := NewWithOptions(Options{Surface: "s"})

	// /api/tools reflects the surface.
	code, payload := doSurfaceJSON(t, srv, http.MethodGet, "/api/tools", nil)
	if code != http.StatusOK {
		t.Fatalf("tools = %d %v", code, payload)
	}
	if payload["surface"] != "s" {
		t.Fatalf("surface = %v", payload["surface"])
	}
	rows := payload["tools"].([]any)
	enabled := map[string]bool{}
	for _, raw := range rows {
		row := raw.(map[string]any)
		if row["source"] != "builtin" {
			t.Fatalf("source = %v", row["source"])
		}
		if row["enabled"].(bool) {
			enabled[row["name"].(string)] = true
		}
	}
	if !enabled["vivat_generate"] || !enabled["vivat_models"] || enabled["vivat_doctor"] {
		t.Fatalf("enabled = %v", enabled)
	}
	if payload["enabledBytes"].(float64) <= 0 || payload["maxSchemaBytes"] == nil {
		t.Fatalf("budget fields = %v / %v", payload["enabledBytes"], payload["maxSchemaBytes"])
	}

	// /api/models lists only the allowed provider/model.
	code, payload = doSurfaceJSON(t, srv, http.MethodGet, "/api/models?capability=text", nil)
	if code != http.StatusOK {
		t.Fatalf("models = %d %v", code, payload)
	}
	models := payload["models"].([]any)
	if len(models) != 1 {
		t.Fatalf("models = %v", models)
	}
	if got := models[0].(map[string]any)["id"]; got != "ds://deepseek-chat" {
		t.Fatalf("model id = %v", got)
	}

	// /api/providers and /api/config reads are filtered.
	code, payload = doSurfaceJSON(t, srv, http.MethodGet, "/api/providers", nil)
	if code != http.StatusOK || payload["count"].(float64) != 1 {
		t.Fatalf("providers = %d %v", code, payload)
	}
	code, payload = doSurfaceJSON(t, srv, http.MethodGet, "/api/config", nil)
	if code != http.StatusOK {
		t.Fatalf("config = %d %v", code, payload)
	}
	providers := payload["config"].(map[string]any)["providers"].(map[string]any)
	if len(providers) != 1 || providers["ds"] == nil {
		t.Fatalf("config providers = %v", providers)
	}

	// /api/generate refuses a provider outside the surface and accepts one inside.
	code, payload = doSurfaceJSON(t, srv, http.MethodPost, "/api/generate", map[string]any{
		"capability": "text", "provider": "other", "model": "deepseek-chat", "prompt": "hi", "dry_run": true,
	})
	if code != http.StatusBadRequest || !strings.Contains(payload["error"].(string), "is not allowed by surface") {
		t.Fatalf("disallowed generate = %d %v", code, payload)
	}
	code, payload = doSurfaceJSON(t, srv, http.MethodPost, "/api/generate", map[string]any{
		"capability": "text", "provider": "ds", "model": "deepseek-chat", "prompt": "hi", "dry_run": true,
	})
	if code != http.StatusOK || payload["dryRun"] != true {
		t.Fatalf("allowed generate = %d %v", code, payload)
	}
}

func TestServerSurfaceConfigWrites(t *testing.T) {
	seedServerSurface(t)

	// policy.allowConfig=false blocks every config write (403).
	srv := NewWithOptions(Options{Surface: "s"})
	cases := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodPut, "/api/config", map[string]any{"tools": map[string]any{"disabled": []string{"vivat_doctor"}}}},
		{http.MethodPost, "/api/providers", map[string]any{"id": "newp", "protocol": "deepseek-chat", "apiKey": "k"}},
		{http.MethodPut, "/api/providers/ds", map[string]any{"baseUrl": "https://example.com"}},
		{http.MethodDelete, "/api/providers/ds", nil},
	}
	for _, tc := range cases {
		code, payload := doSurfaceJSON(t, srv, tc.method, tc.path, tc.body)
		if code != http.StatusForbidden || !strings.Contains(payload["error"].(string), `surface "s"`) {
			t.Fatalf("%s %s = %d %v", tc.method, tc.path, code, payload)
		}
	}

	// policy unset + global allowConfig=true inherits allowed.
	srvOpen := NewWithOptions(Options{Surface: "open"})
	code, payload := doSurfaceJSON(t, srvOpen, http.MethodPut, "/api/config", map[string]any{
		"tools": map[string]any{"disabled": []string{"vivat_doctor"}},
	})
	if code != http.StatusOK {
		t.Fatalf("open surface config write = %d %v", code, payload)
	}

	// Surface true never widens a global false.
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Tools.AllowConfig = false
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	code, payload = doSurfaceJSON(t, srvOpen, http.MethodPut, "/api/config", map[string]any{
		"tools": map[string]any{"disabled": []string{"vivat_doctor"}},
	})
	if code != http.StatusForbidden {
		t.Fatalf("surface true widened global false: %d %v", code, payload)
	}

	// Unbound daemon keeps the historical behaviour.
	srvPlain := NewWithOptions(Options{})
	code, payload = doSurfaceJSON(t, srvPlain, http.MethodGet, "/api/tools", nil)
	if code != http.StatusOK || payload["surface"] != nil || payload["enabledBytes"] != nil {
		t.Fatalf("unbound tools = %d %v", code, payload)
	}
}
