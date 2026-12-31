package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// timelineDocResponse is the full timeline document the NLE renders from.
type timelineDocResponse struct {
	OK       bool               `json:"ok"`
	Path     string             `json:"path"`
	Dir      string             `json:"dir"`
	Revision int                `json:"revision"`
	Warnings []string           `json:"warnings,omitempty"`
	Doc      *timeline.Document `json:"doc"`
}

func handleTimelineDoc(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeError(w, http.StatusBadRequest, "path query parameter is required (timeline directory or index.tlml.html)")
		return
	}
	file, dir, err := timeline.ResolveSource(path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	absFile, err := pathx.Abs(file)
	if err == nil {
		file = absFile
	}
	absDir, err := pathx.Abs(dir)
	if err == nil {
		dir = absDir
	}
	doc, warnings, err := timeline.Load(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, timelineDocResponse{
		OK: true, Path: file, Dir: dir, Revision: doc.Revision, Warnings: warnings, Doc: doc,
	})
}

func handleTimelineRevision(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeError(w, http.StatusBadRequest, "path query parameter is required")
		return
	}
	file, _, err := timeline.ResolveSource(path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	info, err := os.Stat(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	revision, quickOK, qerr := timeline.QuickRevision(file)
	if qerr != nil {
		writeError(w, http.StatusBadRequest, qerr.Error())
		return
	}
	if !quickOK {
		doc, _, lerr := timeline.Load(file)
		if lerr != nil {
			writeError(w, http.StatusBadRequest, lerr.Error())
			return
		}
		revision = doc.Revision
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "revision": revision, "modifiedAt": info.ModTime().UTC().Format(time.RFC3339Nano), "size": info.Size(),
	})
}

func handleTimelineRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var body struct {
		Path             string             `json:"path"`
		ExpectedRevision *int               `json:"expected_revision"`
		Doc              *timeline.Document `json:"doc"`
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "read body: "+err.Error())
		return
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	if strings.TrimSpace(body.Path) == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	if body.Doc == nil {
		writeError(w, http.StatusBadRequest, "doc is required")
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
	current, _, err := timeline.ParseTLML(string(before))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.ExpectedRevision != nil && current.Revision != *body.ExpectedRevision {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":            fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, current.Revision, *body.ExpectedRevision),
			"revision":         current.Revision,
			"expectedRevision": *body.ExpectedRevision,
		})
		return
	}
	next := *body.Doc
	if err := next.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	next.Revision = current.Revision + 1
	after := timeline.PrintTLML(&next)
	diff := timeline.DiffLines(string(before), after)
	if err := os.WriteFile(file, []byte(after), info.Mode().Perm()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	payload := map[string]any{
		"ok":               true,
		"path":             file,
		"previousRevision": current.Revision,
		"revision":         next.Revision,
		"written":          true,
		"changed":          diff != "",
	}
	if diff != "" {
		payload["diff"] = diff
	}
	// The written document rides along so the NLE does not need a second
	// request (and second TLML parse) after every undo/redo.
	payload["doc"] = &next
	writeJSON(w, http.StatusOK, payload)
}

// Referenced-media sets are cached per timeline file and refreshed when the
// file's mtime/size changes: a video seek fires many Range requests and each
// one would otherwise re-parse the whole TLML document.
type mediaRefCacheEntry struct {
	modTime time.Time
	size    int64
	refs    map[string]bool
}

var (
	mediaRefMu    sync.Mutex
	mediaRefCache = map[string]mediaRefCacheEntry{}
)

func timelineReferencedMediaCached(file, dir string) (map[string]bool, error) {
	info, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	key := normalizeServerMediaPath(file)
	mediaRefMu.Lock()
	if entry, ok := mediaRefCache[key]; ok && entry.modTime.Equal(info.ModTime()) && entry.size == info.Size() {
		mediaRefMu.Unlock()
		return entry.refs, nil
	}
	mediaRefMu.Unlock()
	doc, _, err := timeline.Load(file)
	if err != nil {
		return nil, err
	}
	refs := timelineReferencedMedia(dir, doc)
	mediaRefMu.Lock()
	if len(mediaRefCache) > 64 {
		mediaRefCache = map[string]mediaRefCacheEntry{}
	}
	mediaRefCache[key] = mediaRefCacheEntry{modTime: info.ModTime(), size: info.Size(), refs: refs}
	mediaRefMu.Unlock()
	return refs, nil
}

