package gen

import (
	"context"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestIdempotencyKeyResolution(t *testing.T) {
	base := Request{Capability: protocol.CapabilityImage, ProviderID: "p", Model: "m", Prompt: "a cat", Extra: map[string]any{"idempotencyKey": "auto"}}
	if key := resolveIdempotencyKey(&base); !strings.HasPrefix(key, "vivat-") || base.Extra["idempotencyKey"] != key {
		t.Fatalf("auto key = %q extra=%v", key, base.Extra)
	}
	same := Request{Capability: protocol.CapabilityImage, ProviderID: "p", Model: "m", Prompt: "a cat", Extra: map[string]any{"idempotencyKey": "auto"}}
	if key2 := resolveIdempotencyKey(&same); key2 != base.Extra["idempotencyKey"] {
		t.Fatalf("auto key unstable: %q vs %q", key2, base.Extra["idempotencyKey"])
	}
	other := Request{Capability: protocol.CapabilityImage, ProviderID: "p", Model: "m", Prompt: "a dog", Extra: map[string]any{"idempotencyKey": "auto"}}
	if key3 := resolveIdempotencyKey(&other); key3 == base.Extra["idempotencyKey"] {
		t.Fatalf("auto key should differ for different prompts: %q", key3)
	}
	explicit := Request{Capability: protocol.CapabilityImage, ProviderID: "p", Model: "m", Prompt: "a cat", IdempotencyKey: "fixed-key", Extra: map[string]any{"idempotencyKey": "auto"}}
	if key := resolveIdempotencyKey(&explicit); key != "fixed-key" || explicit.Extra["idempotencyKey"] != "fixed-key" {
		t.Fatalf("explicit key = %q extra=%v", key, explicit.Extra)
	}
}

func TestFailedPreflightCreatesJobRecord(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{Providers: map[string]config.Provider{}}
	res, err := Run(context.Background(), cfg, Request{Capability: protocol.CapabilityImage, ProviderID: "missing", Model: "m", Prompt: "hi"})
	if err == nil {
		t.Fatal("expected error for unknown provider")
	}
	if res == nil || res.Job == nil || res.Job.ID == "" || res.Job.Status != jobs.StatusFailed {
		t.Fatalf("result = %+v", res)
	}
	store := jobs.NewStore(config.Home())
	job, lerr := store.Load(res.Job.ID)
	if lerr != nil || job.Status != jobs.StatusFailed || job.Error == "" || job.FinishedAt == nil {
		t.Fatalf("job record = %+v (%v)", job, lerr)
	}
}
