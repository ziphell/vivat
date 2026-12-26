package jobs

import (
	"errors"
	"os"
	"sync"
	"testing"
	"time"
)

func TestCanceledJobCannotBeOverwritten(t *testing.T) {
	store := NewStore(t.TempDir())
	job := Job{ID: "job_cancel", Status: StatusRunning, PID: os.Getpid()}
	if err := store.Save(job); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update("job_cancel", func(j *Job) error {
		j.Status = StatusCanceled
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// A late helper finishing (or reporting progress) must not resurrect it.
	finished := job
	finished.Status = StatusSucceeded
	if err := store.Save(finished); !errors.Is(err, ErrJobCanceled) {
		t.Fatalf("Save after cancel: err = %v, want ErrJobCanceled", err)
	}
	progress := job
	progress.Stage = "processing"
	if err := store.Save(progress); !errors.Is(err, ErrJobCanceled) {
		t.Fatalf("progress Save after cancel: err = %v, want ErrJobCanceled", err)
	}
	got, err := store.Load("job_cancel")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusCanceled {
		t.Fatalf("status = %q, want canceled", got.Status)
	}
	if got.Stage != "" {
		t.Fatalf("canceled record was modified: stage = %q", got.Stage)
	}
}

func TestUpdateCannotLeaveCanceled(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.Save(Job{ID: "job_leave", Status: StatusCanceled}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update("job_leave", func(j *Job) error {
		j.Status = StatusRunning
		return nil
	}); !errors.Is(err, ErrJobCanceled) {
		t.Fatalf("Update leaving canceled: err = %v, want ErrJobCanceled", err)
	}
	got, _ := store.Load("job_leave")
	if got.Status != StatusCanceled {
		t.Fatalf("status = %q, want canceled", got.Status)
	}
}

// Concurrent read-modify-write updates from helpers/progress callbacks must
// not lose writes: the per-job lock serializes them.
func TestConcurrentUpdatesDoNotLoseWrites(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.Save(Job{ID: "job_race", Status: StatusRunning, PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	const n = 16
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := store.Update("job_race", func(j *Job) error {
				j.PromptChars++
				return nil
			})
			if err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("Update: %v", err)
	}
	got, err := store.Load("job_race")
	if err != nil {
		t.Fatal(err)
	}
	if got.PromptChars != n {
		t.Fatalf("PromptChars = %d, want %d (lost updates)", got.PromptChars, n)
	}
}

func TestLoadMarksDeadRunningJobInterrupted(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.Save(Job{ID: "job_dead", Status: StatusRunning, PID: 1 << 28}); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load("job_dead")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusInterrupted {
		t.Fatalf("status = %q, want interrupted", got.Status)
	}
}

func TestPruneBeforeKeepsRunningAndRecent(t *testing.T) {
	store := NewStore(t.TempDir())
	old := time.Now().Add(-72 * time.Hour)
	if err := store.Save(Job{ID: "job_old_done", Status: StatusSucceeded, FinishedAt: &old}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(Job{ID: "job_old_running", Status: StatusRunning, PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(Job{ID: "job_new_done", Status: StatusFailed}); err != nil {
		t.Fatal(err)
	}
	removed, err := store.PruneBefore(time.Now().Add(-24 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	if _, err := os.Stat(store.Root + string(os.PathSeparator) + "job_old_done.json"); !os.IsNotExist(err) {
		t.Fatalf("old finished job still present: %v", err)
	}
	for _, id := range []string{"job_old_running", "job_new_done"} {
		if _, err := store.Load(id); err != nil {
			t.Errorf("%s should be kept: %v", id, err)
		}
	}
}

func TestInvalidJobIDRejected(t *testing.T) {
	store := NewStore(t.TempDir())
	if _, err := store.Load("../escape"); err == nil {
		t.Fatal("invalid job id should be rejected")
	}
	if err := store.Save(Job{ID: "a/b", Status: StatusRunning}); err == nil {
		t.Fatal("invalid job id should be rejected on Save")
	}
}

func TestJobMetaPersists(t *testing.T) {
	store := NewStore(t.TempDir())
	now := time.Now().UTC()
	job := Job{
		ID: "job_meta1", Kind: "generate", Status: StatusSucceeded,
		CreatedAt: now, UpdatedAt: now,
		Meta: map[string]string{"shot": "s1", "script": "/abs/script.xml", "requirement": "1ae6f166b174efaf"},
	}
	if err := store.Save(job); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Meta) != 3 || loaded.Meta["shot"] != "s1" || loaded.Meta["requirement"] != "1ae6f166b174efaf" {
		t.Fatalf("meta = %+v", loaded.Meta)
	}
	list, err := store.List()
	if err != nil || len(list) != 1 || list[0].Meta["script"] != "/abs/script.xml" {
		t.Fatalf("list = %+v err=%v", list, err)
	}
}
