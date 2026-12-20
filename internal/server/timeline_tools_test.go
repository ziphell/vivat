package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/timeline"
)

func TestTimelinePreviewAndCheckRoutes(t *testing.T) {
	dir := t.TempDir()
	assetPath := filepath.Join(dir, "clip.txt")
	if err := os.WriteFile(assetPath, []byte("asset-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := &timeline.Document{Width: 320, Height: 200, FPS: 30, Revision: 1, Tracks: []timeline.Track{
		{ID: "video-1", Kind: "video", Clips: []timeline.Clip{{ID: "c1", Src: "clip.txt", At: 0, For: 2}}},
	}}
	// old-style source without the runtime script tag: the preview route injects it
	src := `<!doctype html><meta charset="utf-8">
<script type="text/tlml" id="timeline-source">
` + strings.SplitN(timeline.PrintTLML(doc), `<script type="text/tlml" id="timeline-source">`, 2)[1]
	// timeline.PrintTLML ends with </script>; rebuild our own wrapper instead
	src = `<!doctype html><meta charset="utf-8">
<script type="text/tlml" id="timeline-source">
<timeline width="320" height="200" fps="30" revision="1"><track kind="video" id="video-1"><clip id="c1" src="clip.txt" at="0s" for="2s"/></track></timeline>
</script>`
	if err := os.WriteFile(filepath.Join(dir, timeline.DefaultSourceFile), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := New()

	// check
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/timeline/check?path="+url.QueryEscape(dir), nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("check: %d %s", rec.Code, rec.Body.String())
	}

	// preview info → same-origin url
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/timeline/preview?path="+url.QueryEscape(dir), nil))
	if rec.Code != 200 {
		t.Fatalf("preview info: %d %s", rec.Code, rec.Body.String())
	}
	var info struct {
		OK  bool   `json:"ok"`
		URL string `json:"url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil || !info.OK || !strings.HasPrefix(info.URL, "/api/timeline/preview/") || !strings.HasSuffix(info.URL, "/index.tlml.html") {
		t.Fatalf("preview info = %s (%v)", rec.Body.String(), err)
	}

	// the page (runtime script injected), the runtime bundle and a media file all resolve under the prefix
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, info.URL, nil))
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") || !strings.Contains(rec.Body.String(), `src="timeline-runtime.js"`) {
		t.Fatalf("preview page: %d %s", rec.Code, rec.Body.String())
	}
	prefix := strings.TrimSuffix(info.URL, "/index.tlml.html")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, prefix+"/timeline-runtime.js", nil))
	if rec.Code != 200 || rec.Body.Len() < 1000 || !strings.Contains(rec.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("runtime: %d len=%d ct=%s", rec.Code, rec.Body.Len(), rec.Header().Get("Content-Type"))
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, prefix+"/clip.txt", nil))
	body, _ := io.ReadAll(rec.Body)
	if rec.Code != 200 || string(body) != "asset-bytes" {
		t.Fatalf("bundle file: %d %q", rec.Code, body)
	}
	// traversal outside the bundle is refused
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, prefix+"/..%2f..%2fsecret.txt", nil))
	if rec.Code == 200 {
		t.Fatalf("traversal served: %d", rec.Code)
	}
}
