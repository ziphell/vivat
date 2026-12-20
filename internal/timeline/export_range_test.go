package timeline

import (
	"context"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
)

func TestExportRangeAndSettings(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "green.png"), 64, 64, color.RGBA{R: 0, G: 255, B: 0, A: 255})
	tlmlHTML := `<!doctype html><meta charset="utf-8">
<script type="text/tlml" id="timeline-source">
<timeline width="64" height="64" fps="30" revision="1">
  <track kind="video" name="main"><clip id="c1" src="green.png" at="0s" for="2s"/></track>
</timeline>
</script>`
	if err := os.WriteFile(filepath.Join(dir, DefaultSourceFile), []byte(tlmlHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	res, err := Export(ctx, host, ExportOptions{
		DocumentPath: dir, Container: "mp4",
		Settings: ExportSettings{Width: 32, Height: 32, FPS: 15, Quality: "low"},
		Range:    &ExportRange{From: 1, To: 1.5},
		Timeout:  150 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != 32 || res.Height != 32 || res.FPS != 15 {
		t.Fatalf("resolved settings = %+v", res)
	}
	if res.Duration < 0.45 || res.Duration > 0.55 {
		t.Fatalf("range duration = %v, want ~0.5", res.Duration)
	}
	if res.Bytes < 200 || len(res.Data) != res.Bytes {
		t.Fatalf("bytes = %d", res.Bytes)
	}
}
