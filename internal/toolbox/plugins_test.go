package toolbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePluginManifest(t *testing.T, home, id, manifest string) {
	t.Helper()
	dir := filepath.Join(home, "plugins", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPluginToolsCatalogResolvePolicyArgs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	manifest := `{
  "apiVersion": "yingce.plugin/v2",
  "id": "acme",
  "name": "Acme",
  "version": "1.0.0",
  "contributes": {
    "tools": [
      {
        "name": "acme_voice",
        "pack": "acme-voice",
        "title": "Acme voice",
        "description": "Voiceover with the Acme voice model.",
        "policy": "spend",
        "baseTool": "vivat_generate",
        "fixed": {"capability": "audio", "model": "acme-tts-1", "extra": {"audioVoice": "default_voice"}},
        "map": {"text": "prompt", "voice": "extra.audioVoice", "speed": "extra.speechRate", "dry": "dry_run"},
        "inputSchema": {"type": "object", "properties": {"text": {"type": "string"}, "voice": {"type": "string"}, "speed": {"type": "number"}, "dry": {"type": "boolean"}}, "required": ["text"]}
      },
      {
        "name": "acme_models",
        "baseTool": "vivat_models",
        "fixed": {"capability": "audio"},
        "inputSchema": {"type": "object", "properties": {"model": {"type": "string"}}}
      },
      {"name": "acme_bad_base", "baseTool": "nope_tool"},
      {"name": "acme_relaxed", "baseTool": "vivat_generate", "policy": "read"},
      {"name": "Bad-Name", "baseTool": "vivat_models"},
      {"name": "acme_bad_map", "baseTool": "vivat_models", "map": {"x": "../escape"}}
    ]
  }
}`
	writePluginManifest(t, home, "acme", manifest)

	defs := PluginTools()
	if len(defs) != 2 {
		t.Fatalf("valid plugin tools = %d: %+v", len(defs), defs)
	}
	byName := map[string]PluginTool{}
	for _, d := range defs {
		byName[d.Name] = d
	}
	pt, ok := byName["acme_voice"]
	if !ok {
		t.Fatal("acme_voice missing")
	}
	if pt.Plugin != "acme" || pt.BaseTool != "vivat_generate" || pt.Policy != KindSpend || pt.Pack != "acme-voice" {
		t.Fatalf("acme_voice = %+v", pt)
	}
	if _, ok := byName["acme_models"]; !ok {
		t.Fatal("acme_models missing (no-map passthrough tool)")
	}

	// Catalog includes the contributed tools with source=plugin.
	var catTool *Tool
	for _, tool := range Catalog() {
		if tool.Name == "acme_voice" {
			cp := tool
			catTool = &cp
		}
	}
	if catTool == nil || catTool.Source != "plugin" || catTool.Pack != "acme-voice" || catTool.Description == "" {
		t.Fatalf("catalog plugin tool = %+v", catTool)
	}
	if !IsTool("acme_voice") || !IsKnownName("acme_voice") || !IsKnownName("plugin:acme") {
		t.Fatal("plugin tool / pack should be known")
	}
	if IsBuiltinTool("acme_voice") {
		t.Fatal("plugin tool must not be a builtin tool")
	}
	pol, ok := PolicyOf("acme_voice")
	if !ok || pol.Kind != KindSpend {
		t.Fatalf("policy = %+v (ok=%v)", pol, ok)
	}
	if IsGenerateTool("acme_voice") != true || IsGenerateTool("acme_models") != false {
		t.Fatal("IsGenerateTool should follow the base tool")
	}

	// Opt-in: plugin pack / tool name selects it; default packs do not.
	res, err := Resolve([]string{"plugin:acme"}, nil)
	if err != nil || len(res) != 2 {
		t.Fatalf("resolve plugin pack = %+v err=%v", res, err)
	}
	got := map[string]bool{}
	for _, rt := range res {
		got[rt.Name] = true
	}
	if !got["acme_voice"] || !got["acme_models"] {
		t.Fatalf("resolve plugin pack names = %v", got)
	}
	all, err := Resolve([]string{"all"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range all {
		if strings.HasPrefix(tool.Source, "plugin") || tool.Name == "acme_voice" {
			t.Fatalf("plugin tool leaked into the default all pack: %s", tool.Name)
		}
	}
	if names := PackNames(); !contains(names, "plugin:acme") {
		t.Fatalf("PackNames missing plugin:acme: %v", names)
	}

	// Argument resolution: fixed args + mapped caller args (dotted paths), unmapped dropped.
	args := ResolvePluginToolArgs(pt, map[string]any{"text": "hello", "voice": "v2", "speed": 1.2, "dry": true, "unused": "drop"})
	if args["prompt"] != "hello" || args["capability"] != "audio" || args["model"] != "acme-tts-1" || args["dry_run"] != true {
		t.Fatalf("args = %v", args)
	}
	extra, _ := args["extra"].(map[string]any)
	if extra["audioVoice"] != "v2" || extra["speechRate"] != 1.2 {
		t.Fatalf("extra = %v", extra)
	}
	if _, has := args["unused"]; has {
		t.Fatalf("unmapped arg should be dropped: %v", args)
	}
	// The fixed map must not be mutated by caller args.
	if pt.Fixed["extra"].(map[string]any)["audioVoice"] != "default_voice" {
		t.Fatalf("fixed args mutated: %v", pt.Fixed)
	}

	// No map: fixed + caller args pass through.
	models := byName["acme_models"]
	pass := ResolvePluginToolArgs(models, map[string]any{"model": "x"})
	if pass["capability"] != "audio" || pass["model"] != "x" {
		t.Fatalf("passthrough args = %v", pass)
	}
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