func normalizeServerMediaPath(path string) string {
	cleaned := filepath.Clean(path)
	if abs, err := pathx.Abs(cleaned); err == nil {
		cleaned = abs
	}
	if runtime.GOOS == "windows" {
		cleaned = strings.ToLower(cleaned)
	}
	return cleaned
}

// timelineReferencedMedia collects absolute local media paths referenced by a
// document. asset:, http(s):, data: and empty sources are not local files.
func timelineReferencedMedia(dir string, doc *timeline.Document) map[string]bool {
	refs := make(map[string]bool)
	add := func(src string) {
		src = strings.TrimSpace(src)
		if src == "" || strings.HasPrefix(src, "asset:") || strings.HasPrefix(src, "http://") ||
			strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "data:") {
			return
		}
		abs := timeline.ResolveSrc(dir, src)
		if abs == "" || !filepath.IsAbs(abs) {
			if joined, err := pathx.Abs(filepath.Join(dir, abs)); err == nil {
				abs = joined
			}
		}
		if abs != "" {
			refs[normalizeServerMediaPath(abs)] = true
		}
	}
	if doc.Cover != "" {
		add(doc.Cover)
	}
	for _, track := range doc.Tracks {
		for _, clip := range track.Clips {
			add(clip.Src)
		}
		for _, ov := range track.Overlays {
			if ov.Kind == "media" {
				add(ov.Src)
			}
		}
	}
	return refs
}

// handleTimelineMedia serves a local media file referenced by a timeline.
// It is an allowlist proxy for the browser player (hidden <video>/<img>
// elements and preview resources) so timelines can reference files outside
// their bundle directory without opening arbitrary file reads.
func (s *Server) handleTimelineMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	q := r.URL.Query()
	path := strings.TrimSpace(q.Get("path"))
	timelineArg := strings.TrimSpace(q.Get("timeline"))
	// A preview page (signed preview token) reads media with only `path`; the
	// token's folder is the only timeline directory it may read from.
	if folder, _, _, ok := s.previewAuthorized(r); ok {
		if dir, derr := decodePreviewDir(folder); derr == nil {
			timelineArg = dir
		}
	}
	if path == "" || timelineArg == "" {
		writeError(w, http.StatusBadRequest, "path and timeline query parameters are required")
		return
	}
	file, dir, err := timeline.ResolveSource(timelineArg)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if abs, err := pathx.Abs(dir); err == nil {
		dir = abs
	}
	if strings.HasPrefix(path, "asset:") || strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		writeError(w, http.StatusForbidden, "only local media paths referenced by the timeline are served here")
		return
	}
	candidate := path
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(dir, filepath.FromSlash(candidate))
	}
	normalized := normalizeServerMediaPath(candidate)
	refs, rerr := timelineReferencedMediaCached(file, dir)
	if rerr != nil {
		writeError(w, http.StatusBadRequest, rerr.Error())
		return
	}
	if !refs[normalized] {
		writeError(w, http.StatusForbidden, "media path is not referenced by this timeline")
		return
	}
	info, err := os.Stat(candidate)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(candidate)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	http.ServeContent(w, r, filepath.Base(candidate), info.ModTime(), f)
}

// handleTimelineProbeAPI answers GET /api/timeline/probe?path=<timeline>&src=<media>
// with container metadata for adding project media to a timeline.
func handleTimelineProbeAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	timelineArg := strings.TrimSpace(r.URL.Query().Get("path"))
	src := strings.TrimSpace(r.URL.Query().Get("src"))
	if timelineArg == "" || src == "" {
		writeError(w, http.StatusBadRequest, "path and src query parameters are required")
		return
	}
	_, dir, err := timeline.ResolveSource(timelineArg)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	info := timeline.ProbeResolved(dir, src)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "path": info.Path, "duration": info.Duration,
		"width": info.Width, "height": info.Height, "fps": info.FPS,
		"hasAudio": info.HasAudio, "message": info.Message,
	})
}
