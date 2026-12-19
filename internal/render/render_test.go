package render

import (
	"bytes"
	"context"
	"image"
	_ "image/jpeg"
	"image/png"
	"testing"
	"time"
)

const canvasHTML = `<!doctype html>
<html><head><meta charset="utf-8"><style>html,body{margin:0;padding:0;background:#fff}</style></head>
<body><canvas id="c" width="320" height="200"></canvas>
<script>
  const ctx = document.getElementById('c').getContext('2d');
  ctx.fillStyle = '#3366cc';
  ctx.fillRect(0, 0, 320, 200);
  ctx.fillStyle = '#ff0000';
  ctx.fillRect(0, 0, 40, 40);
  window.__ready = true;
</script></body></html>`

func TestRenderHTMLToPNG(t *testing.T) {
	host, err := New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	data, err := host.RenderHTML(ctx, ShotOptions{HTML: canvasHTML, Width: 320, Height: 200, Format: "png"})
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 320 || b.Dy() != 200 {
		t.Fatalf("bounds = %v", b)
	}
	// top-left red square
	r, g, bl, _ := img.At(10, 10).RGBA()
	if r>>8 != 0xff || g>>8 != 0x00 || bl>>8 != 0x00 {
		t.Fatalf("pixel(10,10) = %02x%02x%02x, want ff0000", r>>8, g>>8, bl>>8)
	}
	// bottom-right blue fill (#3366cc)
	r, g, bl, _ = img.At(200, 120).RGBA()
	if r>>8 != 0x33 || g>>8 != 0x66 || bl>>8 != 0xcc {
		t.Fatalf("pixel(200,120) = %02x%02x%02x, want 3366cc", r>>8, g>>8, bl>>8)
	}
}

func TestRenderHTMLWaitJSAndJPEG(t *testing.T) {
	host, err := New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	// the flag flips asynchronously; WaitJS must hold the screenshot until it does
	html := `<!doctype html><html><body style="margin:0;background:#000">
<div id="box" style="width:100px;height:100px;background:#fff"></div>
<script>setTimeout(() => { document.getElementById('box').style.background = '#00ff00'; window.__done = true; }, 120);</script>
</body></html>`
	data, err := host.RenderHTML(ctx, ShotOptions{HTML: html, Width: 100, Height: 100, Format: "jpeg", WaitJS: "window.__done === true"})
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 100 || data[0] != 0xff || data[1] != 0xd8 {
		t.Fatalf("not a JPEG (%d bytes)", len(data))
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode jpeg: %v", err)
	}
	r, g, b, _ := img.At(50, 50).RGBA()
	if r>>8 > 0x10 || g>>8 < 0xe0 || b>>8 > 0x10 {
		t.Fatalf("pixel = %02x%02x%02x, want green", r>>8, g>>8, b>>8)
	}
}

func TestRenderMissingFile(t *testing.T) {
	host, err := New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := host.RenderHTML(ctx, ShotOptions{HTMLPath: "does-not-exist-12345.html"}); err == nil {
		t.Fatal("expected error for missing html file")
	}
}
