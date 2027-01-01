package editing

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/timeline"
)

const sessionFile = "session.jsonl"

// SessionEvent is one JSONL line in $VIVAT_HOME/sessions/<id>/session.jsonl.
type SessionEvent struct {
	Type           string                           `json:"type"` // meta | turn | step | assistant
	Version        int                              `json:"version,omitempty"`
	ID             string                           `json:"id,omitempty"`
	Engine         string                           `json:"engine,omitempty"`
	At             string                           `json:"at,omitempty"`
	TurnID         string                           `json:"turnId,omitempty"`
	Role           string                           `json:"role,omitempty"`
	Content        string                           `json:"content,omitempty"`
	Index          int                              `json:"index,omitempty"`
	Kind           string                           `json:"kind,omitempty"`
	Tool           string                           `json:"tool,omitempty"`
	OK             bool                             `json:"ok,omitempty"`
	Summary        string                           `json:"summary,omitempty"`
	Error          string                           `json:"error,omitempty"`
	Revision       int                              `json:"revision,omitempty"`
	Args           map[string]any                   `json:"args,omitempty"`
	Result         string                           `json:"result,omitempty"`
	Status         string                           `json:"status,omitempty"`
	Provider       string                           `json:"provider,omitempty"`
	Model          string                           `json:"model,omitempty"`
	Project        string                           `json:"project,omitempty"`
	ProjectRoot    string                           `json:"projectRoot,omitempty"`
	Timeline       string                           `json:"timeline,omitempty"`
	TimelineID     string                           `json:"timelineId,omitempty"`
	Path           string                           `json:"path,omitempty"`
	Created        bool                             `json:"created,omitempty"`
	Applied        int                              `json:"applied,omitempty"`
	Media          []mediaInput                     `json:"media,omitempty"`
	Checks         *timeline.CheckReport            `json:"checks,omitempty"`
	TimelineChecks map[string]*timeline.CheckReport `json:"timelineChecks,omitempty"`
	Exports        []assets.Asset                   `json:"exports,omitempty"`
	Usage          []map[string]any                 `json:"usage,omitempty"`
}

// SessionStep is one persisted loop step inside a turn.
type SessionStep struct {
	Index    int            `json:"index"`
	At       string         `json:"at,omitempty"`
	Kind     string         `json:"kind"`
	Tool     string         `json:"tool,omitempty"`
	OK       bool           `json:"ok"`
	Summary  string         `json:"summary,omitempty"`
	Error    string         `json:"error,omitempty"`
	Revision int            `json:"revision,omitempty"`
	Args     map[string]any `json:"args,omitempty"`
	Result   string         `json:"result,omitempty"`
}

// SessionTurn is one user prompt + its loop steps + assistant answer.
type SessionTurn struct {
	ID             string                           `json:"id"`
	At             string                           `json:"at,omitempty"`
	Prompt         string                           `json:"prompt"`
	Answer         string                           `json:"answer,omitempty"`
	Status         string                           `json:"status,omitempty"`
	OK             bool                             `json:"ok"`
	Error          string                           `json:"error,omitempty"`
	Provider       string                           `json:"provider,omitempty"`
	Model          string                           `json:"model,omitempty"`
	Project        string                           `json:"project,omitempty"`
	ProjectRoot    string                           `json:"projectRoot,omitempty"`
	Timeline       string                           `json:"timeline,omitempty"`
	TimelineID     string                           `json:"timelineId,omitempty"`
	Path           string                           `json:"path,omitempty"`
	Revision       int                              `json:"revision,omitempty"`
	Created        bool                             `json:"created,omitempty"`
	Applied        int                              `json:"applied,omitempty"`
	Media          []mediaInput                     `json:"media,omitempty"`
	Checks         *timeline.CheckReport            `json:"checks,omitempty"`
	TimelineChecks map[string]*timeline.CheckReport `json:"timelineChecks,omitempty"`
	Exports        []assets.Asset                   `json:"exports,omitempty"`
	Usage          []map[string]any                 `json:"usage,omitempty"`
	Steps          []SessionStep                    `json:"steps,omitempty"`
}

