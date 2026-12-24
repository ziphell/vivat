package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestPluginToolHandlers(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"p":  {Protocol: "deepseek-chat", APIKey: "k", Models: []string{"m"}},
			"ar": {Protocol: "volcengine-ark-audio", APIKey: "k", Models: []string{"doubao-seed-audio-1-5-261128"}},
		},
		Models: config.Models{Defaults: map[string]string{"text": "p/m"}},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, "plugins", "acme")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
  "apiVersion": "yingce.plugin/v2",
  "id": "acme",
  "name": "Acme",
  "version": "1.0.0",
  "contributes": {
    "tools": [
      {
        "name": "pick_models",
        "baseTool": "vivat_models",
        "fixed": {"capability": "text"},
        "map": {"kind": "capability"},
        "inputSchema": {"type": "object", "properties": {"kind": {"type": "string"}}}
      },
      {
        "name": "timeline_state_alias",
        "baseTool": "vivat_timeline",
        "fixed": {"action": "state"},
        "map": {"path": "path"},
        "inputSchema": {"type": "object", "properties": {"path": {"type": "string"}}, "required": ["path"]}
      }
    ]
  }
}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	handlers := BuildHandlers()
	pick := handlers["pick_models"]
	if pick == nil {
		t.Fatal("pick_models handler missing")
	}
	out, isErr := pick(context.Background(), map[string]any{"kind": "audio"})
	if isErr {
		t.Fatalf("pick_models error: %s", out)
	}
	var payload struct {
		Count  int `json:"count"`
		Models []struct {
			ID string `json:"id"`
		} `json:"models"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("decode: %v (%s)", err, out)
	}
	if payload.Count != 1 || len(payload.Models) != 1 || payload.Models[0].ID != "ar://doubao-seed-audio-1-5-261128" {
		t.Fatalf("mapped capability arg did not reach vivat_models: %s", out)
	}
	// Fixed capability=text wins when the caller omits the mapped arg.
	out2, isErr := pick(context.Background(), map[string]any{})
	if isErr || !containsSubstr(out2, "p://m") {
		t.Fatalf("fixed args not applied: %s (err=%v)", out2, isErr)
	}
	// Rich content handler mirrors the plugin tool wrapping vivat_timeline.
	if BuildContentHandlers()["timeline_state_alias"] == nil {
		t.Fatal("plugin tool wrapping vivat_timeline missing from content handlers")
	}
}

func containsSubstr(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}
