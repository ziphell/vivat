package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vivat-ai/vivat/internal/agent"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/surface"
)

// agentRunRetention bounds how long finished background runs stay in memory.
const agentRunRetention = time.Hour

// pendingApproval is a tool call paused waiting for the user's decision.
type pendingApproval struct {
	ID          string         `json:"id"`
	CallID      string         `json:"callId,omitempty"`
	Tool        string         `json:"tool"`
	Action      string         `json:"action,omitempty"`
	Kind        string         `json:"kind,omitempty"` // spend | write
	Args        map[string]any `json:"args,omitempty"`
	Summary     string         `json:"summary,omitempty"`
	RequestedAt time.Time      `json:"requestedAt"`
}

type approvalDecision struct {
	decision string // approve | always | reject
	reason   string
}

// agentRun is one background agent turn (POST /api/agent/run with background).
// Events accumulate in memory while it runs; approvals pause the tool call
// until POST .../approvals/<id>/decision resolves it.
type agentRun struct {
	mu           sync.Mutex
	id           string
	sessionID    string
	createdAt    time.Time
	updatedAt    time.Time
	finishedAt   time.Time
	status       string // running | waiting_approval | done | error | canceled
	events       []agent.Event
	pending      *pendingApproval
	decisionCh   chan approvalDecision
	autoApprove  bool
	canceled     bool
	result       *agent.Result
	errMsg       string
	nextApproval int
	cancel       context.CancelFunc
}

func newAgentRunID() string {
	buf := make([]byte, 3)
	_, _ = rand.Read(buf)
	return fmt.Sprintf("run_%011x%s", time.Now().UnixMilli(), hex.EncodeToString(buf))
}

func cloneArgs(args map[string]any) map[string]any {
	if len(args) == 0 {
		return nil
	}
	out := make(map[string]any, len(args))
	for k, v := range args {
		out[k] = v
	}
	return out
}

func (r *agentRun) addEvent(ev agent.Event) {
	r.mu.Lock()
	r.events = append(r.events, ev)
	r.updatedAt = time.Now().UTC()
	r.mu.Unlock()
}

func (r *agentRun) snapshot(after int) map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	total := len(r.events)
	if after < 0 {
		after = 0
	}
	if after > total {
		after = total
	}
	events := append([]agent.Event(nil), r.events[after:]...)
	if events == nil {
		events = []agent.Event{}
	}
	out := map[string]any{
		"id": r.id, "session": r.sessionID, "status": r.status,
		"createdAt": r.createdAt, "updatedAt": r.updatedAt,
		"after": after, "eventCount": total, "events": events,
	}
	if !r.finishedAt.IsZero() {
		out["finishedAt"] = r.finishedAt
	}
	if r.pending != nil {
		out["pendingApproval"] = r.pending
	}
	if r.result != nil {
		res := map[string]any{
			"status": r.result.Status, "text": r.result.Text,
			"steps": r.result.Steps, "toolCalls": r.result.ToolCalls,
			"provider": r.result.Provider, "model": r.result.Model,
		}
		if r.result.Usage != nil {
			res["usage"] = r.result.Usage
		}
		if r.result.ReportStatus != "" {
			res["reportStatus"] = r.result.ReportStatus
		}
		out["result"] = res
	}
	if r.errMsg != "" {
		out["error"] = r.errMsg
	}
	return out
}

func (r *agentRun) finish(res *agent.Result, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pending = nil
	r.decisionCh = nil
	r.finishedAt = time.Now().UTC()
	r.updatedAt = r.finishedAt
	if r.canceled {
		r.status = "canceled"
		r.result = res
		return
	}
	if err != nil {
		r.status = "error"
		r.errMsg = err.Error()
		return
	}
	r.result = res
	r.status = "done"
}

// runApprover implements agent.Approver for a WebUI background run: with
// autoApprove everything proceeds; otherwise the run pauses as
// waiting_approval until the user posts an approve / always / reject decision.
type runApprover struct{ run *agentRun }

