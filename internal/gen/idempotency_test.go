package gen

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestReserveIdempotencyReplayConflictAndAuto(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := jobs.NewStore(config.Home())

	req := Request{Capability: protocol.CapabilityText, ProviderID: "p", Model: "m", Prompt: "hello", IdempotencyKey: "fixed-key-001"}
	res, err := ReserveIdempotency(&req)
	if err != nil || res == nil || res.Replayed || res.JobID == "" || req.IdempotencyKey != "fixed-key-001" {
		t.Fatalf("fresh reservation = %+v, req key %q, err %v", res, req.IdempotencyKey, err)
	}
	if err := store.Save(jobs.Job{ID: res.JobID, Kind: "generate", Status: jobs.StatusRunning, IdempotencyKey: res.Key}); err != nil {
		t.Fatal(err)
	}
	// Running job replays instead of submitting again.
	again := req
	again.JobID = ""
	res2, err := ReserveIdempotency(&again)
	if err != nil || res2 == nil || !res2.Replayed || res2.JobID != res.JobID || res2.Job == nil || res2.Job.Status != jobs.StatusRunning {
		t.Fatalf("running replay = %+v, err %v", res2, err)
	}
	if err := store.Save(jobs.Job{ID: res.JobID, Kind: "generate", Status: jobs.StatusSucceeded, IdempotencyKey: res.Key}); err != nil {
		t.Fatal(err)
	}
	res3, err := ReserveIdempotency(&again)
	if err != nil || res3 == nil || !res3.Replayed || res3.JobID != res.JobID || res3.Job.Status != jobs.StatusSucceeded {
		t.Fatalf("succeeded replay = %+v, err %v", res3, err)
	}
	// Same key, different request content → conflict.
	other := Request{Capability: protocol.CapabilityText, ProviderID: "p", Model: "m", Prompt: "different", IdempotencyKey: "fixed-key-001"}
	if _, err := ReserveIdempotency(&other); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("conflict err = %v, want ErrIdempotencyConflict", err)
	}

	// auto derives a stable key from request content and replays it.
	autoReq := Request{Capability: protocol.CapabilityText, ProviderID: "p", Model: "m", Prompt: "a cat", IdempotencyKey: "auto"}
	autoRes, err := ReserveIdempotency(&autoReq)
	if err != nil || autoRes == nil || autoRes.Replayed || !strings.HasPrefix(autoRes.Key, "vivat-") {
		t.Fatalf("auto reservation = %+v, err %v", autoRes, err)
	}
	if err := store.Save(jobs.Job{ID: autoRes.JobID, Kind: "generate", Status: jobs.StatusSucceeded, IdempotencyKey: autoRes.Key}); err != nil {
		t.Fatal(err)
	}
	autoAgain := Request{Capability: protocol.CapabilityText, ProviderID: "p", Model: "m", Prompt: "a cat", IdempotencyKey: "auto"}
	autoReplay, err := ReserveIdempotency(&autoAgain)
	if err != nil || autoReplay == nil || !autoReplay.Replayed || autoReplay.JobID != autoRes.JobID || autoAgain.IdempotencyKey != autoRes.Key {
		t.Fatalf("auto replay = %+v, err %v", autoReplay, err)
	}
	autoOther := Request{Capability: protocol.CapabilityText, ProviderID: "p", Model: "m", Prompt: "a dog", IdempotencyKey: "auto"}
	autoFresh, err := ReserveIdempotency(&autoOther)
	if err != nil || autoFresh == nil || autoFresh.Replayed || autoFresh.Key == autoRes.Key {
		t.Fatalf("auto different content = %+v, err %v", autoFresh, err)
	}
}

func TestReserveIdempotencyRetriesAfterFailedJob(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := jobs.NewStore(config.Home())

	req := Request{Capability: protocol.CapabilityImage, ProviderID: "p", Model: "m", Prompt: "x", IdempotencyKey: "retry-key-001"}
	res, err := ReserveIdempotency(&req)
	if err != nil || res == nil || res.Replayed {
		t.Fatalf("fresh = %+v, err %v", res, err)
	}
	if err := store.Save(jobs.Job{ID: res.JobID, Kind: "generate", Status: jobs.StatusFailed, Error: "boom"}); err != nil {
		t.Fatal(err)
	}
	req2 := req
	req2.JobID = ""
	res2, err := ReserveIdempotency(&req2)
	if err != nil || res2 == nil || res2.Replayed || res2.JobID == res.JobID {
		t.Fatalf("retry after failure = %+v, err %v", res2, err)
	}
	if err := store.Save(jobs.Job{ID: res2.JobID, Kind: "generate", Status: jobs.StatusSucceeded}); err != nil {
		t.Fatal(err)
	}
	// The replaced record now replays the new job.
	req3 := req
	req3.JobID = ""
	res3, err := ReserveIdempotency(&req3)
	if err != nil || res3 == nil || !res3.Replayed || res3.JobID != res2.JobID {
		t.Fatalf("replay after retry = %+v, err %v", res3, err)
	}
}

func TestReserveIdempotencyStaleRecordAndNoKey(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())

	// No key: nothing to reserve.
	none, err := ReserveIdempotency(&Request{Prompt: "hi"})
	if none != nil || err != nil {
		t.Fatalf("no key = %+v, err %v", none, err)
	}

	req := Request{Capability: protocol.CapabilityText, ProviderID: "p", Model: "m", Prompt: "hi", IdempotencyKey: "stale-key-001"}
	res, err := ReserveIdempotency(&req)
	if err != nil || res == nil || res.Replayed {
		t.Fatalf("fresh = %+v, err %v", res, err)
	}
	// Remove the reserved placeholder job file: the next call treats the record as stale.
	if err := jobs.NewStore(config.Home()).Delete(res.JobID); err != nil {
		t.Fatal(err)
	}
	req2 := req
	req2.JobID = ""
	res2, err := ReserveIdempotency(&req2)
	if err != nil || res2 == nil || res2.Replayed || res2.JobID == res.JobID {
		t.Fatalf("stale replacement = %+v, err %v", res2, err)
	}
}

func TestRunGeneratesIdempotencyKeyForIdempotentCreateProtocol(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var mu sync.Mutex
	var gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/videos" {
			mu.Lock()
			gotKey = r.Header.Get("Idempotency-Key")
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"bad"}}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"sm": {Protocol: "seedance-mini1", APIKey: "k", BaseURL: srv.URL, Models: []string{"seedance-mini1"}},
	}}
	res, err := Run(context.Background(), cfg, Request{Capability: protocol.CapabilityVideo, ProviderID: "sm", Model: "seedance-mini1", Prompt: "x"})
	if err == nil {
		t.Fatal("expected 400 error")
	}
	mu.Lock()
	key := gotKey
	mu.Unlock()
	if key == "" || !strings.HasPrefix(key, "vivat-job_") {
		t.Fatalf("Idempotency-Key sent = %q, want vivat-job_*", key)
	}
	if res == nil || res.Job == nil || res.Job.IdempotencyKey != key {
		t.Fatalf("job = %+v, want IdempotencyKey %q", res, key)
	}
}
