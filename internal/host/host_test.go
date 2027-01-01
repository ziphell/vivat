package host

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/manifests"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func bundledAdapter(t *testing.T, manifestID string) protocol.Adapter {
	t.Helper()
	list, err := manifests.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range list {
		if m.ID != manifestID {
			continue
		}
		adapters, err := protocol.LoadInstalledProviders(m.Data, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(adapters) == 0 {
			t.Fatalf("manifest %s has no adapters", manifestID)
		}
		return adapters[0]
	}
	t.Fatalf("manifest %s not found", manifestID)
	return nil
}

func TestExecuteSyncImage(t *testing.T) {
	var gotAuth, gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/generations":
			gotAuth = r.Header.Get("Authorization")
			gotPath = r.URL.Path
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"url":"http://` + r.Host + `/files/out.png"}]}`))
		case "/files/out.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("\x89PNG\r\n\x1a\nfakepng"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	adapter := bundledAdapter(t, "openai-images")
	h := New()
	outcome, err := h.Execute(context.Background(),
		Provider{ID: "fake", ProtocolID: "openai-images", BaseURL: srv.URL, APIKey: "test-key"},
		adapter,
		protocol.GenerationRequest{Capability: protocol.CapabilityImage, Model: "gpt-image-1", Prompt: "a cat"},
		Options{PollInterval: 10 * time.Millisecond, PollMax: 20 * time.Millisecond, Timeout: 5 * time.Second},
	)
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer test-key" {
		t.Fatalf("Authorization = %q", gotAuth)
	}
	if gotPath != "/v1/images/generations" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotBody["prompt"] != "a cat" {
		t.Fatalf("body = %v", gotBody)
	}
	if outcome.Result == nil || len(outcome.Result.Images) != 1 {
		t.Fatalf("outcome = %+v", outcome)
	}
	if !strings.HasSuffix(outcome.Result.Images[0].URL, "/files/out.png") {
		t.Fatalf("image url = %q", outcome.Result.Images[0].URL)
	}
}

const asyncManifest = `{
  "apiVersion": "yingce.plugin/v2",
  "id": "fake-async",
  "name": "Fake Async",
  "version": "1.0.0",
  "contributes": {
    "providers": [{
      "id": "fake-async",
      "label": "Fake Async",
      "capabilities": ["image"],
      "scopes": ["user.custom-channel"],
      "baseUrl": "https://example.invalid",
      "auth": {"type": "bearer", "field": "apiKey"},
      "parameters": [
        {"name": "model", "type": "string", "required": true, "mapping": "model", "description": "model"},
        {"name": "prompt", "type": "string", "required": true, "mapping": "prompt", "description": "prompt"}
      ],
      "create": {"method": "POST", "path": "/v1/jobs", "contentType": "application/json",
        "body": {"model": {"$ref": "request.model"}, "prompt": {"$ref": "request.prompt"}}},
      "poll": {"method": "GET", "path": "/v1/jobs/{{taskId}}"},
      "response": {
        "taskIdPaths": ["task_id"],
        "statusPaths": ["status"],
        "messagePaths": ["message"],
        "images": {"$map": {"from": {"$ref": "response.images"}, "as": "item", "in": {"url": {"$ref": "item.url"}}}}
      }
    }]
  }
}`

func TestExecuteAsyncPoll(t *testing.T) {
	var polls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/jobs":
			_, _ = w.Write([]byte(`{"task_id":"t-1","status":"pending"}`))
		case "/v1/jobs/t-1":
			n := atomic.AddInt32(&polls, 1)
			if n < 2 {
				_, _ = w.Write([]byte(`{"task_id":"t-1","status":"processing","message":"working"}`))
				return
			}
			_, _ = w.Write([]byte(`{"task_id":"t-1","status":"succeeded","images":[{"url":"data:image/png;base64,iVBORw0KGgo="}]}`))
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
	outcome, err := h.Execute(context.Background(),
		Provider{ID: "fake-async", ProtocolID: "fake-async", BaseURL: srv.URL, APIKey: "k"},
		adapters[0],
		protocol.GenerationRequest{Capability: protocol.CapabilityImage, Model: "m1", Prompt: "p"},
		Options{PollInterval: 5 * time.Millisecond, PollMax: 10 * time.Millisecond, Timeout: 5 * time.Second},
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&polls); got != 2 {
		t.Fatalf("polls = %d, want 2", got)
	}
	if outcome.Status != protocol.StatusSucceeded || outcome.Result == nil || len(outcome.Result.Images) != 1 {
		t.Fatalf("outcome = %+v", outcome)
	}
	if !strings.HasPrefix(outcome.Result.Images[0].URL, "data:image/png") {
		t.Fatalf("image = %+v", outcome.Result.Images[0])
	}
}

func TestExecuteAsyncFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/jobs" {
			_, _ = w.Write([]byte(`{"task_id":"t-2","status":"pending"}`))
			return
		}
		_, _ = w.Write([]byte(`{"task_id":"t-2","status":"failed","message":"content rejected"}`))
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
	if err == nil || !strings.Contains(err.Error(), "content rejected") {
		t.Fatalf("err = %v", err)
	}
}

func TestExecuteHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"bad prompt"}}`))
	}))
	defer srv.Close()
	adapter := bundledAdapter(t, "openai-images")
	h := New()
	_, err := h.Execute(context.Background(),
		Provider{ID: "fake", ProtocolID: "openai-images", BaseURL: srv.URL, APIKey: "k"},
		adapter,
		protocol.GenerationRequest{Capability: protocol.CapabilityImage, Model: "gpt-image-1", Prompt: "p"},
		Options{Timeout: 2 * time.Second},
	)
	if err == nil || !strings.Contains(err.Error(), "bad prompt") || !strings.Contains(err.Error(), "400") {
		t.Fatalf("err = %v", err)
	}
}

