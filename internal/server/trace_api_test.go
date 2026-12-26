package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
)

func TestTracesAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	home := config.Home()
	if err := jobs.NewStore(home).Save(jobs.Job{
		ID: "job_tr1", Kind: "generate", Capability: "image", Status: jobs.StatusSucceeded,
		Provider: "p", Model: "m", Trace: true, CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, "traces")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	lines := strings.Join([]string{
		`{"ts":"2026-12-25T08:00:00Z","seq":1,"kind":"http","method":"POST","url":"https://api.example.com/v1","status":200,"durationMs":120,"requestBody":{"prompt":"hi","image":"data:image/png;base64,iVBORw0KGgo="},"responseBody":{"task":"t1"}}`,
		`{"ts":"2026-12-25T08:00:01Z","seq":2,"kind":"http","method":"GET","url":"https://api.example.com/v1/task/t1","status":202,"durationMs":40,"responseBody":{"status":"running"}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "job_tr1.jsonl"), []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := NewWithOptions(Options{})

	rec, list := doServerJSON(t, srv, "GET", "/api/traces", nil)
	if rec.Code != http.StatusOK || int(list["count"].(float64)) != 1 {
		t.Fatalf("list traces = %d %v", rec.Code, list)
	}
	row := list["traces"].([]any)[0].(map[string]any)
	if row["jobId"] != "job_tr1" || int(row["events"].(float64)) != 2 {
		t.Fatalf("trace row = %v", row)
	}
	if job, _ := row["job"].(map[string]any); job == nil || job["capability"] != "image" {
		t.Fatalf("trace job summary = %v", row["job"])
	}

	rec, detail := doServerJSON(t, srv, "GET", "/api/traces/job_tr1", nil)
	if rec.Code != http.StatusOK || len(detail["events"].([]any)) != 2 {
		t.Fatalf("trace detail = %d %v", rec.Code, detail)
	}
	ev := detail["events"].([]any)[0].(map[string]any)
	if ev["method"] != "POST" || int(ev["status"].(float64)) != 200 {
		t.Fatalf("event = %v", ev)
	}
	if body, _ := ev["requestBody"].(map[string]any); body == nil || !strings.HasPrefix(body["image"].(string), "data:image/png") {
		t.Fatalf("request body missing media: %v", ev["requestBody"])
	}

	rec, _ = doServerJSON(t, srv, "GET", "/api/traces/job_tr1/raw", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"seq":2`) || !strings.Contains(rec.Header().Get("Content-Disposition"), "job_tr1.jsonl") {
		t.Fatalf("raw trace = %d %q", rec.Code, rec.Header().Get("Content-Disposition"))
	}

	if rec, _ := doServerJSON(t, srv, "GET", "/api/traces/bad%20id", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid trace id status = %d", rec.Code)
	}
	if rec, _ := doServerJSON(t, srv, "GET", "/api/traces/missing", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing trace status = %d", rec.Code)
	}

	rec, del := doServerJSON(t, srv, "DELETE", "/api/traces/job_tr1", nil)
	if rec.Code != http.StatusOK || del["removed"] != true {
		t.Fatalf("delete trace = %d %v", rec.Code, del)
	}
	if _, err := os.Stat(filepath.Join(dir, "job_tr1.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("trace file should be removed: %v", err)
	}
}
