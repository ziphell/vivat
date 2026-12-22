package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionAppendLoadAndActivePath(t *testing.T) {
	home := t.TempDir()
	s, err := CreateSession(home)
	if err != nil {
		t.Fatal(err)
	}
	if !ValidSessionID(s.ID) {
		t.Fatalf("bad id %q", s.ID)
	}
	e1, err := s.Append(Entry{Type: EntryMessage, Role: "user", Content: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	e2, err := s.Append(Entry{Type: EntryMessage, Role: "assistant", ToolCalls: []ToolCallEntry{{ID: "call_1", Name: "vivat_models", Arguments: map[string]any{"capability": "video"}}}})
	if err != nil {
		t.Fatal(err)
	}
	e3, err := s.Append(Entry{Type: EntryToolResult, ToolCallID: "call_1", Name: "vivat_models", Content: `{"count":1}`})
	if err != nil {
		t.Fatal(err)
	}
	if e1.ID == "" || e2.ParentID != e1.ID || e3.ParentID != e2.ID {
		t.Fatalf("parent links: %+v %+v %+v", e1, e2, e3)
	}

	loaded, err := LoadSession(home, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Entries) != 3 {
		t.Fatalf("entries = %d", len(loaded.Entries))
	}
	path := loaded.ActivePath()
	if len(path) != 3 || path[0].Content != "hello" || path[2].Type != EntryToolResult {
		t.Fatalf("active path = %+v", path)
	}
	if got := loaded.Entries[1].ToolCalls[0].Arguments["capability"]; got != "video" {
		t.Fatalf("arguments lost: %+v", loaded.Entries[1].ToolCalls)
	}
}

func TestSessionListForkCloneRemove(t *testing.T) {
	home := t.TempDir()
	s, err := CreateSession(home)
	if err != nil {
		t.Fatal(err)
	}
	e1, _ := s.Append(Entry{Type: EntryMessage, Role: "user", Content: "first question"})
	_, _ = s.Append(Entry{Type: EntryMessage, Role: "assistant", Content: "answer 1", Model: "p/m"})
	_, _ = s.Append(Entry{Type: EntryMessage, Role: "user", Content: "second question"})
	_, _ = s.Append(Entry{Type: EntryMessage, Role: "assistant", Content: "answer 2", Model: "p/m"})

	list, err := ListSessions(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != s.ID || list[0].Title != "first question" || list[0].Model != "p/m" || list[0].Entries != 4 {
		t.Fatalf("list = %+v", list)
	}

	// Fork from the first entry copies only that prefix.
	forked, err := ForkSession(home, s.ID, e1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(forked.Entries) != 1 || forked.Entries[0].ID != e1.ID {
		t.Fatalf("fork entries = %+v", forked.Entries)
	}
	if forked.ID == s.ID {
		t.Fatal("fork must be a new session")
	}

	// Clone copies the whole active path.
	cloned, err := CloneSession(home, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cloned.Entries) != 4 || cloned.ID == s.ID {
		t.Fatalf("clone entries = %d id=%s", len(cloned.Entries), cloned.ID)
	}
	// The original is untouched.
	orig, _ := LoadSession(home, s.ID)
	if len(orig.Entries) != 4 {
		t.Fatalf("original changed: %d", len(orig.Entries))
	}

	// Fork rejects an entry that is not on the active path.
	if _, err := ForkSession(home, s.ID, "e9999"); err == nil || !strings.Contains(err.Error(), "not on the active path") {
		t.Fatalf("fork unknown entry err = %v", err)
	}

	// RemoveSession also removes the session's scratchpad note.
	notesPath := filepath.Join(SessionsDir(home), forked.ID+".notes.md")
	if err := os.WriteFile(notesPath, []byte("note"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RemoveSession(home, forked.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(notesPath); !os.IsNotExist(err) {
		t.Fatalf("notes file should be removed with the session: %v", err)
	}
	list, _ = ListSessions(home)
	if len(list) != 2 {
		t.Fatalf("after remove list = %+v", list)
	}
	if LatestSession(home) == "" {
		t.Fatal("latest session missing")
	}
	if ValidSessionID("../evil") || ValidSessionID("") || ValidSessionID("sess-") {
		t.Fatal("invalid ids accepted")
	}
}

func TestMemoryLimits(t *testing.T) {
	home := t.TempDir()
	if _, err := AppendMemoryFile(home, false, "prefers Seed Audio for music"); err != nil {
		t.Fatal(err)
	}
	m, u := ReadMemory(home)
	if !strings.Contains(m, "Seed Audio") || u != "" {
		t.Fatalf("memory=%q user=%q", m, u)
	}
	// Over-limit write is refused with the limit in the message.
	big := strings.Repeat("字", MaxMemoryRunes+1)
	if err := WriteMemoryFile(home, false, big); err == nil || !strings.Contains(err.Error(), "character limit") {
		t.Fatalf("over-limit err = %v", err)
	}
	// Appending past the limit is refused too.
	if _, err := AppendMemoryFile(home, false, big); err == nil {
		t.Fatal("append over limit should fail")
	}
	// USER.md has its own smaller limit.
	if err := WriteMemoryFile(home, true, strings.Repeat("x", MaxUserRunes+1)); err == nil {
		t.Fatal("user over limit should fail")
	}
	if err := WriteMemoryFile(home, true, "name: Ryan"); err != nil {
		t.Fatal(err)
	}
	if err := ClearMemoryFile(home, true); err != nil {
		t.Fatal(err)
	}
	_, u = ReadMemory(home)
	if u != "" {
		t.Fatalf("user after clear = %q", u)
	}
}
