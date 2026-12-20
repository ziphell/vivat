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
	if absDir, aerr := filepath.Abs(d); aerr == nil {
		d = absDir
	}
	absFile := filepath.Join(d, filepath.Base(file))
	if absSrc, aerr := filepath.Abs(file); aerr == nil {
		absFile = absSrc
	}
	return absFile, d, nil
}

// PreviewHandler serves a timeline bundle rooted at dir. The source file is
// rendered when its file name, "/" or DefaultSourceFile is requested.
func PreviewHandler(dir, filename string) http.Handler {
	dir = filepath.Clean(dir)
	_, fontFiles := collectProjectFonts(dir)
	sourcePath := filepath.Join(dir, filename)
	if strings.TrimSpace(filename) == "" {
		filename = DefaultSourceFile
		sourcePath = filepath.Join(dir, DefaultSourceFile)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/vivat-asset/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/vivat-asset/"))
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
	})
	mux.HandleFunc("/timeline-runtime.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(RuntimeJS())
	})
	mux.HandleFunc("/timeline-three.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(ThreeRuntimeJS())
	})
	mux.HandleFunc("/fonts/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/fonts/")
		if strings.ContainsAny(name, "/\\") {
			http.NotFound(w, r)
			return
		}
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
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		rel := strings.TrimPrefix(r.URL.Path, "/")
		if rel == "" || rel == filename || rel == DefaultSourceFile {
			data, err := os.ReadFile(sourcePath)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			page := renderPreviewHTML(string(data), dir, func(id string) string {
				return "vivat-asset/" + id + PreviewAssetSuffix(id)
			}, false)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write([]byte(page))
			return
		}
		full := filepath.Join(dir, filepath.FromSlash(rel))
		relCheck, rerr := filepath.Rel(dir, full)
		if rerr != nil || strings.HasPrefix(relCheck, "..") || filepath.IsAbs(relCheck) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		st, serr := os.Stat(full)
		if serr != nil || st.IsDir() {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, full)
	})
	return mux
}
