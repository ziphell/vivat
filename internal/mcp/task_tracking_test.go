package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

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

func TestTaskListSummaryAndPagination(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := jobs.NewStore(config.Home())
	base := time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		job := jobs.Job{
			ID: "job_page_" + string(rune('a'+i)), Kind: "generate", Capability: "image",
			Status: jobs.StatusSucceeded, Provider: "p", Model: "m",
			CreatedAt: base.Add(time.Duration(i) * time.Minute),
			Resume:    json.RawMessage(`{"secretResume":true}`),
			Result:    json.RawMessage(`{"text":"heavy result"}`),
			Assets:    []string{"asset_x"},
		}
		if err := store.Save(job); err != nil {
			t.Fatal(err)
		}
	}
	text, isErr := handleTask(context.Background(), map[string]any{"action": "list", "limit": 2, "offset": 1})
	if isErr {
		t.Fatalf("list failed: %s", text)
	}
	var payload struct {
		Count   int              `json:"count"`
		Total   int              `json:"total"`
		Offset  int              `json:"offset"`
		Limit   int              `json:"limit"`
		HasMore bool             `json:"hasMore"`
		Full    bool             `json:"full"`
		Tasks   []map[string]any `json:"tasks"`
	}
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatalf("decode: %v\n%s", err, text)
	}
	if payload.Count != 2 || payload.Total != 5 || payload.Offset != 1 || payload.Limit != 2 || !payload.HasMore || payload.Full {
		t.Fatalf("payload meta = %+v", payload)
	}
	if len(payload.Tasks) != 2 || payload.Tasks[0]["id"] != "job_page_d" || payload.Tasks[0]["status"] != jobs.StatusSucceeded {
		t.Fatalf("tasks = %+v", payload.Tasks)
	}
	if strings.Contains(text, "secretResume") || strings.Contains(text, "heavy result") {
		t.Fatalf("summary leaked heavy fields: %s", text)
	}
	full, isErr := handleTask(context.Background(), map[string]any{"action": "list", "full": true, "limit": 1, "since": "24h"})
	if isErr || !strings.Contains(full, "heavy result") || !strings.Contains(full, `"total":`) {
		t.Fatalf("full/since list = %s", full)
	}
}
