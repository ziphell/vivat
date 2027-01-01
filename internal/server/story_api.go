package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/story"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// storyAPIMaxBody bounds a story POST body. Ops batches for big documents can
// be large, but not unbounded: requests beyond this are refused.
const storyAPIMaxBody = 16 << 20

// decodeStoryBody decodes a JSON request body with a size limit.
func decodeStoryBody(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, storyAPIMaxBody)).Decode(v)
}

// storyRoutes registers the /api/story/* endpoints backing a future WebUI
// story page (and scriptable HTTP clients). Handlers wrap the same
// internal/story package the CLI and MCP tool use; every handler takes the
// story path (a directory holding script.xml, or the file itself).
func (s *Server) storyRoutes() {
	m := s.mux
	m.HandleFunc("/api/story/doc", handleStoryDocAPI)
	m.HandleFunc("/api/story/source", handleStorySourceAPI)
	m.HandleFunc("/api/story/create", handleStoryCreateAPI)
	m.HandleFunc("/api/story/apply", handleStoryApplyAPI)
	m.HandleFunc("/api/story/check", handleStoryCheckAPI)
	m.HandleFunc("/api/story/simulate", handleStorySimulateAPI)
	m.HandleFunc("/api/story/pov", handleStoryPOVAPI)
	m.HandleFunc("/api/story/outline", handleStoryOutlineAPI)
	m.HandleFunc("/api/story/read", handleStoryReadAPI)
	m.HandleFunc("/api/story/grep", handleStoryGrepAPI)
	m.HandleFunc("/api/story/refs", handleStoryRefsAPI)
	m.HandleFunc("/api/story/export", handleStoryExportAPI)
	m.HandleFunc("/api/story/to-timeline", handleStoryToTimelineAPI)
	m.HandleFunc("/api/story/reproject", handleStoryReprojectAPI)
	m.HandleFunc("/api/story/instantiate", handleStoryInstantiateAPI)
	m.HandleFunc("/api/story/devices", handleStoryDevicesAPI)
	m.HandleFunc("/api/story/device", handleStoryDeviceAPI)
	m.HandleFunc("/api/story/kernel", handleStoryKernelShowAPI)
	m.HandleFunc("/api/story/kernel/check", handleStoryKernelCheckAPI)
	m.HandleFunc("/api/story/kernel/create", handleStoryKernelCreateAPI)
	m.HandleFunc("/api/story/kernel/apply", handleStoryKernelApplyAPI)
	m.HandleFunc("/api/story/shots", handleStoryShotsAPI)
	m.HandleFunc("/api/story/shots/create", handleStoryShotsCreateAPI)
	m.HandleFunc("/api/story/shots/apply", handleStoryShotsApplyAPI)
	m.HandleFunc("/api/story/shots/check", handleStoryShotsCheckAPI)
	m.HandleFunc("/api/story/shots/produce", s.handleStoryShotsProduceAPI)
}

// decodeStoryOpsAny converts decoded JSON (array, {"ops":[...]}, a single op
// object, or a JSON string of any of those) into story ops.
func decodeStoryOpsAny(v any) ([]story.Op, error) {
	switch t := v.(type) {
	case nil:
		return nil, errors.New("ops is required")
	case string:
		var parsed any
		if err := json.Unmarshal([]byte(t), &parsed); err != nil {
			return nil, fmt.Errorf("parse ops: %w", err)
		}
		return decodeStoryOpsAny(parsed)
	case []any:
		out := make([]story.Op, 0, len(t))
		for i, item := range t {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("ops[%d] must be an object", i)
			}
			out = append(out, story.Op(m))
		}
		return out, nil
	case map[string]any:
		if inner, ok := t["ops"].([]any); ok {
			return decodeStoryOpsAny(inner)
		}
		if _, ok := t["op"].(string); ok {
			return []story.Op{story.Op(t)}, nil
		}
		return nil, errors.New(`ops: expected an array of operations, {"ops":[...]}, or an object with "op"`)
	}
	return nil, errors.New("ops: expected an array, object, or JSON string")
}

func storyAPIResolve(path string) (string, string, error) {
	return story.ResolveSource(path)
}

func writeStoryConflict(w http.ResponseWriter, file string, current, expected int) {
	writeJSON(w, http.StatusConflict, map[string]any{
		"error":            fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, current, expected),
		"path":             file,
		"revision":         current,
		"expectedRevision": expected,
	})
}

func handleStoryDocAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeError(w, http.StatusBadRequest, "path query parameter is required (story directory or script.xml)")
		return
	}
	file, _, err := storyAPIResolve(path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	doc, err := story.LoadFile(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": file, "counts": doc.Counts(), "document": doc})
}

func handleStorySourceAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeError(w, http.StatusBadRequest, "path query parameter is required (story directory or script.xml)")
		return
	}
	file, _, err := storyAPIResolve(path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	doc, err := story.LoadFile(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": file, "revision": doc.Revision, "source": string(raw)})
}

func handleStoryCreateAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var body struct {
		Path       string `json:"path"`
		Project    string `json:"project"`
		Name       string `json:"name"`
		Form       string `json:"form"`
		Expression string `json:"expression"`
		Force      bool   `json:"force"`
	}
	if err := decodeStoryBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	if projectRef := strings.TrimSpace(body.Project); projectRef != "" {
		if strings.TrimSpace(body.Path) != "" {
			writeError(w, http.StatusBadRequest, "project story create takes project (+ name/form) without path")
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
		p, perr := project.ResolveStoredProject(projectRef)
		if perr != nil {
			writeProjectError(w, perr)
			return
		}
		name := strings.TrimSpace(body.Name)
		expr := strings.TrimSpace(body.Expression)
		info, cerr := project.CreateStory(p.Root, name, func(scriptPath string) error {
			docName := name
			if docName == "" {
				docName = filepath.Base(filepath.Dir(scriptPath))
			}
			doc := story.New(docName, form)
			doc.Expression = expr
			return story.SaveFile(scriptPath, doc)
		})
		if cerr != nil {
			writeProjectError(w, cerr)
			return
		}
		doc, _ := story.LoadFile(info.Path)
		rev := 0
		if doc != nil {
			rev = doc.Revision
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"ok": true, "project": p.Manifest.Name, "story": info, "storyId": info.ID,
			"path": info.Path, "name": name, "form": form, "revision": rev,
		})
		return
	}
	path := strings.TrimSpace(body.Path)
	if path == "" {
		writeError(w, http.StatusBadRequest, "path or project is required")
		return
	}
	file, err := story.ResolveCreatePath(path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, serr := os.Stat(file); serr == nil && !body.Force {
		writeError(w, http.StatusConflict, fmt.Sprintf("%s already exists (use force=true to overwrite)", file))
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
	if name == "" {
		name = storyDefaultDocName(file)
	}
	doc := story.New(name, form)
	if err := story.SaveFile(file, doc); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": file, "name": doc.Name, "form": doc.Form, "revision": doc.Revision})
}

func storyDefaultDocName(file string) string {
	if strings.EqualFold(filepath.Base(file), story.DefaultSourceFile) {
		if dir := filepath.Base(filepath.Dir(file)); dir != "" && dir != "." {
			return dir
		}
	}
	return strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
}

func handleStoryApplyAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var body struct {
		Path             string          `json:"path"`
		Ops              json.RawMessage `json:"ops"`
		ExpectedRevision *int            `json:"expected_revision"`
		DryRun           bool            `json:"dry_run"`
	}
	if err := decodeStoryBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	path := strings.TrimSpace(body.Path)
	if path == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	file, _, rerr := storyAPIResolve(path)
	if rerr != nil {
		writeError(w, http.StatusBadRequest, rerr.Error())
		return
	}
	doc, err := story.LoadFile(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.ExpectedRevision != nil && doc.Revision != *body.ExpectedRevision {
		writeStoryConflict(w, file, doc.Revision, *body.ExpectedRevision)
		return
	}
	var raw any
	if len(body.Ops) > 0 {
		if err := json.Unmarshal(body.Ops, &raw); err != nil {
			writeError(w, http.StatusBadRequest, "invalid ops: "+err.Error())
			return
		}
	}
	ops, err := decodeStoryOpsAny(raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	next, notes, err := story.Apply(doc, ops)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	written := false
	if !body.DryRun {
		if err := story.SaveFile(file, next); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		written = true
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "path": file, "applied": len(ops), "notes": notes,
		"previousRevision": doc.Revision, "revision": next.Revision,
		"dryRun": body.DryRun, "written": written, "createdIds": story.CreatedIDsBetween(doc, next),
	})
}

func handleStoryCheckAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeError(w, http.StatusBadRequest, "path query parameter is required (story directory or script.xml)")
		return
	}
	scenesParam := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("runtime_scenes")))
	report := story.CheckFileWithOptions(path, story.CheckOptions{RuntimeScenes: scenesParam == "1" || scenesParam == "true"})
	writeJSON(w, http.StatusOK, report)
}

func handleStorySimulateAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeError(w, http.StatusBadRequest, "path query parameter is required (story directory or script.xml)")
		return
	}
	file, _, rerr := storyAPIResolve(path)
	if rerr != nil {
		writeError(w, http.StatusBadRequest, rerr.Error())
		return
	}
	doc, err := story.LoadFile(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	report := story.Simulate(doc)
	errs, warns := report.IssueCounts()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": report.OK, "path": file, "name": report.Name, "revision": report.Revision,
		"flags": report.Flags, "beats": report.Beats, "reachable": report.Reachable, "unreachable": report.Unreachable,
		"initial": report.Initial, "final": report.Final, "errors": errs, "warnings": warns,
		"issues": report.Issues, "steps": report.Steps,
	})
}

func handleStoryPOVAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	q := r.URL.Query()
	path := strings.TrimSpace(q.Get("path"))
	sceneID := strings.TrimSpace(q.Get("scene"))
	if path == "" || sceneID == "" {
		writeError(w, http.StatusBadRequest, "path and scene query parameters are required")
		return
	}
	file, _, rerr := storyAPIResolve(path)
	if rerr != nil {
		writeError(w, http.StatusBadRequest, rerr.Error())
		return
	}
	doc, err := story.LoadFile(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	pctx, err := story.BuildPOVContext(doc, sceneID, q.Get("character"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": file, "scene": pctx.Scene, "character": pctx.Character, "context": pctx})
}

// storyNavDoc loads the document for the read-only navigation endpoints.
func storyNavDoc(w http.ResponseWriter, r *http.Request) (*story.Document, string, bool) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return nil, "", false
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeError(w, http.StatusBadRequest, "path query parameter is required (story directory or script.xml)")
		return nil, "", false
	}
	file, _, rerr := storyAPIResolve(path)
	if rerr != nil {
		writeError(w, http.StatusBadRequest, rerr.Error())
		return nil, "", false
	}
	doc, err := story.LoadFile(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return nil, "", false
	}
	return doc, file, true
}

func handleStoryOutlineAPI(w http.ResponseWriter, r *http.Request) {
	doc, file, ok := storyNavDoc(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	opts := story.OutlineOptions{Depth: q.Get("depth"), Scene: q.Get("scene")}
	if v, err := strconv.Atoi(q.Get("from")); err == nil {
		opts.From = v
	}
	if v, err := strconv.Atoi(q.Get("limit")); err == nil {
		opts.Limit = v
	}
	res, err := story.BuildOutline(doc, opts)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": file, "outline": res})
}

func handleStoryReadAPI(w http.ResponseWriter, r *http.Request) {
	doc, file, ok := storyNavDoc(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "id query parameter is required")
		return
	}
	res, err := story.Read(doc, id)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": file, "result": res})
}

func handleStoryGrepAPI(w http.ResponseWriter, r *http.Request) {
	doc, file, ok := storyNavDoc(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	pattern := strings.TrimSpace(q.Get("pattern"))
	if pattern == "" {
		writeError(w, http.StatusBadRequest, "pattern query parameter is required")
		return
	}
	opts := story.GrepOptions{Pattern: pattern, Scene: q.Get("scene"), What: q.Get("what")}
	if v, err := strconv.Atoi(q.Get("limit")); err == nil {
		opts.Limit = v
	}
	switch strings.ToLower(q.Get("case_sensitive")) {
	case "1", "true", "yes":
		opts.CaseSensitive = true
	}
	res, err := story.Grep(doc, opts)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": file, "result": res})
}

func handleStoryRefsAPI(w http.ResponseWriter, r *http.Request) {
	doc, file, ok := storyNavDoc(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "id query parameter is required")
		return
	}
	res, err := story.BuildRefs(doc, id)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": file, "result": res})
}

func handleStoryExportAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	q := r.URL.Query()
	path := strings.TrimSpace(q.Get("path"))
	if path == "" {
		writeError(w, http.StatusBadRequest, "path query parameter is required")
		return
	}
	file, _, rerr := storyAPIResolve(path)
	if rerr != nil {
		writeError(w, http.StatusBadRequest, rerr.Error())
		return
	}
	doc, err := story.LoadFile(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	form := strings.ToLower(strings.TrimSpace(q.Get("form")))
	if form == "" {
		form = doc.FormOrDefault()
	}
	text, err := story.Export(doc, form)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": file, "form": form, "content": text})
}

func handleStoryToTimelineAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var body struct {
		Path        string  `json:"path"`
		Out         string  `json:"out"`
		Project     string  `json:"project"`
		Story       string  `json:"story"`
		StoryID     string  `json:"story_id"`
		Name        string  `json:"name"`
		Width       int     `json:"width"`
		Height      int     `json:"height"`
		FPS         float64 `json:"fps"`
		ShotSeconds float64 `json:"shot_seconds"`
		Refs        string  `json:"refs"`
		Force       bool    `json:"force"`
	}
	if err := decodeStoryBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	pRef := strings.TrimSpace(body.Project)
	sRef := strings.TrimSpace(body.Story)
	if sRef == "" {
		sRef = strings.TrimSpace(body.StoryID)
	}
	if pRef != "" || sRef != "" {
		if pRef == "" || sRef == "" {
			writeError(w, http.StatusBadRequest, "project and story (or story_id) must be given together")
			return
		}
		if strings.TrimSpace(body.Path) != "" || strings.TrimSpace(body.Out) != "" {
			writeError(w, http.StatusBadRequest, "project story to-timeline takes project + story without path/out")
			return
		}
		p, perr := project.ResolveStoredProject(pRef)
		if perr != nil {
			writeProjectError(w, perr)
			return
		}
		ref, rerr := p.Story(sRef)
		if rerr != nil {
			writeProjectError(w, rerr)
			return
		}
		doc, lerr := story.LoadFile(ref.SourcePath)
		if lerr != nil {
			writeError(w, http.StatusBadRequest, lerr.Error())
			return
		}
		tlName := strings.TrimSpace(body.Name)
		if tlName == "" {
			tlName = ref.Entry.Name
		}
		info, cerr := project.CreateTimeline(p.Root, tlName, project.CreateOptions{
			Width: body.Width, Height: body.Height, FPS: body.FPS,
			StoryID: ref.Entry.ID, StoryRevision: doc.Revision,
		})
		if cerr != nil {
			writeProjectError(w, cerr)
			return
		}
		if _, werr := timeline.WriteRuntimeFile(info.Dir); werr != nil {
			_, _ = project.RemoveTimeline(p.Root, info.ID)
			writeError(w, http.StatusInternalServerError, werr.Error())
			return
		}
		res, perr2 := story.ProjectToTimeline(doc, info.Dir, story.ToTimelineOptions{
			Width: body.Width, Height: body.Height, FPS: body.FPS, DefaultShotSeconds: body.ShotSeconds,
			Force: true, BaseDir: filepath.Dir(ref.SourcePath), Refs: body.Refs,
		})
		if perr2 != nil {
			_, _ = project.RemoveTimeline(p.Root, info.ID)
			writeError(w, http.StatusBadRequest, perr2.Error())
			return
		}
		if fresh, lerr := project.Load(p.Root); lerr == nil {
			for _, tli := range fresh.Info().Timelines {
				if tli.ID == info.ID {
					info = tli
					break
				}
			}
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"ok": true, "project": p.Manifest.Name, "storyId": ref.Entry.ID, "story": ref.Entry.Name,
			"path": ref.SourcePath, "timeline": info, "timelineId": info.ID, "out": res.Path, "result": res,
		})
		return
	}
	path := strings.TrimSpace(body.Path)
	out := strings.TrimSpace(body.Out)
	if path == "" || out == "" {
		writeError(w, http.StatusBadRequest, "path and out are required (or project + story)")
		return
	}
	file, _, rerr := storyAPIResolve(path)
	if rerr != nil {
		writeError(w, http.StatusBadRequest, rerr.Error())
		return
	}
	doc, err := story.LoadFile(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := story.ProjectToTimeline(doc, out, story.ToTimelineOptions{
		Width: body.Width, Height: body.Height, FPS: body.FPS, DefaultShotSeconds: body.ShotSeconds,
		Force: body.Force, BaseDir: storyDirOf(file), Refs: body.Refs,
	})
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "already exists") {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": file, "out": res.Path, "result": res})
}

func storyDirOf(file string) string { return filepath.Dir(file) }

func handleStoryDevicesAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	cat := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("category")))
	all := story.Devices()
	list := make([]story.Device, 0, len(all))
	for _, d := range all {
		if cat != "" && d.Category != cat {
			continue
		}
		list = append(list, d)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "category": cat, "count": len(list), "devices": list})
}

func handleStoryDeviceAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	q := r.URL.Query()
	id := strings.TrimSpace(q.Get("id"))
	if id == "" {
		id = strings.TrimSpace(q.Get("device"))
	}
	if id == "" {
		writeError(w, http.StatusBadRequest, "id query parameter is required")
		return
	}
	dev, ok := story.DeviceByID(id)
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Sprintf("unknown device %q (see /api/story/devices)", id))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "device": dev})
}

func handleStoryKernelShowAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeError(w, http.StatusBadRequest, "path query parameter is required (kernel directory or ip.xml)")
		return
	}
	file, _, rerr := story.ResolveKernelSource(path)
	if rerr != nil {
		writeError(w, http.StatusBadRequest, rerr.Error())
		return
	}
	k, err := story.LoadKernelFile(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": file, "counts": k.Counts(), "kernel": k})
}

func handleStoryKernelCheckAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeError(w, http.StatusBadRequest, "path query parameter is required (kernel directory or ip.xml)")
		return
	}
	report := story.CheckKernelFile(path)
	writeJSON(w, http.StatusOK, report)
}

func handleStoryKernelCreateAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var body struct {
		Path  string `json:"path"`
		Name  string `json:"name"`
		Force bool   `json:"force"`
	}
	if err := decodeStoryBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	path := strings.TrimSpace(body.Path)
	if path == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	file, err := story.ResolveKernelCreatePath(path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, serr := os.Stat(file); serr == nil && !body.Force {
		writeError(w, http.StatusConflict, fmt.Sprintf("%s already exists (use force=true to overwrite)", file))
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = storyDefaultKernelName(file)
	}
	k := story.NewKernel(name)
	if err := story.SaveKernelFile(file, k); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": file, "name": k.Name, "revision": k.Revision})
}

func storyDefaultKernelName(file string) string {
	if strings.EqualFold(filepath.Base(file), story.DefaultKernelFile) {
		if dir := filepath.Base(filepath.Dir(file)); dir != "" && dir != "." {
			return dir
		}
	}
	return strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
}

func handleStoryKernelApplyAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var body struct {
		Path             string          `json:"path"`
		Ops              json.RawMessage `json:"ops"`
		ExpectedRevision *int            `json:"expected_revision"`
		DryRun           bool            `json:"dry_run"`
	}
	if err := decodeStoryBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	path := strings.TrimSpace(body.Path)
	if path == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	file, _, rerr := story.ResolveKernelSource(path)
	if rerr != nil {
		writeError(w, http.StatusBadRequest, rerr.Error())
		return
	}
	k, err := story.LoadKernelFile(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.ExpectedRevision != nil && k.Revision != *body.ExpectedRevision {
		writeStoryConflict(w, file, k.Revision, *body.ExpectedRevision)
		return
	}
	var raw any
	if len(body.Ops) > 0 {
		if err := json.Unmarshal(body.Ops, &raw); err != nil {
			writeError(w, http.StatusBadRequest, "invalid ops: "+err.Error())
			return
		}
	}
	ops, err := decodeStoryOpsAny(raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	next, notes, err := story.ApplyKernel(k, ops)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	written := false
	if !body.DryRun {
		if err := story.SaveKernelFile(file, next); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		written = true
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "path": file, "applied": len(ops), "notes": notes,
		"previousRevision": k.Revision, "revision": next.Revision,
		"dryRun": body.DryRun, "written": written, "createdIds": story.CreatedKernelIDsBetween(k, next),
	})
}

func handleStoryInstantiateAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var body struct {
		Path             string         `json:"path"`
		Scene            string         `json:"scene"`
		Device           string         `json:"device"`
		Params           map[string]any `json:"params"`
		ExpectedRevision *int           `json:"expected_revision"`
		DryRun           bool           `json:"dry_run"`
	}
	if err := decodeStoryBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	path := strings.TrimSpace(body.Path)
	sceneID := strings.TrimSpace(body.Scene)
	device := strings.TrimSpace(body.Device)
	if path == "" || sceneID == "" || device == "" {
		writeError(w, http.StatusBadRequest, "path, scene and device are required")
		return
	}
	file, _, rerr := storyAPIResolve(path)
	if rerr != nil {
		writeError(w, http.StatusBadRequest, rerr.Error())
		return
	}
	doc, err := story.LoadFile(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.ExpectedRevision != nil && doc.Revision != *body.ExpectedRevision {
		writeStoryConflict(w, file, doc.Revision, *body.ExpectedRevision)
		return
	}
	ops, err := story.DeviceOps(doc, sceneID, device, body.Params)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	next, notes, err := story.Apply(doc, ops)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	written := false
	if !body.DryRun {
		if err := story.SaveFile(file, next); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		written = true
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "path": file, "scene": sceneID, "device": device, "applied": len(ops), "notes": notes,
		"previousRevision": doc.Revision, "revision": next.Revision,
		"dryRun": body.DryRun, "written": written, "createdIds": story.CreatedIDsBetween(doc, next),
	})
}

// ---------------------------------------------------------------------------
// Shot production ledger (shots.xml, ADR 0042)

