// Package render is vivat's in-process media render host: it boots the system
// Chromium headless (internal/browser) and runs page-level rendering jobs
// (HTML → PNG/JPEG today; timeline snapshot/export pages later).
package render

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/vivat-ai/vivat/internal/browser"
	"github.com/vivat-ai/vivat/internal/pathx"
)

// Host owns a lazily launched headless Chromium session. One Host keeps one
// browser process alive and opens a new page per render, so the browser, GPU
// process and codec initialisation are paid once instead of per call.
type Host struct {
	browserPath string

	mu      sync.Mutex
	session *browser.Session
	shared  bool
}

// New resolves the browser and returns a render host. The browser process is
// only launched on the first render call.
func New() (*Host, error) {
	info := browser.Resolve()
	if !info.Found {
		return nil, errors.New("no Chromium found — set VIVAT_BROWSER_BIN, configure browser.path, or run `vivat browser install`")
	}
	return &Host{browserPath: info.Path}, nil
}

var (
	sharedMu  sync.Mutex
	sharedPtr *Host
)

// Shared returns the process-wide render host used by long-lived entry points
// (the HTTP daemon and the MCP server): the browser stays warm across calls.
// The returned host ignores Close; the process exit stops the browser.
func Shared() (*Host, error) {
	sharedMu.Lock()
	defer sharedMu.Unlock()
	if sharedPtr != nil {
		return sharedPtr, nil
	}
	h, err := New()
	if err != nil {
		return nil, err
	}
	h.shared = true
	sharedPtr = h
	return h, nil
}

// CloseShared stops the shared host's browser, if one is running, and drops
// the shared host. Long-lived entry points (daemon, MCP server) defer it so no
// headless browser outlives the process.
func CloseShared() {
	sharedMu.Lock()
	h := sharedPtr
	sharedPtr = nil
	sharedMu.Unlock()
	if h == nil {
		return
	}
	h.mu.Lock()
	sess := h.session
	h.session = nil
	h.mu.Unlock()
	if sess != nil {
		sess.Close()
	}
}

func (h *Host) ensure(ctx context.Context) (*browser.Session, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.session != nil {
		if h.session.Alive() {
			return h.session, nil
		}
		// The browser process died (crash, external kill): start a fresh one.
		h.session.Close()
		h.session = nil
	}
	sess, err := browser.Open(ctx, h.browserPath)
	if err != nil && ctx.Err() == nil {
		// Headless Edge/Chromium occasionally misses its DevTools endpoint on a
		// cold start. Give it one more launch before surfacing the failure so a
		// first render/check does not fail randomly.
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
		sess, err = browser.Open(ctx, h.browserPath)
	}
	if err != nil {
		return nil, err
	}
	h.session = sess
	return sess, nil
}

// Session returns the (lazily launched) browser session for page-level work.
func (h *Host) Session(ctx context.Context) (*browser.Session, error) {
	return h.ensure(ctx)
}

// Close stops the browser process. Shared hosts ignore Close (they live for
// the process lifetime).
func (h *Host) Close() {
	if h == nil || h.shared {
		return
	}
	h.mu.Lock()
	sess := h.session
	h.session = nil
	h.mu.Unlock()
	if sess != nil {
		sess.Close()
	}
}

// ShotOptions describes one HTML page render.
type ShotOptions struct {
	// HTMLPath is a local HTML file to render (mutually exclusive with HTML).
	HTMLPath string
	// HTML is inline HTML (used when HTMLPath is empty).
	HTML string
	// Width and Height set the viewport (default 1280x720).
	Width  int
	Height int
	// Format is png (default) or jpeg.
	Format string
	// WaitJS is an optional JS boolean expression to wait for before capture.
	WaitJS string
	// Timeout bounds the whole render (default 30s).
	Timeout time.Duration
}

// RenderHTML renders a local HTML page to PNG/JPEG bytes.
func (h *Host) RenderHTML(ctx context.Context, opts ShotOptions) ([]byte, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if opts.Width <= 0 {
		opts.Width = 1280
	}
	if opts.Height <= 0 {
		opts.Height = 720
	}
	format := strings.ToLower(strings.TrimSpace(opts.Format))
	if format == "" {
		format = "png"
	}
	path := strings.TrimSpace(opts.HTMLPath)
	var tmpPath string
	if path == "" {
		if strings.TrimSpace(opts.HTML) == "" {
			return nil, errors.New("either HTMLPath or HTML is required")
		}
		tmp, err := os.CreateTemp("", "vivat-render-*.html")
		if err != nil {
			return nil, err
		}
		tmpPath = tmp.Name()
		if _, err := tmp.WriteString(opts.HTML); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
			return nil, err
		}
		_ = tmp.Close()
		path = tmpPath
		defer os.Remove(tmpPath)
	}
	abs, err := pathx.Abs(path)
	if err != nil {
		return nil, err
	}
	if _, statErr := os.Stat(abs); statErr != nil {
		return nil, fmt.Errorf("html file: %w", statErr)
	}
	// Serve the page (and its sibling assets) over loopback HTTP instead of
	// loading file://: localhost is a secure context and same-origin fetches,
	// modules and media work without file:// restrictions.
	ln, lerr := net.Listen("tcp", "127.0.0.1:0")
	if lerr != nil {
		return nil, fmt.Errorf("start render page server: %w", lerr)
	}
	srv := &http.Server{Handler: http.FileServer(http.Dir(filepath.Dir(abs)))}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()
	pageURL := "http://" + ln.Addr().String() + "/" + url.PathEscape(filepath.Base(abs))
	sess, err := h.ensure(ctx)
	if err != nil {
		return nil, err
	}
	page, err := sess.NewPage(ctx)
	if err != nil {
		return nil, err
	}
	defer page.Close()
	if err := page.SetViewport(ctx, opts.Width, opts.Height); err != nil {
		return nil, err
	}
	if err := page.Navigate(ctx, pageURL); err != nil {
		return nil, err
	}
	if err := page.WaitReady(ctx); err != nil {
		return nil, err
	}
	if err := page.WaitFrames(ctx); err != nil {
		return nil, fmt.Errorf("wait frames: %w", err)
	}
	if strings.TrimSpace(opts.WaitJS) != "" {
		if err := page.WaitFor(ctx, opts.WaitJS); err != nil {
			return nil, err
		}
	}
	return page.Screenshot(ctx, format)
}
