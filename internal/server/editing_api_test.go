package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/project"
)

func TestEditingSessionsHTTPAPI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	replies := []string{
		`{"tool":"timeline_apply","args":{"expected_revision":1,"ops":[{"op":"rename","name":"API Cut"}]}}`,
		`{"tool":"timeline_check","args":{}}`,
		`{"final":{"summary":"Created and renamed."}}`,
		`{"final":{"summary":"Follow-up done."}}`,
	}
	idx := 0
	modelSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply := replies[idx]
		if idx < len(replies)-1 {
			idx++
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]any{"content": reply}}}})
	}))
	defer modelSrv.Close()
	if err := config.Save(&config.Config{
		Models: config.Models{Defaults: map[string]string{"text": "ds/deepseek-chat"}},
		Providers: map[string]config.Provider{
			"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: modelSrv.URL, Models: []string{"deepseek-chat"}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	p, err := project.CreateNamed("APIEdit", project.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	srv := New()
	h := srv.Handler()

	// Create a session and a new timeline in the project.
	body := map[string]any{"prompt": "新建一集并改名", "project": p.Manifest.Name, "timeline": "API 新集"}
	data, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/editing/sessions", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("create session status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		OK      bool   `json:"ok"`
		Session string `json:"session"`
		Result  struct {
			OK       bool   `json:"ok"`
			Created  bool   `json:"created"`
			Timeline string `json:"timeline"`
			Path     string `json:"path"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || !created.OK || created.Session == "" || !created.Result.Created || created.Result.Timeline != "API 新集" {
		t.Fatalf("create response = %s (%v)", rec.Body.String(), err)
	}
	sessionPath := filepath.Join(p.Root, "sessions", created.Session, "session.jsonl")
	raw, err := os.ReadFile(sessionPath)
	if err != nil {
		t.Fatalf("session.jsonl missing: %v", err)
	}
	for _, want := range []string{`"type":"meta"`, `"type":"turn"`, `"type":"step"`, `"type":"assistant"`, "新建一集并改名"} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("session.jsonl missing %q:\n%s", want, raw)
		}
	}

	// List sessions.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/editing/sessions", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), created.Session) {
		t.Fatalf("list sessions status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Follow-up appends to the same session.jsonl.
	follow := map[string]any{"prompt": "继续"}
	data, _ = json.Marshal(follow)
	req = httptest.NewRequest(http.MethodPost, "/api/editing/sessions/"+created.Session+"/turns", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("follow-up status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Detail shows both turns and persisted steps.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/editing/sessions/"+created.Session, nil))
	if rec.Code != 200 {
		t.Fatalf("detail status=%d body=%s", rec.Code, rec.Body.String())
	}
	var detail struct {
		OK      bool `json:"ok"`
		Session struct {
			ID    string `json:"id"`
			Turns []struct {
				Prompt string `json:"prompt"`
				Answer string `json:"answer"`
				Steps  []any  `json:"steps"`
			} `json:"turns"`
		} `json:"session"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil || !detail.OK || detail.Session.ID != created.Session || len(detail.Session.Turns) != 2 || len(detail.Session.Turns[0].Steps) != 3 || detail.Session.Turns[1].Answer != "Follow-up done." {
		t.Fatalf("detail = %s (%v)", rec.Body.String(), err)
	}

	// Delete session.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/editing/sessions/"+created.Session, nil))
	if rec.Code != 200 {
		t.Fatalf("delete status=%d body=%s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Dir(sessionPath)); !os.IsNotExist(err) {
		t.Fatalf("session dir should be removed, stat err=%v", err)
	}
}
