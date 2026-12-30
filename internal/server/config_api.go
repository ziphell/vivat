package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/doctor"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/manifests"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/surface"
)

const redactedValue = "<redacted>"

func isRedacted(v string) bool {
	return strings.TrimSpace(v) == redactedValue
}

// decodeJSONBody decodes a JSON request body, rejecting unknown fields so
// typos in the WebUI/API surface fail loudly instead of silently dropping
// configuration.
func decodeJSONBody(r *http.Request, dst any) error {
	if r.Body == nil {
		return errors.New("request body is required")
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("unexpected trailing JSON")
	}
	return nil
}

// configWritesAllowed reports whether this daemon may write config under its
// bound surface. An unbound daemon keeps the historical behaviour (the token
// is the only guard); a bound surface only narrows (global allowConfig AND
// the surface policy).
func (s *Server) configWritesAllowed(cfg *config.Config) bool {
	if s.surface == "" {
		return true
	}
	return surface.ConfigWritesAllowedFor(cfg, s.surface)
}

func (s *Server) configWritesDeniedMessage() string {
	return fmt.Sprintf("config writes are not allowed by surface %q (set tools.allowConfig=true and the surface policy.allowConfig not false)", s.surface)
}

// handleConfig routes GET/PUT/PATCH /api/config.
func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		cfg, err := config.Load()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if s.surface != "" {
			view, verr := surface.NarrowConfig(cfg, s.surface)
			if verr != nil {
				writeError(w, http.StatusBadRequest, verr.Error())
				return
			}
			cfg = view
		}
		writeJSON(w, http.StatusOK, map[string]any{"path": config.Path(), "config": cfg.Redacted()})
	case http.MethodPut, http.MethodPatch:
		s.updateConfig(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

type configUpdate struct {
	Browser   *config.BrowserConfig      `json:"browser,omitempty"`
	Storage   *storageUpdate             `json:"storage,omitempty"`
	Tools     *toolsUpdate               `json:"tools,omitempty"`
	Models    *config.Models             `json:"models,omitempty"`
	Auxiliary *map[string]config.AuxRole `json:"auxiliary,omitempty"`
}

type storageUpdate struct {
	Backend *string     `json:"backend,omitempty"`
	OSS     *config.OSS `json:"oss,omitempty"`
}

type toolsUpdate struct {
	PlatformPacks *map[string][]string `json:"platformPacks,omitempty"`
	Disabled      *[]string            `json:"disabled,omitempty"`
	AllowConfig   *bool                `json:"allowConfig,omitempty"`
}

func (s *Server) updateConfig(w http.ResponseWriter, r *http.Request) {
	var update configUpdate
	if err := decodeJSONBody(r, &update); err != nil {
		writeError(w, http.StatusBadRequest, "invalid config update: "+err.Error())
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
	if update.Browser != nil {
		cfg.Browser = config.BrowserConfig{
			Path:    strings.TrimSpace(update.Browser.Path),
			Channel: strings.TrimSpace(update.Browser.Channel),
		}
	}
	if update.Storage != nil {
		if update.Storage.Backend != nil {
			backend := strings.ToLower(strings.TrimSpace(*update.Storage.Backend))
			switch backend {
			case "", "local", "oss":
			default:
				writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid storage.backend %q (local | oss)", backend))
				return
			}
			cfg.Storage.Backend = backend
		}
		if update.Storage.OSS != nil {
			merged := *update.Storage.OSS
			if prev := cfg.Storage.OSS; prev != nil {
				if strings.TrimSpace(merged.AccessKeyID) == "" || isRedacted(merged.AccessKeyID) {
					merged.AccessKeyID = prev.AccessKeyID
				}
				if strings.TrimSpace(merged.AccessKeySecret) == "" || isRedacted(merged.AccessKeySecret) {
					merged.AccessKeySecret = prev.AccessKeySecret
				}
			}
			cfg.Storage.OSS = &merged
		}
	}
	if update.Tools != nil {
		if update.Tools.PlatformPacks != nil {
			cfg.Tools.PlatformPacks = *update.Tools.PlatformPacks
		}
		if update.Tools.Disabled != nil {
			cfg.Tools.Disabled = dedupeStrings(*update.Tools.Disabled)
		}
		if update.Tools.AllowConfig != nil {
			cfg.Tools.AllowConfig = *update.Tools.AllowConfig
		}
	}
	if update.Models != nil {
		cfg.Models = *update.Models
	}
	if update.Auxiliary != nil {
		prev := cfg.Auxiliary
		next := make(map[string]config.AuxRole, len(*update.Auxiliary))
		for role, incoming := range *update.Auxiliary {
			role = strings.TrimSpace(role)
			if role == "" {
				continue
			}
			r := incoming
			if p, ok := prev[role]; ok {
				if strings.TrimSpace(r.APIKey) == "" || isRedacted(r.APIKey) {
					r.APIKey = p.APIKey
				}
			}
			next[role] = r
		}
		cfg.Auxiliary = next
	}
	if err := config.Save(cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": config.Path(), "config": cfg.Redacted()})
}

// providerView is the redacted provider shape shown to the WebUI. Secrets are
// never returned; HasAPIKey/HasSecretKey only report presence.
type providerView struct {
	ID             string            `json:"id"`
	Protocol       string            `json:"protocol"`
	BaseURL        string            `json:"baseUrl,omitempty"`
	Models         []string          `json:"models,omitempty"`
	Disabled       bool              `json:"disabled,omitempty"`
	DisabledModels []string          `json:"disabledModels,omitempty"`
	Defaults       map[string]string `json:"defaults,omitempty"`
	Transport      map[string]string `json:"transport,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	APIKey         string            `json:"apiKey,omitempty"`
	SecretKey      string            `json:"secretKey,omitempty"`
	HasAPIKey      bool              `json:"hasApiKey"`
	HasSecretKey   bool              `json:"hasSecretKey"`
}

func providerViewOf(id string, p config.Provider) providerView {
	v := providerView{
		ID: id, Protocol: p.Protocol, BaseURL: p.BaseURL, Models: p.Models,
		Disabled: p.Disabled, DisabledModels: p.DisabledModels,
		Defaults: p.Defaults, Transport: p.Transport, Headers: p.Headers,
		HasAPIKey: strings.TrimSpace(p.APIKey) != "", HasSecretKey: strings.TrimSpace(p.SecretKey) != "",
	}
	if v.HasAPIKey {
		v.APIKey = redactedValue
	}
	if v.HasSecretKey {
		v.SecretKey = redactedValue
	}
	return v
}

// providerInput is the write shape for POST /api/providers and
// PUT/PATCH /api/providers/<id>. Omitted fields keep existing values; empty
// secrets keep the stored secret (submit the redacted placeholder or blank).
type providerInput struct {
	ID             string            `json:"id,omitempty"`
	Protocol       string            `json:"protocol,omitempty"`
	APIKey         string            `json:"apiKey,omitempty"`
	KeyEnv         string            `json:"keyEnv,omitempty"`
	SecretKey      string            `json:"secretKey,omitempty"`
	ClearAPIKey    bool              `json:"clearApiKey,omitempty"`
	ClearSecretKey bool              `json:"clearSecretKey,omitempty"`
	BaseURL        *string           `json:"baseUrl,omitempty"`
	Models         []string          `json:"models,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	Transport      map[string]string `json:"transport,omitempty"`
	Defaults       map[string]string `json:"defaults,omitempty"`
	Disabled       *bool             `json:"disabled,omitempty"`
	DisabledModels *[]string         `json:"disabledModels,omitempty"`
}

func validProviderID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			continue
		}
		return false
	}
	return true
}

func dedupeStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func upsertProvider(cfg *config.Config, id string, in providerInput) (providerView, bool, error) {
	id = strings.TrimSpace(id)
	if !validProviderID(id) {
		return providerView{}, false, fmt.Errorf("invalid provider id %q (letters, digits, - _ . only)", id)
	}
	if cfg.Providers == nil {
		cfg.Providers = map[string]config.Provider{}
	}
	existing, exists := cfg.Providers[id]
	p := existing
	proto := strings.TrimSpace(in.Protocol)
	if proto == "" {
		proto = strings.TrimSpace(existing.Protocol)
	}
	if proto == "" {
		proto = id
	}
	adapter, err := gen.LoadAdapter(proto, "")
	if err != nil {
		return providerView{}, false, err
	}
	md := adapter.Metadata()
	authType := strings.ToLower(strings.TrimSpace(md.Auth.Type))
	key := strings.TrimSpace(in.APIKey)
	if isRedacted(key) {
		key = ""
	}
	if key == "" && strings.TrimSpace(in.KeyEnv) != "" {
		envName := strings.TrimSpace(in.KeyEnv)
		key = strings.TrimSpace(os.Getenv(envName))
		if key == "" {
			return providerView{}, false, fmt.Errorf("environment variable %s is not set", envName)
		}
	}
	secret := strings.TrimSpace(in.SecretKey)
	if isRedacted(secret) {
		secret = ""
	}
	if !exists && key == "" && secret == "" && authType != "" && authType != "none" {
		return providerView{}, false, errors.New("apiKey (or keyEnv) is required for a new provider")
	}
	p.Protocol = proto
	if key != "" {
		p.APIKey = key
	} else if in.ClearAPIKey {
		p.APIKey = ""
	}
	if secret != "" {
		p.SecretKey = secret
	} else if in.ClearSecretKey {
		p.SecretKey = ""
	}
	if in.BaseURL != nil {
		p.BaseURL = strings.TrimSpace(*in.BaseURL)
	}
	if in.Models != nil {
		p.Models = dedupeStrings(in.Models)
		p.DisabledModels = config.PruneDisabledModels(p.Models, p.DisabledModels)
	}
	if in.Headers != nil {
		p.Headers = in.Headers
	}
	if in.Transport != nil {
		p.Transport = in.Transport
	}
	if in.Defaults != nil {
		p.Defaults = in.Defaults
	}
	if in.Disabled != nil {
		p.Disabled = *in.Disabled
	}
	if in.DisabledModels != nil {
		p.DisabledModels = config.PruneDisabledModels(p.Models, dedupeStrings(*in.DisabledModels))
	}
	cfg.Providers[id] = p
	if err := config.Save(cfg); err != nil {
		return providerView{}, false, err
	}
	return providerViewOf(id, p), !exists, nil
}

