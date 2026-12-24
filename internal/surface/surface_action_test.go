package surface

import (
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestResolveRoleForSurfaceAllowlist(t *testing.T) {
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"mk-cutout": {Protocol: "volcengine-mediakit-remove-image-background", Models: []string{"remove-image-background"}},
			"volc-seg":  {Protocol: "volcengine-image-seg", Models: []string{"saliency_seg", "entity_seg"}},
		},
		Surfaces: map[string]config.Surface{
			"media-kit-only": {Models: config.SurfaceModels{Providers: []string{"mk-cutout"}}},
		},
	}
	// Without a surface the role is ambiguous (two configured candidates).
	if _, _, err := ResolveRoleFor(cfg, "", protocol.CapabilityImage, "cutout"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("unbound cutout error = %v", err)
	}
	// Narrowed surface resolves cutout to the only allowed candidate.
	provider, model, err := ResolveRoleFor(cfg, "media-kit-only", protocol.CapabilityImage, "cutout")
	if err != nil || provider != "mk-cutout" || model != "remove-image-background" {
		t.Fatalf("surface cutout = %s/%s err=%v", provider, model, err)
	}
	// A role owned only by a provider outside the surface is reported as surface-blocked.
	if _, _, err := ResolveRoleFor(cfg, "media-kit-only", protocol.CapabilityImage, "cutout-mask"); err == nil || !strings.Contains(err.Error(), "not allowed by surface") {
		t.Fatalf("surface cutout-mask error = %v", err)
	}
}
