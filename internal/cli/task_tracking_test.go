package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
)

func TestTaskTrackingCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := jobs.NewStore(config.Home())
	dead := jobs.Job{ID: "job_dead", Kind: "generate", Capability: "video", Status: jobs.StatusRunning, PID: 999999, Stage: "processing", RemoteTaskID: "task-9"}
	if err := store.Save(dead); err != nil {
		t.Fatal(err)
	}
	failed := jobs.Job{ID: "job_failed", Kind: "generate", Capability: "image", Status: jobs.StatusFailed, Error: "upstream exploded"}
	if err := store.Save(failed); err != nil {
		t.Fatal(err)
	}
	succeeded := jobs.Job{ID: "job_ok", Kind: "generate", Capability: "text", Status: jobs.StatusSucceeded, Assets: []string{"asset_x"}}
	if err := store.Save(succeeded); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer

	// show: dead running job is reported interrupted with a resume hint
	if code := run([]string{"task", "show", "job_dead", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("show dead: %d %s", code, errb.String())
	}
	var shown struct {
		Task jobs.Job `json:"task"`
	}
	if err := json.Unmarshal(out.Bytes(), &shown); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if shown.Task.Status != jobs.StatusInterrupted || shown.Task.Stage != "processing" || shown.Task.RemoteTaskID != "task-9" {
		t.Fatalf("dead task = %+v", shown.Task)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"task", "show", "job_dead"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), "status:     interrupted") || !strings.Contains(out.String(), "vivat task resume job_dead") || !strings.Contains(out.String(), "remoteTask: task-9") {
		t.Fatalf("show dead text: %d %s", code, out.String())
	}
	// show: failure keeps the error
	out.Reset()
	errb.Reset()
	if code := run([]string{"task", "show", "job_failed"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), "error:      upstream exploded") {
		t.Fatalf("show failed: %d %s", code, out.String())
	}
	// list shows interrupted
	out.Reset()
	errb.Reset()
	if code := run([]string{"task", "list"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), "interrupted") {
		t.Fatalf("list: %d %s", code, out.String())
	}

	// resume errors
	out.Reset()
	errb.Reset()
	if code := run([]string{"task", "resume", "job_failed"}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "no remote task to resume") {
		t.Fatalf("resume bare: %d %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"task", "resume", "job_missing", "--json"}, &out, &errb); code != ExitError || !strings.Contains(out.String(), `"ok": false`) {
		t.Fatalf("resume missing: %d %s", code, out.String())
	}

	// cancel marks the job canceled; already succeeded is refused; unknown is an error
	out.Reset()
	errb.Reset()
	if code := run([]string{"task", "cancel", "job_failed", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("cancel: %d %s", code, errb.String())
	}
	var canceled struct {
		OK   bool     `json:"ok"`
		Task jobs.Job `json:"task"`
	}
	if err := json.Unmarshal(out.Bytes(), &canceled); err != nil || !canceled.OK || canceled.Task.Status != jobs.StatusCanceled {
		t.Fatalf("cancel payload = %s (%v)", out.String(), err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"task", "cancel", "job_ok"}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "already succeeded") {
		t.Fatalf("cancel succeeded: %d %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"task", "cancel", "job_missing"}, &out, &errb); code != ExitError {
		t.Fatalf("cancel missing: %d %s", code, errb.String())
	}
}
