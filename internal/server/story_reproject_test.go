package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStoryReprojectAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()
	h := srv.Handler()
	post := func(path string, body any) *httptest.ResponseRecorder {
		data, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := post("/api/project", map[string]any{"name": "ReprojectAPI"}); rec.Code != 201 {
		t.Fatalf("create project status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := post("/api/project/story/create", map[string]any{"project": "ReprojectAPI", "name": "第 1 集", "form": "script"}); rec.Code != 201 {
		t.Fatalf("create story status=%d body=%s", rec.Code, rec.Body.String())
	}
	var proj struct {
		Stories []struct {
			ID string `json:"id"`
		} `json:"stories"`
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/project?name=ReprojectAPI", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &proj); err != nil || len(proj.Stories) != 1 {
		t.Fatalf("project = %s (%v)", rec.Body.String(), err)
	}
	storyID := proj.Stories[0].ID
	if rec := post("/api/story/to-timeline", map[string]any{"project": "ReprojectAPI", "story": storyID, "name": "第 1 集粗剪"}); rec.Code != 201 {
		t.Fatalf("to-timeline status=%d body=%s", rec.Code, rec.Body.String())
	}
	// Already at the current story revision -> skipped.
	rec = post("/api/story/reproject", map[string]any{"project": "ReprojectAPI", "timeline": "第 1 集粗剪", "story": storyID})
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"skipped":true`)) {
		t.Fatalf("reproject skip status=%d body=%s", rec.Code, rec.Body.String())
	}
	// force=true reprojects even when revisions match.
	rec = post("/api/story/reproject", map[string]any{"project": "ReprojectAPI", "timeline": "第 1 集粗剪", "story": storyID, "force": true})
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"skipped":false`)) || !bytes.Contains(rec.Body.Bytes(), []byte(`"timelineId"`)) {
		t.Fatalf("reproject force status=%d body=%s", rec.Code, rec.Body.String())
	}
	// Missing timeline is a validation error.
	if rec := post("/api/story/reproject", map[string]any{"project": "ReprojectAPI", "story": storyID}); rec.Code != 400 {
		t.Fatalf("reproject missing timeline status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := post("/api/story/reproject", map[string]any{"project": "ReprojectAPI", "timeline": "nope", "story": storyID}); rec.Code != 404 {
		t.Fatalf("reproject unknown timeline status=%d body=%s", rec.Code, rec.Body.String())
	}
}
