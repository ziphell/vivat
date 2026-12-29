package cli

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/exportjob"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/timefmt"
)

// unifiedTasks merges generation/transcription jobs (kind "generate"),
// embedding-index jobs (kind "index") and background export jobs ("export")
// into one newest-first list.
func unifiedTasks(store *jobs.Store, kind string) ([]jobs.Job, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	var out []jobs.Job
	if kind == "" || kind == "all" || kind == "generate" || kind == "index" {
		list, err := store.List()
		if err != nil {
			return nil, err
		}
		for _, j := range list {
			switch kind {
			case "generate":
				if j.Kind != "generate" {
					continue
				}
			case "index":
				if j.Kind != "index" {
					continue
				}
			}
			out = append(out, j)
		}
	}
	if kind == "" || kind == "all" || kind == "export" {
		out = append(out, exportjob.AsTasks()...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func printTaskLine(e *env, j jobs.Job) {
	stage := ""
	if j.Status == jobs.StatusRunning && j.Stage != "" {
		stage = "  [" + j.Stage + "]"
	}
	if (j.Kind == "export" || j.Kind == "index") && j.Status == jobs.StatusRunning && j.Progress > 0 {
		stage = fmt.Sprintf("  [%.0f%%]", j.Progress*100)
	}
	cost := ""
	if j.Billing != nil {
		cost = "  cost=" + j.Billing.Cost + " " + j.Billing.Currency
		if j.Billing.Status == pricing.StatusPartial {
			cost += " (partial)"
		} else if j.Billing.Status == pricing.StatusUnpriced {
			cost = "  cost=unpriced"
		}
	}
	capability := j.Capability
	providerModel := j.Provider + "/" + j.Model
	if j.Kind == "export" {
		capability = "export"
		providerModel = "preset=" + j.Preset
		if j.Out != "" {
			providerModel += " → " + j.Out
		}
	}
	fmt.Fprintf(e.out, "%s  %-28s %-11s %-8s %-24s %s%s%s\n", timefmt.Short(j.CreatedAt), j.ID, j.Status, capability, providerModel, strings.Join(j.Assets, ","), cost, stage)
}

func filterTaskList(list []jobs.Job, statusFilter, providerFilter, modelFilter, capabilityFilter string) []jobs.Job {
	statuses := map[string]bool{}
	for _, s := range strings.Split(statusFilter, ",") {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" && s != "all" {
			statuses[s] = true
		}
	}
	provider := strings.TrimSpace(providerFilter)
	model := strings.TrimSpace(modelFilter)
	capability := strings.ToLower(strings.TrimSpace(capabilityFilter))
	if len(statuses) == 0 && provider == "" && model == "" && capability == "" {
		return list
	}
	out := make([]jobs.Job, 0, len(list))
	for _, j := range list {
		if len(statuses) > 0 && !statuses[strings.ToLower(string(j.Status))] {
			continue
		}
		if provider != "" && !strings.EqualFold(j.Provider, provider) {
			continue
		}
		if model != "" && !strings.EqualFold(j.Model, model) {
			continue
		}
		capOf := j.Capability
		if j.Kind == "export" {
			capOf = "export"
		}
		if capability != "" && !strings.EqualFold(capOf, capability) {
			continue
		}
		out = append(out, j)
	}
	return out
}

func taskListCmd(e *env, store *jobs.Store, args []string) int {
	fs := newFlagSet("task list")
	kind := fs.String("kind", "all", "task kind: all | generate | export | index")
	statusFilter := fs.String("status", "", "only tasks with this status (comma-separated, e.g. running,failed; all = any)")
	providerFilter := fs.String("provider", "", "only tasks from this provider id")
	modelFilter := fs.String("model", "", "only tasks with this model id")
	capabilityFilter := fs.String("capability", "", "only tasks with this capability (text|image|video|audio|transcription|export)")
	limit := fs.Int("limit", 0, "maximum number of newest tasks to return (0 = all)")
	var metaFilter stringList
	fs.Var(&metaFilter, "meta", "only tasks whose job meta matches key=value (repeatable, all pairs must match)")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	k := strings.ToLower(strings.TrimSpace(*kind))
	switch k {
	case "", "all", "generate", "export", "index":
	default:
		fmt.Fprintln(e.err, "usage: vivat task list [--kind all|generate|export|index] [--status s1,s2] [--provider id] [--model id] [--capability c] [--limit N] [--meta k=v]... [--json]")
		return ExitUsage
	}
	if *limit < 0 {
		fmt.Fprintln(e.err, "--limit must be >= 0")
		return ExitUsage
	}
	metaPairs, merr := parseMetaPairs(metaFilter)
	if merr != nil {
		fmt.Fprintln(e.err, merr)
		return ExitUsage
	}
	list, err := unifiedTasks(store, k)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if len(metaPairs) > 0 {
		list = filterJobsByMeta(list, metaPairs)
	}
	list = filterTaskList(list, *statusFilter, *providerFilter, *modelFilter, *capabilityFilter)
	total := len(list)
	if *limit > 0 && len(list) > *limit {
		list = list[:*limit]
	}
	if list == nil {
		list = []jobs.Job{}
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-task-list@1", map[string]any{"count": len(list), "total": total, "tasks": list, "baseCurrency": currentCurrency()})
		return ExitOK
	}
	if len(list) == 0 {
		fmt.Fprintln(e.out, "no tasks")
		return ExitOK
	}
	for _, j := range list {
		printTaskLine(e, j)
	}
	return ExitOK
}

// taskShowExport prints an export job when id is not a generation job.
func taskShowExport(e *env, id string, asJSON bool) (int, bool) {
	rec, err := exportjob.Get(id)
	if err != nil {
		return 0, false
	}
	task := exportjob.TaskFromRecord(rec)
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-task@1", map[string]any{"task": task, "export": rec, "id": task.ID, "status": task.Status, "kind": "export", "capability": "export"})
		return ExitOK, true
	}
	fmt.Fprintf(e.out, "id:         %s\nkind:       export\nstatus:     %s\npreset:     %s\n", task.ID, task.Status, task.Preset)
	if task.Out != "" {
		fmt.Fprintf(e.out, "out:        %s\n", task.Out)
	}
	if logPath, _ := rec["log"].(string); logPath != "" {
		fmt.Fprintf(e.out, "log:        %s\n", logPath)
	}
	if len(task.Assets) > 0 {
		fmt.Fprintf(e.out, "assets:     %s\n", strings.Join(task.Assets, ", "))
	}
	if task.Status == jobs.StatusRunning && task.Progress > 0 {
		fmt.Fprintf(e.out, "progress:   %.0f%%\n", task.Progress*100)
	}
	if task.Error != "" {
		fmt.Fprintf(e.out, "error:      %s\n", task.Error)
	}
	return ExitOK, true
}

// taskCancelExport cancels an export job when id is not a generation job.
func taskCancelExport(e *env, id string, asJSON bool) (int, bool) {
	if _, err := exportjob.Get(id); err != nil {
		return 0, false
	}
	rec, cerr := exportjob.Cancel(id)
	if cerr != nil {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-task-cancel@1", map[string]any{"ok": false, "error": cerr.Error()})
		} else {
			fmt.Fprintln(e.err, cerr)
		}
		return ExitError, true
	}
	task := exportjob.TaskFromRecord(rec)
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-task-cancel@1", map[string]any{"ok": true, "task": task})
		return ExitOK, true
	}
	fmt.Fprintf(e.out, "task %s is %s\n", task.ID, task.Status)
	return ExitOK, true
}

