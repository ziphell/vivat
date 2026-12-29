package recording

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
)

func testProbeWAV(seconds float64) []byte {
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

func TestProbeMediaUsesAssetMetadata(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	asset, err := assets.NewStore(home).PutBytes(testProbeWAV(1), "audio/wav", assets.Source{Kind: "upload"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := ProbeMedia("asset:" + asset.ID)
	if err != nil {
		t.Fatalf("probe asset: %v", err)
	}
	if p.Duration == nil || *p.Duration < 0.99 || *p.Duration > 1.01 || !p.HasAudio || p.MediaType != "audio" {
		t.Fatalf("probe = %+v", p)
	}
}
