// Package server implements vivat's local daemon: HTTP API + embedded WebUI.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/browser"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/doctor"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/toolbox"
	"github.com/vivat-ai/vivat/internal/version"
	"github.com/vivat-ai/vivat/internal/webui"
)

// Server is the local daemon HTTP handler.
type Server struct {
	mux   *http.ServeMux
	token string
}

// New returns a server with all routes registered and no auth (historical
// behaviour for tests and in-process embedders).
func New() *Server { return NewWithOptions(Options{}) }

// NewWithOptions returns a server with all routes registered; a non-empty
// Token enables /api/* authentication and Origin/Host guards (auth.go).
func NewWithOptions(opts Options) *Server {
	s := &Server{mux: http.NewServeMux(), token: strings.TrimSpace(opts.Token)}
	s.routes()
	return s
}

// Handler returns the root handler (useful with httptest).
func (s *Server) Handler() http.Handler {
	if s.token == "" {
		return s.mux
	}
	return s.secure(s.mux)
}

// ServeHTTP lets *Server satisfy http.Handler directly.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.Handler().ServeHTTP(w, r) }

func (s *Server) routes() {
	m := s.mux
	m.HandleFunc("/api/health", handleHealth)
	m.HandleFunc("/api/status", handleStatus)
	m.HandleFunc("/api/config", handleConfig)
	m.HandleFunc("/api/providers", handleProviders)
	m.HandleFunc("/api/models", handleModels)
	m.HandleFunc("/api/tools", handleTools)
	m.HandleFunc("/api/assets", handleAssets)
	m.HandleFunc("/api/assets/", handleAssetPath)
	m.HandleFunc("/api/tasks", handleTasks)
	m.HandleFunc("/api/tasks/", handleTaskPath)
	m.HandleFunc("/api/generate", handleGenerate)
	m.HandleFunc("/api/doctor", handleDoctor)
	s.timelineRoutes()
	m.HandleFunc("/", handleUI)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": version.Version})
}

func handleStatus(w http.ResponseWriter, _ *http.Request) {
	home := config.Home()
	cfg, _ := config.Load()
	providers, models := 0, 0
	disabled := []string(nil)
	if cfg != nil {
		providers = len(cfg.Providers)
		disabled = cfg.Tools.Disabled
		for _, p := range cfg.Providers {
			models += len(p.Models)
		}
	}
	assetCount, taskCount := 0, 0
	if list, err := assets.NewStore(home).List(); err == nil {
		assetCount = len(list)
	}
	if list, err := jobs.NewStore(home).List(); err == nil {
		taskCount = len(list)
	}
	mcpTools := 0
	if tools, err := toolbox.ResolveAvailable(WebuiPacks(cfg, "mcp"), disabled); err == nil {
		mcpTools = len(tools)
	}
	browserPath := ""
	if info := browser.Resolve(); info.Found {
		browserPath = info.Path
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":    version.Version,
		"home":       home,
		"configPath": config.Path(),
		"providers":  providers,
		"models":     models,
		"assets":     assetCount,
		"tasks":      taskCount,
		"mcpTools":   mcpTools,
		"browser":    browserPath,
	})
}

// WebuiPacks resolves the pack list for a platform using config defaults.
func WebuiPacks(cfg *config.Config, platform string) []string {
	if cfg != nil {
		if packs, ok := cfg.Tools.PlatformPacks[platform]; ok && len(packs) > 0 {
			return packs
		}
	}
	if packs, ok := toolbox.DefaultPlatformPacks[platform]; ok {
		return packs
	}
	return []string{"core"}
}

func handleConfig(w http.ResponseWriter, _ *http.Request) {
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": config.Path(), "config": cfg.Redacted()})
}

type providerView struct {
	ID       string            `json:"id"`
	Protocol string            `json:"protocol"`
	BaseURL  string            `json:"baseUrl,omitempty"`
	Models   []string          `json:"models,omitempty"`
	Defaults map[string]string `json:"defaults,omitempty"`
	APIKey   string            `json:"apiKey,omitempty"`
}

func handleProviders(w http.ResponseWriter, _ *http.Request) {
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	ids := make([]string, 0, len(cfg.Providers))
	for id := range cfg.Providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	views := make([]providerView, 0, len(ids))
	for _, id := range ids {
		p := cfg.Providers[id]
		key := ""
		if strings.TrimSpace(p.APIKey) != "" {
			key = "<redacted>"
		}
		views = append(views, providerView{ID: id, Protocol: p.Protocol, BaseURL: p.BaseURL, Models: p.Models, Defaults: p.Defaults, APIKey: key})
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(views), "providers": views})
}

