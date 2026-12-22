package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/vivat-ai/vivat/internal/project"
)

// projectRoutes registers the Project container APIs. The Project is a folder
// marked by vivat.project.json holding multiple timelines and shared resources;
// per-timeline operations stay on /api/timeline/*.
func (s *Server) projectRoutes() {
	m := s.mux
	m.HandleFunc("/api/project", handleProject)
	m.HandleFunc("/api/projects", handleProjects)
	m.HandleFunc("/api/project/timeline/create", handleProjectTimelineCreate)
	m.HandleFunc("/api/project/timeline/duplicate", handleProjectTimelineDuplicate)
	m.HandleFunc("/api/project/timeline/rename", handleProjectTimelineRename)
	m.HandleFunc("/api/project/timeline/remove", handleProjectTimelineRemove)
	m.HandleFunc("/api/project/default", handleProjectDefault)
	m.HandleFunc("/api/project/resources", handleProjectResources)
}

func writeProjectError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, project.ErrInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, project.ErrExists):
		status = http.StatusConflict
	case errors.Is(err, project.ErrNotFound):
		status = http.StatusNotFound
	}
	writeError(w, status, err.Error())
}

func decodeProjectBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "read body: "+err.Error())
		return false
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		writeError(w, http.StatusBadRequest, "JSON body is required")
		return false
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return false
	}
	return true
}

func handleProjects(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	projects, warnings, err := project.ListProjects()
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "storeDir": project.StoreDir(), "count": len(projects),
		"projects": projects, "warnings": warnings,
	})
}

func handleProject(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		q := r.URL.Query()
		ref := strings.TrimSpace(q.Get("path"))
		if ref == "" {
			ref = strings.TrimSpace(q.Get("name"))
		}
		if ref == "" {
			ref = strings.TrimSpace(q.Get("id"))
		}
		if ref == "" {
			writeError(w, http.StatusBadRequest, "path, name or id query parameter is required")
			return
		}
		info, err := project.List(ref)
		if err != nil {
			writeProjectError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, info)
	case http.MethodPost:
		var body struct {
			Path   string  `json:"path"`
			Name   string  `json:"name"`
			Width  int     `json:"width"`
			Height int     `json:"height"`
			FPS    float64 `json:"fps"`
		}
		if !decodeProjectBody(w, r, &body) {
			return
		}
		opts := project.CreateOptions{Width: body.Width, Height: body.Height, FPS: body.FPS}
		var p *project.Project
		var err error
		if path := strings.TrimSpace(body.Path); path != "" {
			p, err = project.Init(path, body.Name, opts)
		} else {
			name := strings.TrimSpace(body.Name)
			if name == "" {
				writeError(w, http.StatusBadRequest, "name is required to create a named project (or pass path)")
				return
			}
			p, err = project.CreateNamed(name, opts)
		}
		if err != nil {
			writeProjectError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, p.Info())
	default:
		writeError(w, http.StatusMethodNotAllowed, "GET or POST required")
	}
}

func handleProjectTimelineCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path    string  `json:"path"`
		Project string  `json:"project"`
		ID      string  `json:"id"`
		Title   string  `json:"title"`
		Width   int     `json:"width"`
		Height  int     `json:"height"`
		FPS     float64 `json:"fps"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	ref := strings.TrimSpace(body.Path)
	if ref == "" {
		ref = strings.TrimSpace(body.Project)
	}
	if ref == "" || strings.TrimSpace(body.ID) == "" {
		writeError(w, http.StatusBadRequest, "path (or project) and id are required")
		return
	}
	info, err := project.CreateTimeline(ref, body.ID, body.Title, project.CreateOptions{Width: body.Width, Height: body.Height, FPS: body.FPS})
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "timeline": info})
}

func handleProjectTimelineDuplicate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path    string `json:"path"`
		Project string `json:"project"`
		From    string `json:"from"`
		To      string `json:"to"`
		Title   string `json:"title"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	ref := strings.TrimSpace(body.Path)
	if ref == "" {
		ref = strings.TrimSpace(body.Project)
	}
	if ref == "" || strings.TrimSpace(body.From) == "" || strings.TrimSpace(body.To) == "" {
		writeError(w, http.StatusBadRequest, "path (or project), from and to are required")
		return
	}
	info, err := project.DuplicateTimeline(ref, body.From, body.To, body.Title)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "timeline": info})
}

func handleProjectTimelineRename(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path    string `json:"path"`
		Project string `json:"project"`
		ID      string `json:"id"`
		Title   string `json:"title"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	ref := strings.TrimSpace(body.Path)
	if ref == "" {
		ref = strings.TrimSpace(body.Project)
	}
	if ref == "" || strings.TrimSpace(body.ID) == "" {
		writeError(w, http.StatusBadRequest, "path (or project) and id are required")
		return
	}
	info, err := project.RenameTimeline(ref, body.ID, body.Title)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "timeline": info})
}

func handleProjectTimelineRemove(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path    string `json:"path"`
		Project string `json:"project"`
		ID      string `json:"id"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	ref := strings.TrimSpace(body.Path)
	if ref == "" {
		ref = strings.TrimSpace(body.Project)
	}
	if ref == "" || strings.TrimSpace(body.ID) == "" {
		writeError(w, http.StatusBadRequest, "path (or project) and id are required")
		return
	}
	info, err := project.RemoveTimeline(ref, body.ID)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func handleProjectDefault(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path    string `json:"path"`
		Project string `json:"project"`
		ID      string `json:"id"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	ref := strings.TrimSpace(body.Path)
	if ref == "" {
		ref = strings.TrimSpace(body.Project)
	}
	if ref == "" || strings.TrimSpace(body.ID) == "" {
		writeError(w, http.StatusBadRequest, "path (or project) and id are required")
		return
	}
	info, err := project.SetDefault(ref, body.ID)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func handleProjectResources(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		path = strings.TrimSpace(r.URL.Query().Get("project"))
	}
	if path == "" {
		path = strings.TrimSpace(r.URL.Query().Get("name"))
	}
	if path == "" {
		writeError(w, http.StatusBadRequest, "path or name query parameter is required")
		return
	}
	res, err := project.ListResources(path)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
