package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/vivat-ai/vivat/internal/editing"
)

// editingJobSnapshot is the public view of one background editing run.
type editingJobSnapshot struct {
	ID        string          `json:"id"`
	Status    string          `json:"status"` // running | succeeded | failed
	Stage     string          `json:"stage,omitempty"`
	Progress  []string        `json:"progress,omitempty"`
	Session   string          `json:"session,omitempty"`
	OK        bool            `json:"ok"`
	Error     string          `json:"error,omitempty"`
	Result    *editing.Result `json:"result,omitempty"`
	CreatedAt string          `json:"createdAt"`
	UpdatedAt string          `json:"updatedAt"`
}

type editingJobRecord struct {
	mu   sync.Mutex
	snap editingJobSnapshot
	subs map[chan editingJobSnapshot]struct{}
}

func (j *editingJobRecord) snapshotLocked() editingJobSnapshot {
	s := j.snap
	s.Progress = append([]string(nil), j.snap.Progress...)
	return s
}

func isTerminalEditingJob(status string) bool {
	return status == "succeeded" || status == "failed"
}

func newEditingJobID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("edj-%d-%s", time.Now().UnixMilli(), hex.EncodeToString(b[:]))
}

func nowEditingJobTime() string { return time.Now().UTC().Format(time.RFC3339) }

func (s *Server) newEditingJob(session string) *editingJobRecord {
	now := nowEditingJobTime()
	rec := &editingJobRecord{
		snap: editingJobSnapshot{
			ID: newEditingJobID(), Status: "running", Stage: "starting",
			Session: strings.TrimSpace(session), CreatedAt: now, UpdatedAt: now,
			Progress: []string{"starting"},
		},
		subs: map[chan editingJobSnapshot]struct{}{},
	}
	s.editingJobsMu.Lock()
	if s.editingJobs == nil {
		s.editingJobs = map[string]*editingJobRecord{}
	}
	s.editingJobs[rec.snap.ID] = rec
	s.editingJobsMu.Unlock()
	return rec
}

func (s *Server) editingJob(id string) *editingJobRecord {
	s.editingJobsMu.Lock()
	defer s.editingJobsMu.Unlock()
	return s.editingJobs[id]
}

func (j *editingJobRecord) publishLocked() {
	snap := j.snapshotLocked()
	for ch := range j.subs {
		select {
		case ch <- snap:
		default:
		}
	}
}

func (s *Server) updateEditingJobProgress(id, stage string) {
	rec := s.editingJob(id)
	if rec == nil || strings.TrimSpace(stage) == "" {
		return
	}
	now := nowEditingJobTime()
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if isTerminalEditingJob(rec.snap.Status) {
		return
	}
	stage = strings.TrimSpace(stage)
	rec.snap.Stage = stage
	if len(rec.snap.Progress) == 0 || rec.snap.Progress[len(rec.snap.Progress)-1] != stage {
		rec.snap.Progress = append(rec.snap.Progress, stage)
		if len(rec.snap.Progress) > 50 {
			rec.snap.Progress = rec.snap.Progress[len(rec.snap.Progress)-50:]
		}
	}
	rec.snap.UpdatedAt = now
	rec.publishLocked()
}

func (s *Server) finishEditingJob(id string, res *editing.Result, rerr error) {
	rec := s.editingJob(id)
	if rec == nil {
		return
	}
	now := nowEditingJobTime()
	rec.mu.Lock()
	defer rec.mu.Unlock()
	rec.snap.Result = res
	if res != nil && strings.TrimSpace(res.Session) != "" {
		rec.snap.Session = res.Session
	}
	switch {
	case rerr != nil:
		rec.snap.Status = "failed"
		rec.snap.OK = false
		rec.snap.Error = rerr.Error()
	case res != nil && res.OK:
		rec.snap.Status = "succeeded"
		rec.snap.OK = true
		rec.snap.Error = ""
	case res != nil:
		rec.snap.Status = "failed"
		rec.snap.OK = false
		rec.snap.Error = strings.TrimSpace(res.Error)
		if rec.snap.Error == "" {
			rec.snap.Error = "editing " + res.Status
		}
	default:
		rec.snap.Status = "failed"
		rec.snap.OK = false
		rec.snap.Error = "editing produced no result"
	}
	rec.snap.Stage = rec.snap.Status
	rec.snap.UpdatedAt = now
	rec.publishLocked()
}

func (s *Server) handleEditingJobs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	s.editingJobsMu.Lock()
	list := make([]editingJobSnapshot, 0, len(s.editingJobs))
	for _, rec := range s.editingJobs {
		rec.mu.Lock()
		list = append(list, rec.snapshotLocked())
		rec.mu.Unlock()
	}
	s.editingJobsMu.Unlock()
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].CreatedAt != list[j].CreatedAt {
			return list[i].CreatedAt > list[j].CreatedAt
		}
		return list[i].ID > list[j].ID
	})
	if len(list) > 50 {
		list = list[:50]
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "jobs": list})
}

func (s *Server) handleEditingJobPath(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/editing/jobs/"), "/")
	if rest == "" {
		writeError(w, http.StatusBadRequest, "job id is required")
		return
	}
	parts := strings.Split(rest, "/")
	id := strings.TrimSpace(parts[0])
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	rec := s.editingJob(id)
	if rec == nil {
		writeError(w, http.StatusNotFound, "editing job not found")
		return
	}
	if len(parts) == 2 && parts[1] == "events" {
		s.streamEditingJobEvents(w, r, rec)
		return
	}
	if len(parts) != 1 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	rec.mu.Lock()
	snap := rec.snapshotLocked()
	rec.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "job": snap})
}

func (s *Server) streamEditingJobEvents(w http.ResponseWriter, r *http.Request, rec *editingJobRecord) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	ch := make(chan editingJobSnapshot, 32)
	rec.mu.Lock()
	rec.subs[ch] = struct{}{}
	snap := rec.snapshotLocked()
	rec.mu.Unlock()
	defer func() {
		rec.mu.Lock()
		delete(rec.subs, ch)
		rec.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	writeEvent := func(s editingJobSnapshot) bool {
		raw, err := json.Marshal(s)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", raw); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !writeEvent(snap) || isTerminalEditingJob(snap.Status) {
		return
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case next := <-ch:
			if !writeEvent(next) || isTerminalEditingJob(next.Status) {
				return
			}
		case <-ticker.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
