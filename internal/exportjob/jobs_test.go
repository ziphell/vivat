package exportjob

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func newTestJob(t *testing.T, id, status string) string {
	t.Helper()
	path, err := Path(id)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	job := map[string]any{
		"id": id, "status": status, "preset": "project", "container": "mp4",
		"dir": "d", "out": "", "log": filepath.Join(Dir(), id+".log"),
		"createdAt": now, "updatedAt": now,
	}
	if err := Save(path, job); err != nil {
		t.Fatal(err)
	}
	return path
}

// Cancel marks the record under the job lock, and the killed helper's late
// "succeeded"/"failed" write must not override it.
func TestUpdateFileCannotOverrideTerminalStatus(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	id := NewID()
	path := newTestJob(t, id, "running")
	job, err := Cancel(id)
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := job["status"].(string); st != "canceled" {
		t.Fatalf("status after cancel = %q, want canceled", st)
	}
	if err := UpdateFile(path, map[string]any{"status": "succeeded", "result": map[string]any{"assetId": "asset_x"}}); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := got["status"].(string); st != "canceled" {
		t.Fatalf("status = %q, want canceled (late helper write was applied)", st)
	}
	if _, has := got["result"]; has {
		t.Fatal("late helper result was merged into a cancelled job")
	}
	// A metadata-only pid stamp on a finished record is ignored too.
	if err := UpdateFile(path, map[string]any{"pid": 4242}); err != nil {
		t.Fatal(err)
	}
	got, _ = Load(path)
	if _, has := got["pid"]; has {
		t.Fatal("pid stamped on finished job")
	}
}

// Concurrent read-modify-write updates (parent pid stamp, helper finish) must
// not lose keys or collide on the temp file.
func TestUpdateFileSerializesConcurrentMerges(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	id := NewID()
	path := newTestJob(t, id, "running")
	const n = 12
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := UpdateFile(path, map[string]any{fmt.Sprintf("k%d", i): i}); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("UpdateFile: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		if _, ok := got[fmt.Sprintf("k%d", i)]; !ok {
			t.Errorf("key k%d lost", i)
		}
	}
}

// Polling finished jobs must not rewrite their record files every time.
func TestListDoesNotRewriteUnchangedRecords(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	id := NewID()
	path := newTestJob(t, id, "succeeded")
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	info1, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	list, err := List()
	if err != nil || len(list) != 1 {
		t.Fatalf("List = %v, %v", list, err)
	}
	if _, err := Get(id); err != nil {
		t.Fatal(err)
	}
	info2, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info1.ModTime().Equal(info2.ModTime()) {
		t.Fatalf("record rewritten by List/Get: mtime %v -> %v", info1.ModTime(), info2.ModTime())
	}
}

// A running record whose process vanished is refreshed to failed and written
// back exactly once (the next List leaves it alone).
func TestListRefreshesDeadRunningJob(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	id := NewID()
	path := newTestJob(t, id, "running")
	job, _ := Load(path)
	job["pid"] = float64(1 << 28)
	job["createdAt"] = time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	if err := Save(path, job); err != nil {
		t.Fatal(err)
	}
	list, err := List()
	if err != nil || len(list) != 1 {
		t.Fatalf("List = %v, %v", list, err)
	}
	if st, _ := list[0]["status"].(string); st != "failed" {
		t.Fatalf("status = %q, want failed", st)
	}
	got, _ := Load(path)
	if st, _ := got["status"].(string); st != "failed" {
		t.Fatalf("refreshed status was not persisted: %q", st)
	}
}

func TestPruneBeforeRemovesOldFinishedJobsAndLogs(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	old := NewID()
	path := newTestJob(t, old, "succeeded")
	job, _ := Load(path)
	job["updatedAt"] = time.Now().Add(-72 * time.Hour).UTC().Format(time.RFC3339)
	if err := Save(path, job); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(Dir(), old+".log")
	if err := os.WriteFile(logPath, []byte("log"), 0o600); err != nil {
		t.Fatal(err)
	}
	running := NewID()
	newTestJob(t, running, "running")
	recent := NewID()
	newTestJob(t, recent, "succeeded")

	removed, err := PruneBefore(time.Now().Add(-24 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("old finished record still present: %v", err)
	}
	if _, err := os.Stat(logPath); !os.IsNotExist(err) {
		t.Fatalf("old log still present: %v", err)
	}
	if _, err := Get(running); err != nil {
		t.Errorf("running job should be kept: %v", err)
	}
	if _, err := Get(recent); err != nil {
		t.Errorf("recent finished job should be kept: %v", err)
	}
}

func TestTaskFromRecordIncludesProgress(t *testing.T) {
	task := TaskFromRecord(map[string]any{
		"id": "exp-p", "status": "running", "preset": "vertical", "progress": 0.42,
		"createdAt": time.Now().UTC().Format(time.RFC3339),
	})
	if task.Kind != "export" || task.Preset != "vertical" || task.Progress != 0.42 {
		t.Fatalf("task = %+v", task)
	}
}
