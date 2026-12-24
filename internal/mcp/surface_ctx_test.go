package mcp

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/surface"
)

func TestHandlersHonorContextSurfaceScope(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"p":   {Protocol: "deepseek-chat", APIKey: "k", Models: []string{"m"}},
			"ark": {Protocol: "volcengine-ark-audio", APIKey: "k", Models: []string{"doubao-seed-audio-1-5-261128"}},
		},
		Models: config.Models{Defaults: map[string]string{"text": "p/m"}},
		Surfaces: map[string]config.Surface{
			"text-only":  {Models: config.SurfaceModels{Providers: []string{"p"}}},
			"audio-only": {Models: config.SurfaceModels{Providers: []string{"ark"}}},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	surface.Reset()
	t.Cleanup(surface.Reset)
	models := BuildHandlers()["vivat_models"]

	modelIDs := func(ctx context.Context) map[string]bool {
		out, isErr := models(ctx, map[string]any{})
		if isErr {
			t.Fatalf("vivat_models error: %s", out)
		}
		var payload struct {
			Models []struct {
				ID string `json:"id"`
			} `json:"models"`
		}
		if err := json.Unmarshal([]byte(out), &payload); err != nil {
			t.Fatalf("decode: %v (%s)", err, out)
		}
		ids := map[string]bool{}
		for _, m := range payload.Models {
			ids[m.ID] = true
		}
		return ids
	}

	ctxA := surface.WithContext(context.Background(), "text-only")
	ctxB := surface.WithContext(context.Background(), "audio-only")
	if ids := modelIDs(ctxA); len(ids) != 1 || !ids["p://m"] {
		t.Fatalf("ctxA models = %v", ids)
	}
	if ids := modelIDs(ctxB); len(ids) != 1 || !ids["ark://doubao-seed-audio-1-5-261128"] {
		t.Fatalf("ctxB models = %v", ids)
	}
	if ids := modelIDs(context.Background()); len(ids) != 2 {
		t.Fatalf("unscoped models = %v", ids)
	}

	// Concurrent handler calls with different context scopes stay isolated.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				if ids := modelIDs(ctxA); len(ids) != 1 || !ids["p://m"] {
					t.Errorf("ctxA leaked: %v", ids)
					return
				}
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				if ids := modelIDs(ctxB); len(ids) != 1 || !ids["ark://doubao-seed-audio-1-5-261128"] {
					t.Errorf("ctxB leaked: %v", ids)
					return
				}
			}
		}()
	}
	wg.Wait()
	if surface.Active() != "" {
		t.Fatalf("process binding was mutated: %q", surface.Active())
	}
}
