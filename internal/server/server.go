// Package server implements vivat's local daemon: HTTP API + embedded WebUI.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	pathpkg "path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/browser"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/doctor"
	"github.com/vivat-ai/vivat/internal/exportjob"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/modelview"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/toolbox"
	"github.com/vivat-ai/vivat/internal/version"
	"github.com/vivat-ai/vivat/internal/vindex"
	"github.com/vivat-ai/vivat/internal/webui"
)

// Server is the local daemon HTTP handler.
type Server struct {
	mux          *http.ServeMux
	token        string
	surface      string
	allowHosts   []string
	passwordHash string
	onShutdown   func()

	sessionsMu sync.Mutex
	sessions   map[string]time.Time
	loginMu    sync.Mutex
	loginFails map[string]*loginThrottle

	// In-memory registry of background agent runs (WebUI interactive runs).
	agentMu   sync.Mutex
	agentRuns map[string]*agentRun

	// One-time upload tickets handed to remote MCP clients (upload_required
	// hints). In-memory: a daemon restart invalidates outstanding hints.
	uploadMu      sync.Mutex
	uploadTickets map[string]uploadTicket
}

// New returns a server with all routes registered and no auth (historical
// behaviour for tests and in-process embedders).
func New() *Server { return NewWithOptions(Options{}) }

// NewWithOptions returns a server with all routes registered; a non-empty
// Token enables /api/* authentication and Origin/Host guards (auth.go).
func NewWithOptions(opts Options) *Server {
	s := &Server{
		mux:          http.NewServeMux(),
		token:        strings.TrimSpace(opts.Token),
		surface:      strings.TrimSpace(opts.Surface),
		allowHosts:   normalizeHostPatterns(opts.AllowHosts),
		passwordHash: strings.TrimSpace(opts.PasswordHash),
		onShutdown:   opts.OnShutdown,
		sessions:     map[string]time.Time{},
		loginFails:   map[string]*loginThrottle{},
	}
	s.routes()
	return s
}

// Handler returns the root handler (useful with httptest).
func (s *Server) Handler() http.Handler {
	if s.token == "" && s.passwordHash == "" {
		return s.mux
	}
	return s.secure(s.mux)
}

// ServeHTTP lets *Server satisfy http.Handler directly.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.Handler().ServeHTTP(w, r) }

