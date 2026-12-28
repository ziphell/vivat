package recording

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func writePNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 40, B: 40, A: 255})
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

func writeWAV(t *testing.T, path string, seconds float64) {
	t.Helper()
	const sr = 22050
	n := int(float64(sr) * seconds)
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	binary.Write(&buf, binary.LittleEndian, uint32(36+n*2))
	buf.WriteString("WAVEfmt ")
	binary.Write(&buf, binary.LittleEndian, uint32(16))
	binary.Write(&buf, binary.LittleEndian, uint16(1))
	binary.Write(&buf, binary.LittleEndian, uint16(1))
	binary.Write(&buf, binary.LittleEndian, uint32(sr))
	binary.Write(&buf, binary.LittleEndian, uint32(sr*2))
	binary.Write(&buf, binary.LittleEndian, uint16(2))
	binary.Write(&buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	binary.Write(&buf, binary.LittleEndian, uint32(n*2))
	for i := 0; i < n; i++ {
		// short burst every 0.5s to produce beats
		amp := 0.0
		if (i*2)%sr < 3000 {
			amp = 12000
		}
		binary.Write(&buf, binary.LittleEndian, int16(amp))
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProbeAndImageFramesWithoutBrowser(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	img := filepath.Join(dir, "img.png")
	writePNG(t, img, 64, 32)
	p, err := ProbeMedia(img)
	if err != nil || p.MediaType != "image" || p.Width != 64 || p.Height != 32 {
		t.Fatalf("probe image = %+v (%v)", p, err)
	}
	frames, err := Frames(context.Background(), nil, img, FramesOptions{Save: true})
	if err != nil || len(frames) != 1 || frames[0].Width != 64 || frames[0].Height != 32 {
		t.Fatalf("image frames = %+v (%v)", frames, err)
	}
	sheet, err := Sheet(context.Background(), nil, img, SheetOptions{Save: true})
	if err != nil || sheet.Asset.ID == "" {
		t.Fatalf("image sheet = %+v (%v)", sheet, err)
	}
	// stored asset can be referenced again
	if _, err := ProbeMedia("asset:" + frames[0].Asset.ID); err != nil {
		t.Fatalf("probe stored image asset: %v", err)
	}
}

func TestVideoFramesAudioAndBeats(t *testing.T) {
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
	// Build a tiny source video (still image + tone) through the existing
	// export pipeline, then exercise recording on the resulting MP4.
	doc := &timeline.Document{
		Width: 64, Height: 64, FPS: 15, Revision: 1,
		Tracks: []timeline.Track{
			{ID: "v", Kind: "video", Clips: []timeline.Clip{{ID: "c1", Src: img, At: 0, For: 1}}},
			{ID: "a", Kind: "audio", Clips: []timeline.Clip{{ID: "a1", Src: wav, At: 0, For: 1}}},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	exp, err := timeline.Export(ctx, host, timeline.ExportOptions{Doc: doc, DocumentPath: filepath.Join(dir, "index.tlml.html"), Container: "mp4", Quality: "low", Timeout: 90 * time.Second})
	if err != nil {
		t.Fatalf("prepare test video: %v", err)
	}
	mp4 := filepath.Join(dir, "source.mp4")
	if err := os.WriteFile(mp4, exp.Data, 0o644); err != nil {
		t.Fatal(err)
	}
	probe, err := ProbeMedia(mp4)
	if err != nil || probe.MediaType != "video" || probe.Duration == nil || *probe.Duration <= 0 || !probe.HasAudio {
		t.Fatalf("probe video = %+v (%v)", probe, err)
	}
	frames, err := Frames(ctx, host, mp4, FramesOptions{Count: 3, MaxEdge: 48, Save: true})
	if err != nil || len(frames) != 3 {
		t.Fatalf("video frames = %d %+v (%v)", len(frames), frames, err)
	}
	for _, f := range frames {
		if f.Asset.MediaType != "image" || f.Asset.Size == 0 || f.Width > 48 {
			t.Fatalf("frame = %+v", f)
		}
	}
	sheet, err := Sheet(ctx, host, mp4, SheetOptions{Every: 0.5, Columns: 2, TileWidth: 48, Save: true})
	// The exported 1s clip may land on exactly 1.0s or one frame longer
	// depending on the encoder, so the 0.5s grid yields 2 or 3 tiles.
	if err != nil || sheet.Asset.MediaType != "image" || len(sheet.Times) < 2 || sheet.Times[0] != 0 {
		t.Fatalf("sheet = %+v (%v)", sheet, err)
	}
	audio, err := AudioWithOptions(ctx, host, mp4, AudioOptions{Save: true})
	if err != nil || audio.Asset.Mime != "audio/mpeg" || audio.Bytes < 100 {
		t.Fatalf("audio = %+v (%v)", audio, err)
	}
	beats, err := Beats(ctx, host, wav, 0.02, 0.5)
	if err != nil || beats.Duration <= 0 || !beats.HasAudio {
		t.Fatalf("beats wav = %+v (%v)", beats, err)
	}
	loud, err := Loudness(ctx, host, wav, timeline.LoudnessOptions{})
	if err != nil || loud.Loudness == nil || loud.Loudness.IntegratedLufs == nil || loud.Loudness.TruePeakDbtp == nil {
		t.Fatalf("loudness wav = %+v (%v)", loud, err)
	}
	if *loud.Loudness.TruePeakDbtp > 1 {
		t.Fatalf("loudness true peak = %v dBTP", *loud.Loudness.TruePeakDbtp)
	}
	// first/last only
	ends, err := Frames(ctx, host, mp4, FramesOptions{First: true, Last: true, MaxEdge: 48})
	if err != nil || len(ends) != 2 || ends[0].At != 0 || ends[1].At <= 0.5 {
		t.Fatalf("first/last frames = %+v (%v)", ends, err)
	}
	// timeline fps + include ends
	tl, err := Frames(ctx, host, mp4, FramesOptions{FPS: 4, Sampling: SamplingTimeline, IncludeEnds: true, MaxEdge: 48})
	if err != nil || len(tl) < 3 || len(tl) > 5 {
		t.Fatalf("timeline fps frames = %d (%v)", len(tl), err)
	}
	// static source: explicit changes keeps only the first frame (no fallback)
	ch, err := Frames(ctx, host, mp4, FramesOptions{Count: 3, Sampling: SamplingChanges, MaxEdge: 48})
	if err != nil || len(ch) != 1 {
		t.Fatalf("changes static frames = %d (%v)", len(ch), err)
	}
	// auto under 60s falls back to timeline coverage
	auto, err := Frames(ctx, host, mp4, FramesOptions{Count: 3, Sampling: SamplingAuto, MaxEdge: 48})
	if err != nil || len(auto) != 3 {
		t.Fatalf("auto short frames = %d (%v)", len(auto), err)
	}
	// windowed audio extraction (cut from 0)
	win, err := AudioWithOptions(ctx, host, mp4, AudioOptions{From: 0.2, To: 0.7})
	if err != nil || win.From != 0.2 || win.To != 0.7 || win.Duration < 0.3 || win.Duration > 0.7 || win.Bytes < 100 {
		t.Fatalf("window audio = %+v (%v)", win, err)
	}
	// audio asset can be probed as audio
	ap, err := ProbeMedia("asset:" + audio.Asset.ID)
	if err != nil || ap.MediaType != "audio" {
		t.Fatalf("probe audio asset = %+v (%v)", ap, err)
	}
}

func TestShortClipFirstLastAndTail(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	capture := func(at float64) (Frame, error) { return Frame{At: at}, nil }
	clamp := func(v float64) float64 { return v }
	// --first --last on a clip shorter than 0.5s must keep both ends.
	frames, err := sampleFrameSet(context.Background(), FramesOptions{First: true, Last: true}, 0.4, 0, 0.4, 0.35, clamp, capture, nil)
	if err != nil || len(frames) != 2 || frames[0].At != 0 || frames[1].At != 0.35 {
		t.Fatalf("first/last short clip = %+v (%v)", frames, err)
	}
	// IncludeEnds must not accept a frame near the end (but >5ms away) as the tail.
	frames, err = ensureEnds(context.Background(), []Frame{{At: 0.2}}, capture, 0, 0.35, 2, clamp)
	if err != nil || len(frames) != 2 || frames[0].At != 0 || frames[1].At != 0.35 {
		t.Fatalf("ensureEnds short clip = %+v (%v)", frames, err)
	}
}

func TestImageFramesScratchMode(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	img := filepath.Join(dir, "shot.png")
	writePNG(t, img, 32, 24)
	frames, err := Frames(context.Background(), nil, img, FramesOptions{})
	if err != nil || len(frames) != 1 {
		t.Fatalf("scratch image frames = %+v (%v)", frames, err)
	}
	fr := frames[0]
	if fr.Asset.ID != "" || fr.Path != img || fr.Width != 32 || fr.Height != 24 {
		t.Fatalf("scratch frame = %+v", fr)
	}
	raw, _ := json.Marshal(fr)
	if strings.Contains(string(raw), `"asset"`) || !strings.Contains(string(raw), `"path"`) {
		t.Fatalf("scratch frame json should omit asset: %s", raw)
	}
	// nothing was added to the asset library
	list, err := assets.NewStore(config.Home()).List()
	if err != nil || len(list) != 0 {
		t.Fatalf("scratch frames must not create assets: %d (%v)", len(list), err)
	}
	// explicit Save stores the asset
	saved, err := Frames(context.Background(), nil, img, FramesOptions{Save: true})
	if err != nil || len(saved) != 1 || saved[0].Asset.ID == "" {
		t.Fatalf("saved frame = %+v (%v)", saved, err)
	}
	raw, _ = json.Marshal(saved[0])
	if !strings.Contains(string(raw), `"asset"`) {
		t.Fatalf("saved frame json should include asset: %s", raw)
	}
}

// Sheet with a file path (--out sheet.png) writes exactly that file instead of
// creating a directory named sheet.png/sheet.png.
func TestSheetOutFileIsAFile(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	img := filepath.Join(dir, "frame.png")
	writePNG(t, img, 64, 64)
	doc := &timeline.Document{
		Width: 64, Height: 64, FPS: 15, Revision: 1,
		Tracks: []timeline.Track{{ID: "v", Kind: "video", Clips: []timeline.Clip{{ID: "c1", Src: img, At: 0, For: 1}}}},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	exp, err := timeline.Export(ctx, host, timeline.ExportOptions{Doc: doc, DocumentPath: filepath.Join(dir, "index.tlml.html"), Container: "mp4", Quality: "low", Timeout: 90 * time.Second})
	if err != nil {
		t.Fatalf("prepare test video: %v", err)
	}
	video := filepath.Join(dir, "src.mp4")
	if err := os.WriteFile(video, exp.Data, 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "sheets", "sheet.png")
	res, err := Sheet(ctx, host, video, SheetOptions{Every: 0.5, Columns: 2, TileWidth: 64, OutFile: out})
	if err != nil {
		t.Fatalf("sheet: %v", err)
	}
	if res.Path != out {
		t.Fatalf("sheet path = %q, want %q", res.Path, out)
	}
	if info, serr := os.Stat(out); serr != nil || info.IsDir() {
		t.Fatalf("sheet output not a file: %v", serr)
	}
}