func storyShotsBoardResponse(w http.ResponseWriter, r *http.Request, doc *story.Document, file, shotsFile string) {
	shots, serr := story.LoadShotsFile(shotsFile)
	if serr != nil {
		msg := serr.Error()
		if os.IsNotExist(serr) {
			msg = fmt.Sprintf("no shots ledger at %s (create one: POST /api/story/shots/create with {\"path\":%q})", shotsFile, file)
		}
		writeError(w, http.StatusNotFound, msg)
		return
	}
	board := story.BuildShotsBoardForScript(doc, file, shots)
	q := r.URL.Query()
	if block := strings.TrimSpace(q.Get("block")); block != "" {
		detail, derr := story.BuildShotDetail(doc, shots, board, block)
		if derr != nil {
			writeError(w, http.StatusBadRequest, derr.Error())
			return
		}
		detail.Meta = detail.Requirement.MetaForFingerprint(detail.State.Fingerprint, file)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": file, "shots": shotsFile, "detail": detail})
		return
	}
	payload := map[string]any{"ok": true, "path": file, "shots": shotsFile, "board": board}
	from, _ := strconv.Atoi(strings.TrimSpace(q.Get("from")))
	limit, _ := strconv.Atoi(strings.TrimSpace(q.Get("limit")))
	if from > 1 || limit > 0 {
		var window story.ShotsWindow
		board, window = story.WindowShotsBoard(board, from, limit)
		payload["board"] = board
		payload["page"] = window
	}
	writeJSON(w, http.StatusOK, payload)
}

func handleStoryShotsAPI(w http.ResponseWriter, r *http.Request) {
	doc, file, ok := storyNavDoc(w, r)
	if !ok {
		return
	}
	storyShotsBoardResponse(w, r, doc, file, story.ShotsFileBeside(file))
}

func handleStoryShotsCreateAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var body struct {
		Path  string `json:"path"`
		Name  string `json:"name"`
		Force bool   `json:"force"`
	}
	if err := decodeStoryBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	path := strings.TrimSpace(body.Path)
	if path == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	file, _, rerr := storyAPIResolve(path)
	if rerr != nil {
		writeError(w, http.StatusBadRequest, rerr.Error())
		return
	}
	shotsFile := story.ShotsFileBeside(file)
	if _, serr := os.Stat(shotsFile); serr == nil && !body.Force {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": fmt.Sprintf("%s already exists (use force=true to overwrite)", shotsFile),
			"path":  file, "shots": shotsFile,
		})
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		if doc, derr := story.LoadFile(file); derr == nil && strings.TrimSpace(doc.Name) != "" {
			name = doc.Name
		}
	}
	s := story.NewShots(name)
	if err := story.SaveShotsFile(shotsFile, s); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": file, "shots": shotsFile, "name": s.Name, "revision": s.Revision})
}

func handleStoryShotsApplyAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var body struct {
		Path             string          `json:"path"`
		Ops              json.RawMessage `json:"ops"`
		ExpectedRevision *int            `json:"expected_revision"`
		DryRun           bool            `json:"dry_run"`
	}
	if err := decodeStoryBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	path := strings.TrimSpace(body.Path)
	if path == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	file, _, rerr := storyAPIResolve(path)
	if rerr != nil {
		writeError(w, http.StatusBadRequest, rerr.Error())
		return
	}
	shotsFile := story.ShotsFileBeside(file)
	shots, serr := story.LoadShotsFile(shotsFile)
	if serr != nil {
		msg := serr.Error()
		status := http.StatusBadRequest
		if os.IsNotExist(serr) {
			msg = fmt.Sprintf("no shots ledger at %s (create one: POST /api/story/shots/create)", shotsFile)
			status = http.StatusNotFound
		}
		writeError(w, status, msg)
		return
	}
	doc, derr := story.LoadFile(file)
	if derr != nil {
		writeError(w, http.StatusBadRequest, derr.Error())
		return
	}
	if body.ExpectedRevision != nil && shots.Revision != *body.ExpectedRevision {
		writeStoryConflict(w, shotsFile, shots.Revision, *body.ExpectedRevision)
		return
	}
	var raw any
	if len(body.Ops) > 0 {
		if err := json.Unmarshal(body.Ops, &raw); err != nil {
			writeError(w, http.StatusBadRequest, "invalid ops: "+err.Error())
			return
		}
	}
	ops, oerr := decodeStoryOpsAny(raw)
	if oerr != nil {
		writeError(w, http.StatusBadRequest, oerr.Error())
		return
	}
	next, notes, aerr := story.ApplyShots(shots, doc, ops)
	if aerr != nil {
		writeError(w, http.StatusBadRequest, aerr.Error())
		return
	}
	diff := story.DiffLines(story.PrintShotsXML(shots), story.PrintShotsXML(next))
	written := false
	if !body.DryRun {
		if err := story.SaveShotsFile(shotsFile, next); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		written = true
	}
	payload := map[string]any{
		"ok": true, "path": file, "shots": shotsFile, "applied": len(ops), "notes": notes,
		"previousRevision": shots.Revision, "revision": next.Revision,
		"dryRun": body.DryRun, "written": written, "changed": diff != "",
	}
	if diff != "" {
		payload["diff"] = diff
	}
	writeJSON(w, http.StatusOK, payload)
}

