// Package exportjob stores and runs background timeline exports: each job is a
// detached helper process (the vivat CLI) that renders one preset and writes
// its result back into the job record.
package exportjob

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gofrs/flock"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/proc"
)

// Executable resolves the CLI binary used for helper processes (tests may override).
var Executable = os.Executable

var jobIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Dir is where job records and logs live.
func Dir() string {
	return filepath.Join(config.Home(), "export-jobs")
}

// ProcessAlive reports whether a pid is a live process.
func ProcessAlive(pid int) bool { return proc.Alive(pid) }

// NewID returns a fresh job id.
func NewID() string {
	var b [2]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("exp-%d-%s", time.Now().UnixMilli(), hex.EncodeToString(b[:]))
}

func isTerminal(status string) bool {
	switch status {
	case "completed", "failed", "cancelled":
		return true
	}
	return false
}

// acquireLock takes the per-job cross-process lock; the parent (stamping the
// pid), the helper (finishing) and `--cancel` all update one record through it.
func acquireLock(path string) (*flock.Flock, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	fl := flock.New(path + ".lock")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ok, err := fl.TryLockContext(ctx, 25*time.Millisecond)
	if err != nil {
		_ = fl.Close()
		return nil, err
	}
	if !ok {
		_ = fl.Close()
		return nil, fmt.Errorf("export job %s: timed out waiting for the job lock", filepath.Base(path))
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

// Load reads one job record.
func Load(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	job := map[string]any{}
	if err := json.Unmarshal(raw, &job); err != nil {
		return nil, err
	}
	return job, nil
}

// saveLocked marshals job and swaps it in atomically (unique temp file +
// rename). The caller holds the job lock.
func saveLocked(path string, job map[string]any) error {
	data, err := json.MarshalIndent(job, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".exp-*")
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

// Save writes a job record atomically under the job lock.
func Save(path string, job map[string]any) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	fl, err := acquireLock(path)
	if err != nil {
		return err
	}
	defer releaseLock(fl)
	return saveLocked(path, job)
}

// UpdateFile merges updates into the job JSON (used by the parent stamping the
// pid and by the background child when it finishes or fails). Once a record
// is terminal (completed / failed / cancelled) another process can no longer
// change its status: a late helper cannot turn a cancelled job into completed.
func UpdateFile(path string, updates map[string]any) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	fl, err := acquireLock(path)
	if err != nil {
		return err
	}
	defer releaseLock(fl)
	job, lerr := Load(path)
	if lerr != nil {
		job = map[string]any{}
	}
	existingStatus, _ := job["status"].(string)
	incomingStatus, hasStatus := updates["status"].(string)
	if isTerminal(existingStatus) {
		if !hasStatus || incomingStatus == existingStatus {
			// Metadata-only updates (e.g. the parent stamping a pid) and
			// identical status rewrites are harmless; skip them on a finished
			// record so it stays stable.
			if !hasStatus {
				return nil
			}
		} else {
			return nil
		}
	}
	for k, v := range updates {
		job[k] = v
	}
	job["updatedAt"] = time.Now().UTC().Format(time.RFC3339)
	return saveLocked(path, job)
}

// Refresh marks a running job whose process has vanished as failed.
func Refresh(job map[string]any) map[string]any {
	status, _ := job["status"].(string)
	if status != "running" {
		return job
	}
	pid, _ := job["pid"].(float64)
	if pid > 0 && proc.Alive(int(pid)) {
		return job
	}
	if pid <= 0 {
		// The parent writes the pid just after Start; give a fresh job time.
		if created, _ := job["createdAt"].(string); created != "" {
			if t, err := time.Parse(time.RFC3339, created); err == nil && time.Since(t) < 15*time.Second {
				return job
			}
		}
	}
	job["status"] = "failed"
	if _, has := job["error"]; !has {
		job["error"] = "background process exited without reporting a result"
	}
	job["updatedAt"] = time.Now().UTC().Format(time.RFC3339)
	return job
}

// loadRefreshed reads a record under the job lock, applies Refresh and writes
// the record back only when the refresh actually changed its status (polling
// finished jobs no longer rewrites every file).
func loadRefreshed(path string) (map[string]any, error) {
	fl, err := acquireLock(path)
	if err != nil {
		return nil, err
	}
	defer releaseLock(fl)
	job, err := Load(path)
	if err != nil {
		return nil, err
	}
	before, _ := job["status"].(string)
	job = Refresh(job)
	after, _ := job["status"].(string)
	if after != before {
		if serr := saveLocked(path, job); serr != nil {
			return job, serr
		}
	}
	return job, nil
}

// Path resolves a job id to its record path.
func Path(id string) (string, error) {
	id = strings.TrimSpace(id)
	if !jobIDRe.MatchString(id) {
		return "", fmt.Errorf("invalid export job id %q", id)
	}
	return filepath.Join(Dir(), id+".json"), nil
}

// Launch starts one detached child process for a single preset.
func Launch(dir, presetID, container string, forwarded []string, out string) (map[string]any, error) {
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return nil, err
	}
	id := NewID()
	jobPath := filepath.Join(Dir(), id+".json")
	logPath := filepath.Join(Dir(), id+".log")
	now := time.Now().UTC().Format(time.RFC3339)
	job := map[string]any{
		"id": id, "status": "running", "preset": presetID, "container": container,
		"dir": dir, "out": out, "log": logPath, "createdAt": now, "updatedAt": now,
	}
	if err := Save(jobPath, job); err != nil {
		return nil, err
	}
	exe, err := Executable()
	if err != nil {
		return nil, err
	}
	args := []string{"timeline", "export", dir, "--container", container, "--preset", presetID, "--json", "--job-file", jobPath}
	args = append(args, forwarded...)
	logFile, lerr := os.Create(logPath)
	if lerr != nil {
		return nil, lerr
	}
	cmd := exec.Command(exe, args...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Env = os.Environ()
	cmd.SysProcAttr = proc.DetachedSysProcAttr()
	if serr := cmd.Start(); serr != nil {
		_ = logFile.Close()
		job["status"] = "failed"
		job["error"] = serr.Error()
		job["updatedAt"] = time.Now().UTC().Format(time.RFC3339)
		_ = Save(jobPath, job)
		return nil, serr
	}
	_ = logFile.Close()
	pid := cmd.Process.Pid
	job["pid"] = pid
	// Stamp the pid under the job lock so an early helper write (progress or
	// even a terminal state) is never clobbered.
	_ = UpdateFile(jobPath, map[string]any{"pid": pid})
	_ = cmd.Process.Release()
	if cur, lerr := Load(jobPath); lerr == nil {
		return cur, nil
	}
	return job, nil
}

// List returns every job record, newest first, refreshing running ones.
func List() ([]map[string]any, error) {
	entries, err := os.ReadDir(Dir())
	if err != nil {
		if os.IsNotExist(err) {
			return []map[string]any{}, nil
		}
		return nil, err
	}
	jobs := make([]map[string]any, 0)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		path := filepath.Join(Dir(), entry.Name())
		job, jerr := loadRefreshed(path)
		if jerr != nil {
			continue
		}
		jobs = append(jobs, job)
	}
	sort.Slice(jobs, func(i, j int) bool {
		ci, _ := jobs[i]["createdAt"].(string)
		cj, _ := jobs[j]["createdAt"].(string)
		if ci == cj {
			return fmt.Sprint(jobs[i]["id"]) > fmt.Sprint(jobs[j]["id"])
		}
		return ci > cj
	})
	return jobs, nil
}

