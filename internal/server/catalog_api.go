package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/manifests"
	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/toolbox"
	"github.com/vivat-ai/vivat/internal/usage"
	"github.com/vivat-ai/vivat/internal/voices"
)

// handleVoicesAPI answers GET /api/voices?family=&search= with the built-in
// voice catalog (`vivat voices`).
func handleVoicesAPI(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	families, err := voices.Filter(strings.TrimSpace(q.Get("family")), strings.TrimSpace(q.Get("search")))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if families == nil {
		families = []voices.Family{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(families), "families": families})
}

// handleUsageAPI answers GET /api/usage?month=YYYY-MM|since=&until=&provider=&model=
// with the same local cost-audit report as `vivat usage --json`.
func handleUsageAPI(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	month := strings.TrimSpace(q.Get("month"))
	since := strings.TrimSpace(q.Get("since"))
	until := strings.TrimSpace(q.Get("until"))

	var from, to time.Time
	label := "all time"
	if month != "" {
		if since != "" || until != "" {
			writeError(w, http.StatusBadRequest, "month cannot be combined with since/until")
			return
		}
		start, perr := time.ParseInLocation("2006-01", month, time.Local)
		if perr != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid month %q (want YYYY-MM)", month))
			return
		}
		from = start
		to = start.AddDate(0, 1, 0)
		label = month
	}
	if since != "" {
		start, perr := time.ParseInLocation("2006-01-02", since, time.Local)
		if perr != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid since %q (want YYYY-MM-DD)", since))
			return
		}
		from = start
		if label == "all time" {
			label = "since " + since
		}
	}
	if until != "" {
		end, perr := time.ParseInLocation("2006-01-02", until, time.Local)
		if perr != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid until %q (want YYYY-MM-DD)", until))
			return
		}
		to = end
		if label == "all time" {
			label = "before " + until
		}
	}
	report, err := usage.Build(config.Home(), usage.Options{
		Window:   label,
		From:     from,
		To:       to,
		Provider: strings.TrimSpace(q.Get("provider")),
		Model:    strings.TrimSpace(q.Get("model")),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

// handlePricesAPI answers GET /api/prices[?q=provider/model] with the installed
// price packs and matching entries (`vivat price list` / `show`).
func handlePricesAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	home := config.Home()
	files := pricing.List(home)
	if files == nil {
		files = []pricing.PackFile{}
	}
	ix := pricing.Load(home)
	entries := ix.FindEntries(strings.TrimSpace(r.URL.Query().Get("q")))
	if entries == nil {
		entries = []pricing.EntryView{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"dir":     pricing.Dir(home),
		"count":   len(files),
		"packs":   files,
		"entries": entries,
		"errors":  ix.Errors(),
	})
}

type pluginManifestSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Author      string `json:"author"`
	Description string `json:"description"`
	Contributes struct {
		Providers []struct {
			ID           string   `json:"id"`
			Label        string   `json:"label"`
			Capabilities []string `json:"capabilities"`
		} `json:"providers"`
	} `json:"contributes"`
}

// handlePlugins answers GET /api/plugins with every manifest (bundled plus
// runtime-installed under $VIVAT_HOME/plugins).
func handlePlugins(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	list, err := manifests.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rows := make([]map[string]any, 0, len(list))
	installed := 0
	for _, m := range list {
		row := map[string]any{
			"id": m.ID, "source": m.Source, "installed": m.Source == "plugin", "path": m.Path, "error": m.Error,
		}
		if m.Source == "plugin" {
			installed++
		}
		var summary pluginManifestSummary
		if len(m.Data) > 0 && json.Unmarshal(m.Data, &summary) == nil {
			row["name"] = summary.Name
			row["version"] = summary.Version
			row["author"] = summary.Author
			row["description"] = summary.Description
			caps := map[string]bool{}
			providers := make([]string, 0, len(summary.Contributes.Providers))
			for _, p := range summary.Contributes.Providers {
				if p.ID != "" {
					providers = append(providers, p.ID)
				}
				for _, c := range p.Capabilities {
					if c = strings.TrimSpace(c); c != "" {
						caps[c] = true
					}
				}
			}
			if len(providers) > 0 {
				row["providers"] = providers
			}
			if len(caps) > 0 {
				capList := make([]string, 0, len(caps))
				for c := range caps {
					capList = append(capList, c)
				}
				sort.Strings(capList)
				row["capabilities"] = capList
			}
		}
		rows = append(rows, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"dir": manifests.PluginsDir(), "count": len(rows), "installed": installed, "plugins": rows,
	})
}

