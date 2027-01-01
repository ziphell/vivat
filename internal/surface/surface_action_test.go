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
			"mk-a":       {Protocol: "vivat-api-cloud-cutout", Models: []string{"vivat/cloud-cutout"}},
			"mk-b":       {Protocol: "vivat-api-cloud-cutout", Models: []string{"vivat/cloud-cutout"}},
			"mk-enhance": {Protocol: "vivat-api-cloud-image-enhance", Models: []string{"vivat/cloud-image-enhance"}},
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
	if err != nil || provider != "mk-a" || model != "vivat/cloud-cutout" {
		t.Fatalf("surface cutout = %s/%s err=%v", provider, model, err)
	}
	// An action owned only by a provider outside the surface is reported as surface-blocked.
	if _, _, err := ResolveActionFor(cfg, "cutout-only", protocol.CapabilityImage, "image-enhance"); err == nil || !strings.Contains(err.Error(), "not allowed by surface") {
		t.Fatalf("surface image-enhance error = %v", err)
	}
}
