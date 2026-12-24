package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCImageCutoutGuidesWhenNoModelOrProvider(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	img := filepath.Join(t.TempDir(), "in.png")
	// Minimal valid PNG signature is enough: engine resolution fails before decode.
	if err := os.WriteFile(img, []byte("\x89PNG\r\n\x1a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, isErr := handleImage(context.Background(), map[string]any{"action": "cutout", "ref": img})
	if !isErr {
		t.Fatalf("expected error payload, got %s", out)
	}
	if !strings.Contains(out, "no local cutout model installed") || !strings.Contains(out, "vivat cutout install") {
		t.Fatalf("cutout error missing install guidance: %s", out)
	}
}
