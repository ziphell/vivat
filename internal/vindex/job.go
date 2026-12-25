package vindex

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"time"

	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/jobs"
)

// KindIndex is the jobs.Job.Kind recorded for semantic index builds.
const KindIndex = "index"

// RunJob runs one index sync as a tracked task (jobs store kind "index"): the
// job record carries stage + 0..1 progress while running and the SyncStats
// summary in Result when finished, so `vivat task list/show`, the WebUI task
// list and GET /api/tasks show it like generation/export tasks.
func RunJob(ctx context.Context, home string, embedFn EmbedFunc, opts SyncOptions) (*SyncStats, string, error) {
	store := jobs.NewStore(home)
	id := opts.JobID
	if id == "" {
		id = jobs.NewID()
	}
	job := jobs.Job{
		ID:         id,
		Kind:       KindIndex,
		Capability: KindIndex,
		Status:     jobs.StatusRunning,
		Provider:   "local",
		Model:      embed.DefaultModel,
		Stage:      "scan",
		CreatedAt:  time.Now().UTC(),
		PID:        os.Getpid(),
	}
	_ = store.Save(job)

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	canceled := false
	userProgress := opts.Progress
	total := 0
	opts.Progress = func(stage string, done, tot int) {
		if stage == "start" {
			total = tot
		}
		frac := 0.0
		if total > 0 {
			frac = float64(done) / float64(total)
			if frac > 1 {
				frac = 1
			}
		}
		_, uerr := store.Update(job.ID, func(j *jobs.Job) error {
			if j.Status == jobs.StatusCanceled {
				return jobs.ErrJobCanceled
			}
			if stage != "" && stage != "start" {
				j.Stage = stage
			}
			j.Progress = frac
			return nil
		})
		if errors.Is(uerr, jobs.ErrJobCanceled) {
			// `vivat task cancel` / the WebUI marked the record canceled: stop
			// the sync cooperatively between embedding batches.
			canceled = true
			cancel()
		}
		if userProgress != nil {
			userProgress(stage, done, tot)
		}
	}

	_, stats, err := Sync(runCtx, home, embedFn, opts)
	now := time.Now().UTC()
	if canceled {
		return stats, job.ID, jobs.ErrJobCanceled
	}
	if err != nil {
		_, _ = store.Update(job.ID, func(j *jobs.Job) error {
			j.Status = jobs.StatusFailed
			j.Error = err.Error()
			j.UpdatedAt = now
			j.FinishedAt = &now
			return nil
		})
		return stats, job.ID, err
	}
	payload, _ := json.Marshal(map[string]any{
		"status":         jobs.StatusSucceeded,
		"model":          stats.Model,
		"dim":            stats.Dim,
		"records":        stats.Records,
		"desired":        stats.Desired,
		"added":          stats.Added,
		"updated":        stats.Updated,
		"removed":        stats.Removed,
		"skipped":        stats.Skipped,
		"embeddedTexts":  stats.EmbeddedTexts,
		"embeddedImages": stats.EmbeddedImages,
		"durationMs":     stats.DurationMs,
	})
	_, _ = store.Update(job.ID, func(j *jobs.Job) error {
		j.Status = jobs.StatusSucceeded
		j.Stage = "done"
		j.Progress = 1
		j.Result = payload
		j.UpdatedAt = now
		j.FinishedAt = &now
		return nil
	})
	return stats, job.ID, nil
}
