package recording

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

const motionTestDT = int64(167)

type motionTestEvent struct {
	fromMs, toMs int64
	values       map[string]float64
}

func motionTestSeries(events []motionTestEvent, brightness func(int64) float64) RawMotionAnalysis {
	const durationMs = int64(30_667)
	var samples []MotionSample
	var steps []MotionStep
	for t := int64(0); t <= durationMs; t += motionTestDT {
		b := 0.5
		if brightness != nil {
			b = brightness(t)
		}
		samples = append(samples, MotionSample{TMs: t, Brightness: b})
		if t >= motionTestDT {
			step := MotionStep{
				FromMs: t - motionTestDT, ToMs: t, DTms: motionTestDT,
				Mad: 0.006, Hist: 0.012, SSim: 0.985, Aligned: 0.92,
			}
			for _, event := range events {
				if t > event.fromMs && t <= event.toMs {
					if v, ok := event.values["mad"]; ok {
						step.Mad = v
					}
					if v, ok := event.values["hist"]; ok {
						step.Hist = v
					}
					if v, ok := event.values["ssim"]; ok {
						step.SSim = v
					}
					if v, ok := event.values["aligned"]; ok {
						step.Aligned = v
					}
				}
			}
			steps = append(steps, step)
		}
	}
	return RawMotionAnalysis{
		DurationMs: durationMs, RequestedFPS: 6, SampleFPS: 6,
		Threshold: MotionDefaultThreshold, Samples: samples, Steps: steps,
	}
}

func classicClipRaw() RawMotionAnalysis {
	return motionTestSeries([]motionTestEvent{
		{fromMs: 5_000, toMs: 5_500, values: map[string]float64{"mad": 0.1, "hist": 0.22, "ssim": 0.65, "aligned": 0.85}},
		{fromMs: 11_700, toMs: 12_367, values: map[string]float64{"mad": 0.26, "hist": 0.08, "ssim": 0.62, "aligned": 0.45}},
	}, nil)
}

func TestClassifyMotionOneTransitionAndFastMoveNotCut(t *testing.T) {
	raw := classicClipRaw()
	if len(raw.Steps) < 100 {
		t.Fatalf("steps = %d", len(raw.Steps))
	}
	analysis := ClassifyMotion(raw)
	if !strings.Contains(analysis.Note, "not final cut verdicts") {
		t.Fatalf("note = %q", analysis.Note)
	}
	if len(analysis.CandidateCuts) != 1 {
		t.Fatalf("candidateCuts = %+v", analysis.CandidateCuts)
	}
	cut := analysis.CandidateCuts[0]
	if cut.Type != MotionTransition {
		t.Fatalf("cut candidate type = %s (%+v)", cut.Type, cut)
	}
	if !cut.CutCandidate || !cut.NeedsVerification {
		t.Fatalf("cut candidate flags = %+v", cut)
	}
	if cut.TMs != cut.PeakMs || cut.PeakMs < cut.WindowMs[0] || cut.PeakMs > cut.WindowMs[1] {
		t.Fatalf("peak = %+v", cut)
	}
	if cut.SuggestedFollowUp.FPS != 10 || cut.SuggestedFollowUp.Frames != 12 ||
		cut.SuggestedFollowUp.FromMs > cut.PeakMs || cut.SuggestedFollowUp.ToMs < cut.PeakMs {
		t.Fatalf("followUp = %+v", cut.SuggestedFollowUp)
	}
	if cut.TMs < 4900 || cut.TMs > 5600 {
		t.Fatalf("cut tMs = %d", cut.TMs)
	}
	if cut.WindowMs[0] < 4800 || cut.WindowMs[0] > 5100 || cut.WindowMs[1] < 5200 || cut.WindowMs[1] > 5600 {
		t.Fatalf("cut window = %v", cut.WindowMs)
	}
	var motion *MotionEvent
	for i := range analysis.Peaks {
		if analysis.Peaks[i].Type == MotionFastCameraMove {
			motion = &analysis.Peaks[i]
		}
	}
	if motion == nil {
		t.Fatalf("peaks = %+v", analysis.Peaks)
	}
	if motion.CutCandidate || !motion.NeedsVerification || motion.TMs < 11700 || motion.TMs > 12300 {
		t.Fatalf("motion = %+v", *motion)
	}
	if len(analysis.Peaks) != 2 {
		t.Fatalf("peaks = %+v", analysis.Peaks)
	}
	candidates, followUps := CandidatesForUnderstand(analysis, 12)
	if len(candidates) != 2 || len(followUps) != 2 || followUps[0].FPS != 10 || followUps[0].Frames != 12 {
		t.Fatalf("candidates=%+v followUps=%+v", candidates, followUps)
	}
	prompt := DescribeMotionForPrompt(analysis)
	if !strings.Contains(prompt, "transition, cut candidate") || !strings.Contains(prompt, "fast_camera_move, motion candidate") {
		t.Fatalf("prompt = %s", prompt)
	}
	facts := SummarizeMotionFacts(analysis)
	if !strings.Contains(facts, "transition candidate at") || !strings.Contains(facts, "verify with frames") {
		t.Fatalf("facts = %s", facts)
	}
}

