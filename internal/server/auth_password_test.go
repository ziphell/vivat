package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if !strings.HasPrefix(hash, "pbkdf2-sha256$") {
		t.Fatalf("unexpected hash format: %q", hash)
	}
	if !VerifyPassword("correct horse battery", hash) {
		t.Fatal("correct password rejected")
	}
	if VerifyPassword("wrong", hash) {
		t.Fatal("wrong password accepted")
	}
	if VerifyPassword("x", "garbage") || VerifyPassword("x", "") {
		t.Fatal("malformed hash accepted")
	}
	hash2, _ := HashPassword("correct horse battery")
	if hash == hash2 {
		t.Fatal("hash should use a random salt")
	}
}

func TestPasswordLoginFlow(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const token = "tok-0123456789abcdef"
	hash, err := HashPassword("hunter42")
	if err != nil {
		t.Fatal(err)
	}
	srv := NewWithOptions(Options{Token: token, PasswordHash: hash})

	do := func(method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Host = "127.0.0.1:11616"
		if body != "" {
			req.Header.Set("content-type", "application/json")
		}
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	sessionCookie := func(rec *httptest.ResponseRecorder) *http.Cookie {
		for _, c := range rec.Result().Cookies() {
			if c.Name == SessionCookie {
				return c
			}
		}
		return nil
	}

	// status is public and reports passwordRequired without auth.
	rec := do(http.MethodGet, "/api/auth/status", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("auth status = %d %s", rec.Code, rec.Body.String())
	}
	var st map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st["passwordRequired"] != true || st["authenticated"] != false || st["tokenAuth"] != true {
		t.Fatalf("auth status payload = %+v", st)
	}
	// /api/status still requires auth.
	if rec := do(http.MethodGet, "/api/status", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /api/status = %d", rec.Code)
	}
	// Wrong password → 401.
	if rec := do(http.MethodPost, "/api/auth/login", `{"password":"nope"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password = %d %s", rec.Code, rec.Body.String())
	}
	// Correct password → 200 + session cookie.
	rec = do(http.MethodPost, "/api/auth/login", `{"password":"hunter42"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d %s", rec.Code, rec.Body.String())
	}
	sc := sessionCookie(rec)
	if sc == nil || len(sc.Value) < 32 || !sc.HttpOnly || sc.SameSite != http.SameSiteStrictMode {
		t.Fatalf("session cookie = %+v", sc)
	}
	// Session cookie authenticates /api/status and status reports authenticated.
	if rec := do(http.MethodGet, "/api/status", "", sc); rec.Code != http.StatusOK {
		t.Fatalf("session /api/status = %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodGet, "/api/auth/status", "", sc)
	st = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st["authenticated"] != true {
		t.Fatalf("authenticated status = %+v", st)
	}
	// Bearer token keeps working alongside password login.
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req.Host = "127.0.0.1:11616"
	req.Header.Set("Authorization", "Bearer "+token)
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusOK {
		t.Fatalf("token /api/status = %d", rec2.Code)
	}
	// Logout invalidates the session.
	if rec := do(http.MethodPost, "/api/auth/logout", "", sc); rec.Code != http.StatusOK {
		t.Fatalf("logout = %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodGet, "/api/status", "", sc); rec.Code != http.StatusUnauthorized {
		t.Fatalf("session after logout = %d", rec.Code)
	}
}

func TestPasswordLoginThrottleAndUnconfigured(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	// No password configured: login endpoint refuses cleanly.
	srv0 := NewWithOptions(Options{Token: "tok-0123456789abcdef"})
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"password":"x"}`))
	req.Host = "127.0.0.1:11616"
	rec := httptest.NewRecorder()
	srv0.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("login without password configured = %d %s", rec.Code, rec.Body.String())
	}

	hash, _ := HashPassword("hunter42")
	srv := NewWithOptions(Options{Token: "tok-0123456789abcdef", PasswordHash: hash})
	post := func(body string) int {
		r := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
		r.Host = "127.0.0.1:11616"
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, r)
		return rec.Code
	}
	for i := 0; i < loginMaxFails; i++ {
		if c := post(`{"password":"wrong"}`); c != http.StatusUnauthorized {
			t.Fatalf("attempt %d = %d", i, c)
		}
	}
	if c := post(`{"password":"hunter42"}`); c != http.StatusTooManyRequests {
		t.Fatalf("throttled login = %d, want 429", c)
	}
}
