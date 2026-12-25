package imageops

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
)

func writeTestPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 5), G: uint8(y * 10), B: 80, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestInspectAndTransforms(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	src := filepath.Join(dir, "in.png")
	writeTestPNG(t, src, 40, 20)

	info, err := Inspect(src)
	if err != nil || info.Width != 40 || info.Height != 20 || info.Format != "png" || info.MediaType != "image" {
		t.Fatalf("inspect = %+v (%v)", info, err)
	}
	// resize with one side keeps aspect
	res, err := Apply(src, Options{Op: "resize", Width: 20, Save: true})
	if err != nil || res.Width != 20 || res.Height != 10 || res.Asset.Mime != "image/png" {
		t.Fatalf("resize = %+v (%v)", res, err)
	}
	// thumbnail caps the longest edge; default is a scratch file (not in the library)
	thumb, err := Apply(src, Options{Op: "thumbnail", MaxEdge: 10})
	if err != nil || thumb.Width != 10 || thumb.Height != 5 || thumb.Asset.ID != "" {
		t.Fatalf("thumbnail = %+v (%v)", thumb, err)
	}
	if _, serr := os.Stat(thumb.Path); serr != nil {
		t.Fatalf("scratch thumbnail missing: %v", serr)
	}
	// crop (w/h 0 = to edge)
	crop, err := Apply(src, Options{Op: "crop", X: 5, Y: 4, W: 10, H: 6})
	if err != nil || crop.Width != 10 || crop.Height != 6 {
		t.Fatalf("crop = %+v (%v)", crop, err)
	}
	// crop out of bounds fails
	if _, err := Apply(src, Options{Op: "crop", X: 35, Y: 0, W: 10, H: 10}); err == nil {
		t.Fatal("out-of-bounds crop should fail")
	}
	// rotate 90 swaps dimensions
	rot, err := Apply(src, Options{Op: "rotate", Degrees: 90})
	if err != nil || rot.Width != 20 || rot.Height != 40 {
		t.Fatalf("rotate = %+v (%v)", rot, err)
	}
	// convert to jpeg
	conv, err := Apply(src, Options{Op: "convert", Format: "jpeg", Quality: 70, Save: true})
	if err != nil || conv.Asset.Mime != "image/jpeg" {
		t.Fatalf("convert = %+v (%v)", conv, err)
	}
	// output asset exists and decodes
	data, err := assets.NewStore(os.Getenv("VIVAT_HOME")).Read(conv.Asset.ID)
	if err != nil || len(data) == 0 {
		t.Fatalf("stored asset = %v", err)
	}
	// asset reference chain works
	res2, err := Apply("asset:"+res.Asset.ID, Options{Op: "rotate", Degrees: 180})
	if err != nil || res2.Width != 20 || res2.Height != 10 {
		t.Fatalf("asset ref rotate = %+v (%v)", res2, err)
	}
}
