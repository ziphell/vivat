package surface

import (
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestResolveActionForSurfaceAllowlist(t *testing.T) {
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"mk-a":      {Protocol: "image-tools-remove-background", Models: []string{"bria/remove-background"}},
			"mk-b":      {Protocol: "image-tools-remove-background", Models: []string{"bria/remove-background"}},
			"mk-layers": {Protocol: "image-tools-layer-decomposition", Models: []string{"bytedance/seedream-v5.0-pro/layer-decomposition"}},
		},
		Surfaces: map[string]config.Surface{
			"cutout-only": {Models: config.SurfaceModels{Providers: []string{"mk-a"}}},
		},
	}
	// Without a surface the action is ambiguous (two configured candidates).
	if _, _, err := ResolveActionFor(cfg, "", protocol.CapabilityImage, "cutout"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("unbound cutout error = %v", err)
	}
	// Narrowed surface resolves cutout to the only allowed candidate.
	provider, model, err := ResolveActionFor(cfg, "cutout-only", protocol.CapabilityImage, "cutout")
	if err != nil || provider != "mk-a" || model != "bria/remove-background" {
		t.Fatalf("surface cutout = %s/%s err=%v", provider, model, err)
	}
	// An action owned only by a provider outside the surface is reported as surface-blocked.
	if _, _, err := ResolveActionFor(cfg, "cutout-only", protocol.CapabilityImage, "layer-decomposition"); err == nil || !strings.Contains(err.Error(), "not allowed by surface") {
		t.Fatalf("surface layer-decomposition error = %v", err)
	}
}