type modelView struct {
	ID                string   `json:"id"`
	Provider          string   `json:"provider"`
	Model             string   `json:"model"`
	Protocol          string   `json:"protocol"`
	Capabilities      []string `json:"capabilities,omitempty"`
	RequiresPublicURL bool     `json:"requiresPublicUrl"`
}

func handleModels(w http.ResponseWriter, r *http.Request) {
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	wantCap := strings.TrimSpace(r.URL.Query().Get("capability"))
	wantModel := strings.TrimSpace(r.URL.Query().Get("model"))
	type protoInfo struct {
		caps      []protocol.Capability
		publicURL bool
	}
	cache := map[string]protoInfo{}
	info := func(proto string) protoInfo {
		if cached, ok := cache[proto]; ok {
			return cached
		}
		var out protoInfo
		if adapter, err := gen.LoadAdapter(proto, ""); err == nil {
			out.caps = adapter.Metadata().Categories
			out.publicURL = adapter.Metadata().RequiresPublicMediaURLs
		}
		cache[proto] = out
		return out
	}
	ids := make([]string, 0, len(cfg.Providers))
	for id := range cfg.Providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	entries := make([]modelView, 0)
	for _, id := range ids {
		p := cfg.Providers[id]
		proto := p.Protocol
		if proto == "" {
			proto = id
		}
		pi := info(proto)
		caps := make([]string, 0, len(pi.caps))
		for _, c := range pi.caps {
			caps = append(caps, string(c))
		}
		for _, m := range p.Models {
			if wantModel != "" && m != wantModel {
				continue
			}
			if wantCap != "" {
				matched := false
				for _, c := range caps {
					if c == wantCap {
						matched = true
						break
					}
				}
				if !matched {
					continue
				}
			}
			entries = append(entries, modelView{ID: id + "/" + m, Provider: id, Model: m, Protocol: proto, Capabilities: caps, RequiresPublicURL: pi.publicURL})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(entries), "models": entries})
}

func handleTools(w http.ResponseWriter, r *http.Request) {
	platform := strings.TrimSpace(r.URL.Query().Get("platform"))
	if platform == "" {
		platform = "webui"
	}
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	packs := WebuiPacks(cfg, platform)
	enabled, err := toolbox.ResolveAvailable(packs, cfg.Tools.Disabled)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	enabledSet := map[string]bool{}
	for _, t := range enabled {
		enabledSet[t.Name] = true
	}
	rows := make([]map[string]any, 0, len(toolbox.Catalog()))
	for _, t := range toolbox.Catalog() {
		rows = append(rows, map[string]any{"name": t.Name, "pack": t.Pack, "title": t.Title, "bytes": toolbox.SchemaBytes(t), "enabled": enabledSet[t.Name]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"platform": platform, "packs": packs, "enabled": len(enabled), "tools": rows})
}

func handleAssets(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		handleAssetUpload(w, r)
		return
	}
	list, err := assets.NewStore(config.Home()).List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []assets.Asset{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(list), "assets": list})
}

func handleAssetPath(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/assets/")
	if rest == "" {
		writeError(w, http.StatusNotFound, "asset id is required")
		return
	}
	store := assets.NewStore(config.Home())
	if strings.HasSuffix(rest, "/blob") {
		id := strings.TrimSuffix(rest, "/blob")
		asset, err := store.Get(id)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		data, err := store.Read(id)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		contentType := asset.Mime
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
		return
	}
	asset, err := store.Get(rest)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"asset": asset})
}

func handleTasks(w http.ResponseWriter, _ *http.Request) {
	list, err := jobs.NewStore(config.Home()).List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []jobs.Job{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(list), "tasks": list})
}

