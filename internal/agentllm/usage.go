package agentllm

import (
	"encoding/json"
	"strings"
)

// extractUsage pulls token usage from a non-streaming provider response body
// and normalizes it to a shape pricing.NormalizeUsage understands:
//
//	chat-completion: usage {prompt_tokens, completion_tokens, details…} as-is
//	claude-api:      usage {input_tokens, output_tokens, cache_*_input_tokens}
//	responses:       usage {input_tokens, output_tokens, *_details} → mapped to
//	                 prompt_tokens / completion_tokens + prompt_tokens_details
//	gemini:          usageMetadata {promptTokenCount, candidatesTokenCount,
//	                 thoughtsTokenCount, cachedContentTokenCount} → mapped
//
// Unknown wires return nil unless the body carries a plain usage object.
func extractUsage(wire string, body []byte) map[string]any {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil
	}
	switch strings.TrimSpace(wire) {
	case "claude-api":
		if raw, ok := payload["usage"].(map[string]any); ok && len(raw) > 0 {
			return raw
		}
		return nil
	case "responses":
		raw, ok := payload["usage"].(map[string]any)
		if !ok || len(raw) == 0 {
			return nil
		}
		out := map[string]any{}
		if v, ok := raw["input_tokens"]; ok {
			out["prompt_tokens"] = v
		}
		if v, ok := raw["output_tokens"]; ok {
			out["completion_tokens"] = v
		}
		if v, ok := raw["total_tokens"]; ok {
			out["total_tokens"] = v
		}
		if details, ok := raw["input_tokens_details"].(map[string]any); ok {
			copyDetails := map[string]any{}
			for k, v := range details {
				copyDetails[k] = v
			}
			out["prompt_tokens_details"] = copyDetails
		}
		if details, ok := raw["output_tokens_details"].(map[string]any); ok {
			copyDetails := map[string]any{}
			for k, v := range details {
				copyDetails[k] = v
			}
			out["completion_tokens_details"] = copyDetails
		}
		return out
	case "gemini":
		meta, ok := payload["usageMetadata"].(map[string]any)
		if !ok || len(meta) == 0 {
			return nil
		}
		out := map[string]any{}
		if v, ok := meta["promptTokenCount"]; ok {
			out["prompt_tokens"] = v
		}
		var outTokens float64
		if v, ok := meta["candidatesTokenCount"].(float64); ok {
			outTokens += v
		}
		if v, ok := meta["thoughtsTokenCount"].(float64); ok {
			outTokens += v // thinking tokens are billed as output
		}
		out["completion_tokens"] = outTokens
		if v, ok := meta["totalTokenCount"]; ok {
			out["total_tokens"] = v
		}
		if v, ok := meta["cachedContentTokenCount"]; ok {
			out["prompt_tokens_details"] = map[string]any{"cached_tokens": v}
		}
		return out
	default: // chat-completion and unknown wires
		if raw, ok := payload["usage"].(map[string]any); ok && len(raw) > 0 {
			return raw
		}
		if meta, ok := payload["usageMetadata"].(map[string]any); ok && len(meta) > 0 {
			// A custom-wire Gemini-shaped response.
			return extractUsage("gemini", body)
		}
		return nil
	}
}
