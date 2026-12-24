package cli

import (
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/exportjob"
)

func exportJobsDir() string                               { return exportjob.Dir() }
func loadExportJob(path string) (map[string]any, error)   { return exportjob.Load(path) }
func saveExportJob(path string, job map[string]any) error { return exportjob.Save(path, job) }
func updateExportJobFile(path string, updates map[string]any) error {
	return exportjob.UpdateFile(path, updates)
}
func refreshExportJob(job map[string]any) map[string]any { return exportjob.Refresh(job) }
func exportJobPath(id string) (string, error)            { return exportjob.Path(id) }
func processAlive(pid int) bool                          { return exportjob.ProcessAlive(pid) }

func launchBackgroundExport(dir, presetID, container string, forwarded []string, out string) (map[string]any, error) {
	return exportjob.Launch(dir, presetID, container, forwarded, out)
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
		job, err := exportjob.Get(target)
		if err != nil {
			return fail(err.Error())
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-export-jobs@1", map[string]any{"ok": true, "job": job})
			return ExitOK
		}
		printExportJob(e, job)
		return ExitOK
	}
	jobs, err := exportjob.List()
	if err != nil {
		return fail(err.Error())
	}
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
	if p, ok := job["progress"].(float64); ok && p > 0 && fmt.Sprint(job["status"]) == "running" {
		line += fmt.Sprintf("  progress=%.0f%%", p*100)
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
	job, err := exportjob.Cancel(id)
	if err != nil {
		return fail(err.Error())
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-export-jobs@1", map[string]any{"ok": true, "job": job})
		return ExitOK
	}
	fmt.Fprintf(e.out, "export job %s is %v\n", id, job["status"])
	return ExitOK
}
