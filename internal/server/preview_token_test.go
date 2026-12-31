package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/timeline"
)

func TestSignedPreviewTokenAccess(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	dir := filepath.Join(t.TempDir(), "cut")
	if err := os.MkdirAll(filepath.Join(dir, "media"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "media", "a.mp4"), []byte("fake-media-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	html := "<!doctype html><meta charset=\"utf-8\"><script type=\"text/tlml\" id=\"timeline-source\">\n" +
		"<timeline width=\"320\" height=\"180\" fps=\"30\"><track kind=\"video\"><clip id=\"c1\" src=\"media/a.mp4\" at=\"0s\" for=\"2s\"/></track></timeline>\n" +
		"</script><script src=\"timeline-runtime.js\"></script>"
	if err := os.WriteFile(filepath.Join(dir, "index.tlml.html"), []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}

	const token = "tok-0123456789abcdef"
	srv := NewWithOptions(Options{Token: token})
	absDir, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	folder := timeline.EncodePreviewFolder(absDir)
	previewTok := timeline.MintPreviewToken(token, folder, time.Hour, time.Now())
	base := "/api/timeline/preview/" + folder + "/bundle/index.tlml.html"

	do := func(method, target string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, nil)
		req.Host = "127.0.0.1:11616"
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	// No session/token/preview → 401.
	if rec := do(http.MethodGet, base); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unsigned preview = %d", rec.Code)
	}
	// Signed preview link → 200 page + folder-scoped preview cookie.
	rec := do(http.MethodGet, base+"?preview="+url.QueryEscape(previewTok))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "timeline-runtime.js") {
		t.Fatalf("signed preview = %d %s", rec.Code, rec.Body.String())
	}
	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == PreviewCookie {
			cookie = c
		}
	}
	if cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || !strings.Contains(cookie.Path, "/api/timeline/preview/"+folder) {
		t.Fatalf("preview cookie = %+v", cookie)
	}
	// Subresources (runtime script, fonts, assets) authenticate via the cookie.
	rec = do(http.MethodGet, "/api/timeline/preview/"+folder+"/bundle/timeline-runtime.js", cookie)
	if rec.Code != http.StatusOK || rec.Body.Len() < 1000 {
		t.Fatalf("runtime via cookie = %d (%d bytes)", rec.Code, rec.Body.Len())
	}
	// Wrong folder for the same token → 401.
	otherFolder := timeline.EncodePreviewFolder(filepath.Join(t.TempDir(), "other"))
	if rec := do(http.MethodGet, "/api/timeline/preview/"+otherFolder+"/bundle/index.tlml.html?preview="+url.QueryEscape(previewTok)); rec.Code != http.StatusUnauthorized {
		t.Fatalf("token for another folder = %d", rec.Code)
	}
	// Expired token → 401.
	expired := timeline.MintPreviewToken(token, folder, time.Second, time.Now().Add(-time.Hour))
	if rec := do(http.MethodGet, base+"?preview="+url.QueryEscape(expired)); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired token = %d", rec.Code)
	}
	// Preview token does not unlock other API routes.
	if rec := do(http.MethodGet, "/api/status?preview="+url.QueryEscape(previewTok)); rec.Code != http.StatusUnauthorized {
		t.Fatalf("preview token on /api/status = %d", rec.Code)
	}
	// /api/media from a preview page: token folder stands in for the `timeline` param.
	rec = do(http.MethodGet, "/api/media?path=media/a.mp4&preview="+url.QueryEscape(previewTok))
	if rec.Code != http.StatusOK || rec.Body.String() != "fake-media-bytes" {
		t.Fatalf("preview media = %d %q", rec.Code, rec.Body.String())
	}
	// A preview token cannot use /api/media to read media from another timeline
	// directory: the token's folder always wins over a supplied `timeline` param.
	otherDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(otherDir, "media"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(otherDir, "media", "b.mp4"), []byte("foreign-media"), 0o644)
	otherHTML := "<!doctype html><meta charset=\"utf-8\"><script type=\"text/tlml\" id=\"timeline-source\">\n" +
		"<timeline width=\"320\" height=\"180\" fps=\"30\"><track kind=\"video\"><clip id=\"c1\" src=\"media/b.mp4\" at=\"0s\" for=\"2s\"/></track></timeline>\n" +
		"</script><script src=\"timeline-runtime.js\"></script>"
	_ = os.WriteFile(filepath.Join(otherDir, "index.tlml.html"), []byte(otherHTML), 0o644)
	if rec := do(http.MethodGet, "/api/media?path="+url.QueryEscape(filepath.Join(otherDir, "media", "b.mp4"))+"&timeline="+url.QueryEscape(otherDir)+"&preview="+url.QueryEscape(previewTok)); rec.Code == http.StatusOK {
		t.Fatalf("preview token read media from a foreign timeline: %q", rec.Body.String())
	}
	// Bearer token still works as before.
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req.Host = "127.0.0.1:11616"
	req.Header.Set("Authorization", "Bearer "+token)
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusOK {
		t.Fatalf("bearer status = %d", rec2.Code)
	}
}
