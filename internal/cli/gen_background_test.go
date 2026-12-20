package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/genbg"
	"github.com/vivat-ai/vivat/internal/jobs"
)

func TestGenRequestFileHelperAndBackgroundValidation(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var mu sync.Mutex
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hello from helper"}}],"usage":{"total_tokens":3}}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	store := jobs.NewStore(config.Home())
	placeholder := jobs.Job{ID: "job_helper_1", Kind: "generate", Capability: "text", Status: jobs.StatusRunning, Provider: "ds", Model: "deepseek-chat", CreatedAt: time.Now().UTC()}
	if err := store.Save(placeholder); err != nil {
		t.Fatal(err)
	}
	specPath, err := genbg.WriteSpec("job_helper_1", genbg.Spec{
		Capability: "text", Protocol: "deepseek-chat", Provider: "ds", Model: "deepseek-chat", Prompt: "hi",
	})
	if err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"gen", "text", "--request-file", specPath, "--job-id", "job_helper_1", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("helper run: %d %s %s", code, out.String(), errb.String())
	}
	var payload struct {
		Status string `json:"status"`
		Text   string `json:"text"`
		Job    struct {
			ID string `json:"id"`
		} `json:"job"`
		Assets []struct {
			ID string `json:"id"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil || payload.Status != "succeeded" || payload.Text != "hello from helper" || payload.Job.ID != "job_helper_1" || len(payload.Assets) != 1 {
		t.Fatalf("helper payload = %+v (%v)\n%s", payload, err, out.String())
	}
	job, err := store.Load("job_helper_1")
	if err != nil || job.Status != jobs.StatusSucceeded || len(job.Assets) != 1 || job.FinishedAt == nil {
		t.Fatalf("job after helper = %+v (%v)", job, err)
	}
	mu.Lock()
	if calls != 1 {
		t.Fatalf("api calls = %d", calls)
	}
	mu.Unlock()

	// background flag validation happens before any launch
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "text", "--prompt", "hi", "--background", "--dry-run"}, &out, &errb); code != ExitUsage || !bytes.Contains(errb.Bytes(), []byte("dry-run cannot be combined with --background")) {
		t.Fatalf("background+dry-run: %d %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "text", "--prompt", "hi", "--background", "--job-id", "x"}, &out, &errb); code != ExitUsage {
		t.Fatalf("background+job-id: %d %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "text", "--prompt", "hi", "--background", "--provider", "nope"}, &out, &errb); code != ExitError {
		t.Fatalf("background unknown provider: %d %s", code, errb.String())
	}
}

func TestTaskWaitCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := jobs.NewStore(config.Home())
	// running → succeeded while waiting
	running := jobs.Job{ID: "job_wait_ok", Kind: "generate", Capability: "text", Status: jobs.StatusRunning, PID: os.Getpid()}
	if err := store.Save(running); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(60 * time.Millisecond)
		job, _ := store.Load("job_wait_ok")
		job.Status = jobs.StatusSucceeded
		job.Assets = []string{"asset_a1"}
		now := time.Now().UTC()
		job.FinishedAt = &now
		_ = store.Save(job)
	}()
	var out, errb bytes.Buffer
	if code := run([]string{"task", "wait", "job_wait_ok", "--poll-interval", "10ms", "--timeout", "2s", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("wait ok: %d %s %s", code, out.String(), errb.String())
	}
	var payload struct {
		OK     bool `json:"ok"`
		Status string
		Task   struct {
			ID     string   `json:"id"`
			Assets []string `json:"assets"`
		} `json:"task"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil || !payload.OK || payload.Status != "succeeded" || payload.Task.ID != "job_wait_ok" || len(payload.Task.Assets) != 1 {
		t.Fatalf("wait payload = %s (%v)", out.String(), err)
	}
	// failed job → ExitError, ok false with error
	failed := jobs.Job{ID: "job_wait_fail", Kind: "generate", Status: jobs.StatusFailed, Error: "upstream exploded"}
	if err := store.Save(failed); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"task", "wait", "job_wait_fail", "--json"}, &out, &errb); code != ExitError || !bytes.Contains(out.Bytes(), []byte(`"ok": false`)) || !bytes.Contains(out.Bytes(), []byte("upstream exploded")) {
		t.Fatalf("wait failed: %d %s", code, out.String())
	}
	// timeout while still running → ExitTimeout, job untouched
	still := jobs.Job{ID: "job_wait_slow", Kind: "generate", Status: jobs.StatusRunning, PID: os.Getpid()}
	if err := store.Save(still); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"task", "wait", "job_wait_slow", "--timeout", "60ms", "--poll-interval", "20ms", "--json"}, &out, &errb); code != ExitTimeout || !bytes.Contains(out.Bytes(), []byte(`"timedOut": true`)) {
		t.Fatalf("wait timeout: %d %s", code, out.String())
	}
	job, _ := store.Load("job_wait_slow")
	if job.Status != jobs.StatusRunning {
		t.Fatalf("timed-out wait must leave the job running: %+v", job)
	}
	// interrupted job → ExitError with resume hint text
	dead := jobs.Job{ID: "job_wait_dead", Kind: "generate", Status: jobs.StatusRunning, PID: 999999}
	if err := store.Save(dead); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"task", "wait", "job_wait_dead"}, &out, &errb); code != ExitError || !bytes.Contains(errb.Bytes(), []byte("vivat task resume job_wait_dead")) {
		t.Fatalf("wait interrupted: %d %s", code, errb.String())
	}
	// unknown job
	out.Reset()
	errb.Reset()
	if code := run([]string{"task", "wait", "job_nope"}, &out, &errb); code != ExitError {
		t.Fatalf("wait missing: %d %s", code, errb.String())
	}
}
