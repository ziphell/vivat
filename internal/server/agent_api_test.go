package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func seedAgentServerConfig(t *testing.T, baseURL string) {
	t.Helper()
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"fake": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: baseURL, Models: []string{"m1"}},
		},
		Models: config.Models{Defaults: map[string]string{"text": "fake/m1"}},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestAgentAPIRunAndSessions(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		hasToolResult := false
		if msgs, ok := req["messages"].([]any); ok {
			for _, raw := range msgs {
				if m, ok := raw.(map[string]any); ok && m["role"] == "tool" {
					hasToolResult = true
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if atomic.AddInt32(&calls, 1) == 1 || !hasToolResult && calls < 3 {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"","tool_calls":[{"id":"c1","function":{"name":"vivat_models","arguments":"{}"}}]}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"models checked"}}]}`))
	}))
	defer srv.Close()
	seedAgentServerConfig(t, srv.URL)
	api := New()

	code, payload := doSurfaceJSON(t, api, http.MethodPost, "/api/agent/run", map[string]any{"prompt": "list models", "yes": true})
	if code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("agent run = %d %v", code, payload)
	}
	if payload["status"] != "ok" || !strings.Contains(payload["text"].(string), "models checked") {
		t.Fatalf("agent run payload = %v", payload)
	}
	sessionID, _ := payload["session"].(string)
	if sessionID == "" {
		t.Fatalf("no session id: %v", payload)
	}
	evs, _ := payload["events"].([]any)
	if len(evs) == 0 {
		t.Fatalf("no events returned: %v", payload)
	}

	// Session list and detail.
	code, payload = doSurfaceJSON(t, api, http.MethodGet, "/api/agent/sessions", nil)
	if code != http.StatusOK || payload["count"] != float64(1) {
		t.Fatalf("sessions = %d %v", code, payload)
	}
	code, payload = doSurfaceJSON(t, api, http.MethodGet, "/api/agent/sessions/"+sessionID, nil)
	if code != http.StatusOK {
		t.Fatalf("session detail = %d %v", code, payload)
	}
	entries, _ := payload["entries"].([]any)
	if len(entries) < 3 {
		t.Fatalf("entries = %v", entries)
	}

	// Second turn reuses the session.
	if code, p2 := doSurfaceJSON(t, api, http.MethodPost, "/api/agent/run", map[string]any{"session": sessionID, "prompt": "again", "yes": true}); code != http.StatusOK || p2["session"] != sessionID {
		t.Fatalf("second run = %d %v", code, p2)
	}
	code, payload = doSurfaceJSON(t, api, http.MethodGet, "/api/agent/sessions/"+sessionID, nil)
	entries, _ = payload["entries"].([]any)
	if code != http.StatusOK || len(entries) < 6 {
		t.Fatalf("entries after second turn = %d", len(entries))
	}

	// Missing prompt is 400.
	code, _ = doSurfaceJSON(t, api, http.MethodPost, "/api/agent/run", map[string]any{})
	if code != http.StatusBadRequest {
		t.Fatalf("missing prompt = %d", code)
	}
}

func TestAgentAPIDeniesSpendWithoutYes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	var sawDenied atomic.Bool
	step := int32(0)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		if msgs, ok := req["messages"].([]any); ok {
			for _, raw := range msgs {
				if m, ok := raw.(map[string]any); ok && m["role"] == "tool" {
					if content, _ := m["content"].(string); strings.Contains(content, "approval denied") {
						sawDenied.Store(true)
					}
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if atomic.AddInt32(&step, 1) == 1 {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"","tool_calls":[{"id":"c1","function":{"name":"vivat_generate","arguments":"{\"capability\":\"image\",\"prompt\":\"cat\"}"}}]}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"needs approval"}}]}`))
	}))
	defer srv.Close()
	seedAgentServerConfig(t, srv.URL)
	api := New()
	code, payload := doSurfaceJSON(t, api, http.MethodPost, "/api/agent/run", map[string]any{"prompt": "make a cat"})
	if code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("run = %d %v", code, payload)
	}
	if !sawDenied.Load() {
		t.Fatalf("denial not fed back: %v", payload)
	}
}

func TestAgentSessionLifecycleAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hi there"}}]}`))
	}))
	defer srv.Close()
	seedAgentServerConfig(t, srv.URL)
	api := New()

	// Create a session by running one turn.
	code, payload := doSurfaceJSON(t, api, http.MethodPost, "/api/agent/run", map[string]any{"prompt": "first question"})
	if code != http.StatusOK {
		t.Fatalf("run = %d %v", code, payload)
	}
	s1, _ := payload["session"].(string)
	if s1 == "" {
		t.Fatalf("no session id: %v", payload)
	}

	// Clone -> a second session with the same entries.
	code, payload = doSurfaceJSON(t, api, http.MethodPost, "/api/agent/sessions/"+s1+"/clone", map[string]any{})
	if code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("clone = %d %v", code, payload)
	}
	s2, _ := payload["id"].(string)
	if s2 == "" || s2 == s1 {
		t.Fatalf("clone id = %v", payload)
	}
	code, payload = doSurfaceJSON(t, api, http.MethodGet, "/api/agent/sessions", nil)
	if code != http.StatusOK || payload["count"] != float64(2) {
		t.Fatalf("sessions after clone = %d %v", code, payload)
	}

	// Fork from the first entry -> a new one-entry session.
	code, detail := doSurfaceJSON(t, api, http.MethodGet, "/api/agent/sessions/"+s1, nil)
	if code != http.StatusOK {
		t.Fatalf("detail = %d %v", code, detail)
	}
	entries, _ := detail["entries"].([]any)
	if len(entries) == 0 {
		t.Fatalf("no entries: %v", detail)
	}
	first, _ := entries[0].(map[string]any)
	firstID, _ := first["id"].(string)
	code, payload = doSurfaceJSON(t, api, http.MethodPost, "/api/agent/sessions/"+s1+"/fork", map[string]any{"entry": firstID})
	if code != http.StatusOK || payload["entries"] != float64(1) {
		t.Fatalf("fork = %d %v", code, payload)
	}
	code, payload = doSurfaceJSON(t, api, http.MethodGet, "/api/agent/sessions", nil)
	if code != http.StatusOK || payload["count"] != float64(3) {
		t.Fatalf("sessions after fork = %d %v", code, payload)
	}

	// Delete a session: it disappears from the list and detail is 404.
	code, payload = doSurfaceJSON(t, api, http.MethodDelete, "/api/agent/sessions/"+s2, nil)
	if code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("delete = %d %v", code, payload)
	}
	code, _ = doSurfaceJSON(t, api, http.MethodGet, "/api/agent/sessions/"+s2, nil)
	if code != http.StatusNotFound {
		t.Fatalf("deleted session detail = %d", code)
	}
	code, payload = doSurfaceJSON(t, api, http.MethodGet, "/api/agent/sessions", nil)
	if code != http.StatusOK || payload["count"] != float64(2) {
		t.Fatalf("sessions after delete = %d %v", code, payload)
	}
	// Deleting a missing valid id is 404; an invalid id is 400.
	code, _ = doSurfaceJSON(t, api, http.MethodDelete, "/api/agent/sessions/sess-00000000000-deadbeef", nil)
	if code != http.StatusNotFound {
		t.Fatalf("delete missing = %d", code)
	}
	code, _ = doSurfaceJSON(t, api, http.MethodDelete, "/api/agent/sessions/not-a-session", nil)
	if code != http.StatusBadRequest {
		t.Fatalf("delete invalid = %d", code)
	}
}
