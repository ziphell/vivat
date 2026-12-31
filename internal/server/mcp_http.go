package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/mcp"
	"github.com/vivat-ai/vivat/internal/surface"
)

// Streamable HTTP MCP endpoint: POST /mcp carries JSON-RPC 2.0 messages
// (initialize, notifications/initialized, ping, tools/list, tools/call) and
// answers with JSON; a tools/call that asks for progress (params._meta.
// progressToken) and accepts text/event-stream gets an SSE stream on the same
// POST response (notifications/progress events, then the final response).
// The endpoint is stateless: no protocol sessions, no GET stream (GET answers
// 405 as the spec allows; 2026-07-28 removed both). Authentication is the
// daemon token/session (secure middleware), like /api/*.
//
// Tools stay JSON-only: a remote caller's local file path triggers
// upload_required with a one-time upload URL + curl hint (see uploads.go); the
// agent uploads the bytes itself over plain HTTP, then calls again with
// asset:<id>.
func (s *Server) handleMCPHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "streamable HTTP MCP here accepts POST JSON-RPC only (no server-sent event stream)")
		return
	case http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodPost:
	default:
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "POST JSON-RPC required")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "read body: "+err.Error())
		return
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		writeError(w, http.StatusBadRequest, "JSON-RPC body is required")
		return
	}
	if verr := validateMCPProtocolVersion(r, raw); verr != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"jsonrpc": "2.0", "id": nil,
			"error": map[string]any{"code": -32600, "message": verr.Error()},
		})
		return
	}
	cfg, cerr := config.Load()
	if cerr != nil {
		writeError(w, http.StatusInternalServerError, cerr.Error())
		return
	}
	tools, _, _, _, terr := s.resolveEnabledTools(cfg, "mcp")
	if terr != nil {
		writeError(w, http.StatusInternalServerError, terr.Error())
		return
	}
	base := requestBaseURL(r)
	srv := mcp.NewServer(tools)
	srv.Surface = s.surface
	srv.Instructions = remoteMCPInstructions(base, s.surface)

	// The bound surface rides the call context (like callTool): tools are
	// filtered above AND handlers resolve providers/models inside that surface.
	ctx := surface.WithContext(r.Context(), s.surface)
	ctx = mcp.WithRemote(ctx)
	ctx = mcp.WithBaseURL(ctx, base)
	ctx = mcp.WithUploadHint(ctx, func(_ context.Context, opts mcp.UploadHintOptions) (map[string]any, error) {
		return s.mintUploadHint(r, opts)
	})

	// Progress streaming: one tools/call that asked for progress and accepts
	// SSE gets notifications/progress + the final response on this response.
	if tok, ok := mcpProgressTokenForCall(raw); ok && acceptsSSE(r) {
		serveMCPSSE(w, ctx, srv, raw, tok)
		return
	}

	w.Header().Set("content-type", "application/json; charset=utf-8")
	if raw[0] == '[' {
		var batch []json.RawMessage
		if berr := json.Unmarshal(raw, &batch); berr != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON-RPC batch: "+berr.Error())
			return
		}
		responses := make([]json.RawMessage, 0, len(batch))
		for _, item := range batch {
			out, herr := srv.HandleJSON(ctx, item)
			if herr != nil {
				writeError(w, http.StatusInternalServerError, herr.Error())
				return
			}
			if len(out) > 0 {
				responses = append(responses, out)
			}
		}
		if len(responses) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		payload, _ := json.Marshal(responses)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
		return
	}
	out, herr := srv.HandleJSON(ctx, raw)
	if herr != nil {
		writeError(w, http.StatusInternalServerError, herr.Error())
		return
	}
	if len(out) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out)
}

// validateMCPProtocolVersion enforces the MCP-Protocol-Version request header:
// 2025-06-18+ clients send it and from 2026-07-28 it is mandatory and must
// match the protocolVersion declared in the request _meta. A missing header is
// accepted as a legacy (pre-2025-06-18) client; a present value must be one of
// mcp.SupportedProtocolVersions and agree with _meta when the body names one.
func validateMCPProtocolVersion(r *http.Request, raw []byte) error {
	hdr := strings.TrimSpace(r.Header.Get("MCP-Protocol-Version"))
	if hdr == "" {
		return nil
	}
	if !mcp.ProtocolVersionSupported(hdr) {
		return fmt.Errorf("unsupported MCP-Protocol-Version %q (supported: %s)", hdr, strings.Join(mcp.SupportedProtocolVersions, ", "))
	}
	for _, v := range requestProtocolVersions(raw) {
		if v != hdr {
			return fmt.Errorf("MCP-Protocol-Version header %q does not match the request's _meta protocolVersion %q", hdr, v)
		}
	}
	return nil
}

