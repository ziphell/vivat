package timeline

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPreviewTokenMintVerify(t *testing.T) {
	folder := EncodePreviewFolder(`C:\work\cut`)
	now := time.Now()
	tok := MintPreviewToken("secret-1", folder, time.Hour, now)
	f, exp, ok := VerifyPreviewToken("secret-1", tok, folder, now.Add(time.Minute))
	if !ok || f != folder || exp.Sub(now) < 59*time.Minute {
		t.Fatalf("verify = %q %v %v", f, exp, ok)
	}
	if _, _, ok := VerifyPreviewToken("secret-1", tok, "", now); !ok {
		t.Fatal("empty expectedFolder should accept any minted folder")
	}
	if _, _, ok := VerifyPreviewToken("secret-2", tok, folder, now); ok {
		t.Fatal("wrong secret accepted")
	}
	if _, _, ok := VerifyPreviewToken("secret-1", tok, "other-folder", now); ok {
		t.Fatal("wrong folder accepted")
	}
	if _, _, ok := VerifyPreviewToken("secret-1", tok, folder, now.Add(2*time.Hour)); ok {
		t.Fatal("expired token accepted")
	}
	if _, _, ok := VerifyPreviewToken("secret-1", tok+".x", folder, now); ok {
		t.Fatal("tampered token accepted")
	}
	if _, _, ok := VerifyPreviewToken("", tok, folder, now); ok {
		t.Fatal("empty secret accepted")
	}
	dir := filepath.Join(t.TempDir(), "cut")
	if got, err := DecodePreviewFolder(EncodePreviewFolder(dir)); err != nil || got != dir {
		t.Fatal("folder roundtrip failed")
	}
}

func TestDaemonPreviewURL(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(t.TempDir(), "cut")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	html := "<!doctype html><meta charset=\"utf-8\"><script type=\"text/tlml\" id=\"timeline-source\">\n" +
		"<timeline width=\"320\" height=\"180\" fps=\"30\"><track kind=\"video\"><clip id=\"c1\" src=\"media/a.mp4\" at=\"0s\" for=\"2s\"/></track></timeline>\n" +
		"</script><script src=\"timeline-runtime.js\"></script>"
	if err := os.WriteFile(filepath.Join(dir, "index.tlml.html"), []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" {
			w.Write([]byte(`{"ok":true}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer ts.Close()
	u, _ := url.Parse(ts.URL)
	port, _ := strconv.Atoi(u.Port())
	if err := WriteServeInfo(home, ServeInfo{Addr: u.Host, Host: u.Hostname(), Port: port, PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ServeTokenFile), []byte("tok-preview-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvServeToken, "")
	link, err := DaemonPreviewURL(home, dir, time.Hour)
	if err != nil {
		t.Fatalf("DaemonPreviewURL: %v", err)
	}
	if !strings.HasPrefix(link.URL, ts.URL+"/api/timeline/preview/") || !strings.Contains(link.URL, "/bundle/index.tlml.html?preview=") {
		t.Fatalf("url = %s", link.URL)
	}
	q, _ := url.Parse(link.URL)
	folder := strings.TrimPrefix(strings.Split(strings.TrimPrefix(q.Path, "/api/timeline/preview/"), "/")[0], "")
	if _, _, ok := VerifyPreviewToken("tok-preview-secret", q.Query().Get("preview"), folder, time.Now()); !ok {
		t.Fatalf("minted token should verify for folder %s", folder)
	}
	// A missing discovery file falls back to 127.0.0.1:11616, which is not running in tests.
	emptyHome := t.TempDir()
	if _, err := DaemonPreviewURL(emptyHome, dir, time.Hour); err == nil {
		t.Fatal("expected ErrDaemonNotRunning for an empty home")
	}
}
