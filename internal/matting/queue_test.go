package matting

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/render"
)

func waitForPending(t *testing.T, q *serialQueue, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		q.mu.Lock()
		n := len(q.pending)
		q.mu.Unlock()
		if n == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	q.mu.Lock()
	n := len(q.pending)
	q.mu.Unlock()
	if n != want {
		t.Fatalf("pending waiters = %d, want %d", n, want)
	}
}

func TestSerialQueueFIFO(t *testing.T) {
	q := &serialQueue{}
	rel1, wait1, pos1, err := q.acquire(context.Background())
	if err != nil || rel1 == nil {
		t.Fatalf("first acquire: rel=%v err=%v", rel1 != nil, err)
	}
	if wait1 != 0 || pos1 != 0 {
		t.Fatalf("first acquire waited=%v pos=%d, want 0/0", wait1, pos1)
	}

	type turn struct {
		name string
		wait time.Duration
		pos  int
	}
	order := make(chan turn, 2)
	go func() {
		rel, wait, pos, err := q.acquire(context.Background())
		if err != nil {
			order <- turn{name: "err:" + err.Error()}
			return
		}
		order <- turn{name: "second", wait: wait, pos: pos}
		rel()
	}()
	waitForPending(t, q, 1)
	go func() {
		rel, wait, pos, err := q.acquire(context.Background())
		if err != nil {
			order <- turn{name: "err:" + err.Error()}
			return
		}
		order <- turn{name: "third", wait: wait, pos: pos}
		rel()
	}()
	waitForPending(t, q, 2)

	rel1()
	first := <-order
	second := <-order
	if first.name != "second" || first.pos != 1 {
		t.Fatalf("first waiter = %+v, want second pos=1", first)
	}
	if second.name != "third" || second.pos != 2 {
		t.Fatalf("second waiter = %+v, want third pos=2", second)
	}
	if first.wait <= 0 {
		// A waiter granted immediately in the same clock tick may measure 0.
		t.Fatalf("first queued wait should be > 0: %+v %+v", first, second)
	}

	// Queue must be free again after every release.
	rel3, wait3, pos3, err := q.acquire(context.Background())
	if err != nil || rel3 == nil || wait3 != 0 || pos3 != 0 {
		t.Fatalf("acquire after drain: wait=%v pos=%d err=%v", wait3, pos3, err)
	}
	rel3()
}

func TestSerialQueueCancelWhileQueued(t *testing.T) {
	q := &serialQueue{}
	rel1, _, _, err := q.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, _, _, err := q.acquire(ctx)
		done <- err
	}()
	waitForPending(t, q, 1)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("queued acquire error = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("queued acquire did not cancel promptly")
	}
	q.mu.Lock()
	pending := len(q.pending)
	busy := q.busy
	q.mu.Unlock()
	if pending != 0 || !busy {
		t.Fatalf("after cancel pending=%d busy=%v, want 0/true", pending, busy)
	}

	// A later waiter still gets the slot once the holder releases.
	got := make(chan func(), 1)
	go func() {
		rel, _, _, err := q.acquire(context.Background())
		if err == nil {
			got <- rel
		}
	}()
	waitForPending(t, q, 1)
	rel1()
	select {
	case rel := <-got:
		rel()
	case <-time.After(2 * time.Second):
		t.Fatal("waiter did not receive slot after release")
	}
}

func TestSerialQueueCancelAfterGrantReleasesSlot(t *testing.T) {
	q := &serialQueue{}
	rel1, _, _, err := q.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		rel, _, _, err := q.acquire(ctx)
		if rel != nil {
			rel()
		}
		done <- err
	}()
	waitForPending(t, q, 1)
	// Grant the slot to the waiter, then cancel its context so it cannot
	// keep the granted slot; the queue must not stay stuck busy.
	q.mu.Lock()
	turn := q.pending[0]
	q.pending = q.pending[1:]
	turn.granted = true
	q.mu.Unlock()
	cancel()
	close(turn.ready)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("waiter did not finish")
	}
	// Caller must have released the granted slot; release holder too.
	rel1()
	rel2, wait2, pos2, err := q.acquire(context.Background())
	if err != nil || rel2 == nil || wait2 != 0 || pos2 != 0 {
		t.Fatalf("queue remained busy after cancelled grant: wait=%v pos=%d err=%v", wait2, pos2, err)
	}
	rel2()
}

func TestAcquireLocalCutoutSerializesAndCancels(t *testing.T) {
	home := t.TempDir()
	rel1, wait1, pos1, err := acquireLocalCutout(context.Background(), home)
	if err != nil || rel1 == nil || wait1 > 50*time.Millisecond || pos1 != 0 {
		t.Fatalf("first acquire: rel=%v wait=%v pos=%d err=%v", rel1 != nil, wait1, pos1, err)
	}
	defer rel1()
	resCh := make(chan struct {
		wait time.Duration
		pos  int
		err  error
	}, 1)
	go func() {
		rel, wait, pos, err := acquireLocalCutout(context.Background(), home)
		if rel != nil {
			defer rel()
		}
		resCh <- struct {
			wait time.Duration
			pos  int
			err  error
		}{wait, pos, err}
	}()
	waitForPending(t, localCutoutGate, 1)
	time.Sleep(20 * time.Millisecond)
	rel1()
	r := <-resCh
	if r.err != nil || r.pos != 1 || r.wait <= 0 {
		t.Fatalf("second acquire: wait=%v pos=%d err=%v", r.wait, r.pos, r.err)
	}
	if _, err := os.Stat(cutoutLockPath(home)); err != nil {
		t.Fatalf("cutout lock file missing: %v", err)
	}

	// Cancelling while queued returns the context error promptly.
	rel2, _, _, err := acquireLocalCutout(context.Background(), home)
	if err != nil {
		t.Fatal(err)
	}
	defer rel2()
	cctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, wait, _, err := acquireLocalCutout(cctx, home); !errors.Is(err, context.DeadlineExceeded) || wait <= 0 {
		t.Fatalf("queued timeout: wait=%v err=%v", wait, err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("queued timeout did not return promptly")
	}
}

func TestCutoutLocalQueueTimeout(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	spec, ok := LookupModel("birefnet-lite")
	if !ok {
		t.Fatal("birefnet-lite missing")
	}
	sparseFile(t, filepath.Join(Dir(home), spec.File), spec.Bytes)
	for _, rf := range RuntimeFiles {
		sparseFile(t, filepath.Join(RuntimeDir(home), rf.Name), rf.Bytes)
	}
	imgPath := filepath.Join(t.TempDir(), "in.png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imgPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	hold, _, _, err := localCutoutGate.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer hold()

	start := time.Now()
	_, err = CutoutLocal(context.Background(), &render.Host{}, &config.Config{}, imgPath, Options{Timeout: 80 * time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "waiting in the cutout queue") {
		t.Fatalf("CutoutLocal error = %v, want queue timeout", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("CutoutLocal did not time out promptly while queued")
	}
}