// SessionData is a loaded editing session.
type SessionData struct {
	ID          string         `json:"id"`
	Engine      string         `json:"engine,omitempty"`
	CreatedAt   string         `json:"createdAt,omitempty"`
	UpdatedAt   string         `json:"updatedAt,omitempty"`
	Title       string         `json:"title,omitempty"`
	Provider    string         `json:"provider,omitempty"`
	Model       string         `json:"model,omitempty"`
	Project     string         `json:"project,omitempty"`
	ProjectRoot string         `json:"projectRoot,omitempty"`
	Timeline    string         `json:"timeline,omitempty"`
	TimelineID  string         `json:"timelineId,omitempty"`
	Path        string         `json:"path,omitempty"`
	Media       []mediaInput   `json:"media,omitempty"`
	Status      string         `json:"status,omitempty"`
	OK          bool           `json:"ok"`
	Turns       []SessionTurn  `json:"turns"`
	Events      []SessionEvent `json:"-"`
}

// SessionSummary is one entry in the WebUI session list.
type SessionSummary struct {
	ID         string `json:"id"`
	Title      string `json:"title,omitempty"`
	Project    string `json:"project,omitempty"`
	Timeline   string `json:"timeline,omitempty"`
	TimelineID string `json:"timelineId,omitempty"`
	Path       string `json:"path,omitempty"`
	Status     string `json:"status,omitempty"`
	OK         bool   `json:"ok"`
	Turns      int    `json:"turns"`
	CreatedAt  string `json:"createdAt,omitempty"`
	UpdatedAt  string `json:"updatedAt,omitempty"`
	Provider   string `json:"provider,omitempty"`
	Model      string `json:"model,omitempty"`
}

// sessionFileInProject is <projectRoot>/sessions/<id>/session.jsonl. Editing
// sessions belong to a project (the project is the ownership + sync unit).
func sessionFileInProject(projectRoot, id string) string {
	return filepath.Join(projectRoot, "sessions", id, sessionFile)
}

// findSessionDir locates a session directory across the named project store.
// Project-scoped sessions live inside their project folder so they travel with
// the project bundle.
func findSessionDir(id string) (dir, projectRoot string, err error) {
	if !validSessionID(id) {
		return "", "", fmt.Errorf("session %q is not a valid handle", id)
	}
	entries, rerr := os.ReadDir(project.StoreDir())
	if rerr != nil {
		if os.IsNotExist(rerr) {
			return "", "", fmt.Errorf("session %q was not found in any project", id)
		}
		return "", "", rerr
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		root := filepath.Join(project.StoreDir(), e.Name())
		path := sessionFileInProject(root, id)
		if st, serr := os.Stat(path); serr == nil && !st.IsDir() {
			return filepath.Join(root, "sessions", id), root, nil
		}
	}
	return "", "", fmt.Errorf("session %q was not found in any project", id)
}

// SessionPath returns the session.jsonl path of an existing session (empty
// when not found). Sessions live at <project>/sessions/<id>/session.jsonl.
func SessionPath(id string) string {
	if dir, _, err := findSessionDir(id); err == nil {
		return filepath.Join(dir, sessionFile)
	}
	return ""
}

func validSessionID(id string) bool {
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

func newSessionID() string {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%s-%x", ThreadPrefix, time.Now().UnixNano()&0xffffffff)
	}
	return ThreadPrefix + "-" + hex.EncodeToString(buf)
}

func newTurnID() string {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("turn-%x", time.Now().UnixNano()&0xffffffff)
	}
	return "turn-" + hex.EncodeToString(buf)
}

func nowISO() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

type sessionWriter struct {
	id string
	f  *os.File
}

