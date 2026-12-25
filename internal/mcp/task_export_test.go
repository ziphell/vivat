package mcp

import (
	"context"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/exportjob"
)

func TestTaskToolSupportsExportJobs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	path, err := exportjob.Path("exp-test1")
	if err != nil {
		t.Fatal(err)
	}
	if err := exportjob.Save(path, map[string]any{
		"id": "exp-test1", "status": "completed", "preset": "project", "out": "C:/out/film.mp4",
		"createdAt": "2026-12-25T00:00:00Z", "updatedAt": "2026-12-25T00:00:05Z",
		"result": map[string]any{"out": "C:/out/film.mp4"},
	}); err != nil {
		t.Fatal(err)
	}

	// list kind=export returns export tasks.
	text, isErr := callTool(t, []string{"core"}, "vivat_task", map[string]any{"action": "list", "kind": "export"})
	if isErr || !strings.Contains(text, "exp-test1") || !strings.Contains(text, `"kind":"export"`) {
		t.Fatalf("task list kind=export = %s", text)
	}
	// list kind=generate must not include export tasks.
	text, isErr = callTool(t, []string{"core"}, "vivat_task", map[string]any{"action": "list", "kind": "generate"})
	if isErr || strings.Contains(text, "exp-test1") {
		t.Fatalf("task list kind=generate leaked export task: %s", text)
	}
	// show finds the export record.
	text, isErr = callTool(t, []string{"core"}, "vivat_task", map[string]any{"action": "show", "id": "exp-test1"})
	if isErr || !strings.Contains(text, "exp-test1") || !strings.Contains(text, "project") {
		t.Fatalf("task show export = %s", text)
	}
	// resume on an export task explains it is not resumable.
	text, isErr = callTool(t, []string{"core"}, "vivat_task", map[string]any{"action": "resume", "id": "exp-test1"})
	if !isErr || !strings.Contains(text, "cannot be resumed") {
		t.Fatalf("task resume export: isErr=%v text=%s", isErr, text)
	}
	// wait on a finished export task returns immediately.
	text, isErr = handleTask(context.Background(), map[string]any{"action": "wait", "id": "exp-test1", "timeout_seconds": 5})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, "exp-test1") {
		t.Fatalf("task wait export: isErr=%v text=%s", isErr, text)
	}
}
