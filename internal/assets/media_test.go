package assets

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"strings"
	"testing"
)

func testWAV(seconds float64) []byte {
	const sampleRate = 8000
	n := int(seconds * sampleRate)
	var buf bytes.Buffer
	dataSize := uint32(n * 2)
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate*2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, dataSize)
	_ = binary.Write(&buf, binary.LittleEndian, make([]byte, n*2))
	return buf.Bytes()
}

func TestAssetMediaMetadataPersistedAtIngest(t *testing.T) {
	store := &Store{Root: t.TempDir()}

	audio, err := store.PutBytes(testWAV(1), "audio/wav", Source{Kind: "upload"})
	if err != nil {
		t.Fatalf("put wav: %v", err)
	}
	if audio.Media == nil || audio.Media.DurationSeconds == nil || *audio.Media.DurationSeconds < 0.99 || *audio.Media.DurationSeconds > 1.01 {
		t.Fatalf("audio media = %+v", audio.Media)
	}
	if audio.Media.HasAudio == nil || !*audio.Media.HasAudio {
		t.Fatalf("audio hasAudio = %+v", audio.Media.HasAudio)
	}
	if audio.Media.SampleRate != 8000 || audio.Media.Channels != 1 || audio.Media.BitDepth != 16 || audio.Media.Container != "wav" {
		t.Fatalf("audio details = sampleRate %d channels %d bitDepth %d container %q", audio.Media.SampleRate, audio.Media.Channels, audio.Media.BitDepth, audio.Media.Container)
	}

	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 4, 5))); err != nil {
		t.Fatal(err)
	}
	img, err := store.PutBytes(pngBuf.Bytes(), "image/png", Source{Kind: "upload"})
	if err != nil {
		t.Fatalf("put png: %v", err)
	}
	if img.Media == nil || img.Media.Width != 4 || img.Media.Height != 5 || img.Media.Codec != "png" {
		t.Fatalf("image media = %+v", img.Media)
	}
	if img.Media.AspectRatio < 0.799 || img.Media.AspectRatio > 0.801 {
		t.Fatalf("image aspect ratio = %v, want 0.8", img.Media.AspectRatio)
	}
	if img.Media.HasAlpha == nil || !*img.Media.HasAlpha || img.Media.Container != "png" {
		t.Fatalf("image alpha/container = %+v", img.Media)
	}

	// Persisted JSON on disk carries the media block.
	raw, err := os.ReadFile(store.metaPath(audio.ID))
	if err != nil {
		t.Fatal(err)
	}
	var decoded Asset
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded.Media == nil || decoded.Media.DurationSeconds == nil {
		t.Fatalf("persisted meta = %s", raw)
	}

	// Deduplicated put returns the same record with media intact.
	again, err := store.PutBytes(testWAV(1), "audio/wav", Source{Kind: "upload"})
	if err != nil || again.ID != audio.ID || again.Media == nil || again.Media.DurationSeconds == nil {
		t.Fatalf("dedup asset = %+v err=%v", again, err)
	}
}

