package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCImageCutoutGuidesWhenNoProvider(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	img := filepath.Join(t.TempDir(), "in.png")
	// Minimal valid PNG signature is enough: provider resolution fails before decode.
	if err := os.WriteFile(img, []byte("\x89PNG\r\n\x1a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, isErr := handleImage(context.Background(), map[string]any{"action": "cutout", "ref": img})
	if !isErr {
		t.Fatalf("expected error payload, got %s", out)
	}
	if !strings.Contains(out, "vivat-api-toolkit-cutout") || !strings.Contains(out, "bundled providers") {
		t.Fatalf("cutout error missing online provider guidance: %s", out)
	}
}
