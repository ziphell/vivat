package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/editing"
)

type editingSessionRequest struct {
	Prompt         string   `json:"prompt"`
	Path           string   `json:"path"`
	Project        string   `json:"project"`
	Timeline       string   `json:"timeline"`
	Media          []string `json:"media"`
	Session        string   `json:"session"`
	Thread         string   `json:"thread"`
	Provider       string   `json:"provider"`
	Model          string   `json:"model"`
	MaxSteps       int      `json:"max_steps"`
	TimeoutSeconds float64  `json:"timeout_seconds"`
	Width          int      `json:"width"`
	Height         int      `json:"height"`
	FPS            float64  `json:"fps"`
	Background     bool     `json:"background"`
}

func editingResultResponse(res *editing.Result, err error) map[string]any {
	payload := map[string]any{"ok": false}
	if res != nil {
		payload["ok"] = res.OK
		payload["session"] = res.Session
		payload["result"] = res
		if res.Error != "" {
			payload["error"] = res.Error
		}
	}
	if err != nil {
		payload["ok"] = false
		payload["error"] = err.Error()
	}
	return payload
}

func (s *Server) runEditingSession(w http.ResponseWriter, r *http.Request, sessionID string) {
	ctx := r.Context()
	var body editingSessionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	if strings.TrimSpace(body.Prompt) == "" {
		writeError(w, http.StatusBadRequest, "prompt is required")
		return
	}
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	timeout := time.Duration(0)
	if body.TimeoutSeconds > 0 {
		timeout = time.Duration(body.TimeoutSeconds * float64(time.Second))
	}
	if sessionID == "" {
		sessionID = strings.TrimSpace(body.Session)
		if sessionID == "" {
			sessionID = strings.TrimSpace(body.Thread)
		}
	}
	opts := editing.Options{
		Prompt: body.Prompt, Path: body.Path, Project: body.Project, Timeline: body.Timeline,
		Media: body.Media, Session: sessionID,
		Width: body.Width, Height: body.Height, FPS: body.FPS,
		Provider: body.Provider, Model: body.Model,
		MaxSteps: body.MaxSteps, Timeout: timeout,
	}
	if body.Background {
		rec := s.newEditingJob(sessionID)
		jobID := rec.snap.ID
		opts.Progress = func(stage string) { s.updateEditingJobProgress(jobID, stage) }
		go func() {
			res, rerr := editing.Run(context.Background(), cfg, opts)
			s.finishEditingJob(jobID, res, rerr)
		}()
		writeJSON(w, http.StatusAccepted, map[string]any{
			"ok": true, "background": true, "job": jobID, "session": sessionID,
		})
		return
	}
	res, rerr := editing.Run(ctx, cfg, opts)
	if rerr != nil && (res == nil || res.Session == "") {
		writeError(w, http.StatusBadRequest, rerr.Error())
		return
	}
	writeJSON(w, http.StatusOK, editingResultResponse(res, rerr))
}

// handleEditingSessions is GET/POST /api/editing/sessions.
func (s *Server) handleEditingSessions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		sessions, err := editing.ListSessions()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sessions": sessions})
	case http.MethodPost:
		s.runEditingSession(w, r, "")
	default:
		writeError(w, http.StatusMethodNotAllowed, "GET or POST required")
	}
}

// handleEditingSessionPath is /api/editing/sessions/<id>[/turns].
func (s *Server) handleEditingSessionPath(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/editing/sessions/"), "/")
	if rest == "" {
		writeError(w, http.StatusBadRequest, "session id is required")
		return
	}
	parts := strings.Split(rest, "/")
	id := strings.TrimSpace(parts[0])
	if len(parts) == 2 && parts[1] == "turns" {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		s.runEditingSession(w, r, id)
		return
	}
	if len(parts) != 1 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		sess, err := editing.LoadSession(id)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "session": sess})
	case http.MethodDelete:
		if err := editing.DeleteSession(id); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": id})
	default:
		writeError(w, http.StatusMethodNotAllowed, "GET or DELETE required")
	}
}