func TestAssetMediaLazyBackfillForOldMeta(t *testing.T) {
	store := &Store{Root: t.TempDir()}
	audio, err := store.PutBytes(testWAV(2), "audio/wav", Source{Kind: "upload"})
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an older asset record without media metadata.
	old := audio
	old.Media = nil
	if err := store.writeMeta(old); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get(audio.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Media == nil || got.Media.DurationSeconds == nil || *got.Media.DurationSeconds < 1.99 || *got.Media.DurationSeconds > 2.01 {
		t.Fatalf("backfilled media = %+v", got.Media)
	}
	// Backfilled metadata is persisted so subsequent reads do not re-probe.
	raw, _ := os.ReadFile(store.metaPath(audio.ID))
	var persisted Asset
	if err := json.Unmarshal(raw, &persisted); err != nil || persisted.Media == nil {
		t.Fatalf("backfill was not persisted: %s", raw)
	}
}

func TestAssetWebPHeaderDimensions(t *testing.T) {
	store := &Store{Root: t.TempDir()}
	head := make([]byte, 30)
	copy(head[0:4], "RIFF")
	copy(head[8:12], "WEBP")
	copy(head[12:16], "VP8X")
	// canvas width-1 = 99, height-1 = 49
	head[24], head[25], head[26] = 99, 0, 0
	head[27], head[28], head[29] = 49, 0, 0
	asset, err := store.PutBytes(head, "image/webp", Source{Kind: "render"})
	if err != nil {
		t.Fatal(err)
	}
	if asset.Media == nil || asset.Media.Width != 100 || asset.Media.Height != 50 || asset.Media.Codec != "webp" {
		t.Fatalf("webp media = %+v", asset.Media)
	}
}

func jpegWithOrientation(t *testing.T, w, h int, orientation uint16) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	// APP1 EXIF segment with a single orientation tag (little-endian TIFF).
	var tiff bytes.Buffer
	tiff.WriteString("II")
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(42))
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(8))
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(1)) // IFD entries
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(0x0112))
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(3)) // SHORT
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(1))
	_ = binary.Write(&tiff, binary.LittleEndian, orientation)
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(0))
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(0))
	seg := bytes.NewBuffer(nil)
	seg.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(seg, binary.BigEndian, uint16(2+6+tiff.Len()))
	seg.Write([]byte{'E', 'x', 'i', 'f', 0, 0})
	seg.Write(tiff.Bytes())
	out := append([]byte{}, raw[:2]...)
	out = append(out, seg.Bytes()...)
	out = append(out, raw[2:]...)
	return out
}

func TestAssetImageEXIFOrientationSwapsDimensions(t *testing.T) {
	store := &Store{Root: t.TempDir()}
	asset, err := store.PutBytes(jpegWithOrientation(t, 4, 8, 6), "image/jpeg", Source{Kind: "upload"})
	if err != nil {
		t.Fatal(err)
	}
	m := asset.Media
	if m == nil || m.Orientation == nil || *m.Orientation != 6 {
		t.Fatalf("orientation = %+v", m)
	}
	if m.Width != 8 || m.Height != 4 || m.AspectRatio != 2 {
		t.Fatalf("oriented dimensions = %dx%d ratio %.3f, want 8x4 ratio 2", m.Width, m.Height, m.AspectRatio)
	}
}

func TestAssetIngestSniffsGenericMimeThenProbes(t *testing.T) {
	store := &Store{Root: t.TempDir()}

	// A download with no useful Content-Type still lands as audio and gets
	// probed (previously the generic MIME became mediaType "other" and probe
	// was skipped).
	audio, err := store.PutBytes(testWAV(1.5), "application/octet-stream", Source{Kind: "generate"})
	if err != nil {
		t.Fatalf("put wav: %v", err)
	}
	if audio.Mime != "audio/wav" || audio.MediaType != "audio" {
		t.Fatalf("mime/type = %q/%q, want audio/wav audio", audio.Mime, audio.MediaType)
	}
	if audio.Media == nil || audio.Media.DurationSeconds == nil || *audio.Media.DurationSeconds < 1.49 || *audio.Media.DurationSeconds > 1.51 {
		t.Fatalf("probed media = %+v", audio.Media)
	}
	if got := audio.Media.Summary(); got == "" || !strings.Contains(got, "1.5s") || !strings.Contains(got, "8kHz") || !strings.Contains(got, "mono") {
		t.Fatalf("summary = %q", got)
	}

	// Empty declared MIME is sniffed the same way.
	empty, err := store.PutBytes(testWAV(1), "", Source{Kind: "generate"})
	if err != nil {
		t.Fatalf("put empty mime: %v", err)
	}
	if empty.Mime != "audio/wav" || empty.Media == nil {
		t.Fatalf("empty-mime asset = %q media=%+v", empty.Mime, empty.Media)
	}
}
