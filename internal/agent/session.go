package agent

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/llmthread"
)

// sessionAssetRefRe matches content-addressed asset ids referenced from
// session entries (asset_ + 16 hex digits, optionally prefixed by asset:).
var sessionAssetRefRe = regexp.MustCompile(`asset_[0-9a-f]{16}`)

// attachSessionEntryAssets binds every asset referenced by the given entries
// to the session: once a message/tool call using an attachment is recorded,
// the attachment becomes session-owned (no longer staging / TTL-expiring).
func attachSessionEntryAssets(home, sessionID string, entries ...Entry) {
	if strings.TrimSpace(home) == "" || strings.TrimSpace(sessionID) == "" || len(entries) == 0 {
		return
	}
	seen := map[string]bool{}
	ids := make([]string, 0)
	add := func(text string) {
		for _, id := range sessionAssetRefRe.FindAllString(text, -1) {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	for _, e := range entries {
		add(e.Content)
		for _, tc := range e.ToolCalls {
			if b, err := json.Marshal(tc.Arguments); err == nil {
				add(string(b))
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	_, _ = assets.NewStore(home).AttachToSession(ids, sessionID)
}

func sessionHomeFromPath(path string) string {
	// <home>/sessions/<id>.jsonl → <home>
	return filepath.Dir(filepath.Dir(path))
}

// Session entry types.
const (
	EntryMessage     = "message"
	EntryToolResult  = "tool_result"
	EntrySummary     = "summary"
	EntryInterrupted = "interrupted"
	EntryComposition = "composition"
)

// ToolCallEntry is one recorded tool invocation inside an assistant message.
type ToolCallEntry struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments,omitempty"`
}

// Entry is one line of a session JSONL file. Entries are append-only; the
// active conversation is the chain from the last entry back to the root via
// ParentID (fork writes a new file copying that chain).
type Entry struct {
	ID         string          `json:"id"`
	ParentID   string          `json:"parentId,omitempty"`
	At         time.Time       `json:"at"`
	Type       string          `json:"type"` // message | tool_result | summary
	Role       string          `json:"role,omitempty"`
	Content    string          `json:"content,omitempty"`
	Reasoning  string          `json:"reasoning,omitempty"`
	ToolCalls  []ToolCallEntry `json:"toolCalls,omitempty"`
	ToolCallID string          `json:"toolCallId,omitempty"`
	Name       string          `json:"name,omitempty"`
	IsError    bool            `json:"isError,omitempty"`
	DurationMs int64           `json:"durationMs,omitempty"`
	Provider   string          `json:"provider,omitempty"`
	Model      string          `json:"model,omitempty"`
	// Usage is the step's token usage (provider-shaped; pricing.NormalizeUsage
	// reads it). UsageSource is "reported" (from the provider) or "estimated".
	Usage       map[string]any `json:"usage,omitempty"`
	UsageSource string         `json:"usageSource,omitempty"`
}

// SessionsDir returns $VIVAT_HOME/sessions.
func SessionsDir(home string) string { return filepath.Join(home, "sessions") }

// SessionPath returns the JSONL file path for a session id.
func SessionPath(home, id string) string { return filepath.Join(SessionsDir(home), id+".jsonl") }

// ValidSessionID reports whether id is a safe session handle.
func ValidSessionID(id string) bool {
	id = strings.TrimSpace(id)
	if len(id) < 10 || !llmthread.ValidID(id) {
		return false
	}
	return strings.HasPrefix(id, "sess-") || strings.HasPrefix(id, "sess_")
}

// NewSessionID returns a new sortable session id.
func NewSessionID() string {
	id := llmthread.NewID("sess")
	// llmthread.NewID returns "sess-<8hex>"; make ids sortable by time too.
	return fmt.Sprintf("sess-%011x-%s", time.Now().UnixMilli(), id[len("sess-"):])
}

// Session is a loaded JSONL conversation.
type Session struct {
	ID      string
	Path    string
	Entries []Entry
}

// CreateSession creates a new empty session file under home.
func CreateSession(home string) (*Session, error) {
	if err := os.MkdirAll(SessionsDir(home), 0o700); err != nil {
		return nil, err
	}
	id := NewSessionID()
	path := SessionPath(home, id)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	_ = f.Close()
	return &Session{ID: id, Path: path}, nil
}

// LoadSession reads a session JSONL file.
func LoadSession(home, id string) (*Session, error) {
	id = strings.TrimSpace(id)
	if !ValidSessionID(id) {
		return nil, fmt.Errorf("session %q is not a valid handle (expected sess-…)", id)
	}
	path := SessionPath(home, id)
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("session %s: %w", id, err)
	}
	defer f.Close()
	s := &Session{ID: id, Path: path}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 32*1024*1024)
	line := 0
	for sc.Scan() {
		line++
		text := strings.TrimSpace(sc.Text())
		if text == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal([]byte(text), &e); err != nil {
			return nil, fmt.Errorf("session %s line %d: %w", id, line, err)
		}
		s.Entries = append(s.Entries, e)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return s, nil
}

func nextEntryID(entries []Entry) string {
	return fmt.Sprintf("e%04d", len(entries)+1)
}

// Append appends one entry to the session file. ID and At are filled when
// empty; ParentID defaults to the current active leaf (last entry).
func (s *Session) Append(e Entry) (Entry, error) {
	if e.ID == "" {
		e.ID = nextEntryID(s.Entries)
	}
	if e.ParentID == "" && len(s.Entries) > 0 {
		e.ParentID = s.Entries[len(s.Entries)-1].ID
	}
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	data, err := json.Marshal(e)
	if err != nil {
		return Entry{}, err
	}
	f, err := os.OpenFile(s.Path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return Entry{}, err
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		_ = f.Close()
		return Entry{}, err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return Entry{}, err
	}
	if err := f.Close(); err != nil {
		return Entry{}, err
	}
	s.Entries = append(s.Entries, e)
	// Promote referenced attachments to session ownership: an attachment used
	// in a sent message/tool call follows the session instead of staging TTL.
	attachSessionEntryAssets(sessionHomeFromPath(s.Path), s.ID, e)
	return e, nil
}

// ActivePath returns the conversation chain from the root to the active leaf
// (the last entry) following ParentID links.
func (s *Session) ActivePath() []Entry {
	if len(s.Entries) == 0 {
		return nil
	}
	byID := make(map[string]Entry, len(s.Entries))
	for _, e := range s.Entries {
		byID[e.ID] = e
	}
	cur := s.Entries[len(s.Entries)-1]
	seen := map[string]bool{}
	path := make([]Entry, 0, len(s.Entries))
	for cur.ID != "" && !seen[cur.ID] {
		seen[cur.ID] = true
		path = append(path, cur)
		if cur.ParentID == "" {
			break
		}
		next, ok := byID[cur.ParentID]
		if !ok {
			break
		}
		cur = next
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	return path
}

// CloneSession copies the active path of id into a brand new session file.
func CloneSession(home, id string) (*Session, error) {
	src, err := LoadSession(home, id)
	if err != nil {
		return nil, err
	}
	return writeSessionFrom(home, src.ActivePath())
}

// ForkSession creates a new session file from the active path of id up to and
// including entryID (empty entryID = the active leaf).
func ForkSession(home, id, entryID string) (*Session, error) {
	src, err := LoadSession(home, id)
	if err != nil {
		return nil, err
	}
	path := src.ActivePath()
	if len(path) == 0 {
		return nil, fmt.Errorf("session %s has no entries to fork from", id)
	}
	if entryID == "" {
		return writeSessionFrom(home, path)
	}
	idx := -1
	for i, e := range path {
		if e.ID == entryID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("entry %q is not on the active path of session %s", entryID, id)
	}
	return writeSessionFrom(home, path[:idx+1])
}

func writeSessionFrom(home string, entries []Entry) (*Session, error) {
	if err := os.MkdirAll(SessionsDir(home), 0o700); err != nil {
		return nil, err
	}
	id := NewSessionID()
	path := SessionPath(home, id)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		data, merr := json.Marshal(e)
		if merr != nil {
			_ = f.Close()
			return nil, merr
		}
		if _, werr := f.Write(append(data, '\n')); werr != nil {
			_ = f.Close()
			return nil, werr
		}
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	// A forked/cloned session owns the assets its copied entries reference.
	attachSessionEntryAssets(home, id, entries...)
	return &Session{ID: id, Path: path, Entries: append([]Entry(nil), entries...)}, nil
}

// SessionInfo is one row of the session list.
type SessionInfo struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	Entries   int       `json:"entries"`
	Title     string    `json:"title,omitempty"`
	Model     string    `json:"model,omitempty"`
	Path      string    `json:"path"`
}

// ListSessions returns the local sessions, newest first.
func ListSessions(home string) ([]SessionInfo, error) {
	entries, err := os.ReadDir(SessionsDir(home))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]SessionInfo, 0, len(entries))
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".jsonl") {
			continue
		}
		id := strings.TrimSuffix(ent.Name(), ".jsonl")
		if !ValidSessionID(id) {
			continue
		}
		s, lerr := LoadSession(home, id)
		if lerr != nil {
			continue
		}
		info := SessionInfo{ID: id, Entries: len(s.Entries), Path: s.Path}
		if fi, serr := ent.Info(); serr == nil {
			info.UpdatedAt = fi.ModTime()
		}
		if n := len(s.Entries); n > 0 {
			info.CreatedAt = s.Entries[0].At
			if s.Entries[n-1].At.After(info.UpdatedAt) {
				info.UpdatedAt = s.Entries[n-1].At
			}
		}
		for _, e := range s.Entries {
			if e.Type == EntryMessage && e.Role == "user" && info.Title == "" {
				info.Title = truncateRunes(strings.TrimSpace(e.Content), 80)
			}
			if e.Model != "" {
				info.Model = e.Model
			}
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].UpdatedAt.After(out[j].UpdatedAt)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

// LastComposition returns the most recent composition record of the session
// (the agent spec/model/tools/skills/policy the session last ran with).
func (s *Session) LastComposition() (*Composition, bool) {
	if s == nil {
		return nil, false
	}
	for i := len(s.Entries) - 1; i >= 0; i-- {
		e := s.Entries[i]
		if e.Type != EntryComposition || strings.TrimSpace(e.Content) == "" {
			continue
		}
		var c Composition
		if json.Unmarshal([]byte(e.Content), &c) == nil {
			return &c, true
		}
	}
	return nil, false
}

// RecordComposition appends the composition record when its digest differs
// from the most recent recorded one (or when force is true). The record is
// audit data only — the session file stays append-only.
func (s *Session) RecordComposition(c Composition, force bool) (Entry, bool, error) {
	if !force {
		if prev, ok := s.LastComposition(); ok && prev.Digest != "" && prev.Digest == c.Digest {
			return Entry{}, false, nil
		}
	}
	data, err := json.Marshal(c)
	if err != nil {
		return Entry{}, false, err
	}
	e, err := s.Append(Entry{Type: EntryComposition, Content: string(data)})
	if err != nil {
		return Entry{}, false, err
	}
	return e, true, nil
}

// RemoveSession deletes a session file and its scratchpad note (if any).
func RemoveSession(home, id string) error {
	if !ValidSessionID(id) {
		return fmt.Errorf("session %q is not a valid handle (expected sess-…)", id)
	}
	if err := os.Remove(SessionPath(home, id)); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(SessionsDir(home), id+".notes.md"))
	// Session-owned attachments follow the session: drop this owner; records
	// with no owner left (attachment-only, no project, not library) are deleted
	// together with their blob.
	_, _, _ = assets.NewStore(home).DetachFromSession(id)
	return nil
}

// LatestSession returns the id of the most recently updated session, or "".
func LatestSession(home string) string {
	list, err := ListSessions(home)
	if err != nil || len(list) == 0 {
		return ""
	}
	return list[0].ID
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
