package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// waitRunStatus polls GET /api/agent/runs/<id> until status matches (or timeout).
func waitRunStatus(t *testing.T, api *Server, runID string, want ...string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	var last map[string]any
	for time.Now().Before(deadline) {
		code, payload := doSurfaceJSON(t, api, http.MethodGet, "/api/agent/runs/"+runID, nil)
		if code == http.StatusOK {
			last = payload
			st, _ := payload["status"].(string)
			for _, w := range want {
				if st == w {
					return payload
				}
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("run %s did not reach %v; last=%v", runID, want, last)
	return nil
}

func TestAgentBackgroundRunApprovalApprove(t *testing.T) {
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
		if atomic.AddInt32(&calls, 1) == 1 || !hasToolResult {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"","tool_calls":[{"id":"c1","function":{"name":"vivat_task","arguments":"{\"action\":\"cancel\",\"id\":\"job_missing\"}"}}]}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"finished after approval"}}]}`))
	}))
	defer srv.Close()
	seedAgentServerConfig(t, srv.URL)
	api := New()

	code, payload := doSurfaceJSON(t, api, http.MethodPost, "/api/agent/run", map[string]any{"prompt": "cancel a job", "background": true})
	if code != http.StatusAccepted || payload["run"] == nil {
		t.Fatalf("background run = %d %v", code, payload)
	}
	runID, _ := payload["run"].(string)
	sessionID, _ := payload["session"].(string)

	// The write tool pauses the run and exposes a pending approval.
	detail := waitRunStatus(t, api, runID, "waiting_approval")
	pending, _ := detail["pendingApproval"].(map[string]any)
	if pending == nil || pending["tool"] != "vivat_task" || pending["kind"] != "write" {
		t.Fatalf("pendingApproval = %v", detail["pendingApproval"])
	}
	apID, _ := pending["id"].(string)
	if apID == "" {
		t.Fatalf("pending approval has no id: %v", pending)
	}
	if evs, _ := detail["events"].([]any); len(evs) == 0 {
		t.Fatalf("no events on waiting run: %v", detail)
	}

	// Approve once.
	code, payload = doSurfaceJSON(t, api, http.MethodPost, "/api/agent/runs/"+runID+"/approvals/"+apID+"/decision", map[string]any{"decision": "approve"})
	if code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("approve = %d %v", code, payload)
	}
	// A second decision on the same approval conflicts.
	code, _ = doSurfaceJSON(t, api, http.MethodPost, "/api/agent/runs/"+runID+"/approvals/"+apID+"/decision", map[string]any{"decision": "reject"})
	if code != http.StatusConflict {
		t.Fatalf("second decision = %d, want 409", code)
	}

	detail = waitRunStatus(t, api, runID, "done", "error")
	if detail["status"] != "done" {
		t.Fatalf("run finished as %v: %v", detail["status"], detail)
	}
	result, _ := detail["result"].(map[string]any)
	if result == nil || !strings.Contains(result["text"].(string), "finished after approval") {
		t.Fatalf("result = %v", detail["result"])
	}
	// Event trace contains request + resolution; session recorded the denied-free result.
	evs, _ := detail["events"].([]any)
	sawRequest, sawResolved := false, false
	for _, raw := range evs {
		ev, _ := raw.(map[string]any)
		if ev["type"] == "approval_request" && ev["name"] == "vivat_task" {
			sawRequest = true
		}
		if ev["type"] == "approval_resolved" && strings.Contains(ev["message"].(string), "approved") {
			sawResolved = true
		}
	}
	if !sawRequest || !sawResolved {
		t.Fatalf("approval events missing: request=%v resolved=%v events=%v", sawRequest, sawResolved, evs)
	}
	// The session shows the tool result from the approved call (job_missing error) and the final text.
	code, sessDetail := doSurfaceJSON(t, api, http.MethodGet, "/api/agent/sessions/"+sessionID, nil)
	if code != http.StatusOK {
		t.Fatalf("session detail = %d %v", code, sessDetail)
	}
	entries, _ := sessDetail["entries"].([]any)
	sawToolResult := false
	for _, raw := range entries {
		en, _ := raw.(map[string]any)
		if en["type"] == "tool_result" && en["name"] == "vivat_task" {
			sawToolResult = true
		}
	}
	if !sawToolResult {
		t.Fatalf("tool result missing from session: %v", entries)
	}
}

func TestAgentBackgroundRunApprovalReject(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var sawDenied atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		hasToolResult := false
		if msgs, ok := req["messages"].([]any); ok {
			for _, raw := range msgs {
				if m, ok := raw.(map[string]any); ok && m["role"] == "tool" {
					hasToolResult = true
					if content, _ := m["content"].(string); strings.Contains(content, "approval denied") {
						sawDenied.Store(true)
					}
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if !hasToolResult {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"","tool_calls":[{"id":"c1","function":{"name":"vivat_task","arguments":"{\"action\":\"cancel\",\"id\":\"job_missing\"}"}}]}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok, not cancelling"}}]}`))
	}))
	defer srv.Close()
	seedAgentServerConfig(t, srv.URL)
	api := New()

	_, payload := doSurfaceJSON(t, api, http.MethodPost, "/api/agent/run", map[string]any{"prompt": "try cancel", "background": true})
	runID, _ := payload["run"].(string)
	detail := waitRunStatus(t, api, runID, "waiting_approval")
	pending, _ := detail["pendingApproval"].(map[string]any)
	apID, _ := pending["id"].(string)

	code, resp := doSurfaceJSON(t, api, http.MethodPost, "/api/agent/runs/"+runID+"/approvals/"+apID, map[string]any{"decision": "reject", "reason": "not now"})
	if code != http.StatusOK || resp["decision"] != "reject" {
		t.Fatalf("reject = %d %v", code, resp)
	}
	detail = waitRunStatus(t, api, runID, "done", "error")
	if detail["status"] != "done" {
		t.Fatalf("status = %v", detail["status"])
	}
	if !sawDenied.Load() {
		t.Fatalf("denial not fed back to the model")
	}
	evs, _ := detail["events"].([]any)
	sawRejected := false
	for _, raw := range evs {
		ev, _ := raw.(map[string]any)
		if ev["type"] == "approval_resolved" && strings.Contains(ev["message"].(string), "rejected: not now") {
			sawRejected = true
		}
	}
	if !sawRejected {
		t.Fatalf("rejection event missing: %v", evs)
	}
}

