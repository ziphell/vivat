package timeline

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
)

func writePNG(t *testing.T, path string, w, h int, c color.Color) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDurationAndProjection(t *testing.T) {
	doc := &Document{
		Width: 100, Height: 100,
		Tracks: []Track{
			{Kind: "video", Clips: []Clip{{Src: "a.png", At: 0, For: 2}, {Src: "b.mp4", At: 2, For: 3}}},
			{Kind: "caption", Overlays: []Overlay{{Kind: "caption", Text: "hi", At: 0.5, For: 1.5}}},
		},
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := doc.Duration(); got != 5 {
		t.Fatalf("duration = %v, want 5", got)
	}
	clips := doc.RenderClips("/tmp/proj")
	if len(clips) != 2 {
		t.Fatalf("clips = %d", len(clips))
	}
	if clips[0]["kind"] != "image" || clips[1]["kind"] != "video" {
		t.Fatalf("kinds = %v, %v", clips[0]["kind"], clips[1]["kind"])
	}
	if p := clips[0]["path"].(string); !strings.HasSuffix(filepath.ToSlash(p), "/tmp/proj/a.png") {
		t.Fatalf("path = %v", p)
	}
	if clips[1]["track"] != 0 || clips[0]["duration"] != 2.0 {
		t.Fatalf("clip = %v", clips[0])
	}
	overlays := doc.RenderOverlays("/tmp/proj")
	if len(overlays) != 1 || overlays[0]["kind"] != "caption" || overlays[0]["text"] != "hi" || overlays[0]["start"] != 0.5 || overlays[0]["duration"] != 1.5 {
		t.Fatalf("overlays = %v", overlays)
	}
}

func TestValidateRejectsInvalid(t *testing.T) {
	cases := []*Document{
		{Width: 0, Height: 100},
		{Width: 100, Height: 100, Tracks: []Track{{Kind: "video", Clips: []Clip{{Src: "a.png", For: 0}}}}},
	}
	for i, doc := range cases {
		if err := doc.Validate(); err == nil {
			t.Fatalf("case %d: expected validation error", i)
		}
	}
}

func TestSnapshotImageClip(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "green.png"), 64, 64, color.RGBA{R: 0, G: 255, B: 0, A: 255})
	docPath := filepath.Join(dir, "timeline.json")
	docJSON := `{
  "version": 1, "width": 64, "height": 64, "fps": 30, "revision": 1,
  "tracks": [
    {"kind": "video", "clips": [{"id": "c1", "src": "green.png", "at": 0, "for": 2}]}
  ]
}`
	if err := os.WriteFile(docPath, []byte(docJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	res, err := Snapshot(ctx, host, SnapshotOptions{DocumentPath: docPath, At: 1.0})
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != 64 || res.Height != 64 {
		t.Fatalf("size = %dx%d", res.Width, res.Height)
	}
	if res.Mime != "image/jpeg" {
		t.Fatalf("mime = %q", res.Mime)
	}
	img, err := jpeg.Decode(bytes.NewReader(res.Image))
	if err != nil {
		t.Fatalf("decode jpeg: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 64 {
		t.Fatalf("bounds = %v", b)
	}
	r, g, bl, _ := img.At(32, 32).RGBA()
	if r>>8 > 0x20 || g>>8 < 0xD0 || bl>>8 > 0x20 {
		t.Fatalf("pixel(32,32) = %02x%02x%02x, want green", r>>8, g>>8, bl>>8)
	}
}
