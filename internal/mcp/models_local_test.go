package mcp

import (
	"strings"
	"testing"
)

func TestModelsToolLocalModelsAndActions(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())

	// Default list includes localModels statuses (nothing installed in a fresh home).
	text, isErr := callTool(t, []string{"core"}, "vivat_models", map[string]any{})
	if isErr || !strings.Contains(text, `"localModels"`) || !strings.Contains(text, `"embed"`) || !strings.Contains(text, `"installed":false`) {
		t.Fatalf("vivat_models list = %s", text)
	}
	// Removing a model that is not installed reports a clear error.
	if text, isErr := callTool(t, []string{"core"}, "vivat_models", map[string]any{"action": "remove", "target": "embed"}); !isErr || !strings.Contains(text, "not installed") {
		t.Fatalf("remove missing embed model: isErr=%v text=%s", isErr, text)
	}
	// Unknown target is rejected.
	if text, isErr := callTool(t, []string{"core"}, "vivat_models", map[string]any{"action": "install", "target": "nope"}); !isErr || !strings.Contains(text, "unknown target") {
		t.Fatalf("unknown target: isErr=%v text=%s", isErr, text)
	}
	// Missing target is rejected.
	if text, isErr := callTool(t, []string{"core"}, "vivat_models", map[string]any{"action": "install"}); !isErr || !strings.Contains(text, "target is required") {
		t.Fatalf("missing target: isErr=%v text=%s", isErr, text)
	}
}
