// Package jobs stores generation job records (one JSON file per job under
// $VIVAT_HOME/jobs). The file store keeps v1 dependency-free; it can move to
// SQLite later without changing the record shape.
package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gofrs/flock"

	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/proc"
)

// Status values for Job.Status.
const (
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusCanceled  = "canceled"
	// StatusInterrupted means the process that owned a running job exited
	// (crash, Ctrl-C, restart) before the job finished; it can be resumed when
	// a remote task id was recorded.
	StatusInterrupted = "interrupted"
)

// Job is one generation job record.
type Job struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // generate | export
	// Preset / Out / Progress describe a background export task (kind "export").
	Preset      string  `json:"preset,omitempty"`
	Out         string  `json:"out,omitempty"`
	Progress    float64 `json:"progress,omitempty"`
	Capability  string  `json:"capability,omitempty"`
	Status      string  `json:"status"`
	Provider    string  `json:"provider,omitempty"`
	Protocol    string  `json:"protocol,omitempty"`
	Model       string  `json:"model,omitempty"`
	PromptChars int     `json:"promptChars,omitempty"`
	// Prompt keeps the generation prompt text (truncated) so it can be shown,
	// searched and embedded later; PromptChars is the full length.
	Prompt string `json:"prompt,omitempty"`
	// Meta carries caller-supplied string metadata attached to the job (e.g.
	// shot production: {"shot":"s1","script":"…","requirement":"…"}). Never
	// sent to the provider; echoed by task list/show.
	Meta       map[string]string `json:"meta,omitempty"`
	CreatedAt  time.Time         `json:"createdAt"`
	UpdatedAt  time.Time         `json:"updatedAt"`
	FinishedAt *time.Time        `json:"finishedAt,omitempty"`
	Assets     []string          `json:"assets,omitempty"`
	// InputAssets lists source media asset ids referenced by the request (e.g.
	// a transcription's input audio/video), so results can be attributed to the
	// source media instead of only the generated text/SRT outputs.
	InputAssets []string       `json:"inputAssets,omitempty"`
	Usage       map[string]any `json:"usage,omitempty"`
	Error       string         `json:"error,omitempty"`
	// CancelNote records side effects/limits of a cancellation (e.g. a gateway
	// in-flight request cancellation result) so a canceled job never reads as
	// silently free when a remote charge may still settle.
	CancelNote string `json:"cancelNote,omitempty"`
	// PID is the process running the job (used to detect interrupted jobs).
	PID int `json:"pid,omitempty"`
	// Helper is true when the job runs in the detached helper process spawned
	// by `vivat gen` (so `vivat task cancel` may stop that process); jobs run
	// in-process by an MCP server or `vivat serve` leave it false.
	Helper bool `json:"helper,omitempty"`
	// Trace is true when this job requested (or inherited) an upstream HTTP
	// trace JSONL under $VIVAT_HOME/traces/<id>.jsonl; resume keeps writing it.
	Trace bool `json:"trace,omitempty"`
	// RemoteTaskID / ResultID are the upstream task identifiers once the
	// provider accepted the request; they let a job be resumed after a restart.
	RemoteTaskID string `json:"remoteTaskId,omitempty"`
	ResultID     string `json:"resultId,omitempty"`
	// Stage is the last progress stage reported by the host or upstream
	// (submitted / processing / a readable queue stage).
	Stage string `json:"stage,omitempty"`
	// Resume holds the provider request context needed to poll the remote task
	// again after a restart (provider, protocol, model and a sanitized request).
	Resume json.RawMessage `json:"resume,omitempty"`
	// IdempotencyKey is the caller-provided (or request-derived) idempotency /
	// cache key sent to the provider for protocols that use one.
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
	// Result stores the terminal generation result (text, reasoning,
	// transcription, usage) so a completed job stays readable after the
	// process that ran it is gone.
	Result json.RawMessage `json:"result,omitempty"`
	// Billing is the local cost audit record computed from the normalized
	// usage and the price packs under $VIVAT_HOME/prices (nil when no price
	// entry matched). Audit only — not an account ledger.
	Billing *Billing `json:"billing,omitempty"`
	// Quote is the pre-execution cost quote (price pack tier evaluated on
	// usage predicted from the request inputs), recorded when the job runs.
	Quote *pricing.QuoteResult `json:"quote,omitempty"`
	// PriceSnapshot is the minimal price pack entry matched at submission; the
	// pre-run quote and final local billing both stay on this locked version.
	PriceSnapshot *pricing.Pack `json:"priceSnapshot,omitempty"`
}

