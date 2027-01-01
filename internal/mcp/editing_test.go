package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/project"
)

func TestEditingToolMCP(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	replies := []string{
		`{"tool":"timeline_apply","args":{"expected_revision":1,"ops":[{"op":"rename","name":"MCP Cut"}]}}`,
		`{"tool":"timeline_check","args":{}}`,
		`{"final":{"summary":"Renamed."}}`,
		`{"tool":"timeline_state","args":{}}`,
		`{"final":{"summary":"Checked."}}`,
	}
	idx := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply := replies[idx]
		if idx < len(replies)-1 {
			idx++
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]any{"content": reply}}}})
	}))
	defer srv.Close()
	cfg := &config.Config{
		Models: config.Models{Defaults: map[string]string{"text": "ds/deepseek-chat"}},
		Providers: map[string]config.Provider{
			"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	p, err := project.CreateNamed("MCPEdit", project.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := p.Timeline(p.DefaultTimelineID())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	text, isErr := handleEditing(ctx, map[string]any{"prompt": "rename it", "path": ref.SourcePath})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"summary":"Renamed."`) || !strings.Contains(text, `"thread":"edt-`) {
		t.Fatalf("editing = %s", text)
	}
	var first struct {
		Thread string `json:"thread"`
	}
	if err := json.Unmarshal([]byte(text), &first); err != nil || first.Thread == "" {
		t.Fatalf("editing json: %v", err)
	}
	text, isErr = handleEditing(ctx, map[string]any{"prompt": "check it", "thread": first.Thread})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"parentThread":"`+first.Thread+`"`) || !strings.Contains(text, `"summary":"Checked."`) {
		t.Fatalf("editing follow-up = %s", text)
	}
	if _, isErr := handleEditing(ctx, map[string]any{}); !isErr {
		t.Fatal("missing prompt should error")
	}
}
