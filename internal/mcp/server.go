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
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/toolbox"
	"github.com/vivat-ai/vivat/internal/version"
)

// AssetResourcePrefix is the URI prefix for asset metadata resources
// (vivat://assets/<id>); resources/read resolves it to metadata + the local
// blob path. File bytes are never shipped to an agent through MCP: an agent
// works with references (asset id or local path), so a read answer is JSON
// text, not a base64 blob.
const AssetResourcePrefix = "vivat://assets/"

// DefaultProtocolVersion is answered in initialize when the client names none.
const DefaultProtocolVersion = "2025-06-18"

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

// Server is a stdio MCP server exposing a fixed tool subset.
type Server struct {
	Name            string
	Version         string
	Tools           []toolbox.Tool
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
func (s *Server) Serve(ctx context.Context) error {
	scanner := bufio.NewScanner(s.In)
	scanner.Buffer(make([]byte, 0, 64*1024), 32*1024*1024)
	enc := json.NewEncoder(s.Out)
	enc.SetEscapeHTML(false)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		var msg rpcMessage
		if err := json.Unmarshal(line, &msg); err != nil {
			if werr := enc.Encode(map[string]any{"jsonrpc": "2.0", "id": nil, "error": rpcError{Code: -32700, Message: "parse error"}}); werr != nil {
				return werr
			}
			continue
		}
		resp := s.handle(ctx, &msg)
		if resp == nil {
			continue
		}
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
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
		versionAnswer := params.ProtocolVersion
		if versionAnswer == "" {
			versionAnswer = DefaultProtocolVersion
		}
		return respond(map[string]any{
			"protocolVersion": versionAnswer,
			"capabilities":    map[string]any{"tools": map[string]any{}, "resources": map[string]any{}},
			"serverInfo":      map[string]any{"name": s.Name, "version": s.Version},
		})
	case "ping":
		return respond(map[string]any{})
	case "resources/list":
		return respond(map[string]any{"resources": []map[string]any{}})
	case "resources/read":
		var params struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(msg.Params, &params); err != nil || strings.TrimSpace(params.URI) == "" {
			return fail(-32602, "invalid resources/read params")
		}
		uri := strings.TrimSpace(params.URI)
		if !strings.HasPrefix(uri, AssetResourcePrefix) {
			return fail(-32602, fmt.Sprintf("unknown resource %q (only %s<asset id>)", uri, AssetResourcePrefix))
		}
		id := strings.TrimPrefix(uri, AssetResourcePrefix)
		store := assets.NewStore(config.Home())
		asset, err := store.Get(id)
		if err != nil {
			return fail(-32602, fmt.Sprintf("asset %q not found", id))
		}
		local := ""
		if p, perr := store.BlobPath(id); perr == nil {
			if abs, aerr := filepath.Abs(p); aerr == nil {
				local = abs
			}
		}
		text := jsonPayload("vivat.mcp-asset-resource@1", map[string]any{
			"uri":   uri,
			"asset": asset,
			"path":  local,
			"usage": fmt.Sprintf("Reference this asset as asset:%s in vivat commands, or read the file at path (%d bytes, %s).", asset.ID, asset.Size, asset.Mime),
		})
		return respond(map[string]any{"contents": []map[string]any{{
			"uri":      uri,
			"mimeType": "application/json",
			"text":     text,
		}}})
	case "tools/list":
		tools := make([]map[string]any, 0, len(s.Tools))
		for _, t := range s.Tools {
			tools = append(tools, map[string]any{
				"name":        t.Name,
				"description": t.Description,
				"inputSchema": t.InputSchema,
			})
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
			return fail(-32602, fmt.Sprintf("tool %q is not enabled in this pack (see vivat tools ls)", params.Name))
		}
		if rich, ok := s.ContentHandlers[params.Name]; ok {
			blocks, isError := rich(ctx, params.Arguments)
			return respond(map[string]any{"content": filterContentBlocks(blocks), "isError": isError})
		}
		handler, ok := s.Handlers[params.Name]
		if !ok {
			return fail(-32602, fmt.Sprintf("tool %q has no handler", params.Name))
		}
		text, isError := handler(ctx, params.Arguments)
		return respond(map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}},
			"isError": isError,
		})
	default:
		return fail(-32601, fmt.Sprintf("method %q not found", msg.Method))
	}
}
