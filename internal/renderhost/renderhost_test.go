package renderhost

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/timeline"
)

type fakeOps struct {
	mu sync.Mutex

	snapOpts timeline.SnapshotOptions
	snapOut  *timeline.SnapshotResult
	snapErr  error

	exportOpts timeline.ExportOptions
	exportOut  *timeline.ExportResult
	exportErr  error

	storyboardOpts timeline.StoryboardOptions
	storyboardOut  *timeline.StoryboardResult
	storyboardErr  error

	calls int
}

func (f *fakeOps) snapshot(_ context.Context, opts timeline.SnapshotOptions) (*timeline.SnapshotResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.snapOpts = opts
	return f.snapOut, f.snapErr
}

func (f *fakeOps) export(_ context.Context, opts timeline.ExportOptions) (*timeline.ExportResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.exportOpts = opts
	return f.exportOut, f.exportErr
}

func (f *fakeOps) storyboard(_ context.Context, opts timeline.StoryboardOptions) (*timeline.StoryboardResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.storyboardOpts = opts
	return f.storyboardOut, f.storyboardErr
}

func (f *fakeOps) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// startFakeDaemon serves the daemon handlers with fake ops and writes the
// sidecar for the current (test) binary identity, so Try* connects to it
// without spawning anything.
func startFakeDaemon(t *testing.T, ops renderOps, token string) *daemon {
	t.Helper()
	d := &daemon{token: token, ops: ops, stopCh: make(chan struct{})}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", d.auth(d.handleHealth))
	mux.HandleFunc("/shutdown", d.auth(d.handleShutdown))
	mux.HandleFunc("/render/", d.auth(d.handleRender))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	d.port = ln.Addr().(*net.TCPAddr).Port
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	ident, err := currentIdentity()
	if err != nil {
		t.Fatal(err)
	}
	sc := ident
	sc.Port = d.port
	sc.Token = token
	sc.PID = os.Getpid()
	if err := writeSidecar(sc); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = srv.Close()
		removeSidecarIfOwner(token)
	})
	return d
}

func TestTrySnapshotUsesWarmDaemon(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	ops := &fakeOps{snapOut: &timeline.SnapshotResult{
		Image: []byte("JPEGDATA"), Mime: "image/jpeg", Width: 640, Height: 360, At: 1.5, Warnings: []string{"w1"},
	}}
	startFakeDaemon(t, ops, "tok-1")

	res, handled, err := TrySnapshot(context.Background(), timeline.SnapshotOptions{DocumentPath: "relative/dir", At: 1.5})
	if err != nil || !handled {
		t.Fatalf("TrySnapshot handled=%v err=%v", handled, err)
	}
	if !bytes.Equal(res.Image, []byte("JPEGDATA")) || res.Mime != "image/jpeg" || res.Width != 640 || res.Height != 360 || res.At != 1.5 {
		t.Fatalf("result = %+v", res)
	}
	if len(res.Warnings) != 1 || res.Warnings[0] != "w1" {
		t.Fatalf("warnings = %v", res.Warnings)
	}
	if !filepath.IsAbs(ops.snapOpts.DocumentPath) || ops.snapOpts.At != 1.5 {
		t.Fatalf("daemon received options = %+v", ops.snapOpts)
	}
}

func TestTryExportAndStoryboardRoundTripPayloads(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	media := bytes.Repeat([]byte{0xAB, 0xCD}, 300000) // 600 KB
	ops := &fakeOps{
		exportOut: &timeline.ExportResult{
			Data: media, Mime: "video/mp4", Container: "mp4", Bytes: len(media), Chunks: 3,
			Duration: 5, Width: 1080, Height: 1920, FPS: 30, Bitrate: 6000000, Quality: "high",
		},
		storyboardOut: &timeline.StoryboardResult{
			Image: []byte("PNGSHEET"), Mime: "image/png", Width: 1280, Height: 640, Columns: 4,
			Times: []float64{0, 1, 2},
		},
	}
	startFakeDaemon(t, ops, "tok-2")

	res, handled, err := TryExport(context.Background(), timeline.ExportOptions{DocumentPath: "dir", Container: "mp4"})
	if err != nil || !handled {
		t.Fatalf("TryExport handled=%v err=%v", handled, err)
	}
	if !bytes.Equal(res.Data, media) || res.Container != "mp4" || res.Chunks != 3 || res.Width != 1080 || res.FPS != 30 || res.Quality != "high" {
		t.Fatalf("export result = %+v (data %d bytes)", res, len(res.Data))
	}
	if ops.exportOpts.DocumentPath != mustAbs(t, "dir") || ops.exportOpts.Doc != nil {
		t.Fatalf("daemon export options = %+v", ops.exportOpts)
	}

	sb, handled, err := TryStoryboard(context.Background(), timeline.StoryboardOptions{DocumentPath: "dir", Every: 1})
	if err != nil || !handled {
		t.Fatalf("TryStoryboard handled=%v err=%v", handled, err)
	}
	if !bytes.Equal(sb.Image, []byte("PNGSHEET")) || sb.Columns != 4 || len(sb.Times) != 3 || sb.Width != 1280 {
		t.Fatalf("storyboard result = %+v", sb)
	}
}