func (s *Server) routes() {
	m := s.mux
	m.HandleFunc("/api/health", handleHealth)
	m.HandleFunc("/api/auth/status", s.handleAuthStatus)
	m.HandleFunc("/api/auth/login", s.handleAuthLogin)
	m.HandleFunc("/api/auth/logout", s.handleAuthLogout)
	m.HandleFunc("/api/shutdown", s.handleShutdown)
	m.HandleFunc("/api/mcp/info", s.handleMCPInfo)
	m.HandleFunc("/api/status", s.handleStatus)
	m.HandleFunc("/api/config", s.handleConfig)
	m.HandleFunc("/api/providers", s.handleProviders)
	m.HandleFunc("/api/providers/", s.handleProviderSubroutes)
	m.HandleFunc("/api/provider-catalog", s.handleProviderCatalog)
	m.HandleFunc("/api/provider-catalog/", s.handleProviderCatalogPath)
	m.HandleFunc("/api/protocols", handleProtocols)
	m.HandleFunc("/api/models", s.handleModels)
	m.HandleFunc("/api/tools", s.handleTools)
	m.HandleFunc("/api/assets", handleAssets)
	m.HandleFunc("/api/assets/search", handleAssetSearch)
	m.HandleFunc("/api/embed/index", handleEmbedIndex)
	m.HandleFunc("/api/assets/", s.handleAssetPath)
	m.HandleFunc("/api/tasks", handleTasks)
	m.HandleFunc("/api/tasks/prune", handleTaskPrune)
	m.HandleFunc("/api/tasks/", s.handleTaskPath)
	m.HandleFunc("/api/generate", s.handleGenerate)
	m.HandleFunc("/api/doctor", handleDoctor)
	m.HandleFunc("/api/tool/", s.handleToolCall)
	m.HandleFunc("/api/voices", handleVoicesAPI)
	m.HandleFunc("/api/usage", handleUsageAPI)
	m.HandleFunc("/api/prices", s.handlePrices)
	m.HandleFunc("/api/prices/", s.handlePricePath)
	m.HandleFunc("/api/plugins", s.handlePluginsAPI)
	m.HandleFunc("/api/plugins/", s.handlePluginPath)
	m.HandleFunc("/api/uploads/", s.handleUploadTicket)
	m.HandleFunc("/mcp", s.handleMCPHTTP)
	m.HandleFunc("/api/storage", handleStorage)
	m.HandleFunc("/api/storage/gc", s.handleStorageGC)
	m.HandleFunc("/api/storage/objects", s.handleStorageObjects)
	m.HandleFunc("/api/traces", handleTraces)
	m.HandleFunc("/api/traces/", s.handleTracePath)
	m.HandleFunc("/api/surfaces", s.handleSurfaces)
	m.HandleFunc("/api/surfaces/", s.handleSurfacePath)
	m.HandleFunc("/api/agent/sessions", s.handleAgentSessions)
	m.HandleFunc("/api/agent/sessions/", s.handleAgentSessionPath)
	m.HandleFunc("/api/agent/run", s.handleAgentRun)
	m.HandleFunc("/api/agent/runs/", s.handleAgentRunPath)
	m.HandleFunc("/api/agent/agents", s.handleAgentAgents)
	m.HandleFunc("/api/agent/agents/", s.handleAgentAgentPath)
	m.HandleFunc("/api/capabilities", s.handleCapabilities)
	s.timelineRoutes()
	s.projectRoutes()
	s.storyRoutes()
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

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	home := config.Home()
	cfg, _ := config.Load()
	bound := s.surface
	if cfg != nil && bound != "" {
		if view, err := surface.NarrowConfig(cfg, bound); err == nil {
			cfg = view
		}
	}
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
	if bound != "" {
		if raw, err := config.Load(); err == nil {
			if res, rerr := surface.Resolve(raw, bound, toolbox.DetectCapabilities()); rerr == nil {
				mcpTools = len(res.Tools)
			}
		}
	} else if tools, err := toolbox.ResolveAvailable(WebuiPacks(cfg, "mcp"), disabled); err == nil {
		mcpTools = len(tools)
	}
	browserPath := ""
	if info := browser.Resolve(); info.Found {
		browserPath = info.Path
	}
	payload := map[string]any{
		"version":    version.Version,
		"home":       home,
		"configPath": config.Path(),
		"providers":  providers,
		"models":     models,
		"assets":     assetCount,
		"tasks":      taskCount,
		"mcpTools":   mcpTools,
		"browser":    browserPath,
	}
	if bound != "" {
		payload["surface"] = bound
	}
	writeJSON(w, http.StatusOK, payload)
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

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	bound := s.surface
	allowPatterns := []string(nil)
	if bound != "" {
		if _, rerr := surface.Resolve(cfg, bound, toolbox.DetectCapabilities()); rerr != nil {
			writeError(w, http.StatusBadRequest, rerr.Error())
			return
		}
		view, nerr := surface.NarrowConfig(cfg, bound)
		if nerr != nil {
			writeError(w, http.StatusBadRequest, nerr.Error())
			return
		}
		cfg = view
		if def, ok := cfg.Surfaces[bound]; ok {
			allowPatterns = def.Models.Allow
		}
	}
	entries := modelview.Describe(cfg, modelview.Options{
		Allow:      allowPatterns,
		Capability: strings.TrimSpace(r.URL.Query().Get("capability")),
		Model:      strings.TrimSpace(r.URL.Query().Get("model")),
		Action:     strings.TrimSpace(r.URL.Query().Get("action")),
		Home:       config.Home(),
	})
	writeJSON(w, http.StatusOK, map[string]any{"count": len(entries), "models": entries})
}

