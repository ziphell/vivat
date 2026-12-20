package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestExportJobStatusAndCancel(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	if err := os.MkdirAll(exportJobsDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	// a completed job shows its asset/out
	done := map[string]any{
		"id": "exp-done", "status": "completed", "preset": "project", "container": "mp4", "out": "film.mp4",
		"createdAt": "2026-12-20T10:00:00Z",
		"result":    map[string]any{"assetId": "asset_123", "bytes": 1000},
	}
	if err := saveExportJob(filepath.Join(exportJobsDir(), "exp-done.json"), done); err != nil {
		t.Fatal(err)
	}
	// a running job whose process is gone is marked failed
	orphan := map[string]any{"id": "exp-orphan", "status": "running", "preset": "square", "pid": 999999, "createdAt": "2026-12-20T09:00:00Z"}
	if err := saveExportJob(filepath.Join(exportJobsDir(), "exp-orphan.json"), orphan); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"timeline", "export", "--status", "exp-orphan", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("status orphan: %d %s", code, errb.String())
	}
	var payload struct {
		OK  bool `json:"ok"`
		Job struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Error  string `json:"error"`
		} `json:"job"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil || !payload.OK || payload.Job.Status != "failed" || payload.Job.Error == "" {
		t.Fatalf("orphan payload = %+v (%v)", payload, err)
	}
	// listing shows both jobs, newest first, and text output mentions asset
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "export", "--status", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("status all: %d %s", code, errb.String())
	}
	var list struct {
		OK    bool             `json:"ok"`
		Count int              `json:"count"`
		Jobs  []map[string]any `json:"jobs"`
	}
	if err := json.Unmarshal(out.Bytes(), &list); err != nil || !list.OK || list.Count != 2 || list.Jobs[0]["id"] != "exp-done" || list.Jobs[1]["id"] != "exp-orphan" {
		t.Fatalf("list = %+v (%v)", list, err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "export", "--status"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), "asset_123") || !strings.Contains(out.String(), "exp-orphan") {
		t.Fatalf("status text: %d %s", code, out.String())
	}
	// missing job / bad id
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "export", "--status", "nope"}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "no export job") {
		t.Fatalf("missing status: %d %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "export", "--status", "../evil"}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "invalid export job id") {
		t.Fatalf("bad id: %d %s", code, errb.String())
	}

	// cancel kills a live helper process and marks the job cancelled
	var helper *exec.Cmd
	if runtime.GOOS == "windows" {
		helper = exec.Command("cmd", "/c", "ping", "-n", "30", "127.0.0.1")
	} else {
		helper = exec.Command("sleep", "30")
	}
	if err := helper.Start(); err != nil {
		t.Skip("cannot start helper process:", err)
	}
	defer func() {
		_ = helper.Process.Kill()
		_, _ = helper.Process.Wait()
	}()
	running := map[string]any{"id": "exp-live", "status": "running", "preset": "vertical", "pid": helper.Process.Pid, "createdAt": "2026-12-20T11:00:00Z"}
	if err := saveExportJob(filepath.Join(exportJobsDir(), "exp-live.json"), running); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "export", "--cancel", "exp-live", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("cancel: %d %s", code, errb.String())
	}
	var cancelled struct {
		OK  bool `json:"ok"`
		Job struct {
			Status string `json:"status"`
		} `json:"job"`
	}
	if err := json.Unmarshal(out.Bytes(), &cancelled); err != nil || !cancelled.OK || cancelled.Job.Status != "cancelled" {
		t.Fatalf("cancel payload = %+v (%v)", cancelled, err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for processAlive(helper.Process.Pid) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
}
