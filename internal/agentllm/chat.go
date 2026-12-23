// Package agentllm performs tool-capable text calls through vivat's protocol
// engine: a protocol plugin's `agent` operation (protocol.AgentAdapter) carries
// canonical OpenAI-style messages + tool definitions to the provider and maps
// its response (text + tool calls) back.
package agentllm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/host"
	"github.com/vivat-ai/vivat/internal/manifests"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/surface"
)

// Request is one tool-capable text model step.
type Request struct {
	ProviderID string
	Model      string
	Messages   []Message
	Tools      []Tool
	ToolChoice string // "" | auto | required | none
	MaxTokens  int
	Timeout    time.Duration
}

// Result is the model answer to one step.
type Result struct {
	Text      string
	Reasoning string
	ToolCalls []ToolCall
	// Usage is the token usage reported by the provider (normalized to the
	// pricing.NormalizeUsage shape), or nil when the response carries none.
	Usage    map[string]any
	Provider string
	Model    string
	Protocol string
	Wire     string
}

// Chat runs one tool-capable text call: resolve the text model (under the
// bound surface), expand the canonical messages/tools to the protocol's agent
// wire, send it through the outbound host and parse the response.
func Chat(ctx context.Context, cfg *config.Config, req Request) (*Result, error) {
	if cfg == nil {
		cfg = &config.Config{}
	}
	if len(req.Messages) == 0 {
		return nil, errors.New("messages are required")
	}
	providerID, modelID, err := surface.ResolveTarget(cfg, protocol.CapabilityText, req.ProviderID, req.Model)
	if err != nil {
		return nil, err
	}
	return ChatTarget(ctx, cfg, providerID, modelID, req)
}

// ChatTarget runs one tool-capable text call against an already-resolved
// provider/model target. It never consults the process-global surface binding
// (the caller passes the narrowed config view), so per-run surfaces compose
// without global state.
func ChatTarget(ctx context.Context, cfg *config.Config, providerID, modelID string, req Request) (*Result, error) {
	if cfg == nil {
		cfg = &config.Config{}
	}
	if len(req.Messages) == 0 {
		return nil, errors.New("messages are required")
	}
	providerID = strings.TrimSpace(providerID)
	modelID = strings.TrimSpace(modelID)
	if providerID == "" || modelID == "" {
		return nil, errors.New("provider and model are required")
	}
	p, ok := cfg.Providers[providerID]
	if !ok {
		return nil, fmt.Errorf("provider %q is not configured", providerID)
	}
	if len(p.Models) > 0 {
		allowed := false
		for _, m := range p.Models {
			if m == modelID {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, fmt.Errorf("model %q is not in provider %q's model list (%s)", modelID, providerID, strings.Join(p.Models, ", "))
		}
	}
	protocolID := strings.TrimSpace(p.Protocol)
	if protocolID == "" {
		protocolID = providerID
	}
	adapter, err := gen.LoadAdapter(protocolID, protocol.CapabilityText)
	if err != nil {
		return nil, err
	}
	if capCheck, ok := adapter.(protocol.AgentCapability); ok && !capCheck.AgentAvailable() {
		return nil, fmt.Errorf("protocol %q does not declare a tool-calling (agent) operation; pick a text model whose protocol supports tool calls", protocolID)
	}
	agentAdapter, ok := adapter.(protocol.AgentAdapter)
	if !ok {
		return nil, fmt.Errorf("protocol %q has no tool-calling support", protocolID)
	}
	baseURL := strings.TrimSpace(p.BaseURL)
	if baseURL == "" {
		baseURL = manifests.DefaultBaseURL(adapter.Metadata().ID)
	}
	if baseURL == "" {
		return nil, fmt.Errorf("provider %q has no base URL (set baseUrl on the provider)", providerID)
	}
	payloads := agentPayloads(req.Messages, req.Tools, req.ToolChoice, req.MaxTokens)
	spec, err := agentAdapter.BuildAgent(ctx, protocol.AgentRequestContext{BaseURL: baseURL, Model: modelID, Request: payloads})
	if err != nil {
		return nil, err
	}
	hostProvider := host.Provider{
		ID: providerID, ProtocolID: adapter.Metadata().ID, BaseURL: baseURL,
		APIKey: p.APIKey, SecretKey: p.SecretKey, Headers: p.Headers,
	}
	callCtx := ctx
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		callCtx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}
	data, err := host.New().DoSpec(callCtx, hostProvider, spec)
	if err != nil {
		return nil, err
	}
	parsed, err := agentAdapter.ParseAgent(callCtx, data)
	if err != nil {
		return nil, err
	}
	wire := adapter.Metadata().AgentWire
	out := &Result{
		Text:      parsed.Text,
		Reasoning: parsed.Reasoning,
		Usage:     extractUsage(wire, data),
		Provider:  providerID,
		Model:     modelID,
		Protocol:  adapter.Metadata().ID,
		Wire:      wire,
	}
	for i, c := range parsed.ToolCalls {
		id := strings.TrimSpace(c.ID)
		if id == "" {
			id = fmt.Sprintf("call_%d", i+1)
		}
		args := strings.TrimSpace(c.Arguments)
		if args == "" {
			args = "{}"
		}
		out.ToolCalls = append(out.ToolCalls, ToolCall{ID: id, Name: c.Name, Arguments: args})
	}
	return out, nil
}
