package mcp

import (
	"context"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestGenerateKeyframeRoleArgsDryRun(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ark": {Protocol: "volcengine-ark-video", APIKey: "k", BaseURL: "https://ark.example.test", Models: []string{"seedance-pro"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	text, isErr := handleGenerate(context.Background(), map[string]any{
		"capability": "video", "provider": "ark", "model": "seedance-pro", "prompt": "a cat",
		"first_frame_ref": "https://example.test/first.png",
		"last_frame_ref":  "https://example.test/last.png",
		"image_refs":      []any{"https://example.test/ref.png"},
		"dry_run":         true,
	})
	if isErr {
		t.Fatalf("dry run error: %s", text)
	}
	for _, want := range []string{"first_frame", "last_frame", "reference_image"} {
		if !strings.Contains(text, want) {
			t.Fatalf("plan missing role %q: %s", want, text)
		}
	}
	// Prefix inside image_refs works without the dedicated arguments.
	text, isErr = handleGenerate(context.Background(), map[string]any{
		"capability": "video", "provider": "ark", "model": "seedance-pro", "prompt": "a cat",
		"image_refs": []any{"first_frame:https://example.test/first.png"},
		"dry_run":    true,
	})
	if isErr || !strings.Contains(text, "first_frame") {
		t.Fatalf("prefixed image_refs: isErr=%v %s", isErr, text)
	}
}
