// Package jobs stores generation job records (one JSON file per job under
// $VIVAT_HOME/jobs). The file store keeps v1 dependency-free; it can move to
// SQLite later without changing the record shape.
package jobs

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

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
	ID          string         `json:"id"`
	Kind        string         `json:"kind"` // generate
	Capability  string         `json:"capability,omitempty"`
	Status      string         `json:"status"`
	Provider    string         `json:"provider,omitempty"`
	Protocol    string         `json:"protocol,omitempty"`
	Model       string         `json:"model,omitempty"`
	PromptChars int            `json:"promptChars,omitempty"`
	CreatedAt   time.Time      `json:"createdAt"`
	UpdatedAt   time.Time      `json:"updatedAt"`
	FinishedAt  *time.Time     `json:"finishedAt,omitempty"`
	Assets      []string       `json:"assets,omitempty"`
	Usage       map[string]any `json:"usage,omitempty"`
	Error       string         `json:"error,omitempty"`
	// PID is the process running the job (used to detect interrupted jobs).
	PID int `json:"pid,omitempty"`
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
}

// Store keeps job records as JSON files.
type Store struct {
	Root string
}

// NewStore returns the job store under home (usually config.Home()).
func NewStore(home string) *Store {
	return &Store{Root: filepath.Join(home, "jobs")}
}

// NewID returns a new sortable job id.
func NewID() string {
	buf := make([]byte, 3)
	_, _ = rand.Read(buf)
	return fmt.Sprintf("job_%011x%s", time.Now().UnixMilli(), hex.EncodeToString(buf))
}

func (s *Store) path(id string) string { return filepath.Join(s.Root, id+".json") }

// Save writes the job record atomically.
func (s *Store) Save(job Job) error {
	if strings.TrimSpace(job.ID) == "" {
		return fmt.Errorf("job id is required")
	}
	job.UpdatedAt = time.Now().UTC()
	if job.CreatedAt.IsZero() {
		job.CreatedAt = job.UpdatedAt
	}
	if err := os.MkdirAll(s.Root, 0o700); err != nil {
		return err
	}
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
	return os.Rename(tmpName, s.path(job.ID))
}

// Delete removes a job record file (used to roll back a reserved job that
// never started).
func (s *Store) Delete(id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("empty job id")
	}
	err := os.Remove(s.path(id))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Load reads one job record.
func (s *Store) Load(id string) (Job, error) {
	data, err := os.ReadFile(s.path(id))
	if err != nil {
		return Job{}, fmt.Errorf("job %s: %w", id, err)
	}
	var job Job
	if err := json.Unmarshal(data, &job); err != nil {
		return Job{}, fmt.Errorf("parse job %s: %w", id, err)
	}
	if refreshJob(&job) {
		_ = s.Save(job)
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
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.Root, e.Name()))
		if err != nil {
			continue
		}
		var job Job
		if json.Unmarshal(data, &job) == nil {
			if refreshJob(&job) {
				_ = s.Save(job)
			}
			out = append(out, job)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}
