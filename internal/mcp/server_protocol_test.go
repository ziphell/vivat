package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/toolbox"
)

// lineWriter delivers each written JSON line on a channel; Serve's encoder
// writes one JSON value per Encode call.
type lineWriter struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	line chan string
}

func newLineWriter() *lineWriter { return &lineWriter{line: make(chan string, 16)} }

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	for {
		b := w.buf.Bytes()
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			break
		}
		line := string(append([]byte(nil), b[:i]...))
		w.buf.Next(i + 1)
		w.line <- line
	}
	return len(p), nil
}

func (w *lineWriter) next(t *testing.T) map[string]any {
	t.Helper()
	select {
	case l := <-w.line:
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("decode %q: %v", l, err)
		}
		return m
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for a response line")
		return nil
	}
}

func rpcRequest(id any, method string, params any) string {
	m := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		m["params"] = params
	}
	b, _ := json.Marshal(m)
	return string(b) + "\n"
}

func rpcNotification(method string, params any) string {
	m := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		m["params"] = params
	}
	b, _ := json.Marshal(m)
	return string(b) + "\n"
}

func testServer(handlers map[string]Handler) *Server {
	return &Server{
		Name:    "test",
		Version: "test",
		Tools: []toolbox.Tool{
			{Name: "slow", Description: "slow", InputSchema: map[string]any{"type": "object"}},
			{Name: "echo", Description: "echo", InputSchema: map[string]any{"type": "object"}, Annotations: map[string]any{"readOnlyHint": true}},
		},
		Handlers: handlers,
	}
}

// A long tools/call must not block the read loop: ping and other requests are
// answered while it runs, and responses are matched by id (out of order).
func TestServeRunsToolCallsConcurrently(t *testing.T) {
	release := make(chan struct{})
	var slowDone sync.WaitGroup
	slowDone.Add(1)
	srv := testServer(map[string]Handler{
		"slow": func(ctx context.Context, args map[string]any) (string, bool) {
			defer slowDone.Done()
			<-release
			return `{"format":"t","ok":true,"slow":true}`, false
		},
		"echo": func(ctx context.Context, args map[string]any) (string, bool) {
			return `{"format":"t","ok":true,"echo":true}`, false
		},
	})
	input := rpcRequest(1, "tools/call", map[string]any{"name": "slow", "arguments": map[string]any{}}) +
		rpcRequest(2, "tools/call", map[string]any{"name": "echo", "arguments": map[string]any{}}) +
		rpcRequest(3, "ping", nil)
	w := newLineWriter()
	srv.In = strings.NewReader(input)
	srv.Out = w
	done := make(chan error, 1)
	go func() { done <- srv.Serve(context.Background()) }()

	// echo (2) and ping (3) answer while slow (1) is still blocked.
	seen := map[string]map[string]any{}
	for len(seen) < 2 {
		m := w.next(t)
		id := jsonID(m["id"])
		seen[id] = m
		if id == "1" {
			t.Fatalf("slow response arrived before it was released: %v", m)
		}
	}
	if seen["2"]["result"] == nil || seen["3"]["result"] == nil {
		t.Fatalf("expected echo(2) and ping(3) responses, got %v", seen)
	}
	if _, ok := seen["2"]["result"].(map[string]any)["structuredContent"]; !ok {
		t.Fatalf("echo result missing structuredContent: %v", seen["2"])
	}

	// Release slow: its response arrives last, with structuredContent.
	close(release)
	m := w.next(t)
	if jsonID(m["id"]) != "1" {
		t.Fatalf("expected slow(1) response, got %v", m)
	}
	sc, _ := m["result"].(map[string]any)["structuredContent"].(map[string]any)
	if sc == nil || sc["slow"] != true {
		t.Fatalf("slow result = %v", m)
	}
	if err := <-done; err != nil {
		t.Fatalf("Serve: %v", err)
	}
}

