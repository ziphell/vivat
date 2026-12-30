package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAllowHosts(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := NewWithOptions(Options{Token: "tok-0123456789abcdef", AllowHosts: []string{"vivat.lan", "192.168.1.10", "*.example.com"}})
	do := func(host, path string, auth bool) int {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = host
		if auth {
			req.Header.Set("Authorization", "Bearer tok-0123456789abcdef")
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec.Code
	}

	if c := do("evil.example:11616", "/api/health", false); c != http.StatusForbidden {
		t.Fatalf("unlisted host = %d, want 403", c)
	}
	if c := do("vivat.lan:11616", "/api/status", false); c != http.StatusUnauthorized {
		t.Fatalf("allowed host without token = %d, want 401", c)
	}
	if c := do("vivat.lan:11616", "/api/health", false); c != http.StatusOK {
		t.Fatalf("allowed host health = %d, want 200", c)
	}
	if c := do("vivat.lan:11616", "/api/status", true); c != http.StatusOK {
		t.Fatalf("allowed host with token = %d, want 200", c)
	}
	if c := do("192.168.1.10:11616", "/api/health", false); c != http.StatusOK {
		t.Fatalf("allowed ip health = %d, want 200", c)
	}
	if c := do("app.example.com:11616", "/api/health", false); c != http.StatusOK {
		t.Fatalf("wildcard host health = %d, want 200", c)
	}
	if c := do("example.com:11616", "/api/health", false); c != http.StatusForbidden {
		t.Fatalf("apex of wildcard = %d, want 403", c)
	}

	any := NewWithOptions(Options{Token: "tok-0123456789abcdef", AllowHosts: []string{"*"}})
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req.Host = "203.0.113.5:11616"
	rec := httptest.NewRecorder()
	any.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("wildcard * health = %d, want 200", rec.Code)
	}
}
