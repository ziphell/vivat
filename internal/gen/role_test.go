package gen

import (
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func roleTestConfig() *config.Config {
	return &config.Config{Providers: map[string]config.Provider{
		"mk-cutout": {
			Protocol: "volcengine-mediakit-remove-image-background",
			Models:   []string{"remove-image-background"},
		},
		"volc-seg": {
			Protocol: "volcengine-image-seg",
			Models:   []string{"saliency_seg", "entity_seg"},
		},
	}}
}

func TestResolveRoleUniqueAndAmbiguous(t *testing.T) {
	cfg := roleTestConfig()
	// entity_seg is the only model carrying entity-segment.
	provider, model, err := ResolveRole(cfg, protocol.CapabilityImage, "entity-segment")
	if err != nil || provider != "volc-seg" || model != "entity_seg" {
		t.Fatalf("entity-segment = %s/%s err=%v", provider, model, err)
	}
	// cutout is offered by both MediaKit remove-image-background and saliency_seg.
	_, _, err = ResolveRole(cfg, protocol.CapabilityImage, "cutout")
	if err == nil || !strings.Contains(err.Error(), "ambiguous") || !strings.Contains(err.Error(), "mk-cutout/remove-image-background") || !strings.Contains(err.Error(), "volc-seg/saliency_seg") {
		t.Fatalf("cutout ambiguity error = %v", err)
	}
	// cutout-mask belongs to saliency_seg only (media kit remove-background has just cutout).
	provider, model, err = ResolveRole(cfg, protocol.CapabilityImage, "cutout-mask")
	if err != nil || provider != "volc-seg" || model != "saliency_seg" {
		t.Fatalf("cutout-mask = %s/%s err=%v", provider, model, err)
	}
}

func TestResolveRoleUnconfiguredListsBundledProviders(t *testing.T) {
	cfg := roleTestConfig()
	_, _, err := ResolveRole(cfg, protocol.CapabilityImage, "smart-crop")
	if err == nil || !strings.Contains(err.Error(), "no configured image model has role \"smart-crop\"") {
		t.Fatalf("unconfigured role error = %v", err)
	}
	if !strings.Contains(err.Error(), "volcengine-mediakit-smart-crop-image") || !strings.Contains(err.Error(), "smart-crop-image") {
		t.Fatalf("unconfigured role error missing bundled provider hint: %v", err)
	}
	// Unknown role mentions the known role vocabulary.
	_, _, err = ResolveRole(cfg, protocol.CapabilityImage, "no-such-role")
	if err == nil || !strings.Contains(err.Error(), "no bundled provider declares this role") || !strings.Contains(err.Error(), "cutout-mask") {
		t.Fatalf("unknown role error = %v", err)
	}
}

func TestResolveRoleVideoMatting(t *testing.T) {
	both := &config.Config{Providers: map[string]config.Provider{
		"p1": {Protocol: "volcengine-mediakit-matte-portrait-video", Models: []string{"matte-portrait-video"}},
		"p2": {Protocol: "volcengine-mediakit-matte-greenscreen-video", Models: []string{"matte-greenscreen-video"}},
	}}
	if _, _, err := ResolveRole(both, protocol.CapabilityVideo, "video-matte"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("video-matte with both providers error = %v", err)
	}
	provider, model, err := ResolveRole(both, protocol.CapabilityVideo, "video-matte-portrait")
	if err != nil || provider != "p1" || model != "matte-portrait-video" {
		t.Fatalf("video-matte-portrait = %s/%s err=%v", provider, model, err)
	}
	// image capability must not match a video-only tool.
	if _, _, err := ResolveRole(both, protocol.CapabilityImage, "video-matte-portrait"); err == nil {
		t.Fatal("video role resolved under image capability")
	}
}

func TestRoleProvidersIncludesLegacyAndConfiguredCandidates(t *testing.T) {
	providers := RoleProviders("cutout", protocol.CapabilityImage)
	seen := map[string]RoleProviderInfo{}
	for _, p := range providers {
		seen[p.Protocol] = p
	}
	if _, ok := seen["volcengine-mediakit-remove-image-background"]; !ok {
		t.Fatalf("role providers missing MediaKit remove-background: %+v", providers)
	}
	if p, ok := seen["volcengine-image-seg"]; !ok || len(p.Models) != 1 || p.Models[0] != "saliency_seg" {
		t.Fatalf("volcengine-image-seg role provider = %+v (ok=%v)", p, ok)
	}
	if _, ok := seen["image-tools-remove-background"]; !ok {
		t.Fatalf("role providers missing legacy WaveSpeed remove-background: %+v", providers)
	}
}
