package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func runJSON(t *testing.T, args ...string) (int, map[string]any, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	var payload map[string]any
	if code == ExitOK {
		if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
			t.Fatalf("invalid json for %v: %v\n%s", args, err, out.String())
		}
	}
	return code, payload, errb.String()
}

func seedSurfaceHome(t *testing.T) {
	t.Helper()
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ark-main": {Protocol: "volcengine-ark-video", Models: []string{"seedream-5-lite", "seedance-pro"}},
		"deepseek": {Protocol: "deepseek-chat", Models: []string{"deepseek-chat"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestSurfaceLifecycle(t *testing.T) {
	seedSurfaceHome(t)

	code, payload, stderr := runJSON(t,
		"surface", "set", "video-editor",
		"--description", "video editing agent",
		"--packs", "video-editor",
		"--include", "vivat_generate",
		"--exclude", "vivat_doctor,vivat_config",
		"--providers", "ark-main,deepseek",
		"--models", "seedream-5-lite,seedance-*,deepseek-chat",
		"--default", "image=ark-main/seedream-5-lite",
		"--max-schema-bytes", "100000",
		"--allow-config=false",
		"--json",
	)
	if code != ExitOK {
		t.Fatalf("set exit = %d, stderr = %s", code, stderr)
	}
	if payload["format"] != "vivat.cli-surface@1" || payload["ok"] != true || payload["name"] != "video-editor" {
		t.Fatalf("set payload = %v", payload)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	s, ok := cfg.Surfaces["video-editor"]
	if !ok {
		t.Fatal("surface not persisted")
	}
	if s.Description != "video editing agent" || len(s.Tools.Packs) != 1 || s.Tools.Packs[0] != "video-editor" {
		t.Fatalf("surface tools = %+v", s)
	}
	if len(s.Models.Providers) != 2 || len(s.Models.Allow) != 3 || s.Models.Defaults["image"] != "ark-main/seedream-5-lite" {
		t.Fatalf("surface models = %+v", s.Models)
	}
	if s.Policy.MaxSchemaBytes != 100000 || s.Policy.AllowConfig == nil || *s.Policy.AllowConfig != false {
		t.Fatalf("surface policy = %+v", s.Policy)
	}

	// Idempotent update: omitted flags keep their old values.
	if code, _, stderr := runJSON(t, "surface", "set", "video-editor", "--description", "updated", "--json"); code != ExitOK {
		t.Fatalf("update exit = %d, stderr = %s", code, stderr)
	}
	cfg, _ = config.Load()
	s = cfg.Surfaces["video-editor"]
	if s.Description != "updated" || len(s.Tools.Packs) != 1 || s.Models.Providers == nil {
		t.Fatalf("update dropped fields: %+v", s)
	}
	// An explicit empty value clears that field.
	if code, _, stderr := runJSON(t, "surface", "set", "video-editor", "--include", "", "--json"); code != ExitOK {
		t.Fatalf("clear exit = %d, stderr = %s", code, stderr)
	}
	cfg, _ = config.Load()
	if len(cfg.Surfaces["video-editor"].Tools.Include) != 0 {
		t.Fatalf("include not cleared: %v", cfg.Surfaces["video-editor"].Tools.Include)
	}

	// list / show
	code, payload, stderr = runJSON(t, "surface", "list", "--json")
	if code != ExitOK {
		t.Fatalf("list exit = %d, stderr = %s", code, stderr)
	}
	if payload["format"] != "vivat.cli-surface@1" || payload["count"].(float64) != 1 {
		t.Fatalf("list payload = %v", payload)
	}
	code, payload, stderr = runJSON(t, "surface", "show", "video-editor", "--json")
	if code != ExitOK {
		t.Fatalf("show exit = %d, stderr = %s", code, stderr)
	}
	if payload["surface"].(map[string]any)["name"] != "video-editor" {
		t.Fatalf("show payload = %v", payload)
	}

	// resolve
	code, payload, stderr = runJSON(t, "surface", "resolve", "video-editor", "--json")
	if code != ExitOK {
		t.Fatalf("resolve exit = %d, stderr = %s", code, stderr)
	}
	if payload["format"] != "vivat.cli-surface-resolve@1" || payload["name"] != "video-editor" {
		t.Fatalf("resolve payload = %v", payload)
	}
	tools, _ := payload["tools"].([]any)
	if len(tools) == 0 || len(tools) != int(payload["count"].(float64)) {
		t.Fatalf("resolve tools = %v (count %v)", tools, payload["count"])
	}
	foundGenerate := false
	for _, raw := range tools {
		row := raw.(map[string]any)
		name := row["name"].(string)
		if name == "vivat_doctor" || name == "vivat_config" {
			t.Fatalf("excluded tool present: %s", name)
		}
		if row["source"] != "builtin" {
			t.Fatalf("source = %v", row["source"])
		}
		if name == "vivat_generate" {
			foundGenerate = true
		}
	}
	if !foundGenerate {
		t.Fatal("vivat_generate missing from resolved surface")
	}
	if payload["bytes"].(float64) <= 0 || payload["maxSchemaBytes"].(float64) != 100000 {
		t.Fatalf("bytes/max = %v/%v", payload["bytes"], payload["maxSchemaBytes"])
	}
	if payload["policy"].(map[string]any)["allowConfig"] != false {
		t.Fatalf("policy = %v", payload["policy"])
	}

	// tools ls bound to the surface via the global flag (flag after the subcommand).
	code, payload, stderr = runJSON(t, "tools", "ls", "--surface", "video-editor", "--json")
	if code != ExitOK {
		t.Fatalf("tools ls exit = %d, stderr = %s", code, stderr)
	}
	if payload["surface"] != "video-editor" || payload["maxSchemaBytes"].(float64) != 100000 {
		t.Fatalf("tools ls payload = %v", payload)
	}
	resolvedBytes := 0
	_, resolvePayload, _ := runJSON(t, "surface", "resolve", "video-editor", "--json")
	resolvedBytes = int(resolvePayload["bytes"].(float64))
	if int(payload["enabledBytes"].(float64)) != resolvedBytes {
		t.Fatalf("tools ls enabledBytes = %v, resolve bytes = %d", payload["enabledBytes"], resolvedBytes)
	}

	// unbound tools ls keeps the legacy shape
	code, payload, _ = runJSON(t, "tools", "ls", "--json")
	if code != ExitOK || payload["surface"] != nil {
		t.Fatalf("unbound tools ls = %d %v", code, payload["surface"])
	}

	// rm
	code, payload, stderr = runJSON(t, "surface", "rm", "video-editor", "--json")
	if code != ExitOK || payload["ok"] != true || payload["removed"] != true {
		t.Fatalf("rm = %d %v %s", code, payload, stderr)
	}
	if code, _, _ := runJSON(t, "surface", "rm", "video-editor", "--json"); code != ExitUsage {
		t.Fatalf("second rm exit = %d", code)
	}
}

func TestSurfaceErrorsAndValidation(t *testing.T) {
	seedSurfaceHome(t)

	// Unknown pack fails validation at set time and is not persisted.
	var out, errb bytes.Buffer
	code := run([]string{"surface", "set", "bad", "--packs", "no-such-pack", "--json"}, &out, &errb)
	if code != ExitUsage || !strings.Contains(errb.String(), "unknown pack") {
		t.Fatalf("bad set exit = %d, stderr = %s", code, errb.String())
	}
	cfg, _ := config.Load()
	if _, ok := cfg.Surfaces["bad"]; ok {
		t.Fatal("invalid surface was persisted")
	}

	// Unknown provider at set time.
	out.Reset()
	errb.Reset()
	code = run([]string{"surface", "set", "bad", "--providers", "ghost"}, &out, &errb)
	if code != ExitUsage || !strings.Contains(errb.String(), "not configured") {
		t.Fatalf("unknown provider exit = %d, stderr = %s", code, errb.String())
	}

	// Unknown surface name errors.
	if code, _, stderr := runJSON(t, "surface", "show", "ghost", "--json"); code != ExitUsage || !strings.Contains(stderr, "unknown surface") {
		t.Fatalf("show ghost = %d %s", code, stderr)
	}
	if code, _, stderr := runJSON(t, "surface", "resolve", "ghost", "--json"); code != ExitUsage || !strings.Contains(stderr, "unknown surface") {
		t.Fatalf("resolve ghost = %d %s", code, stderr)
	}
	if code, _, stderr := runJSON(t, "tools", "ls", "--surface", "ghost", "--json"); code != ExitUsage || !strings.Contains(stderr, "unknown surface") {
		t.Fatalf("bound ghost = %d %s", code, stderr)
	}

	// Budget overrun: set is accepted (definition shape is valid) but resolve
	// fails with the budget message and the entry point refuses to bind.
	if code, _, stderr := runJSON(t, "surface", "set", "tiny", "--packs", "generate", "--max-schema-bytes", "10", "--json"); code != ExitOK {
		t.Fatalf("tiny set = %d %s", code, stderr)
	}
	if code, _, stderr := runJSON(t, "surface", "resolve", "tiny", "--json"); code != ExitError || !strings.Contains(stderr, "over maxSchemaBytes 10") {
		t.Fatalf("tiny resolve = %d %s", code, stderr)
	}
	if code, _, stderr := runJSON(t, "tools", "ls", "--surface", "tiny", "--json"); code != ExitError || !strings.Contains(stderr, "over maxSchemaBytes") {
		t.Fatalf("tiny bind = %d %s", code, stderr)
	}
}

func TestSurfaceEnvBinding(t *testing.T) {
	seedSurfaceHome(t)
	if code, _, stderr := runJSON(t, "surface", "set", "minimal", "--packs", "assets", "--providers", "deepseek", "--json"); code != ExitOK {
		t.Fatalf("set = %d %s", code, stderr)
	}
	t.Setenv("VIVAT_SURFACE", "minimal")

	code, payload, stderr := runJSON(t, "tools", "ls", "--json")
	if code != ExitOK {
		t.Fatalf("env bound tools ls = %d %s", code, stderr)
	}
	if payload["surface"] != "minimal" {
		t.Fatalf("surface = %v", payload["surface"])
	}
	// management commands still work while a surface is bound
	var outBuf, errBuf bytes.Buffer
	if code := run([]string{"surface", "resolve", "minimal", "--json"}, &outBuf, &errBuf); code != ExitOK {
		t.Fatalf("resolve under env binding = %d %s", code, errBuf.String())
	}
	// flag beats env
	code, payload, stderr = runJSON(t, "tools", "ls", "--surface", "minimal", "--json")
	if code != ExitOK || payload["surface"] != "minimal" {
		t.Fatalf("flag under env = %d %s", code, stderr)
	}
	// unknown env surface fails usage
	t.Setenv("VIVAT_SURFACE", "ghost")
	if code, _, stderr := runJSON(t, "tools", "ls", "--json"); code != ExitUsage || !strings.Contains(stderr, "unknown surface") {
		t.Fatalf("ghost env = %d %s", code, stderr)
	}
}
