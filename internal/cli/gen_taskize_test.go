package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/genbg"
	"github.com/vivat-ai/vivat/internal/jobs"
)

// TestGenDefaultTaskizedWithHelper exercises the default CLI path: gen spawns
// a detached helper (here the test binary re-executed via TestMain), waits for
// the terminal job, and prints the stored result. A completed job keeps the
// result payload so a caller timeout cannot lose a paid upstream response.
func TestGenDefaultTaskizedWithHelper(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_GEN_INLINE", "")
	t.Setenv("VIVAT_TEST_HELPER", "1")
	oldExec := genbg.Executable
	genbg.Executable = os.Executable
	t.Cleanup(func() { genbg.Executable = oldExec })

	var mu sync.Mutex
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hello from taskized helper"}}],"usage":{"total_tokens":5}}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}

	var out, errb bytes.Buffer
	code := run([]string{"gen", "text", "--provider", "ds", "--model", "deepseek-chat", "--prompt", "hi", "--idempotency-key", "auto", "--json"}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("taskized gen: code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	var payload struct {
		Status string `json:"status"`
		Text   string `json:"text"`
		Job    struct {
			ID             string          `json:"id"`
			Status         string          `json:"status"`
			IdempotencyKey string          `json:"idempotencyKey"`
			Result         json.RawMessage `json:"result"`
		} `json:"job"`
		Assets []struct {
			ID string `json:"id"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v\n%s", err, out.String())
	}
	if payload.Status != "succeeded" || payload.Text != "hello from taskized helper" || len(payload.Assets) != 1 || !strings.HasPrefix(payload.Job.ID, "job_") {
		t.Fatalf("payload = %s", out.String())
	}
	if !strings.HasPrefix(payload.Job.IdempotencyKey, "vivat-") {
		t.Fatalf("auto idempotency key not recorded: %q", payload.Job.IdempotencyKey)
	}
	store := jobs.NewStore(config.Home())
	job, err := store.Load(payload.Job.ID)
	if err != nil || job.Status != jobs.StatusSucceeded || len(job.Assets) != 1 || len(job.Result) == 0 {
		t.Fatalf("job record = %+v (%v)", job, err)
	}
	// background returns the running job id immediately; the helper still
	// finishes and the stored job keeps the result.
	out.Reset()
	errb.Reset()
	code = run([]string{"gen", "text", "--provider", "ds", "--model", "deepseek-chat", "--prompt", "bg", "--background", "--json"}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("background gen: code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	var bg struct {
		OK         bool   `json:"ok"`
		Background bool   `json:"background"`
		Status     string `json:"status"`
		Job        struct {
			ID string `json:"id"`
		} `json:"job"`
	}
	if err := json.Unmarshal(out.Bytes(), &bg); err != nil || !bg.OK || !bg.Background || bg.Status != jobs.StatusRunning || bg.Job.ID == "" {
		t.Fatalf("background payload = %s", out.String())
	}
	var bgJob jobs.Job
	deadline := time.Now().Add(3 * time.Second)
	for {
		bgJob, err = store.Load(bg.Job.ID)
		if err == nil && bgJob.Status == jobs.StatusSucceeded {
			break
		}
		if time.Now().After(deadline) {
			logData, _ := os.ReadFile(filepath.Join(config.Home(), "tmp", "gen-"+bg.Job.ID+".log"))
			t.Fatalf("background job did not finish: %+v (%v) log=%s", bgJob, err, string(logData))
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(bgJob.Result) == 0 || len(bgJob.Assets) != 1 {
		t.Fatalf("background job record = %+v", bgJob)
	}
	mu.Lock()
	if calls != 2 {
		t.Fatalf("calls = %d", calls)
	}
	mu.Unlock()
}
