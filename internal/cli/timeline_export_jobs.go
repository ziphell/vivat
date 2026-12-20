package cli

import (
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

	"github.com/vivat-ai/vivat/internal/config"
)

var exportExecutable = os.Executable

var exportJobIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func exportJobsDir() string {
	return filepath.Join(config.Home(), "export-jobs")
}

func newExportJobID() string {
	var b [2]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("exp-%d-%s", time.Now().UnixMilli(), hex.EncodeToString(b[:]))
}

func loadExportJob(path string) (map[string]any, error) {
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

func saveExportJob(path string, job map[string]any) error {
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

// updateExportJobFile merges updates into the job JSON (used by the
// background child when it finishes or fails).
func updateExportJobFile(path string, updates map[string]any) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	job, err := loadExportJob(path)
	if err != nil {
		job = map[string]any{}
	}
	for k, v := range updates {
		job[k] = v
	}
	job["updatedAt"] = time.Now().UTC().Format(time.RFC3339)
	return saveExportJob(path, job)
}

// refreshExportJob marks a running job whose process has vanished as failed.
func refreshExportJob(job map[string]any) map[string]any {
	status, _ := job["status"].(string)
	if status != "running" {
		return job
	}
	pid, _ := job["pid"].(float64)
	if pid > 0 && processAlive(int(pid)) {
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

func exportJobPath(id string) (string, error) {
	id = strings.TrimSpace(id)
	if !exportJobIDRe.MatchString(id) {
		return "", fmt.Errorf("invalid export job id %q", id)
	}
	return filepath.Join(exportJobsDir(), id+".json"), nil
}

// launchBackgroundExport starts one detached child process for a single preset.
func launchBackgroundExport(dir, presetID, container string, forwarded []string, out string) (map[string]any, error) {
	if err := os.MkdirAll(exportJobsDir(), 0o755); err != nil {
		return nil, err
	}
	id := newExportJobID()
	jobPath := filepath.Join(exportJobsDir(), id+".json")
	logPath := filepath.Join(exportJobsDir(), id+".log")
	now := time.Now().UTC().Format(time.RFC3339)
	job := map[string]any{
		"id": id, "status": "running", "preset": presetID, "container": container,
		"dir": dir, "out": out, "log": logPath, "createdAt": now, "updatedAt": now,
	}
	if err := saveExportJob(jobPath, job); err != nil {
		return nil, err
	}
	exe, err := exportExecutable()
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
	cmd.SysProcAttr = detachedSysProcAttr()
	if serr := cmd.Start(); serr != nil {
		_ = logFile.Close()
		job["status"] = "failed"
		job["error"] = serr.Error()
		job["updatedAt"] = time.Now().UTC().Format(time.RFC3339)
		_ = saveExportJob(jobPath, job)
		return nil, serr
	}
	_ = logFile.Close()
	job["pid"] = cmd.Process.Pid
	_ = saveExportJob(jobPath, job)
	_ = cmd.Process.Release()
	return job, nil
}

func timelineExportStatus(e *env, target string, asJSON bool) int {
	fail := func(msg string) int {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-export-jobs@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	target = strings.TrimSpace(target)
	if target != "" && target != "all" && target != "*" {
		path, err := exportJobPath(target)
		if err != nil {
			return fail(err.Error())
		}
		job, err := loadExportJob(path)
		if err != nil {
			return fail("no export job " + target)
		}
		job = refreshExportJob(job)
		_ = saveExportJob(path, job)
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-export-jobs@1", map[string]any{"ok": true, "job": job})
			return ExitOK
		}
		printExportJob(e, job)
		return ExitOK
	}
	entries, err := os.ReadDir(exportJobsDir())
	if err != nil && !os.IsNotExist(err) {
		return fail(err.Error())
	}
	jobs := make([]map[string]any, 0)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(exportJobsDir(), entry.Name())
		job, jerr := loadExportJob(path)
		if jerr != nil {
			continue
		}
		job = refreshExportJob(job)
		_ = saveExportJob(path, job)
		jobs = append(jobs, job)
	}
	sort.SliceStable(jobs, func(i, j int) bool {
		ci, _ := jobs[i]["createdAt"].(string)
		cj, _ := jobs[j]["createdAt"].(string)
		if ci != cj {
			return ci > cj
		}
		return fmt.Sprint(jobs[i]["id"]) > fmt.Sprint(jobs[j]["id"])
	})
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-export-jobs@1", map[string]any{"ok": true, "count": len(jobs), "jobs": jobs})
		return ExitOK
	}
	if len(jobs) == 0 {
		fmt.Fprintln(e.out, "no export jobs")
		return ExitOK
	}
	for _, job := range jobs {
		printExportJob(e, job)
	}
	return ExitOK
}

func printExportJob(e *env, job map[string]any) {
	line := fmt.Sprintf("%v  %v  preset=%v", job["id"], job["status"], job["preset"])
	if out, _ := job["out"].(string); out != "" {
		line += "  out=" + out
	}
	if msg, _ := job["error"].(string); msg != "" {
		line += "  error=" + msg
	}
	if result, ok := job["result"].(map[string]any); ok {
		if assetID := fmt.Sprint(result["assetId"]); assetID != "" && assetID != "<nil>" {
			line += "  asset=" + assetID
		}
	}
	fmt.Fprintln(e.out, line)
}

func timelineExportCancel(e *env, id string, asJSON bool) int {
	fail := func(msg string) int {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-export-jobs@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	path, err := exportJobPath(id)
	if err != nil {
		return fail(err.Error())
	}
	job, err := loadExportJob(path)
	if err != nil {
		return fail("no export job " + id)
	}
	job = refreshExportJob(job)
	if status, _ := job["status"].(string); status == "running" {
		pid, _ := job["pid"].(float64)
		if pid > 0 {
			if proc, perr := os.FindProcess(int(pid)); perr == nil {
				_ = proc.Kill()
			}
		}
		job["status"] = "cancelled"
		job["updatedAt"] = time.Now().UTC().Format(time.RFC3339)
		_ = saveExportJob(path, job)
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-export-jobs@1", map[string]any{"ok": true, "job": job})
		return ExitOK
	}
	fmt.Fprintf(e.out, "export job %s is %v\n", id, job["status"])
	return ExitOK
}
