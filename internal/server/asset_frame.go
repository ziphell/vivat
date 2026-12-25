package server

import (
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/llmthread"
	"github.com/vivat-ai/vivat/internal/recording"
)

// handleAssetFrame answers GET /api/assets/<id>/frame?at=<sec>&max_edge=<px>:
// for an image asset it serves the image; for a video asset it extracts that
// frame (scratch file, never an asset) and returns the image bytes. Frame
// search hits (kind=frame, assetId=video, atSec) use this for thumbnails.
func (s *Server) handleAssetFrame(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "use GET")
		return
	}
	store := assets.NewStore(config.Home())
	asset, err := store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	at := 0.0
	if raw := strings.TrimSpace(r.URL.Query().Get("at")); raw != "" {
		v, perr := strconv.ParseFloat(raw, 64)
		if perr != nil || v < 0 {
			writeError(w, http.StatusBadRequest, "at must be a non-negative number of seconds")
			return
		}
		at = v
	}
	maxEdge := 480
	if raw := strings.TrimSpace(r.URL.Query().Get("max_edge")); raw != "" {
		v, perr := strconv.Atoi(raw)
		if perr != nil || v < 0 {
			writeError(w, http.StatusBadRequest, "max_edge must be a positive integer")
			return
		}
		if v > 0 {
			if v < 32 {
				v = 32
			}
			if v > 2048 {
				v = 2048
			}
			maxEdge = v
		}
	}
	writeImage := func(data []byte, mime, cache string) {
		if strings.TrimSpace(mime) == "" {
			mime = http.DetectContentType(data)
		}
		w.Header().Set("Content-Type", mime)
		w.Header().Set("Cache-Control", cache)
		if r.Method != http.MethodHead {
			_, _ = w.Write(data)
		}
	}
	if strings.HasPrefix(strings.ToLower(asset.Mime), "image/") || asset.MediaType == "image" {
		data, rerr := store.Read(asset.ID)
		if rerr != nil {
			writeError(w, http.StatusNotFound, rerr.Error())
			return
		}
		mime := asset.Mime
		if mime == "" {
			mime = "image/png"
		}
		writeImage(data, mime, "private, max-age=86400")
		return
	}
	if !strings.HasPrefix(strings.ToLower(asset.Mime), "video/") && asset.MediaType != "video" {
		writeError(w, http.StatusBadRequest, "frame preview needs a video or image asset")
		return
	}
	// Frame previews are immutable for an asset id (content-addressed): cache the
	// extracted JPEG in the prepared cache so repeated thumbnails/requests do not
	// re-extract through Chromium. Keyed by millisecond timestamp + max edge.
	atMs := int64(math.Round(at * 1000))
	cacheKey := asset.ID + "-" + strconv.FormatInt(atMs, 10) + "-" + strconv.Itoa(maxEdge)
	cacheDir := llmthread.FramePreviewCacheDir(cacheKey)
	cachePath := filepath.Join(cacheDir, "frame.jpg")
	if info, statErr := os.Stat(cachePath); statErr == nil {
		if time.Since(info.ModTime()) <= llmthread.FramePreviewCacheTTL {
			if data, rerr := os.ReadFile(cachePath); rerr == nil && len(data) > 0 {
				writeImage(data, "", "private, max-age=86400")
				return
			}
		}
		// Expired preview: drop it and extract a fresh frame below.
		_ = os.RemoveAll(cacheDir)
	}
	host, ok := renderHostOr503(w)
	if !ok {
		return
	}
	defer host.Close()
	frames, ferr := recording.Frames(r.Context(), host, "asset:"+asset.ID, recording.FramesOptions{
		Times: []float64{at}, MaxEdge: maxEdge, Timeout: 30 * time.Second,
	})
	if ferr != nil {
		writeError(w, http.StatusBadGateway, ferr.Error())
		return
	}
	if len(frames) == 0 || strings.TrimSpace(frames[0].Path) == "" {
		writeError(w, http.StatusBadGateway, "frame extraction returned no frame")
		return
	}
	data, rerr := os.ReadFile(frames[0].Path)
	if rerr != nil {
		writeError(w, http.StatusBadGateway, rerr.Error())
		return
	}
	mime := frames[0].Mime
	if mime == "" {
		mime = "image/jpeg"
	}
	if err := os.MkdirAll(cacheDir, 0o700); err == nil {
		if tmp, terr := os.CreateTemp(cacheDir, ".incoming-*"); terr == nil {
			tmpName := tmp.Name()
			_, werr := tmp.Write(data)
			if cerr := tmp.Close(); werr == nil {
				werr = cerr
			}
			if werr == nil {
				werr = os.Rename(tmpName, cachePath)
			}
			if werr != nil {
				_ = os.Remove(tmpName)
			}
		}
	}
	writeImage(data, mime, "private, max-age=86400")
}
