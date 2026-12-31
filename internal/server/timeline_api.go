package server

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// timelineRoutes registers the /api/timeline/* endpoints backing the WebUI
// timeline page. Every handler works on a timeline source path (a directory
// holding index.tlml.html, or the file itself) supplied by the caller.
func (s *Server) timelineRoutes() {
	m := s.mux
	m.HandleFunc("/api/timeline/state", handleTimelineState)
	m.HandleFunc("/api/timeline/read", handleTimelineReadAPI)
	m.HandleFunc("/api/timeline/grep", handleTimelineGrepAPI)
	m.HandleFunc("/api/timeline/at", handleTimelineAtAPI)
	m.HandleFunc("/api/timeline/refs", handleTimelineRefsAPI)
	m.HandleFunc("/api/timeline/doc", handleTimelineDoc)
	m.HandleFunc("/api/timeline/revision", handleTimelineRevision)
	m.HandleFunc("/api/timeline/restore", handleTimelineRestore)
	m.HandleFunc("/api/timeline/apply", handleTimelineApply)
	m.HandleFunc("/api/media", s.handleTimelineMedia)
	m.HandleFunc("/api/timeline/snapshot", handleTimelineSnapshot)
	m.HandleFunc("/api/timeline/storyboard", handleTimelineStoryboard)
	m.HandleFunc("/api/timeline/export", handleTimelineExport)
	m.HandleFunc("/api/timeline/preview", handleTimelinePreviewInfo)
	m.HandleFunc("/api/timeline/preview/", s.handleTimelinePreviewFile)
	m.HandleFunc("/api/timeline/check", handleTimelineCheck)
	m.HandleFunc("/api/timeline/probe", handleTimelineProbeAPI)
}

type timelineStateResponse struct {
	OK bool `json:"ok"`
	timeline.Summary
	Warnings []string `json:"warnings,omitempty"`
}

func handleTimelineState(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	path := strings.TrimSpace(q.Get("path"))
	if path == "" {
		writeError(w, http.StatusBadRequest, "path query parameter is required (timeline directory or index.tlml.html)")
		return
	}
	doc, warnings, err := timeline.Load(path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	opts := timeline.SummaryOptions{Track: q.Get("track"), Kind: q.Get("kind"), NoText: strings.EqualFold(q.Get("no_text"), "true") || q.Get("no_text") == "1"}
	if v, perr := strconv.ParseFloat(q.Get("from"), 64); perr == nil {
		opts.From = v
	}
	if v, perr := strconv.ParseFloat(q.Get("to"), 64); perr == nil {
		opts.To = v
	}
	if v, perr := strconv.Atoi(q.Get("limit")); perr == nil {
		opts.Limit = v
	}
	sum, serr := doc.SummaryWithOptions(opts)
	if serr != nil {
		writeError(w, http.StatusBadRequest, serr.Error())
		return
	}
	writeJSON(w, http.StatusOK, timelineStateResponse{OK: true, Summary: sum, Warnings: warnings})
}

// timelineNavDoc loads the document for the timeline navigation endpoints.
func timelineNavDoc(w http.ResponseWriter, r *http.Request) (*timeline.Document, bool) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return nil, false
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeError(w, http.StatusBadRequest, "path query parameter is required (timeline directory or index.tlml.html)")
		return nil, false
	}
	doc, _, err := timeline.Load(path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return nil, false
	}
	return doc, true
}

func handleTimelineReadAPI(w http.ResponseWriter, r *http.Request) {
	doc, ok := timelineNavDoc(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "id query parameter is required")
		return
	}
	view, err := timeline.ReadEntity(doc, id)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": view})
}

func handleTimelineGrepAPI(w http.ResponseWriter, r *http.Request) {
	doc, ok := timelineNavDoc(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	pattern := strings.TrimSpace(q.Get("pattern"))
	if pattern == "" {
		writeError(w, http.StatusBadRequest, "pattern query parameter is required")
		return
	}
	opts := timeline.TimelineGrepOptions{Pattern: pattern, Kind: q.Get("what"), CaseSensitive: strings.EqualFold(q.Get("case_sensitive"), "true")}
	if v, perr := strconv.Atoi(q.Get("limit")); perr == nil {
		opts.Limit = v
	}
	res, err := timeline.GrepTimeline(doc, opts)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res})
}

func handleTimelineAtAPI(w http.ResponseWriter, r *http.Request) {
	doc, ok := timelineNavDoc(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	raw := q.Get("at")
	if raw == "" {
		raw = q.Get("time")
	}
	t, perr := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if perr != nil {
		writeError(w, http.StatusBadRequest, "at query parameter is required (timeline time in seconds)")
		return
	}
	res, err := timeline.ItemsAt(doc, t)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res})
}

