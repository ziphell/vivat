package timeline

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
)

// writeToneWAV writes a 16-bit mono PCM WAV with short loud bursts every
// beatSeconds (a metronome) on a quiet noise floor.
func writeToneWAV(t *testing.T, path string, seconds, sampleRate float64, beatSeconds float64) {
	t.Helper()
	n := int(seconds * sampleRate)
	pcm := make([]int16, n)
	for i := 0; i < n; i++ {
		tm := float64(i) / sampleRate
		amp := 0.0005
		if beatSeconds > 0 {
			phase := math.Mod(tm, beatSeconds)
			if phase < 0.2 {
				amp = 0.9 * math.Exp(-phase*25) // sharp attack that decays like a real hit
			}
		}
		pcm[i] = int16(amp * 32767 * math.Sin(2*math.Pi*880*tm))
	}
	var buf bytes.Buffer
	dataSize := uint32(len(pcm) * 2)
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1)) // PCM
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1)) // mono
	_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate*2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, dataSize)
	_ = binary.Write(&buf, binary.LittleEndian, pcm)
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProbeWAVAndUnknown(t *testing.T) {
	dir := t.TempDir()
	wav := filepath.Join(dir, "tone.wav")
	writeToneWAV(t, wav, 2.0, 44100, 0)
	info := ProbeFile(wav)
	if info.Duration == nil || math.Abs(*info.Duration-2.0) > 0.01 {
		t.Fatalf("wav info = %+v", info)
	}
	if !info.HasAudio || info.Codec != "pcm" || info.Message != "" {
		t.Fatalf("wav info = %+v", info)
	}
	junk := filepath.Join(dir, "junk.bin")
	if err := os.WriteFile(junk, []byte("not media at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	bad := ProbeFile(junk)
	if bad.Duration != nil || bad.Message == "" {
		t.Fatalf("junk info = %+v", bad)
	}
	if missing := ProbeFile(filepath.Join(dir, "nope.mp4")); missing.Duration != nil || missing.Message == "" {
		t.Fatalf("missing info = %+v", missing)
	}
}

func mp4BoxBytes(typ string, payload []byte) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.BigEndian, uint32(8+len(payload)))
	b.WriteString(typ)
	b.Write(payload)
	return b.Bytes()
}

