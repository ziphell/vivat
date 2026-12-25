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
	if len(analysis.Cuts) != 1 {
		t.Fatalf("cuts = %+v", analysis.Cuts)
	}
	cut := analysis.Cuts[0]
	if cut.Type != MotionTransition {
		t.Fatalf("cut type = %s (%+v)", cut.Type, cut)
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
	if motion.IsCut || motion.TMs < 11700 || motion.TMs > 12300 {
		t.Fatalf("motion = %+v", *motion)
	}
	if len(analysis.Peaks) != 2 {
		t.Fatalf("peaks = %+v", analysis.Peaks)
	}
	prompt := DescribeMotionForPrompt(analysis)
	if !strings.Contains(prompt, "transition, a cut") || !strings.Contains(prompt, "fast_camera_move, not a cut") {
		t.Fatalf("prompt = %s", prompt)
	}
	facts := SummarizeMotionFacts(analysis)
	if !strings.Contains(facts, "transition cut at") || !strings.Contains(facts, "not a cut") {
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
	if len(analysis.Cuts) != 1 {
		t.Fatalf("cuts = %+v", analysis.Cuts)
	}
	cut := analysis.Cuts[0]
	if cut.Type != MotionTransition || cut.TMs < 4900 || cut.TMs > 5600 {
		t.Fatalf("cut = %+v", cut)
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
	if motion == nil || motion.IsCut || motion.TMs < 11700 || motion.TMs > 12300 {
		t.Fatalf("motion peaks = %+v", analysis.Peaks)
	}
}

func TestClassifyMotionHardCutFlashAndStill(t *testing.T) {
	hard := ClassifyMotion(motionTestSeries([]motionTestEvent{
		{fromMs: 7000 - motionTestDT, toMs: 7000, values: map[string]float64{"mad": 0.22, "hist": 0.45, "ssim": 0.4, "aligned": 0.9}},
	}, nil))
	if len(hard.Cuts) != 1 || hard.Cuts[0].Type != MotionHardCut {
		t.Fatalf("hard cut = %+v", hard.Cuts)
	}
	if hard.Cuts[0].WindowMs[1]-hard.Cuts[0].WindowMs[0] != motionTestDT {
		t.Fatalf("hard cut window = %v", hard.Cuts[0].WindowMs)
	}

	flash := ClassifyMotion(motionTestSeries([]motionTestEvent{
		{fromMs: 8900, toMs: 9200, values: map[string]float64{"mad": 0.25, "hist": 0.2, "ssim": 0.5, "aligned": 0.9}},
	}, func(t int64) float64 {
		if t == 9018 {
			return 0.95
		}
		return 0.4
	}))
	if len(flash.Cuts) != 0 || len(flash.Peaks) != 1 || flash.Peaks[0].Type != MotionFlash {
		t.Fatalf("flash = %+v", flash)
	}

	still := ClassifyMotion(motionTestSeries(nil, nil))
	if len(still.Peaks) != 0 || len(still.Cuts) != 0 {
		t.Fatalf("still = %+v", still)
	}
	if !strings.Contains(DescribeMotionForPrompt(still), "No cuts or strong motion peaks detected.") {
		t.Fatalf("still prompt = %s", DescribeMotionForPrompt(still))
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
	if len(analysis.Cuts) != 1 {
		t.Fatalf("cuts = %+v (peaks %+v)", analysis.Cuts, analysis.Peaks)
	}
	cut := analysis.Cuts[0]
	if cut.Type != MotionHardCut {
		t.Fatalf("cut = %+v", cut)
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
	cutMs := analysis.Cuts[0].TMs
	var motionMs int64
	for _, peak := range analysis.Peaks {
		if !peak.IsCut {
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
		strings.Contains(text, "transition, a cut") || strings.Contains(text, "fast_camera_move") {
		t.Fatalf("measurement prompt = %s", text)
	}
	if !strings.Contains(SummarizeMotionMeasurements(analysis), "strongest windows") {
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
