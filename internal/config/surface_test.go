package config

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestSurfaceConfigRoundTrip(t *testing.T) {
	t.Setenv(EnvHome, t.TempDir())
	no := false
	cfg := &Config{
		Providers: map[string]Provider{"ark-main": {Protocol: "volcengine-ark-video", APIKey: "secret-key"}},
		Surfaces: map[string]Surface{
			"video-editor": {
				Description: "video editing agent",
				Tools: SurfaceTools{
					Packs:   []string{"video-editor"},
					Include: []string{"vivat_generate"},
					Exclude: []string{"vivat_config"},
				},
				Models: SurfaceModels{
					Providers: []string{"ark-main"},
					Allow:     []string{"seedream-5-lite", "seedance-*"},
					Defaults:  map[string]string{"image": "ark-main/seedream-5-lite"},
				},
				Policy: SurfacePolicy{AllowConfig: &no, MaxSchemaBytes: 20000},
			},
		},
	}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.Surfaces, cfg.Surfaces) {
		t.Fatalf("surfaces roundtrip mismatch:\n got %+v\nwant %+v", loaded.Surfaces, cfg.Surfaces)
	}
	// allowConfig is tri-state on disk (pointer set to false survives as false).
	raw, _ := json.Marshal(loaded)
	var plain map[string]any
	if err := json.Unmarshal(raw, &plain); err != nil {
		t.Fatal(err)
	}
	surfaces, _ := plain["surfaces"].(map[string]any)
	ve, _ := surfaces["video-editor"].(map[string]any)
	policy, _ := ve["policy"].(map[string]any)
	if v, ok := policy["allowConfig"].(bool); !ok || v {
		t.Fatalf("allowConfig pointer not serialized: %v", policy["allowConfig"])
	}
	// Surfaces never carry secrets.
	if strings.Contains(string(raw), `"surfaces"`) && strings.Count(string(raw), "secret-key") != 1 {
		t.Fatalf("unexpected secret occurrence in serialized config: %s", raw)
	}
}

func TestRedactedKeepsSurfaces(t *testing.T) {
	cfg := &Config{
		Providers: map[string]Provider{"p": {APIKey: "key"}},
		Surfaces: map[string]Surface{
			"s": {Description: "d", Tools: SurfaceTools{Packs: []string{"core"}}},
		},
	}
	red := cfg.Redacted()
	if len(red.Surfaces) != 1 || red.Surfaces["s"].Description != "d" {
		t.Fatalf("surfaces dropped by Redacted: %+v", red.Surfaces)
	}
	if red.Providers["p"].APIKey != "<redacted>" {
		t.Fatalf("provider not redacted: %+v", red.Providers["p"])
	}
}
