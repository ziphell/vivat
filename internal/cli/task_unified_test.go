package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/exportjob"
	"github.com/vivat-ai/vivat/internal/jobs"
)

func TestTaskUnifiedListShowCancelWaitAndPrune(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := jobs.NewStore(config.Home())
	now := time.Now().UTC()
	old := now.Add(-10 * 24 * time.Hour)

	if err := store.Save(jobs.Job{ID: "job_gen", Kind: "generate", Capability: "image", Status: jobs.StatusSucceeded, Provider: "p", Model: "m", Assets: []string{"asset_g"}, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(jobs.Job{ID: "job_old", Kind: "generate", Capability: "text", Status: jobs.StatusSucceeded, FinishedAt: &old}); err != nil {
		t.Fatal(err)
	}
	// A legacy export record ("completed") is shown with the unified status.
	if err := exportjob.Save(filepath.Join(exportjob.Dir(), "exp-ui.json"), map[string]any{
		"id": "exp-ui", "status": "completed", "preset": "vertical", "container": "mp4", "out": "out.mp4",
		"createdAt": now.Add(-time.Minute).Format(time.RFC3339), "updatedAt": now.Format(time.RFC3339),
		"result": map[string]any{"assetId": "asset_exp"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := exportjob.Save(filepath.Join(exportjob.Dir(), "exp-old.json"), map[string]any{
		"id": "exp-old", "status": "succeeded", "preset": "project", "container": "mp4",
		"createdAt": old.Format(time.RFC3339), "updatedAt": old.Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	if err := exportjob.Save(filepath.Join(exportjob.Dir(), "exp-live.json"), map[string]any{
		"id": "exp-live", "status": "running", "preset": "square", "container": "mp4",
		"createdAt": now.Format(time.RFC3339), "updatedAt": now.Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}

	var out, errb bytes.Buffer
	runJSON := func(args ...string) map[string]any {
		t.Helper()
		out.Reset()
		errb.Reset()
		if code := run(args, &out, &errb); code != ExitOK {
			t.Fatalf("%v: exit %d: %s %s", args, code, out.String(), errb.String())
		}
		payload := map[string]any{}
		if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
			t.Fatalf("%v: json: %v\n%s", args, err, out.String())
		}
		return payload
	}

	// list includes generation and export tasks, newest first.
	listed := runJSON("task", "list", "--json")
	if got := int(listed["count"].(float64)); got != 5 {
		t.Fatalf("task list count = %d, want 5 (%v)", got, listed)
	}
	byID := map[string]map[string]any{}
	for _, raw := range listed["tasks"].([]any) {
		task := raw.(map[string]any)
		byID[task["id"].(string)] = task
	}
	expView := byID["exp-ui"]
	if expView == nil || expView["kind"] != "export" || expView["status"] != "succeeded" || expView["preset"] != "vertical" || expView["out"] != "out.mp4" {
		t.Fatalf("export task projection = %v", expView)
	}
	if assets, _ := expView["assets"].([]any); len(assets) != 1 || assets[0] != "asset_exp" {
		t.Fatalf("export task assets = %v", expView["assets"])
	}
	if byID["job_gen"] == nil || byID["job_gen"]["kind"] != "generate" {
		t.Fatalf("generation task missing: %v", listed)
	}

	exportOnly := runJSON("task", "list", "--kind", "export", "--json")
	if got := int(exportOnly["count"].(float64)); got != 3 {
		t.Fatalf("task list --kind export count = %d, want 3", got)
	}
	for _, raw := range exportOnly["tasks"].([]any) {
		if task := raw.(map[string]any); task["kind"] != "export" {
			t.Fatalf("non-export task in --kind export: %v", task)
		}
	}

	// show / wait for an export task.
	shown := runJSON("task", "show", "exp-ui", "--json")
	if task, _ := shown["task"].(map[string]any); task["kind"] != "export" || task["preset"] != "vertical" {
		t.Fatalf("task show exp-ui = %v", shown)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"task", "show", "exp-ui"}, &out, &errb); code != ExitOK || !bytes.Contains(out.Bytes(), []byte("kind:       export")) {
		t.Fatalf("task show exp-ui text: %d %s %s", code, out.String(), errb.String())
	}
	waited := runJSON("task", "wait", "exp-ui", "--timeout", "2s", "--json")
	if waited["ok"] != true || waited["status"] != "succeeded" {
		t.Fatalf("task wait exp-ui = %v", waited)
	}

	// cancel an export task.
	canceled := runJSON("task", "cancel", "exp-live", "--json")
	if task, _ := canceled["task"].(map[string]any); task == nil || task["status"] != "canceled" || task["kind"] != "export" {
		t.Fatalf("task cancel exp-live = %v", canceled)
	}

	// prune: dry-run counts, real run removes old finished tasks only.
	dry := runJSON("task", "prune", "--older-than", "7d", "--dry-run", "--json")
	if dry["tasks"].(float64) != 1 || dry["exportJobs"].(float64) != 1 || dry["dryRun"] != true {
		t.Fatalf("prune dry-run = %v", dry)
	}
	pruned := runJSON("task", "prune", "--older-than", "7d", "--json")
	if pruned["tasks"].(float64) != 1 || pruned["exportJobs"].(float64) != 1 || pruned["dryRun"] != false {
		t.Fatalf("prune = %v", pruned)
	}
	if _, err := os.Stat(filepath.Join(exportjob.Dir(), "exp-old.json")); !os.IsNotExist(err) {
		t.Fatalf("old export job not pruned: %v", err)
	}
	if _, err := store.Load("job_old"); err == nil {
		t.Fatal("old generation task not pruned")
	}
	if _, err := store.Load("job_gen"); err != nil {
		t.Fatalf("recent generation task was pruned: %v", err)
	}
	if _, err := exportjob.Get("exp-ui"); err != nil {
		t.Fatalf("recent export job was pruned: %v", err)
	}
}

func TestParseTaskAge(t *testing.T) {
	cases := []struct {
		in      string
		want    time.Duration
		wantErr bool
	}{
		{"7d", 7 * 24 * time.Hour, false},
		{"1.5d", 36 * time.Hour, false},
		{"2w", 14 * 24 * time.Hour, false},
		{"24h", 24 * time.Hour, false},
		{"30m", 30 * time.Minute, false},
		{"", 0, true},
		{"-7d", 0, true},
		{"abc", 0, true},
	}
	for _, tc := range cases {
		got, err := parseTaskAge(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseTaskAge(%q) = %v, want error", tc.in, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("parseTaskAge(%q) = %v, %v; want %v", tc.in, got, err, tc.want)
		}
	}
}
