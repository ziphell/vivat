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
	if video.Kind != "video" || len(video.Clips) != 2 {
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

func TestTLMLAudioMixRoundTrip(t *testing.T) {
	src := `<timeline width="640" height="360" fps="30" fade-in="0.8s" fade-out="1.5s">
  <track kind="audio" id="bgm" volume="0.8" fade-in="0.5s" fade-out="2s">
    <clip id="a" src="a.mp3" at="0s" for="3s"/>
    <clip id="b" src="b.mp3" at="3s" for="3s" audio-transition="crossfade 0.6s"/>
  </track>
</timeline>`
	doc, _, err := ParseTLML(src)
	if err != nil {
		t.Fatal(err)
	}
	if doc.MasterFade == nil || doc.MasterFade.FadeIn != 0.8 || doc.MasterFade.FadeOut != 1.5 {
		t.Fatalf("master fade = %+v", doc.MasterFade)
	}
	audio := doc.Tracks[0]
	if audio.Volume == nil || *audio.Volume != 0.8 || audio.Fade == nil || audio.Fade.FadeIn != 0.5 || audio.Fade.FadeOut != 2 {
		t.Fatalf("track mix = volume %v fade %+v", audio.Volume, audio.Fade)
	}
	if len(audio.Clips) != 2 || audio.Clips[1].AudioTransition == nil {
		t.Fatalf("audio transition missing: %+v", audio.Clips)
	}
	if audio.Clips[1].AudioTransition["kind"] != "crossfade" || audio.Clips[1].AudioTransition["duration"] != 0.6 {
		t.Fatalf("audio transition = %v", audio.Clips[1].AudioTransition)
	}
	printed := PrintTLML(doc)
	for _, want := range []string{`fade-in="0.8s"`, `fade-out="1.5s"`, `volume="0.8"`, `audio-transition="crossfade 0.6s"`} {
		if !strings.Contains(printed, want) {
			t.Fatalf("printed source missing %s:\n%s", want, printed)
		}
	}
	again, _, err := ParseTLML(printed)
	if err != nil {
		t.Fatalf("reparse printed: %v", err)
	}
	if again.MasterFade == nil || again.MasterFade.FadeIn != 0.8 || again.MasterFade.FadeOut != 1.5 {
		t.Fatalf("round-trip master fade = %+v", again.MasterFade)
	}
	if again.Tracks[0].Clips[1].AudioTransition["kind"] != "crossfade" {
		t.Fatalf("round-trip audio transition = %v", again.Tracks[0].Clips[1].AudioTransition)
	}
	if _, _, err := ParseTLML(`<timeline width="10" height="10"><track kind="audio"><clip src="a.mp3" at="0s" for="2s" audio-transition="wobble 1s"/></track></timeline>`); err == nil || !strings.Contains(err.Error(), "audio transition") {
		t.Fatalf("expected unknown audio transition error, got %v", err)
	}
	if _, _, err := ParseTLML(`<timeline width="10" height="10"><track kind="caption" volume="0.5"/></timeline>`); err == nil || !strings.Contains(err.Error(), "sound tracks") {
		t.Fatalf("expected track-not-sound error, got %v", err)
	}
}

func TestRenderClipsAudioMixPlan(t *testing.T) {
	volume := 0.5
	doc := &Document{
		Width: 640, Height: 360, FPS: 30,
		MasterFade: &Fade{FadeIn: 0.8, FadeOut: 1.5},
		Tracks: []Track{{
			ID: "audio-1", Kind: "audio",
			Volume: &volume,
			Fade:   &Fade{FadeIn: 1, FadeOut: 2},
			Clips: []Clip{
				{ID: "a", Src: "a.mp3", For: 3},
				{ID: "b", Src: "b.mp3", At: 3, For: 3, AudioTransition: map[string]any{"kind": "crossfade", "duration": 0.8}},
			},
		}},
	}
	clips := doc.RenderClips("")
	if len(clips) != 2 {
		t.Fatalf("clips = %d", len(clips))
	}
	if v := toFloat(clips[0]["volume"]); v != 0.5 {
		t.Fatalf("clip0 volume = %v", v)
	}
	if toFloat(clips[0]["audioFadeOut"]) != 0.4 || clips[0]["audioFadeIn"] != nil {
		t.Fatalf("clip0 crossfade = %v", clips[0])
	}
	if toFloat(clips[0]["trackFadeIn"]) != 1 || toFloat(clips[0]["trackFadeOut"]) != 2 || toFloat(clips[0]["trackStart"]) != 0 || toFloat(clips[0]["trackEnd"]) != 6 {
		t.Fatalf("clip0 track fade = %v", clips[0])
	}
	if toFloat(clips[1]["audioFadeIn"]) != 0.4 || clips[1]["audioFadeOut"] != nil {
		t.Fatalf("clip1 crossfade = %v", clips[1])
	}
}

func TestAudioMixOps(t *testing.T) {
	doc, _, err := ParseTLML(`<timeline width="640" height="360" fps="30"><track kind="audio" id="audio-1">
  <clip id="a" src="a.mp3" at="0s" for="4s"/>
  <clip id="b" src="b.mp3" at="4s" for="4s"/>
</track></timeline>`)
	if err != nil {
		t.Fatal(err)
	}
	next, _, err := Apply(doc, []Op{
		{"op": "set_audio_transition", "id": "b", "kind": "crossfade", "duration": 1},
		{"op": "set_track_audio", "trackId": "audio-1", "volume": 0.8, "fadeIn": 0.5, "fadeOut": 2},
		{"op": "set_master_fade", "fadeIn": 0.8, "fadeOut": 1.5},
	})
	if err != nil {
		t.Fatal(err)
	}
	clip := next.Tracks[0].Clips[1]
	if clip.AudioTransition == nil || clip.AudioTransition["kind"] != "crossfade" || clip.AudioTransition["duration"] != 1.0 {
		t.Fatalf("audio transition = %v", clip.AudioTransition)
	}
	track := next.Tracks[0]
	if track.Volume == nil || *track.Volume != 0.8 || track.Fade == nil || track.Fade.FadeIn != 0.5 || track.Fade.FadeOut != 2 {
		t.Fatalf("track audio = volume %v fade %+v", track.Volume, track.Fade)
	}
	if next.MasterFade == nil || next.MasterFade.FadeIn != 0.8 || next.MasterFade.FadeOut != 1.5 {
		t.Fatalf("master fade = %+v", next.MasterFade)
	}
	clamped, _, err := Apply(next, []Op{{"op": "set_audio_transition", "id": "b", "duration": 10}})
	if err != nil {
		t.Fatal(err)
	}
	if got := toFloat(clamped.Tracks[0].Clips[1].AudioTransition["duration"]); got != 8 {
		t.Fatalf("clamped audio transition = %v", got)
	}
	cleared, _, err := Apply(clamped, []Op{{"op": "clear_audio_transition", "id": "b"}, {"op": "set_master_fade", "fadeIn": 0, "fadeOut": 0}})
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Tracks[0].Clips[1].AudioTransition != nil || cleared.MasterFade != nil {
		t.Fatalf("cleared = %+v master %+v", cleared.Tracks[0].Clips[1].AudioTransition, cleared.MasterFade)
	}
	if _, _, err := Apply(doc, []Op{{"op": "set_audio_transition", "id": "a", "duration": 0.5}}); err == nil || !strings.Contains(err.Error(), "adjacent") {
		t.Fatalf("expected orphan audio transition error, got %v", err)
	}
	split, _, err := Apply(doc, []Op{{"op": "set_audio_transition", "id": "b", "duration": 1}, {"op": "split_clip", "id": "b", "at": 6}})
	if err != nil {
		t.Fatal(err)
	}
	if split.Tracks[0].Clips[1].AudioTransition == nil || split.Tracks[0].Clips[2].AudioTransition != nil {
		t.Fatalf("split audio transitions = %+v / %+v", split.Tracks[0].Clips[1].AudioTransition, split.Tracks[0].Clips[2].AudioTransition)
	}
	sliced := SliceDocument(next, 5, 8)
	if sliced.Tracks[0].Clips[0].AudioTransition != nil {
		t.Fatalf("slice should drop trimmed audio transition: %+v", sliced.Tracks[0].Clips[0].AudioTransition)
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

func TestSnapshotCompositesMultipleVideoTracks(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "green.png"), 64, 64, color.RGBA{R: 0, G: 255, B: 0, A: 255})
	writePNG(t, filepath.Join(dir, "red.png"), 64, 64, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	tlmlHTML := `<!doctype html><meta charset="utf-8">
<script type="text/tlml" id="timeline-source">
<timeline width="64" height="64" fps="30" revision="1">
  <track kind="video" name="lower"><clip id="c1" src="green.png" at="0s" for="3s"/></track>
  <track kind="video" name="upper"><clip id="c2" src="red.png" at="0s" for="1s" scale="0.5"/></track>
</timeline>
</script>`
	if err := os.WriteFile(filepath.Join(dir, DefaultSourceFile), []byte(tlmlHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	// While the upper clip is active, the centre is red and the corner still shows the lower
	// green track — the two tracks are composited, not just the topmost one.
	res, err := Snapshot(ctx, host, SnapshotOptions{DocumentPath: dir, At: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(res.Image))
	if err != nil {
		t.Fatalf("decode jpeg: %v", err)
	}
	cr, cg, cb, _ := img.At(32, 32).RGBA()
	if cr>>8 < 0xC0 || cg>>8 > 0x40 || cb>>8 > 0x40 {
		t.Fatalf("centre = %02x%02x%02x, want red", cr>>8, cg>>8, cb>>8)
	}
	er, eg, eb, _ := img.At(4, 4).RGBA()
	if er>>8 > 0x40 || eg>>8 < 0xC0 || eb>>8 > 0x40 {
		t.Fatalf("corner = %02x%02x%02x, want green lower track", er>>8, eg>>8, eb>>8)
	}
	// After the upper clip ends, the lower track is still visible on its own.
	after, err := Snapshot(ctx, host, SnapshotOptions{DocumentPath: dir, At: 1.5})
	if err != nil {
		t.Fatal(err)
	}
	imgAfter, err := jpeg.Decode(bytes.NewReader(after.Image))
	if err != nil {
		t.Fatalf("decode jpeg: %v", err)
	}
	r2, g2, b2, _ := imgAfter.At(32, 32).RGBA()
	if r2>>8 > 0x40 || g2>>8 < 0xC0 || b2>>8 > 0x40 {
		t.Fatalf("centre after upper ends = %02x%02x%02x, want green", r2>>8, g2>>8, b2>>8)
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