func handleTimelineRefsAPI(w http.ResponseWriter, r *http.Request) {
	doc, ok := timelineNavDoc(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	id := strings.TrimSpace(q.Get("id"))
	if id == "" {
		id = strings.TrimSpace(q.Get("target"))
	}
	if id == "" {
		writeError(w, http.StatusBadRequest, "id query parameter is required (an entity id, asset:<id> or a source path fragment)")
		return
	}
	res, err := timeline.BuildTimelineRefs(doc, id)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res})
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return false
	}
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return false
	}
	return true
}

func handleTimelineApply(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path             string        `json:"path"`
		Ops              []timeline.Op `json:"ops"`
		ExpectedRevision *int          `json:"expected_revision"`
		DryRun           bool          `json:"dry_run"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Path) == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	if len(body.Ops) == 0 {
		writeError(w, http.StatusBadRequest, "ops is required (array of operation objects)")
		return
	}
	file, _, err := timeline.ResolveSource(body.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	info, err := os.Stat(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	before, err := os.ReadFile(file)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	doc, warnings, err := timeline.ParseTLML(string(before))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.ExpectedRevision != nil && doc.Revision != *body.ExpectedRevision {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":            fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, doc.Revision, *body.ExpectedRevision),
			"revision":         doc.Revision,
			"expectedRevision": *body.ExpectedRevision,
		})
		return
	}
	applyOpts, closeHost := timeline.ApplyServices(filepath.Dir(file))
	defer closeHost()
	next, notes, err := timeline.ApplyWithOptions(doc, body.Ops, applyOpts)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	next = timeline.QuantizeDocument(next)
	after := timeline.PrintTLML(next)
	diff := timeline.DiffLines(string(before), after)
	written := false
	if !body.DryRun {
		if err := os.WriteFile(file, []byte(after), info.Mode().Perm()); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		written = true
	}
	payload := map[string]any{
		"ok":               true,
		"path":             file,
		"applied":          len(body.Ops),
		"notes":            notes,
		"previousRevision": doc.Revision,
		"revision":         next.Revision,
		"dryRun":           body.DryRun,
		"written":          written,
		"changed":          diff != "",
		"createdIds":       timeline.CreatedIDsBetween(doc, next),
	}
	if diff != "" {
		payload["diff"] = diff
	}
	if len(warnings) > 0 {
		payload["warnings"] = warnings
	}
	if !body.DryRun {
		// Same trade as restore: return the written document so the editor
		// skips the follow-up GET /api/timeline/doc after each edit.
		payload["doc"] = next
	}
	writeJSON(w, http.StatusOK, payload)
}

func renderHostOr503(w http.ResponseWriter) (*render.Host, bool) {
	// Shared per-process host: the daemon keeps one headless browser warm
	// across snapshot / export / storyboard requests.
	host, err := render.Shared()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return nil, false
	}
	return host, true
}

func handleTimelineSnapshot(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path        string  `json:"path"`
		At          float64 `json:"at"`
		MaxEdge     int     `json:"max_edge"`
		Transparent bool    `json:"transparent"`
		Format      string  `json:"format"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Path) == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	host, ok := renderHostOr503(w)
	if !ok {
		return
	}
	defer host.Close()
	res, err := timeline.Snapshot(r.Context(), host, timeline.SnapshotOptions{
		DocumentPath: body.Path, At: body.At, MaxEdge: body.MaxEdge, Transparent: body.Transparent, Format: body.Format, Timeout: 90 * time.Second,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	mime := res.Mime
	if mime == "" {
		mime = "image/jpeg"
	}
	// Previews are returned inline as a data URL; they never touch the asset library.
	payload := map[string]any{
		"ok": true, "at": res.At, "width": res.Width, "height": res.Height,
		"mime": mime, "bytes": len(res.Image),
		"dataUrl": "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(res.Image),
		"scratch": true,
	}
	if len(res.Warnings) > 0 {
		payload["warnings"] = res.Warnings
	}
	writeJSON(w, http.StatusOK, payload)
}

func handleTimelineStoryboard(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path      string  `json:"path"`
		Every     float64 `json:"every"`
		Start     float64 `json:"start"`
		End       float64 `json:"end"`
		Columns   int     `json:"columns"`
		TileWidth int     `json:"tile_width"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Path) == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	host, ok := renderHostOr503(w)
	if !ok {
		return
	}
	defer host.Close()
	res, err := timeline.Storyboard(r.Context(), host, timeline.StoryboardOptions{
		DocumentPath: body.Path, Every: body.Every, Start: body.Start, End: body.End,
		Columns: body.Columns, TileWidth: body.TileWidth, Timeout: 90 * time.Second,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	payload := map[string]any{
		"ok": true, "frames": len(res.Times), "times": res.Times, "columns": res.Columns,
		"width": res.Width, "height": res.Height, "mime": res.Mime,
		"bytes":   len(res.Image),
		"dataUrl": "data:" + res.Mime + ";base64," + base64.StdEncoding.EncodeToString(res.Image),
		"scratch": true,
	}
	if len(res.Warnings) > 0 {
		payload["warnings"] = res.Warnings
	}
	writeJSON(w, http.StatusOK, payload)
}

func handleTimelineExport(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path           string  `json:"path"`
		Container      string  `json:"container"`
		Quality        string  `json:"quality"`
		VideoBitrate   int     `json:"video_bitrate"`
		AudioOnly      bool    `json:"audio_only"`
		Transparent    bool    `json:"transparent"`
		LoudnessTarget float64 `json:"loudness_target"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Path) == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	host, ok := renderHostOr503(w)
	if !ok {
		return
	}
	defer host.Close()
	tmpPath, terr := timeline.NewExportTempPath(filepath.Join(config.Home(), "tmp"))
	if terr != nil {
		writeError(w, http.StatusInternalServerError, terr.Error())
		return
	}
	defer os.Remove(tmpPath)
	res, err := timeline.Export(r.Context(), host, timeline.ExportOptions{
		DocumentPath: body.Path, Container: body.Container, Quality: body.Quality,
		VideoBitrate: body.VideoBitrate, AudioOnly: body.AudioOnly, Transparent: body.Transparent, Timeout: 30 * time.Minute,
		Settings: timeline.ExportSettings{LoudnessTarget: body.LoudnessTarget},
		OutFile:  tmpPath,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if strings.TrimSpace(res.Path) == "" {
		res.Path = tmpPath
	}
	asset, err := timeline.SaveExport(res, "", assets.Source{Kind: "render"})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "container": res.Container, "mime": res.Mime, "bytes": res.Bytes,
		"chunks": res.Chunks, "duration": res.Duration, "asset": asset,
		"loudness": res.Loudness,
	})
}

