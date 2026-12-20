package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/exportjob"
)

func TestTimelineExportJobsMCP(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	if err := os.MkdirAll(exportjob.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "cut")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// completed job
	done := map[string]any{
		"id": "exp-mcp-done", "status": "completed", "preset": "vertical", "container": "mp4",
		"out": "film.mp4", "createdAt": "2026-12-20T10:00:00Z",
		"result": map[string]any{"assetId": "asset_999", "bytes": 1234},
	}
	if err := exportjob.Save(filepath.Join(exportjob.Dir(), "exp-mcp-done.json"), done); err != nil {
		t.Fatal(err)
	}
	// orphaned running job
	orphan := map[string]any{"id": "exp-mcp-orphan", "status": "running", "preset": "project", "pid": 999999, "createdAt": "2026-12-20T09:00:00Z"}
	if err := exportjob.Save(filepath.Join(exportjob.Dir(), "exp-mcp-orphan.json"), orphan); err != nil {
		t.Fatal(err)
	}

	call := func(args map[string]any) (string, bool) {
		t.Helper()
		args["action"] = "export"
		args["path"] = dir
		blocks, isErr := handleTimeline(context.Background(), args)
		if len(blocks) == 0 {
			t.Fatalf("%v: no blocks", args)
		}
		text, _ := blocks[0]["text"].(string)
		return text, isErr
	}

	text, isErr := call(map[string]any{"status": "all"})
	if isErr {
		t.Fatalf("status all error: %s", text)
	}
	var list struct {
		OK    bool             `json:"ok"`
		Count int              `json:"count"`
		Jobs  []map[string]any `json:"jobs"`
	}
	if err := json.Unmarshal([]byte(text), &list); err != nil || !list.OK || list.Count != 2 || list.Jobs[0]["id"] != "exp-mcp-done" || list.Jobs[1]["status"] != "failed" {
		t.Fatalf("status all = %s (%v)", text, err)
	}
	if text, isErr := call(map[string]any{"status": "exp-mcp-done"}); isErr || !strings.Contains(text, `"assetId":"asset_999"`) {
		t.Fatalf("status one = %s", text)
	}
	if text, isErr := call(map[string]any{"status": "missing"}); !isErr || !strings.Contains(text, "no export job") {
		t.Fatalf("status missing = %s", text)
	}
	if text, isErr := call(map[string]any{"cancel": "exp-mcp-done"}); isErr || !strings.Contains(text, `"status":"completed"`) {
		t.Fatalf("cancel completed = %s", text)
	}
	if text, isErr := call(map[string]any{"cancel": "nope"}); !isErr || !strings.Contains(text, "no export job") {
		t.Fatalf("cancel missing = %s", text)
	}
	if text, isErr := call(map[string]any{"background": true, "preset": "bogus"}); !isErr || !strings.Contains(text, "unknown preset") {
		t.Fatalf("background bad preset = %s", text)
	}
	if text, isErr := call(map[string]any{"background": true, "preset": "vertical,square"}); !isErr || !strings.Contains(text, "one preset") {
		t.Fatalf("background multi preset = %s", text)
	}
	if text, isErr := call(map[string]any{"background": true, "container": "avi"}); !isErr || !strings.Contains(text, "container must be") {
		t.Fatalf("background bad container = %s", text)
	}
}
