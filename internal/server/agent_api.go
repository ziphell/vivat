package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/vivat-ai/vivat/internal/agent"
	"github.com/vivat-ai/vivat/internal/agentspec"
	"github.com/vivat-ai/vivat/internal/config"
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

// handleAgentSessionPath routes the session lifecycle:
//
//	GET    /api/agent/sessions/<id>         detail (entries + active path)
//	DELETE /api/agent/sessions/<id>         delete the session file (+ notes)
//	POST   /api/agent/sessions/<id>/clone   duplicate the active path into a new session
//	POST   /api/agent/sessions/<id>/fork    new session from the active path up to {entry}
func (s *Server) handleAgentSessionPath(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/agent/sessions/"), "/")
	if rest == "" {
		writeError(w, http.StatusBadRequest, "session id is required")
		return
	}
	id := rest
	action := ""
	if before, after, found := strings.Cut(rest, "/"); found {
		id = before
		action = after
	}
	if !agent.ValidSessionID(id) {
		writeError(w, http.StatusBadRequest, "invalid session id (expected sess-…)")
		return
	}
	home := config.Home()
	notFoundOr := func(err error, fallback int) int {
		if errors.Is(err, os.ErrNotExist) {
			return http.StatusNotFound
		}
		return fallback
	}
	switch {
	case action == "" && (r.Method == http.MethodGet || r.Method == http.MethodHead):
		sess, err := agent.LoadSession(home, id)
		if err != nil {
			writeError(w, notFoundOr(err, http.StatusNotFound), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id": sess.ID, "path": sess.Path, "entries": sess.Entries, "activePath": sess.ActivePath(),
		})
	case action == "" && r.Method == http.MethodDelete:
		if err := agent.RemoveSession(home, id); err != nil {
			writeError(w, notFoundOr(err, http.StatusBadRequest), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "removed": id})
	case action == "clone" && r.Method == http.MethodPost:
		cloned, err := agent.CloneSession(home, id)
		if err != nil {
			writeError(w, notFoundOr(err, http.StatusBadRequest), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "id": cloned.ID, "from": id, "entries": len(cloned.Entries), "path": cloned.Path,
		})
	case action == "fork" && r.Method == http.MethodPost:
		var body struct {
			Entry string `json:"entry"`
		}
		if raw, rerr := io.ReadAll(io.LimitReader(r.Body, 1<<20)); rerr == nil && len(strings.TrimSpace(string(raw))) > 0 {
			if err := json.Unmarshal(raw, &body); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
				return
			}
		}
		forked, err := agent.ForkSession(home, id, strings.TrimSpace(body.Entry))
		if err != nil {
			writeError(w, notFoundOr(err, http.StatusBadRequest), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "id": forked.ID, "from": id, "entries": len(forked.Entries), "path": forked.Path,
		})
	default:
		writeError(w, http.StatusMethodNotAllowed, "unsupported session operation (GET | DELETE | POST clone | POST fork)")
	}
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
		Session         string                `json:"session"`
		Prompt          string                `json:"prompt"`
		Yes             bool                  `json:"yes"`
		Background      bool                  `json:"background"`
		MaxSteps        int                   `json:"max_steps"`
		MaxCost         float64               `json:"max_cost"`
		MaxCostCurrency string                `json:"max_cost_currency"`
		Provider        string                `json:"provider"`
		Model           string                `json:"model"`
		Agent           string                `json:"agent"`
		TimelineContext *agentTimelineContext `json:"timeline_context"`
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
	prompt := body.Prompt
	if prefix := formatTimelineContext(body.TimelineContext); prefix != "" {
		prompt = prefix + "\n\n" + prompt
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
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Resolve the agent composition (control plane). The bound server surface
	// is the scope ceiling; the Definition carries the per-run scope wrapper so
	// tool handlers never depend on the process-global surface binding.
	resOpts := agentspec.ResolveOptions{
		Home: home, Surface: s.surface, Platform: "webui", Session: sess,
		Provider: body.Provider, Model: body.Model, MaxSteps: body.MaxSteps,
	}
	if body.MaxCost > 0 {
		v := body.MaxCost
		resOpts.MaxCost = &v
	}
	if code := strings.ToUpper(strings.TrimSpace(body.MaxCostCurrency)); code != "" {
		resOpts.MaxCostCurrency = code
	}
	ref := strings.TrimSpace(body.Agent)
	if ref == "" {
		if comp, ok := sess.LastComposition(); ok {
			ref = comp.Spec
			if resOpts.Surface == "" && comp.Surface != "" {
				resOpts.Surface = comp.Surface
			}
			if body.Provider == "" && body.Model == "" {
				resOpts.Provider = comp.Provider
				resOpts.Model = comp.Model
			}
		}
	}
	if ref == "" {
		ref = "default"
	}
	def, derr := agentspec.ResolveSpec(cfg, home, ref, resOpts)
	if derr != nil {
		writeError(w, http.StatusBadRequest, derr.Error())
		return
	}
	if _, _, rerr := sess.RecordComposition(def.Summary, false); rerr != nil {
		writeError(w, http.StatusInternalServerError, rerr.Error())
		return
	}
	opts := agent.Options{Session: sess, Definition: def}
	if body.Background {
		// Background run: returns immediately; approvals (unless yes=true) pause
		// the run until POST /api/agent/runs/<id>/approvals/<id>/decision.
		runHandle := s.startAgentRun(sess, opts, body.Yes, prompt)
		writeJSON(w, http.StatusAccepted, map[string]any{
			"ok": true, "run": runHandle.id, "session": sess.ID, "status": "running", "agent": def.SpecID,
		})
		return
	}
	var events []agent.Event
	opts.Approver = agent.AutoApprover{Allow: body.Yes}
	opts.Emit = func(ev agent.Event) { events = append(events, ev) }
	res, err := agent.Run(r.Context(), opts, prompt)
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
		"agent": def.SpecID, "composition": def.Summary,
		"reportStatus": res.ReportStatus, "usage": res.Usage, "events": events,
	})
}