func TestAgentBackgroundRunAlwaysAndCancel(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		toolResults := 0
		if msgs, ok := req["messages"].([]any); ok {
			for _, raw := range msgs {
				if m, ok := raw.(map[string]any); ok && m["role"] == "tool" {
					toolResults++
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		switch toolResults {
		case 0:
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"","tool_calls":[{"id":"c1","function":{"name":"vivat_task","arguments":"{\"action\":\"cancel\",\"id\":\"job_missing\"}"}}]}}]}`))
		case 1:
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"","tool_calls":[{"id":"c2","function":{"name":"vivat_task","arguments":"{\"action\":\"cancel\",\"id\":\"job_missing\"}"}}]}}]}`))
		default:
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"both done"}}]}`))
		}
	}))
	defer srv.Close()
	seedAgentServerConfig(t, srv.URL)
	api := New()

	_, payload := doSurfaceJSON(t, api, http.MethodPost, "/api/agent/run", map[string]any{"prompt": "two cancels", "background": true})
	runID, _ := payload["run"].(string)
	detail := waitRunStatus(t, api, runID, "waiting_approval")
	pending, _ := detail["pendingApproval"].(map[string]any)
	apID, _ := pending["id"].(string)
	// "always" approves the rest of the run: no second waiting_approval should occur.
	code, resp := doSurfaceJSON(t, api, http.MethodPost, "/api/agent/runs/"+runID+"/approvals/"+apID+"/decision", map[string]any{"decision": "always"})
	if code != http.StatusOK {
		t.Fatalf("always = %d %v", code, resp)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		code, payload = doSurfaceJSON(t, api, http.MethodGet, "/api/agent/runs/"+runID, nil)
		st, _ := payload["status"].(string)
		if st == "waiting_approval" {
			t.Fatalf("run asked for approval again after 'always': %v", payload["pendingApproval"])
		}
		if st == "done" || st == "error" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if payload["status"] != "done" {
		t.Fatalf("run after always = %v", payload)
	}
	evs, _ := payload["events"].([]any)
	approvedCount := 0
	sawAlways := false
	for _, raw := range evs {
		ev, _ := raw.(map[string]any)
		if ev["type"] != "approval_resolved" {
			continue
		}
		msg, _ := ev["message"].(string)
		if strings.Contains(msg, "approved") {
			approvedCount++
		}
		if strings.Contains(msg, "always for this run") {
			sawAlways = true
		}
	}
	if !sawAlways || approvedCount < 2 {
		t.Fatalf("expected always approval plus auto-approved second call, approved=%d always=%v events=%v", approvedCount, sawAlways, evs)
	}

	// Cancel while waiting for approval: the run ends canceled and clears the pending approval.
	_, payload = doSurfaceJSON(t, api, http.MethodPost, "/api/agent/run", map[string]any{"prompt": "cancel me", "background": true})
	runID2, _ := payload["run"].(string)
	waitRunStatus(t, api, runID2, "waiting_approval")
	code, resp = doSurfaceJSON(t, api, http.MethodPost, "/api/agent/runs/"+runID2+"/cancel", map[string]any{})
	if code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("cancel = %d %v", code, resp)
	}
	detail = waitRunStatus(t, api, runID2, "canceled", "done", "error")
	if detail["status"] != "canceled" {
		t.Fatalf("canceled run status = %v (%v)", detail["status"], detail)
	}
	if detail["pendingApproval"] != nil {
		t.Fatalf("pending approval not cleared on cancel: %v", detail["pendingApproval"])
	}
}
