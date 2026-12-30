package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cliTestWAV(seconds float64) []byte {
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

// `vivat asset add` (manual CLI import) probes the file at ingest: the JSON
// asset carries the probed media block and the text output shows its summary.
func TestAssetAddCLIProbesMetadata(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	file := filepath.Join(dir, "tone.wav")
	if err := os.WriteFile(file, cliTestWAV(2), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errb bytes.Buffer
	if code := run([]string{"asset", "add", file, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("asset add --json: %d %s", code, errb.String())
	}
	var payload struct {
		Asset struct {
			ID        string `json:"id"`
			MediaType string `json:"mediaType"`
			Media     *struct {
				DurationSeconds *float64 `json:"durationSeconds"`
				SampleRate      int      `json:"sampleRate"`
				Channels        int      `json:"channels"`
				Container       string   `json:"container"`
			} `json:"media"`
		} `json:"asset"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode add JSON: %v\n%s", err, out.String())
	}
	a := payload.Asset
	if a.ID == "" || a.MediaType != "audio" {
		t.Fatalf("asset = %+v", a)
	}
	if a.Media == nil || a.Media.DurationSeconds == nil || *a.Media.DurationSeconds < 1.99 || *a.Media.DurationSeconds > 2.01 {
		t.Fatalf("asset media = %+v", a.Media)
	}
	if a.Media.SampleRate != 8000 || a.Media.Channels != 1 || a.Media.Container != "wav" {
		t.Fatalf("asset media details = %+v", a.Media)
	}

	// Text output carries the probe summary (a fresh copy to avoid dedup reuse).
	file2 := filepath.Join(dir, "tone2.wav")
	if err := os.WriteFile(file2, cliTestWAV(3), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"asset", "add", file2}, &out, &errb); code != ExitOK {
		t.Fatalf("asset add: %d %s", code, errb.String())
	}
	if got := out.String(); !strings.Contains(got, "3s") || !strings.Contains(got, "8kHz") || !strings.Contains(got, "mono") {
		t.Fatalf("asset add text = %q, want probe summary", got)
	}
}
