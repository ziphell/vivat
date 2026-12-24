package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTokenAuthOnAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const token = "test-token-0123456789abcdef"
	srv := NewWithOptions(Options{Token: token})

	do := func(method, path, body string, mutate func(r *http.Request)) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Host = "127.0.0.1:11616"
		if mutate != nil {
			mutate(req)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	// no token → 401 with WWW-Authenticate
	rec := do(http.MethodGet, "/api/status", "", nil)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Header().Get("WWW-Authenticate"), "Bearer") {
		t.Fatalf("no token: %d %q", rec.Code, rec.Header().Get("WWW-Authenticate"))
	}
	// wrong token → 401
	rec = do(http.MethodGet, "/api/status", "", func(r *http.Request) { r.Header.Set("Authorization", "Bearer nope") })
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", rec.Code)
	}
	// bearer header → 200
	rec = do(http.MethodGet, "/api/status", "", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) })
	if rec.Code != http.StatusOK {
		t.Fatalf("bearer: %d %s", rec.Code, rec.Body.String())
	}
	// X-Vivat-Token → 200
	rec = do(http.MethodGet, "/api/status", "", func(r *http.Request) { r.Header.Set(TokenHeader, token) })
	if rec.Code != http.StatusOK {
		t.Fatalf("x header: %d", rec.Code)
	}
	// query token → 200
	rec = do(http.MethodGet, "/api/status?token="+token, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("query token: %d", rec.Code)
	}
	// cookie → 200
	rec = do(http.MethodGet, "/api/status", "", func(r *http.Request) {
		r.AddCookie(&http.Cookie{Name: TokenCookie, Value: token})
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("cookie: %d", rec.Code)
	}
	// /api/health stays public
	if rec := do(http.MethodGet, "/api/health", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("health should stay public: %d", rec.Code)
	}
	// the WebUI shell is public (it carries no data)
	if rec := do(http.MethodGet, "/", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("ui shell: %d", rec.Code)
	}
}

func TestAuthHostAndOriginGuards(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const token = "test-token-0123456789abcdef"
	srv := NewWithOptions(Options{Token: token})
	call := func(method, path, body, host string, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Host = host
		req.Header.Set("Authorization", "Bearer "+token)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	// DNS rebinding: a non-loopback Host is refused even with a valid token.
	if rec := call(http.MethodGet, "/api/status", "", "evil.example", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("evil host: %d %s", rec.Code, rec.Body.String())
	}
	// localhost and [::1] are fine.
	if rec := call(http.MethodGet, "/api/status", "", "localhost:11616", nil); rec.Code != http.StatusOK {
		t.Fatalf("localhost host: %d", rec.Code)
	}
	if rec := call(http.MethodGet, "/api/status", "", "[::1]:11616", nil); rec.Code != http.StatusOK {
		t.Fatalf("ipv6 loopback host: %d", rec.Code)
	}
	// cross-origin POST is refused even with a valid token
	rec := call(http.MethodPost, "/api/generate", "{}", "127.0.0.1:11616", map[string]string{"Origin": "http://evil.example"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin post: %d %s", rec.Code, rec.Body.String())
	}
	// Sec-Fetch-Site: cross-site is refused
	rec = call(http.MethodPost, "/api/generate", "{}", "127.0.0.1:11616", map[string]string{"Sec-Fetch-Site": "cross-site"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site fetch: %d", rec.Code)
	}
	// same-origin POST passes the guard (and then fails on the empty body, not on auth)
	rec = call(http.MethodPost, "/api/generate", "{}", "127.0.0.1:11616", map[string]string{"Origin": "http://127.0.0.1:11616", "Sec-Fetch-Site": "same-origin"})
	if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
		t.Fatalf("same-origin post refused: %d %s", rec.Code, rec.Body.String())
	}
	// GET without Origin is unaffected (navigation, <img>, fetch GET)
	if rec := call(http.MethodGet, "/api/status", "", "127.0.0.1:11616", map[string]string{"Sec-Fetch-Site": "cross-site"}); rec.Code != http.StatusOK {
		t.Fatalf("cross-site GET should only need the token: %d", rec.Code)
	}
}

func TestNoTokenMeansLegacyOpenServer(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req.Host = "anything.example"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("legacy server should stay open: %d", rec.Code)
	}
}

func TestLoadOrCreateToken(t *testing.T) {
	home := t.TempDir()
	tok, err := LoadOrCreateToken(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(tok) != 64 {
		t.Fatalf("token length = %d", len(tok))
	}
	again, err := LoadOrCreateToken(home)
	if err != nil || again != tok {
		t.Fatalf("token not stable: %q vs %q (%v)", again, tok, err)
	}
	if got := ReadToken(home); got != tok {
		t.Fatalf("ReadToken = %q", got)
	}
	if _, err := ParseBearer("Bearer " + tok); err != nil {
		t.Fatalf("ParseBearer: %v", err)
	}
	if _, err := ParseBearer("Basic x"); err == nil {
		t.Fatal("ParseBearer should reject non-bearer")
	}
	if isLoopbackHost("127.0.0.1:80") != true || isLoopbackHost("evil.example") != false || isLoopbackHost("localhost") != true {
		t.Fatal("isLoopbackHost mismatch")
	}
	if !sameOrigin("http://127.0.0.1:11616", "127.0.0.1:11616") || sameOrigin("http://evil.example", "127.0.0.1:11616") || sameOrigin("null", "127.0.0.1:11616") {
		t.Fatal("sameOrigin mismatch")
	}
}
