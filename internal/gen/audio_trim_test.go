package gen

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/timeline"
)

func testWAV(seconds float64) []byte {
	const sr = 44100
	n := int(sr * seconds)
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
		v := int16(math.Round(12000 * math.Sin(2*math.Pi*220*float64(i)/sr)))
		_ = binary.Write(&buf, binary.LittleEndian, v)
	}
	return buf.Bytes()
}

// trimAudioBytes shortens audio longer than the requested duration through the
// local renderer and leaves short audio untouched.
func TestTrimAudioBytesLocal(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	wav := testWAV(3)
	// Requesting 3s or more: no trim.
	if _, _, _, did, err := trimAudioBytes(ctx, wav, "audio/wav", 4); err != nil || did {
		t.Fatalf("short/no-trim result did=%v err=%v", did, err)
	}
	out, mime, original, did, err := trimAudioBytes(ctx, wav, "audio/wav", 1)
	if err != nil {
		t.Skipf("local renderer unavailable: %v", err)
	}
	if !did || mime != "audio/mpeg" || len(out) == 0 || original < 2.9 || original > 3.1 {
		t.Fatalf("trim result did=%v mime=%s bytes=%d original=%v", did, mime, len(out), original)
	}
	path := filepath.Join(t.TempDir(), "trimmed.mp3")
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
	probe := timeline.ProbeFile(path)
	if probe.Duration == nil {
		t.Fatalf("trimmed mp3 not probeable: %s", probe.Message)
	}
	if d := *probe.Duration; d < 0.85 || d > 1.2 {
		t.Fatalf("trimmed duration = %.2fs, want ~1s", d)
	}
}