// Billing is the cost audit record of a succeeded job.
type Billing struct {
	Status         string         `json:"status"` // computed | partial | unpriced
	Currency       string         `json:"currency,omitempty"`
	CostMicros     int64          `json:"costMicrocredits,omitempty"`
	Cost           string         `json:"cost,omitempty"` // formatted amount, e.g. "0.0123"
	Mode           string         `json:"mode,omitempty"`
	Tier           int            `json:"tier,omitempty"`
	PriceKey       string         `json:"priceKey,omitempty"`
	Pack           string         `json:"pack,omitempty"`
	PriceUpdatedAt string         `json:"priceUpdatedAt,omitempty"`
	Missing        []string       `json:"missing,omitempty"`
	Usage          *pricing.Usage `json:"usage,omitempty"`
	// Locked marks a cost locked from an exact input-derived quote at
	// submission; provider usage did not reprice it.
	Locked bool `json:"locked,omitempty"`
}

// Store keeps job records as JSON files.
type Store struct {
	Root string
}

// NewStore returns the job store under home (usually config.Home()).
func NewStore(home string) *Store {
	return &Store{Root: filepath.Join(home, "jobs")}
}

// ErrJobCanceled is returned when a write would overwrite a job the user
// already canceled: a canceled job stays canceled, whatever a late helper,
// progress callback or resume tries to record.
var ErrJobCanceled = errors.New("job was canceled")

var jobIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// NewID returns a new sortable job id.
func NewID() string {
	buf := make([]byte, 3)
	_, _ = rand.Read(buf)
	return fmt.Sprintf("job_%011x%s", time.Now().UnixMilli(), hex.EncodeToString(buf))
}

func (s *Store) path(id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" || !jobIDRe.MatchString(id) {
		return "", fmt.Errorf("invalid job id %q", id)
	}
	return filepath.Join(s.Root, id+".json"), nil
}

// acquire takes the per-job cross-process lock so the parent, a helper, a
// progress callback and `vivat task cancel` never clobber each other's
// read-modify-write of one record.
func (s *Store) acquire(id string) (*flock.Flock, error) {
	if err := os.MkdirAll(s.Root, 0o700); err != nil {
		return nil, err
	}
	fl := flock.New(filepath.Join(s.Root, "."+id+".lock"))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ok, err := fl.TryLockContext(ctx, 25*time.Millisecond)
	if err != nil {
		_ = fl.Close()
		return nil, err
	}
	if !ok {
		_ = fl.Close()
		return nil, fmt.Errorf("job %s: timed out waiting for the job lock", id)
	}
	return fl, nil
}

func releaseLock(fl *flock.Flock) {
	if fl == nil {
		return
	}
	_ = fl.Unlock()
	_ = fl.Close()
}

func (s *Store) loadFile(path string) (Job, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Job{}, err
	}
	var job Job
	if err := json.Unmarshal(data, &job); err != nil {
		return Job{}, err
	}
	// Records on disk always carry UTC timestamps, whatever zone wrote them.
	job.CreatedAt = job.CreatedAt.UTC()
	job.UpdatedAt = job.UpdatedAt.UTC()
	return job, nil
}

