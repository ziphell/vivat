package recording

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Motion analysis defaults, shared with the timeline motion runtime so frames
// and previews measure the same things the same way.
const (
	MotionDefaultFPS        = 2.0
	MotionDefaultMaxEdge    = 256
	MotionDefaultMaxSamples = 600
	MotionDefaultThreshold  = 0.3
)

// MotionSample is one sampled frame in the recording's own clock.
type MotionSample struct {
	TMs        int64   `json:"tMs"`
	Brightness float64 `json:"brightness"`
	// RGB is the mean frame colour, 0..255 — compact colour signal for the timeline.
	RGB [3]uint8 `json:"rgb"`
}

// MotionStep measures how much the picture changed between two consecutive samples.
type MotionStep struct {
	FromMs  int64   `json:"fromMs"`
	ToMs    int64   `json:"toMs"`
	DTms    int64   `json:"dtMs"`
	Mad     float64 `json:"mad"`
	Hist    float64 `json:"hist"`
	SSim    float64 `json:"ssim"`
	Aligned float64 `json:"aligned"`
}

// RawMotionAnalysis is what the decoding page answers before classification.
type RawMotionAnalysis struct {
	DurationMs   int64          `json:"durationMs"`
	RequestedFPS float64        `json:"requestedFps"`
	SampleFPS    float64        `json:"sampleFps"`
	Threshold    float64        `json:"threshold"`
	Truncated    bool           `json:"truncated"`
	Samples      []MotionSample `json:"samples"`
	Steps        []MotionStep   `json:"steps"`
}

// Motion event kinds.
const (
	MotionHardCut        = "hard_cut"
	MotionTransition     = "transition"
	MotionFastCameraMove = "fast_camera_move"
	MotionFlash          = "flash"
)

// MotionCandidateNote is the top-level wording: every reported window is a measured candidate,
// never a final cut verdict; heuristic labels are guesses only.
const MotionCandidateNote = "candidates are measured change windows, not final cut verdicts; heuristicType/hintOnly are guesses only; " +
	"verify each window with frames (e.g. understand from/to at 8-10 fps) before concluding"

// How a caller re-inspects one candidate window: peak ±0.5s at 10 fps, at most 12 frames.
const (
	MotionFollowUpHalfMs = 500
	MotionFollowUpFPS    = 10.0
	MotionFollowUpFrames = 12
)

// MotionFollowUp is the ready-to-use window for a follow-up understand call.
type MotionFollowUp struct {
	FromMs int64   `json:"fromMs"`
	ToMs   int64   `json:"toMs"`
	FPS    float64 `json:"fps"`
	Frames int     `json:"frames"`
}

func followUpFor(peakMs, durationMs int64) MotionFollowUp {
	end := durationMs
	if end < 0 {
		end = 0
	}
	from := peakMs - MotionFollowUpHalfMs
	if from < 0 {
		from = 0
	}
	if from > end {
		from = end
	}
	to := peakMs + MotionFollowUpHalfMs
	if to > end {
		to = end
	}
	if to < from {
		to = from
	}
	return MotionFollowUp{FromMs: from, ToMs: to, FPS: MotionFollowUpFPS, Frames: MotionFollowUpFrames}
}

// MotionSubScores are the metrics of the strongest step in an event.
type MotionSubScores struct {
	Mad     float64 `json:"mad"`
	Hist    float64 `json:"hist"`
	SSim    float64 `json:"ssim"`
	Aligned float64 `json:"aligned"`
}

// MotionEvent is one measured change candidate — a window to verify, not a verdict.
type MotionEvent struct {
	// TMs is the anchor for ordering/planning — the strongest step's midpoint, ms. First-class field.
	TMs int64 `json:"tMs"`
	// PeakMs locates the strongest step; WindowMs is the stretch to verify. First-class field.
	PeakMs int64 `json:"peakMs"`
	// Score is the first-class measured strength, 0..1.
	Score float64 `json:"score"`
	// NeedsVerification is always true: check the frames around WindowMs before judging. First-class field.
	NeedsVerification bool `json:"needsVerification"`
	// SuggestedFollowUp is a ready-to-use follow-up window. First-class field.
	SuggestedFollowUp MotionFollowUp  `json:"suggestedFollowUp"`
	SubScores         MotionSubScores `json:"subScores"`
	WindowMs          [2]int64        `json:"windowMs"`
	// HeuristicType is a hint only (hard_cut / transition / fast_camera_move / flash) and can be wrong.
	HeuristicType string `json:"heuristicType"`
	// HintOnly is always true: HeuristicType is not a verdict.
	HintOnly bool `json:"hintOnly"`
	// Confidence is heuristic confidence in HeuristicType — not a cut probability.
	Confidence float64 `json:"confidence"`
}

// MotionColorPoint is a coarse colour signal over time (barcode data, not a picture).
type MotionColorPoint struct {
	TMs        int64   `json:"tMs"`
	R          uint8   `json:"r"`
	G          uint8   `json:"g"`
	B          uint8   `json:"b"`
	Brightness float64 `json:"brightness"`
}

