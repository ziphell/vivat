package server

import (
	"net/http"
	"strings"

	"github.com/vivat-ai/vivat/internal/agentspec"
	"github.com/vivat-ai/vivat/internal/capability"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
)

// handleCapabilities answers GET /api/capabilities?kind=&available=&for=:
// the unified capability catalog computed from the current config/environment.
func (s *Server) handleCapabilities(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	home := config.Home()
	reg := capability.Load(cfg, home)
	q := r.URL.Query()
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	forModel := strings.TrimSpace(q.Get("for"))
	availableOnly := strings.EqualFold(q.Get("available"), "1") || strings.EqualFold(q.Get("available"), "true")

	var list []capability.Descriptor
	switch {
	case forModel != "":
		provider, model := "", ""
		if p, m, ok := gen.SplitModelScheme(forModel); ok {
			provider, model = p, m
		} else {
			provider, model, _ = strings.Cut(forModel, "/")
		}
		if provider == "" {
			writeError(w, http.StatusBadRequest, "for must be <provider>://<model> (or <provider>/<model>)")
			return
		}
		protocol := ""
		if d, ok := reg.Get(capability.KindModel, provider+"://"+model); ok {
			protocol = d.Protocol
		}
		list = reg.SkillsForModel(provider, model, protocol)
	case kind != "":
		k := capability.Kind(kind)
		if k != capability.KindTool && k != capability.KindSkill && k != capability.KindModel {
			writeError(w, http.StatusBadRequest, "unknown kind (tool|skill|model)")
			return
		}
		list = reg.List(k)
	default:
		list = reg.All()
	}
	if availableOnly {
		filtered := list[:0]
		for _, d := range list {
			if d.Available {
				filtered = append(filtered, d)
			}
		}
		list = filtered
	}
	if list == nil {
		list = []capability.Descriptor{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"facts": reg.Facts(), "count": len(list), "capabilities": list})
}

// handleAgentAgents answers GET /api/agent/agents: agent definitions (builtin +
// user specs) available to this installation.
func (s *Server) handleAgentAgents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	list := agentspec.List(config.Home())
	if list == nil {
		list = []agentspec.ListEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(list), "agents": list})
}

// handleAgentAgentPath answers GET /api/agent/agents/<id>[/explain]: the merged
// spec and its resolution against the current config under the server's
// surface scope (or ?surface=<name>).
func (s *Server) handleAgentAgentPath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/agent/agents/"), "/")
	if rest == "" {
		writeError(w, http.StatusBadRequest, "agent id is required")
		return
	}
	id, action := rest, ""
	if before, after, found := strings.Cut(rest, "/"); found {
		id, action = before, after
	}
	if action != "" && action != "explain" && action != "resolve" {
		writeError(w, http.StatusNotFound, "unsupported agent operation (GET /api/agent/agents/<id>[/explain])")
		return
	}
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	home := config.Home()
	surfaceName := strings.TrimSpace(r.URL.Query().Get("surface"))
	if surfaceName == "" {
		surfaceName = s.surface
	}
	res, xerr := agentspec.ExplainSpec(cfg, home, id, agentspec.ResolveOptions{
		Home: home, Surface: surfaceName, Platform: "webui",
	})
	if xerr != nil {
		writeError(w, http.StatusBadRequest, xerr.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}