func (s *Server) handleTools(w http.ResponseWriter, r *http.Request) {
	platform := strings.TrimSpace(r.URL.Query().Get("platform"))
	if platform == "" {
		platform = "webui"
	}
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	bound := s.surface
	enabled, packs, enabledBytes, maxSchemaBytes, rerr := s.resolveEnabledTools(cfg, platform)
	if rerr != nil {
		writeError(w, http.StatusBadRequest, rerr.Error())
		return
	}
	enabledSet := map[string]bool{}
	for _, t := range enabled {
		enabledSet[t.Name] = true
	}
	caps := toolbox.DetectCapabilities()
	rows := make([]map[string]any, 0, len(toolbox.Catalog()))
	for _, t := range toolbox.Catalog() {
		src := t.Source
		if src == "" {
			src = "builtin"
		}
		row := map[string]any{
			"name": t.Name, "pack": t.Pack, "title": t.Title, "description": t.Description,
			"source": src, "bytes": toolbox.SchemaBytes(t), "enabled": enabledSet[t.Name],
			"inputSchema": t.InputSchema, "writesConfig": t.WritesConfig,
		}
		if t.Requires != "" {
			row["requires"] = t.Requires
			if reason := toolbox.GateReason(t, caps); reason != "" {
				row["gateReason"] = reason
			}
		}
		rows = append(rows, row)
	}
	payload := map[string]any{"platform": platform, "packs": packs, "enabled": len(enabled), "tools": rows}
	if bound != "" {
		payload["surface"] = bound
		payload["enabledBytes"] = enabledBytes
		payload["maxSchemaBytes"] = maxSchemaBytes
	}
	writeJSON(w, http.StatusOK, payload)
}

func handleAssets(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		handleAssetUpload(w, r)
		return
	}
	q := r.URL.Query()
	pick := func(names ...string) string {
		for _, n := range names {
			if v := strings.TrimSpace(q.Get(n)); v != "" {
				return v
			}
		}
		return ""
	}
	rawType := pick("type", "mediaType", "category")
	mt := assets.NormalizeMediaType(rawType)
	if !assets.ValidMediaType(mt) {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown category %q (use image|video|audio|text|other)", rawType))
		return
	}
	limit, offset := 0, 0
	if v := pick("limit", "perPage", "pageSize"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "limit must be a non-negative integer")
			return
		}
		limit = n
	}
	if v := pick("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "offset must be a non-negative integer")
			return
		}
		offset = n
	}
	res, err := assets.NewStore(config.Home()).Search(assets.ListOptions{
		Query: pick("q", "query", "search"), MediaType: mt, Kind: pick("kind"), Limit: limit, Offset: offset,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count": len(res.Assets), "total": res.Total, "offset": res.Offset, "limit": res.Limit,
		"hasMore": res.HasMore, "query": res.Query, "type": res.MediaType, "kind": res.Kind,
		"categories": res.Categories, "assets": res.Assets,
	})
}

