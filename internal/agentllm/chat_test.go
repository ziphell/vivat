package agentllm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
)

func testConfig(protocolID, baseURL string) *config.Config {
	return &config.Config{
		Providers: map[string]config.Provider{
			"p": {
				Protocol: protocolID,
				APIKey:   "test-key",
				BaseURL:  baseURL,
				Models:   []string{"m1"},
			},
		},
	}
}

func sampleRequest() Request {
	return Request{
		ProviderID: "p",
		Model:      "m1",
		Messages: []Message{
			{Role: "system", Content: "be brief"},
			{Role: "user", Content: "list models"},
		},
		Tools: []Tool{{
			Name:        "vivat_models",
			Description: "List models",
			Parameters:  map[string]any{"type": "object", "properties": map[string]any{"capability": map[string]any{"type": "string"}}},
		}},
		ToolChoice: "auto",
		Timeout:    10 * time.Second,
	}
}

func TestChatOpenAIChatWire(t *testing.T) {
	var got map[string]any
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		auth = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"","tool_calls":[{"id":"call_1","function":{"name":"vivat_models","arguments":"{\"capability\":\"video\"}"}}]}}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`))
	}))
	defer srv.Close()

	res, err := Chat(context.Background(), testConfig("deepseek-chat", srv.URL), sampleRequest())
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if auth != "Bearer test-key" {
		t.Fatalf("auth = %q", auth)
	}
	if got["model"] != "m1" {
		t.Fatalf("model = %v", got["model"])
	}
	msgs, _ := got["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages = %#v", got["messages"])
	}
	tools, _ := got["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools = %#v", got["tools"])
	}
	if got["tool_choice"] != "auto" {
		t.Fatalf("tool_choice = %v", got["tool_choice"])
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].Name != "vivat_models" || !strings.Contains(res.ToolCalls[0].Arguments, "video") {
		t.Fatalf("tool calls = %#v", res.ToolCalls)
	}
	if res.Provider != "p" || res.Model != "m1" || res.Protocol != "deepseek-chat" {
		t.Fatalf("result meta = %#v", res)
	}
	if res.Usage == nil || res.Usage["prompt_tokens"] != float64(10) || res.Usage["completion_tokens"] != float64(5) {
		t.Fatalf("usage = %#v", res.Usage)
	}
}

func TestChatAnthropicWire(t *testing.T) {
	var got map[string]any
	var headerKey, headerVersion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			t.Errorf("path = %s", r.URL.Path)
		}
		headerKey = r.Header.Get("x-api-key")
		headerVersion = r.Header.Get("anthropic-version")
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"thinking"},{"type":"tool_use","id":"toolu_1","name":"vivat_models","input":{"capability":"video"}}],"usage":{"input_tokens":12,"output_tokens":3,"cache_read_input_tokens":2}}`))
	}))
	defer srv.Close()

	res, err := Chat(context.Background(), testConfig("anthropic-messages", srv.URL), sampleRequest())
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if headerKey != "test-key" || headerVersion == "" {
		t.Fatalf("headers: key=%q version=%q", headerKey, headerVersion)
	}
	if got["system"] != "be brief" {
		t.Fatalf("system = %#v", got["system"])
	}
	if got["max_tokens"] == nil {
		t.Fatalf("max_tokens missing: %#v", got)
	}
	tools, _ := got["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools = %#v", got["tools"])
	}
	tool0, _ := tools[0].(map[string]any)
	if tool0["name"] != "vivat_models" || tool0["input_schema"] == nil {
		t.Fatalf("claude tool = %#v", tool0)
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].ID != "toolu_1" || !strings.Contains(res.ToolCalls[0].Arguments, "video") {
		t.Fatalf("tool calls = %#v", res.ToolCalls)
	}
	if !strings.Contains(res.Text, "thinking") {
		t.Fatalf("text = %q", res.Text)
	}
	if res.Usage == nil || res.Usage["input_tokens"] != float64(12) || res.Usage["cache_read_input_tokens"] != float64(2) {
		t.Fatalf("claude usage = %#v", res.Usage)
	}
}

