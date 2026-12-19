package timeline

import (
	"bytes"
	"context"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
)

func TestExportMP4(t *testing.T) {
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
  <track kind="video" name="main"><clip id="c1" src="green.png" at="0s" for="1s"/></track>
</timeline>
</script>`
	if err := os.WriteFile(filepath.Join(dir, DefaultSourceFile), []byte(tlmlHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	res, err := Export(ctx, host, ExportOptions{DocumentPath: dir, Container: "mp4", Quality: "low", Timeout: 150 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if res.Mime != "video/mp4" || res.Container != "mp4" {
		t.Fatalf("mime/container = %q/%q", res.Mime, res.Container)
	}
	if res.Bytes < 500 || len(res.Data) != res.Bytes {
		t.Fatalf("bytes = %d (data %d)", res.Bytes, len(res.Data))
	}
	if res.Chunks == 0 {
		t.Fatal("no chunks recorded")
	}
	if res.Duration != 1 {
		t.Fatalf("duration = %v", res.Duration)
	}
	if !bytes.Contains(res.Data[:16], []byte("ftyp")) {
		t.Fatalf("not an MP4: % x", res.Data[:16])
	}
	if !bytes.Contains(res.Data, []byte("moov")) || !bytes.Contains(res.Data, []byte("mdat")) {
		t.Fatal("MP4 lacks moov/mdat boxes")
	}
}

func TestExportRejectsBadOptions(t *testing.T) {
	doc := &Document{Width: 16, Height: 16, Tracks: []Track{{Kind: "video", Clips: []Clip{{Src: "a.png", At: 0, For: 1}}}}}
	host := &render.Host{}
	if _, err := Export(context.Background(), host, ExportOptions{Doc: doc, Container: "avi"}); err == nil || !strings.Contains(err.Error(), "unknown container") {
		t.Fatalf("container err = %v", err)
	}
	if _, err := Export(context.Background(), host, ExportOptions{Doc: doc, Quality: "ultra"}); err == nil || !strings.Contains(err.Error(), "unknown quality") {
		t.Fatalf("quality err = %v", err)
	}
	empty := &Document{Width: 16, Height: 16, Tracks: []Track{{Kind: "video"}}}
	if _, err := Export(context.Background(), host, ExportOptions{Doc: empty}); err == nil || !strings.Contains(err.Error(), "no duration") {
		t.Fatalf("empty err = %v", err)
	}
}