func handleStoryShotsCheckAPI(w http.ResponseWriter, r *http.Request) {
	doc, file, ok := storyNavDoc(w, r)
	if !ok {
		return
	}
	requireMode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("require")))
	if requireMode != "" && requireMode != "approved" {
		writeError(w, http.StatusBadRequest, "require supports only \"approved\"")
		return
	}
	shotsFile := story.ShotsFileBeside(file)
	shots, serr := story.LoadShotsFile(shotsFile)
	if serr != nil {
		msg := serr.Error()
		status := http.StatusBadRequest
		if os.IsNotExist(serr) {
			msg = fmt.Sprintf("no shots ledger at %s (create one: POST /api/story/shots/create)", shotsFile)
			status = http.StatusNotFound
		}
		writeError(w, status, msg)
		return
	}
	board := story.BuildShotsBoardForScript(doc, file, shots)
	issues := story.ShotsIssues(board)
	errs, warns := 0, 0
	for _, is := range issues {
		if is.Severity == "error" {
			errs++
		} else {
			warns++
		}
	}
	unmet := []string{}
	if requireMode == "approved" {
		for _, st := range board.Shots {
			if st.Status != story.ShotStatusApproved {
				unmet = append(unmet, st.Block)
			}
		}
	}
	ok = errs == 0 && len(unmet) == 0
	payload := map[string]any{
		"ok": ok, "path": file, "shots": shotsFile, "revision": board.Revision,
		"counts": board.Counts, "issues": issues, "errors": errs, "warnings": warns,
	}
	if requireMode != "" {
		payload["require"] = requireMode
		payload["unmet"] = unmet
	}
	writeJSON(w, http.StatusOK, payload)
}

// handleStoryShotsProduceAPI generates one take for a shot from its derived
// requirement (prompt, refs, provider/model, duration) and tags the job with
// the meta that makes it a take of that shot. Same synchronous semantics as
// /api/generate; dry_run returns the request plan.
func (s *Server) handleStoryShotsProduceAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var body struct {
		Path       string   `json:"path"`
		Block      string   `json:"block"`
		Capability string   `json:"capability"`
		Provider   string   `json:"provider"`
		Model      string   `json:"model"`
		Refs       []string `json:"refs"`
		DryRun     bool     `json:"dry_run"`
		Background bool     `json:"background"`
	}
	if err := decodeStoryBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	path := strings.TrimSpace(body.Path)
	block := strings.TrimSpace(body.Block)
	if path == "" || block == "" {
		writeError(w, http.StatusBadRequest, "path and block are required")
		return
	}
	capStr := strings.ToLower(strings.TrimSpace(body.Capability))
	if capStr == "" {
		capStr = "video"
	}
	var capability protocol.Capability
	switch capStr {
	case "video":
		capability = protocol.CapabilityVideo
	case "image":
		capability = protocol.CapabilityImage
	default:
		writeError(w, http.StatusBadRequest, "capability must be video or image")
		return
	}
	file, _, rerr := storyAPIResolve(path)
	if rerr != nil {
		writeError(w, http.StatusBadRequest, rerr.Error())
		return
	}
	doc, derr := story.LoadFile(file)
	if derr != nil {
		writeError(w, http.StatusBadRequest, derr.Error())
		return
	}
	shotsFile := story.ShotsFileBeside(file)
	shots, serr := story.LoadShotsFile(shotsFile)
	if serr != nil {
		msg := serr.Error()
		status := http.StatusBadRequest
		if os.IsNotExist(serr) {
			msg = fmt.Sprintf("no shots ledger at %s (create one: POST /api/story/shots/create)", shotsFile)
			status = http.StatusNotFound
		}
		writeError(w, status, msg)
		return
	}
	spec, gerr := story.BuildShotGenerationSpec(doc, shots, file, block)
	if gerr != nil {
		writeError(w, http.StatusBadRequest, gerr.Error())
		return
	}
	providerFlag := strings.TrimSpace(body.Provider)
	if providerFlag == "" {
		providerFlag = spec.Provider
	}
	modelFlag := strings.TrimSpace(body.Model)
	if modelFlag == "" {
		modelFlag = spec.Model
	}
	cfg, cerr := config.Load()
	if cerr != nil {
		writeError(w, http.StatusInternalServerError, cerr.Error())
		return
	}
	providerID, modelID, terr := surface.ResolveTargetFor(cfg, s.surface, capability, providerFlag, modelFlag)
	if terr != nil {
		writeError(w, http.StatusBadRequest, terr.Error())
		return
	}
	refs := append(append([]string{}, spec.Refs...), body.Refs...)
	imageRefs, rerr2 := gen.ResolveMediaRefs(refs, "image")
	if rerr2 != nil {
		writeError(w, http.StatusBadRequest, rerr2.Error())
		return
	}
	req := gen.Request{
		Capability: capability, ProviderID: providerID, Model: modelID,
		Prompt: spec.Prompt, Images: imageRefs, Meta: spec.Meta, DryRun: body.DryRun,
	}
	if capability == protocol.CapabilityVideo && spec.DurationSec > 0 {
		req.Duration = int(math.Ceil(spec.DurationSec))
	}
	if capability == protocol.CapabilityImage {
		req.ImageCount = 1
	}
	if body.Background {
		if body.DryRun {
			writeError(w, http.StatusBadRequest, "background cannot be combined with dry_run")
			return
		}
		jobID := jobs.NewID()
		now := time.Now().UTC()
		placeholder := jobs.Job{
			ID: jobID, Kind: "generate", Capability: string(capability), Status: jobs.StatusRunning,
			Provider: providerID, Model: modelID, PromptChars: len([]rune(spec.Prompt)),
			Prompt: spec.Prompt, CreatedAt: now, UpdatedAt: now, Stage: "starting", Meta: spec.Meta,
		}
		store := jobs.NewStore(config.Home())
		if serr := store.Save(placeholder); serr != nil {
			writeError(w, http.StatusInternalServerError, serr.Error())
			return
		}
		req.JobID = jobID
		req.Timeout = 45 * time.Minute
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
			defer cancel()
			if _, gerr := gen.Run(ctx, cfg, req); gerr != nil {
				_, _ = store.Update(jobID, func(j *jobs.Job) error {
					if j.Status == jobs.StatusRunning {
						fin := time.Now().UTC()
						j.Status = jobs.StatusFailed
						j.Error = gerr.Error()
						j.FinishedAt = &fin
					}
					return nil
				})
			}
		}()
		payload := map[string]any{
			"ok": true, "background": true, "status": jobs.StatusRunning, "job": placeholder,
			"block": spec.Block, "prompt": spec.Prompt, "meta": spec.Meta, "fingerprint": spec.Fingerprint,
		}
		writeJSON(w, http.StatusAccepted, payload)
		return
	}
	result, gerr2 := gen.Run(r.Context(), cfg, req)
	payload := map[string]any{"block": spec.Block, "prompt": spec.Prompt, "meta": spec.Meta, "fingerprint": spec.Fingerprint}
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
	}
	if gerr2 != nil {
		payload["ok"] = false
		payload["error"] = gerr2.Error()
		writeJSON(w, http.StatusBadGateway, payload)
		return
	}
	payload["ok"] = true
	writeJSON(w, http.StatusOK, payload)
}

