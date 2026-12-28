package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/materialize"
	"github.com/vivat-ai/vivat/internal/storageops"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/taskops"
)

// handleSurfaceUpsert answers PUT/POST /api/surfaces/<name> with a definition
// (or partial description/tools/models/policy fields).
func (s *Server) handleSurfaceUpsert(w http.ResponseWriter, r *http.Request, name string) {
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !s.configWritesAllowed(cfg) {
		writeError(w, http.StatusForbidden, s.configWritesDeniedMessage())
		return
	}
	var body struct {
		Definition  *config.Surface       `json:"definition"`
		Description *string               `json:"description"`
		Tools       *config.SurfaceTools  `json:"tools"`
		Models      *config.SurfaceModels `json:"models"`
		Policy      *config.SurfacePolicy `json:"policy"`
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if len(strings.TrimSpace(string(raw))) == 0 {
		writeError(w, http.StatusBadRequest, "JSON body is required")
		return
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	cur := cfg.Surfaces[name]
	if body.Definition != nil {
		cur = *body.Definition
	} else {
		if body.Description != nil {
			cur.Description = strings.TrimSpace(*body.Description)
		}
		if body.Tools != nil {
			cur.Tools = *body.Tools
		}
		if body.Models != nil {
			cur.Models = *body.Models
		}
		if body.Policy != nil {
			cur.Policy = *body.Policy
		}
	}
	if err := surface.Validate(name, cur, cfg); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if cfg.Surfaces == nil {
		cfg.Surfaces = map[string]config.Surface{}
	}
	cfg.Surfaces[name] = cur
	if err := config.Save(cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "name": name, "surface": summarizeSurface(cfg, name, s.surface),
	})
}

// objectStorageSummary describes OSS materialization state without exposing
// credentials; configured=false with a reason when OSS is absent/incomplete.
func objectStorageSummary(cfg *config.Config, now time.Time) map[string]any {
	up, err := materialize.New(cfg)
	if err != nil {
		return map[string]any{"configured": false, "reason": err.Error()}
	}
	return up.Summary(now)
}

// handleStorage answers GET /api/storage with local usage grouped by
// assets/tasks/resources plus the OSS materialization summary.
func handleStorage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	stats := storageops.Stats(config.Home())
	now := time.Now()
	if cfg, err := config.Load(); err == nil {
		stats["object"] = objectStorageSummary(cfg, now)
	} else {
		stats["object"] = map[string]any{"configured": false, "reason": err.Error()}
	}
	writeJSON(w, http.StatusOK, stats)
}

// handleStorageObjects answers GET and DELETE /api/storage/objects:
//
//	GET  [&expired=1] → {ok, configured, provider/bucket/..., objects:[{key,uploadedAt,expiresAt,expired,url}]}
//	DELETE ?key=<object key> → delete one tracked OSS object + its index entry
func (s *Server) handleStorageObjects(w http.ResponseWriter, r *http.Request) {
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	now := time.Now()
	up, uerr := materialize.New(cfg)
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if uerr != nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "configured": false, "reason": uerr.Error(), "objects": []any{}})
			return
		}
		payload := up.Summary(now)
		payload["ok"] = true
		views := up.Objects(now)
		if v := strings.TrimSpace(r.URL.Query().Get("expired")); v == "1" || strings.EqualFold(v, "true") {
			filtered := views[:0]
			for _, o := range views {
				if o.Expired {
					filtered = append(filtered, o)
				}
			}
			views = filtered
		}
		if views == nil {
			views = []materialize.ObjectView{}
		}
		payload["objects"] = views
		payload["count"] = len(views)
		writeJSON(w, http.StatusOK, payload)
	case http.MethodDelete:
		if !s.configWritesAllowed(cfg) {
			writeError(w, http.StatusForbidden, s.configWritesDeniedMessage())
			return
		}
		if uerr != nil {
			writeError(w, http.StatusConflict, uerr.Error())
			return
		}
		key := strings.TrimSpace(r.URL.Query().Get("key"))
		if key == "" {
			var body struct {
				Key string `json:"key"`
			}
			raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
			if len(strings.TrimSpace(string(raw))) > 0 && json.Unmarshal(raw, &body) == nil {
				key = strings.TrimSpace(body.Key)
			}
		}
		if key == "" {
			writeError(w, http.StatusBadRequest, "key is required")
			return
		}
		removed, derr := up.Delete(key)
		if derr != nil {
			if strings.Contains(derr.Error(), "not tracked") {
				writeError(w, http.StatusNotFound, derr.Error())
				return
			}
			writeError(w, http.StatusBadGateway, derr.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "key": key, "indexRemoved": removed, "objectDeleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "GET or DELETE required")
	}
}

// handleStorageGC answers POST /api/storage/gc:
// {"dry_run":false,"tmp_max_age":"24h","export_jobs_max_age":"168h"}.
func (s *Server) handleStorageGC(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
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
	var body struct {
		DryRun           bool   `json:"dry_run"`
		TmpMaxAge        string `json:"tmp_max_age"`
		ExportJobsMaxAge string `json:"export_jobs_max_age"`
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
			return
		}
	}
	parseAge := func(raw, field string, def time.Duration) (time.Duration, error) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return def, nil
		}
		d, perr := taskops.ParseAge(raw)
		if perr != nil {
			return 0, fmt.Errorf("%s: %w", field, perr)
		}
		return d, nil
	}
	tmpAge, aerr := parseAge(body.TmpMaxAge, "tmp_max_age", 24*time.Hour)
	if aerr != nil {
		writeError(w, http.StatusBadRequest, aerr.Error())
		return
	}
	jobsAge, jerr := parseAge(body.ExportJobsMaxAge, "export_jobs_max_age", 7*24*time.Hour)
	if jerr != nil {
		writeError(w, http.StatusBadRequest, jerr.Error())
		return
	}
	now := time.Now()
	local := storageops.GC(config.Home(), now, body.DryRun, tmpAge, jobsAge)
	object := map[string]any{"configured": false}
	if up, uerr := materialize.New(cfg); uerr != nil {
		object["reason"] = uerr.Error()
	} else {
		object = map[string]any{"configured": true, "result": up.GC(now, body.DryRun)}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "dryRun": body.DryRun, "local": local, "object": object})
}
