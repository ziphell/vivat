package recording

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func TestMuteRemuxesVideoWithoutAudioTrack(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	img := filepath.Join(dir, "frame.png")
	writePNG(t, img, 64, 64)
	wav := filepath.Join(dir, "tone.wav")
	writeWAV(t, wav, 1.0)
	doc := &timeline.Document{
		Width: 64, Height: 64, FPS: 15, Revision: 1,
		Tracks: []timeline.Track{
			{ID: "v", Kind: "video", Clips: []timeline.Clip{{ID: "c1", Src: img, At: 0, For: 1}}},
			{ID: "a", Kind: "audio", Clips: []timeline.Clip{{ID: "a1", Src: wav, At: 0, For: 1}}},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	exp, err := timeline.Export(ctx, host, timeline.ExportOptions{
		Doc: doc, DocumentPath: filepath.Join(dir, "index.tlml.html"),
		Container: "mp4", Quality: "low", Timeout: 90 * time.Second,
	})
	if err != nil {
		t.Fatalf("prepare test video: %v", err)
	}
	source := filepath.Join(dir, "source.mp4")
	if err := os.WriteFile(source, exp.Data, 0o644); err != nil {
		t.Fatal(err)
	}
	srcProbe, err := ProbeMedia(source)
	if err != nil || !srcProbe.HasAudio || srcProbe.MediaType != "video" {
		t.Fatalf("source probe = %+v (%v)", srcProbe, err)
	}

	res, err := Mute(ctx, host, source, MuteOptions{Save: true})
	if err != nil {
		t.Fatalf("mute: %v", err)
	}
	if res.Container != "mp4" || res.Mime != "video/mp4" || res.Bytes == 0 || res.Asset.MediaType != "video" {
		t.Fatalf("mute result = %+v", res)
	}
	out := filepath.Join(dir, "muted.mp4")
	data, err := os.ReadFile(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		t.Fatal(err)
	}
	mutedProbe, err := ProbeMedia(out)
	if err != nil || mutedProbe.MediaType != "video" {
		t.Fatalf("muted probe = %+v (%v)", mutedProbe, err)
	}
	if mutedProbe.HasAudio {
		t.Fatalf("muted video still has an audio track: %+v", mutedProbe)
	}
	if mutedProbe.Width != 64 || mutedProbe.Height != 64 {
		t.Fatalf("muted dimensions = %dx%d", mutedProbe.Width, mutedProbe.Height)
	}
	// The video stream is still decodable after the remux.
	frames, err := Frames(ctx, host, out, FramesOptions{Count: 1, MaxEdge: 32})
	if err != nil || len(frames) != 1 || frames[0].Width == 0 {
		t.Fatalf("frames from muted video = %+v (%v)", frames, err)
	}
	// A video without an audio track is reported instead of silently copied.
	if _, err := Mute(ctx, host, out, MuteOptions{}); err == nil || !strings.Contains(err.Error(), "already silent") {
		t.Fatalf("muting a silent video err = %v", err)
	}
	// Lossless trim keeps the audio stream and yields a shorter clip.
	trimmed, err := Remux(ctx, host, source, RemuxOptions{TrimStart: 0.25, TrimEnd: 0.75})
	if err != nil {
		t.Fatalf("remux trim: %v", err)
	}
	trimPath := filepath.Join(dir, "trimmed.mp4")
	trimData, err := os.ReadFile(trimmed.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(trimPath, trimData, 0o644); err != nil {
		t.Fatal(err)
	}
	trimProbe, err := ProbeMedia(trimPath)
	if err != nil || trimProbe.MediaType != "video" || !trimProbe.HasAudio {
		t.Fatalf("trimmed probe = %+v (%v)", trimProbe, err)
	}
	if trimProbe.Duration == nil || *trimProbe.Duration < 0.3 || *trimProbe.Duration > 0.8 {
		t.Fatalf("trimmed duration = %v, want ~0.5s", trimProbe.Duration)
	}
}
