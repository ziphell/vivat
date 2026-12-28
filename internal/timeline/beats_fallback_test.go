package timeline

import (
	"math"
	"strings"
	"testing"
)

func TestAutocorrelationTempoFallback(t *testing.T) {
	const step = 0.02
	const seconds = 12.0
	levels := make([]float64, int(seconds/step))
	for i := range levels {
		tm := float64(i) * step
		// 150 BPM periodic envelope (period 0.4 s) with gentle energy.
		levels[i] = 0.5 + 0.25*math.Sin(2*math.Pi*tm/0.4)
	}
	bpm, conf, ok := estimateTempoByAutocorrelation(levels, step, 60, 200)
	if !ok || bpm < 145 || bpm > 155 || conf <= 0 {
		t.Fatalf("autocorrelation fallback = bpm %v conf %v ok %v", bpm, conf, ok)
	}
}

func TestAnalyzeBeatsFallbackAndWarning(t *testing.T) {
	// Flat envelope: no onsets, no periodicity → warning instead of silent bpm 0.
	flat := make([]float64, 500)
	for i := range flat {
		flat[i] = 0.4
	}
	out := AnalyzeBeats(flat, BeatAnalyzeOptions{BucketSeconds: 0.02})
	if out.BPM != 0 || len(out.Beats) != 0 || !strings.Contains(out.Warning, "no clear beat") {
		t.Fatalf("flat analysis = %+v", out)
	}

	// Periodic envelope that the helper recognises; AnalyzeBeats should use the
	// fallback when onsets are sparse and return a BPM + grid + warning.
	const step = 0.02
	levels := make([]float64, int(12.0/step))
	for i := range levels {
		tm := float64(i) * step
		levels[i] = 0.5 + 0.25*math.Sin(2*math.Pi*tm/0.4)
	}
	a := AnalyzeBeats(levels, BeatAnalyzeOptions{BucketSeconds: step})
	if a.BPM < 145 || a.BPM > 155 || a.Warning == "" || len(a.Beats) == 0 {
		t.Fatalf("periodic analysis = bpm %v warning %q beats %d", a.BPM, a.Warning, len(a.Beats))
	}
}
