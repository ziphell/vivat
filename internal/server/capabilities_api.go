package server

import (
	"net/http"
	"strings"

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
