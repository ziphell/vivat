package renderhost

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/timeline"
)

func TestExportParallelEnv(t *testing.T) {
	cases := []struct {
		raw  string
		want int
	}{
		{"", 1},
		{"1", 1},
		{"3", 3},
		{"0", 0},
		{"-2", -2},
		{"bogus", 1},
	}
	for _, tc := range cases {
		t.Setenv("VIVAT_RENDER_EXPORT_PARALLEL", tc.raw)
		if got := exportParallel(); got != tc.want {
			t.Errorf("exportParallel(%q) = %d, want %d", tc.raw, got, tc.want)
		}
	}
}

// One slot means a second export waits until the first finishes; canceling the
// queued request while it waits returns promptly without disturbing the first.
func TestExportConcurrencyLimitQueuesSecondExport(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	entered := make(chan struct{}, 4)
	release := make(chan struct{})
	var running, maxRunning atomic.Int32
	ops := &fakeOps{
		exportOut: &timeline.ExportResult{Data: []byte("MP4"), Mime: "video/mp4", Container: "mp4"},
	}
	ops.exportHook = func() {
		n := running.Add(1)
		for {
			m := maxRunning.Load()
			if n <= m || maxRunning.CompareAndSwap(m, n) {
				break
			}
		}
		entered <- struct{}{}
		<-release
		running.Add(-1)
	}
	startFakeDaemonSlots(t, ops, "tok-slots", make(chan struct{}, 1))

	firstDone := make(chan error, 1)
	go func() {
		_, handled, err := TryExport(context.Background(), timeline.ExportOptions{DocumentPath: "first", Container: "mp4"})
		if err == nil && !handled {
			err = errors.New("first export not handled by daemon")
		}
		firstDone <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first export never started")
	}

	ctxB, cancelB := context.WithCancel(context.Background())
	secondDone := make(chan error, 1)
	go func() {
		_, handled, err := TryExport(ctxB, timeline.ExportOptions{DocumentPath: "second", Container: "mp4"})
		if err == nil {
			err = errors.New("canceled queued export returned nil error")
		} else if !handled {
			err = errors.New("canceled queued export looked like an unavailable daemon (would fall back in-process)")
		} else {
			err = nil // handled=true with an error is the expected "canceled" outcome
		}
		secondDone <- err
	}()
	select {
	case <-entered:
		t.Fatal("second export started while the only export slot was busy")
	case <-time.After(250 * time.Millisecond):
	}

	cancelB()
	select {
	case err := <-secondDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("canceled queued export did not return")
	}
	// Give the daemon a moment to observe the closed connection so the
	// canceled waiter leaves the queue before the slot is released.
	time.Sleep(150 * time.Millisecond)

	close(release)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first export failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first export did not finish")
	}
	if got := maxRunning.Load(); got != 1 {
		t.Fatalf("max concurrent exports = %d, want 1", got)
	}
	if got := ops.callCount(); got != 1 {
		t.Fatalf("export calls = %d, want 1 (second was canceled while queued)", got)
	}
}

// OutFile mode: the daemon returns no payload (the file is written directly)
// and the client reports the absolute output path; both file paths reach the
// daemon absolute so it writes them in the caller's working directory terms.
func TestTryExportOutFileMode(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	ops := &fakeOps{exportOut: &timeline.ExportResult{Data: nil, Bytes: 4096, Mime: "video/mp4", Container: "mp4"}}
	startFakeDaemon(t, ops, "tok-outfile")
	outFile := filepath.Join(t.TempDir(), "film.mp4")
	progressFile := filepath.Join(t.TempDir(), "film.progress")
	res, handled, err := TryExport(context.Background(), timeline.ExportOptions{
		DocumentPath: "dir", Container: "mp4", OutFile: outFile, ProgressFile: progressFile,
	})
	if err != nil || !handled || res == nil {
		t.Fatalf("TryExport handled=%v err=%v res=%v", handled, err, res)
	}
	if res.Path != mustAbs(t, outFile) || len(res.Data) != 0 || res.Bytes != 4096 {
		t.Fatalf("result = Path %q Data %d bytes=%d", res.Path, len(res.Data), res.Bytes)
	}
	if ops.exportOpts.OutFile != mustAbs(t, outFile) || ops.exportOpts.ProgressFile != mustAbs(t, progressFile) {
		t.Fatalf("daemon options OutFile=%q ProgressFile=%q", ops.exportOpts.OutFile, ops.exportOpts.ProgressFile)
	}
}