func openSessionWriter(id, projectRoot string) (*sessionWriter, error) {
	if !validSessionID(id) {
		return nil, fmt.Errorf("session %q is not a valid handle", id)
	}
	if dir, _, ferr := findSessionDir(id); ferr == nil {
		f, err := os.OpenFile(filepath.Join(dir, sessionFile), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, err
		}
		return &sessionWriter{id: id, f: f}, nil
	}
	projectRoot = strings.TrimSpace(projectRoot)
	if projectRoot == "" {
		return nil, fmt.Errorf("editing session %q has no owning project (editing requires a project-owned timeline)", id)
	}
	dir := filepath.Join(projectRoot, "sessions", id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, sessionFile), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &sessionWriter{id: id, f: f}, nil
}

func (w *sessionWriter) append(ev SessionEvent) error {
	if ev.At == "" {
		ev.At = nowISO()
	}
	data, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	if _, err := w.f.Write(append(data, '\n')); err != nil {
		return err
	}
	return nil
}

func (w *sessionWriter) close() {
	if w != nil && w.f != nil {
		_ = w.f.Close()
	}
}

// LoadSession reads and reconstructs one session from session.jsonl.
func LoadSession(id string) (*SessionData, error) {
	id = strings.TrimSpace(id)
	if !validSessionID(id) {
		return nil, fmt.Errorf("session %q is not a valid handle", id)
	}
	dir, projectRoot, ferr := findSessionDir(id)
	if ferr != nil {
		return nil, fmt.Errorf("session %q is no longer available (it was never saved, or was removed); start a new call without session", id)
	}
	data, err := os.ReadFile(filepath.Join(dir, sessionFile))
	if err != nil {
		return nil, fmt.Errorf("session %q is no longer available (it was never saved, or was removed); start a new call without session", id)
	}
	sess := &SessionData{ID: id, ProjectRoot: projectRoot}
	byTurn := map[string]*SessionTurn{}
	order := make([]string, 0)
	ensureTurn := func(turnID string) *SessionTurn {
		if turnID == "" {
			turnID = "turn-unknown"
		}
		if t, ok := byTurn[turnID]; ok {
			return t
		}
		t := &SessionTurn{ID: turnID}
		byTurn[turnID] = t
		order = append(order, turnID)
		return t
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var ev SessionEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			return nil, fmt.Errorf("session %q contains an unreadable line: %w", id, err)
		}
		if ev.At != "" {
			if sess.CreatedAt == "" {
				sess.CreatedAt = ev.At
			}
			sess.UpdatedAt = ev.At
		}
		sess.Events = append(sess.Events, ev)
		switch ev.Type {
		case "meta":
			if ev.ID != "" && ev.ID != id {
				return nil, fmt.Errorf("session %q meta id does not match", id)
			}
			sess.Engine = ev.Engine
		case "turn":
			t := ensureTurn(ev.TurnID)
			t.At = ev.At
			t.Prompt = ev.Content
			if ev.Project != "" {
				t.Project = ev.Project
			}
			if ev.ProjectRoot != "" {
				t.ProjectRoot = ev.ProjectRoot
			}
			if ev.Timeline != "" {
				t.Timeline = ev.Timeline
			}
			if ev.TimelineID != "" {
				t.TimelineID = ev.TimelineID
			}
			if ev.Path != "" {
				t.Path = ev.Path
			}
			if len(ev.Media) > 0 {
				t.Media = ev.Media
			}
			if ev.Provider != "" {
				t.Provider = ev.Provider
			}
			if ev.Model != "" {
				t.Model = ev.Model
			}
			applyState(sess, t)
		case "step":
			t := ensureTurn(ev.TurnID)
			t.Steps = append(t.Steps, SessionStep{
				Index: ev.Index, At: ev.At, Kind: ev.Kind, Tool: ev.Tool, OK: ev.OK,
				Summary: ev.Summary, Error: ev.Error, Revision: ev.Revision, Args: ev.Args, Result: ev.Result,
			})
			if ev.Path != "" {
				t.Path = ev.Path
			}
			applyState(sess, t)
		case "assistant":
			t := ensureTurn(ev.TurnID)
			t.Answer = ev.Content
			t.Status = ev.Status
			t.OK = ev.OK
			t.Error = ev.Error
			t.Provider = ev.Provider
			t.Model = ev.Model
			t.Project = ev.Project
			t.ProjectRoot = ev.ProjectRoot
			t.Timeline = ev.Timeline
			t.TimelineID = ev.TimelineID
			t.Path = ev.Path
			t.Revision = ev.Revision
			t.Created = ev.Created
			t.Applied = ev.Applied
			t.Checks = ev.Checks
			t.TimelineChecks = ev.TimelineChecks
			t.Exports = ev.Exports
			t.Usage = ev.Usage
			if len(ev.Media) > 0 {
				t.Media = ev.Media
			}
			applyState(sess, t)
		}
	}
	for _, turnID := range order {
		sess.Turns = append(sess.Turns, *byTurn[turnID])
	}
	if len(sess.Turns) > 0 {
		sess.Title = titleFromPrompt(sess.Turns[0].Prompt)
	}
	return sess, nil
}

