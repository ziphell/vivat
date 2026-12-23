package mcp

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVideoMCPErrorsAndProbe(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	ctx := context.Background()
	if text, isErr := handleVideo(ctx, map[string]any{"action": "probe"}); !isErr || !strings.Contains(text, "media") {
		t.Fatalf("missing media = %s (isErr=%v)", text, isErr)
	}
	if text, isErr := handleVideo(ctx, map[string]any{"action": "bogus", "media": "x"}); !isErr || !strings.Contains(text, "unknown action") {
		t.Fatalf("unknown action = %s (isErr=%v)", text, isErr)
	}
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "in.png")
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	img.Set(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	f, err := os.Create(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	text, isErr := handleVideo(ctx, map[string]any{"action": "probe", "media": pngPath})
	if isErr || !strings.Contains(text, `"format":"vivat.mcp-video@1"`) || !strings.Contains(text, `"mediaType":"image"`) {
		t.Fatalf("probe = %s (isErr=%v)", text, isErr)
	}
	if text, isErr := handleVideo(ctx, map[string]any{"action": "compress", "media": pngPath, "width": 10}); !isErr || !strings.Contains(text, "not a video") {
		t.Fatalf("compress non-video = %s (isErr=%v)", text, isErr)
	}
}
