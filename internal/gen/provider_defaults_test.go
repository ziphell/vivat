package gen

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestApplyRequestDefaultsMergeAndCopy(t *testing.T) {
	genTrue := true
	d := &config.RequestDefaults{
		AspectRatio: "16:9", Resolution: "1K", Quality: "high", Duration: 5, Count: 2,
		GenerateAudio: &genTrue, TimeoutSeconds: 90,
		ProviderOptions: map[string]map[string]any{"volcengine-ark-audio": {"voice": "v1", "speech_rate": 10}},
		Extra:           map[string]any{"a": "b", "nested": map[string]any{"x": 1, "y": 2}},
	}
	cfg := &config.Config{Providers: map[string]config.Provider{"ark": {Protocol: "volcengine-ark-audio", RequestDefaults: d}}}

	req := Request{ProviderID: "ark", Capability: protocol.CapabilityAudio}
	ApplyRequestDefaults(cfg, &req)
	if req.AspectRatio != "16:9" || req.Resolution != "1K" || req.Quality != "high" || req.Duration != 5 || req.ImageCount != 2 {
		t.Fatalf("scalar defaults not applied: %+v", req)
	}
	if req.GenerateAudio == nil || !*req.GenerateAudio {
		t.Fatalf("generateAudio default = %v", req.GenerateAudio)
	}
	if req.Timeout.Seconds() != 90 {
		t.Fatalf("timeout = %v", req.Timeout)
	}
	if req.ProviderOptions["volcengine-ark-audio"]["voice"] != "v1" || req.ProviderOptions["volcengine-ark-audio"]["speech_rate"] != 10 {
		t.Fatalf("providerOptions = %+v", req.ProviderOptions)
	}
	if req.Extra["a"] != "b" || req.Extra["nested"].(map[string]any)["x"] != 1 {
		t.Fatalf("extra = %+v", req.Extra)
	}

	// Explicit caller values win; nested maps merge recursively.
	genFalse := false
	req2 := Request{
		ProviderID: "ark", AspectRatio: "9:16", Duration: 9, GenerateAudio: &genFalse,
		ProviderOptions: map[string]map[string]any{"volcengine-ark-audio": {"voice": "mine"}},
		Extra:           map[string]any{"nested": map[string]any{"y": 9}},
	}
	ApplyRequestDefaults(cfg, &req2)
	if req2.AspectRatio != "9:16" || req2.Duration != 9 || req2.ImageCount != 2 {
		t.Fatalf("explicit scalars not preserved: %+v", req2)
	}
	if req2.GenerateAudio == nil || *req2.GenerateAudio {
		t.Fatalf("explicit generateAudio=false was overridden")
	}
	if req2.ProviderOptions["volcengine-ark-audio"]["voice"] != "mine" || req2.ProviderOptions["volcengine-ark-audio"]["speech_rate"] != 10 {
		t.Fatalf("providerOptions merge = %+v", req2.ProviderOptions)
	}
	nested := req2.Extra["nested"].(map[string]any)
	if nested["x"] != 1 || nested["y"] != 9 || req2.Extra["a"] != "b" {
		t.Fatalf("extra recursive merge = %+v", req2.Extra)
	}

	// The config defaults are never mutated through the request.
	req2.ProviderOptions["volcengine-ark-audio"]["voice"] = "changed"
	req2.Extra["nested"].(map[string]any)["x"] = 99
	if d.ProviderOptions["volcengine-ark-audio"]["voice"] != "v1" || d.Extra["nested"].(map[string]any)["x"] != 1 {
		t.Fatalf("config defaults mutated: %+v %+v", d.ProviderOptions, d.Extra)
	}
}

func TestProviderRequestDefaultsInDryRun(t *testing.T) {
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ark": {
			Protocol: "volcengine-ark-audio", APIKey: "k", Models: []string{"doubao-seed-audio-1-5-261128"},
			RequestDefaults: &config.RequestDefaults{
				ProviderOptions: map[string]map[string]any{"volcengine-ark-audio": {"voice": "default_voice"}},
			},
		},
	}}
	base := Request{
		Capability: protocol.CapabilityAudio, ProviderID: "ark", Model: "doubao-seed-audio-1-5-261128",
		Prompt: "hello", DryRun: true,
	}
	res, err := Run(context.Background(), cfg, base)
	if err != nil {
		t.Fatalf("dry run with defaults: %v", err)
	}
	if res.Plan == nil {
		t.Fatal("no plan")
	}
	body, _ := json.Marshal(res.Plan.Body)
	if !strings.Contains(string(body), `"speaker://default_voice"`) {
		t.Fatalf("plan body missing provider default: %s", body)
	}
	// Explicit provider_options override the provider default.
	override := base
	override.ProviderOptions = map[string]map[string]any{"volcengine-ark-audio": {"voice": "explicit_voice"}}
	res2, err := Run(context.Background(), cfg, override)
	if err != nil {
		t.Fatal(err)
	}
	body2, _ := json.Marshal(res2.Plan.Body)
	if !strings.Contains(string(body2), `"speaker://explicit_voice"`) || strings.Contains(string(body2), "default_voice") {
		t.Fatalf("explicit option did not win: %s", body2)
	}
}

func TestRequestDefaultsJSONRoundTrip(t *testing.T) {
	var cfg config.Config
	raw := `{"providers":{"ark":{"protocol":"volcengine-ark-audio","requestDefaults":{"generateAudio":false,"timeoutSeconds":45,"providerOptions":{"volcengine-ark-audio":{"voice":"v"}},"extra":{"audioVoice":"x"}}}}}`
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	d := cfg.Providers["ark"].RequestDefaults
	if d == nil || d.GenerateAudio == nil || *d.GenerateAudio || d.TimeoutSeconds != 45 || d.ProviderOptions["volcengine-ark-audio"]["voice"] != "v" || d.Extra["audioVoice"] != "x" {
		t.Fatalf("decoded requestDefaults = %+v", d)
	}
	round, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(round), `"requestDefaults"`) || !strings.Contains(string(round), `"generateAudio":false`) {
		t.Fatalf("round-trip missing requestDefaults: %s", round)
	}
}
