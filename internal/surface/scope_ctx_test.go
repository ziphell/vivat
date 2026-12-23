package surface

import (
	"context"
	"sync"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestContextScopeOverridesWithoutGlobalBind(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"p":   {Protocol: "deepseek-chat", APIKey: "k", Models: []string{"m"}},
			"ark": {Protocol: "volcengine-ark-audio", APIKey: "k", Models: []string{"doubao-seed-audio-1-5-261128"}},
		},
		Models: config.Models{Defaults: map[string]string{"text": "p/m"}},
		Surfaces: map[string]config.Surface{
			"text-only":  {Tools: config.SurfaceTools{Packs: []string{"models"}}, Models: config.SurfaceModels{Providers: []string{"p"}}},
			"audio-only": {Tools: config.SurfaceTools{Packs: []string{"models"}}, Models: config.SurfaceModels{Providers: []string{"ark"}}},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	Reset()
	t.Cleanup(Reset)

	ctxA := WithContext(context.Background(), "text-only")
	ctxB := WithContext(context.Background(), "audio-only")
	if ActiveCtx(ctxA) != "text-only" || ActiveCtx(ctxB) != "audio-only" || Active() != "" {
		t.Fatalf("scope ctx = %q/%q active=%q", ActiveCtx(ctxA), ActiveCtx(ctxB), Active())
	}
	// No scope in ctx falls back to the process binding (none here).
	if ActiveCtx(context.Background()) != "" {
		t.Fatal("empty context should not carry a scope")
	}
	if got := LoadCtx2ProviderCount(t, ctxA); got != 1 {
		t.Fatalf("ctxA providers = %d", got)
	}
	if got := LoadCtx2ProviderCount(t, ctxB); got != 1 {
		t.Fatalf("ctxB providers = %d", got)
	}
	if _, err := LoadCtx(ctxA); err != nil {
		t.Fatal(err)
	}

	// Concurrent callers with different scopes never cross-contaminate and
	// never write the global binding.
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				view, err := LoadCtx(ctxA)
				if err != nil {
					t.Errorf("ctxA: %v", err)
					return
				}
				if _, ok := view.Providers["ark"]; ok {
					t.Errorf("ctxA leaked ark provider")
					return
				}
				if Active() != "" {
					t.Errorf("global binding mutated: %q", Active())
					return
				}
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				view, err := LoadCtx(ctxB)
				if err != nil {
					t.Errorf("ctxB: %v", err)
					return
				}
				if _, ok := view.Providers["p"]; ok {
					t.Errorf("ctxB leaked p provider")
					return
				}
			}
		}()
	}
	wg.Wait()
}

func LoadCtx2ProviderCount(t *testing.T, ctx context.Context) int {
	t.Helper()
	view, err := LoadCtx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return len(view.Providers)
}
