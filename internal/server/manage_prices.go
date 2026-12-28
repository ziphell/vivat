package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pricing"
)

func pricePackPaths(path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return []string{path}, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		files = append(files, filepath.Join(path, entry.Name()))
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no *.json price packs in %s", path)
	}
	sort.Strings(files)
	return files, nil
}

type priceValidateResult struct {
	File    string `json:"file"`
	Name    string `json:"name,omitempty"`
	Entries int    `json:"entries,omitempty"`
	Tiers   int    `json:"tiers,omitempty"`
	Error   string `json:"error,omitempty"`
}

func validatePriceBytes(file string, data []byte) priceValidateResult {
	res := priceValidateResult{File: file}
	pack, perr := pricing.ParseAndValidate(data)
	if perr != nil {
		res.Error = perr.Error()
		return res
	}
	res.Name = pack.Name
	res.Entries = len(pack.Entries)
	for _, entry := range pack.Entries {
		res.Tiers += len(entry.Tiers)
	}
	return res
}

// handlePrices answers /api/prices: GET lists packs/entries; POST/PUT manage packs.
func (s *Server) handlePrices(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		handlePricesAPI(w, r)
	case http.MethodPost, http.MethodPut:
		s.handlePricesWrite(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "GET or POST required")
	}
}

// handlePricesWrite answers POST/PUT /api/prices:
//
//	{"action":"validate","path":"<file|dir>"} or {"action":"validate","data":{...pack...}}
//	{"action":"add","path":"<file|dir>"} (default) or {"action":"add","data":{...pack...}}
//	{"action":"remove","path":"<file name>","key":"..."}
//	{"action":"test","key":"provider/model","usage":{...},"mode":"","at":""}
func (s *Server) handlePricesWrite(w http.ResponseWriter, r *http.Request) {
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
		Action string          `json:"action"`
		Path   string          `json:"path"`
		Data   json.RawMessage `json:"data"`
		Key    string          `json:"key"`
		Usage  map[string]any  `json:"usage"`
		Mode   string          `json:"mode"`
		At     string          `json:"at"`
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
			return
		}
	}
	action := strings.ToLower(strings.TrimSpace(body.Action))
	if action == "" {
		action = "add"
	}
	home := config.Home()
	switch action {
	case "validate", "check", "lint":
		var results []priceValidateResult
		if len(body.Data) > 0 && string(body.Data) != "null" {
			results = append(results, validatePriceBytes("data", body.Data))
		} else {
			path := strings.TrimSpace(body.Path)
			if path == "" {
				writeError(w, http.StatusBadRequest, "path or data is required")
				return
			}
			files, perr := pricePackPaths(path)
			if perr != nil {
				writeError(w, http.StatusBadRequest, perr.Error())
				return
			}
			for _, f := range files {
				data, rerr := os.ReadFile(f)
				if rerr != nil {
					results = append(results, priceValidateResult{File: f, Error: rerr.Error()})
					continue
				}
				results = append(results, validatePriceBytes(f, data))
			}
		}
		ok := true
		for _, res := range results {
			if res.Error != "" {
				ok = false
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "path": body.Path, "packs": results})
	case "add", "install", "import":
		type installed struct {
			File    string `json:"file"`
			Name    string `json:"name"`
			Path    string `json:"path"`
			Entries int    `json:"entries"`
		}
		var added []installed
		var failures []string
		if len(body.Data) > 0 && string(body.Data) != "null" {
			pack, path, ierr := pricing.Install(home, body.Data)
			if ierr != nil {
				failures = append(failures, ierr.Error())
			} else {
				added = append(added, installed{File: "data", Name: pack.Name, Path: path, Entries: len(pack.Entries)})
			}
		} else {
			path := strings.TrimSpace(body.Path)
			if path == "" {
				writeError(w, http.StatusBadRequest, "path or data is required")
				return
			}
			files, perr := pricePackPaths(path)
			if perr != nil {
				writeError(w, http.StatusBadRequest, perr.Error())
				return
			}
			for _, f := range files {
				data, rerr := os.ReadFile(f)
				if rerr != nil {
					failures = append(failures, fmt.Sprintf("%s: %v", f, rerr))
					continue
				}
				pack, installedPath, ierr := pricing.Install(home, data)
				if ierr != nil {
					failures = append(failures, fmt.Sprintf("%s: %v", f, ierr))
					continue
				}
				added = append(added, installed{File: f, Name: pack.Name, Path: installedPath, Entries: len(pack.Entries)})
			}
		}
		if added == nil {
			added = []installed{}
		}
		if failures == nil {
			failures = []string{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": len(failures) == 0, "installed": added, "failures": failures, "dir": pricing.Dir(home),
		})
	case "remove", "rm", "uninstall":
		name := strings.TrimSpace(body.Path)
		if name == "" {
			name = strings.TrimSpace(body.Key)
		}
		if name == "" {
			writeError(w, http.StatusBadRequest, "name is required")
			return
		}
		path, rerr := pricing.Remove(home, name)
		if rerr != nil {
			writeError(w, http.StatusBadRequest, rerr.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name, "removed": path})
	case "test", "eval":
		key := strings.TrimSpace(body.Key)
		if key == "" {
			writeError(w, http.StatusBadRequest, "key is required")
			return
		}
		if body.Usage == nil {
			writeError(w, http.StatusBadRequest, "usage is required")
			return
		}
		when := time.Now()
		if at := strings.TrimSpace(body.At); at != "" {
			parsed, perr := time.Parse(time.RFC3339, at)
			if perr != nil {
				writeError(w, http.StatusBadRequest, "invalid at (want RFC3339): "+perr.Error())
				return
			}
			when = parsed
		}
		vector := pricing.NormalizeUsage(body.Usage)
		vector.Derive(vector.Tracks)
		res := pricing.Load(home).Evaluate([]string{key}, body.Mode, when, vector)
		if res == nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "key": key, "error": "no installed price entry matches", "usage": vector})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": res.Status != pricing.StatusUnpriced, "key": key, "result": res, "usage": vector})
	default:
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown action %q (use validate|add|remove|test)", body.Action))
	}
}

// handlePricePath answers DELETE /api/prices/<file>: remove an installed pack.
func (s *Server) handlePricePath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, "DELETE required")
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
	name := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/prices/"), "/")
	if name == "" {
		writeError(w, http.StatusBadRequest, "price pack file name is required")
		return
	}
	path, rerr := pricing.Remove(config.Home(), name)
	if rerr != nil {
		writeError(w, http.StatusBadRequest, rerr.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name, "removed": path})
}