// handleAssetSearch answers GET /api/assets/search?q=&limit=&kind= with
// semantic hits from the local vector index (built by `vivat embed index`).
func handleAssetSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "use GET")
		return
	}
	q := r.URL.Query()
	query := strings.TrimSpace(q.Get("q"))
	if query == "" {
		query = strings.TrimSpace(q.Get("query"))
	}
	imageRef := strings.TrimSpace(q.Get("image"))
	if query == "" && imageRef == "" {
		writeError(w, http.StatusBadRequest, "q or image is required")
		return
	}
	limit := 10
	if v := strings.TrimSpace(q.Get("limit")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			writeError(w, http.StatusBadRequest, "limit must be a positive integer")
			return
		}
		if n > 50 {
			n = 50
		}
		limit = n
	}
	var kinds []string
	for _, k := range strings.Split(q.Get("kind"), ",") {
		if k = strings.TrimSpace(k); k != "" {
			kinds = append(kinds, k)
		}
	}
	opts := vindex.SearchOptions{Limit: limit, Kinds: kinds}
	if raw := strings.TrimSpace(q.Get("min_score")); raw != "" {
		v, perr := strconv.ParseFloat(raw, 64)
		if perr != nil || v < 0 || v > 1 {
			writeError(w, http.StatusBadRequest, "min_score must be between 0 and 1")
			return
		}
		opts.MinScore = float32(v)
	}
	switch strings.ToLower(strings.TrimSpace(q.Get("hybrid"))) {
	case "1", "true", "yes", "on":
		opts.Hybrid = true
	}
	var hits []vindex.Hit
	var err error
	if imageRef != "" && query == "" {
		hits, err = vindex.SearchByImage(r.Context(), config.Home(), vindex.Embed, imageRef, opts)
	} else {
		hits, err = vindex.Search(r.Context(), config.Home(), vindex.Embed, query, opts)
	}
	if err != nil {
		msg := err.Error()
		status := http.StatusInternalServerError
		if errors.Is(err, vindex.ErrBadReference) {
			status = http.StatusBadRequest
		} else if strings.Contains(msg, "vivat embed index") || strings.Contains(msg, "search query") {
			status = http.StatusConflict
		}
		writeError(w, status, msg)
		return
	}
	payload := map[string]any{"query": query, "count": len(hits), "hits": hits}
	if imageRef != "" {
		payload["image"] = imageRef
	}
	if opts.Hybrid {
		payload["hybrid"] = true
	}
	if opts.MinScore > 0 {
		payload["minScore"] = opts.MinScore
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleAssetPath(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/assets/"), "/")
	if rest == "" {
		writeError(w, http.StatusNotFound, "asset id is required")
		return
	}
	store := assets.NewStore(config.Home())
	if strings.HasSuffix(rest, "/frame") {
		s.handleAssetFrame(w, r, strings.TrimSuffix(rest, "/frame"))
		return
	}
	if strings.HasSuffix(rest, "/blob") {
		id := strings.TrimSuffix(rest, "/blob")
		asset, err := store.Get(id)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		blobPath, err := store.BlobPath(id)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		f, err := os.Open(blobPath)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		contentType := asset.Mime
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("ETag", `"`+asset.Sha256+`"`)
		w.Header().Set("Cache-Control", "private, max-age=86400")
		// ServeContent streams the file and answers Range requests, which
		// browser <video> elements need to scrub/seek without re-downloading.
		http.ServeContent(w, r, id, info.ModTime(), f)
		return
	}
	if strings.HasSuffix(rest, "/promote") {
		id := strings.TrimSuffix(rest, "/promote")
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		store := assets.NewStore(config.Home())
		asset, perr := store.PromoteToLibrary(id)
		if perr != nil {
			writeError(w, http.StatusBadRequest, perr.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "asset": asset})
		return
	}
	if strings.HasSuffix(rest, "/url") {
		id := strings.TrimSuffix(rest, "/url")
		if r.Method != http.MethodPost && r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		result := s.callTool(r.Context(), "vivat_asset", map[string]any{"action": "url", "id": id})
		if !toolSucceeded(result) {
			writeError(w, http.StatusBadRequest, toolError(result))
			return
		}
		if data, ok := result["data"].(map[string]any); ok {
			writeJSON(w, http.StatusOK, data)
			return
		}
		writeJSON(w, http.StatusOK, result)
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		asset, err := store.Get(rest)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"asset": asset})
	case http.MethodDelete:
		if err := store.Delete(rest); err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		// Keep the semantic index consistent: drop records pointing at or
		// derived from this asset (best effort; the asset is already gone).
		payload := map[string]any{"ok": true, "removed": rest}
		if pruned, perr := vindex.PruneAsset(config.Home(), rest); perr == nil {
			payload["indexRecordsRemoved"] = pruned
		} else {
			payload["indexError"] = perr.Error()
		}
		writeJSON(w, http.StatusOK, payload)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func handleTasks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind == "" {
		kind = "all"
	}
	switch kind {
	case "all", "generate", "export", "index":
	default:
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown kind %q (use all|generate|export|index)", kind))
		return
	}
	var list []jobs.Job
	if kind == "all" || kind == "generate" || kind == "index" {
		stored, err := jobs.NewStore(config.Home()).List()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		for _, j := range stored {
			if kind == "generate" && j.Kind != "generate" {
				continue
			}
			if kind == "index" && j.Kind != "index" {
				continue
			}
			list = append(list, j)
		}
	}
	if kind == "all" || kind == "export" {
		list = append(list, exportjob.AsTasks()...)
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].CreatedAt.Equal(list[j].CreatedAt) {
			return list[i].ID > list[j].ID
		}
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})
	if sinceRaw := strings.TrimSpace(q.Get("since")); sinceRaw != "" {
		since, serr := parseTaskSince(sinceRaw)
		if serr != nil {
			writeError(w, http.StatusBadRequest, serr.Error())
			return
		}
		filtered := list[:0]
		for _, j := range list {
			if !j.CreatedAt.Before(since) {
				filtered = append(filtered, j)
			}
		}
		list = filtered
	}
	total := len(list)
	offset := 0
	if v := strings.TrimSpace(q.Get("offset")); v != "" {
		n, oerr := strconv.Atoi(v)
		if oerr != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "offset must be a non-negative integer")
			return
		}
		offset = n
	}
	limit := 0
	if v := strings.TrimSpace(q.Get("limit")); v != "" {
		n, lerr := strconv.Atoi(v)
		if lerr != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "limit must be a non-negative integer")
			return
		}
		limit = n
	}
	if offset > len(list) {
		offset = len(list)
	}
	list = list[offset:]
	if limit > 0 && limit < len(list) {
		list = list[:limit]
	}
	if list == nil {
		list = []jobs.Job{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(list), "total": total, "offset": offset, "limit": limit, "kind": kind, "tasks": list})
}

