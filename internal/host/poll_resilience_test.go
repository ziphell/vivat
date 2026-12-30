package host

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestExecuteWithAPIVersionBaseURLAndTransientPollRetries(t *testing.T) {
	var polls int32
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/jobs":
			_, _ = w.Write([]byte(`{"task_id":"t-1","status":"pending"}`))
		case "/api/v1/jobs/t-1":
			n := atomic.AddInt32(&polls, 1)
			switch n {
			case 1, 2:
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":{"message":"upstream busy"}}`))
			case 3:
				_, _ = w.Write([]byte(`{"task_id":"t-1","status":"processing","message":"working"}`))
			default:
				_, _ = w.Write([]byte(`{"task_id":"t-1","status":"succeeded","images":[{"url":"data:image/png;base64,iVBORw0KGgo="}]}`))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	adapters, err := protocol.LoadInstalledProviders([]byte(asyncManifest), nil)
	if err != nil {
		t.Fatal(err)
	}
	h := New()
	// asyncManifest paths are /v1/jobs[...]; a base URL carrying /api/v1 must
	// merge to /api/v1/jobs[...] for both create and every poll.
	outcome, err := h.Execute(context.Background(),
		Provider{ID: "fake-async", ProtocolID: "fake-async", BaseURL: srv.URL + "/api/v1", APIKey: "k"},
		adapters[0],
		protocol.GenerationRequest{Capability: protocol.CapabilityImage, Model: "m1", Prompt: "p"},
		Options{PollInterval: 5 * time.Millisecond, PollMax: 10 * time.Millisecond, Timeout: 5 * time.Second},
	)
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Status != protocol.StatusSucceeded || outcome.Result == nil || len(outcome.Result.Images) != 1 {
		t.Fatalf("outcome = %+v", outcome)
	}
	if got := atomic.LoadInt32(&polls); got != 4 {
		t.Fatalf("polls = %d, want 4 (2 transient errors + processing + success)", got)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, p := range paths {
		if !strings.HasPrefix(p, "/api/v1/jobs") {
			t.Fatalf("request path = %q, want all under /api/v1/jobs", p)
		}
	}
}

func TestExecutePollFailsFastOnPermanentError(t *testing.T) {
	var polls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/jobs":
			_, _ = w.Write([]byte(`{"task_id":"t-2","status":"pending"}`))
		case "/v1/jobs/t-2":
			atomic.AddInt32(&polls, 1)
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"bad poll request"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	adapters, err := protocol.LoadInstalledProviders([]byte(asyncManifest), nil)
	if err != nil {
		t.Fatal(err)
	}
	h := New()
	_, err = h.Execute(context.Background(),
		Provider{ID: "fake-async", ProtocolID: "fake-async", BaseURL: srv.URL, APIKey: "k"},
		adapters[0],
		protocol.GenerationRequest{Capability: protocol.CapabilityImage, Model: "m1", Prompt: "p"},
		Options{PollInterval: 5 * time.Millisecond, PollMax: 10 * time.Millisecond, Timeout: 5 * time.Second},
	)
	if err == nil || !strings.Contains(err.Error(), "bad poll request") {
		t.Fatalf("err = %v", err)
	}
	if got := atomic.LoadInt32(&polls); got != 1 {
		t.Fatalf("polls = %d, want 1 (permanent 4xx must not retry)", got)
	}
}
