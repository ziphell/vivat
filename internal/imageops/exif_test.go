package imageops

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
)

func withEXIFOrientation(jpegData []byte, orientation uint16) []byte {
	if len(jpegData) < 2 || jpegData[0] != 0xFF || jpegData[1] != 0xD8 {
		return jpegData
	}
	tiff := &bytes.Buffer{}
	tiff.WriteString("II")
	binary.Write(tiff, binary.LittleEndian, uint16(42))
	binary.Write(tiff, binary.LittleEndian, uint32(8))
	binary.Write(tiff, binary.LittleEndian, uint16(1))
	binary.Write(tiff, binary.LittleEndian, uint16(0x0112))
	binary.Write(tiff, binary.LittleEndian, uint16(3))
	binary.Write(tiff, binary.LittleEndian, uint32(1))
	binary.Write(tiff, binary.LittleEndian, orientation)
	binary.Write(tiff, binary.LittleEndian, uint16(0))
	binary.Write(tiff, binary.LittleEndian, uint32(0))
	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	app1 := bytes.NewBuffer([]byte{0xFF, 0xE1})
	binary.Write(app1, binary.BigEndian, uint16(len(payload)+2))
	app1.Write(payload)
	out := append([]byte{}, jpegData[:2]...)
	out = append(out, app1.Bytes()...)
	out = append(out, jpegData[2:]...)
	return out
}

func TestEXIFOrientationIsApplied(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	// 8x4 image with a red 2x2 block in the stored top-left, saved sideways
	// (orientation 6 = 90 CW): the block moves to the top-right of 4x8.
	img := image.NewRGBA(image.Rect(0, 0, 8, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 20, G: 40, B: 60, A: 255})
		}
	}
	red := color.RGBA{R: 255, A: 255}
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			img.Set(x, y, red)
		}
	}
	var raw bytes.Buffer
	if err := jpeg.Encode(&raw, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	oriented := filepath.Join(dir, "phone.jpg")
	if err := os.WriteFile(oriented, withEXIFOrientation(raw.Bytes(), 6), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := Inspect(oriented)
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != 4 || info.Height != 8 || info.Orientation != 6 {
		t.Fatalf("inspect oriented = %+v, want 4x8 orientation 6", info)
	}
	// Re-encoding applies orientation and strips the tag.
	res, err := Apply(oriented, Options{Op: "convert", Format: "png", Save: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != 4 || res.Height != 8 {
		t.Fatalf("converted dims = %dx%d, want 4x8", res.Width, res.Height)
	}
	data, err := assets.NewStore(os.Getenv("VIVAT_HOME")).Read(res.Asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	out, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := out.At(3, 0).RGBA()
	if r>>8 < g>>8+60 || r>>8 < b>>8+60 {
		t.Fatalf("top-right pixel = %d,%d,%d; want the stored top-left red block", r>>8, g>>8, b>>8)
	}
	br, bg, bb, _ := out.At(0, 0).RGBA()
	if br>>8 >= bg>>8+60 {
		t.Fatalf("top-left pixel = %d,%d,%d; should be the background, not red", br>>8, bg>>8, bb>>8)
	}
	// PNG output carries no EXIF orientation.
	outInfo, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || outInfo.Width != 4 || outInfo.Height != 8 {
		t.Fatalf("output config = %+v (%v)", outInfo, err)
	}
	// Non-rotating orientations keep dimensions.
	for _, o := range []uint16{1, 2, 3, 4} {
		p := filepath.Join(dir, "o.jpg")
		if err := os.WriteFile(p, withEXIFOrientation(raw.Bytes(), o), 0o644); err != nil {
			t.Fatal(err)
		}
		in, err := Inspect(p)
		if err != nil || in.Width != 8 || in.Height != 4 || in.Orientation != int(o) {
			t.Fatalf("orientation %d inspect = %+v (%v)", o, in, err)
		}
	}
}

func TestHEICUnsupportedMessage(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	heic := filepath.Join(dir, "photo.heic")
	// Minimal ftyp box with a HEIC brand; not decodable by Go stdlib.
	data := []byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'h', 'e', 'i', 'c', 0, 0, 0, 0, 'm', 'i', 'f', '1', 'h', 'e', 'i', 'c'}
	if err := os.WriteFile(heic, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := assets.GuessMime("", nil, "photo.heic"); got != "image/heic" {
		t.Fatalf("GuessMime(.heic) = %q", got)
	}
	if _, err := Inspect(heic); err == nil || !bytes.Contains([]byte(err.Error()), []byte("HEIC/HEIF")) {
		t.Fatalf("HEIC inspect err = %v", err)
	}
}
