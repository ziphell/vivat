package mcp

import (
	"context"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
)

func TestTaskTrackingMCP(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := jobs.NewStore(config.Home())
	job := jobs.Job{ID: "job_mcp_cancel", Kind: "generate", Capability: "image", Status: jobs.StatusFailed, Error: "boom"}
	if err := store.Save(job); err != nil {
		t.Fatal(err)
	}
	dead := jobs.Job{ID: "job_mcp_dead", Kind: "generate", Capability: "video", Status: jobs.StatusRunning, PID: 999999}
	if err := store.Save(dead); err != nil {
		t.Fatal(err)
	}
	text, isErr := handleTask(context.Background(), map[string]any{"action": "show", "id": "job_mcp_dead"})
	if isErr || !strings.Contains(text, `"status":"interrupted"`) || !strings.Contains(text, `"hint"`) {
		t.Fatalf("show interrupted = %s", text)
	}
	if text, isErr := handleTask(context.Background(), map[string]any{"action": "resume", "id": "job_mcp_cancel"}); !isErr || !strings.Contains(text, "no remote task to resume") {
		t.Fatalf("resume bare = %s", text)
	}
	if text, isErr := handleTask(context.Background(), map[string]any{"action": "cancel", "id": "job_mcp_cancel"}); isErr || !strings.Contains(text, `"status":"canceled"`) || !strings.Contains(text, `"ok":true`) {
		t.Fatalf("cancel = %s", text)
	}
	if text, isErr := handleTask(context.Background(), map[string]any{"action": "resume", "id": "job_missing"}); !isErr || !strings.Contains(text, "error") {
		t.Fatalf("resume missing = %s", text)
	}
	if text, isErr := handleTask(context.Background(), map[string]any{"action": "bogus"}); !isErr || !strings.Contains(text, "unknown action") {
		t.Fatalf("bogus = %s", text)
	}
}
