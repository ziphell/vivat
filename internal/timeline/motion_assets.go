package timeline

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

// AttachMotionAssetBases gives every motion component source an assetBase URL
// served by the render page server:
//
//	<page-base>/motion-files/<base64url(component-id)>/
//
// The worker's resolveAsset maps relative paths against it, and asset:<id>
// references resolve to <page-root>/vivat-asset/<id>. Built-ins have no
// template folder; their relative asset params resolve against the timeline
// bundle (see serveMotionFile).
func AttachMotionAssetBases(sources map[string]any, baseURL string) {
	base := strings.TrimSuffix(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return
	}
	for id, raw := range sources {
		source, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		token := base64.RawURLEncoding.EncodeToString([]byte(id))
		source["assetBase"] = base + "/motion-files/" + token + "/"
	}
}

// withRenderAssets wraps a snapshot/export page handler with the two routes
// motion components need:
//   - /motion-files/<token>/<relative file> — files from the component's own
//     folder under the timeline/project templates roots or the global motion
//     library (read-only, confined to those roots)
//   - /vivat-asset/<asset id> — bytes from the local asset library
func withRenderAssets(next http.Handler, baseDir string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(r.URL.Path, "/")
		if strings.HasPrefix(rel, "vivat-asset/") {
			id := strings.TrimSpace(strings.TrimPrefix(rel, "vivat-asset/"))
			if !strings.HasPrefix(id, "asset_") || strings.ContainsAny(id, "/\\") {
				http.NotFound(w, r)
				return
			}
			serveLocalAsset(w, r, id)
			return
		}
		if strings.HasPrefix(rel, "motion-files/") {
			serveMotionFile(w, r, baseDir, strings.TrimPrefix(rel, "motion-files/"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func serveLocalAsset(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	store := assets.NewStore(config.Home())
	asset, err := store.Get(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	data, err := store.Read(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if asset.Mime != "" {
		w.Header().Set("Content-Type", asset.Mime)
	}
	w.Header().Set("Cache-Control", "private, max-age=300")
	http.ServeContent(w, r, id, time.Time{}, bytes.NewReader(data))
}

func serveMotionFile(w http.ResponseWriter, r *http.Request, baseDir, rest string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rest = strings.TrimPrefix(rest, "/")
	token, rel, ok := strings.Cut(rest, "/")
	if !ok || token == "" || strings.TrimSpace(rel) == "" {
		http.NotFound(w, r)
		return
	}
	rawID, derr := base64.RawURLEncoding.DecodeString(token)
	if derr != nil {
		http.NotFound(w, r)
		return
	}
	id := string(rawID)
	if !safeMotionIDPath(id) {
		http.NotFound(w, r)
		return
	}
	relClean := filepath.Clean(filepath.FromSlash(rel))
	if relClean == "." || filepath.IsAbs(relClean) || strings.HasPrefix(relClean, "..") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	// Built-in components have no templates/<id>/ folder: their asset params
	// resolve against the timeline bundle itself (e.g. assets/photo.jpg).
	if strings.HasPrefix(id, "builtin/") {
		bundle := strings.TrimSpace(baseDir)
		if bundle == "" {
			http.NotFound(w, r)
			return
		}
		candidate := filepath.Join(bundle, relClean)
		rc, rerr := filepath.Rel(bundle, candidate)
		if rerr != nil || strings.HasPrefix(rc, "..") || filepath.IsAbs(rc) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if st, serr := os.Stat(candidate); serr == nil && st.Mode().IsRegular() {
			http.ServeFile(w, r, candidate)
			return
		}
		http.NotFound(w, r)
		return
	}
	for _, root := range motionTemplateRoots(baseDir) {
		candidate := filepath.Join(root, filepath.FromSlash(id), relClean)
		rc, rerr := filepath.Rel(root, candidate)
		if rerr != nil || strings.HasPrefix(rc, "..") || filepath.IsAbs(rc) {
			continue
		}
		st, serr := os.Stat(candidate)
		if serr == nil && st.Mode().IsRegular() {
			http.ServeFile(w, r, candidate)
			return
		}
	}
	http.NotFound(w, r)
}

// safeMotionIDPath accepts template/plugin component ids without allowing
// path traversal (project-local templates may use ids outside the stricter
// plugin id grammar).
func safeMotionIDPath(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" || strings.HasPrefix(id, "/") || strings.Contains(id, "\\") {
		return false
	}
	for _, part := range strings.Split(id, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}
