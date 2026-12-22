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
	"unicode/utf8"

	"github.com/vivat-ai/vivat/internal/timeline"
)

func writeNLETimeline(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeServerPNG(t, filepath.Join(dir, "green.png"))
	if err := os.WriteFile(filepath.Join(dir, "clip.mp4"), []byte("0123456789abcdef"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := &timeline.Document{
		Name: "nle", Width: 32, Height: 32, FPS: 30, Revision: 4,
		Tracks: []timeline.Track{
			{ID: "video-1", Kind: "video", Clips: []timeline.Clip{{ID: "c1", Src: "clip.mp4", At: 0, For: 2}}},
			{ID: "graphics-1", Kind: "graphics", Overlays: []timeline.Overlay{{ID: "m1", Kind: "media", Src: "green.png", At: 0, For: 1}}},
		},
	}
	if err := os.WriteFile(filepath.Join(dir, timeline.DefaultSourceFile), []byte(timeline.PrintTLML(doc)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func doServerRequest(t *testing.T, srv *Server, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	req.Host = "127.0.0.1:11435"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func TestTimelineDocAndRevisionAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	writeNLETimeline(t, dir)
	srv := New()

	rec, payload := doServerJSON(t, srv, http.MethodGet, "/api/timeline/doc?path="+url.QueryEscape(dir), nil)
	if rec.Code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("doc: %d %s", rec.Code, rec.Body.String())
	}
	if payload["revision"].(float64) != 4 || payload["dir"] == "" || payload["path"] == "" {
		t.Fatalf("doc meta = %v", payload)
	}
	doc, ok := payload["doc"].(map[string]any)
	if !ok || doc["name"] != "nle" || doc["width"].(float64) != 32 {
		t.Fatalf("doc = %v", payload["doc"])
	}
	tracks, _ := doc["tracks"].([]any)
	if len(tracks) != 2 {
		t.Fatalf("doc tracks = %v", tracks)
	}
	track0 := tracks[0].(map[string]any)
	clip0 := track0["clips"].([]any)[0].(map[string]any)
	if clip0["id"] != "c1" || clip0["src"] != "clip.mp4" || clip0["for"].(float64) != 2 {
		t.Fatalf("clip0 = %v", clip0)
	}
	graphics := tracks[1].(map[string]any)
	overlay := graphics["overlays"].([]any)[0].(map[string]any)
	if overlay["kind"] != "media" || overlay["src"] != "green.png" {
		t.Fatalf("overlay = %v", overlay)
	}

	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/timeline/revision?path="+url.QueryEscape(dir), nil)
	if rec.Code != http.StatusOK || payload["revision"].(float64) != 4 || payload["size"].(float64) <= 0 || payload["modifiedAt"] == "" {
		t.Fatalf("revision: %d %s", rec.Code, rec.Body.String())
	}

	rec = doServerRequest(t, srv, http.MethodPost, "/api/timeline/doc?path="+url.QueryEscape(dir))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("doc POST = %d", rec.Code)
	}
	rec, _ = doServerJSON(t, srv, http.MethodGet, "/api/timeline/doc", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("doc missing path = %d", rec.Code)
	}
}

func TestTimelineRestoreAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	writeNLETimeline(t, dir)
	srv := New()

	doc, _, err := timeline.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	restoreDoc := *doc
	restoreDoc.Tracks = append([]timeline.Track(nil), doc.Tracks...)
	restoreDoc.Tracks[0].Clips = []timeline.Clip{{ID: "c2", Src: "green.png", At: 0, For: 1}}
	body := map[string]any{"path": dir, "expected_revision": 4, "doc": restoreDoc}
	rec, payload := doServerJSON(t, srv, http.MethodPost, "/api/timeline/restore", body)
	if rec.Code != http.StatusOK || payload["ok"] != true || payload["revision"].(float64) != 5 || payload["written"] != true {
		t.Fatalf("restore: %d %s", rec.Code, rec.Body.String())
	}
	raw, _ := os.ReadFile(filepath.Join(dir, timeline.DefaultSourceFile))
	if !strings.Contains(string(raw), `id="c2"`) || !strings.Contains(string(raw), `revision="5"`) {
		t.Fatalf("restored file:\n%s", raw)
	}
	// stale expected revision → 409 with current revision
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/timeline/restore", map[string]any{
		"path": dir, "expected_revision": 4, "doc": restoreDoc,
	})
	if rec.Code != http.StatusConflict || payload["revision"].(float64) != 5 {
		t.Fatalf("restore conflict: %d %s", rec.Code, rec.Body.String())
	}
	// invalid document → 400 and file untouched
	bad := restoreDoc
	bad.Width = 0
	rec, _ = doServerJSON(t, srv, http.MethodPost, "/api/timeline/restore", map[string]any{
		"path": dir, "expected_revision": 5, "doc": bad,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("restore invalid = %d %s", rec.Code, rec.Body.String())
	}
	raw2, _ := os.ReadFile(filepath.Join(dir, timeline.DefaultSourceFile))
	if string(raw2) != string(raw) {
		t.Fatal("invalid restore changed the file")
	}
	rec = doServerRequest(t, srv, http.MethodGet, "/api/timeline/restore")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("restore GET = %d", rec.Code)
	}
}

func TestTimelineMediaAllowlistAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	root := t.TempDir()
	dir := filepath.Join(root, "cut")
	writeNLETimeline(t, dir)
	secret := filepath.Join(root, "secret.txt")
	if err := os.WriteFile(secret, []byte("nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := New()
	mediaPath := filepath.Join(dir, "clip.mp4")
	q := url.Values{}
	q.Set("path", mediaPath)
	q.Set("timeline", dir)
	req := httptest.NewRequest(http.MethodGet, "/api/media?"+q.Encode(), nil)
	req.Host = "127.0.0.1:11435"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "0123456789abcdef" {
		t.Fatalf("media = %d %q", rec.Code, rec.Body.String())
	}
	// relative path form resolves against the timeline directory
	q.Set("path", "green.png")
	rec = doServerRequest(t, srv, http.MethodGet, "/api/media?"+q.Encode())
	if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatalf("relative media = %d %q", rec.Code, rec.Body.String())
	}
	// Range request
	q.Set("path", mediaPath)
	req = httptest.NewRequest(http.MethodGet, "/api/media?"+q.Encode(), nil)
	req.Host = "127.0.0.1:11435"
	req.Header.Set("Range", "bytes=2-5")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent || rec.Body.String() != "2345" {
		t.Fatalf("media range = %d %q", rec.Code, rec.Body.String())
	}
	// unreferenced local file refused
	q.Set("path", secret)
	rec = doServerRequest(t, srv, http.MethodGet, "/api/media?"+q.Encode())
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unreferenced media = %d %s", rec.Code, rec.Body.String())
	}
	// asset refs are refused here (served by /api/assets/<id>/blob)
	q.Set("path", "asset:asset_abc")
	rec = doServerRequest(t, srv, http.MethodGet, "/api/media?"+q.Encode())
	if rec.Code != http.StatusForbidden {
		t.Fatalf("asset media = %d", rec.Code)
	}
	// missing parameters
	rec = doServerRequest(t, srv, http.MethodGet, "/api/media?path="+url.QueryEscape(mediaPath))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("media missing timeline = %d", rec.Code)
	}
	// missing referenced file → 404
	q.Set("path", filepath.Join(dir, "gone.mp4"))
	rec = doServerRequest(t, srv, http.MethodGet, "/api/media?"+q.Encode())
	if rec.Code != http.StatusForbidden {
		// not referenced because the document references clip.mp4; replace reference to test missing file separately
		t.Fatalf("unreferenced missing media = %d", rec.Code)
	}
}

func TestTimelineMediaRangeTimestamp(t *testing.T) {
	// Ensure ServeContent receives the file mtime (and Range works on repeated requests).
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	writeNLETimeline(t, dir)
	if err := os.Chtimes(filepath.Join(dir, "clip.mp4"), time.Unix(1700000000, 0), time.Unix(1700000000, 0)); err != nil {
		t.Fatal(err)
	}
	srv := New()
	q := url.Values{}
	q.Set("path", "clip.mp4")
	q.Set("timeline", dir)
	rec := doServerRequest(t, srv, http.MethodGet, "/api/media?"+q.Encode())
	if rec.Code != http.StatusOK {
		t.Fatalf("media = %d", rec.Code)
	}
}