func jsonID(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// notifications/cancelled cancels the matching in-flight call's context and
// suppresses its response (the spec says a cancelled request is not answered).
func TestServeCancelledNotification(t *testing.T) {
	started := make(chan struct{})
	canceled := make(chan struct{})
	srv := testServer(map[string]Handler{
		"slow": func(ctx context.Context, args map[string]any) (string, bool) {
			close(started)
			<-ctx.Done()
			close(canceled)
			return `{"ok":false,"error":"cancelled"}`, true
		},
		"echo": func(ctx context.Context, args map[string]any) (string, bool) {
			return `{"format":"t","ok":true}`, false
		},
	})
	var out bytes.Buffer
	inR, inW := io.Pipe()
	srv.In = inR
	srv.Out = &out
	done := make(chan error, 1)
	go func() { done <- srv.Serve(context.Background()) }()

	_, _ = io.WriteString(inW, rpcRequest(7, "tools/call", map[string]any{"name": "slow", "arguments": map[string]any{}}))
	<-started
	_, _ = io.WriteString(inW, rpcNotification("notifications/cancelled", map[string]any{"requestId": 7, "reason": "client timeout"}))
	<-canceled
	// The loop is still alive after the cancel: another call is answered.
	_, _ = io.WriteString(inW, rpcRequest(8, "tools/call", map[string]any{"name": "echo", "arguments": map[string]any{}}))
	_ = inW.Close()
	if err := <-done; err != nil {
		t.Fatalf("Serve: %v", err)
	}
	text := out.String()
	if strings.Contains(text, `"id":7`) {
		t.Fatalf("cancelled request should not get a response: %s", text)
	}
	if !strings.Contains(text, `"id":8`) {
		t.Fatalf("loop should keep serving after a cancel: %s", text)
	}
}

func TestInitializeNegotiatesProtocolVersion(t *testing.T) {
	srv := testServer(map[string]Handler{})
	cases := []struct {
		asked string
		want  string
	}{
		{"2025-06-18", "2025-06-18"},
		{"2025-11-25", "2025-11-25"},
		{"2026-07-28", "2026-07-28"},
		{"2025-03-26", "2025-03-26"},
		{"2099-01-01", DefaultProtocolVersion},
		{"", DefaultProtocolVersion},
	}
	for _, tc := range cases {
		w := newLineWriter()
		srv.In = strings.NewReader(rpcRequest(1, "initialize", map[string]any{"protocolVersion": tc.asked}))
		srv.Out = w
		if err := srv.Serve(context.Background()); err != nil {
			t.Fatalf("Serve: %v", err)
		}
		m := w.next(t)
		res, _ := m["result"].(map[string]any)
		if got, _ := res["protocolVersion"].(string); got != tc.want {
			t.Fatalf("initialize(%q) protocolVersion = %q, want %q", tc.asked, got, tc.want)
		}
	}
}

func TestToolsListMetadata(t *testing.T) {
	tools, err := toolbox.Resolve([]string{"core"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(tools)
	w := newLineWriter()
	srv.In = strings.NewReader(rpcRequest(1, "tools/list", nil))
	srv.Out = w
	if err := srv.Serve(context.Background()); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	res, _ := w.next(t)["result"].(map[string]any)
	list, _ := res["tools"].([]any)
	if len(list) == 0 {
		t.Fatalf("tools/list empty: %v", res)
	}
	byName := map[string]map[string]any{}
	for _, raw := range list {
		tm, _ := raw.(map[string]any)
		byName[tm["name"].(string)] = tm
	}
	for name, tm := range byName {
		if _, ok := tm["outputSchema"].(map[string]any); !ok {
			t.Fatalf("%s missing outputSchema: %v", name, tm)
		}
		ann, ok := tm["annotations"].(map[string]any)
		if !ok {
			t.Fatalf("%s missing annotations: %v", name, tm)
		}
		for _, k := range []string{"readOnlyHint", "destructiveHint", "idempotentHint", "openWorldHint"} {
			if _, ok := ann[k].(bool); !ok {
				t.Fatalf("%s annotations.%s missing: %v", name, k, ann)
			}
		}
	}
	if asset, ok := byName["vivat_asset"]; ok {
		if ann, _ := asset["annotations"].(map[string]any); ann["destructiveHint"] != true {
			t.Fatalf("vivat_asset destructiveHint = %v", ann)
		}
	}
	if voices, ok := byName["vivat_voices"]; ok {
		if ann, _ := voices["annotations"].(map[string]any); ann["readOnlyHint"] != true {
			t.Fatalf("vivat_voices readOnlyHint = %v", ann)
		}
	}
}

func TestServeProgressNotifications(t *testing.T) {
	srv := testServer(map[string]Handler{
		"slow": func(ctx context.Context, args map[string]any) (string, bool) {
			for i := 1; i <= 3; i++ {
				ReportProgress(ctx, float64(i), 3, "step")
				time.Sleep(5 * time.Millisecond)
			}
			return `{"format":"t","ok":true}`, false
		},
	})
	w := newLineWriter()
	srv.In = strings.NewReader(rpcRequest(5, "tools/call", map[string]any{
		"name": "slow", "arguments": map[string]any{},
		"_meta": map[string]any{"progressToken": "prog-1"},
	}))
	srv.Out = w
	if err := srv.Serve(context.Background()); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	var progress []float64
	var final map[string]any
	for {
		select {
		case l := <-w.line:
			var m map[string]any
			_ = json.Unmarshal([]byte(l), &m)
			if m["method"] == "notifications/progress" {
				p, _ := m["params"].(map[string]any)
				if p["progressToken"] != "prog-1" {
					t.Fatalf("progress token = %v", p)
				}
				n, _ := p["progress"].(float64)
				progress = append(progress, n)
				continue
			}
			final = m
		default:
			if final == nil && len(progress) == 0 {
				time.Sleep(10 * time.Millisecond)
				continue
			}
		}
		if final != nil {
			break
		}
		if len(progress) == 3 {
			final = w.next(t)
			break
		}
	}
	if len(progress) != 3 || progress[0] != 1 || progress[2] != 3 {
		t.Fatalf("progress = %v", progress)
	}
	if jsonID(final["id"]) != "5" {
		t.Fatalf("final = %v", final)
	}
	// Sanity: reader helper works on the same channel-based writer.
	_ = bufio.NewReader(strings.NewReader(""))
}
