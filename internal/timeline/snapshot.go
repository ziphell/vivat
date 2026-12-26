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

	"github.com/vivat-ai/vivat/internal/browser"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/render"
)

// snapshotPageBundle is the canvas-compositor snapshot page bundle
// (the embedded timeline runtime).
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
	// Transparent clears the ground to alpha 0 and keeps alpha in the output image (PNG/WebP).
	Transparent bool `json:"transparent,omitempty"`
	// Format picks the encoding: jpeg (default), png or webp. Omitted follows Transparent.
	Format  string `json:"format,omitempty"`
	Timeout time.Duration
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
	results, err := SnapshotTimes(ctx, host, opts, []float64{opts.At})
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, errors.New("snapshot returned no frame")
	}
	return results[0], nil
}

// SnapshotTimes renders several moments of the same document through one Chromium
// page, one local page server and the page's in-memory file cache (the snapshot
// page keeps decoded file bytes for the life of the page). Per-frame work only
// decodes the sample at the requested time, so batches avoid the per-call page
// navigation and bundle load that dominate single-frame snapshots.
func SnapshotTimes(ctx context.Context, host *render.Host, opts SnapshotOptions, ats []float64) ([]*SnapshotResult, error) {
	if len(ats) == 0 {
		return nil, nil
	}
	s, err := openSnapshotSession(ctx, host, opts)
	if err != nil {
		return nil, err
	}
	defer s.close()
	out := make([]*SnapshotResult, 0, len(ats))
	for _, at := range ats {
		res, rerr := s.render(ctx, at)
		if rerr != nil {
			return out, rerr
		}
		out = append(out, res)
	}
	return out, nil
}

type snapshotSession struct {
	page          *browser.Page
	srv           *http.Server
	timeout       time.Duration
	base          map[string]any
	parseWarnings []string
}

func openSnapshotSession(ctx context.Context, host *render.Host, opts SnapshotOptions) (*snapshotSession, error) {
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
	format := strings.ToLower(strings.TrimSpace(opts.Format))
	if format == "jpg" {
		format = "jpeg"
	}
	switch format {
	case "", "jpeg", "png", "webp":
	default:
		return nil, fmt.Errorf("unknown snapshot format %q (jpeg|png|webp)", opts.Format)
	}
	if opts.Transparent && format == "jpeg" {
		return nil, errors.New("transparent snapshots keep alpha; use format png or webp, not jpeg")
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
		"motionComponents": motionSources,
	}
	if fd := ProjectFontDir(baseDir); fd != "" {
		job["fontDirectory"] = fd
	}
	if opts.MaxEdge > 0 {
		job["maxEdge"] = opts.MaxEdge
	}
	if opts.Transparent {
		job["transparent"] = true
	}
	if format != "" {
		job["format"] = format
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("start page server: %w", err)
	}
	fonts, fontFiles := collectProjectFonts(baseDir)
	base := "http://" + ln.Addr().String()
	AttachMotionAssetBases(motionSources, base)
	srv := &http.Server{Handler: withRenderAssets(snapshotHandler(fonts, fontFiles), baseDir)}
	go func() { _ = srv.Serve(ln) }()
	fail := func(err error) (*snapshotSession, error) {
		srv.Close()
		return nil, err
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	setupCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	sess, err := host.Session(setupCtx)
	if err != nil {
		return fail(err)
	}
	page, err := sess.NewPage(setupCtx)
	if err != nil {
		return fail(err)
	}
	if err := page.Navigate(setupCtx, base+"/page.html"); err != nil {
		page.Close()
		return fail(err)
	}
	if err := page.WaitFor(setupCtx, `document.readyState === "complete" && typeof window.__snapshot === 'function'`); err != nil {
		page.Close()
		return fail(err)
	}
	return &snapshotSession{page: page, srv: srv, timeout: timeout, base: job, parseWarnings: parseWarnings}, nil
}

func (s *snapshotSession) close() {
	if s.page != nil {
		s.page.Close()
	}
	if s.srv != nil {
		_ = s.srv.Close()
	}
}

func (s *snapshotSession) render(ctx context.Context, at float64) (*SnapshotResult, error) {
	rctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	job := make(map[string]any, len(s.base)+1)
	for k, v := range s.base {
		job[k] = v
	}
	job["at"] = at
	jobJSON, err := json.Marshal(job)
	if err != nil {
		return nil, err
	}
	raw, err := s.page.Eval(rctx, "window.__snapshot("+string(jobJSON)+")")
	if err != nil {
		return nil, err
	}
	warnings := append([]string(nil), s.parseWarnings...)
	if errsRaw, eerr := s.page.Eval(rctx, "JSON.stringify(window.__vivatFontErrors || [])"); eerr == nil {
		var fontErrs []string
		if json.Unmarshal([]byte(errsRaw), &fontErrs) == nil {
			for _, msg := range fontErrs {
				if strings.TrimSpace(msg) != "" {
					warnings = append(warnings, "font load failed: "+msg)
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
		return &SnapshotResult{Warnings: append(warnings, answer.Warnings...), At: at}, fmt.Errorf("snapshot failed: %s", firstNonEmpty(answer.Message, "unknown error"))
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
		Warnings: append(warnings, answer.Warnings...),
		At:       at,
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
