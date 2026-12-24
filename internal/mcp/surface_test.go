package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

func seedMCPSurface(t *testing.T, allowConfig *bool) {
	t.Helper()
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"ds":    {Protocol: "deepseek-chat", APIKey: "k", Models: []string{"deepseek-chat"}},
			"other": {Protocol: "deepseek-chat", APIKey: "k", Models: []string{"deepseek-chat"}},
		},
		Tools: config.ToolsConfig{AllowConfig: true},
		Surfaces: map[string]config.Surface{
			"s": {
				Tools:  config.SurfaceTools{Packs: []string{"generate", "models", "config"}},
				Models: config.SurfaceModels{Providers: []string{"ds"}, Allow: []string{"deepseek-chat"}},
				Policy: config.SurfacePolicy{AllowConfig: allowConfig},
			},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
}

func callRPC(t *testing.T, server *Server, lines ...string) []map[string]any {
	t.Helper()
	var out bytes.Buffer
	server.In = strings.NewReader(strings.Join(lines, ""))
	server.Out = &out
	if err := server.Serve(context.Background()); err != nil {
		t.Fatal(err)
	}
	return decodeLines(t, out.String())
}

func callSurfaceTool(t *testing.T, server *Server, id int, name string, args map[string]any) (text string, isError bool, rpcErr string) {
	t.Helper()
	msgs := callRPC(t, server, rpcLine(map[string]any{
		"jsonrpc": "2.0", "id": id, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	}))
	if len(msgs) != 1 {
		t.Fatalf("messages = %d", len(msgs))
	}
	if e, ok := msgs[0]["error"].(map[string]any); ok {
		return "", true, e["message"].(string)
	}
	res := msgs[0]["result"].(map[string]any)
	content := res["content"].([]any)[0].(map[string]any)["text"].(string)
	isErr, _ := res["isError"].(bool)
	return content, isErr, ""
}

func TestMCPSurfaceExposureAndEnforcement(t *testing.T) {
	no := false
	seedMCPSurface(t, &no)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	res, err := surface.Resolve(cfg, "s", toolbox.DetectCapabilities())
	if err != nil {
		t.Fatal(err)
	}
	if err := surface.Bind("s"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(surface.Reset)

	server := NewServer(res.Tools)
	server.Surface = "s"

	// tools/list only advertises the surface's tools.
	msgs := callRPC(t, server,
		rpcLine(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}),
	)
	list := msgs[0]["result"].(map[string]any)["tools"].([]any)
	seen := map[string]bool{}
	for _, item := range list {
		seen[item.(map[string]any)["name"].(string)] = true
	}
	if !seen["vivat_generate"] || !seen["vivat_models"] || seen["vivat_doctor"] {
		t.Fatalf("exposed tools = %v", seen)
	}

	// tools/call for a tool outside the surface is refused with the surface name.
	_, isErr, rpcErr := callSurfaceTool(t, server, 2, "vivat_doctor", map[string]any{})
	if !isErr || !strings.Contains(rpcErr, `tool "vivat_doctor" is not exposed by surface "s"`) || !strings.Contains(rpcErr, "vivat surface show s") {
		t.Fatalf("outside tool: isErr=%v rpcErr=%q", isErr, rpcErr)
	}

	// vivat_models only lists providers/models allowed by the surface.
	text, isErr, rpcErr := callSurfaceTool(t, server, 3, "vivat_models", map[string]any{})
	if isErr {
		t.Fatalf("models call failed: %s", rpcErr)
	}
	if !strings.Contains(text, `"ds://deepseek-chat"`) || strings.Contains(text, `"other/deepseek-chat"`) {
		t.Fatalf("models payload = %s", text)
	}

	// Provider outside the surface is refused on generate.
	text, isErr, _ = callSurfaceTool(t, server, 4, "vivat_generate", map[string]any{
		"capability": "text", "provider": "other", "model": "deepseek-chat", "prompt": "hi", "dry_run": true,
	})
	if !isErr || !strings.Contains(text, "is not allowed by surface") || !strings.Contains(text, "other") {
		t.Fatalf("disallowed provider: isErr=%v text=%s", isErr, text)
	}

	// Model outside the surface allowlist is refused on generate.
	text, isErr, _ = callSurfaceTool(t, server, 5, "vivat_generate", map[string]any{
		"capability": "text", "provider": "ds", "model": "not-allowed", "prompt": "hi", "dry_run": true,
	})
	if !isErr {
		t.Fatalf("disallowed model should fail: %s", text)
	}

	// Provider inside the surface works (dry run, no network).
	text, isErr, rpcErr = callSurfaceTool(t, server, 6, "vivat_generate", map[string]any{
		"capability": "text", "provider": "ds", "model": "deepseek-chat", "prompt": "hi", "dry_run": true,
	})
	if isErr {
		t.Fatalf("allowed generate failed: %s (rpc %s)", text, rpcErr)
	}
	if !strings.Contains(text, `"provider":"ds"`) && !strings.Contains(text, `"provider": "ds"`) {
		t.Fatalf("generate payload = %s", text)
	}

	// Config writes are blocked by the surface policy (policy.allowConfig=false).
	text, isErr, _ = callSurfaceTool(t, server, 7, "vivat_config", map[string]any{
		"action": "provider_add", "id": "newp", "protocol": "deepseek-chat", "key": "k",
	})
	if !isErr || !strings.Contains(text, "disabled by surface") {
		t.Fatalf("config write gate: isErr=%v text=%s", isErr, text)
	}
}

func TestMCPSurfaceConfigWritesAllowed(t *testing.T) {
	seedMCPSurface(t, nil) // surface inherits global allowConfig=true
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	res, err := surface.Resolve(cfg, "s", toolbox.DetectCapabilities())
	if err != nil {
		t.Fatal(err)
	}
	if err := surface.Bind("s"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(surface.Reset)
	server := NewServer(res.Tools)
	server.Surface = "s"

	text, isErr, _ := callSurfaceTool(t, server, 1, "vivat_config", map[string]any{
		"action": "provider_add", "id": "newp", "protocol": "deepseek-chat", "key": "k",
	})
	if isErr {
		t.Fatalf("inherited allowConfig should allow writes: %s", text)
	}
	// The write landed in the raw config (not a narrowed view): both providers still present.
	after, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := after.Providers["other"]; !ok {
		t.Fatalf("config save dropped providers outside the surface: %+v", after.Providers)
	}
	if _, ok := after.Providers["newp"]; !ok {
		t.Fatalf("provider_add did not persist: %+v", after.Providers)
	}
	// Sanity: persisted JSON contains surfaces too.
	raw, _ := json.Marshal(after)
	if !strings.Contains(string(raw), `"surfaces"`) {
		t.Fatalf("surfaces dropped from config: %s", raw)
	}
}
