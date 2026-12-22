package agentllm

import (
	"encoding/json"
	"strings"
)

// Message is the canonical (OpenAI-style) chat message the agent loop keeps.
type Message struct {
	Role       string     `json:"role"` // system | user | assistant | tool
	Content    string     `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"toolCalls,omitempty"`
	ToolCallID string     `json:"toolCallId,omitempty"` // role=tool: id of the call answered
	Name       string     `json:"name,omitempty"`
}

// ToolCall is one tool invocation requested by the model.
type ToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"` // JSON text
}

// Tool is one tool definition offered to the model.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

// agentPayloads builds the protocol-neutral agent payloads a manifest plugin's
// `agent` operation reads from `request.extra.agent.*`:
//
//	chatCompletion -> OpenAI Chat Completions tools request
//	claude         -> Anthropic Messages tools request
//	responses      -> OpenAI Responses tools request
//	gemini         -> Google generateContent tools request
//
// Manifests pick the key their body references; plugins whose agent path is
// not a known wire still read whichever key their body declares.
func agentPayloads(messages []Message, tools []Tool, toolChoice string, maxTokens int) map[string]any {
	return map[string]any{
		"chatCompletion": chatCompletionPayload(messages, tools, toolChoice, maxTokens),
		"claude":         claudePayload(messages, tools, toolChoice, maxTokens),
		"responses":      responsesPayload(messages, tools, toolChoice, maxTokens),
		"gemini":         geminiPayload(messages, tools, toolChoice),
	}
}