var _ = errors.New

// encodePreviewDir makes an opaque, URL-safe folder segment for a timeline directory.
func encodePreviewDir(dir string) string { return timeline.EncodePreviewFolder(dir) }

func decodePreviewDir(token string) (string, error) { return timeline.DecodePreviewFolder(token) }

// handleTimelinePreviewInfo answers GET /api/timeline/preview?path=<dir> with a
// same-origin preview URL the WebUI can open in an iframe.
func handleTimelinePreviewInfo(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	file, dir, err := timeline.ResolveSource(path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, _, err := timeline.Load(file); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	absDir, err := pathx.Abs(dir)
	if err != nil {
		absDir = dir
	}
	url := "/api/timeline/preview/" + encodePreviewDir(absDir) + "/bundle/" + url.PathEscape(filepath.Base(file))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "source": file, "url": url})
}

// handleTimelinePreviewFile serves a timeline bundle under
// /api/timeline/preview/<token>/bundle/<relative path> (source, media, runtime,
// assets, templates) and project fonts under /api/timeline/preview/<token>/fonts/.
// The extra bundle/ segment keeps the runtime's ../fonts/ resolution inside the
// token prefix. Resource serving/rendering is shared with the CLI/MCP preview
// server (timeline.ServePreviewResource).
func (s *Server) handleTimelinePreviewFile(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/timeline/preview/")
	token, rel, ok := strings.Cut(rest, "/")
	if !ok || token == "" || rel == "" {
		http.NotFound(w, r)
		return
	}
	dir, err := decodePreviewDir(token)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// A signed preview link (`?preview=<token>`) sets a folder-scoped cookie so
	// the page's own subresources (runtime script tag, fonts, media) authenticate
	// too; the runtime also appends ?preview= to the URLs it builds.
	if q := strings.TrimSpace(r.URL.Query().Get("preview")); q != "" {
		if f, tok, exp, ok := s.previewAuthorized(r); ok && tok == q && f == token {
			maxAge := int(time.Until(exp).Seconds())
			if maxAge < 1 {
				maxAge = 1
			}
			http.SetCookie(w, &http.Cookie{
				Name: PreviewCookie, Value: q, Path: "/api/timeline/preview/" + token + "/",
				HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: maxAge, Secure: isSecureRequest(r),
			})
		}
	}
	rel = strings.TrimPrefix(rel, "/")
	switch {
	case strings.HasPrefix(rel, "fonts/"):
		// project fonts live one level above the bundle/ mount (runtime ../fonts/)
	case strings.HasPrefix(rel, "bundle/"):
		rel = strings.TrimPrefix(rel, "bundle/")
	}
	timeline.ServePreviewResource(w, r, dir, "", rel)
}

// handleTimelineCheck answers GET /api/timeline/check?path=<dir>.
func handleTimelineCheck(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	report := timeline.CheckFile(path)
	payload := map[string]any{}
	if data, err := json.Marshal(report); err == nil {
		_ = json.Unmarshal(data, &payload)
	}
	writeJSON(w, http.StatusOK, payload)
}