func (s *Server) handleTaskPath(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/tasks/"), "/")
	if rest == "" {
		writeError(w, http.StatusNotFound, "task id is required")
		return
	}
	id := rest
	action := ""
	if before, after, found := strings.Cut(rest, "/"); found {
		id = before
		action = after
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if action != "" {
			writeError(w, http.StatusNotFound, "unknown task path")
			return
		}
		job, err := jobs.NewStore(config.Home()).Load(id)
		if err != nil {
			if rec, eerr := exportjob.Get(id); eerr == nil {
				writeJSON(w, http.StatusOK, map[string]any{"task": exportjob.TaskFromRecord(rec)})
				return
			}
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"task": job})
	case http.MethodPost:
		body := map[string]any{}
		if r.Body != nil {
			if data, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20)); len(strings.TrimSpace(string(data))) > 0 {
				if err := json.Unmarshal(data, &body); err != nil {
					writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
					return
				}
			}
		}
		if action == "" {
			action, _ = body["action"].(string)
		}
		action = strings.TrimSpace(action)
		if action == "" {
			writeError(w, http.StatusBadRequest, `action is required: {"action":"cancel"|"resume"|"wait"}`)
			return
		}
		// Background export tasks live in the exportjob store, not the
		// generation job store: cancel them here instead of forwarding to
		// vivat_task (which only knows generation jobs).
		if action == "cancel" {
			if _, lerr := jobs.NewStore(config.Home()).Load(id); lerr != nil {
				if _, eerr := exportjob.Get(id); eerr == nil {
					rec, cerr := exportjob.Cancel(id)
					if cerr != nil {
						writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": cerr.Error()})
						return
					}
					writeJSON(w, http.StatusOK, map[string]any{"ok": true, "task": exportjob.TaskFromRecord(rec)})
					return
				}
			}
		}
		args := map[string]any{"action": action, "id": id}
		if v, ok := body["timeout_seconds"]; ok {
			args["timeout_seconds"] = v
		}
		if v, ok := body["poll_interval_seconds"]; ok {
			args["poll_interval_seconds"] = v
		}
		result := s.callTool(r.Context(), "vivat_task", args)
		if !toolSucceeded(result) {
			payload := map[string]any{"ok": false, "error": toolError(result)}
			if data, ok := result["data"].(map[string]any); ok {
				for k, v := range data {
					if _, exists := payload[k]; !exists {
						payload[k] = v
					}
				}
			}
			writeJSON(w, http.StatusOK, payload)
			return
		}
		payload := map[string]any{"ok": true}
		if data, ok := result["data"].(map[string]any); ok {
			for k, v := range data {
				payload[k] = v
			}
			payload["ok"] = true
		}
		writeJSON(w, http.StatusOK, payload)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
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