// MotionChangePoint is a coarse picture-change curve over time.
type MotionChangePoint struct {
	TMs     int64   `json:"tMs"`
	Score   float64 `json:"score"`
	Mad     float64 `json:"mad"`
	Hist    float64 `json:"hist"`
	SSim    float64 `json:"ssim"`
	Aligned float64 `json:"aligned"`
}

// MotionAudioPoint is one point on the audio RMS envelope aligned to the recording clock.
type MotionAudioPoint struct {
	TMs int64   `json:"tMs"`
	RMS float64 `json:"rms"`
}

// MotionAnalysis is the classified picture-change result.
type MotionAnalysis struct {
	DurationMs          int64               `json:"durationMs"`
	SampleFPS           float64             `json:"sampleFps"`
	Samples             int                 `json:"samples"`
	Threshold           float64             `json:"threshold"`
	Note                string              `json:"note"`
	Peaks               []MotionEvent       `json:"peaks"`
	HintCuts            []MotionEvent       `json:"hintCuts"`
	ColorTimeline       []MotionColorPoint  `json:"colorTimeline"`
	ChangeTimeline      []MotionChangePoint `json:"changeTimeline"`
	AudioEnergyTimeline []MotionAudioPoint  `json:"audioEnergyTimeline"`
	SamplingNote        string              `json:"samplingNote,omitempty"`
}

const timelineMaxPoints = 60

func buildColorTimeline(samples []MotionSample) []MotionColorPoint {
	if len(samples) == 0 {
		return []MotionColorPoint{}
	}
	buckets := timelineMaxPoints
	if len(samples) < buckets {
		buckets = len(samples)
	}
	out := make([]MotionColorPoint, 0, buckets)
	for bucket := 0; bucket < buckets; bucket++ {
		from := bucket * len(samples) / buckets
		to := (bucket + 1) * len(samples) / buckets
		if to <= from {
			to = from + 1
		}
		var tSum, rSum, gSum, bSum int64
		var brightness float64
		count := 0
		for i := from; i < to && i < len(samples); i++ {
			sample := samples[i]
			rgb := sample.RGB
			if rgb[0] == 0 && rgb[1] == 0 && rgb[2] == 0 && sample.Brightness > 0 {
				gray := uint8(math.Round(sample.Brightness * 255))
				rgb = [3]uint8{gray, gray, gray}
			}
			tSum += sample.TMs
			rSum += int64(rgb[0])
			gSum += int64(rgb[1])
			bSum += int64(rgb[2])
			brightness += sample.Brightness
			count++
		}
		if count == 0 {
			continue
		}
		out = append(out, MotionColorPoint{
			TMs:        tSum / int64(count),
			R:          uint8(math.Round(float64(rSum) / float64(count))),
			G:          uint8(math.Round(float64(gSum) / float64(count))),
			B:          uint8(math.Round(float64(bSum) / float64(count))),
			Brightness: roundTo(brightness/float64(count), 3),
		})
	}
	return out
}

func buildChangeTimeline(steps []MotionStep) []MotionChangePoint {
	if len(steps) == 0 {
		return []MotionChangePoint{}
	}
	scores := make([]float64, len(steps))
	for i, step := range steps {
		scores[i] = stepScore(step)
	}
	buckets := timelineMaxPoints
	if len(steps) < buckets {
		buckets = len(steps)
	}
	out := make([]MotionChangePoint, 0, buckets)
	for bucket := 0; bucket < buckets; bucket++ {
		from := bucket * len(steps) / buckets
		to := (bucket + 1) * len(steps) / buckets
		if to <= from {
			to = from + 1
		}
		best := from
		bestScore := scores[from]
		for i := from + 1; i < to && i < len(steps); i++ {
			if scores[i] > bestScore {
				best = i
				bestScore = scores[i]
			}
		}
		step := steps[best]
		out = append(out, MotionChangePoint{
			TMs:     (step.FromMs + step.ToMs) / 2,
			Score:   roundTo(bestScore, 3),
			Mad:     roundTo(step.Mad, 3),
			Hist:    roundTo(step.Hist, 3),
			SSim:    roundTo(step.SSim, 3),
			Aligned: roundTo(step.Aligned, 3),
		})
	}
	return out
}

// A window strong enough to require frame verification: high overall score or a large colour shift.
const (
	StrongScoreThreshold = 0.60
	StrongHistThreshold  = 0.30
)

// IsStrongWindow reports whether an event crosses the strong-window thresholds that trigger
// verification and a preliminary answer in understand.
func IsStrongWindow(event MotionEvent) bool {
	return event.Score >= StrongScoreThreshold || event.SubScores.Hist >= StrongHistThreshold
}