func handleTaskPath(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/tasks/")
	if id == "" {
		writeError(w, http.StatusNotFound, "task id is required")
		return
	}
	job, err := jobs.NewStore(config.Home()).Load(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": job})
}

func argString(args map[string]any, key string) string {
	v, _ := args[key].(string)
	return strings.TrimSpace(v)
}

func argStringSlice(args map[string]any, key string) []string {
	raw, ok := args[key].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func argNum(args map[string]any, key string) int {
	if v, ok := args[key].(float64); ok {
		return int(v)
	}
	return 0
}

func argBool(args map[string]any, key string) bool {
	v, _ := args[key].(bool)
	return v
}

func handleGenerate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var args map[string]any
	if err := json.NewDecoder(r.Body).Decode(&args); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	capStr := strings.ToLower(argString(args, "capability"))
	var capability protocol.Capability
	switch capStr {
	case "image":
		capability = protocol.CapabilityImage
	case "video":
		capability = protocol.CapabilityVideo
	case "audio", "tts":
		capability = protocol.CapabilityAudio
	case "transcription", "asr":
		capability = protocol.CapabilityTranscription
	case "text", "chat", "llm":
		capability = protocol.CapabilityText
	default:
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown capability %q", capStr))
		return
	}
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	imageRefs, err := gen.ResolveMediaRefs(argStringSlice(args, "image_refs"), "image")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	videoRefs, err := gen.ResolveMediaRefs(argStringSlice(args, "video_refs"), "video")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	audioRefs, err := gen.ResolveMediaRefs(argStringSlice(args, "audio_refs"), "audio")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	subtitleRefs, err := gen.ResolveMediaRefs(argStringSlice(args, "srt_refs"), "subtitle")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	providerID, modelID, err := gen.ResolveTarget(cfg, capability, argString(args, "provider"), argString(args, "model"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	providerOptions := map[string]map[string]any{}
	if raw, ok := args["provider_options"].(map[string]any); ok {
		for ns, val := range raw {
			if inner, ok := val.(map[string]any); ok {
				providerOptions[ns] = inner
			}
		}
	}
	extra, _ := args["extra"].(map[string]any)
	result, err := gen.Run(r.Context(), cfg, gen.Request{
		Capability:       capability,
		ProviderID:       providerID,
		Model:            modelID,
		Prompt:           argString(args, "prompt"),
		Instructions:     argString(args, "instructions"),
		Images:           imageRefs,
		Videos:           videoRefs,
		Audios:           audioRefs,
		Subtitles:        subtitleRefs,
		AspectRatio:      argString(args, "aspect_ratio"),
		Resolution:       argString(args, "resolution"),
		Quality:          argString(args, "quality"),
		Duration:         argNum(args, "duration"),
		ImageCount:       argNum(args, "count"),
		GenerateAudio:    argBool(args, "generate_audio"),
		Watermark:        argBool(args, "watermark"),
		ProviderOptions:  providerOptions,
		Extra:            extra,
		DryRun:           argBool(args, "dry_run"),
		TranscriptFormat: argString(args, "transcript_format"),
	})
	payload := map[string]any{}
	if result != nil {
		if result.DryRun && result.Plan != nil {
			payload["dryRun"] = true
			payload["plan"] = result.Plan
		}
		if result.Job != nil {
			payload["job"] = result.Job
		}
		if len(result.Assets) > 0 {
			payload["assets"] = result.Assets
		}
		if result.Status != "" {
			payload["status"] = string(result.Status)
		}
		if len(result.Usage) > 0 {
			payload["usage"] = result.Usage
		}
		if result.Text != "" {
			payload["text"] = result.Text
		}
		if result.Reasoning != "" {
			payload["reasoning"] = result.Reasoning
		}
	}
	if err != nil {
		payload["error"] = err.Error()
		writeJSON(w, http.StatusBadGateway, payload)
		return
	}
	if dir := strings.TrimSpace(argString(args, "out_dir")); dir != "" && result != nil && len(result.Assets) > 0 {
		exported, exportErr := gen.ExportAssets(dir, result.Assets)
		if exportErr != nil {
			payload["error"] = "export to out_dir: " + exportErr.Error()
			writeJSON(w, http.StatusInternalServerError, payload)
			return
		}
		payload["outDir"] = dir
		payload["files"] = exported
	}
	writeJSON(w, http.StatusOK, payload)
}

func handleDoctor(w http.ResponseWriter, _ *http.Request) {
	checks := doctor.RunChecks()
	ok := true
	for _, c := range checks {
		if c.Status == "fail" {
			ok = false
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "checks": checks})
}

func handleUI(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusNotFound, "unknown API path")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(webui.IndexHTML())
}

var _ = context.Background