func applyState(sess *SessionData, t *SessionTurn) {
	if t == nil {
		return
	}
	if t.Project != "" {
		sess.Project = t.Project
	}
	if t.ProjectRoot != "" {
		sess.ProjectRoot = t.ProjectRoot
	}
	if t.Timeline != "" {
		sess.Timeline = t.Timeline
	}
	if t.TimelineID != "" {
		sess.TimelineID = t.TimelineID
	}
	if t.Path != "" {
		sess.Path = t.Path
	}
	if len(t.Media) > 0 {
		sess.Media = t.Media
	}
	if t.Provider != "" {
		sess.Provider = t.Provider
	}
	if t.Model != "" {
		sess.Model = t.Model
	}
	if t.Status != "" {
		sess.Status = t.Status
		sess.OK = t.OK
	}
}

func titleFromPrompt(prompt string) string {
	s := strings.Join(strings.Fields(strings.TrimSpace(prompt)), " ")
	rs := []rune(s)
	if len(rs) > 48 {
		return string(rs[:48]) + "…"
	}
	return s
}

// ListSessions lists editing sessions across all projects (newest first).
func ListSessions() ([]SessionSummary, error) {
	projectsDir := project.StoreDir()
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []SessionSummary{}, nil
		}
		return nil, err
	}
	out := make([]SessionSummary, 0, len(entries))
	for _, pe := range entries {
		if !pe.IsDir() {
			continue
		}
		sessRoot := filepath.Join(projectsDir, pe.Name(), "sessions")
		ids, rerr := os.ReadDir(sessRoot)
		if rerr != nil {
			continue
		}
		for _, se := range ids {
			if !se.IsDir() || !validSessionID(se.Name()) {
				continue
			}
			sess, lerr := LoadSession(se.Name())
			if lerr != nil || (sess.Engine != "" && sess.Engine != EngineName) {
				continue
			}
			item := SessionSummary{
				ID: sess.ID, Title: sess.Title, Project: sess.Project, Timeline: sess.Timeline, TimelineID: sess.TimelineID, Path: sess.Path,
				Status: sess.Status, OK: sess.OK, Turns: len(sess.Turns),
				CreatedAt: sess.CreatedAt, UpdatedAt: sess.UpdatedAt, Provider: sess.Provider, Model: sess.Model,
			}
			out = append(out, item)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

// DeleteSession removes a session directory and its session.jsonl.
func DeleteSession(id string) error {
	id = strings.TrimSpace(id)
	if !validSessionID(id) {
		return fmt.Errorf("session %q is not a valid handle", id)
	}
	dir, _, err := findSessionDir(id)
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}
