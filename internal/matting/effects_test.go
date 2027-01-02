package matting

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func testPNG(t *testing.T, w, h int, fill func(x, y int) color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, fill(x, y))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func decodePNG(t *testing.T, data []byte) *image.NRGBA {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode result: %v", err)
	}
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			out.Set(x, y, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out
}

func TestNormalizeCutoutEffects(t *testing.T) {
	fx, err := normalizeCutoutEffects(Options{})
	if err != nil || fx.active() {
		t.Fatalf("empty options: %+v err=%v", fx, err)
	}
	fx, err = normalizeCutoutEffects(Options{Contour: true})
	if err != nil || fx.color.R != 255 || fx.color.G != 255 || fx.color.B != 255 || fx.size != 10 {
		t.Fatalf("defaults: %+v err=%v", fx, err)
	}
	fx, err = normalizeCutoutEffects(Options{Contour: true, ContourColor: "#1a2b3c", ContourSize: 4, CropBackground: true})
	if err != nil || fx.color.R != 0x1a || fx.color.G != 0x2b || fx.color.B != 0x3c || fx.size != 4 || !fx.crop {
		t.Fatalf("explicit: %+v err=%v", fx, err)
	}
	if _, err := normalizeCutoutEffects(Options{Contour: true, ContourColor: "red"}); err == nil || !strings.Contains(err.Error(), "contour color") {
		t.Fatalf("bad color error = %v", err)
	}
	if _, err := normalizeCutoutEffects(Options{Contour: true, ContourSize: 101}); err == nil || !strings.Contains(err.Error(), "contour size") {
		t.Fatalf("bad size error = %v", err)
	}
}

func TestCutoutEffectsContourAndCrop(t *testing.T) {
	// 20x20 transparent canvas with an opaque 4x4 red square at (5,5)-(8,8).
	src := testPNG(t, 20, 20, func(x, y int) color.NRGBA {
		if x >= 5 && x <= 8 && y >= 5 && y <= 8 {
			return color.NRGBA{R: 255, A: 255}
		}
		return color.NRGBA{}
	})

	// Contour only (white, 2px): canvas unchanged, ring added, outside remains transparent.
	fx, err := normalizeCutoutEffects(Options{Contour: true, ContourSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	out, err := fx.apply(src)
	if err != nil {
		t.Fatal(err)
	}
	img := decodePNG(t, out)
	if img.Bounds().Dx() != 20 || img.Bounds().Dy() != 20 {
		t.Fatalf("contour canvas = %v, want 20x20", img.Bounds())
	}
	if p := img.NRGBAAt(5, 5); p.R != 255 || p.G != 0 || p.A != 255 {
		t.Fatalf("inside pixel = %+v, want opaque red", p)
	}
	if p := img.NRGBAAt(4, 5); p.A != 255 || p.R < 250 || p.B < 250 {
		t.Fatalf("1px outside pixel = %+v, want opaque white outline", p)
	}
	if p := img.NRGBAAt(3, 5); p.A == 0 || p.A >= 200 || p.R < 200 {
		t.Fatalf("2px outside pixel = %+v, want partial white outline", p)
	}
	if p := img.NRGBAAt(1, 5); p.A != 0 {
		t.Fatalf("far pixel = %+v, want transparent", p)
	}

	// Crop only: trimmed to the 4x4 opaque square, origin rebased.
	fx, err = normalizeCutoutEffects(Options{CropBackground: true})
	if err != nil {
		t.Fatal(err)
	}
	out, err = fx.apply(src)
	if err != nil {
		t.Fatal(err)
	}
	img = decodePNG(t, out)
	if img.Bounds().Dx() != 4 || img.Bounds().Dy() != 4 {
		t.Fatalf("crop canvas = %v, want 4x4", img.Bounds())
	}
	if p := img.NRGBAAt(0, 0); p.R != 255 || p.A != 255 {
		t.Fatalf("cropped origin pixel = %+v, want opaque red", p)
	}

	// Contour + crop: 4x4 subject + 2px outline => 8x8 canvas.
	fx, err = normalizeCutoutEffects(Options{Contour: true, ContourSize: 2, CropBackground: true})
	if err != nil {
		t.Fatal(err)
	}
	out, err = fx.apply(src)
	if err != nil {
		t.Fatal(err)
	}
	img = decodePNG(t, out)
	if img.Bounds().Dx() != 8 || img.Bounds().Dy() != 8 {
		t.Fatalf("contour+crop canvas = %v, want 8x8", img.Bounds())
	}
	if p := img.NRGBAAt(2, 2); p.R != 255 || p.G != 0 || p.A != 255 {
		t.Fatalf("subject inside contour+crop = %+v, want opaque red", p)
	}
	if p := img.NRGBAAt(1, 2); p.A == 0 || p.R < 200 {
		t.Fatalf("outline inside contour+crop = %+v, want white", p)
	}
}

func TestCutoutEffectsRequireLocalEngine(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	_, err := Cutout(context.Background(), nil, &config.Config{}, "x.png", Options{Engine: "online", Contour: true})
	if err == nil || !strings.Contains(err.Error(), "only supported by the local cutout engine") {
		t.Fatalf("online effects error = %v", err)
	}
	_, err = Cutout(context.Background(), nil, &config.Config{}, "x.png", Options{Engine: "auto", CropBackground: true})
	if err == nil || !strings.Contains(err.Error(), "no local cutout model installed") || !strings.Contains(err.Error(), "only supported by the local cutout engine") {
		t.Fatalf("auto effects error = %v", err)
	}
}