// IsCutHint reports whether the event's heuristic label suggests a cut/transition — a hint only.
func IsCutHint(event MotionEvent) bool {
	return event.HeuristicType == MotionHardCut || event.HeuristicType == MotionTransition
}

// CandidatesForUnderstand selects up to maxCandidates strong windows (returned in time order)
// plus one follow-up per candidate with the same ms-based MotionFollowUp shape as
// SuggestedFollowUp (divide by 1000 for understand's from/to seconds). It returns nil when no
// strong window was measured. Candidates remain unverified hints: the caller must check each
// window with frames.
func CandidatesForUnderstand(analysis MotionAnalysis, maxCandidates int) ([]MotionEvent, []MotionFollowUp) {
	if len(analysis.Peaks) == 0 {
		return nil, nil
	}
	strong := make([]MotionEvent, 0, len(analysis.Peaks))
	for _, event := range analysis.Peaks {
		if IsStrongWindow(event) {
			strong = append(strong, event)
		}
	}
	if len(strong) == 0 {
		return nil, nil
	}
	if maxCandidates <= 0 {
		maxCandidates = 12
	}
	type indexedEvent struct {
		event MotionEvent
		index int
	}
	ordered := make([]indexedEvent, 0, len(strong))
	for i, event := range strong {
		ordered = append(ordered, indexedEvent{event: event, index: i})
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].event.Score != ordered[j].event.Score {
			return ordered[i].event.Score > ordered[j].event.Score
		}
		if ordered[i].event.TMs != ordered[j].event.TMs {
			return ordered[i].event.TMs < ordered[j].event.TMs
		}
		return ordered[i].index < ordered[j].index
	})
	if len(ordered) > maxCandidates {
		ordered = ordered[:maxCandidates]
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].event.TMs != ordered[j].event.TMs {
			return ordered[i].event.TMs < ordered[j].event.TMs
		}
		return ordered[i].index < ordered[j].index
	})
	candidates := make([]MotionEvent, 0, len(ordered))
	followUps := make([]MotionFollowUp, 0, len(ordered))
	for _, item := range ordered {
		event := item.event
		candidates = append(candidates, event)
		followUps = append(followUps, event.SuggestedFollowUp)
	}
	return candidates, followUps
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func roundTo(v float64, digits int) float64 {
	factor := math.Pow(10, float64(digits))
	return math.Round(v*factor) / factor
}

func avg(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

func medianInt(values []int64) int64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]int64(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	return sorted[len(sorted)/2]
}

func stepScore(step MotionStep) float64 {
	return clamp01(
		0.5*clamp01(step.Mad/0.25) +
			0.3*clamp01(step.Hist/0.45) +
			0.2*clamp01((1-step.SSim)/0.6),
	)
}

func stepActive(step MotionStep) bool {
	return step.Mad >= 0.035 ||
		(step.Hist >= 0.12 && step.Mad >= 0.02) ||
		(step.SSim <= 0.7 && step.Mad >= 0.025)
}

type motionRunFacts struct {
	from, to       int
	steps          []MotionStep
	startMs, endMs int64
	durationMs     int64
	peakStep       MotionStep
	peakScore      float64
	peakMad        float64
	peakHist       float64
	minSSim        float64
	meanMad        float64
	meanHist       float64
	meanAligned    float64
	minAligned     float64
	sumHist        float64
	maxStepShare   float64
}

func factsOfRun(steps []MotionStep, from, to int) motionRunFacts {
	runSteps := steps[from : to+1]
	scores := make([]float64, len(runSteps))
	peakIndex := 0
	var totalScore float64
	for i, step := range runSteps {
		score := stepScore(step)
		scores[i] = score
		totalScore += score
		if score > scores[peakIndex] {
			peakIndex = i
		}
	}
	mads := make([]float64, len(runSteps))
	hists := make([]float64, len(runSteps))
	aligneds := make([]float64, len(runSteps))
	peakMad, peakHist := 0.0, 0.0
	minSSim := 1.0
	minAligned := 1.0
	var sumHist float64
	for i, step := range runSteps {
		mads[i] = step.Mad
		hists[i] = step.Hist
		aligneds[i] = step.Aligned
		if step.Mad > peakMad {
			peakMad = step.Mad
		}
		if step.Hist > peakHist {
			peakHist = step.Hist
		}
		if step.SSim < minSSim {
			minSSim = step.SSim
		}
		if step.Aligned < minAligned {
			minAligned = step.Aligned
		}
		sumHist += step.Hist
	}
	peakStep := runSteps[peakIndex]
	peakScore := scores[peakIndex]
	startMs := runSteps[0].FromMs
	endMs := runSteps[len(runSteps)-1].ToMs
	return motionRunFacts{
		from: from, to: to, steps: runSteps,
		startMs: startMs, endMs: endMs, durationMs: endMs - startMs,
		peakStep: peakStep, peakScore: peakScore, peakMad: peakMad, peakHist: peakHist,
		minSSim: minSSim, meanMad: avg(mads), meanHist: avg(hists), meanAligned: avg(aligneds),
		minAligned: minAligned,
		sumHist:    sumHist, maxStepShare: peakScore / math.Max(totalScore, 1e-6),
	}
}

