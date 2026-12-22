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

func handleProject(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		path := strings.TrimSpace(r.URL.Query().Get("path"))
		if path == "" {
			writeError(w, http.StatusBadRequest, "path query parameter is required (project folder or vivat.project.json)")
			return
		}
		info, err := project.List(path)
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
		if strings.TrimSpace(body.Path) == "" {
			writeError(w, http.StatusBadRequest, "path is required")
			return
		}
		p, err := project.Init(body.Path, body.Name, project.CreateOptions{Width: body.Width, Height: body.Height, FPS: body.FPS})
		if err != nil {
			writeProjectError(w, err)
			return
		}
		info := p.Info()
		writeJSON(w, http.StatusCreated, info)
	default:
		writeError(w, http.StatusMethodNotAllowed, "GET or POST required")
	}
}

func handleProjectTimelineCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path   string  `json:"path"`
		ID     string  `json:"id"`
		Title  string  `json:"title"`
		Width  int     `json:"width"`
		Height int     `json:"height"`
		FPS    float64 `json:"fps"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Path) == "" || strings.TrimSpace(body.ID) == "" {
		writeError(w, http.StatusBadRequest, "path and id are required")
		return
	}
	info, err := project.CreateTimeline(body.Path, body.ID, body.Title, project.CreateOptions{Width: body.Width, Height: body.Height, FPS: body.FPS})
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "timeline": info})
}

func handleProjectTimelineDuplicate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path  string `json:"path"`
		From  string `json:"from"`
		To    string `json:"to"`
		Title string `json:"title"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Path) == "" || strings.TrimSpace(body.From) == "" || strings.TrimSpace(body.To) == "" {
		writeError(w, http.StatusBadRequest, "path, from and to are required")
		return
	}
	info, err := project.DuplicateTimeline(body.Path, body.From, body.To, body.Title)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "timeline": info})
}

func handleProjectTimelineRename(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path  string `json:"path"`
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Path) == "" || strings.TrimSpace(body.ID) == "" {
		writeError(w, http.StatusBadRequest, "path and id are required")
		return
	}
	info, err := project.RenameTimeline(body.Path, body.ID, body.Title)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "timeline": info})
}

func handleProjectTimelineRemove(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
		ID   string `json:"id"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Path) == "" || strings.TrimSpace(body.ID) == "" {
		writeError(w, http.StatusBadRequest, "path and id are required")
		return
	}
	info, err := project.RemoveTimeline(body.Path, body.ID)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func handleProjectDefault(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
		ID   string `json:"id"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Path) == "" || strings.TrimSpace(body.ID) == "" {
		writeError(w, http.StatusBadRequest, "path and id are required")
		return
	}
	info, err := project.SetDefault(body.Path, body.ID)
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
		writeError(w, http.StatusBadRequest, "path query parameter is required")
		return
	}
	res, err := project.ListResources(path)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
