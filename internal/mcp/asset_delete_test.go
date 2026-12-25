package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssetDeleteAction(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	file := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(file, []byte("hello mcp asset"), 0o644); err != nil {
		t.Fatal(err)
	}
	text, isErr := callTool(t, []string{"core"}, "vivat_asset", map[string]any{"action": "add", "path": file})
	if isErr {
		t.Fatalf("asset add: %s", text)
	}
	// extract id from response
	i := strings.Index(text, `"id":"`)
	if i < 0 {
		t.Fatalf("no asset id in add response: %s", text)
	}
	rest := text[i+len(`"id":"`):]
	j := strings.Index(rest, `"`)
	id := rest[:j]
	text, isErr = callTool(t, []string{"core"}, "vivat_asset", map[string]any{"action": "delete", "id": id})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"removed":"`+id+`"`) {
		t.Fatalf("asset delete: isErr=%v text=%s", isErr, text)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_asset", map[string]any{"action": "show", "id": id})
	if !isErr {
		t.Fatalf("asset should be gone after delete: %s", text)
	}
}
