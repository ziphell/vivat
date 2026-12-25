package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func writeServerPNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{R: 0, G: 255, B: 0, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func doServerJSON(t *testing.T, srv *Server, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var reader *strings.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = strings.NewReader(string(raw))
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, reader)
	req.Host = "127.0.0.1:11616"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var payload map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &payload)
	return rec, payload
}

func TestTimelineStateAndApplyAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	writeServerPNG(t, filepath.Join(dir, "green.png"))
	doc := &timeline.Document{Width: 32, Height: 32, FPS: 30, Revision: 1, Tracks: []timeline.Track{
		{Kind: "video"}, {Kind: "caption"},
	}}
	if err := os.WriteFile(filepath.Join(dir, timeline.DefaultSourceFile), []byte(timeline.PrintTLML(doc)), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := New()

	rec, payload := doServerJSON(t, srv, http.MethodGet, "/api/timeline/state?path="+url.QueryEscape(dir), nil)
	if rec.Code != http.StatusOK || payload["ok"] != true || payload["revision"].(float64) != 1 {
		t.Fatalf("state: %d %s", rec.Code, rec.Body.String())
	}

	ops := []any{
		map[string]any{"op": "add_clip", "id": "c1", "src": "green.png", "at": 0, "for": 2},
		map[string]any{"op": "add_overlay", "text": "Hello vivat", "at": 0, "for": 2, "preset": "subtitle"},
	}
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/timeline/apply", map[string]any{
		"path": dir, "ops": ops, "expected_revision": 1,
	})
	if rec.Code != http.StatusOK || payload["revision"].(float64) != 2 || payload["written"] != true {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body.String())
	}
	if d, _ := payload["diff"].(string); !strings.Contains(d, `+    <clip id="c1"`) {
		t.Fatalf("apply diff = %q", payload["diff"])
	}
	created, _ := payload["createdIds"].(map[string]any)
	createdClips, _ := created["clips"].([]any)
	if len(createdClips) != 1 || createdClips[0] != "c1" {
		t.Fatalf("createdIds = %+v", payload["createdIds"])
	}
	if overlays, _ := created["overlays"].([]any); len(overlays) != 1 {
		t.Fatalf("createdIds.overlays = %+v", created["overlays"])
	}

	// stale revision → 409 with the current revision
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/timeline/apply", map[string]any{
		"path": dir, "ops": []any{map[string]any{"op": "remove_clip", "id": "c1"}}, "expected_revision": 1,
	})
	if rec.Code != http.StatusConflict || payload["revision"].(float64) != 2 {
		t.Fatalf("conflict: %d %s", rec.Code, rec.Body.String())
	}

	// dry-run does not write
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/timeline/apply", map[string]any{
		"path": dir, "ops": []any{map[string]any{"op": "remove_clip", "id": "c1"}}, "dry_run": true,
	})
	if rec.Code != http.StatusOK || payload["dryRun"] != true || payload["written"] != false {
		t.Fatalf("dry-run: %d %s", rec.Code, rec.Body.String())
	}
	raw, _ := os.ReadFile(filepath.Join(dir, timeline.DefaultSourceFile))
	if !strings.Contains(string(raw), `id="c1"`) {
		t.Fatal("dry-run changed the file")
	}

	// bad ops → 400
	rec, _ = doServerJSON(t, srv, http.MethodPost, "/api/timeline/apply", map[string]any{
		"path": dir, "ops": []any{map[string]any{"op": "nope"}},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad op: %d %s", rec.Code, rec.Body.String())
	}

	// GET is required for state, POST for apply
	rec, _ = doServerJSON(t, srv, http.MethodPost, "/api/timeline/state?path="+url.QueryEscape(dir), map[string]any{})
	if rec.Code != http.StatusOK {
		t.Fatalf("state POST should still answer (handler ignores method): %d", rec.Code)
	}
	rec, _ = doServerJSON(t, srv, http.MethodGet, "/api/timeline/apply", nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("apply GET: %d", rec.Code)
	}
}

func TestTimelineRenderAPI(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	host.Close()
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	writeServerPNG(t, filepath.Join(dir, "green.png"))
	doc := &timeline.Document{Width: 32, Height: 32, FPS: 30, Revision: 1, Tracks: []timeline.Track{
		{Kind: "video", Clips: []timeline.Clip{{ID: "c1", Src: "green.png", At: 0, For: 1}}},
	}}
	if err := os.WriteFile(filepath.Join(dir, timeline.DefaultSourceFile), []byte(timeline.PrintTLML(doc)), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := New()

	rec, payload := doServerJSON(t, srv, http.MethodPost, "/api/timeline/snapshot", map[string]any{"path": dir, "at": 0.5})
	if rec.Code != http.StatusOK || payload["ok"] != true || payload["mime"] != "image/jpeg" {
		t.Fatalf("snapshot: %d %s", rec.Code, rec.Body.String())
	}
	// Preview renders are returned inline as a data URL and never enter the asset library.
	if _, has := payload["asset"]; has {
		t.Fatalf("snapshot must not create a library asset: %v", payload["asset"])
	}
	dataURL, _ := payload["dataUrl"].(string)
	if !strings.HasPrefix(dataURL, "data:image/jpeg;base64,") || len(dataURL) < 200 {
		t.Fatalf("snapshot dataUrl = %v", dataURL)
	}
	if list, lerr := assets.NewStore(config.Home()).List(); lerr != nil || len(list) != 0 {
		t.Fatalf("snapshot preview polluted the asset library: %d (%v)", len(list), lerr)
	}

	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/timeline/storyboard", map[string]any{"path": dir, "every": 0.5, "columns": 2, "tile_width": 32})
	if rec.Code != http.StatusOK || payload["ok"] != true || payload["mime"] != "image/png" || payload["frames"].(float64) != 2 {
		t.Fatalf("storyboard: %d %s", rec.Code, rec.Body.String())
	}
	if sbURL, _ := payload["dataUrl"].(string); !strings.HasPrefix(sbURL, "data:image/png;base64,") {
		t.Fatalf("storyboard dataUrl = %v", payload["dataUrl"])
	}
	if list, lerr := assets.NewStore(config.Home()).List(); lerr != nil || len(list) != 0 {
		t.Fatalf("storyboard preview polluted the asset library: %d (%v)", len(list), lerr)
	}

	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/timeline/export", map[string]any{"path": dir, "container": "mp4", "quality": "low"})
	if rec.Code != http.StatusOK || payload["ok"] != true || payload["mime"] != "video/mp4" {
		t.Fatalf("export: %d %s", rec.Code, rec.Body.String())
	}
	expAsset, _ := payload["asset"].(map[string]any)
	if expAsset == nil || expAsset["mediaType"] != "video" {
		t.Fatalf("export asset = %v", payload["asset"])
	}

	// unknown path → 400
	rec, _ = doServerJSON(t, srv, http.MethodPost, "/api/timeline/snapshot", map[string]any{"path": filepath.Join(dir, "nope")})
	if rec.Code != http.StatusBadGateway && rec.Code != http.StatusBadRequest {
		t.Fatalf("missing timeline: %d %s", rec.Code, rec.Body.String())
	}
}
