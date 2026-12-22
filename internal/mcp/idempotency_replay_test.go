package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
)

func TestMCPGenerateLocalIdempotencyReplay(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_GEN_INLINE", "1")

	var mu sync.Mutex
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hi from mcp idem"}}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	callCount := func() int {
		mu.Lock()
		defer mu.Unlock()
		return calls
	}
	args := map[string]any{
		"capability": "text", "provider": "ds", "model": "deepseek-chat",
		"prompt": "hi", "idempotency_key": "mcp-key-123456",
	}
	text, isErr := handleGenerate(context.Background(), args)
	if isErr || !strings.Contains(text, `"text":"hi from mcp idem"`) || callCount() != 1 || strings.Contains(text, `"replayed":true`) {
		t.Fatalf("first = %s (isErr=%v, calls=%d)", text, isErr, callCount())
	}
	var first struct {
		Job jobs.Job `json:"job"`
	}
	if err := json.Unmarshal([]byte(text), &first); err != nil {
		t.Fatal(err)
	}
	text, isErr = handleGenerate(context.Background(), args)
	if isErr || !strings.Contains(text, `"replayed":true`) || callCount() != 1 {
		t.Fatalf("replay = %s (isErr=%v, calls=%d)", text, isErr, callCount())
	}
	var second struct {
		Job jobs.Job `json:"job"`
	}
	if err := json.Unmarshal([]byte(text), &second); err != nil || second.Job.ID != first.Job.ID {
		t.Fatalf("replay job = %+v (err %v), want %s", second.Job, err, first.Job.ID)
	}
	// Same key with a different request is rejected as a conflict.
	conflict := map[string]any{
		"capability": "text", "provider": "ds", "model": "deepseek-chat",
		"prompt": "different", "idempotency_key": "mcp-key-123456",
	}
	text, isErr = handleGenerate(context.Background(), conflict)
	if !isErr || !strings.Contains(text, "idempotency key") || callCount() != 1 {
		t.Fatalf("conflict = %s (isErr=%v, calls=%d)", text, isErr, callCount())
	}
}
