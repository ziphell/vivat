package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestConfigAPIProviderAndModelToggle(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()

	// Official MediaKit tool provider and vivat-api MaaS tool provider use
	// different protocols but both support the same local enable/disable switches.
	cases := []map[string]any{
		{"id": "mk-enhance", "protocol": "volcengine-mediakit-enhance-image", "apiKey": "sk-mk", "models": []string{"enhance-image"}},
		{"id": "vm-enhance", "protocol": "vivat-api-volcengine-mediakit-enhance-image", "apiKey": "sk-vm", "models": []string{"volcengine/enhance-image"}},
	}
	for _, in := range cases {
		rec := doJSON(t, srv, http.MethodPost, "/api/providers", in)
		if rec.Code != http.StatusOK {
			t.Fatalf("create provider %v = %d %s", in["id"], rec.Code, rec.Body.String())
		}
	}
	// Disable one tool model on each provider via PATCH disabledModels.
	rec := doJSON(t, srv, http.MethodPatch, "/api/providers/mk-enhance", map[string]any{"disabledModels": []string{"enhance-image"}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"disabledModels":["enhance-image"]`) {
		t.Fatalf("disable official tool = %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, srv, http.MethodPatch, "/api/providers/vm-enhance", map[string]any{"disabledModels": []string{"volcengine/enhance-image"}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"disabledModels":["volcengine/enhance-image"]`) {
		t.Fatalf("disable maas tool = %d %s", rec.Code, rec.Body.String())
	}
	// Disable the whole provider; enable again.
	rec = doJSON(t, srv, http.MethodPatch, "/api/providers/vm-enhance", map[string]any{"disabled": true})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"disabled":true`) {
		t.Fatalf("disable provider = %d %s", rec.Code, rec.Body.String())
	}
	cfg, _ := config.Load()
	if !cfg.Providers["vm-enhance"].Disabled || !cfg.Providers["vm-enhance"].ModelDisabled("volcengine/enhance-image") {
		t.Fatalf("stored disabled state = %+v", cfg.Providers["vm-enhance"])
	}
	rec = doJSON(t, srv, http.MethodPatch, "/api/providers/vm-enhance", map[string]any{"disabled": false, "disabledModels": []string{}})
	if rec.Code != http.StatusOK {
		t.Fatalf("enable provider = %d %s", rec.Code, rec.Body.String())
	}
	cfg, _ = config.Load()
	if cfg.Providers["vm-enhance"].Disabled || cfg.Providers["vm-enhance"].ModelDisabled("volcengine/enhance-image") {
		t.Fatalf("stored enabled state = %+v", cfg.Providers["vm-enhance"])
	}
	// Replacing the model list prunes stale disabled model entries.
	rec = doJSON(t, srv, http.MethodPatch, "/api/providers/mk-enhance", map[string]any{"models": []string{"remove-image-background"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("replace models = %d %s", rec.Code, rec.Body.String())
	}
	cfg, _ = config.Load()
	if len(cfg.Providers["mk-enhance"].DisabledModels) != 0 {
		t.Fatalf("stale disabledModels not pruned: %+v", cfg.Providers["mk-enhance"].DisabledModels)
	}
}