func TestClassifyMotionContinuousMotionDoesNotBecomeGiantTransition(t *testing.T) {
	raw := motionTestSeries([]motionTestEvent{
		{fromMs: 200, toMs: 15_000, values: map[string]float64{"mad": 0.05, "hist": 0.06, "ssim": 0.88, "aligned": 0.82}},
		{fromMs: 5_000, toMs: 5_500, values: map[string]float64{"mad": 0.12, "hist": 0.35, "ssim": 0.55, "aligned": 0.85}},
		// Fast dolly through a doorway: colour/lighting shift a lot and SSIM drops, but the frames
		// still align under one pan/zoom (low aligned).
		{fromMs: 11_700, toMs: 12_367, values: map[string]float64{"mad": 0.32, "hist": 0.4, "ssim": 0.2, "aligned": 0.28}},
	}, nil)

	analysis := ClassifyMotion(raw)
	if len(analysis.CandidateCuts) != 1 {
		t.Fatalf("candidateCuts = %+v", analysis.CandidateCuts)
	}
	cut := analysis.CandidateCuts[0]
	if cut.Type != MotionTransition || cut.TMs < 4900 || cut.TMs > 5600 {
		t.Fatalf("cut candidate = %+v", cut)
	}
	if cut.WindowMs[1]-cut.WindowMs[0] > 1500 {
		t.Fatalf("cut window too wide = %v", cut.WindowMs)
	}
	var motion *MotionEvent
	for i := range analysis.Peaks {
		if analysis.Peaks[i].Type == MotionFastCameraMove {
			motion = &analysis.Peaks[i]
		}
	}
	if motion == nil || motion.CutCandidate || motion.TMs < 11700 || motion.TMs > 12300 {
		t.Fatalf("motion peaks = %+v", analysis.Peaks)
	}
}

func TestClassifyMotionReportedDoorwaySignatureStaysMotion(t *testing.T) {
	// Real signature from the 11.7s doorway move: high hist, SSIM 0.249, aligned 0.612.
	raw := motionTestSeries([]motionTestEvent{
		{fromMs: 11_700, toMs: 12_367, values: map[string]float64{"mad": 0.195, "hist": 0.502, "ssim": 0.249, "aligned": 0.612}},
	}, nil)
	analysis := ClassifyMotion(raw)
	if len(analysis.CandidateCuts) != 0 {
		t.Fatalf("candidateCuts = %+v", analysis.CandidateCuts)
	}
	var motion *MotionEvent
	for i := range analysis.Peaks {
		if analysis.Peaks[i].Type == MotionFastCameraMove {
			motion = &analysis.Peaks[i]
		}
	}
	if motion == nil || motion.CutCandidate {
		t.Fatalf("peaks = %+v", analysis.Peaks)
	}
}

