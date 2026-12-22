package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/agent"
	"github.com/vivat-ai/vivat/internal/config"
)

func seedAgentProvider(t *testing.T, protocolID, baseURL string) {
	t.Helper()
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"fake": {Protocol: protocolID, APIKey: "k", BaseURL: baseURL, Models: []string{"m1"}},
		},
		Models: config.Models{Defaults: map[string]string{"text": "fake/m1"}},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
}

func runCLIBuf(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestAgentOneShotJSONAndResume(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var calls int32
	var sawTools atomic.Bool
	var sawToolResult atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		if tools, ok := req["tools"].([]any); ok && len(tools) > 0 {
			sawTools.Store(true)
		}
		for _, raw := range toAnySlice(req["messages"]) {
			if m, ok := raw.(map[string]any); ok && m["role"] == "tool" {
				sawToolResult.Store(true)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if atomic.AddInt32(&calls, 1) == 1 {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"","tool_calls":[{"id":"call_1","function":{"name":"vivat_models","arguments":"{}"}}]}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"All set, models checked."}}]}`))
	}))
	defer srv.Close()
	seedAgentProvider(t, "deepseek-chat", srv.URL)

	code, out, errOut := runCLIBuf("agent", "list my models", "--json", "--yes")
	if code != ExitOK {
		t.Fatalf("agent exit=%d err=%s out=%s", code, errOut, out)
	}
	if !sawTools.Load() {
		t.Fatal("upstream never received a tools array")
	}
	if !sawToolResult.Load() {
		t.Fatal("upstream never received the tool result message")
	}
	// NDJSON events; last line is the final envelope.
	var events []agent.Event
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var ev agent.Event
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("bad event line %q: %v", line, err)
		}
		events = append(events, ev)
	}
	last := events[len(events)-1]
	if last.Type != "final" || last.Format != "vivat.cli-agent@1" || last.Status != "ok" || !strings.Contains(last.Text, "All set") {
		t.Fatalf("final event = %+v", last)
	}
	if last.Session == "" || last.Steps != 2 || last.ToolCallsN != 1 {
		t.Fatalf("final counts = %+v", last)
	}
	foundToolCall := false
	for _, ev := range events {
		if ev.Type == "tool_call" && ev.Name == "vivat_models" {
			foundToolCall = true
		}
	}
	if !foundToolCall {
		t.Fatalf("no tool_call event: %+v", events)
	}

	// The session file exists and can be resumed for a second turn.
	sessFile := filepath.Join(config.Home(), "sessions", last.Session+".jsonl")
	if _, err := os.Stat(sessFile); err != nil {
		t.Fatalf("session file missing: %v", err)
	}
	atomic.StoreInt32(&calls, 10)
	code, out, errOut = runCLIBuf("agent", "follow up", "--session", last.Session, "--json", "--yes")
	if code != ExitOK {
		t.Fatalf("resume exit=%d err=%s", code, errOut)
	}
	if !strings.Contains(out, `"type":"final"`) {
		t.Fatalf("resume out = %s", out)
	}
	loaded, err := agent.LoadSession(config.Home(), last.Session)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Entries) < 6 {
		t.Fatalf("session should contain both turns, got %d entries", len(loaded.Entries))
	}
}

func TestAgentApprovalDeniedNonInteractive(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	var gotDenied atomic.Bool
	step := int32(0)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		for _, raw := range toAnySlice(req["messages"]) {
			if m, ok := raw.(map[string]any); ok && m["role"] == "tool" {
				if content, _ := m["content"].(string); strings.Contains(content, "approval denied") {
					gotDenied.Store(true)
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if atomic.AddInt32(&step, 1) == 1 {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"","tool_calls":[{"id":"call_g","function":{"name":"vivat_generate","arguments":"{\"capability\":\"image\",\"prompt\":\"a cat\"}"}}]}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"could not generate without approval"}}]}`))
	}))
	defer srv.Close()
	seedAgentProvider(t, "deepseek-chat", srv.URL)

	// No --yes and stdin is not a terminal in tests: the spend call is denied.
	code, out, errOut := runCLIBuf("agent", "make a cat picture", "--json")
	if code != ExitOK {
		t.Fatalf("exit=%d err=%s", code, errOut)
	}
	if !gotDenied.Load() {
		t.Fatalf("denial was not fed back to the model: %s", out)
	}
	// No generation job should have been created.
	jobsDir := filepath.Join(home, "jobs")
	if entries, err := os.ReadDir(jobsDir); err == nil && len(entries) > 0 {
		t.Fatalf("denied generation still created jobs: %v", entries)
	}
}

func TestAgentMaxStepsCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"","tool_calls":[{"id":"c","function":{"name":"vivat_models","arguments":"{}"}}]}}]}`))
	}))
	defer srv.Close()
	seedAgentProvider(t, "deepseek-chat", srv.URL)
	code, out, errOut := runCLIBuf("agent", "loop", "--json", "--yes", "--max-steps", "2")
	if code != ExitOK {
		t.Fatalf("exit=%d err=%s", code, errOut)
	}
	if !strings.Contains(out, `"status":"max_steps"`) || !strings.Contains(out, `"steps":2`) {
		t.Fatalf("out = %s", out)
	}
}

func TestSessionMemorySkillCLI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)

	// seed a session
	s, _ := agent.CreateSession(home)
	_, _ = s.Append(agent.Entry{Type: agent.EntryMessage, Role: "user", Content: "hello there"})
	_, _ = s.Append(agent.Entry{Type: agent.EntryMessage, Role: "assistant", Content: "hi"})

	code, out, errOut := runCLIBuf("session", "list", "--json")
	if code != ExitOK || !strings.Contains(out, `vivat.cli-session-list@1`) || !strings.Contains(out, s.ID) {
		t.Fatalf("session list = %d %s %s", code, out, errOut)
	}
	code, out, _ = runCLIBuf("session", "show", s.ID, "--json")
	if code != ExitOK || !strings.Contains(out, "hello there") {
		t.Fatalf("session show = %d %s", code, out)
	}
	code, out, _ = runCLIBuf("session", "tree", s.ID)
	if code != ExitOK || !strings.Contains(out, "hello there") || !strings.Contains(out, "assistant") {
		t.Fatalf("session tree = %d %s", code, out)
	}
	code, out, errOut = runCLIBuf("session", "fork", s.ID, "--entry", "e0001", "--json")
	if code != ExitOK || !strings.Contains(out, "vivat.cli-session-fork@1") {
		t.Fatalf("session fork = %d %s %s", code, out, errOut)
	}
	code, out, _ = runCLIBuf("session", "clone", s.ID, "--json")
	if code != ExitOK || !strings.Contains(out, "vivat.cli-session-clone@1") {
		t.Fatalf("session clone = %d %s", code, out)
	}

	// memory show/append/clear
	code, _, errOut = runCLIBuf("memory", "append", "prefers video over image")
	if code != ExitOK {
		t.Fatalf("memory append = %d %s", code, errOut)
	}
	code, out, _ = runCLIBuf("memory", "show", "--json")
	if code != ExitOK || !strings.Contains(out, "prefers video over image") || !strings.Contains(out, `"limit": 8000`) {
		t.Fatalf("memory show = %d %s", code, out)
	}
	code, out, _ = runCLIBuf("memory", "show")
	if code != ExitOK || !strings.Contains(out, "MEMORY.md") {
		t.Fatalf("memory show text = %d %s", code, out)
	}
	code, _, _ = runCLIBuf("memory", "clear", "--json")
	if code != ExitOK {
		t.Fatalf("memory clear = %d", code)
	}
	code, out, _ = runCLIBuf("memory", "show", "--json")
	if code != ExitOK || strings.Contains(out, "prefers video") {
		t.Fatalf("memory after clear = %d %s", code, out)
	}

	// skill list/show/new
	code, out, _ = runCLIBuf("skill", "list", "--json")
	if code != ExitOK || !strings.Contains(out, "vivat-workflow") || !strings.Contains(out, `"source": "bundled"`) {
		t.Fatalf("skill list = %d %s", code, out)
	}
	code, out, _ = runCLIBuf("skill", "show", "vivat-workflow", "--json")
	if code != ExitOK || !strings.Contains(out, "Assets are the currency") {
		t.Fatalf("skill show = %d %s", code, out)
	}
	// bare `skill show` stays the legacy SKILL.md alias
	code, out, _ = runCLIBuf("skill", "show")
	if code != ExitOK || !strings.Contains(out, "multimodal media CLI for agents") {
		t.Fatalf("legacy skill show = %d %.120s", code, out)
	}
	code, out, errOut = runCLIBuf("skill", "new", "my-skill", "--description", "my custom skill", "--json")
	if code != ExitOK || !strings.Contains(out, `"name": "my-skill"`) {
		t.Fatalf("skill new = %d %s %s", code, out, errOut)
	}
	code, out, _ = runCLIBuf("skill", "list", "--json")
	if code != ExitOK || !strings.Contains(out, "my-skill") || !strings.Contains(out, `"source": "user"`) {
		t.Fatalf("skill list after new = %d %s", code, out)
	}
}

func toAnySlice(v any) []any {
	s, _ := v.([]any)
	return s
}

func TestAgentTimeoutCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(500 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"late"}}]}`))
	}))
	defer srv.Close()
	seedAgentProvider(t, "deepseek-chat", srv.URL)
	code, out, _ := runCLIBuf("agent", "slow call", "--json", "--yes", "--step-timeout", "40ms")
	if code != ExitTimeout {
		t.Fatalf("exit=%d want ExitTimeout; out=%s", code, out)
	}
	if !strings.Contains(out, `"status":"timeout"`) {
		t.Fatalf("missing timeout final status: %s", out)
	}
	// A timeout records estimated input tokens in the final totals.
	if !strings.Contains(out, `"totals"`) || !strings.Contains(out, `"estimated":true`) {
		t.Fatalf("missing estimated usage totals: %s", out)
	}
}

