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
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/project"
)

func TestEditingBackgroundJobAndEventStream(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	replies := []string{
		`{"tool":"timeline_state","args":{}}`,
		`{"final":{"summary":"Background job done."}}`,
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
	p, err := project.CreateNamed("BGEdit", project.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	srv := New()
	h := srv.Handler()

	body, _ := json.Marshal(map[string]any{"prompt": "check the timeline", "project": p.Manifest.Name, "background": true})
	req := httptest.NewRequest(http.MethodPost, "/api/editing/sessions", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("background start status=%d body=%s", rec.Code, rec.Body.String())
	}
	var started struct {
		OK         bool   `json:"ok"`
		Background bool   `json:"background"`
		Job        string `json:"job"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &started); err != nil || !started.OK || !started.Background || started.Job == "" {
		t.Fatalf("background start response = %s (%v)", rec.Body.String(), err)
	}

	var job editingJobSnapshot
	deadline := time.Now().Add(5 * time.Second)
	for {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/editing/jobs/"+started.Job, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("job poll status=%d body=%s", rec.Code, rec.Body.String())
		}
		var polled struct {
			OK  bool               `json:"ok"`
			Job editingJobSnapshot `json:"job"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &polled); err != nil || !polled.OK {
			t.Fatalf("job poll response = %s (%v)", rec.Body.String(), err)
		}
		job = polled.Job
		if isTerminalEditingJob(job.Status) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("background job did not finish: %+v", job)
		}
		time.Sleep(15 * time.Millisecond)
	}
	if job.Status != "succeeded" || !job.OK || job.Error != "" || job.Session == "" || job.Result == nil || !job.Result.OK {
		t.Fatalf("finished job = %+v", job)
	}
	if job.Result.Session != job.Session {
		t.Fatalf("job session = %q, result session = %+v", job.Session, job.Result)
	}
	progress := strings.Join(job.Progress, " | ")
	if !strings.Contains(progress, "editing step 1/8") || !strings.Contains(progress, "timeline_state") {
		t.Fatalf("job progress = %q", progress)
	}
	sessionPath := filepath.Join(p.Root, "sessions", job.Session, "session.jsonl")
	if _, serr := os.Stat(sessionPath); serr != nil {
		t.Fatalf("session.jsonl missing: %v", serr)
	}

	// List endpoint includes the job.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/editing/jobs", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), started.Job) {
		t.Fatalf("job list status=%d body=%s", rec.Code, rec.Body.String())
	}

	// The event stream of a finished job flushes the final snapshot and closes.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/editing/jobs/"+started.Job+"/events", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "data: ") || !strings.Contains(rec.Body.String(), `"status":"succeeded"`) {
		t.Fatalf("job events status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Unknown job id is a 404.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/editing/jobs/edj-nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown job status=%d body=%s", rec.Code, rec.Body.String())
	}
}
