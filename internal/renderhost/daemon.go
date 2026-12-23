package renderhost

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
	"github.com/vivat-ai/vivat/internal/version"
)

// renderOps is the set of operations the daemon performs with its warm host.
type renderOps interface {
	snapshot(ctx context.Context, opts timeline.SnapshotOptions) (*timeline.SnapshotResult, error)
	export(ctx context.Context, opts timeline.ExportOptions) (*timeline.ExportResult, error)
	storyboard(ctx context.Context, opts timeline.StoryboardOptions) (*timeline.StoryboardResult, error)
}

type timelineOps struct{ host *render.Host }

func (o timelineOps) snapshot(ctx context.Context, opts timeline.SnapshotOptions) (*timeline.SnapshotResult, error) {
	return timeline.Snapshot(ctx, o.host, opts)
}

func (o timelineOps) export(ctx context.Context, opts timeline.ExportOptions) (*timeline.ExportResult, error) {
	return timeline.Export(ctx, o.host, opts)
}

func (o timelineOps) storyboard(ctx context.Context, opts timeline.StoryboardOptions) (*timeline.StoryboardResult, error) {
	return timeline.Storyboard(ctx, o.host, opts)
}

type daemon struct {
	token  string
	port   int
	ops    renderOps
	idle   time.Duration
	last   atomic.Int64 // unix nanos of the last activity
	active atomic.Int32 // requests in flight

	stopOnce sync.Once
	stopCh   chan struct{}
}

func (d *daemon) touch() { d.last.Store(time.Now().UnixNano()) }

func (d *daemon) requestStop() {
	d.stopOnce.Do(func() { close(d.stopCh) })
}

func (d *daemon) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := ""
		if h := r.Header.Get("Authorization"); len(h) > len("Bearer ") && h[:len("Bearer ")] == "Bearer " {
			got = h[len("Bearer "):]
		}
		if subtle.ConstantTimeCompare([]byte(got), []byte(d.token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (d *daemon) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok": true, "protocol": Protocol, "pid": os.Getpid(), "version": version.Version,
	})
}

func (d *daemon) handleShutdown(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
	d.requestStop()
}

func (d *daemon) writeError(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/octet-stream")
	_ = writeFrame(w, response{OK: false, Error: msg}, nil)
}

func (d *daemon) handleRender(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	op := r.URL.Path[len("/render/"):]
	d.active.Add(1)
	defer d.active.Add(-1)
	d.touch()
	defer d.touch()

	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		d.writeError(w, "read request: "+err.Error())
		return
	}
	ctx := r.Context()
	var meta response
	var payload []byte
	switch op {
	case "snapshot":
		var opts timeline.SnapshotOptions
		if err := json.Unmarshal(body, &opts); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.snapshot(ctx, opts)
		if res != nil {
			meta.Snapshot = &SnapshotMeta{Mime: res.Mime, Width: res.Width, Height: res.Height, At: res.At, Warnings: res.Warnings}
			payload = res.Image
		}
		if rerr != nil {
			meta.Error = rerr.Error()
		} else {
			meta.OK = true
		}
	case "export":
		var opts timeline.ExportOptions
		if err := json.Unmarshal(body, &opts); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.export(ctx, opts)
		if rerr != nil {
			meta.Error = rerr.Error()
		} else if res != nil {
			meta.OK = true
			meta.Export = &ExportMeta{
				Mime: res.Mime, Container: res.Container, Bytes: res.Bytes, Chunks: res.Chunks,
				Duration: res.Duration, Warnings: res.Warnings, Width: res.Width, Height: res.Height,
				FPS: res.FPS, Bitrate: res.Bitrate, Quality: res.Quality,
			}
			payload = res.Data
		} else {
			meta.OK = true
		}
	case "storyboard":
		var opts timeline.StoryboardOptions
		if err := json.Unmarshal(body, &opts); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.storyboard(ctx, opts)
		if rerr != nil {
			meta.Error = rerr.Error()
		} else if res != nil {
			meta.OK = true
			meta.Storyboard = &StoryboardMeta{
				Mime: res.Mime, Width: res.Width, Height: res.Height, Columns: res.Columns,
				Times: res.Times, Warnings: res.Warnings,
			}
			payload = res.Image
		} else {
			meta.OK = true
		}
	default:
		d.writeError(w, "unknown render op "+op)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_ = writeFrame(w, meta, payload)
}

// Serve runs the render daemon until it is told to stop, its browser host
// fails to start, or it has been idle for VIVAT_RENDER_DAEMON_IDLE. It is the
// hidden `vivat __render-host` entry point; returns the process exit code.
func Serve() int {
	return serveWith(timelineOpsFor, os.Stderr)
}

func timelineOpsFor() (renderOps, func(), error) {
	host, err := render.Shared()
	if err != nil {
		return nil, nil, err
	}
	return timelineOps{host: host}, render.CloseShared, nil
}

func serveWith(openOps func() (renderOps, func(), error), logw io.Writer) int {
	ops, closeOps, err := openOps()
	if err != nil {
		fmt.Fprintln(logw, "render host:", err)
		return 1
	}
	if closeOps != nil {
		defer closeOps()
	}
	token, err := randomToken()
	if err != nil {
		fmt.Fprintln(logw, "render host:", err)
		return 1
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(logw, "render host:", err)
		return 1
	}
	port := ln.Addr().(*net.TCPAddr).Port
	d := &daemon{token: token, port: port, ops: ops, idle: idleTimeout(), stopCh: make(chan struct{})}
	d.touch()

	mux := http.NewServeMux()
	mux.HandleFunc("/health", d.auth(d.handleHealth))
	mux.HandleFunc("/shutdown", d.auth(d.handleShutdown))
	mux.HandleFunc("/render/", d.auth(d.handleRender))
	srv := &http.Server{Handler: mux}

	ident, ierr := currentIdentity()
	if ierr != nil {
		fmt.Fprintln(logw, "render host:", ierr)
		return 1
	}
	sc := ident
	sc.Port = port
	sc.Token = token
	sc.PID = os.Getpid()
	sc.StartedAt = time.Now().UTC().Format(time.RFC3339)
	if err := writeSidecar(sc); err != nil {
		fmt.Fprintln(logw, "render host:", err)
		return 1
	}
	defer removeSidecarIfOwner(token)

	// Two CLIs may race to spawn a daemon; whoever wrote the sidecar last
	// owns it, the other exits as soon as it notices.
	if !sidecarOwnedBy(token) {
		return 0
	}

	sigCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	// Also the cadence of the sidecar-ownership check (1s: one small file read).
	idleCheck := time.Second
	if d.idle > 0 && d.idle/4 < idleCheck {
		idleCheck = d.idle / 4
	}
	if idleCheck < 100*time.Millisecond {
		idleCheck = 100 * time.Millisecond
	}
	ticker := time.NewTicker(idleCheck)
	defer ticker.Stop()

	shutdown := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			_ = srv.Close()
		}
	}
	for {
		select {
		case <-d.stopCh:
			shutdown()
			return 0
		case <-sigCtx.Done():
			shutdown()
			return 0
		case err := <-serveErr:
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				fmt.Fprintln(logw, "render host:", err)
				return 1
			}
			return 0
		case now := <-ticker.C:
			if !sidecarOwnedBy(token) {
				// Someone replaced or cleaned the sidecar (rebuild, another daemon).
				shutdown()
				return 0
			}
			if d.idle > 0 && d.active.Load() == 0 {
				last := time.Unix(0, d.last.Load())
				if now.Sub(last) >= d.idle {
					shutdown()
					return 0
				}
			}
		}
	}
}
