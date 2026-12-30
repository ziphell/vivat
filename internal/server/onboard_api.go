package server

import (
	"context"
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
	CatalogError       string   `json:"catalogError,omitempty"`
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

// providerWithOnlineCatalog replaces a built-in provider template's empty
// model list with the live gateway /api/catalog (models + protocol markers +
// prices). The CLI embeds no model snapshot, so catalog views and installs
// must fetch online.
func providerWithOnlineCatalog(ctx context.Context, provider onboard.Provider, baseOverride string) (onboard.Provider, error) {
	if provider.ID != "vivat-api" {
		return provider, nil
	}
	base := strings.TrimRight(strings.TrimSpace(baseOverride), "/")
	if base == "" {
		base = strings.TrimRight(strings.TrimSpace(provider.PortalURL), "/")
	}
	client := &http.Client{Timeout: 15 * time.Second}
	online, err := onboard.FetchVivatCatalog(ctx, client, base)
	if err != nil {
		return provider, err
	}
	return online.Provider(provider), nil
}

// handleProviderCatalog serves GET /api/provider-catalog: provider metadata
// plus the live gateway catalog model list (when reachable) and local install
// state.
func (s *Server) handleProviderCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cfg, _ := config.Load()
	baseOverride := strings.TrimSpace(r.URL.Query().Get("baseUrl"))
	providers := onboard.Providers(time.Now())
	items := make([]providerCatalogItem, 0, len(providers))
	for _, p := range providers {
		item := providerCatalogItem{}
		live, err := providerWithOnlineCatalog(r.Context(), p, baseOverride)
		item.Provider = live
		if err != nil {
			item.CatalogError = err.Error()
		}
		if cfg != nil {
			protocols := map[string]bool{}
			for _, m := range live.Models {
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
	provider, err := providerWithOnlineCatalog(r.Context(), provider, strings.TrimSpace(in.BaseURL))
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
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
	provider, ok := onboard.FindProvider(id, time.Now())
	if !ok {
		writeError(w, http.StatusNotFound, "catalog provider not found: "+id)
		return
	}
	var in providerCatalogInstallRequest
	if err := decodeJSONBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid install request: "+err.Error())
		return
	}
	if strings.TrimSpace(in.APIKey) == "" {
		writeError(w, http.StatusBadRequest, "apiKey is required")
		return
	}
	provider, err := providerWithOnlineCatalog(r.Context(), provider, strings.TrimSpace(in.BaseURL))
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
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
		Models:     provider.Models,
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
