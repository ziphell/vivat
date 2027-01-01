package gen

import (
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

const layerDecompositionModel = "bytedance/seedream-v5.0-pro/layer-decomposition"

func actionTestConfig() *config.Config {
	return &config.Config{Providers: map[string]config.Provider{
		"mk-cutout": {
			Protocol: "image-tools-remove-background",
			Models:   []string{"bria/remove-background"},
		},
		"mk-layers": {
			Protocol: "image-tools-layer-decomposition",
			Models:   []string{layerDecompositionModel},
		},
	}}
}

func TestResolveActionUniqueAndAmbiguous(t *testing.T) {
	cfg := actionTestConfig()
	provider, model, err := ResolveAction(cfg, protocol.CapabilityImage, "cutout")
	if err != nil || provider != "mk-cutout" || model != "bria/remove-background" {
		t.Fatalf("cutout = %s/%s err=%v", provider, model, err)
	}
	provider, model, err = ResolveAction(cfg, protocol.CapabilityImage, "layer-decomposition")
	if err != nil || provider != "mk-layers" || model != layerDecompositionModel {
		t.Fatalf("layer-decomposition = %s/%s err=%v", provider, model, err)
	}
	// A second configured cutout provider makes the action ambiguous.
	cfg.Providers["mk-cutout-2"] = config.Provider{Protocol: "image-tools-remove-background", Models: []string{"bria/remove-background"}}
	_, _, err = ResolveAction(cfg, protocol.CapabilityImage, "cutout")
	if err == nil || !strings.Contains(err.Error(), "ambiguous") || !strings.Contains(err.Error(), "mk-cutout/bria/remove-background") || !strings.Contains(err.Error(), "mk-cutout-2/bria/remove-background") {
		t.Fatalf("cutout ambiguity error = %v", err)
	}
}

func TestResolveActionUnconfiguredListsBundledProviders(t *testing.T) {
	cfg := &config.Config{Providers: map[string]config.Provider{
		"mk-cutout": {Protocol: "image-tools-remove-background", Models: []string{"bria/remove-background"}},
	}}
	_, _, err := ResolveAction(cfg, protocol.CapabilityImage, "layer-decomposition")
	if err == nil || !strings.Contains(err.Error(), "no configured image model has action \"layer-decomposition\"") {
		t.Fatalf("unconfigured action error = %v", err)
	}
	if !strings.Contains(err.Error(), "image-tools-layer-decomposition") {
		t.Fatalf("unconfigured action error missing bundled provider hint: %v", err)
	}
	// Unknown action mentions the known action vocabulary.
	_, _, err = ResolveAction(cfg, protocol.CapabilityImage, "no-such-action")
	if err == nil || !strings.Contains(err.Error(), "no bundled provider declares this action") || !strings.Contains(err.Error(), "known actions: cutout") {
		t.Fatalf("unknown action error = %v", err)
	}
}

func TestResolveActionVideoMatting(t *testing.T) {
	both := &config.Config{Providers: map[string]config.Provider{
		"p1": {Protocol: "vivat-api-cloud-video-matte", Models: []string{"vivat/cloud-video-matte-portrait"}},
		"p2": {Protocol: "vivat-api-cloud-video-matte", Models: []string{"vivat/cloud-video-matte-greenscreen"}},
	}}
	if _, _, err := ResolveAction(both, protocol.CapabilityVideo, "video-matte"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("video-matte with both providers error = %v", err)
	}
	provider, model, err := ResolveAction(both, protocol.CapabilityVideo, "video-matte-portrait")
	if err != nil || provider != "p1" || model != "vivat/cloud-video-matte-portrait" {
		t.Fatalf("video-matte-portrait = %s/%s err=%v", provider, model, err)
	}
	// image capability must not match a video-only tool.
	if _, _, err := ResolveAction(both, protocol.CapabilityImage, "video-matte-portrait"); err == nil {
		t.Fatal("video action resolved under image capability")
	}
}

func TestActionProvidersIncludesRemainingBundledCandidates(t *testing.T) {
	providers := ActionProviders("cutout", protocol.CapabilityImage)
	seen := map[string]ActionProviderInfo{}
	for _, p := range providers {
		seen[p.Protocol] = p
	}
	if _, ok := seen["image-tools-remove-background"]; !ok {
		t.Fatalf("action providers missing WaveSpeed remove-background: %+v", providers)
	}
	if _, ok := seen["vivat-api-cloud-cutout"]; !ok {
		t.Fatalf("cloud cutout provider missing from action providers: %+v", providers)
	}
	enhanceProviders := ActionProviders("image-enhance", protocol.CapabilityImage)
	enhanceSeen := map[string]bool{}
	for _, p := range enhanceProviders {
		enhanceSeen[p.Protocol] = true
	}
	if !enhanceSeen["vivat-api-cloud-image-enhance"] {
		t.Fatalf("cloud image enhancement provider missing from action providers: %+v", enhanceProviders)
	}
	voiceProviders := ActionProviders("voice-separate", protocol.CapabilityAudio)
	voiceSeen := map[string]bool{}
	for _, p := range voiceProviders {
		voiceSeen[p.Protocol] = true
	}
	if !voiceSeen["vivat-api-cloud-separate-voice"] {
		t.Fatalf("cloud separate-voice provider missing from action providers: %+v", voiceProviders)
	}
	if _, ok := seen["volcengine-image-seg"]; ok {
		t.Fatalf("removed CVProcess provider still present in action providers: %+v", providers)
	}
	// An explicitly configured cloud cutout provider resolves to its cutout model.
	cloudCfg := &config.Config{Providers: map[string]config.Provider{
		"cloud-cutout": {Protocol: "vivat-api-cloud-cutout", Models: []string{"vivat/cloud-cutout"}},
	}}
	provider, model, err := ResolveAction(cloudCfg, protocol.CapabilityImage, "cutout")
	if err != nil || provider != "cloud-cutout" || model != "vivat/cloud-cutout" {
		t.Fatalf("cloud cutout = %s/%s err=%v", provider, model, err)
	}
	layers := ActionProviders("layer-decomposition", protocol.CapabilityImage)
	foundLayers := false
	for _, p := range layers {
		if p.Protocol == "image-tools-layer-decomposition" {
			foundLayers = true
		}
	}
	if !foundLayers {
		t.Fatalf("layer-decomposition action provider missing: %+v", layers)
	}
}

func TestResolveActionFixedToolWithoutModelList(t *testing.T) {
	cfg := &config.Config{Providers: map[string]config.Provider{
		"cloud-video-enhance": {Protocol: "vivat-api-cloud-video-enhance"},
		"cloud-video-depth":   {Protocol: "vivat-api-cloud-video-depth"},
	}}
	provider, model, err := ResolveAction(cfg, protocol.CapabilityVideo, "video-enhance")
	if err != nil || provider != "cloud-video-enhance" || model != "vivat-api-cloud-video-enhance" {
		t.Fatalf("video-enhance implicit model = %s/%s err=%v", provider, model, err)
	}
	provider, model, err = ResolveAction(cfg, protocol.CapabilityVideo, "video-depth")
	if err != nil || provider != "cloud-video-depth" || model != "vivat-api-cloud-video-depth" {
		t.Fatalf("video-depth implicit model = %s/%s err=%v", provider, model, err)
	}
}