func (a runApprover) Approve(ctx context.Context, req agent.ApprovalRequest) bool {
	run := a.run
	run.mu.Lock()
	if run.autoApprove {
		run.mu.Unlock()
		run.addEvent(agent.Event{Type: "approval_resolved", CallID: req.CallID, Name: req.Tool, Message: "approved (auto)"})
		return true
	}
	run.nextApproval++
	p := &pendingApproval{
		ID: fmt.Sprintf("ap_%d", run.nextApproval), CallID: req.CallID,
		Tool: req.Tool, Action: req.Action, Kind: string(req.Kind),
		Args: cloneArgs(req.Args), Summary: req.Summary, RequestedAt: time.Now().UTC(),
	}
	ch := make(chan approvalDecision, 1)
	run.pending = p
	run.decisionCh = ch
	run.status = "waiting_approval"
	run.updatedAt = time.Now().UTC()
	run.mu.Unlock()

	var dec approvalDecision
	select {
	case <-ctx.Done():
		run.mu.Lock()
		if run.pending != nil && run.pending.ID == p.ID {
			run.pending = nil
			run.decisionCh = nil
			if run.status == "waiting_approval" {
				run.status = "running"
			}
		}
		run.mu.Unlock()
		return false
	case dec = <-ch:
	}
	if dec.decision == "always" {
		run.mu.Lock()
		run.autoApprove = true
		run.mu.Unlock()
	}
	label := "rejected"
	switch dec.decision {
	case "approve":
		label = "approved"
	case "always":
		label = "approved (always for this run)"
	}
	if reason := strings.TrimSpace(dec.reason); reason != "" {
		label += ": " + reason
	}
	run.addEvent(agent.Event{Type: "approval_resolved", CallID: req.CallID, Name: req.Tool, Message: label})
	return dec.decision == "approve" || dec.decision == "always"
}

// startAgentRun launches one prompt turn in the background and returns its
// run handle immediately.
func (s *Server) startAgentRun(cfg *config.Config, sess *agent.Session, opts agent.Options, autoApprove bool, prompt string) *agentRun {
	now := time.Now().UTC()
	ctx, cancel := context.WithCancel(context.Background())
	run := &agentRun{
		id: newAgentRunID(), sessionID: sess.ID, createdAt: now, updatedAt: now,
		status: "running", autoApprove: autoApprove, cancel: cancel,
	}
	opts.Home = config.Home()
	opts.Session = sess
	opts.Approver = runApprover{run: run}
	opts.Emit = func(ev agent.Event) { run.addEvent(ev) }
	s.agentMu.Lock()
	if s.agentRuns == nil {
		s.agentRuns = map[string]*agentRun{}
	}
	s.pruneAgentRunsLocked()
	s.agentRuns[run.id] = run
	s.agentMu.Unlock()

	go func() {
		defer cancel()
		var res *agent.Result
		var err error
		if s.surface != "" && surface.Active() != s.surface {
			toolSurfaceMu.Lock()
			prev := surface.Active()
			if berr := surface.Bind(s.surface); berr != nil {
				toolSurfaceMu.Unlock()
				run.finish(nil, berr)
				return
			}
			res, err = agent.Run(ctx, cfg, opts, prompt)
			if prev != "" {
				_ = surface.Bind(prev)
			} else {
				surface.Reset()
			}
			toolSurfaceMu.Unlock()
		} else {
			res, err = agent.Run(ctx, cfg, opts, prompt)
		}
		run.finish(res, err)
	}()
	return run
}

// pruneAgentRunsLocked drops finished runs older than the retention window
// (s.agentMu held).
func (s *Server) pruneAgentRunsLocked() {
	cutoff := time.Now().UTC().Add(-agentRunRetention)
	for id, run := range s.agentRuns {
		run.mu.Lock()
		finished := run.finishedAt
		run.mu.Unlock()
		if !finished.IsZero() && finished.Before(cutoff) {
			delete(s.agentRuns, id)
		}
	}
}

func (s *Server) getAgentRun(id string) *agentRun {
	s.agentMu.Lock()
	defer s.agentMu.Unlock()
	return s.agentRuns[id]
}

