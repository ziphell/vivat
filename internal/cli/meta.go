package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/jobs"
)

// parseMetaPairs parses repeatable key=value job metadata flags (--meta).
func parseMetaPairs(values []string) (map[string]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(values))
	for _, raw := range values {
		key, value, ok := strings.Cut(raw, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return nil, fmt.Errorf("invalid --meta %q (want key=value)", raw)
		}
		out[key] = strings.TrimSpace(value)
	}
	return out, nil
}

// formatMetaPairs renders job metadata as sorted key=value pairs.
func formatMetaPairs(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+m[k])
	}
	return strings.Join(parts, " ")
}

// filterJobsByMeta keeps the jobs whose Meta carries every given pair.
func filterJobsByMeta(list []jobs.Job, want map[string]string) []jobs.Job {
	out := make([]jobs.Job, 0, len(list))
	for _, j := range list {
		match := true
		for k, v := range want {
			if j.Meta[k] != v {
				match = false
				break
			}
		}
		if match {
			out = append(out, j)
		}
	}
	return out
}
