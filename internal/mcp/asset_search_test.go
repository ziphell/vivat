package mcp

import (
	"strings"
	"testing"
)

func TestAssetSearchAndIndexActions(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())

	// search without query -> error.
	if text, isErr := callTool(t, []string{"core"}, "vivat_asset", map[string]any{"action": "search"}); !isErr || !strings.Contains(text, "query or image is required") {
		t.Fatalf("search without query: isErr=%v text=%s", isErr, text)
	}
	// search before any index -> error mentioning vivat embed index (no embedding call).
	if text, isErr := callTool(t, []string{"core"}, "vivat_asset", map[string]any{"action": "search", "query": "猫"}); !isErr || !strings.Contains(text, "vivat embed index") {
		t.Fatalf("search empty index: isErr=%v text=%s", isErr, text)
	}
	// index on an empty library succeeds without the model (nothing to embed).
	text, isErr := callTool(t, []string{"core"}, "vivat_asset", map[string]any{"action": "index"})
	if isErr {
		t.Fatalf("index empty library: %s", text)
	}
	for _, want := range []string{`"action":"index"`, `"records":0`, `"jobId":"job_`} {
		if !strings.Contains(text, want) {
			t.Fatalf("index payload missing %s: %s", want, text)
		}
	}
	// Still empty: search reports the build hint again.
	if text, isErr := callTool(t, []string{"core"}, "vivat_asset", map[string]any{"action": "search", "query": "猫"}); !isErr || !strings.Contains(text, "vivat embed index") {
		t.Fatalf("search after empty index: isErr=%v text=%s", isErr, text)
	}
}