// argOptionalBool returns nil when the argument is absent (tri-state bool).
func argOptionalBool(args map[string]any, key string) *bool {
	v, ok := args[key]
	if !ok || v == nil {
		return nil
	}
	switch typed := v.(type) {
	case bool:
		return &typed
	case string:
		if b, err := strconv.ParseBool(strings.TrimSpace(typed)); err == nil {
			return &b
		}
	}
	return nil
}

func (s *Server) handleGenerate(w http.ResponseWriter, r *http.Request) {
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
	var frameRefs []string
	if v := strings.TrimSpace(argString(args, "first_frame_ref")); v != "" {
		frameRefs = append(frameRefs, gen.MediaRoleFirstFrame+"="+v)
	}
	if v := strings.TrimSpace(argString(args, "last_frame_ref")); v != "" {
		frameRefs = append(frameRefs, gen.MediaRoleLastFrame+"="+v)
	}
	imageRefs, err := gen.ResolveMediaRefs(append(frameRefs, argStringSlice(args, "image_refs")...), "image")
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
	providerID, modelID, err := surface.ResolveTargetFor(cfg, s.surface, capability, argString(args, "provider"), argString(args, "model"))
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
	if argBool(args, "mute_video_refs") || argBool(args, "mute_video_ref") {
		if extra == nil {
			extra = map[string]any{}
		}
		extra["muteVideoRefs"] = true
	}
	var jobMeta map[string]string
	if raw, ok := args["meta"].(map[string]any); ok {
		jobMeta = make(map[string]string, len(raw))
		for k, v := range raw {
			if sv, ok := v.(string); ok {
				jobMeta[k] = sv
			}
		}
	}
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
		GenerateAudio:    argOptionalBool(args, "generate_audio"),
		Watermark:        argBool(args, "watermark"),
		Trace:            argBool(args, "trace"),
		ProviderOptions:  providerOptions,
		Extra:            extra,
		Meta:             jobMeta,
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
	serveWebUI(w, r)
}

var webContentTypes = map[string]string{
	".html":  "text/html; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".json":  "application/json; charset=utf-8",
	".svg":   "image/svg+xml",
	".png":   "image/png",
	".jpg":   "image/jpeg",
	".ico":   "image/x-icon",
	".woff2": "font/woff2",
	".map":   "application/json",
}

// serveWebUI serves the embedded dashboard: the built React app
// (internal/webui/dist) with an SPA fallback to index.html.
func serveWebUI(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/")
	dist := webui.Dist()
	if p == "" {
		p = "index.html"
	}
	if info, err := fs.Stat(dist, p); err != nil || info.IsDir() {
		p = "index.html" // SPA fallback
	}
	data, err := fs.ReadFile(dist, p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ctype := webContentTypes[strings.ToLower(pathpkg.Ext(p))]
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ctype)
	if strings.HasPrefix(p, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

var _ = context.Background

// handleShutdown asks the serve process to stop (used by `vivat serve --stop`).
// It responds first, then runs the registered shutdown hook (cancels the serve
// context, which triggers the graceful http.Server.Shutdown path).
func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.onShutdown == nil {
		writeError(w, http.StatusServiceUnavailable, "shutdown is not available")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "shuttingDown": true})
	go s.onShutdown()
}
