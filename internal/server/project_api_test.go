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

	"github.com/vivat-ai/vivat/internal/project"
)

func TestProjectAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()

	rec, payload := doServerJSON(t, srv, http.MethodPost, "/api/project", map[string]any{
		"name": "我的短剧", "width": 1280, "height": 720, "fps": 25,
	})
	defaultID, _ := payload["defaultTimeline"].(string)
	if rec.Code != http.StatusCreated || payload["name"] != "我的短剧" || len(defaultID) != 8 || !strings.HasPrefix(defaultID, "t") {
		t.Fatalf("project init: %d %s", rec.Code, rec.Body.String())
	}
	root := payload["root"].(string)
	if _, err := os.Stat(filepath.Join(root, project.ManifestFileName)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, defaultID, "index.tlml.html")); err != nil {
		t.Fatal(err)
	}
	// duplicate create → 409
	rec, _ = doServerJSON(t, srv, http.MethodPost, "/api/project", map[string]any{"name": "我的短剧"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate project: %d", rec.Code)
	}
	// GET project summary
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/project?name="+url.QueryEscape("我的短剧"), nil)
	if rec.Code != http.StatusOK || payload["ok"] != true || payload["name"] != "我的短剧" {
		t.Fatalf("project get: %d %s", rec.Code, rec.Body.String())
	}
	tls, _ := payload["timelines"].([]any)
	if len(tls) != 1 || tls[0].(map[string]any)["id"] != defaultID || tls[0].(map[string]any)["name"] != project.InitialTimelineName {
		t.Fatalf("timelines = %v", payload["timelines"])
	}

	// create timeline: label only; id is generated automatically
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/project/timeline/create", map[string]any{
		"project": "我的短剧", "name": "竖版 9:16", "width": 1080, "height": 1920,
	})
	if rec.Code != http.StatusCreated || payload["ok"] != true {
		t.Fatalf("timeline create: %d %s", rec.Code, rec.Body.String())
	}
	tl := payload["timeline"].(map[string]any)
	verticalID, _ := tl["id"].(string)
	if len(verticalID) != 8 || verticalID == defaultID || tl["name"] != "竖版 9:16" {
		t.Fatalf("timeline payload = %v", payload)
	}
	// explicit id is refused: ids are generated
	rec, _ = doServerJSON(t, srv, http.MethodPost, "/api/project/timeline/create", map[string]any{"project": "我的短剧", "id": "vertical", "name": "x"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("explicit create id status = %d", rec.Code)
	}

	// duplicate timeline with a local file copied; new id generated automatically
	extra := filepath.Join(root, verticalID, "poster.bin")
	if err := os.WriteFile(extra, []byte("poster"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/project/timeline/duplicate", map[string]any{
		"project": "我的短剧", "from": verticalID, "name": "第 1 集",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("duplicate: %d %s", rec.Code, rec.Body.String())
	}
	epID, _ := payload["timeline"].(map[string]any)["id"].(string)
	if len(epID) != 8 || epID == verticalID || epID == defaultID {
		t.Fatalf("duplicate payload = %v", payload)
	}
	if got, err := os.ReadFile(filepath.Join(root, epID, "poster.bin")); err != nil || string(got) != "poster" {
		t.Fatalf("copied poster = %q, %v", got, err)
	}
	rec, _ = doServerJSON(t, srv, http.MethodPost, "/api/project/timeline/duplicate", map[string]any{
		"project": "我的短剧", "from": verticalID, "to": "ep01",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("explicit duplicate id status = %d", rec.Code)
	}

	// rename
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/project/timeline/rename", map[string]any{
		"project": "我的短剧", "id": epID, "name": "第 1 集 · 初剪",
	})
	if rec.Code != http.StatusOK || payload["timeline"].(map[string]any)["name"] != "第 1 集 · 初剪" || payload["timeline"].(map[string]any)["id"] != epID {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body.String())
	}
	// every timeline can be renamed, including the initial/default one
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/project/timeline/rename", map[string]any{
		"project": "我的短剧", "id": defaultID, "name": "正片",
	})
	if rec.Code != http.StatusOK || payload["timeline"].(map[string]any)["name"] != "正片" {
		t.Fatalf("rename first: %d %s", rec.Code, rec.Body.String())
	}
	// reorder: moving ep to position 0 makes it the default timeline
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/project/timeline/move", map[string]any{
		"project": "我的短剧", "id": epID, "to": 0,
	})
	if rec.Code != http.StatusOK || payload["defaultTimeline"] != epID {
		t.Fatalf("move: %d %s", rec.Code, rec.Body.String())
	}
	if tls, _ := payload["timelines"].([]any); len(tls) != 3 || tls[0].(map[string]any)["id"] != epID || tls[1].(map[string]any)["id"] != defaultID {
		t.Fatalf("order after move = %v", payload["timelines"])
	}
	rec, _ = doServerJSON(t, srv, http.MethodPost, "/api/project/timeline/move", map[string]any{
		"project": "我的短剧", "id": epID, "to": 9,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("move out of range = %d", rec.Code)
	}
	// non-default then the current first can be removed; the last one refuses
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/project/timeline/remove", map[string]any{"project": "我的短剧", "id": verticalID})
	if rec.Code != http.StatusOK || payload["defaultTimeline"] != epID {
		t.Fatalf("remove vertical: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(root, verticalID)); !os.IsNotExist(err) {
		t.Fatalf("removed dir exists: %v", err)
	}
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/project/timeline/remove", map[string]any{"project": "我的短剧", "id": epID})
	if rec.Code != http.StatusOK || payload["defaultTimeline"] != defaultID {
		t.Fatalf("remove first = %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = doServerJSON(t, srv, http.MethodPost, "/api/project/timeline/remove", map[string]any{"project": "我的短剧", "id": defaultID})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("remove last = %d", rec.Code)
	}
	// unknown project → 404
	rec, _ = doServerJSON(t, srv, http.MethodGet, "/api/project?name=nope", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing project = %d", rec.Code)
	}
	// GET required for project listing; POST create only
	rec, _ = doServerJSON(t, srv, http.MethodGet, "/api/project/timeline/create", nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET create = %d", rec.Code)
	}
}

func TestProjectSharedAssetsMediaAndTemplates(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	p, err := project.CreateNamed("P", project.CreateOptions{Width: 320, Height: 180, FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	root := p.Root
	tlDir := filepath.Join(root, p.DefaultTimelineID())
	// shared media in project root, referenced as ../media/green.png from the default timeline
	writeServerPNG(t, filepath.Join(root, "media", "green.png"))
	doc := map[string]any{
		"width": 32, "height": 32, "fps": 30, "revision": 1,
		"tracks": []any{map[string]any{"kind": "video", "clips": []any{
			map[string]any{"id": "c1", "src": "../media/green.png", "at": 0, "for": 1},
		}}},
	}
	body, _ := json.Marshal(doc)
	rec, payload := doServerJSON(t, srvForTest(t), http.MethodPost, "/api/timeline/restore", map[string]any{
		"path": tlDir, "expected_revision": 1, "doc": json.RawMessage(body),
	})
	if rec.Code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("write doc: %d %s", rec.Code, rec.Body.String())
	}
	// /api/media accepts the project-relative source
	q := url.Values{}
	q.Set("path", "../media/green.png")
	q.Set("timeline", tlDir)
	rec = doServerRequest(t, srvForTest(t), http.MethodGet, "/api/media?"+q.Encode())
	if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatalf("project media = %d %q", rec.Code, rec.Body.String())
	}
	// project-shared motion template is visible to preview resources and MotionSourcesFor
	tpl := filepath.Join(root, "templates", "shared-card")
	if err := os.MkdirAll(tpl, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tpl, "component.json"), []byte(`{"version":1,"contentParams":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tpl, "component.js"), []byte("window.TimelineMotion.define({})"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := srvForTest(t)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/timeline/preview?path="+url.QueryEscape(tlDir), nil))
	var info struct {
		URL string `json:"url"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &info)
	prefix := strings.TrimSuffix(info.URL, "/index.tlml.html")
	rec = doServerRequest(t, srv, http.MethodGet, prefix+"/templates/shared-card/component.js")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "TimelineMotion") {
		t.Fatalf("project template preview = %d %q", rec.Code, rec.Body.String())
	}
	// ../media/green.png from the timeline page resolves to bundle/../media ->
	// <token>/media/green.png; the preview resource handler serves project media.
	rec = doServerRequest(t, srv, http.MethodGet, prefix+"/media/green.png")
	if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatalf("project media preview = %d (%d bytes)", rec.Code, rec.Body.Len())
	}
}

