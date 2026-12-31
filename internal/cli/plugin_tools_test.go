package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPluginContributesToolsEndToEnd(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	seedCLIProvider(t, "deepseek-chat", "http://127.0.0.1:1")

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