// writeLocked marshals job and swaps it in atomically (temp file + rename).
// The caller holds the per-job lock.
func (s *Store) writeLocked(path string, job Job) error {
	job.UpdatedAt = time.Now().UTC()
	if job.CreatedAt.IsZero() {
		job.CreatedAt = job.UpdatedAt
	}
	// Never persist a non-UTC offset: the same instant must serialize to the
	// same bytes on every machine (idempotency fingerprints, byte-stable JSON).
	job.CreatedAt = job.CreatedAt.UTC()
	data, err := json.MarshalIndent(job, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.Root, ".job-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// Save writes the job record atomically. A record already canceled on disk is
// not overwritten by a non-canceled state; ErrJobCanceled is returned instead.
func (s *Store) Save(job Job) error {
	path, err := s.path(job.ID)
	if err != nil {
		return err
	}
	fl, err := s.acquire(strings.TrimSpace(job.ID))
	if err != nil {
		return err
	}
	defer releaseLock(fl)
	if cur, lerr := s.loadFile(path); lerr == nil && cur.Status == StatusCanceled && job.Status != StatusCanceled {
		return ErrJobCanceled
	}
	return s.writeLocked(path, job)
}

// Update applies mutate to the stored record under the job lock and writes it
// back. A mutate error aborts without writing (e.g. "already succeeded"); a
// canceled record cannot leave the canceled state through Update.
func (s *Store) Update(id string, mutate func(*Job) error) (Job, error) {
	path, err := s.path(id)
	if err != nil {
		return Job{}, err
	}
	fl, err := s.acquire(strings.TrimSpace(id))
	if err != nil {
		return Job{}, err
	}
	defer releaseLock(fl)
	job, err := s.loadFile(path)
	if err != nil {
		return Job{}, fmt.Errorf("job %s: %w", strings.TrimSpace(id), err)
	}
	wasCanceled := job.Status == StatusCanceled
	if err := mutate(&job); err != nil {
		return job, err
	}
	if wasCanceled && job.Status != StatusCanceled {
		return job, ErrJobCanceled
	}
	if err := s.writeLocked(path, job); err != nil {
		return job, err
	}
	return job, nil
}

// Delete removes a job record file (used to roll back a reserved job that
// never started).
func (s *Store) Delete(id string) error {
	path, err := s.path(id)
	if err != nil {
		return err
	}
	if err := os.Remove(path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	return nil
}

// Load reads one job record, marking a running job whose owning process has
// vanished as interrupted (and persisting that transition under the lock).
func (s *Store) Load(id string) (Job, error) {
	path, err := s.path(id)
	if err != nil {
		return Job{}, fmt.Errorf("job %s: %w", strings.TrimSpace(id), err)
	}
	fl, err := s.acquire(strings.TrimSpace(id))
	if err != nil {
		return Job{}, err
	}
	defer releaseLock(fl)
	job, err := s.loadFile(path)
	if err != nil {
		return Job{}, fmt.Errorf("job %s: %w", strings.TrimSpace(id), err)
	}
	if refreshJob(&job) {
		_ = s.writeLocked(path, job)
	}
	return job, nil
}

// refreshJob marks a running job whose owning process has vanished as
// interrupted. Jobs without a recorded PID are left as written.
func refreshJob(job *Job) bool {
	if job.Status != StatusRunning || job.PID <= 0 || proc.Alive(job.PID) {
		return false
	}
	job.Status = StatusInterrupted
	job.UpdatedAt = time.Now().UTC()
	return true
}

// List returns all job records, newest first.
func (s *Store) List() ([]Job, error) {
	entries, err := os.ReadDir(s.Root)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]Job, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		if !jobIDRe.MatchString(id) {
			continue
		}
		job, lerr := s.Load(id)
		if lerr == nil {
			out = append(out, job)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// PruneBefore deletes finished job records last updated before cutoff and
// returns how many were removed. Running jobs are kept.
func (s *Store) PruneBefore(cutoff time.Time) (int, error) {
	entries, err := os.ReadDir(s.Root)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		if !jobIDRe.MatchString(id) {
			continue
		}
		path, perr := s.path(id)
		if perr != nil {
			continue
		}
		fl, lerr := s.acquire(id)
		if lerr != nil {
			continue
		}
		job, jerr := s.loadFile(path)
		pruned := false
		if jerr == nil && job.Status != StatusRunning {
			ref := job.UpdatedAt
			if job.FinishedAt != nil {
				ref = *job.FinishedAt
			}
			if !ref.IsZero() && ref.Before(cutoff) {
				if os.Remove(path) == nil {
					removed++
					pruned = true
				}
			}
		}
		releaseLock(fl)
		if pruned {
			_ = os.Remove(filepath.Join(s.Root, "."+id+".lock"))
		}
	}
	return removed, nil
}