// taskWaitExport blocks until an export job reaches a terminal state; handled
// is false when id is not an export job (the caller then waits on a generation
// job).
func taskWaitExport(e *env, store *jobs.Store, id string, timeout, pollInterval time.Duration, asJSON bool) (int, bool) {
	if _, lerr := store.Load(id); lerr == nil {
		return 0, false
	}
	if _, eerr := exportjob.Get(id); eerr != nil {
		return 0, false
	}
	var deadline time.Time
	if timeout > 0 {
		deadline = time.Now().Add(timeout)
	}
	emit := func(ok bool, payload map[string]any, textMsg string, code int) (int, bool) {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-task-wait@1", payload)
		} else if textMsg != "" {
			if ok {
				fmt.Fprintln(e.out, textMsg)
			} else {
				fmt.Fprintln(e.err, textMsg)
			}
		}
		return code, true
	}
	for {
		rec, err := exportjob.Get(id)
		if err != nil {
			return emit(false, map[string]any{"ok": false, "error": err.Error()}, err.Error(), ExitError)
		}
		task := exportjob.TaskFromRecord(rec)
		switch task.Status {
		case jobs.StatusSucceeded:
			msg := fmt.Sprintf("task %s: succeeded", task.ID)
			for _, aid := range task.Assets {
				msg += "\n  " + aid
			}
			return emit(true, map[string]any{"ok": true, "status": task.Status, "task": task}, msg, ExitOK)
		case jobs.StatusFailed, jobs.StatusCanceled:
			detail := task.Error
			if detail == "" {
				detail = task.Status
			}
			msg := fmt.Sprintf("task %s: %s — %s", task.ID, task.Status, detail)
			return emit(false, map[string]any{"ok": false, "status": task.Status, "error": detail, "task": task}, msg, ExitError)
		}
		if !deadline.IsZero() && !time.Now().Before(deadline) {
			msg := fmt.Sprintf("task %s is still %s after %s — check `vivat task show %s` or keep waiting", task.ID, task.Status, timeout.String(), task.ID)
			return emit(false, map[string]any{"ok": false, "timedOut": true, "status": task.Status, "error": "timed out waiting for the job", "task": task}, msg, ExitTimeout)
		}
		time.Sleep(pollInterval)
	}
}

