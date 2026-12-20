// Package exportjob stores and runs background timeline exports: each job is a
// detached helper process (the vivat CLI) that renders one preset and writes
// its result back into the job record.
package exportjob

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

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

// Save writes a job record atomically.
func Save(path string, job map[string]any) error {
	data, err := json.MarshalIndent(job, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// UpdateFile merges updates into the job JSON (used by the background child
// when it finishes or fails).
func UpdateFile(path string, updates map[string]any) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	job, err := Load(path)
	if err != nil {
		job = map[string]any{}
	}
	for k, v := range updates {
		job[k] = v
	}
	job["updatedAt"] = time.Now().UTC().Format(time.RFC3339)
	return Save(path, job)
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
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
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
	job["pid"] = cmd.Process.Pid
	_ = Save(jobPath, job)
	_ = cmd.Process.Release()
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
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(Dir(), entry.Name())
		job, jerr := Load(path)
		if jerr != nil {
			continue
		}
		job = Refresh(job)
		_ = Save(path, job)
		jobs = append(jobs, job)
	}
	for i := 1; i < len(jobs); i++ {
		for j := i; j > 0; j-- {
			ci, _ := jobs[j]["createdAt"].(string)
			cp, _ := jobs[j-1]["createdAt"].(string)
			if ci > cp || (ci == cp && fmt.Sprint(jobs[j]["id"]) > fmt.Sprint(jobs[j-1]["id"])) {
				jobs[j], jobs[j-1] = jobs[j-1], jobs[j]
				continue
			}
			break
		}
	}
	return jobs, nil
}

// Get loads one job by id and refreshes its status.
func Get(id string) (map[string]any, error) {
	path, err := Path(id)
	if err != nil {
		return nil, err
	}
	job, err := Load(path)
	if err != nil {
		return nil, fmt.Errorf("no export job %s", id)
	}
	job = Refresh(job)
	_ = Save(path, job)
	return job, nil
}

// Cancel kills a running job's process and marks it cancelled.
func Cancel(id string) (map[string]any, error) {
	path, err := Path(id)
	if err != nil {
		return nil, err
	}
	job, err := Load(path)
	if err != nil {
		return nil, fmt.Errorf("no export job %s", id)
	}
	job = Refresh(job)
	if status, _ := job["status"].(string); status == "running" {
		pid, _ := job["pid"].(float64)
		if pid > 0 {
			if proc, perr := os.FindProcess(int(pid)); perr == nil {
				_ = proc.Kill()
			}
		}
		job["status"] = "cancelled"
		job["updatedAt"] = time.Now().UTC().Format(time.RFC3339)
		_ = Save(path, job)
	}
	return job, nil
}
