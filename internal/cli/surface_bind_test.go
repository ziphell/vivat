package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func seedBindHome(t *testing.T) {
	t.Helper()
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"ds":    {Protocol: "deepseek-chat", APIKey: "k1", Models: []string{"deepseek-chat", "pro-model"}},
			"other": {Protocol: "deepseek-chat", APIKey: "k2", Models: []string{"deepseek-chat"}},
		},
		Models: config.Models{Defaults: map[string]string{"text": "ds/deepseek-chat"}},
		Surfaces: map[string]config.Surface{
			"s": {
				Tools:  config.SurfaceTools{Packs: []string{"generate", "models"}},
				Models: config.SurfaceModels{Providers: []string{"ds"}, Allow: []string{"deepseek-chat"}},
			},
			"s2": {
				Tools:  config.SurfaceTools{Packs: []string{"generate"}},
				Models: config.SurfaceModels{Providers: []string{"other"}, Allow: []string{"deepseek-chat"}, Defaults: map[string]string{"text": "other/deepseek-chat"}},
			},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
}

func runGenPlan(t *testing.T, args ...string) (int, map[string]any, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	if code != ExitOK {
		return code, nil, errb.String()
	}
	var payload struct {
		Plan map[string]any `json:"plan"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("bad dry-run json: %v\n%s", err, out.String())
	}
	return code, payload.Plan, errb.String()
}

func TestSurfaceBindGenDryRun(t *testing.T) {
	seedBindHome(t)

	// Flag anywhere binds; the surface's model plane resolves the target.
	code, plan, stderr := runGenPlan(t, "gen", "text", "--prompt", "hi", "--dry-run", "--json", "--surface", "s")
	if code != ExitOK {
		t.Fatalf("dry-run under surface = %d, stderr = %s", code, stderr)
	}
	if plan["provider"] != "ds" || plan["model"] != "deepseek-chat" {
		t.Fatalf("plan = %v", plan)
	}

	// Surface defaults override models.defaults.
	code, plan, stderr = runGenPlan(t, "--surface", "s2", "gen", "text", "--prompt", "hi", "--dry-run", "--json")
	if code != ExitOK {
		t.Fatalf("dry-run s2 = %d, stderr = %s", code, stderr)
	}
	if plan["provider"] != "other" {
		t.Fatalf("s2 default plan = %v", plan)
	}

	// Provider outside the surface is refused, before any network call.
	var out, errb bytes.Buffer
	if code := run([]string{"gen", "text", "--provider", "other", "--model", "deepseek-chat", "--prompt", "hi", "--dry-run", "--json", "--surface", "s"}, &out, &errb); code != ExitError {
		t.Fatalf("disallowed provider exit = %d", code)
	} else if !strings.Contains(errb.String(), `provider "other" is not allowed by surface "s"`) {
		t.Fatalf("stderr = %s", errb.String())
	}

	// Model outside the allowlist is refused.
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "text", "--provider", "ds", "--model", "pro-model", "--prompt", "hi", "--dry-run", "--json", "--surface", "s"}, &out, &errb); code != ExitError {
		t.Fatalf("disallowed model exit = %d", code)
	} else if !strings.Contains(errb.String(), `model "pro-model" is not allowed by surface "s"`) {
		t.Fatalf("stderr = %s", errb.String())
	}

	// VIVAT_SURFACE binds the same way.
	t.Setenv("VIVAT_SURFACE", "s")
	code, plan, stderr = runGenPlan(t, "gen", "text", "--provider", "ds", "--model", "deepseek-chat", "--prompt", "hi", "--dry-run", "--json")
	if code != ExitOK || plan["provider"] != "ds" {
		t.Fatalf("env-bound dry-run = %d %v %s", code, plan, stderr)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "text", "--provider", "other", "--model", "deepseek-chat", "--prompt", "hi", "--dry-run", "--json"}, &out, &errb); code != ExitError {
		t.Fatalf("env-bound disallowed provider exit = %d", code)
	}
}

func TestMCPConfigCarriesSurface(t *testing.T) {
	seedBindHome(t)

	// print-config writes `--surface <name>` instead of --pack when bound.
	var out, errb bytes.Buffer
	if code := run([]string{"mcp", "--surface", "s", "--print-config", "json"}, &out, &errb); code != ExitOK {
		t.Fatalf("print-config exit = %d, stderr = %s", code, errb.String())
	}
	var entry map[string]any
	if err := json.Unmarshal(out.Bytes(), &entry); err != nil {
		t.Fatalf("bad config json: %v\n%s", err, out.String())
	}
	servers := entry["mcpServers"].(map[string]any)
	vivatEntry := servers["vivat"].(map[string]any)
	args := vivatEntry["args"].([]any)
	got := make([]string, 0, len(args))
	for _, a := range args {
		got = append(got, a.(string))
	}
	want := []string{"mcp", "--surface", "s"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("args = %v, want %v", got, want)
	}

	// --list-tools under a surface lists only that surface's exposed tools.
	out.Reset()
	errb.Reset()
	if code := run([]string{"mcp", "--surface", "s", "--list-tools"}, &out, &errb); code != ExitOK {
		t.Fatalf("list-tools exit = %d, stderr = %s", code, errb.String())
	}
	listed := strings.Fields(out.String())
	if len(listed) == 0 {
		t.Fatal("no tools listed")
	}
	seen := map[string]bool{}
	for _, n := range listed {
		seen[n] = true
	}
	if !seen["vivat_generate"] || !seen["vivat_models"] {
		t.Fatalf("listed = %v", listed)
	}
	if seen["vivat_doctor"] || seen["vivat_config"] {
		t.Fatalf("surface leaked tools: %v", listed)
	}

	// Explicit --pack only narrows a bound surface.
	out.Reset()
	errb.Reset()
	if code := run([]string{"mcp", "--surface", "s", "--pack", "doctor", "--list-tools"}, &out, &errb); code != ExitOK {
		t.Fatalf("narrowed list-tools exit = %d, stderr = %s", code, errb.String())
	}
	if strings.TrimSpace(out.String()) != "" {
		t.Fatalf("--pack must only narrow the surface, got: %s", out.String())
	}
}
