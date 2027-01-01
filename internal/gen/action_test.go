package gen

import (
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func actionTestConfig() *config.Config {
	return &config.Config{Providers: map[string]config.Provider{
		"mk-cutout": {
			Protocol: "vivat-api-toolkit-cutout",
			Models:   []string{"vivat/toolkit-cutout"},
		},
	}}
}

func TestResolveActionUniqueAndAmbiguous(t *testing.T) {
	cfg := actionTestConfig()
	provider, model, err := ResolveAction(cfg, protocol.CapabilityImage, "cutout")
	if err != nil || provider != "mk-cutout" || model != "vivat/toolkit-cutout" {
		t.Fatalf("cutout = %s/%s err=%v", provider, model, err)
	}
	// A second configured cutout provider makes the action ambiguous.
	cfg.Providers["mk-cutout-2"] = config.Provider{Protocol: "vivat-api-toolkit-cutout", Models: []string{"vivat/toolkit-cutout"}}
	_, _, err = ResolveAction(cfg, protocol.CapabilityImage, "cutout")
	if err == nil || !strings.Contains(err.Error(), "ambiguous") || !strings.Contains(err.Error(), "mk-cutout/vivat/toolkit-cutout") || !strings.Contains(err.Error(), "mk-cutout-2/vivat/toolkit-cutout") {
		t.Fatalf("cutout ambiguity error = %v", err)
	}
}

func TestResolveActionUnconfiguredListsBundledProviders(t *testing.T) {
	cfg := &config.Config{Providers: map[string]config.Provider{
		"mk-cutout": {Protocol: "vivat-api-toolkit-cutout", Models: []string{"vivat/toolkit-cutout"}},
	}}
	_, _, err := ResolveAction(cfg, protocol.CapabilityImage, "image-enhance")
	if err == nil || !strings.Contains(err.Error(), "no configured image model has action \"image-enhance\"") {
		t.Fatalf("unconfigured action error = %v", err)
	}
	if !strings.Contains(err.Error(), "vivat-api-toolkit-image-enhance") {
		t.Fatalf("unconfigured action error missing bundled provider hint: %v", err)
	}
	// Unknown action mentions the known action vocabulary.
	_, _, err = ResolveAction(cfg, protocol.CapabilityImage, "no-such-action")
	if err == nil || !strings.Contains(err.Error(), "no bundled provider declares this action") || !strings.Contains(err.Error(), "known actions:") || !strings.Contains(err.Error(), "cutout") {
		t.Fatalf("unknown action error = %v", err)
	}
}

func TestResolveActionVideoMatting(t *testing.T) {
	both := &config.Config{Providers: map[string]config.Provider{
		"p1": {Protocol: "vivat-api-toolkit-video-matte", Models: []string{"vivat/toolkit-video-matte-portrait"}},
		"p2": {Protocol: "vivat-api-toolkit-video-matte", Models: []string{"vivat/toolkit-video-matte-greenscreen"}},
	}}
	if _, _, err := ResolveAction(both, protocol.CapabilityVideo, "video-matte"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("video-matte with both providers error = %v", err)
	}
	provider, model, err := ResolveAction(both, protocol.CapabilityVideo, "video-matte-portrait")
	if err != nil || provider != "p1" || model != "vivat/toolkit-video-matte-portrait" {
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
	if _, ok := seen["vivat-api-toolkit-cutout"]; !ok {
		t.Fatalf("toolkit cutout provider missing from action providers: %+v", providers)
	}
	enhanceProviders := ActionProviders("image-enhance", protocol.CapabilityImage)
	enhanceSeen := map[string]bool{}
	for _, p := range enhanceProviders {
		enhanceSeen[p.Protocol] = true
	}
	if !enhanceSeen["vivat-api-toolkit-image-enhance"] {
		t.Fatalf("toolkit image enhancement provider missing from action providers: %+v", enhanceProviders)
	}
	voiceProviders := ActionProviders("voice-separate", protocol.CapabilityAudio)
	voiceSeen := map[string]bool{}
	for _, p := range voiceProviders {
		voiceSeen[p.Protocol] = true
	}
	if !voiceSeen["vivat-api-toolkit-separate-voice"] {
		t.Fatalf("cloud separate-voice provider missing from action providers: %+v", voiceProviders)
	}
	if _, ok := seen["volcengine-image-seg"]; ok {
		t.Fatalf("removed CVProcess provider still present in action providers: %+v", providers)
	}
	// An explicitly configured toolkit cutout provider resolves to its cutout model.
	cloudCfg := &config.Config{Providers: map[string]config.Provider{
		"toolkit-cutout": {Protocol: "vivat-api-toolkit-cutout", Models: []string{"vivat/toolkit-cutout"}},
	}}
	provider, model, err := ResolveAction(cloudCfg, protocol.CapabilityImage, "cutout")
	if err != nil || provider != "toolkit-cutout" || model != "vivat/toolkit-cutout" {
		t.Fatalf("toolkit cutout = %s/%s err=%v", provider, model, err)
	}

}

func TestResolveActionFixedToolWithoutModelList(t *testing.T) {
	cfg := &config.Config{Providers: map[string]config.Provider{
		"toolkit-video-enhance": {Protocol: "vivat-api-toolkit-video-enhance"},
		"toolkit-video-depth":   {Protocol: "vivat-api-toolkit-video-depth"},
	}}
	provider, model, err := ResolveAction(cfg, protocol.CapabilityVideo, "video-enhance")
	if err != nil || provider != "toolkit-video-enhance" || model != "vivat-api-toolkit-video-enhance" {
		t.Fatalf("video-enhance implicit model = %s/%s err=%v", provider, model, err)
	}
	provider, model, err = ResolveAction(cfg, protocol.CapabilityVideo, "video-depth")
	if err != nil || provider != "toolkit-video-depth" || model != "vivat-api-toolkit-video-depth" {
		t.Fatalf("video-depth implicit model = %s/%s err=%v", provider, model, err)
	}
}