// requestProtocolVersions collects io.modelcontextprotocol/protocolVersion from
// each request's _meta (top-level or params._meta; batches per element).
func requestProtocolVersions(raw []byte) []string {
	items := [][]byte{raw}
	if len(raw) > 0 && raw[0] == '[' {
		var batch []json.RawMessage
		if json.Unmarshal(raw, &batch) == nil {
			items = items[:0]
			for _, it := range batch {
				items = append(items, it)
			}
		}
	}
	out := make([]string, 0, 1)
	for _, it := range items {
		var probe struct {
			Params struct {
				Meta map[string]any `json:"_meta"`
			} `json:"params"`
			Meta map[string]any `json:"_meta"`
		}
		if json.Unmarshal(it, &probe) != nil {
			continue
		}
		for _, m := range []map[string]any{probe.Params.Meta, probe.Meta} {
			if m == nil {
				continue
			}
			if v, ok := m["io.modelcontextprotocol/protocolVersion"].(string); ok && strings.TrimSpace(v) != "" {
				out = append(out, strings.TrimSpace(v))
				break
			}
		}
	}
	return out
}

// mcpProgressTokenForCall reports the progressToken of a single tools/call
// request (batches answer plain JSON; no progress stream).
func mcpProgressTokenForCall(raw []byte) (any, bool) {
	if len(raw) == 0 || raw[0] != '{' {
		return nil, false
	}
	var probe struct {
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
		ID     json.RawMessage `json:"id"`
	}
	if json.Unmarshal(raw, &probe) != nil || probe.Method != "tools/call" || len(probe.ID) == 0 || string(bytes.TrimSpace(probe.ID)) == "null" {
		return nil, false
	}
	return mcp.ProgressToken(probe.Params)
}

func acceptsSSE(r *http.Request) bool {
	return strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/event-stream")
}

// serveMCPSSE answers one tools/call as a Server-Sent Events stream on the POST
// response: notifications/progress events while the tool runs, then the final
// JSON-RPC response as the last event.
func serveMCPSSE(w http.ResponseWriter, ctx context.Context, srv *mcp.Server, raw []byte, tok any) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	var mu sync.Mutex
	send := func(v any) {
		data, err := json.Marshal(v)
		if err != nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		_, _ = w.Write([]byte("event: message\ndata: "))
		_, _ = w.Write(data)
		_, _ = w.Write([]byte("\n\n"))
		if flusher != nil {
			flusher.Flush()
		}
	}
	ctx = mcp.WithProgress(ctx, func(progress, total float64, message string) {
		params := map[string]any{"progressToken": tok, "progress": progress}
		if total > 0 {
			params["total"] = total
		}
		if message != "" {
			params["message"] = message
		}
		send(map[string]any{"jsonrpc": "2.0", "method": "notifications/progress", "params": params})
	})
	out, herr := srv.HandleJSON(ctx, raw)
	if herr != nil {
		send(map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": -32603, "message": herr.Error()}})
		return
	}
	if len(out) > 0 {
		send(json.RawMessage(out))
	}
}

// remoteMCPInstructions is the initialize `instructions` text for the remote
// Streamable HTTP endpoint: how a caller without this machine's filesystem
// closes the loop for files (upload in, download out) and long jobs.
func remoteMCPInstructions(base, surfaceName string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	var b strings.Builder
	b.WriteString("vivat remote MCP (Streamable HTTP). This server cannot read your local filesystem.\n")
	b.WriteString("- Inputs: when a file path you pass does not exist on the server, the tool answers error=upload_required with a one-time upload URL and a curl command; run it with your own file, then call tools with the returned asset:<id>. A project-scope upload is already imported as project media and a library-scope upload is already a library asset — use the returned asset:<id> directly.\n")
	b.WriteString(fmt.Sprintf("- Outputs: tools that produce files return asset ids. Download an asset's bytes with GET %s/api/assets/<asset_id>/blob and the same Authorization: Bearer <token> header this endpoint uses (HTTP Range supported). Tools whose output defaults to a scratch file on the server (save=false) — recording frames/sheet, vivat_video, vivat_image ops, vivat_ocr, timeline snapshot/storyboard — must be called with save=true to store an asset you can download.\n", base))
	b.WriteString("- Timeline preview links from vivat_timeline action=preview already point at this server and open without the bearer token.\n")
	b.WriteString("- Long jobs (video generation can take up to 30 minutes): pass background=true and poll with vivat_task action=wait / show so client request timeouts do not cut the wait short.\n")
	if strings.TrimSpace(surfaceName) != "" {
		b.WriteString(fmt.Sprintf("- This endpoint is bound to surface %q: only its tools and its provider/model allowlist apply.\n", surfaceName))
	}
	return b.String()
}