// handlePluginPath answers DELETE /api/plugins/<id> (remove a runtime plugin;
// bundled manifests cannot be removed).
func (s *Server) handlePluginPath(w http.ResponseWriter, r *http.Request) {
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/plugins/"), "/")
	if id == "" {
		writeError(w, http.StatusBadRequest, "plugin id is required")
		return
	}
	switch r.Method {
	case http.MethodDelete:
		cfg, cerr := config.Load()
		if cerr != nil {
			writeError(w, http.StatusInternalServerError, cerr.Error())
			return
		}
		if !s.configWritesAllowed(cfg) {
			writeError(w, http.StatusForbidden, s.configWritesDeniedMessage())
			return
		}
		removed, err := manifests.RemoveInstalled(id)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "removed": id, "files": removed})
	default:
		writeError(w, http.StatusMethodNotAllowed, "DELETE required")
	}
}

type surfaceSummary struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Definition  config.Surface `json:"definition"`
	Tools       []string       `json:"tools,omitempty"`
	ToolCount   int            `json:"toolCount"`
	SchemaBytes int            `json:"schemaBytes,omitempty"`
	Models      map[string]any `json:"models,omitempty"`
	AllowConfig bool           `json:"allowConfig"`
	Error       string         `json:"error,omitempty"`
	Bound       bool           `json:"bound,omitempty"`
}

func summarizeSurface(cfg *config.Config, name string, bound string) surfaceSummary {
	def := cfg.Surfaces[name]
	sum := surfaceSummary{
		Name: name, Description: def.Description, Definition: def,
		Bound: bound != "" && bound == name,
	}
	if res, err := surface.Resolve(cfg, name, toolbox.DetectCapabilities()); err != nil {
		sum.Error = err.Error()
		return sum
	} else {
		sum.Tools = make([]string, 0, len(res.Tools))
		for _, t := range res.Tools {
			sum.Tools = append(sum.Tools, t.Name)
		}
		sum.ToolCount = len(res.Tools)
		sum.SchemaBytes = res.Bytes
		sum.Models = map[string]any{
			"providers": res.Models.Providers,
			"allow":     res.Models.Allow,
			"defaults":  res.Models.Defaults,
		}
		sum.AllowConfig = res.AllowConfig
	}
	return sum
}

// handleSurfaces answers GET /api/surfaces with every configured surface and
// its resolved tool/model plane (`vivat surface list` / `show`).
func (s *Server) handleSurfaces(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	names := make([]string, 0, len(cfg.Surfaces))
	for name := range cfg.Surfaces {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]surfaceSummary, 0, len(names))
	for _, name := range names {
		out = append(out, summarizeSurface(cfg, name, s.surface))
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(out), "active": s.surface, "surfaces": out})
}

// handleSurfacePath answers GET /api/surfaces/<name> and
// DELETE /api/surfaces/<name> (config write; follows the same gate as
// PUT /api/config).
func (s *Server) handleSurfacePath(w http.ResponseWriter, r *http.Request) {
	name := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/surfaces/"), "/")
	if name == "" {
		writeError(w, http.StatusBadRequest, "surface name is required")
		return
	}
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if _, ok := cfg.Surfaces[name]; !ok {
			writeError(w, http.StatusNotFound, fmt.Sprintf("unknown surface %q (see `vivat surface list`)", name))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"surface": summarizeSurface(cfg, name, s.surface)})
	case http.MethodPut, http.MethodPost:
		s.handleSurfaceUpsert(w, r, name)
	case http.MethodDelete:
		if _, ok := cfg.Surfaces[name]; !ok {
			writeError(w, http.StatusNotFound, fmt.Sprintf("unknown surface %q (see `vivat surface list`)", name))
			return
		}
		if !s.configWritesAllowed(cfg) {
			writeError(w, http.StatusForbidden, s.configWritesDeniedMessage())
			return
		}
		if s.surface != "" && s.surface == name {
			writeError(w, http.StatusConflict, fmt.Sprintf("surface %q is bound to this daemon; remove it from another invocation", name))
			return
		}
		delete(cfg.Surfaces, name)
		if err := config.Save(cfg); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "removed": name})
	default:
		writeError(w, http.StatusMethodNotAllowed, "GET, PUT or DELETE required")
	}
}
