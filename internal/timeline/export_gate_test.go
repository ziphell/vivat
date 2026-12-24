package timeline

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestExportParallelLimitEnv(t *testing.T) {
	cases := []struct {
		raw    string
		legacy string
		want   int
	}{
		{"", "", 1},
		{"3", "", 3},
		{"0", "", 0},
		{"-1", "", -1},
		{"bogus", "", 1},
		{"", "4", 4},  // legacy VIVAT_RENDER_EXPORT_PARALLEL still honoured
		{"2", "4", 2}, // VIVAT_EXPORT_PARALLEL wins
	}
	for _, tc := range cases {
		t.Setenv("VIVAT_EXPORT_PARALLEL", tc.raw)
		t.Setenv("VIVAT_RENDER_EXPORT_PARALLEL", tc.legacy)
		if got := ExportParallelLimit(); got != tc.want {
			t.Errorf("ExportParallelLimit(new=%q, legacy=%q) = %d, want %d", tc.raw, tc.legacy, got, tc.want)
		}
	}
}

func TestExportSlotQueuesAndCancels(t *testing.T) {
	t.Setenv("VIVAT_EXPORT_PARALLEL", "1")
	t.Setenv("VIVAT_RENDER_EXPORT_PARALLEL", "")
	release1, err := acquireExportSlot(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	got2 := make(chan error, 1)
	go func() {
		release, err := acquireExportSlot(ctx2)
		if err == nil {
			release()
		}
		got2 <- err
	}()
	select {
	case err := <-got2:
		t.Fatalf("second slot acquired while first was held: %v", err)
	case <-time.After(120 * time.Millisecond):
	}
	cancel2()
	select {
	case err := <-got2:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("queued slot cancel error = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("canceled queued slot waiter did not return")
	}

	// After the first export finishes the slot is available again immediately.
	release1()
	done := make(chan struct{})
	go func() {
		release3, err := acquireExportSlot(context.Background())
		if err == nil {
			release3()
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("slot not released after first export finished")
	}
}