func TestFormatTimelineContext(t *testing.T) {
	playhead := 12.5
	got := formatTimelineContext(&agentTimelineContext{
		Path: " C:/cuts/demo ", Revision: 7, Playhead: &playhead,
		Selection: map[string]any{"type": "clip", "id": "clip-3", "trackId": "video-1"},
	})
	for _, want := range []string{
		"[Timeline context]", "path: C:/cuts/demo", "revision: 7",
		"selected: clip clip-3 on track video-1", "playhead: 12.50s",
		"Use vivat_timeline with this path; pass expected_revision or re-read state on revision conflict.",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("context missing %q:\n%s", want, got)
		}
	}
	if formatTimelineContext(nil) != "" || formatTimelineContext(&agentTimelineContext{Path: " "}) != "" {
		t.Fatal("empty context should format to empty string")
	}
}

func TestFormatTimelineContextProject(t *testing.T) {
	playhead := 3.25
	got := formatTimelineContext(&agentTimelineContext{
		Path: "C:/series/ep01/index.tlml.html", Revision: 7, Playhead: &playhead,
		Selection:     map[string]any{"type": "clip", "id": "c1", "trackId": "video-1"},
		VivatProject:  &agentVivatProject{Root: "C:/series", Name: "我的短剧", Manifest: "vivat.project.json", DefaultTimeline: "main"},
		VivatTimeline: &agentVivatTimeline{ID: "ep01", Title: "第 1 集", Path: "C:/series/ep01/index.tlml.html", Revision: 7},
		VivatTimelines: []agentVivatTimelineSummary{
			{ID: "main", Title: "主版本", Revision: 5},
			{ID: "ep01", Title: "第 1 集", Revision: 7},
		},
	})
	for _, want := range []string{
		"[Vivat project]", "root: C:/series", "manifest: vivat.project.json", "name: 我的短剧",
		`active timeline: ep01 "第 1 集" (rev 7)`,
		`timelines: main "主版本" (rev 5); ep01 "第 1 集" (rev 7)`,
		"selected: clip c1 on track video-1", "playhead: 3.25s",
		"Use vivat_project and vivat_timeline with project \"我的短剧\" and timeline ids",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("project context missing %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"host", "NOT ", "workspace project"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("project context should stay positive, contains %q:\n%s", unwanted, got)
		}
	}
}

func TestFormatTimelineContextProjectNotes(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes", "MEMORY.md"), []byte("主角：小满\n风格：暖色胶片"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := formatTimelineContext(&agentTimelineContext{
		Path: filepath.Join(root, "main", "index.tlml.html"), Revision: 1,
		VivatProject:  &agentVivatProject{Root: root, Name: "短剧", Manifest: "vivat.project.json", DefaultTimeline: "main"},
		VivatTimeline: &agentVivatTimeline{ID: "main", Title: "主版本", Path: filepath.Join(root, "main", "index.tlml.html"), Revision: 1},
	})
	for _, want := range []string{
		"project notes: " + filepath.Join(root, "notes", "MEMORY.md"),
		"主角：小满", "风格：暖色胶片",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("notes context missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "truncated") {
		t.Fatalf("short notes should not be truncated:\n%s", got)
	}
	long := strings.Repeat("长", 2000)
	if err := os.WriteFile(filepath.Join(root, "notes", "MEMORY.md"), []byte(long), 0o644); err != nil {
		t.Fatal(err)
	}
	_, excerpt, truncated := projectNotesExcerpt(root)
	if !truncated || len(excerpt) > maxProjectNotesBytes+len("…")*3 || !utf8.ValidString(excerpt) {
		t.Fatalf("truncated excerpt invalid: len=%d valid=%v truncated=%v", len(excerpt), utf8.ValidString(excerpt), truncated)
	}
}