// Get loads one job by id and refreshes its status.
func Get(id string) (map[string]any, error) {
	path, err := Path(id)
	if err != nil {
		return nil, err
	}
	job, jerr := loadRefreshed(path)
	if jerr != nil {
		if os.IsNotExist(jerr) {
			return nil, fmt.Errorf("no export job %s", id)
		}
		return nil, jerr
	}
	return job, nil
}

// Cancel kills a running job's process and marks it cancelled. The record is
// marked under the job lock so the killed helper cannot write "completed" or
// "failed" over it afterwards.
func Cancel(id string) (map[string]any, error) {
	path, err := Path(id)
	if err != nil {
		return nil, err
	}
	fl, err := acquireLock(path)
	if err != nil {
		return nil, err
	}
	defer releaseLock(fl)
	job, err := Load(path)
	if err != nil {
		return nil, fmt.Errorf("no export job %s", id)
	}
	before, _ := job["status"].(string)
	job = Refresh(job)
	if status, _ := job["status"].(string); status == "running" {
		pid, _ := job["pid"].(float64)
		if pid > 0 {
			if p, perr := os.FindProcess(int(pid)); perr == nil {
				_ = p.Kill()
			}
		}
		job["status"] = "cancelled"
		job["updatedAt"] = time.Now().UTC().Format(time.RFC3339)
		_ = saveLocked(path, job)
	} else if after, _ := job["status"].(string); after != before {
		_ = saveLocked(path, job)
	}
	return job, nil
}

// PruneBefore removes finished job records (and their logs) last updated before
// cutoff, returning how many records were removed.
func PruneBefore(cutoff time.Time) (int, error) {
	entries, err := os.ReadDir(Dir())
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		path := filepath.Join(Dir(), entry.Name())
		fl, lerr := acquireLock(path)
		if lerr != nil {
			continue
		}
		job, jerr := Load(path)
		pruned := false
		if jerr == nil {
			status, _ := job["status"].(string)
			if isTerminal(status) {
				ref, _ := job["updatedAt"].(string)
				if ref == "" {
					ref, _ = job["createdAt"].(string)
				}
				if t, terr := time.Parse(time.RFC3339, ref); terr == nil && t.Before(cutoff) {
					if os.Remove(path) == nil {
						removed++
						pruned = true
					}
				}
			}
		}
		releaseLock(fl)
		if pruned {
			base := strings.TrimSuffix(path, ".json")
			_ = os.Remove(base + ".log")
			_ = os.Remove(path + ".lock")
		}
	}
	return removed, nil
}
