package server

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/exportjob"
	"github.com/vivat-ai/vivat/internal/jobs"
)

func TestTasksEndpointIncludesExportJobs(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	now := time.Now().UTC()
	if err := jobs.NewStore(config.Home()).Save(jobs.Job{
		ID: "job_gen", Kind: "generate", Capability: "image", Status: jobs.StatusSucceeded, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := exportjob.Save(filepath.Join(exportjob.Dir(), "exp-srv.json"), map[string]any{
		"id": "exp-srv", "status": "completed", "preset": "project", "container": "mp4",
		"createdAt": now.Add(-time.Minute).Format(time.RFC3339), "updatedAt": now.Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	if err := exportjob.Save(filepath.Join(exportjob.Dir(), "exp-run.json"), map[string]any{
		"id": "exp-run", "status": "running", "preset": "square", "container": "mp4",
		"createdAt": now.Format(time.RFC3339), "updatedAt": now.Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}

	srv := NewWithOptions(Options{})
	_, payload := doServerJSON(t, srv, "GET", "/api/tasks", nil)
	if got := int(payload["count"].(float64)); got != 3 {
		t.Fatalf("/api/tasks count = %d, want 3 (%v)", got, payload)
	}
	byID := map[string]map[string]any{}
	for _, raw := range payload["tasks"].([]any) {
		task := raw.(map[string]any)
		byID[task["id"].(string)] = task
	}
	if exp := byID["exp-srv"]; exp == nil || exp["kind"] != "export" || exp["status"] != "succeeded" || exp["preset"] != "project" {
		t.Fatalf("export task = %v", exp)
	}

	// GET one export task.
	_, one := doServerJSON(t, srv, "GET", "/api/tasks/exp-srv", nil)
	if task, _ := one["task"].(map[string]any); task["kind"] != "export" {
		t.Fatalf("GET /api/tasks/exp-srv = %v", one)
	}

	// POST cancel an export task.
	_, canceled := doServerJSON(t, srv, "POST", "/api/tasks/exp-run", map[string]any{"action": "cancel"})
	if canceled["ok"] != true {
		t.Fatalf("cancel export task = %v", canceled)
	}
	if task, _ := canceled["task"].(map[string]any); task == nil || task["status"] != "canceled" {
		t.Fatalf("canceled export task = %v", canceled)
	}
}