func openAITools(tools []Tool) []any {
	out := make([]any, 0, len(tools))
	for _, t := range tools {
		params := t.Parameters
		if params == nil {
			params = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		fn := map[string]any{"name": t.Name, "parameters": params}
		if t.Description != "" {
			fn["description"] = t.Description
		}
		out = append(out, map[string]any{"type": "function", "function": fn})
	}
	return out
}

func chatCompletionPayload(messages []Message, tools []Tool, toolChoice string, maxTokens int) map[string]any {
	msgs := make([]any, 0, len(messages))
	for _, m := range messages {
		item := map[string]any{"role": m.Role}
		if m.Role == "assistant" {
			if m.Content != "" || len(m.ToolCalls) == 0 {
				item["content"] = m.Content
			} else {
				item["content"] = nil
			}
			if len(m.ToolCalls) > 0 {
				calls := make([]any, 0, len(m.ToolCalls))
				for _, c := range m.ToolCalls {
					args := c.Arguments
					if strings.TrimSpace(args) == "" {
						args = "{}"
					}
					calls = append(calls, map[string]any{
						"id": c.ID, "type": "function",
						"function": map[string]any{"name": c.Name, "arguments": args},
					})
				}
				item["tool_calls"] = calls
			}
		} else if m.Role == "tool" {
			item["tool_call_id"] = m.ToolCallID
			item["content"] = m.Content
		} else {
			item["content"] = m.Content
		}
		msgs = append(msgs, item)
	}
	body := map[string]any{"messages": msgs}
	if len(tools) > 0 {
		body["tools"] = openAITools(tools)
		if toolChoice != "" {
			body["tool_choice"] = toolChoice
		}
	}
	if maxTokens > 0 {
		body["max_tokens"] = maxTokens
	}
	return body
}

func claudeToolChoice(choice string) any {
	switch choice {
	case "", "auto":
		return map[string]any{"type": "auto"}
	case "required":
		return map[string]any{"type": "any"}
	case "none":
		return map[string]any{"type": "none"}
	}
	if strings.HasPrefix(choice, "tool:") {
		return map[string]any{"type": "tool", "name": strings.TrimPrefix(choice, "tool:")}
	}
	return map[string]any{"type": "auto"}
}

func claudePayload(messages []Message, tools []Tool, toolChoice string, maxTokens int) map[string]any {
	var systemParts []string
	type claudeMsg struct {
		role    string
		content []any
	}
	var out []claudeMsg
	// appendBlocks merges consecutive messages of the same role (Anthropic
	// requires alternating user/assistant turns; parallel tool results arrive
	// as consecutive tool messages).
	appendBlocks := func(role string, blocks ...any) {
		if n := len(out); n > 0 && out[n-1].role == role {
			out[n-1].content = append(out[n-1].content, blocks...)
			return
		}
		out = append(out, claudeMsg{role: role, content: blocks})
	}

	for _, m := range messages {
		switch m.Role {
		case "system":
			if strings.TrimSpace(m.Content) != "" {
				systemParts = append(systemParts, m.Content)
			}
		case "tool":
			res := map[string]any{"type": "tool_result", "tool_use_id": m.ToolCallID, "content": m.Content}
			appendBlocks("user", res)
		case "assistant":
			if len(m.ToolCalls) > 0 {
				if strings.TrimSpace(m.Content) != "" {
					appendBlocks("assistant", map[string]any{"type": "text", "text": m.Content})
				}
				for _, c := range m.ToolCalls {
					appendBlocks("assistant", map[string]any{
						"type": "tool_use", "id": c.ID, "name": c.Name, "input": parseArgsObject(c.Arguments),
					})
				}
			} else {
				appendBlocks("assistant", map[string]any{"type": "text", "text": m.Content})
			}
		default: // user
			appendBlocks("user", map[string]any{"type": "text", "text": m.Content})
		}
	}

	claudeMessages := make([]any, 0, len(out))
	for _, m := range out {
		var content any = m.content
		if len(m.content) == 1 {
			if b, ok := m.content[0].(map[string]any); ok && b["type"] == "text" {
				content = b["text"]
			}
		}
		claudeMessages = append(claudeMessages, map[string]any{"role": m.role, "content": content})
	}
	limit := maxTokens
	if limit <= 0 {
		limit = 4096
	}
	body := map[string]any{"messages": claudeMessages, "max_tokens": limit}
	if len(systemParts) > 0 {
		body["system"] = strings.Join(systemParts, "\n\n")
	}
	if len(tools) > 0 {
		claudeTools := make([]any, 0, len(tools))
		for _, t := range tools {
			params := t.Parameters
			if params == nil {
				params = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			item := map[string]any{"name": t.Name, "input_schema": params}
			if t.Description != "" {
				item["description"] = t.Description
			}
			claudeTools = append(claudeTools, item)
		}
		body["tools"] = claudeTools
		if toolChoice != "" {
			body["tool_choice"] = claudeToolChoice(toolChoice)
		}
	}
	return body
}

func responsesPayload(messages []Message, tools []Tool, toolChoice string, maxTokens int) map[string]any {
	input := make([]any, 0, len(messages))
	for _, m := range messages {
		switch m.Role {
		case "tool":
			input = append(input, map[string]any{"type": "function_call_output", "call_id": m.ToolCallID, "output": m.Content})
		case "assistant":
			if strings.TrimSpace(m.Content) != "" || len(m.ToolCalls) == 0 {
				input = append(input, map[string]any{"role": "assistant", "content": m.Content})
			}
			for _, c := range m.ToolCalls {
				args := c.Arguments
				if strings.TrimSpace(args) == "" {
					args = "{}"
				}
				input = append(input, map[string]any{"type": "function_call", "call_id": c.ID, "name": c.Name, "arguments": args})
			}
		default:
			input = append(input, map[string]any{"role": m.Role, "content": m.Content})
		}
	}
	body := map[string]any{"input": input}
	if len(tools) > 0 {
		respTools := make([]any, 0, len(tools))
		for _, t := range tools {
			params := t.Parameters
			if params == nil {
				params = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			item := map[string]any{"type": "function", "name": t.Name, "parameters": params}
			if t.Description != "" {
				item["description"] = t.Description
			}
			respTools = append(respTools, item)
		}
		body["tools"] = respTools
		if toolChoice != "" {
			body["tool_choice"] = toolChoice
		}
	}
	if maxTokens > 0 {
		body["max_output_tokens"] = maxTokens
	}
	return body
}

func geminiPayload(messages []Message, tools []Tool, toolChoice string) map[string]any {
	contents := make([]any, 0, len(messages))
	var systemParts []string
	callNames := map[string]string{}

	type gemContent struct {
		role  string
		parts []any
	}
	var out []gemContent
	appendParts := func(role string, parts ...any) {
		if n := len(out); n > 0 && out[n-1].role == role {
			out[n-1].parts = append(out[n-1].parts, parts...)
			return
		}
		out = append(out, gemContent{role: role, parts: parts})
	}

	for _, m := range messages {
		switch m.Role {
		case "system":
			if strings.TrimSpace(m.Content) != "" {
				systemParts = append(systemParts, m.Content)
			}
		case "tool":
			name := callNames[m.ToolCallID]
			if name == "" {
				name = "tool_result"
			}
			appendParts("user", map[string]any{
				"functionResponse": map[string]any{
					"id": m.ToolCallID, "name": name,
					"response": map[string]any{"result": parseJSONValue(m.Content)},
				},
			})
		case "assistant":
			if strings.TrimSpace(m.Content) != "" || len(m.ToolCalls) == 0 {
				appendParts("model", map[string]any{"text": m.Content})
			}
			for _, c := range m.ToolCalls {
				callNames[c.ID] = c.Name
				fc := map[string]any{"name": c.Name, "args": parseArgsObject(c.Arguments)}
				if c.ID != "" {
					fc["id"] = c.ID
				}
				appendParts("model", map[string]any{"functionCall": fc})
			}
		default:
			appendParts("user", map[string]any{"text": m.Content})
		}
	}
	for _, c := range out {
		contents = append(contents, map[string]any{"role": c.role, "parts": c.parts})
	}
	body := map[string]any{"contents": contents}
	if len(systemParts) > 0 {
		body["systemInstruction"] = map[string]any{"parts": []any{map[string]any{"text": strings.Join(systemParts, "\n\n")}}}
	}
	if len(tools) > 0 {
		decls := make([]any, 0, len(tools))
		for _, t := range tools {
			params := t.Parameters
			if params == nil {
				params = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			item := map[string]any{"name": t.Name, "parameters": params}
			if t.Description != "" {
				item["description"] = t.Description
			}
			decls = append(decls, item)
		}
		mode := "AUTO"
		cfg := map[string]any{"mode": mode}
		switch {
		case toolChoice == "required":
			cfg["mode"] = "ANY"
		case toolChoice == "none":
			cfg["mode"] = "NONE"
		case strings.HasPrefix(toolChoice, "tool:"):
			cfg["mode"] = "ANY"
			cfg["allowedFunctionNames"] = []any{strings.TrimPrefix(toolChoice, "tool:")}
		}
		body["tools"] = []any{map[string]any{"functionDeclarations": decls}}
		body["toolConfig"] = map[string]any{"functionCallingConfig": cfg}
	}
	return body
}

func parseArgsObject(raw string) map[string]any {
	if strings.TrimSpace(raw) == "" {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err == nil && out != nil {
		return out
	}
	return map[string]any{}
}

func parseJSONValue(raw string) any {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var out any
	if err := json.Unmarshal([]byte(trimmed), &out); err == nil {
		return out
	}
	return raw
}
