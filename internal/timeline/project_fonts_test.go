package timeline

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectFontInjection(t *testing.T) {
	root := t.TempDir()
	fontsDir := filepath.Join(root, "fonts")
	if err := os.MkdirAll(fontsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fontBytes := []byte("fake-ttf-bytes")
	if err := os.WriteFile(filepath.Join(fontsDir, "noto-sans-sc.ttf"), fontBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	cut := filepath.Join(root, "cut")
	if err := os.MkdirAll(cut, 0o755); err != nil {
		t.Fatal(err)
	}
	fonts, files := collectProjectFonts(cut)
	if len(fonts) != 1 || fonts[0].Family != "noto-sans-sc" || fonts[0].URLName != "noto-sans-sc.ttf" {
		t.Fatalf("fonts = %+v", fonts)
	}
	names := strings.Join(fonts[0].Names, ",")
	for _, want := range []string{"noto-sans-sc", "Noto Sans SC", "思源黑体", "Source Han Sans SC"} {
		if !strings.Contains(names, want) {
			t.Fatalf("font names missing %q: %s", want, names)
		}
	}
	if _, ok := files["noto-sans-sc.ttf"]; !ok {
		t.Fatalf("files = %v", files)
	}
	css := fontFaceStyle(fonts)
	if !strings.Contains(css, `@font-face{font-family:"noto-sans-sc";src:url("/fonts/noto-sans-sc.ttf")`) ||
		!strings.Contains(css, `@font-face{font-family:"Noto Sans SC";src:url("/fonts/noto-sans-sc.ttf")`) {
		t.Fatalf("css = %s", css)
	}
	boot := fontLoadBootstrap("/snapshot-page.js", fonts)
	if !strings.Contains(boot, "document.fonts.load") || !strings.Contains(boot, "/snapshot-page.js") || !strings.Contains(boot, "思源黑体") {
		t.Fatalf("bootstrap = %s", boot)
	}
	if got := fontLoadBootstrap("/snapshot-page.js", nil); got != `<script src="/snapshot-page.js"></script>` {
		t.Fatalf("plain bootstrap = %s", got)
	}

	// page HTML + font serving on both hosts
	for _, handler := range []http.Handler{
		snapshotHandler(fonts, files),
		exportHandler([]byte(`{}`), &exportState{}, fonts, files),
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/page.html", nil))
		body := rec.Body.String()
		if rec.Code != 200 || !strings.Contains(body, `font-family:"noto-sans-sc"`) || !strings.Contains(body, "document.fonts.load") {
			t.Fatalf("page.html = %d: %s", rec.Code, body[:min(len(body), 300)])
		}
		if strings.Contains(body, `<script src="/snapshot-page.js"></script>`) || strings.Contains(body, `<script src="/export-page.js"></script>`) {
			t.Fatal("page script must be loaded after fonts when fonts exist")
		}
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/fonts/noto-sans-sc.ttf", nil))
		if rec.Code != 200 || rec.Body.String() != string(fontBytes) || rec.Header().Get("Content-Type") != "font/ttf" {
			t.Fatalf("font response = %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
		}
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/fonts/unknown.ttf", nil))
		if rec.Code != 404 {
			t.Fatalf("unknown font status = %d", rec.Code)
		}
	}
}

func TestProjectRootFontsWithManifest(t *testing.T) {
	root := filepath.Join(t.TempDir(), "fontproj")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "vivat.project.json"), []byte(`{"kind":"vivat.project","schemaVersion":1,"name":"P","defaultTimeline":"fontproj","timelines":[{"id":"fontproj","title":"P","path":"fontproj/index.tlml.html"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	fontsDir := filepath.Join(root, "fonts")
	if err := os.MkdirAll(fontsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fontsDir, "noto-sans-sc.ttf"), []byte("font-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	cut := filepath.Join(root, "fontproj")
	if err := os.MkdirAll(cut, 0o755); err != nil {
		t.Fatal(err)
	}
	fonts, files := collectProjectFonts(cut)
	if len(fonts) != 1 || fonts[0].Family != "noto-sans-sc" || files["noto-sans-sc.ttf"] == "" {
		t.Fatalf("project root fonts = %+v, files = %v", fonts, files)
	}
}
