package cli

import (
	"os"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/exportjob"
)

func TestExportProgressPollerMirrorsIntoJobRecord(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	jobPath, err := exportjob.Path("exp-prog")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if err := exportjob.Save(jobPath, map[string]any{
		"id": "exp-prog", "status": "running", "preset": "project", "container": "mp4",
		"createdAt": now, "updatedAt": now,
	}); err != nil {
		t.Fatal(err)
	}
	progressPath := jobPath + ".progress"
	stop := startExportProgressPoller(jobPath, progressPath)
	if err := os.WriteFile(progressPath, []byte("0.4000"), 0o600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		job, lerr := exportjob.Get("exp-prog")
		if lerr == nil {
			if p, ok := job["progress"].(float64); ok && p >= 0.39 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("job progress was not updated: %v (%v)", job, lerr)
		}
		time.Sleep(100 * time.Millisecond)
	}
	stop()
	if _, err := os.Stat(progressPath); !os.IsNotExist(err) {
		t.Fatalf("progress file should be removed by stop: %v", err)
	}
	// A late poller stop never rewrites a finished record.
	if err := exportjob.UpdateFile(jobPath, map[string]any{"status": "succeeded"}); err != nil {
		t.Fatal(err)
	}
	job, _ := exportjob.Get("exp-prog")
	if st, _ := job["status"].(string); st != "succeeded" {
		t.Fatalf("status = %q, want succeeded", st)
	}
}