func isFlashRun(raw RawMotionAnalysis, run motionRunFacts) bool {
	if len(raw.Samples) <= run.to+1 {
		return false
	}
	startSample := raw.Samples[run.from]
	endSample := raw.Samples[run.to+1]
	dts := make([]int64, len(run.steps))
	for i, step := range run.steps {
		dts[i] = step.DTms
	}
	dt := medianInt(dts)
	limit := int64(600)
	if dt*3 > limit {
		limit = dt * 3
	}
	if run.durationMs > limit {
		return false
	}
	peakBrightness := 0.0
	for _, sample := range raw.Samples[run.from : run.to+2] {
		if sample.Brightness > peakBrightness {
			peakBrightness = sample.Brightness
		}
	}
	base := math.Max(startSample.Brightness, endSample.Brightness)
	return peakBrightness-base >= 0.18 && math.Abs(endSample.Brightness-startSample.Brightness) <= 0.12
}

func looksLikeMotion(run motionRunFacts) bool {
	// Fast camera movement keeps the scene geometrically: the frames align under a global
	// pan/zoom (low alignment residual) even when the view crosses a doorway or lighting change and
	// the histogram moves a lot. A crossfade/morph or a hard cut has no such global alignment.
	if run.peakMad < 0.06 {
		return false
	}
	alignedLow := run.meanAligned <= 0.55 && run.minAligned <= 0.45
	if alignedLow && run.minSSim >= 0.15 {
		return true
	}
	// Multi-step fast motion: a doorway/dolly move can push aligned a little above 0.55 when
	// lighting changes, yet the geometry still roughly aligns and several steps share the change
	// (no single dominant replacement step). This is a camera move, not a crossfade.
	if len(run.steps) >= 3 && run.meanAligned <= 0.75 && run.minSSim >= 0.12 && run.maxStepShare < 0.6 {
		return true
	}
	if run.peakMad < 0.11 {
		return false
	}
	colorsSteady := run.meanHist <= 0.22
	structureKept := run.minSSim >= 0.45 || (run.meanAligned <= 0.6 && run.minSSim >= 0.25)
	return colorsSteady && structureKept
}

func eventConfidence(kind string, run motionRunFacts, raw RawMotionAnalysis) float64 {
	switch kind {
	case MotionFlash:
		if len(raw.Samples) <= run.to+1 {
			return 0.5
		}
		base := math.Max(raw.Samples[run.from].Brightness, raw.Samples[run.to+1].Brightness)
		peak := 0.0
		for _, sample := range raw.Samples[run.from : run.to+2] {
			if sample.Brightness > peak {
				peak = sample.Brightness
			}
		}
		return roundTo(clamp01(0.5+0.5*clamp01((peak-base)/0.35)), 2)
	case MotionFastCameraMove:
		colorMargin := 1 - clamp01(run.meanHist/0.32)
		structure := clamp01(run.minSSim / 0.7)
		return roundTo(clamp01(0.4+0.3*colorMargin+0.3*structure), 2)
	}
	sceneStrength := clamp01(0.6*clamp01(run.peakHist/0.5) + 0.4*clamp01((1-run.minSSim)/0.7))
	if kind == MotionHardCut {
		var neighbor float64
		if run.from > 0 {
			neighbor = math.Max(neighbor, stepScore(raw.Steps[run.from-1]))
		}
		if run.to+1 < len(raw.Steps) {
			neighbor = math.Max(neighbor, stepScore(raw.Steps[run.to+1]))
		}
		isolation := 1 - clamp01(neighbor/math.Max(run.peakScore, 1e-6))
		return roundTo(clamp01(0.45+0.3*isolation+0.25*sceneStrength), 2)
	}
	durationFit := 1 - clamp01(math.Abs(float64(run.durationMs)-500)/1000)
	cumulative := clamp01(run.sumHist / 0.5)
	return roundTo(clamp01(0.4+0.3*durationFit+0.3*cumulative), 2)
}

