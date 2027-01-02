package matting

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/gofrs/flock"
)

// A local cutout page holds roughly 2 GB of private working set while the
// onnxruntime-web WASM model and its activation arena are alive, so only one
// local cutout may run at a time. serialQueue grants slots in FIFO order and
// lets queued callers drop out when their context is cancelled.
type cutoutTurn struct {
	ready   chan struct{}
	granted bool
}

type serialQueue struct {
	mu      sync.Mutex
	busy    bool
	pending []*cutoutTurn
}

// acquire waits for a slot. It returns the release function, how long the
// call waited, and its 1-based queue position (0 when it did not wait).
func (q *serialQueue) acquire(ctx context.Context) (release func(), waited time.Duration, position int, err error) {
	start := time.Now()
	if err := ctx.Err(); err != nil {
		return nil, 0, 0, err
	}
	q.mu.Lock()
	if !q.busy {
		q.busy = true
		q.mu.Unlock()
		return q.release, 0, 0, nil
	}
	t := &cutoutTurn{ready: make(chan struct{})}
	q.pending = append(q.pending, t)
	position = len(q.pending)
	q.mu.Unlock()

	select {
	case <-t.ready:
		if cerr := ctx.Err(); cerr != nil {
			q.release()
			return nil, time.Since(start), position, cerr
		}
		return q.release, time.Since(start), position, nil
	case <-ctx.Done():
		q.mu.Lock()
		granted := t.granted
		if !granted {
			for i, p := range q.pending {
				if p == t {
					q.pending = append(q.pending[:i], q.pending[i+1:]...)
					break
				}
			}
		}
		q.mu.Unlock()
		if granted {
			// The slot was handed over just as ctx was cancelled; pass it on.
			q.release()
		}
		return nil, time.Since(start), position, ctx.Err()
	}
}

func (q *serialQueue) release() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.pending) > 0 {
		next := q.pending[0]
		q.pending = q.pending[1:]
		next.granted = true
		close(next.ready)
		return
	}
	q.busy = false
}

// localCutoutGate serializes local cutout runs within this process.
var localCutoutGate = &serialQueue{}

// cutoutLockPath is the cross-process lock file that serializes local cutout
// runs across CLI processes / daemons sharing the same VIVAT_HOME.
func cutoutLockPath(home string) string { return filepath.Join(Dir(home), ".cutout.lock") }

// acquireLocalCutout waits for both the in-process FIFO slot and the
// cross-process lock file. waited includes time spent waiting for either.
func acquireLocalCutout(ctx context.Context, home string) (release func(), waited time.Duration, position int, err error) {
	gateRelease, gateWait, position, gerr := localCutoutGate.acquire(ctx)
	if gerr != nil {
		return nil, gateWait, position, gerr
	}
	lockPath := cutoutLockPath(home)
	if merr := os.MkdirAll(filepath.Dir(lockPath), 0o755); merr != nil {
		gateRelease()
		return nil, gateWait, position, merr
	}
	fl := flock.New(lockPath)
	lockStart := time.Now()
	locked, lerr := fl.TryLockContext(ctx, 50*time.Millisecond)
	lockWait := time.Since(lockStart)
	if lerr != nil || !locked {
		_ = fl.Close()
		gateRelease()
		if lerr != nil {
			return nil, gateWait + lockWait, position, lerr
		}
		return nil, gateWait + lockWait, position, ctx.Err()
	}
	// Contended flock waits at least one retry delay; a sub-millisecond first
	// attempt is just lock setup overhead, not queue time.
	waited = gateWait
	if lockWait >= 50*time.Millisecond {
		waited += lockWait
	}
	released := false
	return func() {
		if released {
			return
		}
		released = true
		_ = fl.Unlock()
		_ = fl.Close()
		gateRelease()
	}, waited, position, nil
}
