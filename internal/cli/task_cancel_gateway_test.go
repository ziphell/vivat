package cli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
)

func TestTaskCancelGatewayRecordsDetachedBillingNote(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(500)
	}))
	defer srv.Close()
	code, out, errOut := runCLI(t, "provider", "add", "gw", "--protocol", "vivat-api-chat", "--key", "sk-vm-test", "--base-url", srv.URL, "--model", "dashscope/qwen3.8-flash")
	if code != ExitOK {
		t.Fatalf("provider add exit=%d out=%s err=%s", code, out, errOut)
	}
	store := jobs.NewStore(config.Home())
	if err := store.Save(jobs.Job{
		ID: "job_gw_cancel_1", Kind: "generate", Capability: "text", Status: jobs.StatusRunning,
		Provider: "gw", Protocol: "vivat-api-chat", Model: "dashscope/qwen3.8-flash",
		CreatedAt: time.Now().UTC(), Helper: false,
	}); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runCLI(t, "task", "cancel", "job_gw_cancel_1", "--json")
	if code != ExitOK {
		t.Fatalf("task cancel exit=%d out=%s err=%s", code, out, errOut)
	}
	if calls.Load() != 0 {
		t.Fatalf("task cancel should not call the gateway; calls=%d", calls.Load())
	}
	job, err := store.Load("job_gw_cancel_1")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != jobs.StatusCanceled || !strings.Contains(job.CancelNote, "gateway request is detached") || !strings.Contains(job.CancelNote, "charge actual usage") {
		t.Fatalf("canceled job = %+v", job)
	}
}
