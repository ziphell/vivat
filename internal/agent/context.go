package agent

import (
	"strings"

	"github.com/vivat-ai/vivat/internal/agentllm"
)

// Deterministic context management (no extra model calls): recent tool results
// stay in full, older tool results are trimmed in the messages sent to the
// model (the session file keeps the recorded output; session_search can recall
// details). This keeps long sessions bounded without a summarizer.
const (
	keepRecentFullToolResults = 8
	olderToolClipRunes        = 800
	contextBudgetChars        = 160_000
	hardToolClipRunes         = 300
)

// pruneToolResults returns a copy of messages with older tool results clipped.
func pruneToolResults(messages []agentllm.Message) []agentllm.Message {
	// Count tool results and total size (excluding the system prompt).
	toolIdx := make([]int, 0, 8)
	total := 0
	for i := range messages {
		if messages[i].Role == "system" {
			continue
		}
		total += len(messages[i].Content) + 32
		if messages[i].Role == "tool" {
			toolIdx = append(toolIdx, i)
		}
	}
	hard := total > contextBudgetChars
	out := make([]agentllm.Message, len(messages))
	copy(out, messages)
	cutoff := len(toolIdx) - keepRecentFullToolResults
	if cutoff <= 0 {
		return out // recent tool results stay full; nothing is old enough to trim
	}
	for k, i := range toolIdx {
		if k >= cutoff {
			continue // the most recent tool results are always kept intact
		}
		clip := olderToolClipRunes
		if hard {
			clip = hardToolClipRunes
		}
		content := out[i].Content
		if r := []rune(content); len(r) > clip {
			out[i].Content = string(r[:clip]) + "\n…[older tool result trimmed — use session_search to recall details]"
		}
	}
	return out
}

func clipContent(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

func searchEntries(entries []Entry, query string, limit int) []map[string]any {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	if limit <= 0 || limit > 20 {
		limit = 5
	}
	type hit struct {
		priority int
		row      map[string]any
	}
	var hits []hit
	for _, e := range entries {
		fields := []string{e.Content, e.Reasoning}
		for _, c := range e.ToolCalls {
			fields = append(fields, c.Name)
		}
		matched := false
		for _, f := range fields {
			if strings.Contains(strings.ToLower(f), q) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		prio := 1
		if strings.Contains(strings.ToLower(e.Content), q) {
			prio = 0
		}
		row := map[string]any{
			"id": e.ID, "type": e.Type, "role": e.Role, "name": e.Name,
			"snippet": clipContent(strings.ReplaceAll(strings.TrimSpace(e.Content), "\n", " "), 300),
		}
		if e.ToolCallID != "" {
			row["toolCallId"] = e.ToolCallID
		}
		if e.IsError {
			row["isError"] = true
		}
		hits = append(hits, hit{priority: prio, row: row})
	}
	// Prefer content matches, keep chronological order within a priority.
	for i := 1; i < len(hits); i++ {
		for j := i; j > 0 && hits[j].priority < hits[j-1].priority; j-- {
			hits[j], hits[j-1] = hits[j-1], hits[j]
		}
	}
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]map[string]any, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.row)
	}
	return out
}