func TestChatResponsesWire(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Errorf("path = %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"output_text":"done","output":[{"type":"function_call","call_id":"call_r1","name":"vivat_models","arguments":"{\"capability\":\"video\"}"}],"usage":{"input_tokens":8,"output_tokens":4,"total_tokens":12,"input_tokens_details":{"cached_tokens":2}}}`))
	}))
	defer srv.Close()

	res, err := Chat(context.Background(), testConfig("openai-responses", srv.URL), sampleRequest())
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	inputs, _ := got["input"].([]any)
	if len(inputs) != 2 {
		t.Fatalf("input = %#v", got["input"])
	}
	tools, _ := got["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools = %#v", got["tools"])
	}
	tool0, _ := tools[0].(map[string]any)
	if tool0["type"] != "function" || tool0["name"] != "vivat_models" {
		t.Fatalf("responses tool = %#v", tool0)
	}
	if res.Text != "done" {
		t.Fatalf("text = %q", res.Text)
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].ID != "call_r1" {
		t.Fatalf("tool calls = %#v", res.ToolCalls)
	}
	if res.Usage == nil || res.Usage["prompt_tokens"] != float64(8) || res.Usage["completion_tokens"] != float64(4) {
		t.Fatalf("responses usage = %#v", res.Usage)
	}
	if d, ok := res.Usage["prompt_tokens_details"].(map[string]any); !ok || d["cached_tokens"] != float64(2) {
		t.Fatalf("responses cached details = %#v", res.Usage)
	}
}

func TestChatGeminiWire(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/v1beta/models/m1:generateContent") {
			t.Errorf("path = %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"functionCall":{"id":"fc1","name":"vivat_models","args":{"capability":"video"}}}]}}],"usageMetadata":{"promptTokenCount":9,"candidatesTokenCount":2,"thoughtsTokenCount":3,"totalTokenCount":14,"cachedContentTokenCount":1}}`))
	}))
	defer srv.Close()

	res, err := Chat(context.Background(), testConfig("google-gemini-generate-content", srv.URL), sampleRequest())
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if got["systemInstruction"] == nil {
		t.Fatalf("systemInstruction missing: %#v", got)
	}
	tools, _ := got["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools = %#v", got["tools"])
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].Name != "vivat_models" || !strings.Contains(res.ToolCalls[0].Arguments, "video") {
		t.Fatalf("tool calls = %#v", res.ToolCalls)
	}
	if res.Usage == nil || res.Usage["prompt_tokens"] != float64(9) || res.Usage["completion_tokens"] != float64(5) {
		t.Fatalf("gemini usage = %#v", res.Usage)
	}
	if d, ok := res.Usage["prompt_tokens_details"].(map[string]any); !ok || d["cached_tokens"] != float64(1) {
		t.Fatalf("gemini cached details = %#v", res.Usage)
	}
}

