package timeline

import (
	"bytes"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pathx"
)

// PreviewInfo describes a running local preview server for a timeline.
type PreviewInfo struct {
	Source string `json:"source"`
	Dir    string `json:"dir,omitempty"`
	URL    string `json:"url"`
	Port   int    `json:"port,omitempty"`
}

// PreviewServer serves one timeline directory over loopback HTTP: the source
// page is rendered on request (asset: rewritten to vivat-asset/…), and the
// embedded runtime, project fonts, custom motion templates, local media and
// asset blobs are all served same-origin. Nothing is loaded over file:// and
// nothing is written into the user's timeline directory.
type PreviewServer struct {
	PreviewInfo
	ln  net.Listener
	srv *http.Server
}

// StartPreviewServer resolves arg and starts a preview HTTP server on a free
// loopback port.
func StartPreviewServer(arg string) (*PreviewServer, error) {
	return StartPreviewServerOn(arg, 0)
}

// StartPreviewServerOn is StartPreviewServer with an explicit loopback port
// (0 picks a free port). It always binds 127.0.0.1.
func StartPreviewServerOn(arg string, port int) (*PreviewServer, error) {
	source, dir, err := ResolvePreviewSource(arg)
	if err != nil {
		return nil, err
	}
	if port < 0 || port > 65535 {
		return nil, fmt.Errorf("invalid port %d", port)
	}
	filename := filepath.Base(source)
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, fmt.Errorf("start preview server: %w", err)
	}
	actualPort := 0
	if tcp, ok := ln.Addr().(*net.TCPAddr); ok {
		actualPort = tcp.Port
	}
	srv := &http.Server{Handler: PreviewHandler(dir, filename)}
	go func() { _ = srv.Serve(ln) }()
	return &PreviewServer{
		PreviewInfo: PreviewInfo{
			Source: source,
			Dir:    dir,
			URL:    "http://" + ln.Addr().String() + "/" + url.PathEscape(filename),
			Port:   actualPort,
		},
		ln:  ln,
		srv: srv,
	}, nil
}

// Close stops the preview server.
func (s *PreviewServer) Close() error {
	if s == nil || s.srv == nil {
		return nil
	}
	return s.srv.Close()
}

// ResolvePreviewSource resolves a timeline argument and returns the absolute
// source HTML path and directory.
func ResolvePreviewSource(arg string) (source, dir string, err error) {
	file, d, err := ResolveSource(arg)
	if err != nil {
		return "", "", err
	}
	if _, _, perr := Load(file); perr != nil {
		return "", "", perr
	}
	if absDir, aerr := pathx.Abs(d); aerr == nil {
		d = absDir
	}
	absFile := filepath.Join(d, filepath.Base(file))
	if absSrc, aerr := pathx.Abs(file); aerr == nil {
		absFile = absSrc
	}
	return absFile, d, nil
}

// PreviewHandler serves a timeline bundle rooted at dir. The source file is
// rendered when its file name, "/", DefaultSourceFile or any *.tlml.html is
// requested; assets, runtime scripts, project fonts, templates and local media
// are served same-origin.
func PreviewHandler(dir, filename string) http.Handler {
	dir = filepath.Clean(dir)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(r.URL.Path, "/")
		ServePreviewResource(w, r, dir, filename, rel)
	})
}

// ServePreviewResource serves one preview resource at rel (slash-separated,
// relative to the timeline bundle root) for the timeline dir. It is the single
// implementation shared by the dedicated loopback preview server and the WebUI
// /api/timeline/preview route.
func ServePreviewResource(w http.ResponseWriter, r *http.Request, dir, filename, rel string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	dir = filepath.Clean(dir)
	if strings.TrimSpace(filename) == "" {
		filename = DefaultSourceFile
	}
	rel = strings.TrimPrefix(rel, "/")
	relSlash := filepath.ToSlash(rel)
	if strings.HasPrefix(relSlash, "fonts/") {
		name := strings.TrimPrefix(relSlash, "fonts/")
		if strings.ContainsAny(name, "/\\") || name == "" {
			http.NotFound(w, r)
			return
		}
		_, fontFiles := collectProjectFonts(dir)
		path, ok := fontFiles[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(strings.ToLower(name), ".otf") {
			w.Header().Set("Content-Type", "font/otf")
		} else {
			w.Header().Set("Content-Type", "font/ttf")
		}
		http.ServeFile(w, r, path)
		return
	}
	if strings.HasPrefix(relSlash, "vivat-asset/") {
		id := strings.TrimSpace(strings.TrimPrefix(relSlash, "vivat-asset/"))
		if !strings.HasPrefix(id, "asset_") || strings.ContainsAny(id, "/\\") {
			http.NotFound(w, r)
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
		http.ServeContent(w, r, id, time.Time{}, bytes.NewReader(data))
		return
	}
	switch relSlash {
	case RuntimeFile:
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(RuntimeJS())
		return
	case "timeline-three.js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(ThreeRuntimeJS())
		return
	}
	sourcePage := relSlash == "" || relSlash == filename || relSlash == DefaultSourceFile || strings.HasSuffix(strings.ToLower(relSlash), ".tlml.html")
	target := relSlash
	if sourcePage && (target == "" || target == filename) && !strings.HasSuffix(strings.ToLower(target), ".tlml.html") {
		target = filename
	}
	target = filepath.FromSlash(target)
	full := filepath.Join(dir, target)
	relCheck, rerr := filepath.Rel(dir, full)
	if rerr != nil || strings.HasPrefix(relCheck, "..") || filepath.IsAbs(relCheck) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	// Project-shared resources live one level above a timeline folder (the
	// project root beside vivat.project.json). Serve templates and media from
	// there through the same token when the timeline folder does not carry its
	// own copy; a timeline-local file always wins.
	if !sourcePage && (strings.HasPrefix(relSlash, "templates/") || strings.HasPrefix(relSlash, "media/")) {
		if st, err := os.Stat(full); err != nil || st.IsDir() {
			parent := filepath.Dir(dir)
			if _, merr := os.Stat(filepath.Join(parent, "vivat.project.json")); merr == nil {
				candidate := filepath.Join(parent, target)
				if rc, rerr := filepath.Rel(parent, candidate); rerr == nil && !strings.HasPrefix(rc, "..") && !filepath.IsAbs(rc) {
					if pst, perr := os.Stat(candidate); perr == nil && !pst.IsDir() {
						http.ServeFile(w, r, candidate)
						return
					}
				}
			}
			// Global motion plugins ($VIVAT_HOME/motion/<id>/) are served under
			// the same templates/<id>/... URL so preview pages resolve them
			// exactly like timeline/project-local templates.
			if strings.HasPrefix(relSlash, "templates/") {
				relTemplate := strings.TrimPrefix(relSlash, "templates/")
				root := GlobalMotionRoot()
				candidate := filepath.Join(root, filepath.FromSlash(relTemplate))
				if rc, rerr := filepath.Rel(root, candidate); rerr == nil && !strings.HasPrefix(rc, "..") && !filepath.IsAbs(rc) {
					if pst, perr := os.Stat(candidate); perr == nil && !pst.IsDir() {
						http.ServeFile(w, r, candidate)
						return
					}
				}
			}
		}
	}
	if sourcePage {
		data, err := os.ReadFile(full)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		page := RenderPreviewHTML(string(data), dir, func(id string) string {
			return "vivat-asset/" + id + PreviewAssetSuffix(id)
		})
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(page))
		return
	}
	st, serr := os.Stat(full)
	if serr != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, full)
}
