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

const sampleTLML = `<!doctype html>
<meta charset="utf-8">
<title>demo</title>
<script type="text/tlml" id="timeline-source">
<timeline width="320" height="200" fps="30" revision="3">
  <track kind="video" name="main">
    <clip id="hook" src="green.png" at="0s" for="2s"/>
    <clip src="green.png" in="1s" for="3s" transition="crossfade 0.4s" x="25%" opacity="0.9"/>
  </track>
  <track kind="caption">
    <cue at="0.5s" for="2s" preset="subtitle" color="#ffffff" font-size="24">Hello vivat &amp; friends</cue>
  </track>
</timeline>
</script>
`

func TestParseTLML(t *testing.T) {
	doc, warnings, err := ParseTLML(sampleTLML)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if doc.Width != 320 || doc.Height != 200 || doc.FPS != 30 || doc.Revision != 3 {
		t.Fatalf("settings = %dx%d @%v rev %d", doc.Width, doc.Height, doc.FPS, doc.Revision)
	}
	if len(doc.Tracks) != 2 {
		t.Fatalf("tracks = %d", len(doc.Tracks))
	}
	video := doc.Tracks[0]
	if video.Kind != "video" || video.Name != "main" || len(video.Clips) != 2 {
		t.Fatalf("video track = %+v", video)
	}
	if video.Clips[0].ID != "hook" || video.Clips[0].At != 0 || video.Clips[0].For != 2 {
		t.Fatalf("clip0 = %+v", video.Clips[0])
	}
	c1 := video.Clips[1]
	if c1.At != 2 || c1.In != 1 || c1.For != 3 {
		t.Fatalf("clip1 timing = at %v in %v for %v", c1.At, c1.In, c1.For)
	}
	if tr, ok := c1.Transition["kind"].(string); !ok || tr != "crossfade" || c1.Transition["duration"] != 0.4 {
		t.Fatalf("transition = %v", c1.Transition)
	}
	if c1.Transform == nil || c1.Transform["x"] != 0.25 {
		t.Fatalf("transform = %v", c1.Transform)
	}
	if c1.Opacity == nil || *c1.Opacity != 0.9 {
		t.Fatalf("opacity = %v", c1.Opacity)
	}
	capTrack := doc.Tracks[1]
	if capTrack.Kind != "caption" || len(capTrack.Overlays) != 1 {
		t.Fatalf("caption track = %+v", capTrack)
	}
	ov := capTrack.Overlays[0]
	if ov.Kind != "caption" || ov.Text != "Hello vivat & friends" || ov.At != 0.5 || ov.For != 2 || ov.Preset != "subtitle" {
		t.Fatalf("overlay = %+v", ov)
	}
	if ov.Style["color"] != "#ffffff" || ov.Style["fontSize"] != 24.0 {
		t.Fatalf("style = %v", ov.Style)
	}
	if doc.Duration() != 5 {
		t.Fatalf("duration = %v", doc.Duration())
	}
}

func TestPrintTLMLRoundTrip(t *testing.T) {
	doc, _, err := ParseTLML(sampleTLML)
	if err != nil {
		t.Fatal(err)
	}
	printed := PrintTLML(doc)
	if !strings.Contains(printed, `<script type="text/tlml" id="timeline-source">`) || !strings.Contains(printed, `index`) && !strings.Contains(printed, "timeline") {
		t.Fatalf("printed source unexpected: %s", printed)
	}
	again, _, err := ParseTLML(printed)
	if err != nil {
		t.Fatalf("reparse printed: %v\n%s", err, printed)
	}
	// compare stable projection
	if again.Width != doc.Width || again.Height != doc.Height || again.Revision != doc.Revision || len(again.Tracks) != len(doc.Tracks) {
		t.Fatalf("round trip mismatch: %+v vs %+v", again, doc)
	}
	if len(again.Tracks[0].Clips) != 2 || again.Tracks[0].Clips[1].Transition["kind"] != "crossfade" {
		t.Fatalf("round trip clips: %+v", again.Tracks[0].Clips)
	}
	if again.Tracks[1].Overlays[0].Text != "Hello vivat & friends" {
		t.Fatalf("round trip overlay text: %q", again.Tracks[1].Overlays[0].Text)
	}
}

func TestParseTLMLRejectsUnknown(t *testing.T) {
	_, _, err := ParseTLML(`<timeline width="10" height="10"><track kind="video"><clip src="a.png" for="1s" bogus="1"/></track></timeline>`)
	if err == nil || !strings.Contains(err.Error(), "unknown attribute") {
		t.Fatalf("err = %v", err)
	}
	_, _, err = ParseTLML(`<timeline width="10" height="10"><track kind="video"><cue at="0s" for="1s">x</cue></track></timeline>`)
	if err == nil {
		t.Fatal("expected cue-on-video-track error")
	}
	_, _, err = ParseTLML(`<html><body>no timeline here</body></html>`)
	if err == nil {
		t.Fatal("expected missing TLML block error")
	}
}

func TestFrameUnitsAndKeyframes(t *testing.T) {
	src := `<timeline width="100" height="100" fps="30">
  <track kind="video">
    <clip src="a.png" at="30f" for="2s">
      <keyframe at="0s" scale="1.05" easing="ease-out"/>
      <keyframe at="100%" scale="1" opacity="0.5"/>
    </clip>
  </track>
</timeline>`
	doc, _, err := ParseTLML(src)
	if err != nil {
		t.Fatal(err)
	}
	clip := doc.Tracks[0].Clips[0]
	if clip.At != 1.0 {
		t.Fatalf("at (30f @30fps) = %v, want 1", clip.At)
	}
	if len(clip.Keyframes) != 2 {
		t.Fatalf("keyframes = %d", len(clip.Keyframes))
	}
	kf0 := clip.Keyframes[0]
	if kf0["time"] != 0.0 || kf0["easing"] != "ease-out" {
		t.Fatalf("kf0 = %v", kf0)
	}
	tr := kf0["transform"].(map[string]any)
	if tr["scale"] != 1.05 || tr["x"] != 0.0 || tr["rotation"] != 0.0 {
		t.Fatalf("kf0 transform = %v", tr)
	}
	if clip.Keyframes[1]["time"] != 2.0 || clip.Keyframes[1]["opacity"] != 0.5 {
		t.Fatalf("kf1 = %v", clip.Keyframes[1])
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
	tlmlHTML := `<!doctype html><meta charset="utf-8">
<script type="text/tlml" id="timeline-source">
<timeline width="64" height="64" fps="30" revision="1">
  <track kind="video" name="main"><clip id="c1" src="green.png" at="0s" for="2s"/></track>
</timeline>
</script>`
	if err := os.WriteFile(filepath.Join(dir, DefaultSourceFile), []byte(tlmlHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	// Snapshot accepts the timeline directory (index.tlml.html inside it).
	res, err := Snapshot(ctx, host, SnapshotOptions{DocumentPath: dir, At: 1.0})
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