// handleStoryReprojectAPI re-projects a story (and its shots ledger) onto an
// existing project timeline, updating the timeline's storyRevision. When the
// timeline already reflects the current story revision it returns skipped
// unless force=true.
func handleStoryReprojectAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var body struct {
		Project     string  `json:"project"`
		Timeline    string  `json:"timeline"`
		TimelineID  string  `json:"timeline_id"`
		Story       string  `json:"story"`
		StoryID     string  `json:"story_id"`
		Refs        string  `json:"refs"`
		ShotSeconds float64 `json:"shot_seconds"`
		Width       int     `json:"width"`
		Height      int     `json:"height"`
		FPS         float64 `json:"fps"`
		Force       bool    `json:"force"`
	}
	if err := decodeStoryBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	p, ok := resolveProjectBody(w, body.Project)
	if !ok {
		return
	}
	tlRef := strings.TrimSpace(body.Timeline)
	if tlRef == "" {
		tlRef = strings.TrimSpace(body.TimelineID)
	}
	if tlRef == "" {
		writeError(w, http.StatusBadRequest, "timeline (id or name) is required")
		return
	}
	storyRef := strings.TrimSpace(body.Story)
	if storyRef == "" {
		storyRef = strings.TrimSpace(body.StoryID)
	}
	res, err := project.ReprojectTimeline(p.Root, tlRef, project.ReprojectOptions{
		StoryRef: storyRef, Width: body.Width, Height: body.Height, FPS: body.FPS,
		DefaultShotSeconds: body.ShotSeconds, Refs: body.Refs, Force: body.Force,
	})
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "project": res.Project, "storyId": res.StoryID, "story": res.StoryName,
		"storyPath": res.StoryPath, "storyRevision": res.StoryRevision,
		"previousStoryRevision": res.PreviousStoryRevision,
		"skipped":               res.Skipped, "upToDate": res.UpToDate, "reason": res.Reason,
		"previousRevision": res.PreviousRevision, "timeline": res.Timeline,
		"timelineId": res.Timeline.ID, "out": res.Timeline.Path,
		"result": res.Result, "check": res.Check,
	})
}
