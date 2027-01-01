package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

func rpcLine(v any) string {
	data, _ := json.Marshal(v)
	return string(data) + "\n"
}

func decodeLines(t *testing.T, out string) []map[string]any {
	t.Helper()
	var messages []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var msg map[string]any
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatalf("bad response line: %v\n%s", err, line)
		}
		messages = append(messages, msg)
	}
	return messages
}

func TestInitializeAndToolsListPackFiltered(t *testing.T) {
	tools, err := toolbox.Resolve([]string{"core"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(tools)
	var out bytes.Buffer
	server.In = strings.NewReader(
		rpcLine(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-06-18"}}) +
			rpcLine(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}) +
			rpcLine(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"}))
	server.Out = &out
	if err := server.Serve(context.Background()); err != nil {
		t.Fatal(err)
	}
	msgs := decodeLines(t, out.String())
	if len(msgs) != 2 {
		t.Fatalf("messages = %d (notification must not be answered): %s", len(msgs), out.String())
	}
	init := msgs[0]["result"].(map[string]any)
	if init["protocolVersion"] != "2025-06-18" {
		t.Fatalf("protocolVersion = %v", init["protocolVersion"])
	}
	info := init["serverInfo"].(map[string]any)
	if info["name"] != "vivat" {
		t.Fatalf("serverInfo = %v", info)
	}
	caps := init["capabilities"].(map[string]any)
	if _, ok := caps["tools"]; !ok {
		t.Fatalf("capabilities missing tools: %v", caps)
	}
	if _, ok := caps["resources"]; ok {
		t.Fatalf("capabilities must not advertise resources: %v", caps)
	}
	list := msgs[1]["result"].(map[string]any)["tools"].([]any)
	wantCore := 15 // generate, understand, ask, editing, recording, image, video, ocr, story, task, asset, models, voices, timeline, project
	if len(list) != wantCore {
		t.Fatalf("tools = %d, want %d (core pack)", len(list), wantCore)
	}
	seen := map[string]bool{}
	for _, item := range list {
		name := item.(map[string]any)["name"].(string)
		seen[name] = true
	}
	for _, want := range []string{"vivat_generate", "vivat_understand", "vivat_ask", "vivat_editing", "vivat_recording", "vivat_image", "vivat_video", "vivat_ocr", "vivat_task", "vivat_asset", "vivat_models", "vivat_voices", "vivat_timeline", "vivat_project"} {
		if !seen[want] {
			t.Fatalf("missing tool %q in %v", want, seen)
		}
	}
}

func TestToolCallNotAllowedByPack(t *testing.T) {
	tools, _ := toolbox.Resolve([]string{"core"}, nil)
	server := NewServer(tools)
	var out bytes.Buffer
	server.In = strings.NewReader(rpcLine(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "vivat_doctor", "arguments": map[string]any{}},
	}))
	server.Out = &out
	if err := server.Serve(context.Background()); err != nil {
		t.Fatal(err)
	}
	msgs := decodeLines(t, out.String())
	if len(msgs) != 1 || msgs[0]["error"] == nil {
		t.Fatalf("expected JSON-RPC error for tool outside the pack: %s", out.String())
	}
}

func callTool(t *testing.T, toolNames []string, name string, args map[string]any) (string, bool) {
	t.Helper()
	tools, err := toolbox.Resolve(toolNames, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(tools)
	var out bytes.Buffer
	server.In = strings.NewReader(rpcLine(map[string]any{
		"jsonrpc": "2.0", "id": 7, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	}))
	server.Out = &out
	if err := server.Serve(context.Background()); err != nil {
		t.Fatal(err)
	}
	msgs := decodeLines(t, out.String())
	if len(msgs) != 1 {
		t.Fatalf("responses = %d: %s", len(msgs), out.String())
	}
	if msgs[0]["error"] != nil {
		t.Fatalf("transport error: %v", msgs[0]["error"])
	}
	result := msgs[0]["result"].(map[string]any)
	content := result["content"].([]any)[0].(map[string]any)["text"].(string)
	isError, _ := result["isError"].(bool)
	return content, isError
}

func TestConfigToolGateAndProviderAdd(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("MCP_TEST_KEY", "secret-key-value")
	// writes disabled by default
	text, isErr := callTool(t, []string{"all"}, "vivat_config", map[string]any{
		"action": "provider_add", "id": "fake", "protocol": "openai-images", "key_env": "MCP_TEST_KEY", "models": []any{"gpt-image-1"},
	})
	if !isErr || !strings.Contains(text, "allowConfig") {
		t.Fatalf("expected allowConfig gate: %s", text)
	}
	// enable writes, then add through the tool
	cfg := &config.Config{Tools: config.ToolsConfig{AllowConfig: true}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	text, isErr = callTool(t, []string{"all"}, "vivat_config", map[string]any{
		"action": "provider_add", "id": "fake", "protocol": "openai-images", "key_env": "MCP_TEST_KEY", "models": []any{"gpt-image-1"},
	})
	if isErr {
		t.Fatalf("provider_add failed: %s", text)
	}
	if strings.Contains(text, "secret-key-value") {
		t.Fatalf("api key leaked: %s", text)
	}
	text, isErr = callTool(t, []string{"all"}, "vivat_config", map[string]any{"action": "provider_list"})
	if isErr || !strings.Contains(text, "fake") || strings.Contains(text, "secret-key-value") {
		t.Fatalf("provider_list = %s", text)
	}
	text, isErr = callTool(t, []string{"all"}, "vivat_config", map[string]any{"action": "provider_add", "id": "fake", "add_models": []any{"gpt-image-2"}})
	if isErr || !strings.Contains(text, "gpt-image-2") {
		t.Fatalf("add_models = %s", text)
	}
}

func TestGenerateToolEndToEnd(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	png := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}
	png = append(png, []byte("mcp-image")...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/generations":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"url":"http://` + r.Host + `/files/out.png"}]}`))
		case "/files/out.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"fake": {Protocol: "openai-images", APIKey: "k", BaseURL: srv.URL, Models: []string{"gpt-image-1"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	text, isErr := callTool(t, []string{"core"}, "vivat_generate", map[string]any{
		"capability": "image", "provider": "fake", "model": "gpt-image-1", "prompt": "a cat",
	})
	if isErr {
		t.Fatalf("generate failed: %s", text)
	}
	var payload struct {
		Format string `json:"format"`
		Status string `json:"status"`
		Assets []struct {
			ID        string `json:"id"`
			MediaType string `json:"mediaType"`
		} `json:"assets"`
	}
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatalf("bad payload: %v\n%s", err, text)
	}
	if payload.Format != "vivat.mcp-generate@1" || payload.Status != "succeeded" || len(payload.Assets) != 1 {
		t.Fatalf("payload = %+v", payload)
	}
	// dry-run through the tool does not hit the server
	text, isErr = callTool(t, []string{"core"}, "vivat_generate", map[string]any{
		"capability": "image", "provider": "fake", "model": "gpt-image-1", "prompt": "a cat", "dry_run": true,
	})
	if isErr || !strings.Contains(text, `"dryRun":true`) || !strings.Contains(text, "/v1/images/generations") {
		t.Fatalf("dry-run = %s", text)
	}
	// models + assets + tasks read back the same state
	text, isErr = callTool(t, []string{"core"}, "vivat_models", map[string]any{"capability": "image"})
	if isErr || !strings.Contains(text, "fake://gpt-image-1") {
		t.Fatalf("models = %s", text)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_asset", map[string]any{"action": "list"})
	if isErr || !strings.Contains(text, "asset_") {
		t.Fatalf("asset list = %s", text)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_task", map[string]any{"action": "list"})
	if isErr || !strings.Contains(text, "job_") {
		t.Fatalf("task list = %s", text)
	}
}

func TestGenerateToolImageParameters(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{Providers: map[string]config.Provider{
		"vapi-ark-image": {Protocol: "vivat-api-ark-image", APIKey: "k", BaseURL: "https://api.vivat-ai.com", Models: []string{"volcengine/doubao-seedream-5-5-261028"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	text, isErr := callTool(t, []string{"core"}, "vivat_generate", map[string]any{
		"capability": "image", "provider": "vapi-ark-image", "model": "volcengine/doubao-seedream-5-5-261028", "prompt": "poster",
		"dry_run": true,
		"image_parameters": map[string]any{
			"layerDecomposition": true,
			"maxImages":          3,
			"layerSize":          "2K",
			"background":         "transparent",
		},
	})
	if isErr {
		t.Fatalf("dry-run image_parameters failed: %s", text)
	}
	for _, want := range []string{`"layer_decomposition":true`, `"max_images":3`, `"size":"2K"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("dry-run missing %s: %s", want, text)
		}
	}
}

func TestDoctorTool(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	text, isErr := callTool(t, []string{"all"}, "vivat_doctor", map[string]any{})
	if isErr || !strings.Contains(text, `"ok":true`) {
		t.Fatalf("doctor = %s", text)
	}
}

func TestFilterContentBlocksDropsBinary(t *testing.T) {
	in := []map[string]any{
		{"type": "text", "text": "ok"},
		{"type": "image", "data": "aGVsbG8=", "mimeType": "image/jpeg"},
		{"type": "audio", "data": "aGVsbG8=", "mimeType": "audio/wav"},
		{"type": "resource_link", "uri": "file:///C:/x.mp4", "name": "x.mp4"},
	}
	out := filterContentBlocks(in)
	if len(out) != 2 || out[0]["type"] != "text" || out[1]["type"] != "resource_link" {
		t.Fatalf("filtered = %v", out)
	}
	if len(filterContentBlocks(nil)) != 0 {
		t.Fatal("nil input should yield an empty slice")
	}
}

func TestVoicesTool(t *testing.T) {
	text, isErr := callTool(t, []string{"core"}, "vivat_voices", map[string]any{"family": "tts-3.0", "search": "团子"})
	if isErr || !strings.Contains(text, `"vivat.mcp-voices@1"`) || !strings.Contains(text, "multi_female_tuanzi_v3_uranus_bigtts") {
		t.Fatalf("voices = %s", text)
	}
	if strings.Contains(text, "zh_female_vv_uranus_bigtts") {
		t.Fatalf("family filter leaked tts-2.0 voices: %s", text)
	}
	if text, isErr = callTool(t, []string{"core"}, "vivat_voices", map[string]any{"family": "nope"}); !isErr || !strings.Contains(text, "unknown voice family") {
		t.Fatalf("unknown family = %s (isErr=%v)", text, isErr)
	}
}
