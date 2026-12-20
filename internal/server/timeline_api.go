package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// timelineRoutes registers the /api/timeline/* endpoints backing the WebUI
// timeline page. Every handler works on a timeline source path (a directory
// holding index.tlml.html, or the file itself) supplied by the caller.
func (s *Server) timelineRoutes() {
	m := s.mux
	m.HandleFunc("/api/timeline/state", handleTimelineState)
	m.HandleFunc("/api/timeline/apply", handleTimelineApply)
	m.HandleFunc("/api/timeline/snapshot", handleTimelineSnapshot)
	m.HandleFunc("/api/timeline/storyboard", handleTimelineStoryboard)
	m.HandleFunc("/api/timeline/export", handleTimelineExport)
	m.HandleFunc("/api/timeline/preview", handleTimelinePreviewInfo)
	m.HandleFunc("/api/timeline/preview/", handleTimelinePreviewFile)
	m.HandleFunc("/api/timeline/check", handleTimelineCheck)
}

type timelineStateResponse struct {
	OK bool `json:"ok"`
	timeline.Summary
	Warnings []string `json:"warnings,omitempty"`
}

func handleTimelineState(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeError(w, http.StatusBadRequest, "path query parameter is required (timeline directory or index.tlml.html)")
		return
	}
	doc, warnings, err := timeline.Load(path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, timelineStateResponse{OK: true, Summary: doc.Summary(), Warnings: warnings})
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
	}
	if diff != "" {
		payload["diff"] = diff
	}
	if len(warnings) > 0 {
		payload["warnings"] = warnings
	}
	writeJSON(w, http.StatusOK, payload)
}

func renderHostOr503(w http.ResponseWriter) (*render.Host, bool) {
	host, err := render.New()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return nil, false
	}
	return host, true
}

func putRenderAsset(data []byte, mime string) (assets.Asset, error) {
	return assets.NewStore(config.Home()).PutBytes(data, mime, assets.Source{Kind: "render"})
}

func handleTimelineSnapshot(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path    string  `json:"path"`
		At      float64 `json:"at"`
		MaxEdge int     `json:"max_edge"`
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
		DocumentPath: body.Path, At: body.At, MaxEdge: body.MaxEdge, Timeout: 90 * time.Second,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	mime := res.Mime
	if mime == "" {
		mime = "image/jpeg"
	}
	asset, err := putRenderAsset(res.Image, mime)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	payload := map[string]any{
		"ok": true, "at": res.At, "width": res.Width, "height": res.Height,
		"mime": mime, "bytes": len(res.Image), "asset": asset,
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
	asset, err := putRenderAsset(res.Image, res.Mime)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	payload := map[string]any{
		"ok": true, "frames": len(res.Times), "times": res.Times, "columns": res.Columns,
		"width": res.Width, "height": res.Height, "mime": res.Mime,
		"bytes": len(res.Image), "asset": asset,
	}
	if len(res.Warnings) > 0 {
		payload["warnings"] = res.Warnings
	}
	writeJSON(w, http.StatusOK, payload)
}

func handleTimelineExport(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path         string `json:"path"`
		Container    string `json:"container"`
		Quality      string `json:"quality"`
		VideoBitrate int    `json:"video_bitrate"`
		AudioOnly    bool   `json:"audio_only"`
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
	res, err := timeline.Export(r.Context(), host, timeline.ExportOptions{
		DocumentPath: body.Path, Container: body.Container, Quality: body.Quality,
		VideoBitrate: body.VideoBitrate, AudioOnly: body.AudioOnly, Timeout: 10 * time.Minute,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	asset, err := putRenderAsset(res.Data, res.Mime)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "container": res.Container, "mime": res.Mime, "bytes": res.Bytes,
		"chunks": res.Chunks, "duration": res.Duration, "asset": asset,
	})
}

var _ = errors.New

// encodePreviewDir makes an opaque, URL-safe token for a timeline directory.
func encodePreviewDir(dir string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(dir))
}

func decodePreviewDir(token string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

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
	absDir, err := filepath.Abs(dir)
	if err != nil {
		absDir = dir
	}
	url := "/api/timeline/preview/" + encodePreviewDir(absDir) + "/" + filepath.Base(file)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "source": file, "url": url})
}

// handleTimelinePreviewFile serves a timeline bundle (source, media, runtime)
// under /api/timeline/preview/<token>/<relative path>. Relative media URLs in
// the runtime resolve under the same prefix, so the page plays in an iframe.
func handleTimelinePreviewFile(w http.ResponseWriter, r *http.Request) {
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
	clean := filepath.Clean("/" + rel)
	clean = strings.TrimPrefix(clean, string(filepath.Separator))
	slashClean := filepath.ToSlash(clean)
	if strings.HasPrefix(slashClean, "vivat-asset/") {
		// asset:<id> sources rewritten for the preview resolve here.
		id := strings.TrimSpace(strings.TrimPrefix(slashClean, "vivat-asset/"))
		if !strings.HasPrefix(id, "asset_") || strings.ContainsAny(id, "/\\") {
			http.NotFound(w, r)
			return
		}
		store := assets.NewStore(config.Home())
		asset, gerr := store.Get(id)
		if gerr != nil {
			http.NotFound(w, r)
			return
		}
		data, rerr := store.Read(id)
		if rerr != nil {
			http.NotFound(w, r)
			return
		}
		if asset.Mime != "" {
			w.Header().Set("Content-Type", asset.Mime)
		}
		http.ServeContent(w, r, id, time.Time{}, bytes.NewReader(data))
		return
	}
	switch filepath.Base(clean) {
	case timeline.RuntimeFile:
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(timeline.RuntimeJS())
		return
	case "timeline-three.js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(timeline.ThreeRuntimeJS())
		return
	}
	full := filepath.Join(dir, filepath.FromSlash(clean))
	relCheck, rerr := filepath.Rel(dir, full)
	if rerr != nil || strings.HasPrefix(relCheck, "..") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if strings.HasSuffix(strings.ToLower(full), ".tlml.html") {
		data, rerr := os.ReadFile(full)
		if rerr != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		page := timeline.RenderPreviewHTML(string(data), dir, func(id string) string { return "vivat-asset/" + id + timeline.PreviewAssetSuffix(id) })
		_, _ = w.Write([]byte(page))
		return
	}
	http.ServeFile(w, r, full)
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
