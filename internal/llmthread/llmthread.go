// Package llmthread stores Craft-style immutable continuation nodes shared by
// secondary-model conversations (understand_tool, ask/call_llm). Each answer
// is a node under $VIVAT_HOME/threads/<handle>/thread.json with an optional
// parentId; continuing from a handle creates a new node pointing at the old
// one, so old nodes are never modified and branching is natural. Everything is
// plain JSON on disk; no expiry, no eviction.
package llmthread

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
)

// Attachment is one input attached to a turn (image asset ref or text file).
type Attachment struct {
	Kind string `json:"kind"`          // image | text
	Ref  string `json:"ref,omitempty"` // image: asset:<id> or path
	Name string `json:"name,omitempty"`
	Text string `json:"text,omitempty"` // text attachment content (bounded)
}

// Turn is one exchange in a thread.
type Turn struct {
	Question    string       `json:"question"`
	Answer      string       `json:"answer"`
	Attachments []Attachment `json:"attachments,omitempty"`
}

// Manifest is one immutable answer node.
type Manifest struct {
	Version      int             `json:"version"`
	ID           string          `json:"id"`
	Prefix       string          `json:"prefix,omitempty"`
	Engine       string          `json:"engine,omitempty"`
	ParentID     string          `json:"parentId,omitempty"`
	CreatedAt    int64           `json:"createdAt"`
	Provider     string          `json:"provider,omitempty"`
	Model        string          `json:"model,omitempty"`
	SystemPrompt string          `json:"systemPrompt,omitempty"`
	History      []Turn          `json:"history"`
	Data         json.RawMessage `json:"data,omitempty"`
}

// Root is $VIVAT_HOME/threads.
func Root() string { return filepath.Join(config.Home(), "threads") }

// PreparedDir is the shared prepared-evidence cache directory under Root.
func PreparedDir() string { return filepath.Join(Root(), "prepared") }

// WriteJSONAtomic writes v to path via a temp file + rename.
func WriteJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// NewID returns a short opaque handle with the given engine prefix.
func NewID(prefix string) string {
	if prefix == "" {
		prefix = "llm"
	}
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%s-%x", prefix, time.Now().UnixNano()&0xffffffff)
	}
	return prefix + "-" + hex.EncodeToString(buf)
}

// ValidID reports whether id is a safe handle (no path separators).
func ValidID(id string) bool {
	if len(id) < 3 || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

// Dir returns the node directory for a handle.
func Dir(id string) string { return filepath.Join(Root(), id) }

// Path returns the node manifest path.
func Path(id string) string { return filepath.Join(Dir(id), "thread.json") }

// Load reads a thread node. A missing or damaged node gives an actionable error.
func Load(id string) (*Manifest, error) {
	if !ValidID(id) {
		return nil, fmt.Errorf("thread %q is not a valid handle", id)
	}
	data, err := os.ReadFile(Path(id))
	if err != nil {
		return nil, fmt.Errorf("thread %q is no longer available (it was never saved, or was removed); start a new call without thread or with media", id)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil || m.Version != 1 || m.ID != id {
		return nil, fmt.Errorf("thread %q can no longer be read (its saved conversation is missing or damaged); start a new call without thread or with media", id)
	}
	return &m, nil
}

// Save writes a thread node.
func Save(m *Manifest) error {
	if m == nil || !ValidID(m.ID) {
		return fmt.Errorf("invalid thread manifest")
	}
	m.Version = 1
	if m.CreatedAt == 0 {
		m.CreatedAt = time.Now().Unix()
	}
	return WriteJSONAtomic(Path(m.ID), m)
}

// Footer is the line a tool appends so the agent can continue the thread.
func Footer(id string) string { return "— thread " + id }