func srvForTest(t *testing.T) *Server {
	t.Helper()
	return New()
}

func TestProjectStoreAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()
	rec, payload := doServerJSON(t, srv, http.MethodPost, "/api/project", map[string]any{
		"name": "我的短剧", "width": 320, "height": 180, "fps": 24,
	})
	if rec.Code != http.StatusCreated || payload["name"] != "我的短剧" || payload["id"] == "" {
		t.Fatalf("create by name: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.HasPrefix(payload["root"].(string), project.StoreDir()) {
		t.Fatalf("project root not in store: %v", payload["root"])
	}
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/projects", nil)
	if rec.Code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("list projects: %d %s", rec.Code, rec.Body.String())
	}
	projects, _ := payload["projects"].([]any)
	if len(projects) != 1 || projects[0].(map[string]any)["name"] != "我的短剧" {
		t.Fatalf("projects = %v", payload["projects"])
	}
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/project?name="+url.QueryEscape("我的短剧"), nil)
	if rec.Code != http.StatusOK || payload["name"] != "我的短剧" {
		t.Fatalf("get by name: %d %s", rec.Code, rec.Body.String())
	}
	id := payload["id"].(string)
	origRoot := payload["root"]
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/project?id="+url.QueryEscape(id), nil)
	if rec.Code != http.StatusOK || payload["id"] != id {
		t.Fatalf("get by id: %d %s", rec.Code, rec.Body.String())
	}
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/project/timeline/create", map[string]any{
		"project": "我的短剧", "name": "竖版",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("timeline create by project name: %d %s", rec.Code, rec.Body.String())
	}
	if id, _ := payload["timeline"].(map[string]any)["id"].(string); len(id) != 8 {
		t.Fatalf("timeline create payload = %v", payload)
	}
	// duplicate name -> 409
	rec, _ = doServerJSON(t, srv, http.MethodPost, "/api/project", map[string]any{"name": "我的短剧"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate name = %d", rec.Code)
	}
	// missing name + path -> 400
	rec, _ = doServerJSON(t, srv, http.MethodPost, "/api/project", map[string]any{})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing name/path = %d", rec.Code)
	}
	// rename project: root/id stay; old name 404; empty name 400
	rec, payload = doServerJSON(t, srv, http.MethodPost, "/api/project/rename", map[string]any{"project": "我的短剧", "name": "新短剧"})
	if rec.Code != http.StatusOK || payload["name"] != "新短剧" || payload["id"] != id || payload["root"] != origRoot {
		t.Fatalf("rename project: %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = doServerJSON(t, srv, http.MethodGet, "/api/project?name="+url.QueryEscape("我的短剧"), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("old project name = %d", rec.Code)
	}
	rec, payload = doServerJSON(t, srv, http.MethodGet, "/api/project?name="+url.QueryEscape("新短剧"), nil)
	if rec.Code != http.StatusOK || payload["id"] != id {
		t.Fatalf("new project name: %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = doServerJSON(t, srv, http.MethodPost, "/api/project/rename", map[string]any{"project": "新短剧", "name": " "})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("rename empty = %d", rec.Code)
	}
}