func classifyRun(raw RawMotionAnalysis, run motionRunFacts) (MotionEvent, bool) {
	dts := make([]int64, len(run.steps))
	for i, step := range run.steps {
		dts[i] = step.DTms
	}
	dt := medianInt(dts)
	var kind string
	switch {
	case isFlashRun(raw, run):
		kind = MotionFlash
	case looksLikeMotion(run):
		kind = MotionFastCameraMove
	default:
		// A long slow drift accumulates histogram distance across many small steps; a cumulative
		// sum turned 8 steps × 0.046 into a false scene change. Use the per-step peak or mean
		// instead, and only count a gradual mean when the run is spread across steps rather than
		// dominated by one.
		sceneChange := run.peakHist >= 0.22 ||
			(run.meanHist >= 0.12 && len(run.steps) >= 2 && run.maxStepShare < 0.65) ||
			(run.peakMad >= 0.13 && run.minSSim <= 0.55)
		shortLimit := int64(400)
		if scaled := int64(math.Round(float64(dt) * 2.5)); scaled > shortLimit {
			shortLimit = scaled
		}
		shortEnough := run.durationMs <= shortLimit
		isolated := len(run.steps) == 1 || (shortEnough && run.maxStepShare >= 0.65)
		if sceneChange {
			if isolated {
				kind = MotionHardCut
			} else {
				kind = MotionTransition
			}
		} else if isolated && run.peakMad >= 0.12 && run.minSSim <= 0.55 {
			kind = MotionHardCut
		} else if run.peakMad >= 0.08 {
			kind = MotionFastCameraMove
		} else {
			return MotionEvent{}, false
		}
	}
	// Both locating and ordering use the strongest step rather than the middle of a long run, so a
	// cut inside a 1s run is not reported at the run's midpoint. WindowMs stays for verification.
	peakMs := (run.peakStep.FromMs + run.peakStep.ToMs) / 2
	return MotionEvent{
		TMs:               peakMs,
		PeakMs:            peakMs,
		Score:             roundTo(run.peakScore, 3),
		NeedsVerification: true,
		SuggestedFollowUp: followUpFor(peakMs, raw.DurationMs),
		SubScores: MotionSubScores{
			Mad: roundTo(run.peakStep.Mad, 3), Hist: roundTo(run.peakStep.Hist, 3),
			SSim: roundTo(run.peakStep.SSim, 3), Aligned: roundTo(run.peakStep.Aligned, 3),
		},
		WindowMs:      [2]int64{run.startMs, run.endMs},
		HeuristicType: kind,
		HintOnly:      true,
		Confidence:    eventConfidence(kind, run, raw),
	}, true
}

// ClassifyMotion turns per-pair measurements into classified events.
func ClassifyMotion(raw RawMotionAnalysis) MotionAnalysis {
	threshold := raw.Threshold
	if threshold <= 0 {
		threshold = MotionDefaultThreshold
	}
	threshold = math.Min(1, math.Max(0.01, threshold))

	steps := raw.Steps
	scores := make([]float64, len(steps))
	for i, step := range steps {
		scores[i] = stepScore(step)
	}
	dts := make([]int64, len(steps))
	for i, step := range steps {
		dts[i] = step.DTms
	}
	dtMs := medianInt(dts)
	if dtMs <= 0 {
		dtMs = 200
	}
	midOf := func(step MotionStep) float64 { return float64(step.FromMs+step.ToMs) / 2 }

	// Continuous motion (a ride along a train, a moving camera) keeps stepActive true for seconds.
	// Taking the whole connected active stretch as one run turned a 15s moving shot into one giant
	// "transition" whose midpoint was the middle of the shot instead of the cut. Find local change
	// peaks, then build each event only around its peak and stop at a fraction of the peak score.
	prominenceWindow := int(math.Max(3, math.Ceil(1500/float64(dtMs))))
	var candidates []int
	for i := 0; i < len(steps); i++ {
		score := scores[i]
		if !stepActive(steps[i]) || score < 0.2 {
			continue
		}
		if i > 0 && score < scores[i-1] {
			continue
		}
		if i+1 < len(steps) && score < scores[i+1] {
			continue
		}
		if i > 0 && score == scores[i-1] {
			continue
		}
		plateauEnd := i
		for plateauEnd+1 < len(steps) && scores[plateauEnd+1] == score {
			plateauEnd++
		}
		center := (i + plateauEnd) / 2
		valley := score
		lo := i - prominenceWindow
		if lo < 0 {
			lo = 0
		}
		hi := plateauEnd + prominenceWindow
		if hi >= len(steps) {
			hi = len(steps) - 1
		}
		for between := lo; between <= hi; between++ {
			if scores[between] < valley {
				valley = scores[between]
			}
		}
		if score-valley >= 0.08 {
			candidates = append(candidates, center)
		}
		i = plateauEnd
	}

	// One event per change: peaks closer than 0.5s are the same moment (or one transition plateau).
	minSeparation := math.Max(500, float64(dtMs)*2.5)
	ordered := append([]int(nil), candidates...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if scores[ordered[i]] != scores[ordered[j]] {
			return scores[ordered[i]] > scores[ordered[j]]
		}
		return ordered[i] < ordered[j]
	})
	var peakIndices []int
	for _, index := range ordered {
		tooClose := false
		for _, kept := range peakIndices {
			if math.Abs(midOf(steps[kept])-midOf(steps[index])) < minSeparation {
				tooClose = true
				break
			}
		}
		if !tooClose {
			peakIndices = append(peakIndices, index)
		}
	}

	maxHalfSteps := int(math.Max(1, math.Ceil(700/float64(dtMs))))
	type motionRun struct {
		from, to  int
		peakScore float64
	}
	var runs []motionRun
	for _, peakIndex := range peakIndices {
		peakScore := scores[peakIndex]
		runFloor := math.Max(0.1, peakScore*0.35)
		from, to := peakIndex, peakIndex
		for from > 0 && peakIndex-from < maxHalfSteps && stepActive(steps[from-1]) && scores[from-1] >= runFloor {
			from--
		}
		for to+1 < len(steps) && to-peakIndex < maxHalfSteps && stepActive(steps[to+1]) && scores[to+1] >= runFloor {
			to++
		}
		runs = append(runs, motionRun{from: from, to: to, peakScore: peakScore})
	}
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].from < runs[j].from })
	var mergedRuns []motionRun
	for _, run := range runs {
		if n := len(mergedRuns); n > 0 && run.from <= mergedRuns[n-1].to {
			// Overlapping expansions are the same moment; keep the stronger peak's run.
			if run.peakScore > mergedRuns[n-1].peakScore {
				mergedRuns[n-1] = run
			}
			continue
		}
		mergedRuns = append(mergedRuns, run)
	}

	peaks := make([]MotionEvent, 0)
	for _, run := range mergedRuns {
		facts := factsOfRun(steps, run.from, run.to)
		if event, ok := classifyRun(raw, facts); ok && event.Score >= threshold {
			peaks = append(peaks, event)
		}
	}
	sort.SliceStable(peaks, func(i, j int) bool { return peaks[i].TMs < peaks[j].TMs })
	hintCuts := make([]MotionEvent, 0)
	for _, event := range peaks {
		if IsCutHint(event) {
			hintCuts = append(hintCuts, event)
		}
	}
	analysis := MotionAnalysis{
		DurationMs:          raw.DurationMs,
		SampleFPS:           raw.SampleFPS,
		Samples:             len(raw.Samples),
		Threshold:           threshold,
		Note:                MotionCandidateNote,
		Peaks:               peaks,
		HintCuts:            hintCuts,
		ColorTimeline:       buildColorTimeline(raw.Samples),
		ChangeTimeline:      buildChangeTimeline(steps),
		AudioEnergyTimeline: []MotionAudioPoint{},
	}
	if raw.Truncated {
		analysis.SamplingNote = fmt.Sprintf("sampled at %.1f fps instead of the requested %.1f fps because the sample ceiling was reached",
			roundTo(raw.SampleFPS, 1), roundTo(raw.RequestedFPS, 1))
	} else if len(steps) == 0 {
		analysis.SamplingNote = "too short to compare frames"
	}
	return analysis
}

