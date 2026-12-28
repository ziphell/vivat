// Package taskops holds task pruning helpers shared by the HTTP management
// API and the MCP task tool.
package taskops

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/exportjob"
	"github.com/vivat-ai/vivat/internal/jobs"
)

// ParseAge parses an age like "7d", "24h", "2w" or a Go duration ("30m").
func ParseAge(raw string) (time.Duration, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0, fmt.Errorf("older_than is required (e.g. 7d or 24h)")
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
			return 0, fmt.Errorf("invalid older_than %q (use e.g. 7d or 24h)", raw)
		}
		hours := n * 24
		if unit == "w" {
			hours *= 7
		}
		return time.Duration(hours * float64(time.Hour)), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid older_than %q (use e.g. 7d or 24h)", raw)
	}
	return d, nil
}

// Prunable reports whether a finished job is old enough to prune. Running or
// unknown-status jobs are never pruned.
func Prunable(j jobs.Job, cutoff time.Time) bool {
	if j.Status == jobs.StatusRunning || j.Status == "" {
		return false
	}
	ref := j.UpdatedAt
	if j.FinishedAt != nil {
		ref = *j.FinishedAt
	}
	return !ref.IsZero() && ref.Before(cutoff)
}

// Prune removes (or with dryRun, counts) finished generation/index tasks and
// export jobs older than cutoff.
func Prune(home string, cutoff time.Time, dryRun bool) (tasks int, exports int, err error) {
	store := jobs.NewStore(home)
	if dryRun {
		if list, lerr := store.List(); lerr == nil {
			for _, j := range list {
				if Prunable(j, cutoff) {
					tasks++
				}
			}
		}
		if list, lerr := exportjob.List(); lerr == nil {
			for _, rec := range list {
				if Prunable(exportjob.TaskFromRecord(rec), cutoff) {
					exports++
				}
			}
		}
		return tasks, exports, nil
	}
	tasks, err = store.PruneBefore(cutoff)
	if err != nil {
		return 0, 0, err
	}
	exports, err = exportjob.PruneBefore(cutoff)
	if err != nil {
		return tasks, 0, err
	}
	return tasks, exports, nil
}
