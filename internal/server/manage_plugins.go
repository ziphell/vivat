package server

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pluginops"
)

// handlePluginsAPI answers /api/plugins: GET lists plugins; POST validates/installs one.
func (s *Server) handlePluginsAPI(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		handlePlugins(w, r)
	case http.MethodPost:
		s.handlePluginsInstall(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "GET or POST required")
	}
}

// handlePluginsInstall answers POST /api/plugins: JSON {"path":"...","validate_only":false}
// or multipart/form-data with a file field. Installs a validated declarative plugin.
func (s *Server) handlePluginsInstall(w http.ResponseWriter, r *http.Request) {
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !s.configWritesAllowed(cfg) {
		writeError(w, http.StatusForbidden, s.configWritesDeniedMessage())
		return
	}
	path := ""
	validateOnly := false
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			writeError(w, http.StatusBadRequest, "invalid multipart form: "+err.Error())
			return
		}
		file, _, ferr := r.FormFile("file")
		if ferr != nil {
			writeError(w, http.StatusBadRequest, "multipart file field is required")
			return
		}
		defer file.Close()
		tmp, terr := os.CreateTemp("", "vivat-plugin-upload-*")
		if terr != nil {
			writeError(w, http.StatusInternalServerError, terr.Error())
			return
		}
		tmpPath := tmp.Name()
		if _, cerr := io.Copy(tmp, io.LimitReader(file, 64<<20)); cerr != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
			writeError(w, http.StatusBadRequest, cerr.Error())
			return
		}
		_ = tmp.Close()
		defer os.Remove(tmpPath)
		path = tmpPath
	} else {
		var body struct {
			Path         string `json:"path"`
			ValidateOnly bool   `json:"validate_only"`
		}
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if len(strings.TrimSpace(string(raw))) > 0 {
			if err := json.Unmarshal(raw, &body); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
				return
			}
		}
		path = strings.TrimSpace(body.Path)
		validateOnly = body.ValidateOnly
	}
	if path == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	input, lerr := pluginops.LoadSource(path)
	if lerr != nil {
		writeError(w, http.StatusBadRequest, lerr.Error())
		return
	}
	adapters, verr := pluginops.Validate(input)
	if verr != nil {
		writeError(w, http.StatusBadRequest, verr.Error())
		return
	}
	md := input.Manifest.Metadata
	views := pluginops.SummarizeProviders(input, adapters)
	if validateOnly {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "valid": true, "kind": input.Kind, "id": md.ID, "name": md.Name,
			"vendor": md.Vendor, "version": md.Version, "apiVersion": input.Manifest.APIVersion,
			"providers": views,
		})
		return
	}
	res, _, ierr := pluginops.Install(input)
	if ierr != nil {
		writeError(w, http.StatusBadRequest, ierr.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "id": res.ID, "name": res.Name, "vendor": res.Vendor, "version": res.Version,
		"providers": res.Providers, "providerDetails": views, "path": res.Path,
	})
}
