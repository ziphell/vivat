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

	// Cloud image tool providers use different capabilities but both support
	// the same local enable/disable switches.
	cases := []map[string]any{
		{"id": "vm-enhance", "protocol": "vivat-api-toolkit-image-enhance", "apiKey": "sk-vm", "models": []string{"vivat/toolkit-image-enhance"}},
		{"id": "vm-cutout", "protocol": "vivat-api-toolkit-cutout", "apiKey": "sk-vc", "models": []string{"vivat/toolkit-cutout"}},
	}
	for _, in := range cases {
		rec := doJSON(t, srv, http.MethodPost, "/api/providers", in)
		if rec.Code != http.StatusOK {
			t.Fatalf("create provider %v = %d %s", in["id"], rec.Code, rec.Body.String())
		}
	}
	// Disable one tool model on each provider via PATCH disabledModels.
	rec := doJSON(t, srv, http.MethodPatch, "/api/providers/vm-enhance", map[string]any{"disabledModels": []string{"vivat/toolkit-image-enhance"}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"disabledModels":["vivat/toolkit-image-enhance"]`) {
		t.Fatalf("disable image tool = %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, srv, http.MethodPatch, "/api/providers/vm-cutout", map[string]any{"disabledModels": []string{"vivat/toolkit-cutout"}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"disabledModels":["vivat/toolkit-cutout"]`) {
		t.Fatalf("disable cutout tool = %d %s", rec.Code, rec.Body.String())
	}
	// Disable the whole provider; enable again.
	rec = doJSON(t, srv, http.MethodPatch, "/api/providers/vm-enhance", map[string]any{"disabled": true})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"disabled":true`) {
		t.Fatalf("disable provider = %d %s", rec.Code, rec.Body.String())
	}
	cfg, _ := config.Load()
	if !cfg.Providers["vm-enhance"].Disabled || !cfg.Providers["vm-enhance"].ModelDisabled("vivat/toolkit-image-enhance") {
		t.Fatalf("stored disabled state = %+v", cfg.Providers["vm-enhance"])
	}
	rec = doJSON(t, srv, http.MethodPatch, "/api/providers/vm-enhance", map[string]any{"disabled": false, "disabledModels": []string{}})
	if rec.Code != http.StatusOK {
		t.Fatalf("enable provider = %d %s", rec.Code, rec.Body.String())
	}
	cfg, _ = config.Load()
	if cfg.Providers["vm-enhance"].Disabled || cfg.Providers["vm-enhance"].ModelDisabled("vivat/toolkit-image-enhance") {
		t.Fatalf("stored enabled state = %+v", cfg.Providers["vm-enhance"])
	}
	// Replacing the model list prunes stale disabled model entries.
	rec = doJSON(t, srv, http.MethodPatch, "/api/providers/vm-cutout", map[string]any{"models": []string{"vivat/toolkit-cutout-v2"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("replace models = %d %s", rec.Code, rec.Body.String())
	}
	cfg, _ = config.Load()
	if len(cfg.Providers["vm-cutout"].DisabledModels) != 0 {
		t.Fatalf("stale disabledModels not pruned: %+v", cfg.Providers["vm-cutout"].DisabledModels)
	}
}
