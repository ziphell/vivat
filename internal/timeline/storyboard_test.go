package timeline

import (
	"bytes"
	"context"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
)

func TestStoryboardContactSheet(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "green.png"), 32, 32, color.RGBA{R: 0, G: 255, B: 0, A: 255})
	writePNG(t, filepath.Join(dir, "blue.png"), 32, 32, color.RGBA{R: 0, G: 0, B: 255, A: 255})
	tlmlHTML := `<!doctype html><meta charset="utf-8">
<script type="text/tlml" id="timeline-source">
<timeline width="32" height="32" fps="30" revision="1">
  <track kind="video" name="main">
    <clip src="green.png" at="0s" for="1s"/>
    <clip src="blue.png" at="1s" for="1s"/>
  </track>
</timeline>
</script>`
	if err := os.WriteFile(filepath.Join(dir, DefaultSourceFile), []byte(tlmlHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	res, err := Storyboard(ctx, host, StoryboardOptions{DocumentPath: dir, Every: 0.5, Columns: 2, TileWidth: 32, Timeout: 60 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Times) != 4 {
		t.Fatalf("times = %v", res.Times)
	}
	if res.Width != 64 || res.Height != 64 || res.Columns != 2 {
		t.Fatalf("sheet = %dx%d cols %d", res.Width, res.Height, res.Columns)
	}
	if res.Mime != "image/png" {
		t.Fatalf("mime = %q", res.Mime)
	}
	img, err := png.Decode(bytes.NewReader(res.Image))
	if err != nil {
		t.Fatal(err)
	}
	// tile 0 (0,0) and tile 1 (1,0) are green; tile 2 (0,1) and tile 3 (1,1) are blue
	check := func(x, y int, wantGreen bool) {
		t.Helper()
		r, g, b, _ := img.At(x, y).RGBA()
		isGreen := g>>8 > 0xD0 && r>>8 < 0x20 && b>>8 < 0x20
		isBlue := b>>8 > 0xD0 && r>>8 < 0x20 && g>>8 < 0x20
		if wantGreen && !isGreen {
			t.Fatalf("(%d,%d) = %02x%02x%02x, want green", x, y, r>>8, g>>8, b>>8)
		}
		if !wantGreen && !isBlue {
			t.Fatalf("(%d,%d) = %02x%02x%02x, want blue", x, y, r>>8, g>>8, b>>8)
		}
	}
	check(16, 16, true)
	check(48, 16, true)
	check(16, 48, false)
	check(48, 48, false)

	// Explicit --at times (sorted, de-duplicated) and JPEG encoding for .jpg out.
	atRes, err := Storyboard(ctx, host, StoryboardOptions{DocumentPath: dir, At: []float64{1.2, 0.2, 1.2}, Columns: 2, TileWidth: 32, Timeout: 60 * time.Second, Format: "jpeg"})
	if err != nil {
		t.Fatal(err)
	}
	if len(atRes.Times) != 2 || atRes.Times[0] != 0.2 || atRes.Times[1] != 1.2 {
		t.Fatalf("at times = %v", atRes.Times)
	}
	if atRes.Mime != "image/jpeg" || len(atRes.Image) == 0 {
		t.Fatalf("jpeg mime = %q (%d bytes)", atRes.Mime, len(atRes.Image))
	}
	if _, err := jpeg.Decode(bytes.NewReader(atRes.Image)); err != nil {
		t.Fatalf("jpeg decode: %v", err)
	}

	// --offset shifts the grid phase: every 1s with offset 0.5 starts at 0.5s.
	offRes, err := Storyboard(ctx, host, StoryboardOptions{DocumentPath: dir, Every: 1, Start: 0, End: 2, Offset: 0.5, Columns: 2, TileWidth: 32, Timeout: 60 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if len(offRes.Times) != 2 || offRes.Times[0] != 0.5 || offRes.Times[1] != 1.5 {
		t.Fatalf("offset times = %v", offRes.Times)
	}
}

func TestStoryboardRejectsEmptyRangeOrTooMany(t *testing.T) {
	doc := &Document{Width: 16, Height: 16, Tracks: []Track{{Kind: "video", Clips: []Clip{{Src: "a.png", At: 0, For: 1}}}}}
	host := &render.Host{}
	if _, err := Storyboard(context.Background(), host, StoryboardOptions{Doc: doc, Every: 0.005, Start: 0, End: 1}); err == nil {
		t.Fatal("expected too-many-frames error")
	}
	if _, err := Storyboard(context.Background(), host, StoryboardOptions{Doc: doc, Start: 2, End: 1}); err == nil {
		t.Fatal("expected empty-range error")
	}
}