func TestDaemonRenderErrorIsHandledNotFallback(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	ops := &fakeOps{
		snapOut: &timeline.SnapshotResult{Warnings: []string{"font missing"}},
		snapErr: errors.New("snapshot failed: font missing"),
	}
	startFakeDaemon(t, ops, "tok-3")

	res, handled, err := TrySnapshot(context.Background(), timeline.SnapshotOptions{DocumentPath: "dir"})
	if !handled {
		t.Fatal("a daemon-reported render error must be handled, not retried locally")
	}
	if err == nil || err.Error() != "snapshot failed: font missing" {
		t.Fatalf("err = %v", err)
	}
	if res == nil || len(res.Warnings) != 1 {
		t.Fatalf("partial result = %+v", res)
	}
}

func TestTryDisabledByEnv(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_RENDER_DAEMON", "0")
	ops := &fakeOps{}
	startFakeDaemon(t, ops, "tok-4")

	_, handled, err := TrySnapshot(context.Background(), timeline.SnapshotOptions{DocumentPath: "dir"})
	if handled || err != nil {
		t.Fatalf("disabled daemon must return (handled=false, nil); got %v %v", handled, err)
	}
	if ops.callCount() != 0 {
		t.Fatal("disabled daemon must not be called")
	}
}

func TestTryFallsBackWhenDaemonIsGone(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	// A sidecar matching this binary that points at a port nobody listens on.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	ident, err := currentIdentity()
	if err != nil {
		t.Fatal(err)
	}
	ident.Port = deadPort
	ident.Token = "stale-token"
	if err := writeSidecar(ident); err != nil {
		t.Fatal(err)
	}

	_, handled, err := TrySnapshot(context.Background(), timeline.SnapshotOptions{DocumentPath: "dir"})
	if handled || err != nil {
		t.Fatalf("unreachable daemon must fall back to local render; got handled=%v err=%v", handled, err)
	}
	if _, ok := readSidecar(); ok {
		t.Fatal("stale sidecar should be removed after the daemon proved unreachable")
	}
}

func TestIdleDaemonExitsAndRemovesSidecar(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_RENDER_DAEMON_IDLE", "300ms")
	done := make(chan int, 1)
	go func() {
		done <- serveWith(func() (renderOps, func(), error) {
			return &fakeOps{}, func() {}, nil
		}, io.Discard)
	}()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if sc, ok := readSidecar(); ok && sc.Port > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("daemon did not write its sidecar")
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("idle daemon exit code = %d", code)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("daemon did not exit after the idle timeout")
	}
	if _, ok := readSidecar(); ok {
		t.Fatal("idle exit must remove its sidecar")
	}
}

func TestDaemonExitsWhenSidecarTakenOver(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_RENDER_DAEMON_IDLE", "0")
	done := make(chan int, 1)
	go func() {
		done <- serveWith(func() (renderOps, func(), error) {
			return &fakeOps{}, func() {}, nil
		}, io.Discard)
	}()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if sc, ok := readSidecar(); ok && sc.Token != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("daemon did not write its sidecar")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Another daemon (e.g. from a newer binary) takes over the sidecar.
	other := Sidecar{Protocol: Protocol, Port: 65000, Token: "other-token"}
	if err := writeSidecar(other); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("daemon did not exit after its sidecar was replaced")
	}
	if sc, ok := readSidecar(); !ok || sc.Token != "other-token" {
		t.Fatal("exiting daemon must not remove a sidecar owned by another token")
	}
}

func mustAbs(t *testing.T, p string) string {
	t.Helper()
	abs, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}
