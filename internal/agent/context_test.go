package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/agentllm"
)

func TestPruneToolResults(t *testing.T) {
	msgs := []agentllm.Message{{Role: "system", Content: "sys"}, {Role: "user", Content: "go"}}
	for i := 0; i < 12; i++ {
		msgs = append(msgs, agentllm.Message{Role: "tool", ToolCallID: "c", Content: strings.Repeat("x", 1200)})
	}
	out := pruneToolResults(msgs)
	// The system and user messages are untouched.
	if out[0].Content != "sys" || out[1].Content != "go" {
		t.Fatal("system/user modified")
	}
	// Older tool results (first 4) are trimmed, the last 8 stay full.
	if !strings.Contains(out[2].Content, "older tool result trimmed") || len([]rune(out[2].Content)) > 900 {
		t.Fatalf("old result not trimmed: %q", out[2].Content[:60])
	}
	if strings.Contains(out[len(out)-1].Content, "trimmed") || len(out[len(out)-1].Content) != 1200 {
		t.Fatal("recent result should stay full")
	}
	// Input is not mutated.
	if len(msgs[2].Content) != 1200 {
		t.Fatal("pruneToolResults mutated its input")
	}
}

func TestSessionSearchAndNoteTools(t *testing.T) {
	home := t.TempDir()
	s, _ := CreateSession(home)
	_, _ = s.Append(Entry{Type: EntryMessage, Role: "user", Content: "generate a trailer"})
	_, _ = s.Append(Entry{Type: EntryToolResult, Name: "vivat_generate", ToolCallID: "c1", Content: `{"assets":[{"id":"asset_deadbeef","mediaType":"video"}],"status":"succeeded"}`})
	_, _ = s.Append(Entry{Type: EntryMessage, Role: "assistant", Content: "The trailer is asset_deadbeef"})

	tbl := map[string]*ToolBinding{}
	for _, b := range BuiltinTools(testBuiltinOpts(home, s)) {
		tbl[b.Name] = b
	}
	out, isErr := tbl["session_search"].Execute(context.Background(), map[string]any{"query": "asset_deadbeef", "limit": float64(5)})
	if isErr || !strings.Contains(out, "asset_deadbeef") || !strings.Contains(out, `"count":2`) {
		t.Fatalf("session_search = %s err=%v", out, isErr)
	}
	// note append/read/replace
	if _, isErr := tbl["note"].Execute(context.Background(), map[string]any{"action": "append", "text": "step 1: generated trailer"}); isErr {
		t.Fatal("note append failed")
	}
	out, isErr = tbl["note"].Execute(context.Background(), map[string]any{"action": "read"})
	if isErr {
		t.Fatalf("note read failed: %s", out)
	}
	var parsed map[string]any
	_ = json.Unmarshal([]byte(out), &parsed)
	if !strings.Contains(parsed["content"].(string), "generated trailer") {
		t.Fatalf("note read = %s", out)
	}
}

func TestPruneToolResultsHardBudget(t *testing.T) {
	// 10 tool results of 20k chars exceed the 160k budget: only the last 8 stay
	// full; older ones are clipped to the hard edge (300 runes).
	msgs := []agentllm.Message{{Role: "system", Content: "sys"}}
	for i := 0; i < 10; i++ {
		msgs = append(msgs, agentllm.Message{Role: "tool", ToolCallID: "c", Content: strings.Repeat("y", 20000)})
	}
	out := pruneToolResults(msgs)
	if len([]rune(out[1].Content)) > 400 || !strings.Contains(out[1].Content, "older tool result trimmed") {
		t.Fatalf("oldest result should be hard-clipped: len=%d", len([]rune(out[1].Content)))
	}
	if len([]rune(out[3].Content)) != 20000 {
		t.Fatalf("recent results must stay full under hard budget: len=%d", len([]rune(out[3].Content)))
	}
	if len([]rune(out[len(out)-1].Content)) != 20000 {
		t.Fatalf("last result must stay full: len=%d", len([]rune(out[len(out)-1].Content)))
	}
}