func TestMaskURL(t *testing.T) {
	masked := MaskURL("https://example.test/a/b?X-Signature=secret&Expires=1")
	if strings.Contains(masked, "secret") {
		t.Fatalf("masked = %q", masked)
	}
}

const idempotentManifest = `{
  "apiVersion": "yingce.plugin/v2",
  "id": "fake-idem",
  "name": "Fake Idem",
  "version": "1.0.0",
  "contributes": {
    "providers": [{
      "id": "fake-idem",
      "label": "Fake Idem",
      "capabilities": ["image"],
      "scopes": ["user.custom-channel"],
      "baseUrl": "https://example.invalid",
      "idempotentCreate": true,
      "auth": {"type": "bearer", "field": "apiKey"},
      "parameters": [
        {"name": "model", "type": "string", "required": true, "mapping": "model", "description": "model"},
        {"name": "prompt", "type": "string", "required": true, "mapping": "prompt", "description": "prompt"}
      ],
      "create": {"method": "POST", "path": "/v1/jobs", "contentType": "application/json",
        "headers": {"Idempotency-Key": {"$ref": "request.extra.idempotencyKey"}},
        "body": {"model": {"$ref": "request.model"}, "prompt": {"$ref": "request.prompt"}}},
      "poll": {"method": "GET", "path": "/v1/jobs/{{taskId}}"},
      "response": {
        "taskIdPaths": ["task_id"],
        "statusPaths": ["status"],
        "images": {"$map": {"from": {"$ref": "response.images"}, "as": "item", "in": {"url": {"$ref": "item.url"}}}}
      }
    }]
  }
}`