func (s *Server) handleProviders(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		cfg, err := config.Load()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if s.surface != "" {
			view, verr := surface.NarrowConfig(cfg, s.surface)
			if verr != nil {
				writeError(w, http.StatusBadRequest, verr.Error())
				return
			}
			cfg = view
		}
		ids := make([]string, 0, len(cfg.Providers))
		for id := range cfg.Providers {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		views := make([]providerView, 0, len(ids))
		for _, id := range ids {
			views = append(views, providerViewOf(id, cfg.Providers[id]))
		}
		writeJSON(w, http.StatusOK, map[string]any{"count": len(views), "providers": views})
	case http.MethodPost, http.MethodPut:
		var in providerInput
		if err := decodeJSONBody(r, &in); err != nil {
			writeError(w, http.StatusBadRequest, "invalid provider: "+err.Error())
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
		view, created, err := upsertProvider(cfg, in.ID, in)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "created": created, "provider": view})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleProviderSubroutes handles /api/providers/<id>, /api/providers/<id>/test.
func (s *Server) handleProviderSubroutes(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/providers/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id, err := url.PathUnescape(parts[0])
	if err != nil || strings.TrimSpace(id) == "" {
		http.NotFound(w, r)
		return
	}
	if len(parts) == 2 && parts[1] == "test" {
		if r.Method != http.MethodPost && r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		cfg, cerr := config.Load()
		if cerr != nil {
			writeError(w, http.StatusInternalServerError, cerr.Error())
			return
		}
		checks, okAll := providerChecks(cfg, id, false)
		writeJSON(w, http.StatusOK, map[string]any{"ok": okAll, "id": id, "checks": checks})
		return
	}
	if len(parts) != 1 {
		http.NotFound(w, r)
		return
	}
	cfg, cerr := config.Load()
	if cerr != nil {
		writeError(w, http.StatusInternalServerError, cerr.Error())
		return
	}
	isWrite := r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete
	if isWrite && !s.configWritesAllowed(cfg) {
		writeError(w, http.StatusForbidden, s.configWritesDeniedMessage())
		return
	}
	p, exists := cfg.Providers[id]
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if !exists {
			writeError(w, http.StatusNotFound, fmt.Sprintf("provider %q is not configured", id))
			return
		}
		if s.surface != "" {
			view, verr := surface.NarrowConfig(cfg, s.surface)
			if verr != nil {
				writeError(w, http.StatusBadRequest, verr.Error())
				return
			}
			if _, ok := view.Providers[id]; !ok {
				writeError(w, http.StatusNotFound, fmt.Sprintf("provider %q is not in surface %q", id, s.surface))
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "provider": providerViewOf(id, p)})
	case http.MethodPut, http.MethodPatch:
		if r.Method == http.MethodPatch && !exists {
			writeError(w, http.StatusNotFound, fmt.Sprintf("provider %q is not configured", id))
			return
		}
		var in providerInput
		if derr := decodeJSONBody(r, &in); derr != nil {
			writeError(w, http.StatusBadRequest, "invalid provider: "+derr.Error())
			return
		}
		view, created, uerr := upsertProvider(cfg, id, in)
		if uerr != nil {
			writeError(w, http.StatusBadRequest, uerr.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "created": created, "provider": view})
	case http.MethodDelete:
		if !exists {
			writeError(w, http.StatusNotFound, fmt.Sprintf("provider %q is not configured", id))
			return
		}
		delete(cfg.Providers, id)
		if serr := config.Save(cfg); serr != nil {
			writeError(w, http.StatusInternalServerError, serr.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "removed": id})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// providerChecks mirrors the CLI `vivat provider test` checks (no secrets in
// the output).
func providerChecks(cfg *config.Config, id string, network bool) ([]doctor.Check, bool) {
	p, ok := cfg.Providers[id]
	if !ok {
		return []doctor.Check{{Name: "provider", Status: "fail", Detail: fmt.Sprintf("provider %q is not configured", id)}}, false
	}
	proto := strings.TrimSpace(p.Protocol)
	if proto == "" {
		proto = id
	}
	checks := make([]doctor.Check, 0, 4)
	adapter, err := gen.LoadAdapter(proto, "")
	if err != nil {
		checks = append(checks, doctor.Check{Name: "protocol", Status: "fail", Detail: err.Error()})
	} else {
		md := adapter.Metadata()
		caps := make([]string, 0, len(md.Categories))
		for _, c := range md.Categories {
			caps = append(caps, string(c))
		}
		checks = append(checks, doctor.Check{Name: "protocol", Status: "ok", Detail: fmt.Sprintf("%s (%s)", md.ID, strings.Join(caps, ","))})
		authType := strings.ToLower(strings.TrimSpace(md.Auth.Type))
		if authType == "" || authType == "none" {
			checks = append(checks, doctor.Check{Name: "credential", Status: "ok", Detail: "no credential required"})
		} else if strings.TrimSpace(p.APIKey) == "" {
			checks = append(checks, doctor.Check{Name: "credential", Status: "fail", Detail: "apiKey is missing (auth: " + md.Auth.Type + ")"})
		} else {
			checks = append(checks, doctor.Check{Name: "credential", Status: "ok", Detail: "apiKey present"})
		}
	}
	baseURL := strings.TrimSpace(p.BaseURL)
	if baseURL == "" {
		baseURL = manifests.DefaultBaseURL(proto)
	}
	if baseURL == "" {
		checks = append(checks, doctor.Check{Name: "baseUrl", Status: "fail", Detail: "no base URL configured and the protocol declares no default"})
	} else if _, perr := url.ParseRequestURI(baseURL); perr != nil {
		checks = append(checks, doctor.Check{Name: "baseUrl", Status: "fail", Detail: "invalid base URL: " + perr.Error()})
	} else {
		checks = append(checks, doctor.Check{Name: "baseUrl", Status: "ok", Detail: baseURL})
		if network {
			client := &http.Client{Timeout: 6 * time.Second}
			resp, rerr := client.Get(baseURL)
			if rerr != nil {
				checks = append(checks, doctor.Check{Name: "network", Status: "fail", Detail: rerr.Error()})
			} else {
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
				_ = resp.Body.Close()
				checks = append(checks, doctor.Check{Name: "network", Status: "ok", Detail: fmt.Sprintf("HTTP %d from %s", resp.StatusCode, baseURL)})
			}
		}
	}
	okAll := true
	for _, c := range checks {
		if c.Status == "fail" {
			okAll = false
		}
	}
	return checks, okAll
}

// protocolSummary is the lightweight protocol catalog shown by the WebUI
// provider form.
type protocolSummary struct {
	ID                string   `json:"id"`
	Name              string   `json:"name,omitempty"`
	Vendor            string   `json:"vendor,omitempty"`
	Capabilities      []string `json:"capabilities,omitempty"`
	RequiresPublicURL bool     `json:"requiresPublicUrl"`
	Providers         []string `json:"providers,omitempty"`
	Status            string   `json:"status"`
	Error             string   `json:"error,omitempty"`
}

func handleProtocols(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	list, err := manifests.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	items := make([]protocolSummary, 0, len(list))
	for _, m := range list {
		item := protocolSummary{ID: m.ID, Status: "ok"}
		if m.Error != "" {
			item.Status = "error"
			item.Error = m.Error
			items = append(items, item)
			continue
		}
		adapters, lerr := protocol.LoadInstalledProviders(m.Data, nil)
		if lerr != nil {
			item.Status = "error"
			item.Error = lerr.Error()
			items = append(items, item)
			continue
		}
		caps := map[string]bool{}
		for _, a := range adapters {
			md := a.Metadata()
			if item.Name == "" {
				item.Name = md.Name
				item.Vendor = md.Vendor
			}
			item.Providers = append(item.Providers, md.ID)
			for _, c := range md.Categories {
				caps[string(c)] = true
			}
			if md.RequiresPublicMediaURLs {
				item.RequiresPublicURL = true
			}
		}
		for c := range caps {
			item.Capabilities = append(item.Capabilities, c)
		}
		sort.Strings(item.Capabilities)
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "protocols": items})
}
