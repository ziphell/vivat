package server

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/onboard"
)

// providerCatalogItem is a catalog provider plus which of its protocol
// providers are already configured locally.
type providerCatalogItem struct {
	onboard.Provider
	Installed          bool     `json:"installed"`
	InstalledProviders []string `json:"installedProviders,omitempty"`
}

type providerCatalogVerifyRequest struct {
	APIKey  string `json:"apiKey"`
	BaseURL string `json:"baseUrl,omitempty"`
}

type providerCatalogInstallRequest struct {
	APIKey  string   `json:"apiKey"`
	Models  []string `json:"models,omitempty"`
	BaseURL string   `json:"baseUrl,omitempty"`
}

// handleProviderCatalog serves GET /api/provider-catalog: the embedded
// provider catalog with per-model support and local install state.
func (s *Server) handleProviderCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cfg, _ := config.Load()
	providers := onboard.Providers(time.Now())
	items := make([]providerCatalogItem, 0, len(providers))
	for _, p := range providers {
		item := providerCatalogItem{Provider: p}
		if cfg != nil {
			protocols := map[string]bool{}
			for _, m := range p.Models {
				protocols[m.Protocol] = true
			}
			for pid := range protocols {
				if _, ok := cfg.Providers[pid]; ok {
					item.InstalledProviders = append(item.InstalledProviders, pid)
				}
			}
			sort.Strings(item.InstalledProviders)
			item.Installed = len(item.InstalledProviders) > 0
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "providers": items})
}

// handleProviderCatalogPath routes
// POST /api/provider-catalog/<id>/verify and /install.
func (s *Server) handleProviderCatalogPath(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/provider-catalog/")
	parts := strings.SplitN(rest, "/", 2)
	id := strings.TrimSpace(parts[0])
	action := ""
	if len(parts) == 2 {
		action = strings.Trim(parts[1], "/")
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	switch action {
	case "verify":
		s.handleProviderCatalogVerify(w, r, id)
	case "install":
		s.handleProviderCatalogInstall(w, r, id)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (s *Server) handleProviderCatalogVerify(w http.ResponseWriter, r *http.Request, id string) {
	provider, ok := onboard.FindProvider(id, time.Now())
	if !ok {
		writeError(w, http.StatusNotFound, "catalog provider not found: "+id)
		return
	}
	var in providerCatalogVerifyRequest
	if err := decodeJSONBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid verify request: "+err.Error())
		return
	}
	if strings.TrimSpace(in.APIKey) == "" {
		writeError(w, http.StatusBadRequest, "apiKey is required")
		return
	}
	client := &http.Client{Timeout: 45 * time.Second}
	result, err := onboard.VerifyKey(r.Context(), client, strings.TrimSpace(in.BaseURL), in.APIKey, provider)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "verify": result})
}

func (s *Server) handleProviderCatalogInstall(w http.ResponseWriter, r *http.Request, id string) {
	if _, ok := onboard.FindProvider(id, time.Now()); !ok {
		writeError(w, http.StatusNotFound, "catalog provider not found: "+id)
		return
	}
	var in providerCatalogInstallRequest
	if err := decodeJSONBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid install request: "+err.Error())
		return
	}
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !s.configWritesAllowed(cfg) {
		writeError(w, http.StatusForbidden, s.configWritesDeniedMessage())
		return
	}
	installed, err := onboard.Install(cfg, onboard.InstallOptions{
		ProviderID: id,
		APIKey:     in.APIKey,
		ModelKeys:  in.Models,
		BaseURL:    strings.TrimSpace(in.BaseURL),
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := config.Save(cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "installed": installed, "configPath": config.Path()})
}
