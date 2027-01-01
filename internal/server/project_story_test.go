package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/vivat-ai/vivat/internal/project"
)

func TestProjectStoryAPIRelation(t *testing.T) {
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
	rec := post("/api/project", map[string]any{"name": "StoryAPIFlow"})
	if rec.Code != 201 {
		t.Fatalf("create project status=%d body=%s", rec.Code, rec.Body.String())
	}
	// Create story inside the project.
	rec = post("/api/project/story/create", map[string]any{"project": "StoryAPIFlow", "name": "第 1 集", "form": "script"})
	if rec.Code != 201 {
		t.Fatalf("create story status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		OK    bool `json:"ok"`
		Story struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"story"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || !created.OK || created.Story.ID == "" || created.Story.Name != "第 1 集" {
		t.Fatalf("story create payload = %s (%v)", rec.Body.String(), err)
	}
	if _, err := os.Stat(created.Story.Path); err != nil {
		t.Fatalf("story script missing: %v", err)
	}
	// Project state includes the story.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/project?name=StoryAPIFlow", nil))
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"stories":[`)) || !bytes.Contains(rec.Body.Bytes(), []byte(created.Story.ID)) {
		t.Fatalf("project state = status %d body %s", rec.Code, rec.Body.String())
	}
	// Project story -> project timeline registers storyId/storyRevision.
	rec = post("/api/story/to-timeline", map[string]any{"project": "StoryAPIFlow", "story": created.Story.ID, "name": "第 1 集粗剪"})
	if rec.Code != 201 {
		t.Fatalf("story to-timeline status=%d body=%s", rec.Code, rec.Body.String())
	}
	var tl struct {
		OK       bool `json:"ok"`
		Timeline struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			StoryID       string `json:"storyId"`
			StoryRevision int    `json:"storyRevision"`
		} `json:"timeline"`
		Result struct {
			Path string `json:"path"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &tl); err != nil || !tl.OK || tl.Timeline.ID == "" || tl.Timeline.StoryID != created.Story.ID || tl.Result.Path == "" {
		t.Fatalf("to-timeline payload = %s (%v)", rec.Body.String(), err)
	}
	p, err := project.ResolveStoredProject("StoryAPIFlow")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Info().Stories) != 1 || len(p.Info().Stories[0].TimelineIDs) != 1 || p.Info().Stories[0].TimelineIDs[0] != tl.Timeline.ID {
		t.Fatalf("project story timeline link = %+v", p.Info().Stories)
	}
	// Referenced story cannot be removed.
	rec = post("/api/project/story/remove", map[string]any{"project": "StoryAPIFlow", "id": created.Story.ID})
	if rec.Code != 400 {
		t.Fatalf("remove referenced story status=%d body=%s", rec.Code, rec.Body.String())
	}
	// Remove the derived timeline, then story removal succeeds.
	rec = post("/api/project/timeline/remove", map[string]any{"project": "StoryAPIFlow", "id": tl.Timeline.ID})
	if rec.Code != 200 {
		t.Fatalf("remove timeline status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = post("/api/project/story/remove", map[string]any{"project": "StoryAPIFlow", "id": created.Story.ID})
	if rec.Code != 200 {
		t.Fatalf("remove story status=%d body=%s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(created.Story.Path); !os.IsNotExist(err) {
		t.Fatalf("story file should be removed: %v", err)
	}
}
