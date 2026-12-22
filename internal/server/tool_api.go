package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/mcp"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

// toolSurfaceMu serializes tool dispatches that temporarily bind a surface in
// this process. `vivat serve` already binds the surface at startup; this shim
// covers embedders and tests that construct a Server with Options.Surface
// without binding the process-global surface.
var toolSurfaceMu sync.Mutex

// resolveEnabledTools resolves the tool set this daemon exposes: the bound
// surface's resolved tools, or a platform's packs (minus disabled tools) gated
// by runtime capabilities. It returns the enabled tools, the pack list used,
// and (for a bound surface) its schema byte usage and budget.
func (s *Server) resolveEnabledTools(cfg *config.Config, platform string) (tools []toolbox.Tool, packs []string, enabledBytes, maxSchemaBytes int, err error) {
	packs = WebuiPacks(cfg, platform)
	if s.surface != "" {
		res, rerr := surface.Resolve(cfg, s.surface, toolbox.DetectCapabilities())
		if rerr != nil {
			return nil, nil, 0, 0, rerr
		}
		if def, ok := cfg.Surfaces[s.surface]; ok && len(def.Tools.Packs) > 0 {
			packs = def.Tools.Packs
		}
		return res.Tools, packs, res.Bytes, res.MaxSchemaBytes, nil
	}
	enabled, rerr := toolbox.ResolveAvailable(packs, cfg.Tools.Disabled)
	if rerr != nil {
		return nil, nil, 0, 0, rerr
	}
	return enabled, packs, 0, 0, nil
}

// decodeToolArgs reads a tool call body: {"args": {...}} (preferred) or a bare
// JSON object treated as the args; an empty body means no arguments.
func decodeToolArgs(r *http.Request) (map[string]any, error) {
	args := map[string]any{}
	if r.Body == nil {
		return args, nil
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return args, nil
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("invalid JSON body: %w", err)
	}
	if raw == nil {
		return args, nil
	}
	if inner, ok := raw["args"]; ok {
		m, ok := inner.(map[string]any)
		if !ok {
			return nil, errors.New(`"args" must be a JSON object`)
		}
		return m, nil
	}
	return raw, nil
}

// handleToolCall is POST /api/tool/<name>: the WebUI's one generic door onto
// the MCP tool handlers (same enabled-set rules, same refusal wording, same
// surface/config-write gating). Body: {"args": {...}}; response:
//
//	{"ok": bool, "isError": bool, "text": "<tool text>", "data": <parsed JSON text>,
//	 "blocks": [...] (content tools only)}
func (s *Server) handleToolCall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	name := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/tool/"), "/")
	if name == "" {
		writeError(w, http.StatusBadRequest, `tool name is required: POST /api/tool/<name> with {"args": {...}}`)
		return
	}
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	enabled, _, _, _, err := s.resolveEnabledTools(cfg, "webui")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	allowed := false
	for _, t := range enabled {
		if t.Name == name {
			allowed = true
			break
		}
	}
	if !allowed {
		if s.surface != "" {
			writeError(w, http.StatusForbidden, fmt.Sprintf("tool %q is not exposed by surface %q (run `vivat surface show %s`)", name, s.surface, s.surface))
		} else {
			writeError(w, http.StatusForbidden, fmt.Sprintf("tool %q is not enabled in this pack (see vivat tools ls)", name))
		}
		return
	}
	args, derr := decodeToolArgs(r)
	if derr != nil {
		writeError(w, http.StatusBadRequest, derr.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.callTool(r.Context(), name, args))
}

// callTool runs one MCP tool handler in-process and wraps its result as JSON.
// It does not check the enabled set (dedicated REST routes call it for the
// same operations the CLI exposes); /api/tool/<name> checks it before calling.
func (s *Server) callTool(ctx context.Context, name string, args map[string]any) map[string]any {
	run := func() map[string]any {
		if args == nil {
			args = map[string]any{}
		}
		if rich, ok := mcp.BuildContentHandlers()[name]; ok {
			blocks, isError := rich(ctx, args)
			text := joinTextBlocks(blocks)
			payload := map[string]any{"ok": !isError, "isError": isError, "text": text, "blocks": blocks}
			if data := parseJSONText(text); data != nil {
				payload["data"] = data
			}
			return payload
		}
		handler, ok := mcp.BuildHandlers()[name]
		if !ok {
			return map[string]any{"ok": false, "isError": true, "text": "", "error": fmt.Sprintf("tool %q has no handler", name)}
		}
		text, isError := handler(ctx, args)
		payload := map[string]any{"ok": !isError, "isError": isError, "text": text}
		if data := parseJSONText(text); data != nil {
			payload["data"] = data
		}
		return payload
	}
	if s.surface == "" || surface.Active() == s.surface {
		return run()
	}
	toolSurfaceMu.Lock()
	defer toolSurfaceMu.Unlock()
	prev := surface.Active()
	if err := surface.Bind(s.surface); err != nil {
		return map[string]any{"ok": false, "isError": true, "text": "", "error": err.Error()}
	}
	defer func() {
		if prev != "" {
			_ = surface.Bind(prev)
		} else {
			surface.Reset()
		}
	}()
	return run()
}

// toolError extracts a human message from a callTool payload.
func toolError(payload map[string]any) string {
	if payload == nil {
		return "tool call failed"
	}
	if msg, ok := payload["error"].(string); ok && msg != "" {
		return msg
	}
	if data, ok := payload["data"].(map[string]any); ok {
		if msg, ok := data["error"].(string); ok && msg != "" {
			return msg
		}
	}
	if text, ok := payload["text"].(string); ok && text != "" {
		return text
	}
	return "tool call failed"
}

func toolSucceeded(payload map[string]any) bool {
	if payload == nil {
		return false
	}
	if isError, ok := payload["isError"].(bool); ok && isError {
		return false
	}
	ok, _ := payload["ok"].(bool)
	return ok
}

func joinTextBlocks(blocks []map[string]any) string {
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if t, _ := b["type"].(string); t != "text" {
			continue
		}
		if text, ok := b["text"].(string); ok && text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n")
}

func parseJSONText(text string) any {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil
	}
	if trimmed[0] != '{' && trimmed[0] != '[' {
		return nil
	}
	var out any
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		return nil
	}
	return out
}
