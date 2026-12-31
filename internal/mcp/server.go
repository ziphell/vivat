// Package mcp implements vivat's stdio MCP server: JSON-RPC 2.0 over
// newline-delimited JSON on stdin/stdout.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/vivat-ai/vivat/internal/toolbox"
	"github.com/vivat-ai/vivat/internal/version"
)

// SupportedProtocolVersions lists the MCP protocol revisions this server
// answers, newest first. 2026-07-28 is the stateless revision (no protocol
// sessions, no GET stream; each request declares its version in _meta and,
// over HTTP, the MCP-Protocol-Version header). The older revisions use the
// initialize handshake. The tool surface here is the same subset in all of
// them (JSON-RPC tools/list + tools/call).
var SupportedProtocolVersions = []string{"2026-07-28", "2025-11-25", "2025-06-18", "2025-03-26"}

// DefaultProtocolVersion is answered in initialize when the client names none
// or names a revision this server does not implement.
const DefaultProtocolVersion = "2026-07-28"

// ProtocolVersionSupported reports whether v is one of SupportedProtocolVersions.
func ProtocolVersionSupported(v string) bool {
	v = strings.TrimSpace(v)
	for _, s := range SupportedProtocolVersions {
		if s == v {
			return true
		}
	}
	return false
}

// NegotiateProtocolVersion returns requested when this server implements it and
// the newest supported revision otherwise (the initialize handshake rule: a
// server that does not support the requested version answers with one it does).
func NegotiateProtocolVersion(requested string) string {
	requested = strings.TrimSpace(requested)
	if ProtocolVersionSupported(requested) {
		return requested
	}
	return DefaultProtocolVersion
}

// ProgressFunc reports progress for one in-flight request (notifications/progress).
type ProgressFunc func(progress float64, total float64, message string)

type progressCtxKey struct{}

// WithProgress binds a progress reporter to ctx (the transport decides how the
// notification travels: stdio writes it to stdout, HTTP streams it as an SSE
// event on the same POST response).
func WithProgress(ctx context.Context, fn ProgressFunc) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, progressCtxKey{}, fn)
}

// ReportProgress emits notifications/progress when the client asked for one
// (progressToken in the request _meta) and the transport can carry it; a
// no-op otherwise.
func ReportProgress(ctx context.Context, progress, total float64, message string) {
	fn, _ := ctx.Value(progressCtxKey{}).(ProgressFunc)
	if fn == nil {
		return
	}
	if total > 0 && progress > total {
		progress = total
	}
	fn(progress, total, message)
}

// ProgressToken returns params._meta.progressToken of a JSON-RPC request, if
// the client asked for progress notifications.
func ProgressToken(params json.RawMessage) (any, bool) {
	if len(bytes.TrimSpace(params)) == 0 {
		return nil, false
	}
	var probe struct {
		Meta map[string]any `json:"_meta"`
	}
	if json.Unmarshal(params, &probe) != nil || probe.Meta == nil {
		return nil, false
	}
	tok, ok := probe.Meta["progressToken"]
	if !ok || tok == nil {
		return nil, false
	}
	switch tok.(type) {
	case string, float64, int, json.Number:
		return tok, true
	}
	return nil, false
}

// Handler executes one tool call. It returns the text content and whether the
// result is an error (reported via isError, never as a transport failure).
type Handler func(ctx context.Context, args map[string]any) (text string, isError bool)

// ContentHandler executes a tool call that may return several MCP content
// blocks (text and image), e.g. vivat_timeline snapshot.
type ContentHandler func(ctx context.Context, args map[string]any) (blocks []map[string]any, isError bool)

// filterContentBlocks is the single choke point for what a tool result may
// carry: text and resource_link (references) only. Binary content blocks
// (image / audio / resource with a base64 blob) are dropped — vivat never
// hands an agent raw bytes; it hands paths and asset ids.
func filterContentBlocks(blocks []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(blocks))
	for _, b := range blocks {
		t, _ := b["type"].(string)
		switch t {
		case "text", "resource_link":
			out = append(out, b)
		}
	}
	return out
}

// structuredFromBlocks returns the parsed JSON object of the first text block
// (vivat tools always answer a JSON object payload), for structuredContent.
func structuredFromBlocks(blocks []map[string]any) map[string]any {
	for _, b := range blocks {
		t, _ := b["type"].(string)
		if t != "text" {
			continue
		}
		text, _ := b["text"].(string)
		text = strings.TrimSpace(text)
		if !strings.HasPrefix(text, "{") {
			return nil
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(text), &out); err != nil {
			return nil
		}
		return out
	}
	return nil
}

