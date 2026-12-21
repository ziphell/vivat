package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
)

func TestTimelinePreviewServesAssetsAndFonts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	store := assets.NewStore(home)
	video := []byte("fake-video-bytes-webui")
	asset, err := store.PutBytes(video, "video/mp4", assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	dir := filepath.Join(root, "cut")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := `<!doctype html><meta charset="utf-8"><script type="text/tlml" id="timeline-source">
<timeline width="320" height="180" fps="30"><track kind="video"><clip id="c1" src="asset:` + asset.ID + `" at="0s" for="2s"/></track></timeline>
</script><script src="timeline-runtime.js"></script>`
	if err := os.WriteFile(filepath.Join(dir, "index.tlml.html"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	fontsDir := filepath.Join(root, "fonts")
	if err := os.MkdirAll(fontsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fontsDir, "noto-sans-sc.ttf"), []byte("fake-font-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := New()
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/timeline/preview?path="+url.QueryEscape(dir), nil))
	var info struct {
		OK  bool   `json:"ok"`
		URL string `json:"url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil || !info.OK || !strings.HasSuffix(info.URL, "/index.tlml.html") {
		t.Fatalf("preview info = %s (%v)", rec.Body.String(), err)
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, info.URL, nil))
	page := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(page, `src="vivat-asset/`+asset.ID+`#vivat.mp4"`) || strings.Contains(page, "asset:"+asset.ID) {
		t.Fatalf("preview page not rewritten (asset: must become vivat-asset): %d\n%s", rec.Code, page)
	}
	if strings.Contains(page, "__vivatFontFiles") || !strings.Contains(page, `src="timeline-runtime.js"`) {
		t.Fatalf("preview page should not embed fonts and must load the runtime:\n%s", page)
	}
	if !strings.Contains(info.URL, "/bundle/index.tlml.html") {
		t.Fatalf("preview url should mount the bundle under bundle/: %s", info.URL)
	}
	prefix := strings.TrimSuffix(info.URL, "/index.tlml.html")
	tokenRoot := strings.TrimSuffix(prefix, "/bundle")
	fontRec := httptest.NewRecorder()
	srv.ServeHTTP(fontRec, httptest.NewRequest(http.MethodGet, tokenRoot+"/fonts/noto-sans-sc.ttf", nil))
	if fontRec.Code != 200 || fontRec.Body.String() != "fake-font-bytes" || fontRec.Header().Get("Content-Type") != "font/ttf" {
		t.Fatalf("font route = %d %q %q", fontRec.Code, fontRec.Header().Get("Content-Type"), fontRec.Body.String())
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, prefix+"/vivat-asset/"+asset.ID, nil))
	if rec.Code != 200 || rec.Body.String() != string(video) || rec.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("asset route = %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	// Range requests work for video seeking
	req := httptest.NewRequest(http.MethodGet, prefix+"/vivat-asset/"+asset.ID, nil)
	req.Header.Set("Range", "bytes=0-3")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent || rec.Body.String() != "fake" {
		t.Fatalf("asset range = %d %q", rec.Code, rec.Body.String())
	}
	// bogus asset ids are refused
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, prefix+"/vivat-asset/asset_nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset status = %d", rec.Code)
	}
}