func prunableTask(j jobs.Job, cutoff time.Time) bool {
	if j.Status == jobs.StatusRunning || j.Status == "" {
		return false
	}
	ref := j.UpdatedAt
	if j.FinishedAt != nil {
		ref = *j.FinishedAt
	}
	return !ref.IsZero() && ref.Before(cutoff)
}

func parseTaskAge(raw string) (time.Duration, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0, fmt.Errorf("--older-than requires an age like 7d or 24h")
	}
	unit := ""
	switch {
	case strings.HasSuffix(s, "d"):
		unit = "d"
	case strings.HasSuffix(s, "w"):
		unit = "w"
	}
	if unit != "" {
		n, err := strconv.ParseFloat(strings.TrimSuffix(s, unit), 64)
		if err != nil || n <= 0 {
			return 0, fmt.Errorf("invalid --older-than %q (use e.g. 7d or 24h)", raw)
		}
		hours := n * 24
		if unit == "w" {
			hours *= 7
		}
		return time.Duration(hours * float64(time.Hour)), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid --older-than %q (use e.g. 7d or 24h)", raw)
	}
	return d, nil
}

// taskPruneCmd removes finished generation tasks and export jobs older than
// --older-than (default 7d); running tasks are always kept.
func taskPruneCmd(e *env, args []string) int {
	fs := newFlagSet("task prune")
	older := fs.String("older-than", "7d", "remove finished tasks older than this age (e.g. 7d, 24h)")
	dryRun := fs.Bool("dry-run", false, "count what would be removed without deleting")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	age, err := parseTaskAge(*older)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	cutoff := time.Now().Add(-age)
	store := jobs.NewStore(config.Home())
	tasks, exports := 0, 0
	if *dryRun {
		if list, lerr := store.List(); lerr == nil {
			for _, j := range list {
				if prunableTask(j, cutoff) {
					tasks++
				}
			}
		}
		if list, lerr := exportjob.List(); lerr == nil {
			for _, rec := range list {
				if prunableTask(exportjob.TaskFromRecord(rec), cutoff) {
					exports++
				}
			}
		}
	} else {
		tasks, err = store.PruneBefore(cutoff)
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		exports, err = exportjob.PruneBefore(cutoff)
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-task-prune@1", map[string]any{
			"ok": true, "olderThan": *older, "dryRun": *dryRun, "tasks": tasks, "exportJobs": exports,
		})
		return ExitOK
	}
	verb := "pruned"
	if *dryRun {
		verb = "would prune"
	}
	fmt.Fprintf(e.out, "%s %d task(s) and %d export job(s) older than %s\n", verb, tasks, exports, *older)
	return ExitOK
}
