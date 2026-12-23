package timeline

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/render"
)

// snapshotPageBundle is Craft Agents' canvas-compositor snapshot page
// (Apache-2.0, Copyright Craft Docs Ltd.; see NOTICE).
//
//go:embed pages/timeline-snapshot-page.js
var snapshotPageBundle []byte

func snapshotPageHTMLFor(styleTag, bootstrap string) string {
	return `<!doctype html>
<html><head><meta charset="utf-8"><style>html,body{margin:0;background:#000}</style>` + styleTag + `</head>
<body>
<script>
window.editExport = {
  readFile: async (path) => {
    const res = await fetch('/file?path=' + encodeURIComponent(path));
    if (!res.ok) throw new Error('readFile ' + res.status + ' ' + path);
    return new Uint8Array(await res.arrayBuffer());
  }
};
</script>
` + bootstrap + `
</body></html>`
}

// SnapshotOptions selects one moment of a timeline to draw.
type SnapshotOptions struct {
	DocumentPath string
	Doc          *Document
	At           float64 // timeline seconds
	MaxEdge      int     // cap the longest edge of the returned picture
	Timeout      time.Duration
	// AllowFontFallback skips missing-font / bad-font / missing-glyph errors
	// (restricted or unknown font families are still refused).
	AllowFontFallback bool
}

// SnapshotResult is the rendered frame.
type SnapshotResult struct {
	Image    []byte
	Mime     string
	Width    int
	Height   int
	Warnings []string
	At       float64
}

// Snapshot renders one frame of the timeline to JPEG using the Chromium render host.
func Snapshot(ctx context.Context, host *render.Host, opts SnapshotOptions) (*SnapshotResult, error) {
	doc := opts.Doc
	baseDir := ""
	var parseWarnings []string
	if doc == nil {
		if strings.TrimSpace(opts.DocumentPath) == "" {
			return nil, errors.New("DocumentPath or Doc is required")
		}
		loaded, warnings, err := Load(opts.DocumentPath)
		if err != nil {
			return nil, err
		}
		doc = loaded
		parseWarnings = warnings
		baseDir = SourceDir(opts.DocumentPath)
	} else if opts.DocumentPath != "" {
		baseDir = SourceDir(opts.DocumentPath)
	}
	if baseDir != "" {
		if abs, aerr := pathx.Abs(baseDir); aerr == nil {
			baseDir = abs
		}
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	if err := FontPolicyError(doc, baseDir, opts.AllowFontFallback); err != nil {
		return nil, err
	}
	motionSources := MotionSourcesForDocument(doc, baseDir)
	job := map[string]any{
		"clips":            doc.RenderClips(baseDir),
		"overlays":         doc.RenderOverlays(baseDir),
		"width":            doc.Width,
		"height":           doc.Height,
		"at":               opts.At,
		"motionComponents": motionSources,
	}
	if fd := ProjectFontDir(baseDir); fd != "" {
		job["fontDirectory"] = fd
	}
	if opts.MaxEdge > 0 {
		job["maxEdge"] = opts.MaxEdge
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("start page server: %w", err)
	}
	fonts, fontFiles := collectProjectFonts(baseDir)
	base := "http://" + ln.Addr().String()
	AttachMotionAssetBases(motionSources, base)
	jobJSON, err := json.Marshal(job)
	if err != nil {
		return nil, err
	}
	srv := &http.Server{Handler: withRenderAssets(snapshotHandler(fonts, fontFiles), baseDir)}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	sess, err := host.Session(ctx)
	if err != nil {
		return nil, err
	}
	page, err := sess.NewPage(ctx)
	if err != nil {
		return nil, err
	}
	defer page.Close()
	if err := page.Navigate(ctx, base+"/page.html"); err != nil {
		return nil, err
	}
	if err := page.WaitFor(ctx, `document.readyState === "complete" && typeof window.__snapshot === 'function'`); err != nil {
		return nil, err
	}
	raw, err := page.Eval(ctx, "window.__snapshot("+string(jobJSON)+")")
	if err != nil {
		return nil, err
	}
	if errsRaw, eerr := page.Eval(ctx, "JSON.stringify(window.__vivatFontErrors || [])"); eerr == nil {
		var fontErrs []string
		if json.Unmarshal([]byte(errsRaw), &fontErrs) == nil {
			for _, msg := range fontErrs {
				if strings.TrimSpace(msg) != "" {
					parseWarnings = append(parseWarnings, "font load failed: "+msg)
				}
			}
		}
	}
	var answer struct {
		OK       bool     `json:"ok"`
		DataURL  string   `json:"dataUrl"`
		Width    int      `json:"width"`
		Height   int      `json:"height"`
		Warnings []string `json:"warnings"`
		Message  string   `json:"message"`
	}
	if err := json.Unmarshal([]byte(raw), &answer); err != nil {
		return nil, fmt.Errorf("decode snapshot answer: %w (%s)", err, truncate(raw, 400))
	}
	if !answer.OK {
		return &SnapshotResult{Warnings: append(parseWarnings, answer.Warnings...), At: opts.At}, fmt.Errorf("snapshot failed: %s", firstNonEmpty(answer.Message, "unknown error"))
	}
	mime, data, err := decodeImageDataURL(answer.DataURL)
	if err != nil {
		return nil, err
	}
	return &SnapshotResult{
		Image:    data,
		Mime:     mime,
		Width:    answer.Width,
		Height:   answer.Height,
		Warnings: append(parseWarnings, answer.Warnings...),
		At:       opts.At,
	}, nil
}

func snapshotHandler(fonts []projectFontAsset, fontFiles map[string]string) http.Handler {
	mux := http.NewServeMux()
	page := snapshotPageHTMLFor(fontFaceStyle(fonts), fontLoadBootstrap("/snapshot-page.js", fonts))
	mux.HandleFunc("/page.html", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})
	mux.HandleFunc("/fonts/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/fonts/")
		path, ok := fontFiles[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if strings.HasSuffix(strings.ToLower(name), ".otf") {
			w.Header().Set("Content-Type", "font/otf")
		} else {
			w.Header().Set("Content-Type", "font/ttf")
		}
		_, _ = w.Write(data)
	})
	mux.HandleFunc("/snapshot-page.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		_, _ = w.Write(snapshotPageBundle)
	})
	mux.HandleFunc("/file", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("path")
		if strings.TrimSpace(p) == "" {
			http.Error(w, "missing path", http.StatusBadRequest)
			return
		}
		data, err := os.ReadFile(p)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(data)
	})
	return mux
}

func decodeImageDataURL(value string) (string, []byte, error) {
	header, body, ok := strings.Cut(value, ",")
	if !ok || !strings.HasPrefix(header, "data:") || !strings.HasSuffix(strings.ToLower(header), ";base64") {
		return "", nil, errors.New("snapshot did not return a base64 data URL")
	}
	mime := strings.TrimSuffix(strings.TrimPrefix(header, "data:"), ";base64")
	data, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		return "", nil, fmt.Errorf("decode snapshot image: %w", err)
	}
	return mime, data, nil
}

func truncate(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return s[:limit] + "…"
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