func idempotentAdapter(t *testing.T) protocol.Adapter {
	t.Helper()
	adapters, err := protocol.LoadInstalledProviders([]byte(idempotentManifest), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !adapters[0].Metadata().IdempotentCreate {
		t.Fatal("manifest did not set IdempotentCreate")
	}
	return adapters[0]
}

func TestIdempotentCreateRetriesTransientErrors(t *testing.T) {
	oldDelay := idempotentCreateRetryDelay
	idempotentCreateRetryDelay = func(int, http.Header) time.Duration { return time.Millisecond }
	t.Cleanup(func() { idempotentCreateRetryDelay = oldDelay })

	var attempts int32
	var mu sync.Mutex
	var keys []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		n := atomic.AddInt32(&attempts, 1)
		mu.Lock()
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		mu.Unlock()
		switch n {
		case 1:
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":{"message":"busy"}}`))
		case 2:
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"message":"slow down"}}`))
		default:
			_, _ = w.Write([]byte(`{"task_id":"t-1","status":"succeeded","images":[{"url":"data:image/png;base64,iVBORw0KGgo="}]}`))
		}
	}))
	defer srv.Close()

	h := New()
	outcome, err := h.Execute(context.Background(),
		Provider{ID: "fake-idem", ProtocolID: "fake-idem", BaseURL: srv.URL, APIKey: "k"},
		idempotentAdapter(t),
		protocol.GenerationRequest{Capability: protocol.CapabilityImage, Model: "m", Prompt: "p", Extra: map[string]any{"idempotencyKey": "fixed-key-1"}},
		Options{PollInterval: 5 * time.Millisecond, PollMax: 10 * time.Millisecond, Timeout: 5 * time.Second},
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&attempts); got != 3 {
		t.Fatalf("create attempts = %d, want 3", got)
	}
	mu.Lock()
	for i, k := range keys {
		if k != "fixed-key-1" {
			t.Fatalf("attempt %d Idempotency-Key = %q, want fixed-key-1", i+1, k)
		}
	}
	mu.Unlock()
	if outcome.Status != protocol.StatusSucceeded || outcome.Result == nil || len(outcome.Result.Images) != 1 {
		t.Fatalf("outcome = %+v", outcome)
	}
}

func TestIdempotentCreateNoRetryOn4xxOrMissingKey(t *testing.T) {
	oldDelay := idempotentCreateRetryDelay
	idempotentCreateRetryDelay = func(int, http.Header) time.Duration { return time.Millisecond }
	t.Cleanup(func() { idempotentCreateRetryDelay = oldDelay })

	var attempts int32
	var status int32 = http.StatusBadRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(int(atomic.LoadInt32(&status)))
		_, _ = w.Write([]byte(`{"error":{"message":"bad prompt"}}`))
	}))
	defer srv.Close()
	adapter := idempotentAdapter(t)
	h := New()

	// 400 with a key: not retried.
	_, err := h.Execute(context.Background(),
		Provider{ID: "fake-idem", ProtocolID: "fake-idem", BaseURL: srv.URL, APIKey: "k"},
		adapter,
		protocol.GenerationRequest{Capability: protocol.CapabilityImage, Model: "m", Prompt: "p", Extra: map[string]any{"idempotencyKey": "fixed-key-1"}},
		Options{Timeout: 2 * time.Second},
	)
	if err == nil || !strings.Contains(err.Error(), "400") || atomic.LoadInt32(&attempts) != 1 {
		t.Fatalf("400 err=%v attempts=%d", err, attempts)
	}
	// 503 without a key: not retried (cannot dedupe upstream).
	atomic.StoreInt32(&attempts, 0)
	atomic.StoreInt32(&status, http.StatusServiceUnavailable)
	_, err = h.Execute(context.Background(),
		Provider{ID: "fake-idem", ProtocolID: "fake-idem", BaseURL: srv.URL, APIKey: "k"},
		adapter,
		protocol.GenerationRequest{Capability: protocol.CapabilityImage, Model: "m", Prompt: "p"},
		Options{Timeout: 2 * time.Second},
	)
	if err == nil || !strings.Contains(err.Error(), "503") || atomic.LoadInt32(&attempts) != 1 {
		t.Fatalf("no-key err=%v attempts=%d", err, attempts)
	}
}

func TestAPIURLGatewayToolPrefix(t *testing.T) {
	if got := apiURL("https://api.vivat-ai.com", "/api/tools/volcengine/asr/tasks"); got != "https://api.vivat-ai.com/api/tools/volcengine/asr/tasks" {
		t.Fatalf("tool api url = %q", got)
	}
	if got := apiURL("https://api.vivat-ai.com", "/v1/images/generations"); got != "https://api.vivat-ai.com/v1/images/generations" {
		t.Fatalf("v1 api url = %q", got)
	}
}
