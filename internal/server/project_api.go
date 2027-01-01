package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/story"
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
	m.HandleFunc("/api/project/story/create", handleProjectStoryCreate)
	m.HandleFunc("/api/project/story/rename", handleProjectStoryRename)
	m.HandleFunc("/api/project/story/remove", handleProjectStoryRemove)
	m.HandleFunc("/api/project/resources", handleProjectResources)
	m.HandleFunc("/api/project/media", handleProjectMedia)
}

// handleProjectMedia manages project media (kind=project content records,
// referenced from clips as asset:<id> without entering the library index).
//
//	GET  /api/project/media?project=<name|id>          list project media
//	POST /api/project/media                            multipart upload (field "project" + file parts)
//	POST /api/project/media {"project","path"|"paths"}         import local files (JSON)
//	POST /api/project/media {"project","action":"replace","from","to"}
//	POST /api/project/media {"project","action":"remove","id"}
func handleProjectMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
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
		items, lerr := p.ListMedia()
		if lerr != nil {
			writeError(w, http.StatusInternalServerError, lerr.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "project": p.ID(), "count": len(items), "media": items})
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "GET or POST required")
		return
	}
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType == "multipart/form-data" {
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			writeError(w, http.StatusBadRequest, "invalid multipart body: "+err.Error())
			return
		}
		ref := strings.TrimSpace(r.FormValue("project"))
		if ref == "" {
			ref = strings.TrimSpace(r.FormValue("name"))
		}
		p, ok := resolveProjectBody(w, ref)
		if !ok {
			return
		}
		imported := make([]assets.Asset, 0)
		if r.MultipartForm != nil {
			for _, fhs := range r.MultipartForm.File {
				for _, fh := range fhs {
					f, ferr := fh.Open()
					if ferr != nil {
						writeError(w, http.StatusBadRequest, "read upload: "+ferr.Error())
						return
					}
					asset, ierr := p.ImportMediaReader(f, fh.Filename, fh.Header.Get("Content-Type"))
					_ = f.Close()
					if ierr != nil {
						writeError(w, http.StatusInternalServerError, ierr.Error())
						return
					}
					imported = append(imported, asset)
				}
			}
		}
		if len(imported) == 0 {
			writeError(w, http.StatusBadRequest, "no file part: send multipart files with a filename")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "project": p.ID(), "count": len(imported), "asset": imported[0], "imported": imported})
		return
	}
	if mediaType != "application/json" {
		writeError(w, http.StatusBadRequest, "send multipart/form-data (project + files) or application/json")
		return
	}
	var body struct {
		Project string   `json:"project"`
		Action  string   `json:"action"`
		Path    string   `json:"path"`
		Paths   []string `json:"paths"`
		Mime    string   `json:"mime"`
		ID      string   `json:"id"`
		From    string   `json:"from"`
		To      string   `json:"to"`
		Old     string   `json:"old"`
		New     string   `json:"new"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	p, ok := resolveProjectBody(w, body.Project)
	if !ok {
		return
	}
	action := strings.ToLower(strings.TrimSpace(body.Action))
	switch action {
	case "", "add", "import":
		paths := append([]string{}, body.Paths...)
		if strings.TrimSpace(body.Path) != "" {
			paths = append(paths, body.Path)
		}
		if len(paths) == 0 {
			writeError(w, http.StatusBadRequest, "path or paths is required")
			return
		}
		imported := make([]assets.Asset, 0, len(paths))
		for _, path := range paths {
			asset, ierr := p.ImportMediaPath(path, body.Mime)
			if ierr != nil {
				writeProjectError(w, ierr)
				return
			}
			imported = append(imported, asset)
		}
		writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "project": p.ID(), "count": len(imported), "asset": imported[0], "imported": imported})
	case "remove", "rm", "delete":
		if strings.TrimSpace(body.ID) == "" {
			writeError(w, http.StatusBadRequest, "id is required")
			return
		}
		deleted, derr := p.RemoveMedia(body.ID)
		if derr != nil {
			writeProjectError(w, derr)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": body.ID, "deleted": deleted})
	case "replace":
		from := strings.TrimSpace(body.From)
		if from == "" {
			from = strings.TrimSpace(body.Old)
		}
		to := strings.TrimSpace(body.To)
		if to == "" {
			to = strings.TrimSpace(body.New)
		}
		res, rerr := p.ReplaceMedia(from, to)
		if rerr != nil {
			writeProjectError(w, rerr)
			return
		}
		writeJSON(w, http.StatusOK, res)
	default:
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown media action %q (add|remove|replace)", action))
	}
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
		Story   string  `json:"story"`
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
	opts := project.CreateOptions{Width: body.Width, Height: body.Height, FPS: body.FPS}
	if sref := strings.TrimSpace(body.Story); sref != "" {
		ref, rerr := p.Story(sref)
		if rerr != nil {
			writeProjectError(w, rerr)
			return
		}
		opts.StoryID = ref.Entry.ID
		if doc, lerr := story.LoadFile(ref.SourcePath); lerr == nil {
			opts.StoryRevision = doc.Revision
		}
	}
	info, err := project.CreateTimeline(p.Root, body.Name, opts)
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

func handleProjectStoryCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Project    string `json:"project"`
		ID         string `json:"id"`
		Name       string `json:"name"`
		Form       string `json:"form"`
		Expression string `json:"expression"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	p, ok := resolveProjectBody(w, body.Project)
	if !ok {
		return
	}
	if strings.TrimSpace(body.ID) != "" {
		writeError(w, http.StatusBadRequest, "story id is generated automatically; pass name/form instead")
		return
	}
	form := strings.ToLower(strings.TrimSpace(body.Form))
	if form == "" {
		form = story.FormScript
	}
	if !story.FormValid(form) {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown form %q (want script|novel|storyboard)", body.Form))
		return
	}
	name := strings.TrimSpace(body.Name)
	expression := strings.TrimSpace(body.Expression)
	info, err := project.CreateStory(p.Root, name, func(scriptPath string) error {
		docName := name
		if docName == "" {
			docName = filepath.Base(filepath.Dir(scriptPath))
		}
		doc := story.New(docName, form)
		doc.Expression = expression
		return story.SaveFile(scriptPath, doc)
	})
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "story": info})
}

func handleProjectStoryRename(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Project string `json:"project"`
		ID      string `json:"id"`
		Story   string `json:"story"`
		Name    string `json:"name"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	p, ok := resolveProjectBody(w, body.Project)
	if !ok {
		return
	}
	ref := strings.TrimSpace(body.ID)
	if ref == "" {
		ref = strings.TrimSpace(body.Story)
	}
	if ref == "" {
		writeError(w, http.StatusBadRequest, "id (or story) is required")
		return
	}
	info, err := project.RenameStory(p.Root, ref, body.Name)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "story": info})
}

func handleProjectStoryRemove(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Project string `json:"project"`
		ID      string `json:"id"`
		Story   string `json:"story"`
	}
	if !decodeProjectBody(w, r, &body) {
		return
	}
	p, ok := resolveProjectBody(w, body.Project)
	if !ok {
		return
	}
	ref := strings.TrimSpace(body.ID)
	if ref == "" {
		ref = strings.TrimSpace(body.Story)
	}
	if ref == "" {
		writeError(w, http.StatusBadRequest, "id (or story) is required")
		return
	}
	if err := project.RemoveStory(p.Root, ref); err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "removed": ref})
}
