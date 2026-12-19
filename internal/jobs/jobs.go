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
)

// Status values for Job.Status.
const (
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusCanceled  = "canceled"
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
	return job, nil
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
			out = append(out, job)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}