func TestClassifyMotionLongSlowDriftIsNotCutCandidate(t *testing.T) {
	// 9 steps × hist 0.046 accumulates to ~0.41, which the old cumulative sum treated as a scene
	// change. The mean/peak gate must leave it as motion, not a cut candidate.
	raw := motionTestSeries([]motionTestEvent{
		{fromMs: 2_400, toMs: 3_900, values: map[string]float64{"mad": 0.12, "hist": 0.046, "ssim": 0.4, "aligned": 0.85}},
	}, nil)
	analysis := ClassifyMotion(raw)
	if len(analysis.CandidateCuts) != 0 {
		t.Fatalf("candidateCuts = %+v", analysis.CandidateCuts)
	}
	foundMotion := false
	for _, peak := range analysis.Peaks {
		if peak.Type == MotionFastCameraMove {
			foundMotion = true
		}
	}
	if !foundMotion {
		t.Fatalf("peaks = %+v", analysis.Peaks)
	}
}

func TestClassifyMotionHardCutFlashAndStill(t *testing.T) {
	hard := ClassifyMotion(motionTestSeries([]motionTestEvent{
		{fromMs: 7000 - motionTestDT, toMs: 7000, values: map[string]float64{"mad": 0.22, "hist": 0.45, "ssim": 0.4, "aligned": 0.9}},
	}, nil))
	if len(hard.CandidateCuts) != 1 || hard.CandidateCuts[0].Type != MotionHardCut {
		t.Fatalf("hard cut candidate = %+v", hard.CandidateCuts)
	}
	if hard.CandidateCuts[0].WindowMs[1]-hard.CandidateCuts[0].WindowMs[0] != motionTestDT {
		t.Fatalf("hard cut window = %v", hard.CandidateCuts[0].WindowMs)
	}

	flash := ClassifyMotion(motionTestSeries([]motionTestEvent{
		{fromMs: 8900, toMs: 9200, values: map[string]float64{"mad": 0.25, "hist": 0.2, "ssim": 0.5, "aligned": 0.9}},
	}, func(t int64) float64 {
		if t == 9018 {
			return 0.95
		}
		return 0.4
	}))
	if len(flash.CandidateCuts) != 0 || len(flash.Peaks) != 1 || flash.Peaks[0].Type != MotionFlash {
		t.Fatalf("flash = %+v", flash)
	}

	still := ClassifyMotion(motionTestSeries(nil, nil))
	if len(still.Peaks) != 0 || len(still.CandidateCuts) != 0 {
		t.Fatalf("still = %+v", still)
	}
	if !strings.Contains(DescribeMotionForPrompt(still), "No strong motion/change candidates detected.") {
		t.Fatalf("still prompt = %s", DescribeMotionForPrompt(still))
	}
	if candidates, followUps := CandidatesForUnderstand(still, 12); len(candidates) != 0 || len(followUps) != 0 {
		t.Fatalf("still candidates = %+v %+v", candidates, followUps)
	}
}

