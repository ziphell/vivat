package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestShutdownEndpoint(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const token = "tok-0123456789abcdef"
	called := make(chan struct{}, 1)
	srv := NewWithOptions(Options{Token: token, OnShutdown: func() { called <- struct{}{} }})
	do := func(method string, auth bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/shutdown", nil)
		req.Host = "127.0.0.1:11616"
		if auth {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	if rec := do(http.MethodPost, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated shutdown = %d", rec.Code)
	}
	if rec := do(http.MethodGet, true); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET shutdown = %d", rec.Code)
	}
	rec := do(http.MethodPost, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("shutdown = %d %s", rec.Code, rec.Body.String())
	}
	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("OnShutdown hook was not invoked")
	}
	// Without a hook the endpoint reports unavailable.
	plain := NewWithOptions(Options{Token: token})
	req := httptest.NewRequest(http.MethodPost, "/api/shutdown", nil)
	req.Host = "127.0.0.1:11616"
	req.Header.Set("Authorization", "Bearer "+token)
	rec2 := httptest.NewRecorder()
	plain.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusServiceUnavailable {
		t.Fatalf("shutdown without hook = %d", rec2.Code)
	}
}
