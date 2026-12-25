package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/vivat-ai/vivat/internal/project"
)

// projectRoutes registers the Project container APIs. Projects live in the
// named project store and are addressed by project name/id; per-timeline
// document operations stay on /api/timeline/*.
func (s *Server) projectRoutes() {
	m := s.mux
	m.HandleFunc("/api/project", handleProject)
	m.HandleFunc("/api/projects", handleProjects)
	m.HandleFunc("/api/project/rename", handleProjectRename)
	m.HandleFunc("/api/project/timeline/create", handleProjectTimelineCreate)
	m.HandleFunc("/api/project/timeline/duplicate", handleProjectTimelineDuplicate)
	m.HandleFunc("/api/project/timeline/rename", handleProjectTimelineRename)
	m.HandleFunc("/api/project/timeline/remove", handleProjectTimelineRemove)
	m.HandleFunc("/api/project/timeline/move", handleProjectTimelineMove)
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

func resolveProjectBody(w http.ResponseWriter, bodyProject string) (*project.Project, bool) {
	ref := strings.TrimSpace(bodyProject)
	if ref == "" {
		writeError(w, http.StatusBadRequest, "project is required (project name or id)")
		return nil, false
	}
	p, err := project.ResolveStoredProject(ref)
	if err != nil {
		writeProjectError(w, err)
		return nil, false
	}
	return p, true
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
		ref := strings.TrimSpace(q.Get("name"))
		if ref == "" {
			ref = strings.TrimSpace(q.Get("id"))
		}
		if ref == "" {
			writeError(w, http.StatusBadRequest, "name or id query parameter is required")
			return
		}
		p, err := project.ResolveStoredProject(ref)
		if err != nil {
			writeProjectError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, p.Info())
	case http.MethodPost:
		var body struct {
			Name   string  `json:"name"`
			Width  int     `json:"width"`
			Height int     `json:"height"`
			FPS    float64 `json:"fps"`
		}
		if !decodeProjectBody(w, r, &body) {
			return
		}
		if strings.TrimSpace(body.Name) == "" {
			writeError(w, http.StatusBadRequest, "name is required")
			return
		}
		p, err := project.CreateNamed(body.Name, project.CreateOptions{Width: body.Width, Height: body.Height, FPS: body.FPS})
		if err != nil {
			writeProjectError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, p.Info())
	default:
		writeError(w, http.StatusMethodNotAllowed, "GET or POST required")
	}
}

func handleProjectRename(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Project string `json:"project"`
		Name    string `json:"name"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	p, ok := resolveProjectBody(w, body.Project)
	if !ok {
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required (the new project name)")
		return
	}
	info, err := project.RenameProject(p.Root, body.Name)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func handleProjectTimelineCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Project string  `json:"project"`
		ID      string  `json:"id"`
		Name    string  `json:"name"`
		Width   int     `json:"width"`
		Height  int     `json:"height"`
		FPS     float64 `json:"fps"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	p, ok := resolveProjectBody(w, body.Project)
	if !ok {
		return
	}
	if strings.TrimSpace(body.ID) != "" {
		writeError(w, http.StatusBadRequest, "timeline id is generated automatically; pass name and optional size instead")
		return
	}
	info, err := project.CreateTimeline(p.Root, body.Name, project.CreateOptions{Width: body.Width, Height: body.Height, FPS: body.FPS})
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "timeline": info})
}

func handleProjectTimelineDuplicate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Project string `json:"project"`
		From    string `json:"from"`
		To      string `json:"to"`
		Name    string `json:"name"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	p, ok := resolveProjectBody(w, body.Project)
	if !ok {
		return
	}
	if strings.TrimSpace(body.To) != "" {
		writeError(w, http.StatusBadRequest, "timeline id is generated automatically; pass from (id or unique name) and optional name")
		return
	}
	if strings.TrimSpace(body.From) == "" {
		writeError(w, http.StatusBadRequest, "from is required (timeline id or unique name)")
		return
	}
	info, err := project.DuplicateTimeline(p.Root, body.From, body.Name)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "timeline": info})
}

func handleProjectTimelineRename(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Project string `json:"project"`
		ID      string `json:"id"`
		Name    string `json:"name"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	p, ok := resolveProjectBody(w, body.Project)
	if !ok {
		return
	}
	if strings.TrimSpace(body.ID) == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}
	info, err := project.RenameTimeline(p.Root, body.ID, body.Name)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "timeline": info})
}

func handleProjectTimelineRemove(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Project string `json:"project"`
		ID      string `json:"id"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	p, ok := resolveProjectBody(w, body.Project)
	if !ok {
		return
	}
	if strings.TrimSpace(body.ID) == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}
	info, err := project.RemoveTimeline(p.Root, body.ID)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func handleProjectTimelineMove(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Project string `json:"project"`
		ID      string `json:"id"`
		To      *int   `json:"to"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	p, ok := resolveProjectBody(w, body.Project)
	if !ok {
		return
	}
	if strings.TrimSpace(body.ID) == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}
	if body.To == nil {
		writeError(w, http.StatusBadRequest, "to is required (0-based position; 0 makes it the default)")
		return
	}
	info, err := project.MoveTimeline(p.Root, body.ID, *body.To)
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
	ref := strings.TrimSpace(r.URL.Query().Get("project"))
	if ref == "" {
		ref = strings.TrimSpace(r.URL.Query().Get("name"))
	}
	if ref == "" {
		writeError(w, http.StatusBadRequest, "project query parameter is required")
		return
	}
	p, err := project.ResolveStoredProject(ref)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	res, err := project.ListResources(p.Root)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
