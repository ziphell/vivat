package browser

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestResolveEnvOverride(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "fake-browser")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvBrowserBin, bin)
	t.Setenv("VIVAT_HOME", t.TempDir())
	info := Resolve()
	if !info.Found || info.Source != SourceEnv {
		t.Fatalf("resolve = %+v", info)
	}
	if filepath.Clean(info.Path) != filepath.Clean(bin) {
		t.Fatalf("path = %q, want %q", info.Path, bin)
	}
}

func TestResolveConfigPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	t.Setenv(EnvBrowserBin, "")
	dir := t.TempDir()
	bin := filepath.Join(dir, "cfg-browser")
	if err := os.WriteFile(bin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(&config.Config{Browser: config.BrowserConfig{Path: bin}}); err != nil {
		t.Fatal(err)
	}
	info := Resolve()
	if !info.Found || info.Source != SourceConfig {
		t.Fatalf("resolve = %+v", info)
	}
}

func TestInstallFromFakeIndex(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	key, err := PlatformKey()
	if err != nil {
		t.Skip(err)
	}
	// binary path inside the archive that InstalledBinary looks for
	var entry string
	switch runtime.GOOS {
	case "windows":
		entry = "chrome-win64/chrome.exe"
	case "darwin":
		entry = "chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing"
		if runtime.GOARCH != "arm64" {
			entry = "chrome-mac-x64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing"
		}
	default:
		entry = "chrome-linux64/chrome"
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(entry)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("fake-browser-binary")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zipBytes := buf.Bytes()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.json":
			payload := map[string]any{
				"channels": map[string]any{
					"Stable": map[string]any{
						"version": "999.0.1",
						"downloads": map[string]any{
							"chrome": []map[string]string{
								{"platform": key, "url": srv.URL + "/chrome.zip"},
							},
						},
					},
				},
			}
			_ = json.NewEncoder(w).Encode(payload)
		case "/chrome.zip":
			_, _ = w.Write(zipBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	res, err := Install(context.Background(), InstallOptions{IndexURL: srv.URL + "/index.json"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Version != "999.0.1" || res.Reused {
		t.Fatalf("result = %+v", res)
	}
	if _, err := os.Stat(res.Path); err != nil {
		t.Fatalf("installed binary missing: %v", err)
	}
	if !strings.HasPrefix(filepath.ToSlash(res.Dir), filepath.ToSlash(filepath.Join(config.Home(), "browsers", "chrome-999.0.1"))) {
		t.Fatalf("dir = %q", res.Dir)
	}
	// second install reuses the existing copy
	res2, err := Install(context.Background(), InstallOptions{IndexURL: srv.URL + "/index.json"})
	if err != nil || !res2.Reused {
		t.Fatalf("second install = %+v (%v)", res2, err)
	}
	// now Resolve finds the installed copy (it outranks system browsers; only
	// VIVAT_BROWSER_BIN / config browser.path come first)
	t.Setenv(EnvBrowserBin, "")
	info := Resolve()
	if !info.Found {
		t.Fatalf("resolve after install = %+v", info)
	}
}

func TestSmokeWithSystemBrowser(t *testing.T) {
	t.Setenv(EnvBrowserBin, "")
	info := Resolve()
	if !info.Found {
		t.Skip("no system Chromium available")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	caps, err := Smoke(ctx, info.Path, 45*time.Second)
	if err != nil {
		t.Fatalf("smoke failed for %s: %v", info.Path, err)
	}
	if caps.UA == "" {
		t.Fatal("empty user agent")
	}
	if !caps.VideoEncoder && !caps.OffscreenCanvas {
		t.Fatalf("unexpected capabilities: %+v", caps)
	}
	t.Logf("smoke caps: %+v", *caps)
}

func TestClosePageTargetFake(t *testing.T) {
	var closed atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/json/close/"):
			if got := strings.TrimPrefix(r.URL.Path, "/json/close/"); got != "target-1" {
				t.Errorf("close target id = %q, want target-1", got)
			}
			closed.Store(true)
			_, _ = w.Write([]byte("Target is closing"))
		case r.URL.Path == "/json/list":
			if closed.Load() {
				_, _ = w.Write([]byte(`[]`))
			} else {
				_, _ = w.Write([]byte(`[{"id":"target-1"}]`))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	closePageTarget(srv.URL, "target-1", time.Second)
	if !closed.Load() {
		t.Fatal("DevTools /json/close was not called")
	}
	if pageTargetExists(&http.Client{Timeout: time.Second}, srv.URL, "target-1") {
		t.Fatal("target still listed after close")
	}
}

func TestPageCloseDestroysTargetWithSystemBrowser(t *testing.T) {
	t.Setenv(EnvBrowserBin, "")
	info := Resolve()
	if !info.Found {
		t.Skip("no system Chromium available")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	sess, err := Open(ctx, info.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	page, err := sess.NewPage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if page.targetID == "" {
		t.Skip("DevTools /json/new returned no target id")
	}
	client := &http.Client{Timeout: 2 * time.Second}
	if !pageTargetExists(client, sess.HTTPBase(), page.targetID) {
		t.Fatal("new page target not listed")
	}
	page.Close()
	if pageTargetExists(client, sess.HTTPBase(), page.targetID) {
		t.Fatal("page target still alive after Close (renderer/memory would leak)")
	}
	// A fresh page still opens after closing the first one.
	page2, err := sess.NewPage(ctx)
	if err != nil {
		t.Fatalf("NewPage after Close: %v", err)
	}
	page2.Close()
}
