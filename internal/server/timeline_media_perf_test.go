package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// Browser <video> elements only scrub/seek properly when the blob answers
// Range requests; /api/assets/<id>/blob must stream with ServeContent.
func TestAssetBlobSupportsRange(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()
	store := assets.NewStore(config.Home())
	data := bytes.Repeat([]byte("0123456789"), 400) // 4000 bytes
	asset, err := store.PutBytes(data, "video/mp4", assets.Source{Kind: "upload"})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/assets/"+asset.ID+"/blob", nil)
	req.Host = "127.0.0.1:11435"
	req.Header.Set("Range", "bytes=100-199")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent {
		t.Fatalf("range status = %d, want 206 (%s)", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Range"); got != "bytes 100-199/4000" {
		t.Fatalf("Content-Range = %q", got)
	}
	if !bytes.Equal(rec.Body.Bytes(), data[100:200]) {
		t.Fatalf("range body mismatch (%d bytes)", rec.Body.Len())
	}
	if rec.Header().Get("ETag") == "" || rec.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("headers: etag=%q type=%q", rec.Header().Get("ETag"), rec.Header().Get("Content-Type"))
	}

	// An open-ended range (what <video> sends for the tail) works as well.
	req = httptest.NewRequest(http.MethodGet, "/api/assets/"+asset.ID+"/blob", nil)
	req.Host = "127.0.0.1:11435"
	req.Header.Set("Range", "bytes=3990-")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent || !bytes.Equal(rec.Body.Bytes(), data[3990:]) {
		t.Fatalf("tail range: %d (%d bytes)", rec.Code, rec.Body.Len())
	}
}

// /api/media caches the referenced-media set per timeline file and refreshes it
// when the file changes; revision polling reads the attribute without parsing.
func TestTimelineMediaCacheAndQuickRevision(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.bin"), []byte("AAAA"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.bin"), []byte("BBBB"), 0o644); err != nil {
		t.Fatal(err)
	}
	first := `<!doctype html>
<script type="text/tlml" id="timeline-source">
<timeline width="64" height="64" fps="30" revision="7">
  <track kind="video"><clip id="c1" src="a.bin" at="0s" for="1s"/></track>
</timeline>
</script>`
	file := filepath.Join(dir, timeline.DefaultSourceFile)
	if err := os.WriteFile(file, []byte(first), 0o644); err != nil {
		t.Fatal(err)
	}
	if rev, ok, err := timeline.QuickRevision(file); err != nil || !ok || rev != 7 {
		t.Fatalf("QuickRevision = %d %v %v, want 7 true nil", rev, ok, err)
	}
	srv := New()

	rec, payload := doServerJSON(t, srv, http.MethodGet, "/api/timeline/revision?path="+url.QueryEscape(dir), nil)
	if rec.Code != http.StatusOK || payload["revision"].(float64) != 7 {
		t.Fatalf("revision: %d %s", rec.Code, rec.Body.String())
	}

	getMedia := func(name string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/media?path="+url.QueryEscape(name)+"&timeline="+url.QueryEscape(dir), nil))
		return rec
	}
	if rec := getMedia("a.bin"); rec.Code != http.StatusOK || rec.Body.String() != "AAAA" {
		t.Fatalf("a.bin: %d %q", rec.Code, rec.Body.String())
	}
	if rec := getMedia("b.bin"); rec.Code != http.StatusForbidden {
		t.Fatalf("b.bin before edit: %d, want 403", rec.Code)
	}
	// Editing the file (new revision + a new referenced clip) refreshes the cache.
	second := `<!doctype html>
<script type="text/tlml" id="timeline-source">
<timeline width="64" height="64" fps="30" revision="8">
  <track kind="video">
    <clip id="c1" src="a.bin" at="0s" for="1s"/>
    <clip id="c2" src="b.bin" at="1s" for="1s"/>
  </track>
</timeline>
</script>`
	if err := os.WriteFile(file, []byte(second), 0o644); err != nil {
		t.Fatal(err)
	}
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/timeline/revision?path="+url.QueryEscape(dir), nil)
	if rec.Code != http.StatusOK || payload["revision"].(float64) != 8 {
		t.Fatalf("revision after edit: %d %s", rec.Code, rec.Body.String())
	}
	if rec := getMedia("b.bin"); rec.Code != http.StatusOK || rec.Body.String() != "BBBB" {
		t.Fatalf("b.bin after edit: %d %q", rec.Code, rec.Body.String())
	}
}

// apply / restore carry the written document in their responses so the NLE
// skips the follow-up GET /api/timeline/doc after every edit and undo/redo.
func TestApplyAndRestoreReturnDoc(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	base := &timeline.Document{Width: 64, Height: 64, FPS: 30, Revision: 1, Tracks: []timeline.Track{
		{Kind: "video"}, {Kind: "caption"},
	}}
	if err := os.WriteFile(filepath.Join(dir, timeline.DefaultSourceFile), []byte(timeline.PrintTLML(base)), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := New()
	rec, payload := doServerJSON(t, srv, http.MethodPost, "/api/timeline/apply", map[string]any{
		"path": dir,
		"ops":  []any{map[string]any{"op": "add_overlay", "text": "hi", "at": 0, "for": 1, "preset": "subtitle"}},
	})
	if rec.Code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body.String())
	}
	applied, ok := payload["doc"].(map[string]any)
	if !ok || applied["revision"].(float64) != 2 {
		t.Fatalf("apply response doc = %v", payload["doc"])
	}
	if tracks, _ := applied["tracks"].([]any); len(tracks) != 2 {
		t.Fatalf("apply response doc tracks = %v", applied["tracks"])
	}

	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/timeline/restore", map[string]any{"path": dir, "doc": base})
	if rec.Code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("restore: %d %s", rec.Code, rec.Body.String())
	}
	restored, ok := payload["doc"].(map[string]any)
	if !ok || restored["revision"].(float64) != 3 {
		t.Fatalf("restore response doc = %v", payload["doc"])
	}
}
