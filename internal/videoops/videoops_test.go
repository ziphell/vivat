package videoops

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func writeTestPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 40, G: 120, B: 220, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
}

func writeTestWAV(t *testing.T, path string, seconds float64) {
	t.Helper()
	const sr = 22050
	n := int(float64(sr) * seconds)
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(36+n*2))
	buf.WriteString("WAVEfmt ")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(sr))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(sr*2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(n*2))
	for i := 0; i < n; i++ {
		_ = binary.Write(&buf, binary.LittleEndian, int16(8000))
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makeTestSource(t *testing.T, host *render.Host, dir string) string {
	t.Helper()
	img := filepath.Join(dir, "frame.png")
	writeTestPNG(t, img, 64, 64)
	wav := filepath.Join(dir, "tone.wav")
	writeTestWAV(t, wav, 2.0)
	doc := &timeline.Document{
		Width: 64, Height: 64, FPS: 15, Revision: 1,
		Tracks: []timeline.Track{
			{ID: "v", Kind: "video", Clips: []timeline.Clip{{ID: "c1", Src: img, At: 0, For: 2}}},
			{ID: "a", Kind: "audio", Clips: []timeline.Clip{{ID: "a1", Src: wav, At: 0, For: 2}}},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	exp, err := timeline.Export(ctx, host, timeline.ExportOptions{
		Doc: doc, DocumentPath: filepath.Join(dir, "index.tlml.html"),
		Container: "mp4", Quality: "low", Timeout: 90 * time.Second,
	})
	if err != nil {
		t.Fatalf("prepare source video: %v", err)
	}
	source := filepath.Join(dir, "source.mp4")
	if err := os.WriteFile(source, exp.Data, 0o644); err != nil {
		t.Fatal(err)
	}
	return source
}

func TestVideoOpsTrimSplitCompressCrop(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	source := makeTestSource(t, host, dir)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()

	// trim
	trimmed, err := Trim(ctx, host, source, TrimOptions{From: 0.5, To: 1.5, RenderOptions: RenderOptions{Save: true}})
	if err != nil {
		t.Fatalf("trim: %v", err)
	}
	if trimmed.Asset.ID == "" || trimmed.Bytes == 0 || math.Abs(trimmed.Duration-1.0) > 0.05 || !trimmed.Lossless {
		t.Fatalf("trim result = %+v", trimmed)
	}
	trimProbe, perr := recording.ProbeMedia(trimmed.Path)
	if perr != nil || trimProbe.Duration == nil || math.Abs(*trimProbe.Duration-1.0) > 0.25 || !trimProbe.HasAudio {
		t.Fatalf("trimmed probe = %+v (%v)", trimProbe, perr)
	}

	// compress (resize preserving aspect: 64x64 -> 32x32)
	compressed, err := Compress(ctx, host, source, RenderOptions{Width: 32, Quality: "low", Save: true})
	if err != nil {
		t.Fatalf("compress: %v", err)
	}
	if compressed.Width != 32 || compressed.Height != 32 || compressed.Asset.ID == "" {
		t.Fatalf("compress result = %+v", compressed)
	}

	// crop 32x32 from the 64x64 source
	cropped, err := Crop(ctx, host, source, CropOptions{X: 8, Y: 8, W: 32, H: 32, RenderOptions: RenderOptions{Quality: "low", Save: true}})
	if err != nil {
		t.Fatalf("crop: %v", err)
	}
	if cropped.Width != 32 || cropped.Height != 32 || cropped.Asset.ID == "" {
		t.Fatalf("crop result = %+v", cropped)
	}

	// split at 0.7 and 1.4 into 3 segments
	split, err := Split(ctx, host, source, SplitOptions{At: []float64{0.7, 1.4}, RenderOptions: RenderOptions{Save: true}})
	if err != nil {
		t.Fatalf("split: %v", err)
	}
	if len(split.Segments) != 3 {
		t.Fatalf("segments = %d, want 3", len(split.Segments))
	}
	wantDurs := []float64{0.7, 0.7, 0.6}
	for i, seg := range split.Segments {
		if seg.Index != i+1 || seg.Asset.ID == "" || seg.Bytes == 0 || seg.To <= seg.From || !seg.Lossless {
			t.Fatalf("segment %d = %+v", i, seg)
		}
		sp, serr := recording.ProbeMedia(seg.Path)
		if serr != nil || sp.Duration == nil || math.Abs(*sp.Duration-wantDurs[i]) > 0.25 {
			t.Fatalf("segment %d probe = %+v (%v), want ~%.2fs", i, sp, serr, wantDurs[i])
		}
	}

	// default output is a scratch file, not a library asset
	scratchClip, err := Trim(ctx, host, source, TrimOptions{From: 0, To: 1})
	if err != nil || scratchClip.Asset.ID != "" || strings.Contains(scratchClip.Path, string(os.PathSeparator)+"assets"+string(os.PathSeparator)+"blobs") {
		t.Fatalf("scratch trim = %+v (%v)", scratchClip, err)
	}
	if _, serr := os.Stat(scratchClip.Path); serr != nil {
		t.Fatalf("scratch trim file missing: %v", serr)
	}

	// validation errors do not need a render
	if _, err := Trim(ctx, host, source, TrimOptions{}); err == nil {
		t.Fatal("trim without a window should fail")
	}
	if _, err := Split(ctx, host, source, SplitOptions{}); err == nil {
		t.Fatal("split without cuts should fail")
	}
	if _, err := Compress(ctx, host, source, RenderOptions{}); err == nil {
		t.Fatal("compress without settings should fail")
	}
	if _, err := Crop(ctx, host, source, CropOptions{X: 60, Y: 60, W: 20, H: 20}); err == nil {
		t.Fatal("out-of-bounds crop should fail")
	}
}