func TestAgentArgParsing(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var mu sync.Mutex
	var lastPrompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		mu.Lock()
		lastPrompt = ""
		for _, raw := range toAnySlice(req["messages"]) {
			if m, ok := raw.(map[string]any); ok && m["role"] == "user" {
				if content, _ := m["content"].(string); content != "" {
					lastPrompt = content
				}
			}
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()
	seedAgentProvider(t, "deepseek-chat", srv.URL)
	got := func() string {
		mu.Lock()
		defer mu.Unlock()
		return lastPrompt
	}

	// Flags after a multi-word unquoted prompt.
	if code, _, errOut := runCLIBuf("agent", "hello", "world", "--json", "--yes"); code != ExitOK {
		t.Fatalf("multi-word prompt exit=%d err=%s", code, errOut)
	} else if got() != "hello world" {
		t.Fatalf("prompt = %q, want 'hello world'", got())
	}
	// Quotes, newlines and flag-looking words inside one quoted argument survive.
	multiline := "line1\nline2 \"quoted\" --not-a-flag"
	if code, _, errOut := runCLIBuf("agent", multiline, "--json", "--yes"); code != ExitOK {
		t.Fatalf("multiline exit=%d err=%s", code, errOut)
	} else if got() != multiline {
		t.Fatalf("multiline prompt = %q, want %q", got(), multiline)
	}
	// "--" ends flag parsing so a prompt can start with a dash.
	if code, _, errOut := runCLIBuf("agent", "--json", "--yes", "--", "-starts with dash", "second"); code != ExitOK {
		t.Fatalf("dash prompt exit=%d err=%s", code, errOut)
	} else if got() != "-starts with dash second" {
		t.Fatalf("dash prompt = %q", got())
	}
	// --flag=value form.
	if code, _, errOut := runCLIBuf("agent", "--json", "--yes", "--max-steps=2", "--max-cost=0.5", "hi"); code != ExitOK {
		t.Fatalf("eq flags exit=%d err=%s", code, errOut)
	}
	// --help prints usage and exits 0.
	if code, out, _ := runCLIBuf("agent", "--help"); code != ExitOK || !strings.Contains(out, "usage: vivat agent") || !strings.Contains(out, "--context-budget") {
		t.Fatalf("help = %d %.80s", code, out)
	}
	// Unknown flags are a usage error.
	if code, _, errOut := runCLIBuf("agent", "hi", "--bogus"); code != ExitUsage || !strings.Contains(errOut, "unknown flag") {
		t.Fatalf("unknown flag = %d %s", code, errOut)
	}
}