func TestProbeMP4(t *testing.T) {
	// ftyp + moov(mvhd, trak(tkhd, mdia(mdhd, hdlr, minf(stbl(stsd, stts)))))
	mvhd := make([]byte, 100)
	binary.BigEndian.PutUint32(mvhd[12:16], 1000) // timescale
	binary.BigEndian.PutUint32(mvhd[16:20], 5000) // duration (5s)
	tkhd := make([]byte, 84)
	binary.BigEndian.PutUint32(tkhd[len(tkhd)-8:len(tkhd)-4], 1920<<16)
	binary.BigEndian.PutUint32(tkhd[len(tkhd)-4:], 1080<<16)
	mdhd := make([]byte, 20)
	binary.BigEndian.PutUint32(mdhd[12:16], 90000)
	binary.BigEndian.PutUint32(mdhd[16:20], 450000)
	hdlr := make([]byte, 24)
	copy(hdlr[8:12], "vide")
	stsdEntry := make([]byte, 96)
	copy(stsdEntry[4:8], "avc1")
	binary.BigEndian.PutUint16(stsdEntry[32:34], 1920)
	binary.BigEndian.PutUint16(stsdEntry[34:36], 1080)
	stsdPayload := make([]byte, 8)
	binary.BigEndian.PutUint32(stsdPayload[4:8], 1)
	stsdPayload = append(stsdPayload, stsdEntry...)
	sttsPayload := make([]byte, 16)
	binary.BigEndian.PutUint32(sttsPayload[4:8], 1)
	binary.BigEndian.PutUint32(sttsPayload[8:12], 150)   // samples
	binary.BigEndian.PutUint32(sttsPayload[12:16], 3000) // delta @90k -> 30fps
	var stbl bytes.Buffer
	stbl.Write(mp4BoxBytes("stsd", stsdPayload))
	stbl.Write(mp4BoxBytes("stts", sttsPayload))
	var minf bytes.Buffer
	minf.Write(mp4BoxBytes("stbl", stbl.Bytes()))
	var mdia bytes.Buffer
	mdia.Write(mp4BoxBytes("mdhd", mdhd))
	mdia.Write(mp4BoxBytes("hdlr", hdlr))
	mdia.Write(mp4BoxBytes("minf", minf.Bytes()))
	var trak bytes.Buffer
	trak.Write(mp4BoxBytes("tkhd", tkhd))
	trak.Write(mp4BoxBytes("mdia", mdia.Bytes()))
	var moov bytes.Buffer
	moov.Write(mp4BoxBytes("mvhd", mvhd))
	moov.Write(mp4BoxBytes("trak", trak.Bytes()))
	var file bytes.Buffer
	file.Write(mp4BoxBytes("ftyp", []byte("isom\x00\x00\x02\x00isomiso2")))
	file.Write(mp4BoxBytes("moov", moov.Bytes()))
	path := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(path, file.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	info := ProbeFile(path)
	if info.Message != "" || info.Duration == nil {
		t.Fatalf("mp4 info = %+v", info)
	}
	if math.Abs(*info.Duration-5) > 0.01 || info.Width != 1920 || info.Height != 1080 || info.FPS != 30 || info.FrameCount != 150 || info.Codec != "avc" || info.HasAudio {
		t.Fatalf("mp4 info = %+v", info)
	}
}

func TestBeatAnalysisAndArrangement(t *testing.T) {
	// 20 s at 100 Hz envelope with a sharp burst every 0.5 s (120 BPM).
	const step = 0.01
	const seconds = 20.0
	levels := make([]float64, int(seconds/step))
	for i := range levels {
		tm := float64(i) * step
		phase := math.Mod(tm, 0.5)
		switch {
		case phase < 0.05:
			levels[i] = 0.9
		case phase < 0.12:
			levels[i] = 0.05
		default:
			levels[i] = 0.002
		}
	}
	a := AnalyzeBeats(levels, BeatAnalyzeOptions{BucketSeconds: step})
	if a.BPM < 118 || a.BPM > 122 {
		t.Fatalf("bpm = %v (want ~120), onsets=%d beats=%d", a.BPM, len(a.Onsets), len(a.Beats))
	}
	if len(a.Onsets) < 30 || len(a.Beats) < 30 || len(a.Downbeats) < 5 {
		t.Fatalf("counts: onsets=%d beats=%d downbeats=%d", len(a.Onsets), len(a.Beats), len(a.Downbeats))
	}
	if a.Confidence <= 0.5 || a.Duration != seconds {
		t.Fatalf("confidence=%v duration=%v", a.Confidence, a.Duration)
	}
	// cut points: beats (dense), downbeats (bars), segments (every 4)
	beatsCuts := CutPointsFromBeats(a, "beats", 0.5, 4, 0)
	downCuts := CutPointsFromBeats(a, "downbeats", 0.5, 4, 0)
	segCuts := CutPointsFromBeats(a, "segments", 0.5, 4, 0)
	if !(len(beatsCuts) > len(segCuts) && len(segCuts) >= len(downCuts) && len(downCuts) >= 5) {
		t.Fatalf("cut counts: beats=%d segments=%d downbeats=%d", len(beatsCuts), len(segCuts), len(downCuts))
	}
	if beatsCuts[0] != 0 {
		t.Fatalf("first cut must be the start: %v", beatsCuts[0])
	}
	// mapping to a clip at 2x speed
	mapped := ClipBeatsOf(10, 0, 5, 2, a)
	for _, b := range mapped.Beats {
		if b.Time < 10-1e-6 || b.Time > 15+1e-6 {
			t.Fatalf("mapped beat outside clip: %+v", b)
		}
	}
	if len(mapped.Beats) == 0 {
		t.Fatalf("no mapped beats: %+v", mapped)
	}
	if got := ClipSpeed(&Clip{Speed: 2}); got != 2 {
		t.Fatalf("ClipSpeed = %v", got)
	}

	// arrangement: three cut points 0, 0.2 (too close, dropped), 3.0 → two clips
	plan := ArrangeOnCutPoints(ArrangeOptions{
		CutPoints:       []float64{0, 0.2, 3.0, 13.0},
		Sources:         []ArrangeSource{{Src: "a.mp4", Duration: 4}, {Src: "b.mp4", Duration: 2}},
		MinClipDuration: 0.5, MaxClipDuration: 10,
	})
	if len(plan.Clips) != 2 || plan.Skipped != 1 || plan.Shortened != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.Clips[0].Start != 0 || plan.Clips[0].Duration != 3 || plan.Clips[0].Src != "a.mp4" {
		t.Fatalf("clip 0 = %+v", plan.Clips[0])
	}
	// the 10s gap has no source that long: the longest source (4s) is used and shortened
	if plan.Clips[1].Start != 3 || plan.Clips[1].Duration != 4 || plan.Clips[1].Src != "a.mp4" {
		t.Fatalf("clip 1 = %+v", plan.Clips[1])
	}
}

func TestDuckingEnvelope(t *testing.T) {
	const step = 0.02
	peaks := make([]float64, 300) // 6s
	// quiet for 1 s, loud (speech) from 1..3 s, quiet after
	for i := range peaks {
		tm := float64(i) * step
		if tm >= 1.0 && tm < 3.0 {
			peaks[i] = 0.5
		} else {
			peaks[i] = 0.001
		}
	}
	settings := DuckingPresets["moderate"]
	points := DuckingEnvelope(peaks, step, 6.0, settings)
	if len(points) < 4 {
		t.Fatalf("points = %+v", points)
	}
	if points[0].Time != 0 || points[0].Value != 1 {
		t.Fatalf("first point = %+v", points[0])
	}
	lowest := 1.0
	for _, p := range points {
		if p.Value < lowest {
			lowest = p.Value
		}
	}
	if lowest > 0.6 || lowest < 0.3 {
		t.Fatalf("ducked gain = %v (want near 0.4)", lowest)
	}
	last := points[len(points)-1]
	if last.Time != 6.0 || last.Value != 1 {
		t.Fatalf("release point = %+v", last)
	}
}

func TestAudioLevelsViaChromium(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	wav := filepath.Join(t.TempDir(), "beat.wav")
	writeToneWAV(t, wav, 6.0, 44100, 0.5) // 120 BPM bursts
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	levels, err := AudioLevels(ctx, host, wav, 0.01)
	if err != nil {
		t.Skipf("WebAudio decode unavailable: %v", err)
	}
	if math.Abs(levels.Duration-6.0) > 0.05 || len(levels.RMS) < 500 {
		t.Fatalf("levels = duration %v, %d buckets", levels.Duration, len(levels.RMS))
	}
	peak := 0.0
	for _, v := range levels.RMS {
		if v > peak {
			peak = v
		}
	}
	if peak < 0.2 {
		t.Fatalf("peak rms = %v (want loud bursts)", peak)
	}
	analysis := AnalyzeBeats(levels.RMS, BeatAnalyzeOptions{BucketSeconds: levels.BucketSeconds})
	if analysis.BPM < 110 || analysis.BPM > 130 {
		t.Fatalf("detected bpm = %v (want ~120)", analysis.BPM)
	}
}
