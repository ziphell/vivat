package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestPluginContributesToolsEndToEnd(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	seedAgentProvider(t, "deepseek-chat", "http://127.0.0.1:1")

	dir := filepath.Join(home, "acme-tools")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
  "apiVersion": "yingce.plugin/v2",
  "id": "acme-tools",
  "name": "Acme tools",
  "version": "1.0.0",
  "contributes": {
    "tools": [
      {
        "name": "acme_models",
        "title": "Acme audio models",
        "description": "List audio models (fixed capability=audio).",
        "baseTool": "vivat_models",
        "fixed": {"capability": "audio"},
        "inputSchema": {"type": "object", "properties": {"model": {"type": "string"}}}
      },
      {
        "name": "acme_voice",
        "title": "Acme voiceover",
        "description": "Voiceover wrapper over vivat_generate.",
        "policy": "spend",
        "baseTool": "vivat_generate",
        "fixed": {"capability": "audio", "model": "doubao-seed-audio-1-5-261128"},
        "map": {"text": "prompt"},
        "inputSchema": {"type": "object", "properties": {"text": {"type": "string"}}, "required": ["text"]}
      }
    ]
  }
}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := runCLIBuf("plugin", "validate", dir, "--json"); code != ExitOK {
		t.Fatalf("plugin validate exit=%d err=%s out=%s", code, errOut, out)
	}
	if code, out, errOut := runCLIBuf("plugin", "add", dir, "--json"); code != ExitOK {
		t.Fatalf("plugin add exit=%d err=%s out=%s", code, errOut, out)
	}

	// Capability catalog lists plugin tools with policy/source.
	code, out, errOut := runCLIBuf("capabilities", "ls", "--kind", "tool", "--json")
	if code != ExitOK {
		t.Fatalf("capabilities ls exit=%d err=%s", code, errOut)
	}
	if !strings.Contains(out, `"name": "acme_voice"`) || !strings.Contains(out, `"source": "plugin"`) || !strings.Contains(out, `"policy": "spend"`) {
		t.Fatalf("capabilities missing plugin tool: %s", out)
	}

	// Agent definitions can enable plugin tools explicitly (no surface bound).
	specPath := filepath.Join(home, "agents", "plug.json")
	if err := os.MkdirAll(filepath.Dir(specPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specPath, []byte(`{"id":"plug","tools":{"include":["acme_models","acme_voice"]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runCLIBuf("agents", "explain", "plug", "--json")
	if code != ExitOK {
		t.Fatalf("explain plug exit=%d err=%s", code, errOut)
	}
	if !strings.Contains(out, `"acme_models"`) || !strings.Contains(out, `"acme_voice"`) {
		t.Fatalf("agent explain missing plugin tools: %s", out)
	}

	// A bound surface is still the ceiling: plugin tools need surface opt-in.
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Surfaces = map[string]config.Surface{
		"narrow": {Tools: config.SurfaceTools{Include: []string{"vivat_models"}}},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runCLIBuf("--surface", "narrow", "agents", "explain", "plug", "--json")
	if code != ExitOK {
		t.Fatalf("explain under surface exit=%d err=%s", code, errOut)
	}
	var narrowed map[string]any
	if err := json.Unmarshal([]byte(out), &narrowed); err != nil {
		t.Fatalf("decode explain: %v", err)
	}
	comp := narrowed["composition"].(map[string]any)
	for _, raw := range comp["tools"].([]any) {
		name := raw.(string)
		if name == "acme_voice" || name == "acme_models" {
			t.Fatalf("plugin tool leaked past the surface ceiling: %s", name)
		}
	}
	if !strings.Contains(out, "not allowed by surface") {
		t.Fatalf("expected surface ceiling warning: %s", out)
	}

	// A tool that tries to relax the base policy is rejected at validation.
	badDir := filepath.Join(home, "bad-tools")
	if err := os.MkdirAll(badDir, 0o755); err != nil {
		t.Fatal(err)
	}
	bad := strings.Replace(manifest, `"id": "acme-tools"`, `"id": "bad-tools"`, 1)
	bad = strings.Replace(bad, `"name": "acme_voice"`, `"name": "bad_voice"`, 1)
	bad = strings.Replace(bad, `"policy": "spend"`, `"policy": "read"`, 1)
	if err := os.WriteFile(filepath.Join(badDir, "manifest.json"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut = runCLIBuf("plugin", "validate", badDir, "--json")
	if code == ExitOK || !strings.Contains(errOut, "must match the base tool policy") {
		t.Fatalf("policy relaxation should be rejected: exit=%d err=%s", code, errOut)
	}
}