// decideAgentRun resolves the pending approval of a run.
func (s *Server) decideAgentRun(runID, approvalID, decision, reason string) (int, map[string]any) {
	decision = strings.ToLower(strings.TrimSpace(decision))
	switch decision {
	case "approve", "always", "reject", "deny":
	default:
		return http.StatusBadRequest, map[string]any{"error": "invalid decision (approve | always | reject)"}
	}
	if decision == "deny" {
		decision = "reject"
	}
	if len(reason) > 2000 {
		return http.StatusBadRequest, map[string]any{"error": "reason is too long (max 2000 characters)"}
	}
	run := s.getAgentRun(runID)
	if run == nil {
		return http.StatusNotFound, map[string]any{"error": "run not found (it may have expired)"}
	}
	run.mu.Lock()
	if run.pending == nil || run.pending.ID != approvalID {
		status := run.status
		run.mu.Unlock()
		return http.StatusConflict, map[string]any{"error": "approval not found or already decided", "status": status}
	}
	ch := run.decisionCh
	run.pending = nil
	run.decisionCh = nil
	run.status = "running"
	run.updatedAt = time.Now().UTC()
	run.mu.Unlock()
	select {
	case ch <- approvalDecision{decision: decision, reason: strings.TrimSpace(reason)}:
	default:
	}
	return http.StatusOK, map[string]any{"ok": true, "decision": decision}
}

// cancelAgentRun asks a run to stop; the run finishes with status "canceled".
func (s *Server) cancelAgentRun(runID string) (int, map[string]any) {
	run := s.getAgentRun(runID)
	if run == nil {
		return http.StatusNotFound, map[string]any{"error": "run not found (it may have expired)"}
	}
	run.mu.Lock()
	if run.status == "done" || run.status == "error" || run.status == "canceled" {
		status := run.status
		run.mu.Unlock()
		return http.StatusOK, map[string]any{"ok": true, "status": status}
	}
	run.canceled = true
	run.pending = nil
	run.decisionCh = nil
	run.updatedAt = time.Now().UTC()
	cancel := run.cancel
	run.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return http.StatusOK, map[string]any{"ok": true, "status": "canceling"}
}

// handleAgentRunPath routes the background run lifecycle:
//
//	GET  /api/agent/runs/<id>[?after=<eventIndex>]           run detail + events
//	POST /api/agent/runs/<id>/cancel                         stop the run
//	POST /api/agent/runs/<id>/approvals/<approvalID>[/decision]   {decision, reason?}
func (s *Server) handleAgentRunPath(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/agent/runs/"), "/")
	if rest == "" {
		writeError(w, http.StatusBadRequest, "run id is required")
		return
	}
	parts := strings.Split(rest, "/")
	runID := parts[0]
	switch {
	case len(parts) == 1 && (r.Method == http.MethodGet || r.Method == http.MethodHead):
		run := s.getAgentRun(runID)
		if run == nil {
			writeError(w, http.StatusNotFound, "run not found (it may have expired)")
			return
		}
		after := 0
		if q := strings.TrimSpace(r.URL.Query().Get("after")); q != "" {
			if n, err := strconv.Atoi(q); err == nil && n > 0 {
				after = n
			}
		}
		writeJSON(w, http.StatusOK, run.snapshot(after))
	case len(parts) == 2 && parts[1] == "cancel" && r.Method == http.MethodPost:
		code, payload := s.cancelAgentRun(runID)
		writeJSON(w, code, payload)
	case len(parts) >= 3 && parts[1] == "approvals" && r.Method == http.MethodPost:
		if len(parts) > 4 || (len(parts) == 4 && parts[3] != "decision") {
			writeError(w, http.StatusNotFound, "unknown approval path")
			return
		}
		var body struct {
			Decision string `json:"decision"`
			Reason   string `json:"reason"`
		}
		if r.Body != nil {
			if raw, rerr := io.ReadAll(io.LimitReader(r.Body, 1<<20)); rerr == nil && len(strings.TrimSpace(string(raw))) > 0 {
				if err := json.Unmarshal(raw, &body); err != nil {
					writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
					return
				}
			}
		}
		code, payload := s.decideAgentRun(runID, parts[2], body.Decision, body.Reason)
		writeJSON(w, code, payload)
	default:
		writeError(w, http.StatusNotFound, "unknown agent run path")
	}
}