// PlanFrameTimes picks frame times evidence-first: the window's ends, frames
// around every measured cut and motion peak, then uniform (or fps) filler.
func PlanFrameTimes(analysis MotionAnalysis, fromMs, toMs int64, frameCount int, fps float64) []int64 {
	if frameCount <= 0 {
		return nil
	}
	span := toMs - fromMs
	if span < 0 {
		span = 0
	}
	minGap := math.Min(250, math.Max(15, float64(span)/math.Max(1, float64(frameCount*2))))
	times := make([]int64, 0, frameCount)
	add := func(rawMs int64) bool {
		if len(times) >= frameCount {
			return false
		}
		at := rawMs
		if at < fromMs {
			at = fromMs
		}
		if at > toMs {
			at = toMs
		}
		for _, kept := range times {
			if math.Abs(float64(kept-at)) < minGap {
				return false
			}
		}
		times = append(times, at)
		return true
	}
	if frameCount == 1 {
		add(fromMs + span/2)
	} else {
		add(fromMs)
		add(toMs)
	}
	reserve := 0
	if frameCount >= 8 {
		reserve = int(math.Max(1, math.Floor(float64(frameCount)/4)))
	}
	evidenceCap := frameCount - len(times) - reserve
	if evidenceCap < 0 {
		evidenceCap = 0
	}
	evidenceStart := len(times)
	ordered := append([]MotionEvent(nil), analysis.Peaks...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].Score != ordered[j].Score {
			return ordered[i].Score > ordered[j].Score
		}
		return ordered[i].TMs < ordered[j].TMs
	})
	if len(ordered) > 6 {
		ordered = ordered[:6]
	}
	// Round-robin: every strong window first gets one frame (its peak), then its edges — so two
	// close candidates do not let one spend the entire budget before the other is looked at.
	picks := []func(MotionEvent) int64{
		func(e MotionEvent) int64 { return e.TMs },
		func(e MotionEvent) int64 { return e.WindowMs[0] },
		func(e MotionEvent) int64 { return e.WindowMs[1] },
	}
	for _, pick := range picks {
		for _, event := range ordered {
			if len(times) >= frameCount || len(times)-evidenceStart >= evidenceCap {
				break
			}
			add(pick(event))
		}
	}
	if fps > 0 {
		rate := math.Min(10, math.Max(0.1, fps))
		stepMs := 1000 / rate
		for at := float64(fromMs); at <= float64(toMs) && len(times) < frameCount; at += stepMs {
			add(int64(math.Round(at)))
		}
	}
	// Fill whatever is left by splitting the widest remaining gap.
	for len(times) < frameCount {
		sorted := append([]int64(nil), times...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
		bestGap := int64(-1)
		bestStart, bestEnd := fromMs, toMs
		for i := 0; i <= len(sorted); i++ {
			start := fromMs
			if i > 0 {
				start = sorted[i-1]
			}
			end := toMs
			if i < len(sorted) {
				end = sorted[i]
			}
			if end-start > bestGap {
				bestGap = end - start
				bestStart, bestEnd = start, end
			}
		}
		mid := (bestStart + bestEnd) / 2
		if mid <= bestStart || mid >= bestEnd || !add(mid) {
			break
		}
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	return times
}

// DescribeMotionMeasurementsForPrompt renders the local measurements as numbers only — never a
// cut label — so the model/agent can judge what the changes mean.
func DescribeMotionMeasurementsForPrompt(analysis MotionAnalysis) string {
	fps := roundTo(analysis.SampleFPS, 1)
	lines := []string{fmt.Sprintf("Local picture-change measurements (sampled at %g fps; values only, not a model judgement or a cut label). "+
		"Timestamps are on the recording clock. Frames were placed around these windows (start, peak, end) "+
		"plus even or fps filling, so read the frames near a window before judging it.", fps)}
	if len(analysis.Peaks) == 0 {
		lines = append(lines, "- No strong change window detected.")
	} else {
		type indexedEvent struct {
			event MotionEvent
			index int
		}
		ordered := make([]indexedEvent, 0, len(analysis.Peaks))
		for i, event := range analysis.Peaks {
			ordered = append(ordered, indexedEvent{event: event, index: i})
		}
		sort.SliceStable(ordered, func(i, j int) bool {
			if ordered[i].event.Score != ordered[j].event.Score {
				return ordered[i].event.Score > ordered[j].event.Score
			}
			if ordered[i].event.TMs != ordered[j].event.TMs {
				return ordered[i].event.TMs < ordered[j].event.TMs
			}
			return ordered[i].index < ordered[j].index
		})
		if len(ordered) > 8 {
			ordered = ordered[:8]
		}
		sort.SliceStable(ordered, func(i, j int) bool {
			if ordered[i].event.TMs != ordered[j].event.TMs {
				return ordered[i].event.TMs < ordered[j].event.TMs
			}
			return ordered[i].index < ordered[j].index
		})
		for _, item := range ordered {
			event := item.event
			s := event.SubScores
			lines = append(lines, fmt.Sprintf(
				"- window %s–%s (peak %s): score %.2f, mad %.2f, hist %.2f, ssim %.2f, aligned %.2f",
				motionSeconds(event.WindowMs[0]), motionSeconds(event.WindowMs[1]), motionSeconds(event.PeakMs),
				event.Score, s.Mad, s.Hist, s.SSim, s.Aligned,
			))
		}
		if len(analysis.Peaks) > len(ordered) {
			lines = append(lines, fmt.Sprintf("- %d weaker change windows omitted.", len(analysis.Peaks)-len(ordered)))
		}
	}
	lines = append(lines, "Metric guide: mad = mean luma difference (higher = more pixels changed); hist = colour-distribution shift; "+
		"ssim = structural similarity (lower = more structure changed); aligned = residual after the best global "+
		"pan/zoom alignment divided by the raw difference (low while structure stays = coherent camera motion; "+
		"near 1 = content mismatch). score combines mad/hist/ssim and is not a cut probability. Combine these "+
		"numbers with the frames: one sharp replacement step suggests a cut, several blended steps a transition, "+
		"and frames that still show the same scene under a pan/zoom camera movement.")
	hasStrong := false
	for _, event := range analysis.Peaks {
		if IsStrongWindow(event) {
			hasStrong = true
			break
		}
	}
	if hasStrong {
		lines = append(lines, fmt.Sprintf("Verification rule: a strong window has score >= %.2f or hist >= %.2f. "+
			"For every strong window listed above, either classify it from the frames around it (cut, transition, or camera movement) "+
			"or list it under \"needs verification\"; never answer \"no cuts\" or give a final cut count without addressing each strong "+
			"window individually. Whenever any strong window is listed, begin your answer with \"Preliminary, unverified:\" and present "+
			"any cut count as preliminary, not final; when these frames cannot settle a window, say so and defer it to a follow-up "+
			"call on that window with from/to.", StrongScoreThreshold, StrongHistThreshold))
	}
	if analysis.SamplingNote != "" {
		lines = append(lines, "Note: "+analysis.SamplingNote+".")
	}
	return strings.Join(lines, "\n")
}

// SummarizeMotionMeasurements is the one-line footer form of the measurements.
func SummarizeMotionMeasurements(analysis MotionAnalysis) string {
	fps := roundTo(analysis.SampleFPS, 1)
	type indexedEvent struct {
		event MotionEvent
		index int
	}
	ordered := make([]indexedEvent, 0, len(analysis.Peaks))
	for i, event := range analysis.Peaks {
		ordered = append(ordered, indexedEvent{event: event, index: i})
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].event.Score != ordered[j].event.Score {
			return ordered[i].event.Score > ordered[j].event.Score
		}
		if ordered[i].event.TMs != ordered[j].event.TMs {
			return ordered[i].event.TMs < ordered[j].event.TMs
		}
		return ordered[i].index < ordered[j].index
	})
	if len(ordered) > 3 {
		ordered = ordered[:3]
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].event.TMs != ordered[j].event.TMs {
			return ordered[i].event.TMs < ordered[j].event.TMs
		}
		return ordered[i].index < ordered[j].index
	})
	if len(ordered) == 0 {
		return fmt.Sprintf("local picture-change measurement at %g fps: no strong change window", fps)
	}
	windows := make([]string, 0, len(ordered))
	for _, item := range ordered {
		event := item.event
		windows = append(windows, fmt.Sprintf("%s–%s (score %.2f)",
			motionSeconds(event.WindowMs[0]), motionSeconds(event.WindowMs[1]), event.Score))
	}
	out := fmt.Sprintf("local picture-change measurement at %g fps: candidate windows (verify with frames) %s", fps, strings.Join(windows, ", "))
	if analysis.SamplingNote != "" {
		out += "; " + analysis.SamplingNote
	}
	return out
}

