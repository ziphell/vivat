package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/timeline"
)

func TestTimelineCatalogFcpxmlMCP(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "cut")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := `<timeline width="640" height="360" fps="30">` +
		`<track id="v1" kind="video"><clip src="a.mp4" at="0s" for="4s"/></track>` +
		`<track id="cap1" kind="caption"><cue id="q1" at="0s" for="1s">One</cue></track>` +
		`<track id="cap2" kind="caption"><cue id="q2" at="2s" for="1s">Two</cue></track>` +
		`</timeline>`
	if err := os.WriteFile(filepath.Join(dir, timeline.DefaultSourceFile), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	textOf := func(args map[string]any) (string, bool) {
		blocks, isErr := handleTimeline(context.Background(), args)
		if len(blocks) == 0 {
			t.Fatalf("%v: no blocks", args)
		}
		text, _ := blocks[0]["text"].(string)
		return text, isErr
	}
	if text, isErr := textOf(map[string]any{"action": "templates", "category": "title"}); isErr || !strings.Contains(text, `"neon"`) || !strings.Contains(text, `"template-neon"`) && !strings.Contains(text, `"id":"neon"`) {
		t.Fatalf("templates = %s", text)
	}
	if text, isErr := textOf(map[string]any{"action": "fonts"}); isErr || !strings.Contains(text, `"noto-sans-sc"`) || !strings.Contains(text, `"default":"noto-sans-sc"`) {
		t.Fatalf("fonts = %s", text)
	}
	if text, isErr := textOf(map[string]any{"action": "components", "path": dir}); isErr || !strings.Contains(text, `"builtin/title-rise"`) || !strings.Contains(text, `"builtin":true`) {
		t.Fatalf("components = %s", text)
	}
	if text, isErr := textOf(map[string]any{"action": "srt_export", "path": dir, "track": "cap2"}); isErr || !strings.Contains(text, "Two") || strings.Contains(text, "One") {
		t.Fatalf("srt_export track = %s", text)
	}
	blocks, isErr := handleTimeline(context.Background(), map[string]any{"action": "fcpxml", "path": dir})
	if isErr || len(blocks) != 2 {
		t.Fatalf("fcpxml blocks = %v", blocks)
	}
	text, _ := blocks[0]["text"].(string)
	if !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"bytes"`) {
		t.Fatalf("fcpxml text = %s", text)
	}
	link := blocks[1]
	name, _ := link["name"].(string)
	if link["type"] != "resource_link" || !strings.HasSuffix(name, ".fcpxml") {
		t.Fatalf("fcpxml link = %v", blocks[1])
	}
}