// Server is a stdio MCP server exposing a fixed tool subset.
type Server struct {
	Name    string
	Version string
	Tools   []toolbox.Tool
	// Surface is the surface bound to this server ("" = none); it only changes
	// the refusal message for tools outside the exposed set.
	Surface string
	// Instructions is returned in the initialize result (MCP `instructions`):
	// transport-specific guidance, e.g. how the remote HTTP endpoint hands
	// files in (upload_required) and out (asset download URL).
	Instructions    string
	Handlers        map[string]Handler
	ContentHandlers map[string]ContentHandler
	In              io.Reader
	Out             io.Writer
}

// NewServer returns a server that advertises tools and dispatches them to the
// built-in handlers. Tools whose runtime capability is missing (timeline
// without a Chromium) are dropped here, so they are neither advertised nor
// callable.
func NewServer(tools []toolbox.Tool) *Server {
	return &Server{
		Name:            "vivat",
		Version:         version.Version,
		Tools:           toolbox.Gate(tools, toolbox.DetectCapabilities()),
		Handlers:        BuildHandlers(),
		ContentHandlers: BuildContentHandlers(),
		In:              os.Stdin,
		Out:             os.Stdout,
	}
}

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve reads JSON-RPC messages from In until EOF or ctx cancellation.
//
// tools/call requests run on their own goroutine so a long call (generation,
// render) does not block the read loop: pings, tools/list, other tool calls
// and notifications/cancelled keep being served meanwhile. Responses are
// matched by JSON-RPC id (order is not significant) and stdout writes are
// serialized. A request cancelled through notifications/cancelled gets its
// context cancelled and no response is sent (the spec says the receiver
// SHOULD NOT answer a cancelled request). On EOF all in-flight calls are
// cancelled and waited for before returning.
func (s *Server) Serve(ctx context.Context) error {
	scanner := bufio.NewScanner(s.In)
	scanner.Buffer(make([]byte, 0, 64*1024), 32*1024*1024)
	enc := json.NewEncoder(s.Out)
	enc.SetEscapeHTML(false)

	var (
		writeMu  sync.Mutex
		writeErr error
	)
	write := func(v any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		if writeErr != nil {
			return writeErr
		}
		if err := enc.Encode(v); err != nil {
			writeErr = err
			return err
		}
		return nil
	}

	baseCtx, cancelAll := context.WithCancel(ctx)
	defer cancelAll()

	type callState struct {
		cancel   context.CancelFunc
		canceled bool
	}
	var (
		mu      sync.Mutex
		pending = map[string]*callState{}
		wg      sync.WaitGroup
	)

readLoop:
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		select {
		case <-baseCtx.Done():
			break readLoop
		default:
		}
		var msg rpcMessage
		if err := json.Unmarshal(line, &msg); err != nil {
			if werr := write(map[string]any{"jsonrpc": "2.0", "id": nil, "error": rpcError{Code: -32700, Message: "parse error"}}); werr != nil {
				break readLoop
			}
			continue
		}
		if msg.Method == "notifications/cancelled" {
			var p struct {
				RequestID json.RawMessage `json:"requestId"`
			}
			if json.Unmarshal(msg.Params, &p) == nil && len(p.RequestID) > 0 {
				mu.Lock()
				if st := pending[string(bytes.TrimSpace(p.RequestID))]; st != nil {
					st.canceled = true
					st.cancel()
				}
				mu.Unlock()
			}
			continue
		}
		if msg.Method == "tools/call" && len(msg.ID) > 0 && string(bytes.TrimSpace(msg.ID)) != "null" {
			key := string(bytes.TrimSpace(msg.ID))
			callCtx, cancel := context.WithCancel(baseCtx)
			if tok, ok := ProgressToken(msg.Params); ok {
				callCtx = WithProgress(callCtx, func(progress, total float64, message string) {
					params := map[string]any{"progressToken": tok, "progress": progress}
					if total > 0 {
						params["total"] = total
					}
					if message != "" {
						params["message"] = message
					}
					_ = write(map[string]any{"jsonrpc": "2.0", "method": "notifications/progress", "params": params})
				})
			}
			st := &callState{cancel: cancel}
			mu.Lock()
			pending[key] = st
			mu.Unlock()
			wg.Add(1)
			go func(m rpcMessage, key string, st *callState, callCtx context.Context) {
				defer wg.Done()
				defer cancel()
				resp := s.handle(callCtx, &m)
				mu.Lock()
				if pending[key] == st {
					delete(pending, key)
				}
				canceled := st.canceled
				mu.Unlock()
				if resp == nil || canceled {
					return
				}
				_ = write(resp)
			}(msg, key, st, callCtx)
			continue
		}
		resp := s.handle(baseCtx, &msg)
		if resp == nil {
			continue
		}
		if err := write(resp); err != nil {
			break readLoop
		}
	}

	// On a clean EOF (client finished sending and closed stdin) in-flight
	// calls are allowed to finish and write their responses before Serve
	// returns. When the write side is broken or the caller cancelled ctx there
	// is nobody to answer: cancel the calls and wait for them to unwind.
	writeMu.Lock()
	broken := writeErr != nil
	writeMu.Unlock()
	if broken || ctx.Err() != nil {
		cancelAll()
	}
	wg.Wait()
	if err := scanner.Err(); err != nil {
		return err
	}
	writeMu.Lock()
	defer writeMu.Unlock()
	return writeErr
}

