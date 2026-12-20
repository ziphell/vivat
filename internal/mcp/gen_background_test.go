package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
)

func TestGenerateBackgroundValidationMCP(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: "http://127.0.0.1:1", Models: []string{"deepseek-chat"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	text, isErr := handleGenerate(context.Background(), map[string]any{
		"capability": "text", "provider": "ds", "model": "deepseek-chat", "prompt": "hi",
		"background": true, "dry_run": true,
	})
	if !isErr || !strings.Contains(text, "dry_run cannot be combined with background") {
		t.Fatalf("background+dry_run = %s", text)
	}
	if text, isErr := handleGenerate(context.Background(), map[string]any{
		"capability": "text", "prompt": "hi", "background": true, "provider": "nope",
	}); !isErr || !strings.Contains(text, "error") {
		t.Fatalf("background unknown provider = %s", text)
	}
}

func TestTaskWaitMCP(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := jobs.NewStore(config.Home())
	ok := jobs.Job{ID: "job_mcp_ok", Kind: "generate", Status: jobs.StatusSucceeded, Assets: []string{"asset_a"}}
	if err := store.Save(ok); err != nil {
		t.Fatal(err)
	}
	text, isErr := handleTask(context.Background(), map[string]any{"action": "wait", "id": "job_mcp_ok", "timeout_seconds": 1})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"status":"succeeded"`) {
		t.Fatalf("wait succeeded = %s", text)
	}
	failed := jobs.Job{ID: "job_mcp_fail", Kind: "generate", Status: jobs.StatusFailed, Error: "boom"}
	if err := store.Save(failed); err != nil {
		t.Fatal(err)
	}
	if text, isErr := handleTask(context.Background(), map[string]any{"action": "wait", "id": "job_mcp_fail"}); !isErr || !strings.Contains(text, `"ok":false`) || !strings.Contains(text, "boom") {
		t.Fatalf("wait failed = %s", text)
	}
	slow := jobs.Job{ID: "job_mcp_slow", Kind: "generate", Status: jobs.StatusRunning, PID: os.Getpid()}
	if err := store.Save(slow); err != nil {
		t.Fatal(err)
	}
	text, isErr = handleTask(context.Background(), map[string]any{
		"action": "wait", "id": "job_mcp_slow", "timeout_seconds": 0.06, "poll_interval_seconds": 0.02,
	})
	if !isErr || !strings.Contains(text, `"timedOut":true`) {
		t.Fatalf("wait timeout = %s", text)
	}
	if job, _ := store.Load("job_mcp_slow"); job.Status != jobs.StatusRunning {
		t.Fatalf("timeout must leave job running: %+v", job)
	}
	// running → succeeded while waiting
	go func() {
		time.Sleep(50 * time.Millisecond)
		j, _ := store.Load("job_mcp_slow")
		j.Status = jobs.StatusSucceeded
		_ = store.Save(j)
	}()
	if text, isErr := handleTask(context.Background(), map[string]any{
		"action": "wait", "id": "job_mcp_slow", "timeout_seconds": 2, "poll_interval_seconds": 0.02,
	}); isErr || !strings.Contains(text, `"status":"succeeded"`) {
		t.Fatalf("wait transition = %s", text)
	}
}

func TestGenerateIdempotencyKeyMCP(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hi from mcp"}}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	text, isErr := handleGenerate(context.Background(), map[string]any{
		"capability": "text", "provider": "ds", "model": "deepseek-chat", "prompt": "hi", "idempotency_key": "auto",
	})
	if isErr || !strings.Contains(text, `"text":"hi from mcp"`) || !strings.Contains(text, `"idempotencyKey":"vivat-`) {
		t.Fatalf("generate with auto key = %s", text)
	}
	var payload struct {
		Job jobs.Job `json:"job"`
	}
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatal(err)
	}
	job, err := jobs.NewStore(config.Home()).Load(payload.Job.ID)
	if err != nil || job.Status != jobs.StatusSucceeded || len(job.Result) == 0 || !strings.HasPrefix(job.IdempotencyKey, "vivat-") {
		t.Fatalf("job = %+v (%v)", job, err)
	}
}
