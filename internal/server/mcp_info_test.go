package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMCPInfoEndpoint(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const token = "test-token-0123456789abcdef"
	srv := NewWithOptions(Options{Token: token, AllowHosts: []string{"vivat.lan"}})

	req := httptest.NewRequest(http.MethodGet, "/api/mcp/info", nil)
	req.Host = "127.0.0.1:11616"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /api/mcp/info status=%d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/mcp/info", nil)
	req.Host = "vivat.lan"
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/mcp/info status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out["url"] != "https://vivat.lan/mcp" {
		t.Fatalf("url=%v", out["url"])
	}
	if out["token"] != token || out["authHeader"] != "Bearer "+token || out["tokenAuth"] != true {
		t.Fatalf("token fields=%v", out)
	}
	if u, _ := out["urlWithToken"].(string); !strings.HasPrefix(u, "https://vivat.lan/mcp?token=") || !strings.Contains(u, token) {
		t.Fatalf("urlWithToken=%v", out["urlWithToken"])
	}
	stdio, _ := out["stdio"].(map[string]any)
	if stdio == nil {
		t.Fatalf("stdio missing: %v", out)
	}
	if cmd, _ := stdio["command"].(string); strings.TrimSpace(cmd) == "" {
		t.Fatalf("stdio.command=%v", stdio["command"])
	}
	args, _ := stdio["args"].([]any)
	if len(args) != 1 || args[0] != "mcp" {
		t.Fatalf("stdio.args=%v", stdio["args"])
	}
	if _, ok := stdio["inContainer"].(bool); !ok {
		t.Fatalf("stdio.inContainer missing: %v", stdio)
	}
}
