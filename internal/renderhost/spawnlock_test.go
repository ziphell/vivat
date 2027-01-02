package renderhost

import (
	"context"
	"testing"
	"time"
)

// The spawn lock lets one CLI spawn the daemon while a concurrent CLI waits
// for it and then reuses the sidecar the winner wrote.
func TestSpawnLockSerializesSpawners(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())

	release, err := acquireSpawnLock(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := acquireSpawnLock(ctx); err == nil {
		t.Fatal("second acquire succeeded while the lock was held")
	}
	if time.Since(start) < 80*time.Millisecond {
		t.Fatalf("second acquire returned too early (%v) — it must wait for the lock", time.Since(start))
	}
	release()

	// Released: the next spawner gets the lock.
	release2, err := acquireSpawnLock(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release2()
}