func (s *Server) handle(ctx context.Context, msg *rpcMessage) map[string]any {
	// Responses from the client (to server-initiated requests) are ignored.
	if msg.Method == "" {
		return nil
	}
	isNotification := len(msg.ID) == 0 || string(msg.ID) == "null"
	respond := func(result any) map[string]any {
		if isNotification {
			return nil
		}
		return map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": result}
	}
	fail := func(code int, message string) map[string]any {
		if isNotification {
			return nil
		}
		return map[string]any{"jsonrpc": "2.0", "id": msg.ID, "error": rpcError{Code: code, Message: message}}
	}
	switch msg.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(msg.Params, &params)
		versionAnswer := NegotiateProtocolVersion(params.ProtocolVersion)
		result := map[string]any{
			"protocolVersion": versionAnswer,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": s.Name, "version": s.Version},
		}
		if strings.TrimSpace(s.Instructions) != "" {
			result["instructions"] = s.Instructions
		}
		return respond(result)
	case "ping":
		return respond(map[string]any{})
	case "tools/list":
		tools := make([]map[string]any, 0, len(s.Tools))
		for _, t := range s.Tools {
			entry := map[string]any{
				"name":        t.Name,
				"description": t.Description,
				"inputSchema": t.InputSchema,
				// Every built-in tool answers a JSON object payload (format +
				// fields) mirrored in structuredContent; the schema stays the
				// permissive object envelope because each tool has its own
				// format tag.
				"outputSchema": map[string]any{"type": "object"},
			}
			if len(t.Annotations) > 0 {
				entry["annotations"] = t.Annotations
			}
			tools = append(tools, entry)
		}
		return respond(map[string]any{"tools": tools})
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(msg.Params, &params); err != nil || params.Name == "" {
			return fail(-32602, "invalid tools/call params")
		}
		if params.Arguments == nil {
			params.Arguments = map[string]any{}
		}
		allowed := false
		for _, t := range s.Tools {
			if t.Name == params.Name {
				allowed = true
				break
			}
		}
		if !allowed {
			if s.Surface != "" {
				return fail(-32602, fmt.Sprintf("tool %q is not exposed by surface %q (run `vivat surface show %s`)", params.Name, s.Surface, s.Surface))
			}
			return fail(-32602, fmt.Sprintf("tool %q is not enabled in this pack (see vivat tools ls)", params.Name))
		}
		toolResult := func(blocks []map[string]any, isError bool) map[string]any {
			blocks = filterContentBlocks(blocks)
			res := map[string]any{"content": blocks, "isError": isError}
			if sc := structuredFromBlocks(blocks); sc != nil {
				res["structuredContent"] = sc
			}
			return res
		}
		if rich, ok := s.ContentHandlers[params.Name]; ok {
			blocks, isError := rich(ctx, params.Arguments)
			return respond(toolResult(blocks, isError))
		}
		handler, ok := s.Handlers[params.Name]
		if !ok {
			return fail(-32602, fmt.Sprintf("tool %q has no handler", params.Name))
		}
		text, isError := handler(ctx, params.Arguments)
		return respond(toolResult([]map[string]any{{"type": "text", "text": text}}, isError))
	default:
		return fail(-32601, fmt.Sprintf("method %q not found", msg.Method))
	}
}

// HandleJSON handles one JSON-RPC message body for the HTTP transport. It
// returns the JSON response bytes, or nil for notifications.
func (s *Server) HandleJSON(ctx context.Context, raw []byte) ([]byte, error) {
	var msg rpcMessage
	if err := json.Unmarshal(raw, &msg); err != nil {
		return json.Marshal(map[string]any{"jsonrpc": "2.0", "id": nil, "error": rpcError{Code: -32700, Message: "parse error"}})
	}
	resp := s.handle(ctx, &msg)
	if resp == nil {
		return nil, nil
	}
	return json.Marshal(resp)
}