func TestChatToolResultRoundtripWire(t *testing.T) {
	// Second step: assistant tool call + tool result in history must be
	// encoded on every wire without error.
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"final answer"}}]}`))
	}))
	defer srv.Close()
	req := Request{
		ProviderID: "p", Model: "m1",
		Messages: []Message{
			{Role: "system", Content: "sys"},
			{Role: "user", Content: "go"},
			{Role: "assistant", ToolCalls: []ToolCall{{ID: "call_1", Name: "vivat_models", Arguments: `{"capability":"video"}`}}},
			{Role: "tool", ToolCallID: "call_1", Content: `{"count":1}`},
		},
		Tools: []Tool{{Name: "vivat_models", Parameters: map[string]any{"type": "object"}}},
	}
	res, err := Chat(context.Background(), testConfig("deepseek-chat", srv.URL), req)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if res.Text != "final answer" {
		t.Fatalf("text = %q", res.Text)
	}
	msgs, _ := got["messages"].([]any)
	if len(msgs) != 4 {
		t.Fatalf("messages = %#v", got["messages"])
	}
	// tool message carries tool_call_id
	last, _ := msgs[3].(map[string]any)
	if last["role"] != "tool" || last["tool_call_id"] != "call_1" {
		t.Fatalf("tool message = %#v", last)
	}
}

func TestWireBuilders(t *testing.T) {
	messages := []Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "hi"},
		{Role: "assistant", ToolCalls: []ToolCall{{ID: "c1", Name: "t", Arguments: `{"a":1}`}}},
		{Role: "tool", ToolCallID: "c1", Content: `{"ok":true}`},
	}
	tools := []Tool{{Name: "t", Description: "d", Parameters: map[string]any{"type": "object"}}}
	payloads := agentPayloads(messages, tools, "auto", 0)

	claude := payloads["claude"].(map[string]any)
	cm, _ := claude["messages"].([]any)
	// tool_use lives in an assistant message and tool_result in a user message
	if len(cm) != 3 {
		t.Fatalf("claude messages = %#v", cm)
	}
	assistant, _ := cm[1].(map[string]any)
	blocks, _ := assistant["content"].([]any)
	if len(blocks) != 1 {
		t.Fatalf("claude assistant blocks = %#v", blocks)
	}
	if b0, _ := blocks[0].(map[string]any); b0["type"] != "tool_use" || b0["name"] != "t" {
		t.Fatalf("claude tool_use = %#v", blocks[0])
	}

	gem := payloads["gemini"].(map[string]any)
	contents, _ := gem["contents"].([]any)
	if len(contents) != 3 {
		t.Fatalf("gemini contents = %#v", contents)
	}
	// consecutive model functionCall and user functionResponse are separate turns here
	modelTurn, _ := contents[1].(map[string]any)
	if modelTurn["role"] != "model" {
		t.Fatalf("gemini model turn = %#v", modelTurn)
	}
}

func TestWireToolResultRoundtrip(t *testing.T) {
	messages := []Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "go"},
		{Role: "assistant", ToolCalls: []ToolCall{{ID: "c1", Name: "vivat_models", Arguments: `{"capability":"video"}`}}},
		{Role: "tool", ToolCallID: "c1", Content: `{"count":1}`},
	}
	tools := []Tool{{Name: "vivat_models", Parameters: map[string]any{"type": "object"}}}
	payloads := agentPayloads(messages, tools, "auto", 0)

	// Claude: assistant tool_use block followed by a user tool_result block.
	claude := payloads["claude"].(map[string]any)
	cm, _ := claude["messages"].([]any)
	if len(cm) != 3 {
		t.Fatalf("claude messages = %#v", cm)
	}
	assistant, _ := cm[1].(map[string]any)
	ablocks, _ := assistant["content"].([]any)
	if len(ablocks) != 1 {
		t.Fatalf("claude assistant blocks = %#v", ablocks)
	}
	use, _ := ablocks[0].(map[string]any)
	if use["type"] != "tool_use" || use["id"] != "c1" || use["name"] != "vivat_models" {
		t.Fatalf("claude tool_use = %#v", use)
	}
	user2, _ := cm[2].(map[string]any)
	ublocks, _ := user2["content"].([]any)
	if len(ublocks) != 1 {
		t.Fatalf("claude tool_result blocks = %#v", ublocks)
	}
	res, _ := ublocks[0].(map[string]any)
	if res["type"] != "tool_result" || res["tool_use_id"] != "c1" || res["content"] != `{"count":1}` {
		t.Fatalf("claude tool_result = %#v", res)
	}

	// Responses: function_call item followed by function_call_output.
	responses := payloads["responses"].(map[string]any)
	input, _ := responses["input"].([]any)
	sawCall, sawOutput := false, false
	for _, raw := range input {
		item, _ := raw.(map[string]any)
		if item["type"] == "function_call" && item["call_id"] == "c1" && item["name"] == "vivat_models" {
			sawCall = true
		}
		if item["type"] == "function_call_output" && item["call_id"] == "c1" && item["output"] == `{"count":1}` {
			sawOutput = true
		}
	}
	if !sawCall || !sawOutput {
		t.Fatalf("responses input missing call/output: %#v", input)
	}

	// Gemini: model functionCall part then user functionResponse part named after the call.
	gemini := payloads["gemini"].(map[string]any)
	contents, _ := gemini["contents"].([]any)
	var sawModelCall, sawFnResp bool
	for _, raw := range contents {
		item, _ := raw.(map[string]any)
		parts, _ := item["parts"].([]any)
		for _, pr := range parts {
			part, _ := pr.(map[string]any)
			if fc, ok := part["functionCall"].(map[string]any); ok && fc["name"] == "vivat_models" {
				sawModelCall = item["role"] == "model"
			}
			if fr, ok := part["functionResponse"].(map[string]any); ok && fr["name"] == "vivat_models" && fr["id"] == "c1" {
				sawFnResp = item["role"] == "user"
			}
		}
	}
	if !sawModelCall || !sawFnResp {
		t.Fatalf("gemini contents missing call/response: %#v", contents)
	}
}
