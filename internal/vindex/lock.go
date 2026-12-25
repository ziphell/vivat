package vindex

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
)

// ErrIndexBusy is returned by short non-blocking writers (PruneAsset) when an
// index sync currently holds the index lock.
var ErrIndexBusy = errors.New("vector index is busy (an index sync is running)")

// indexLockWait bounds how long synchronous callers such as asset deletion
// wait for the index lock before giving up (tests shorten it).
var indexLockWait = 2 * time.Second

func indexLockPath(home string) string {
	return filepath.Join(home, "vectors", ".assets.idx.lock")
}

// acquireIndexLock takes the cross-process write lock on the vector index and
// waits until ctx is done. Concurrent index syncs serialize instead of
// clobbering each other's incremental saves (the file itself is replaced
// atomically, so readers never need the lock).
func acquireIndexLock(ctx context.Context, home string) (*flock.Flock, error) {
	if err := os.MkdirAll(filepath.Join(home, "vectors"), 0o755); err != nil {
		return nil, err
	}
	fl := flock.New(indexLockPath(home))
	ok, err := fl.TryLockContext(ctx, 50*time.Millisecond)
	if err != nil {
		_ = fl.Close()
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}
		return nil, err
	}
	if !ok {
		_ = fl.Close()
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}
		return nil, ErrIndexBusy
	}
	return fl, nil
}

// acquireIndexLockShort waits up to indexLockWait and maps the timeout to
// ErrIndexBusy (used by synchronous callers such as asset deletion).
func acquireIndexLockShort(home string) (*flock.Flock, error) {
	ctx, cancel := context.WithTimeout(context.Background(), indexLockWait)
	defer cancel()
	fl, err := acquireIndexLock(ctx, home)
	if err != nil && (errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)) {
		return nil, ErrIndexBusy
	}
	return fl, err
}

func releaseIndexLock(fl *flock.Flock) {
	if fl == nil {
		return
	}
	_ = fl.Unlock()
	_ = fl.Close()
}