func motionSeconds(ms int64) string {
	return fmt.Sprintf("%.2fs", float64(ms)/1000)
}

// DescribeMotionForPrompt renders the measured facts for the model prompt.
func DescribeMotionForPrompt(analysis MotionAnalysis) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Picture-change candidates (local analysis at %.1f fps, no model involved — candidates, not final verdicts):", roundTo(analysis.SampleFPS, 1))
	if len(analysis.Peaks) == 0 {
		b.WriteString("\n- No strong motion/change candidates detected.")
	} else {
		limit := len(analysis.Peaks)
		if limit > 20 {
			limit = 20
		}
		for _, event := range analysis.Peaks[:limit] {
			kind := event.HeuristicType + ", heuristic motion/flash hint"
			if IsCutHint(event) {
				kind = event.HeuristicType + ", heuristic cut hint"
			}
			fmt.Fprintf(&b, "\n- %s: %s (hint only, not a verdict), score %.2f, confidence %.2f, window %s–%s; mad %.2f, hist %.2f, ssim %.2f, aligned %.2f",
				motionSeconds(event.TMs), kind, event.Score, event.Confidence,
				motionSeconds(event.WindowMs[0]), motionSeconds(event.WindowMs[1]),
				event.SubScores.Mad, event.SubScores.Hist, event.SubScores.SSim, event.SubScores.Aligned)
		}
		if len(analysis.Peaks) > 20 {
			fmt.Fprintf(&b, "\n- %d weaker candidates omitted.", len(analysis.Peaks)-20)
		}
	}
	cutTimes := make([]string, 0, len(analysis.HintCuts))
	for _, cut := range analysis.HintCuts {
		cutTimes = append(cutTimes, motionSeconds(cut.TMs))
	}
	if len(cutTimes) == 0 {
		cutTimes = append(cutTimes, "none")
	}
	fmt.Fprintf(&b, "\nCut-like hints to verify with frames: %s. %s.", strings.Join(cutTimes, ", "), MotionCandidateNote)
	if analysis.SamplingNote != "" {
		fmt.Fprintf(&b, "\nNote: %s.", analysis.SamplingNote)
	}
	return b.String()
}

// SummarizeMotionFacts is the one-line factual summary for the footer.
func SummarizeMotionFacts(analysis MotionAnalysis) string {
	parts := make([]string, 0, len(analysis.HintCuts)+len(analysis.Peaks))
	for _, cut := range analysis.HintCuts {
		parts = append(parts, fmt.Sprintf("%s hint at %s (verify with frames)", cut.HeuristicType, motionSeconds(cut.TMs)))
	}
	motionCount := 0
	for _, peak := range analysis.Peaks {
		if IsCutHint(peak) {
			continue
		}
		if motionCount < 4 {
			parts = append(parts, fmt.Sprintf("%s hint at %s", peak.HeuristicType, motionSeconds(peak.TMs)))
		}
		motionCount++
	}
	if motionCount > 4 {
		parts = append(parts, fmt.Sprintf("+%d more motion candidates", motionCount-4))
	}
	detail := "no strong change candidates"
	if len(parts) > 0 {
		detail = strings.Join(parts, "; ")
	}
	out := fmt.Sprintf("picture change measured locally at %.1f fps: %s", roundTo(analysis.SampleFPS, 1), detail)
	if analysis.SamplingNote != "" {
		out += "; " + analysis.SamplingNote
	}
	return out
}
