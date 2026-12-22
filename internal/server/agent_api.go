package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/vivat-ai/vivat/internal/agent"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/surface"
)

// handleAgentSessions answers GET /api/agent/sessions with the local agent
// session list (newest first).
func (s *Server) handleAgentSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	list, err := agent.ListSessions(config.Home())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []agent.SessionInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(list), "sessions": list})
}

// handleAgentSessionPath answers GET /api/agent/sessions/<id>.
func (s *Server) handleAgentSessionPath(w http.ResponseWriter, r *http.Request) {
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/agent/sessions/"), "/")
	if id == "" {
		writeError(w, http.StatusBadRequest, "session id is required")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	sess, err := agent.LoadSession(config.Home(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": sess.ID, "path": sess.Path, "entries": sess.Entries, "activePath": sess.ActivePath(),
	})
}

// handleAgentRun answers POST /api/agent/run: run one prompt turn through the
// built-in agent and return the final result plus the collected events.
// Approvals follow the request's `yes` flag (the WebUI shows a checkbox);
// paid/write tool calls are denied when it is false.
func (s *Server) handleAgentRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var body struct {
		Session  string  `json:"session"`
		Prompt   string  `json:"prompt"`
		Yes      bool    `json:"yes"`
		MaxSteps int     `json:"max_steps"`
		MaxCost  float64 `json:"max_cost"`
		Provider string  `json:"provider"`
		Model    string  `json:"model"`
	}
	if raw, rerr := io.ReadAll(io.LimitReader(r.Body, 1<<20)); rerr != nil {
		writeError(w, http.StatusBadRequest, "read body: "+rerr.Error())
		return
	} else if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
			return
		}
	}
	if strings.TrimSpace(body.Prompt) == "" {
		writeError(w, http.StatusBadRequest, "prompt is required")
		return
	}
	home := config.Home()
	var sess *agent.Session
	var err error
	if strings.TrimSpace(body.Session) != "" {
		sess, err = agent.LoadSession(home, strings.TrimSpace(body.Session))
	} else {
		sess, err = agent.CreateSession(home)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg, err := surface.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var events []agent.Event
	opts := agent.Options{
		Home: home, Session: sess,
		ProviderID: body.Provider, Model: body.Model,
		MaxSteps: body.MaxSteps, MaxCost: body.MaxCost,
		Approver: agent.AutoApprover{Allow: body.Yes},
		Emit:     func(ev agent.Event) { events = append(events, ev) },
	}
	run := func() (*agent.Result, error) {
		return agent.Run(r.Context(), cfg, opts, body.Prompt)
	}
	var res *agent.Result
	if s.surface != "" && surface.Active() != s.surface {
		toolSurfaceMu.Lock()
		prev := surface.Active()
		if berr := surface.Bind(s.surface); berr != nil {
			toolSurfaceMu.Unlock()
			writeError(w, http.StatusBadRequest, berr.Error())
			return
		}
		res, err = run()
		if prev != "" {
			_ = surface.Bind(prev)
		} else {
			surface.Reset()
		}
		toolSurfaceMu.Unlock()
	} else {
		res, err = run()
	}
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": err.Error(), "session": sess.ID, "events": events})
		return
	}
	if events == nil {
		events = []agent.Event{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "session": res.SessionID, "status": res.Status, "text": res.Text,
		"steps": res.Steps, "toolCalls": res.ToolCalls,
		"provider": res.Provider, "model": res.Model,
		"reportStatus": res.ReportStatus, "usage": res.Usage, "events": events,
	})
}
