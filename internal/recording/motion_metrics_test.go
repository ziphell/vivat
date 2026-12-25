package recording

import (
	"image"
	"image/color"
	"testing"
)

func solidFrame(w, h int, c color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func TestPlanMotionSampleTimesSpreadsWhenCapped(t *testing.T) {
	times, stride := planMotionSampleTimes(0, 30000, 200, 10)
	if stride != 3000 {
		t.Fatalf("stride = %d, want 3000", stride)
	}
	if len(times) != 10 || times[0] != 0 || times[len(times)-1] != 30000 {
		t.Fatalf("times = %v, want 10 samples from 0 to 30000", times)
	}
}

func TestMotionAccumulatorMeasuresHardCut(t *testing.T) {
	acc := newMotionAccumulator()
	red := solidFrame(64, 36, color.RGBA{R: 230, G: 20, B: 20, A: 255})
	blue := solidFrame(64, 36, color.RGBA{R: 20, G: 40, B: 230, A: 255})
	for i := 0; i < 21; i++ {
		frame := red
		if i >= 10 {
			frame = blue
		}
		if err := acc.add(int64(i*200), frame); err != nil {
			t.Fatalf("add frame %d: %v", i, err)
		}
	}
	raw := acc.raw(4000, 5, 200, 0.3, false)
	analysis := ClassifyMotion(raw)
	if analysis.Samples != 21 {
		t.Fatalf("samples = %d, want 21", analysis.Samples)
	}
	if len(analysis.CandidateCuts) == 0 {
		t.Fatalf("expected a cut candidate, got peaks %+v", analysis.Peaks)
	}
	if analysis.CandidateCuts[0].Type != MotionHardCut {
		t.Fatalf("cut candidate type = %s, want hard_cut", analysis.CandidateCuts[0].Type)
	}
	if analysis.CandidateCuts[0].TMs < 1700 || analysis.CandidateCuts[0].TMs > 2300 {
		t.Fatalf("cut candidate at %dms, want around 2000ms", analysis.CandidateCuts[0].TMs)
	}
	if !analysis.CandidateCuts[0].CutCandidate || !analysis.CandidateCuts[0].NeedsVerification {
		t.Fatalf("cut candidate flags = %+v", analysis.CandidateCuts[0])
	}
}
