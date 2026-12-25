package embed

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
)

// localQueue serializes local embedding runs inside one process; a lock file
// ($VIVAT_HOME/models/embed/.embed.lock) serializes them across processes too.
// Waiting callers leave on ctx cancellation/timeout.
var localQueue = make(chan struct{}, 1)

func acquireLocal(ctx context.Context, home string) (release func(), queued time.Duration, err error) {
	t0 := time.Now()
	select {
	case localQueue <- struct{}{}:
	case <-ctx.Done():
		return nil, time.Since(t0), ctx.Err()
	}
	if err := os.MkdirAll(Dir(home), 0o755); err != nil {
		<-localQueue
		return nil, time.Since(t0), err
	}
	fl := flock.New(filepath.Join(Dir(home), ".embed.lock"))
	ok, lerr := fl.TryLockContext(ctx, 100*time.Millisecond)
	if lerr != nil || !ok {
		<-localQueue
		if lerr == nil {
			lerr = errors.New("lock busy")
		}
		if errors.Is(lerr, context.Canceled) || errors.Is(lerr, context.DeadlineExceeded) {
			return nil, time.Since(t0), lerr
		}
		return nil, time.Since(t0), fmt.Errorf("local embedding queue: %w", lerr)
	}
	queued = time.Since(t0)
	return func() {
		_ = fl.Unlock()
		<-localQueue
	}, queued, nil
}