func TestAnalyzeVideoFindsTheCut(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	red := filepath.Join(dir, "red.png")
	blue := filepath.Join(dir, "blue.png")
	writeColorPNG(t, red, 64, 64, color.RGBA{R: 220, G: 30, B: 30, A: 255})
	writeColorPNG(t, blue, 64, 64, color.RGBA{R: 30, G: 60, B: 220, A: 255})
	doc := &timeline.Document{
		Width: 64, Height: 64, FPS: 15, Revision: 1,
		Tracks: []timeline.Track{{
			ID: "v", Kind: "video",
			Clips: []timeline.Clip{
				{ID: "red", Src: red, At: 0, For: 1},
				{ID: "blue", Src: blue, At: 1, For: 1},
			},
		}},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	exp, err := timeline.Export(ctx, host, timeline.ExportOptions{
		Doc: doc, DocumentPath: filepath.Join(dir, "index.tlml.html"),
		Container: "mp4", Quality: "low", Timeout: 90 * time.Second,
	})
	if err != nil {
		t.Fatalf("prepare test video: %v", err)
	}
	mp4 := filepath.Join(dir, "cut.mp4")
	if err := os.WriteFile(mp4, exp.Data, 0o644); err != nil {
		t.Fatal(err)
	}
	analysis, err := Analyze(ctx, host, mp4, MotionOptions{FPS: 6, MaxSamples: 60})
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if len(analysis.CandidateCuts) != 1 {
		t.Fatalf("candidateCuts = %+v (peaks %+v)", analysis.CandidateCuts, analysis.Peaks)
	}
	cut := analysis.CandidateCuts[0]
	if cut.Type != MotionHardCut {
		t.Fatalf("cut candidate = %+v", cut)
	}
	if cut.TMs < 600 || cut.TMs > 1400 {
		t.Fatalf("cut time = %d", cut.TMs)
	}
}

func writeColorPNG(t *testing.T, path string, w, h int, c color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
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

func TestPlanFrameTimesEvidenceFirst(t *testing.T) {
	analysis := ClassifyMotion(classicClipRaw())
	times := PlanFrameTimes(analysis, 0, 30_667, 4, 0)
	if len(times) != 4 {
		t.Fatalf("times = %v", times)
	}
	if times[0] != 0 || times[len(times)-1] != 30_667 {
		t.Fatalf("ends = %v", times)
	}
	cutMs := analysis.CandidateCuts[0].TMs
	var motionMs int64
	for _, peak := range analysis.Peaks {
		if !peak.CutCandidate {
			motionMs = peak.TMs
		}
	}
	foundCut, foundMotion := false, false
	for _, at := range times {
		if math.Abs(float64(at-cutMs)) < 200 {
			foundCut = true
		}
		if motionMs > 0 && math.Abs(float64(at-motionMs)) < 200 {
			foundMotion = true
		}
	}
	if !foundCut || !foundMotion {
		t.Fatalf("evidence frames missing cut %d / motion %d: %v", cutMs, motionMs, times)
	}

	wide := PlanFrameTimes(analysis, 0, 30_667, 12, 0)
	if len(wide) != 12 {
		t.Fatalf("wide times = %v", wide)
	}
	for _, event := range analysis.Peaks {
		for _, want := range []int64{event.TMs, event.WindowMs[0], event.WindowMs[1]} {
			found := false
			for _, at := range wide {
				if math.Abs(float64(at-want)) < 160 {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("window %v missing %d: %v", event.WindowMs, want, wide)
			}
		}
	}

	text := DescribeMotionMeasurementsForPrompt(analysis)
	if !strings.Contains(text, "window ") || !strings.Contains(text, "aligned 0.85") ||
		!strings.Contains(text, "not a cut probability") || !strings.Contains(text, "Frames were placed") ||
		!strings.Contains(text, "Verification rule") || !strings.Contains(text, "needs verification") ||
		strings.Contains(text, "transition, a cut") || strings.Contains(text, "fast_camera_move") {
		t.Fatalf("measurement prompt = %s", text)
	}
	if !strings.Contains(SummarizeMotionMeasurements(analysis), "candidate windows (verify with frames)") {
		t.Fatalf("measurement summary = %s", SummarizeMotionMeasurements(analysis))
	}

	still := ClassifyMotion(motionTestSeries(nil, nil))
	uniform := PlanFrameTimes(still, 0, 30_000, 4, 0)
	if len(uniform) != 4 || uniform[0] != 0 || uniform[3] != 30_000 {
		t.Fatalf("uniform times = %v", uniform)
	}
	clamped := PlanFrameTimes(analysis, 4800, 6000, 4, 0)
	for _, at := range clamped {
		if at < 4800 || at > 6000 {
			t.Fatalf("clamped times = %v", clamped)
		}
	}
}
