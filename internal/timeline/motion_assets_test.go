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
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/render"
)

func solidPNG(t *testing.T, r, g, b uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 48, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 48; x++ {
			img.SetRGBA(x, y, color.RGBA{r, g, b, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestMotionAssetImagesSnapshot verifies the full asset texture path:
// asset:<id> params and plugin-relative files resolve through host.loadImage
// in a headless snapshot (render-page assetBase + /vivat-asset/ + /motion-files/).
func TestMotionAssetImagesSnapshot(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := assets.NewStore(config.Home())
	red, err := store.PutBytes(solidPNG(t, 255, 0, 0), "image/png", assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}

	id := "acme/img-fill"
	dir, err := ScaffoldMotionComponent(id, "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"acme/img-fill","version":1,"three":false,"fontFamily":"noto-sans-sc","defaultDuration":2,"defaultBox":{"x":0,"y":0,"w":1,"h":1},"contentParams":[{"key":"image","type":"asset","default":""}],"params":[]}`
	code := `window.TimelineMotion.define({
  async mount(host, params) {
    this.ctx = host.canvas.getContext('2d')
    this.width = host.width
    this.height = host.height
    this.image = null
    if (params.image && typeof host.loadImage === 'function') {
      try { this.image = await host.loadImage(String(params.image)) } catch (_) { this.image = null }
    }
  },
  renderFrame(time) {
    const ctx = this.ctx
    if (!ctx) return
    ctx.clearRect(0, 0, this.width, this.height)
    if (this.image) ctx.drawImage(this.image, 0, 0, this.width, this.height)
  },
  dispose() { if (this.image && this.image.close) this.image.close() }
})`
	if err := os.WriteFile(filepath.Join(dir, "component.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "component.js"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	// plugin-relative image (served through /motion-files/<token>/...)
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "green.png"), solidPNG(t, 0, 255, 0), 0o644); err != nil {
		t.Fatal(err)
	}

	host, herr := render.New()
	if herr != nil {
		t.Skip("no Chromium available:", herr)
	}
	defer host.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	checkPixel := func(params map[string]any, want string) {
		t.Helper()
		doc := &Document{
			Width: 120, Height: 80, FPS: 30, Revision: 1,
			Tracks: []Track{{Kind: "graphics", Overlays: []Overlay{{
				ID: "m1", Kind: "motion", ComponentID: id, At: 0, For: 2, Params: params,
			}}}},
		}
		res, serr := Snapshot(ctx, host, SnapshotOptions{Doc: doc, At: 1, Timeout: 60 * time.Second})
		if serr != nil {
			t.Fatalf("snapshot (%s): %v", want, serr)
		}
		img, derr := jpeg.Decode(bytes.NewReader(res.Image))
		if derr != nil {
			t.Fatal(derr)
		}
		r, g, b, _ := img.At(60, 40).RGBA()
		r8, g8, b8 := r>>8, g>>8, b>>8
		switch want {
		case "red":
			if r8 < 0xb0 || g8 > 0x50 || b8 > 0x50 {
				t.Fatalf("asset: pixel = %02x%02x%02x, want red (warnings: %v)", r8, g8, b8, res.Warnings)
			}
		case "green":
			if g8 < 0xb0 || r8 > 0x50 || b8 > 0x50 {
				t.Fatalf("relative asset pixel = %02x%02x%02x, want green (warnings: %v)", r8, g8, b8, res.Warnings)
			}
		}
	}
	checkPixel(map[string]any{"image": "asset:" + red.ID}, "red")
	checkPixel(map[string]any{"image": "assets/green.png"}, "green")
}
