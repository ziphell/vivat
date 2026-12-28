package timeline

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// BeatPoint is one point on a fitted beat grid (time in source or timeline seconds).
type BeatPoint struct {
	Time     float64 `json:"time"`
	Strength float64 `json:"strength"`
	Index    int     `json:"index"`
}

// BeatSection is a coarse energy section of the analysed audio (heuristic):
// intro, build, drop, break, sustain or outro, in source seconds.
type BeatSection struct {
	Start  float64 `json:"start"`
	End    float64 `json:"end"`
	Label  string  `json:"label"`
	Energy float64 `json:"energy"` // mean relative energy 0..1 in the section
}

// BeatAnalysis is the answer of AnalyzeBeats (and of `vivat timeline beats`).
type BeatAnalysis struct {
	BPM        float64     `json:"bpm"`
	Confidence float64     `json:"confidence"`
	Duration   float64     `json:"duration"`
	Onsets     []float64   `json:"onsets"`
	Beats      []BeatPoint `json:"beats"`
	Downbeats  []float64   `json:"downbeats"`
	// Sections and Drops are a coarse energy segmentation (intro / build /
	// drop / outro …) for placing cut points; they are heuristic hints.
	Sections []BeatSection `json:"sections,omitempty"`
	Drops    []float64     `json:"drops,omitempty"`
	// Warning is set when onset detection was unreliable (e.g. dense vocals),
	// the result came from the autocorrelation fallback, or the confidence is
	// too low to trust the grid.
	Warning string `json:"warning,omitempty"`
}

// BeatAnalyzeOptions tunes AnalyzeBeats; zero values pick the defaults.
type BeatAnalyzeOptions struct {
	BucketSeconds float64
	Sensitivity   float64 // 0 strict .. 1 loose (default 0.5)
	MinBPM        float64 // default 60
	MaxBPM        float64 // default 200
	Window        int     // buckets each side for the adaptive threshold (default 50)
	MinSpacing    float64 // seconds between onsets (default 0.1)
}

// AnalyzeBeats finds onsets, a tempo and a beat grid from an RMS envelope
// (onset detector + tempo/beat-grid estimation).
func AnalyzeBeats(levels []float64, opts BeatAnalyzeOptions) BeatAnalysis {
	step := opts.BucketSeconds
	count := len(levels)
	empty := func(duration float64) BeatAnalysis {
		return BeatAnalysis{Onsets: []float64{}, Beats: []BeatPoint{}, Downbeats: []float64{}, Duration: duration}
	}
	if !(step > 0) || count < 8 {
		d := 0.0
		if step > 0 {
			d = float64(count) * step
		}
		return empty(d)
	}
	duration := float64(count) * step
	sensitivity := 0.5
	if opts.Sensitivity > 0 {
		sensitivity = clampF(opts.Sensitivity, 0, 1)
	}
	window := opts.Window
	if window <= 0 {
		window = 50
	}
	minBPM := opts.MinBPM
	if minBPM <= 0 {
		minBPM = 60
	}
	maxBPM := opts.MaxBPM
	if maxBPM <= 0 {
		maxBPM = 200
	}
	if maxBPM < minBPM+1 {
		maxBPM = minBPM + 1
	}
	minSpacing := opts.MinSpacing
	if minSpacing <= 0 {
		minSpacing = 0.1
	}
	if minSpacing < step {
		minSpacing = step
	}

	// five-bucket smoothing
	smooth := make([]float64, count)
	for i := 0; i < count; i++ {
		sum := 0.0
		used := 0
		for j := i - 2; j <= i+2; j++ {
			if j < 0 || j >= count {
				continue
			}
			sum += levels[j]
			used++
		}
		if used > 0 {
			smooth[i] = sum / float64(used)
		}
	}
	loudest := 0.0
	for _, v := range smooth {
		if v > loudest {
			loudest = v
		}
	}
	if !(loudest > 0) {
		return empty(duration)
	}
	floor := loudest * 0.08

	thresholds := make([]float64, count)
	for i := 0; i < count; i++ {
		start := max(0, i-window)
		end := min(count, i+window+1)
		median := medianOf(smooth, start, end)
		sum := 0.0
		for j := start; j < end; j++ {
			sum += smooth[j]
		}
		span := float64(max(1, end-start))
		mean := sum / span
		thresholds[i] = (median + (mean-median)*(1-sensitivity)) * (1.5 - sensitivity*0.5)
	}

	minFrames := int(math.Round(minSpacing / step))
	if minFrames < 1 {
		minFrames = 1
	}
	onsets := make([]float64, 0)
	lastOnsetFrame := -minFrames
	for i := 1; i < count-1; i++ {
		value := smooth[i]
		if value < floor {
			continue
		}
		if !(value > smooth[i-1] && value >= smooth[i+1]) {
			continue
		}
		threshold := thresholds[i]
		if value < threshold {
			continue
		}
		if value-smooth[i-1] < threshold*0.3 {
			continue
		}
		if i-lastOnsetFrame < minFrames {
			continue
		}
		onsets = append(onsets, float64(i)*step)
		lastOnsetFrame = i
	}
	// Tempo vote: the most common gap, with half/double tempo weighted weaker.
	minInterval := 60 / maxBPM
	maxInterval := 60 / minBPM
	bpm := 0.0
	fallbackConfidence := 0.0
	warning := ""
	if len(onsets) >= 4 {
		votes := map[float64]float64{}
		vote := func(bpm, weight float64) {
			if math.IsNaN(bpm) || math.IsInf(bpm, 0) || bpm < minBPM || bpm > maxBPM {
				return
			}
			votes[bpm] += weight
		}
		for i := 1; i < len(onsets); i++ {
			gap := onsets[i] - onsets[i-1]
			if gap < minInterval || gap > maxInterval {
				continue
			}
			vote(math.Round(60/gap), 1)
			vote(math.Round(120/gap), 0.5)
			vote(math.Round(30/gap), 0.3)
		}
		best := 0.0
		for candidate, score := range votes {
			if score > best {
				best = score
				bpm = candidate
			}
		}
	}
	if bpm == 0 {
		// Vocal-heavy or compressed music can hide clean onset peaks; fall back
		// to autocorrelation of the smoothed RMS envelope instead of returning 0.
		if fb, fc, ok := estimateTempoByAutocorrelation(smooth, step, minBPM, maxBPM); ok {
			bpm = fb
			fallbackConfidence = fc
			warning = "no clear onsets detected; BPM estimated by autocorrelation fallback (approximate)"
		} else {
			out := empty(duration)
			out.Onsets = onsets
			out.Warning = "no clear beat detected (too few onsets and weak periodicity; try --sensitivity 0.7 or inspect the audio)"
			return out
		}
	}

	interval := 60 / bpm
	first := 0.0
	if len(onsets) > 0 {
		first = onsets[0]
		first -= math.Round(first/interval) * interval
		for first < 0 {
			first += interval
		}
	} else {
		first = bestBeatPhase(smooth, step, interval)
	}
	beats := make([]BeatPoint, 0)
	cursor := 0
	strengthAt := func(t float64, snapped bool) float64 {
		idx := int(math.Round(t / step))
		if idx < 0 {
			idx = 0
		}
		if idx >= count {
			idx = count - 1
		}
		val := smooth[idx]
		for _, delta := range []int{-1, 1} {
			if j := idx + delta; j >= 0 && j < count && smooth[j] > val {
				val = smooth[j]
			}
		}
		span := loudest - floor
		if span <= 0 {
			if snapped {
				return 0.8
			}
			return 0.3
		}
		s := clampF((val-floor)/span, 0.02, 1)
		if snapped && s < 0.15 {
			s = 0.15
		}
		return math.Round(s*100) / 100
	}
	for i := 0; first+float64(i)*interval <= duration+1e-6; i++ {
		at := first + float64(i)*interval
		for cursor+1 < len(onsets) && onsets[cursor+1] <= at {
			cursor++
		}
		snapped := 0.0
		found := false
		for _, ci := range []int{cursor, cursor + 1} {
			if ci < 0 || ci >= len(onsets) {
				continue
			}
			cand := onsets[ci]
			if math.Abs(cand-at) <= interval*0.3 {
				snapped = cand
				found = true
				break
			}
		}
		t := at
		if found {
			t = snapped
		}
		// Strength is a continuous 0..1 salience: the envelope level at the beat
		// relative to the track's loudest smoothed peak (not a two-step flag).
		strength := strengthAt(t, found)
		beats = append(beats, BeatPoint{Time: t, Strength: strength, Index: i})
	}
	// bars: every fourth beat starting at the first strong beat
	barStart := 0
	for i, b := range beats {
		if b.Strength >= 0.7 {
			barStart = i
			break
		}
	}
	downbeats := make([]float64, 0)
	for i, b := range beats {
		if i >= barStart && (i-barStart)%4 == 0 {
			downbeats = append(downbeats, b.Time)
		}
	}
	expected := duration * bpm / 60
	confidence := fallbackConfidence
	if confidence <= 0 && expected > 0 {
		confidence = clampF(1-math.Abs(expected-float64(len(onsets)))/expected, 0, 1)
	}
	if warning != "" && confidence > 0.6 {
		confidence = 0.6
	}
	if confidence < beatLowConfidence {
		low := fmt.Sprintf("low beat confidence (%.2f): the detected tempo/grid may not match the music — verify against frames/onsets, try --sensitivity 0.7, or place cuts manually", confidence)
		if warning == "" {
			warning = low
		} else if !strings.Contains(warning, "low beat confidence") {
			warning += "; " + low
		}
	}
	sections, drops := beatSections(smooth, step, downbeats, beats)
	return BeatAnalysis{BPM: bpm, Confidence: confidence, Duration: duration, Onsets: onsets, Beats: beats, Downbeats: downbeats, Sections: sections, Drops: drops, Warning: warning}
}

// beatLowConfidence is the confidence below which the beat grid gets a warning.
const beatLowConfidence = 0.35

// beatSections splits the envelope into bar-sized energy buckets and labels
// them coarsely: leading quiet bars are intro, bars that rise are build, bars
// near the loudest level are drop, trailing quiet bars are outro. Labels are
// heuristics (energy only); drops lists the start time of each drop section.
func beatSections(levels []float64, step float64, downbeats []float64, beats []BeatPoint) ([]BeatSection, []float64) {
	duration := float64(len(levels)) * step
	if len(levels) == 0 || !(step > 0) || duration <= 0 {
		return nil, nil
	}
	// Bar boundaries from downbeats (fall back to every 4th beat, then 2s).
	var bounds []float64
	if len(downbeats) >= 2 {
		bounds = append(bounds, downbeats...)
	} else if len(beats) >= 4 {
		for i := 0; i+3 < len(beats); i += 4 {
			bounds = append(bounds, beats[i].Time)
		}
	}
	if len(bounds) < 2 {
		stepBar := 2.0
		bounds = bounds[:0]
		for t := 0.0; t < duration-1e-9; t += stepBar {
			bounds = append(bounds, t)
		}
	}
	if len(bounds) < 2 {
		return nil, nil
	}
	if bounds[0] > 1e-6 {
		bounds = append([]float64{0}, bounds...)
	}
	bounds = append(bounds, duration)
	energyAt := func(from, to float64) float64 {
		i0 := int(math.Floor(from / step))
		i1 := int(math.Ceil(to / step))
		if i0 < 0 {
			i0 = 0
		}
		if i1 > len(levels) {
			i1 = len(levels)
		}
		if i1 <= i0 {
			return 0
		}
		sum := 0.0
		for i := i0; i < i1; i++ {
			sum += levels[i]
		}
		return sum / float64(i1-i0)
	}
	energies := make([]float64, 0, len(bounds)-1)
	peak := 0.0
	for i := 0; i+1 < len(bounds); i++ {
		e := energyAt(bounds[i], bounds[i+1])
		energies = append(energies, e)
		if e > peak {
			peak = e
		}
	}
	if peak <= 0 {
		return nil, nil
	}
	norm := make([]float64, len(energies))
	for i, e := range energies {
		norm[i] = e / peak
	}
	labels := make([]string, len(norm))
	firstDrop := -1
	for i := range norm {
		if norm[i] >= 0.8 {
			firstDrop = i
			break
		}
	}
	lastDrop := -1
	for i := range norm {
		if norm[i] >= 0.8 {
			lastDrop = i
		}
	}
	prev := 0.0
	for i, e := range norm {
		switch {
		case firstDrop >= 0 && i >= firstDrop && i <= lastDrop && e >= 0.8:
			labels[i] = "drop"
		case firstDrop < 0 || i < firstDrop:
			if e >= 0.55 || (prev > 0 && e >= prev*1.25 && e >= 0.25) {
				labels[i] = "build"
			} else {
				labels[i] = "intro"
			}
		case lastDrop >= 0 && i > lastDrop && e < 0.55:
			labels[i] = "outro"
		case e >= 0.6:
			labels[i] = "sustain"
		case prev > 0 && e >= prev*1.2:
			labels[i] = "build"
		case e < 0.55:
			labels[i] = "break"
		default:
			labels[i] = "sustain"
		}
		prev = e
	}
	var sections []BeatSection
	var drops []float64
	for i := 0; i < len(labels); {
		j := i
		sum := 0.0
		for j < len(labels) && labels[j] == labels[i] {
			sum += norm[j]
			j++
		}
		mean := math.Round(sum/float64(j-i)*100) / 100
		sections = append(sections, BeatSection{Start: bounds[i], End: bounds[j], Label: labels[i], Energy: mean})
		if labels[i] == "drop" {
			drops = append(drops, math.Round(bounds[i]*100)/100)
		}
		i = j
	}
	return sections, drops
}

// estimateTempoByAutocorrelation finds the dominant periodicity of a smoothed
// RMS envelope in the BPM range. It is used when onset peaks are too sparse or
// noisy (e.g. dense vocal mixes).
func estimateTempoByAutocorrelation(levels []float64, step, minBPM, maxBPM float64) (float64, float64, bool) {
	n := len(levels)
	if n < 16 || !(step > 0) || !(maxBPM > minBPM) {
		return 0, 0, false
	}
	mean := 0.0
	for _, v := range levels {
		mean += v
	}
	mean /= float64(n)
	x := make([]float64, n)
	energy := 0.0
	for i, v := range levels {
		x[i] = v - mean
		energy += x[i] * x[i]
	}
	if !(energy > 0) {
		return 0, 0, false
	}
	minLag := int(math.Round((60 / maxBPM) / step))
	maxLag := int(math.Round((60 / minBPM) / step))
	if minLag < 1 {
		minLag = 1
	}
	if maxLag > n/2 {
		maxLag = n / 2
	}
	if maxLag <= minLag {
		return 0, 0, false
	}
	bestLag, bestCorr := 0, 0.0
	for lag := minLag; lag <= maxLag; lag++ {
		sum, ea, eb := 0.0, 0.0, 0.0
		limit := n - lag
		for i := 0; i < limit; i++ {
			a, b := x[i], x[i+lag]
			sum += a * b
			ea += a * a
			eb += b * b
		}
		if ea <= 1e-12 || eb <= 1e-12 {
			continue
		}
		corr := sum / math.Sqrt(ea*eb)
		if corr > bestCorr {
			bestCorr = corr
			bestLag = lag
		}
	}
	if bestLag == 0 || bestCorr < 0.12 {
		return 0, 0, false
	}
	bpm := 60 / (float64(bestLag) * step)
	if bpm < minBPM || bpm > maxBPM {
		return 0, 0, false
	}
	return math.Round(bpm*10) / 10, clampF(bestCorr, 0, 1), true
}

// bestBeatPhase picks the phase (in seconds) whose beat grid has the highest
// summed RMS energy when no clean onsets are available.
func bestBeatPhase(levels []float64, step, interval float64) float64 {
	if len(levels) == 0 || !(step > 0) || !(interval > 0) {
		return 0
	}
	stepsPerBeat := interval / step
	if stepsPerBeat < 1 {
		return 0
	}
	maxOff := int(math.Ceil(stepsPerBeat))
	if maxOff < 1 {
		maxOff = 1
	}
	bestOff, bestScore := 0, math.Inf(-1)
	for off := 0; off < maxOff; off++ {
		score := 0.0
		for k := 0; ; k++ {
			idx := int(math.Round(float64(off) + float64(k)*stepsPerBeat))
			if idx >= len(levels) {
				break
			}
			score += levels[idx]
		}
		if score > bestScore {
			bestScore = score
			bestOff = off
		}
	}
	return float64(bestOff) * step
}

func medianOf(values []float64, start, end int) float64 {
	if end > len(values) {
		end = len(values)
	}
	if start < 0 {
		start = 0
	}
	slice := append([]float64(nil), values[start:end]...)
	sort.Float64s(slice)
	if len(slice) == 0 {
		return 0
	}
	mid := len(slice) / 2
	if len(slice)%2 == 1 {
		return slice[mid]
	}
	return (slice[mid-1] + slice[mid]) / 2
}

func defaultF(v, def float64) float64 {
	if v == 0 {
		return def
	}
	return v
}

// BeatTimes is the cheap beat detector (rises in level, no tempo; same algorithm as beats.ts).
func BeatTimes(peaks []float64, bucketSeconds, minSpacing, sensitivity float64, window int, from, to float64) []float64 {
	step := bucketSeconds
	if !(step > 0) || len(peaks) < 3 {
		return []float64{}
	}
	spacing := math.Max(step, defaultF(minSpacing, 0.25))
	margin := math.Max(1, defaultF(sensitivity, 1.4))
	win := window
	if win <= 0 {
		win = 8
	}
	if to == 0 {
		to = math.Inf(1)
	}
	loudest := 0.0
	for _, v := range peaks {
		if v > loudest {
			loudest = v
		}
	}
	if !(loudest > 0) {
		return []float64{}
	}
	floor := loudest * 0.08
	found := make([]float64, 0)
	for i := win; i < len(peaks)-win; i++ {
		value := peaks[i]
		if value < floor || value <= peaks[i-1] {
			continue
		}
		baseline := 0.0
		for j := i - win; j <= i+win; j++ {
			if j >= 0 && j < len(peaks) {
				baseline += peaks[j]
			}
		}
		baseline /= float64(2*win + 1)
		if value < baseline*margin {
			continue
		}
		time := float64(i) * step
		if time < from || time > to {
			continue
		}
		if n := len(found); n > 0 && time-found[n-1] < spacing {
			lastIndex := int(math.Round(found[n-1] / step))
			if lastIndex >= 0 && lastIndex < len(peaks) && value > peaks[lastIndex] {
				found[n-1] = time
			}
			continue
		}
		found = append(found, time)
	}
	return found
}

// CutPointsFromBeats picks the moments a beat-driven arrangement cuts at.
func CutPointsFromBeats(a BeatAnalysis, mode string, sensitivity float64, beatsPerCut int, start float64) []float64 {
	if start < 0 {
		start = 0
	}
	if sensitivity <= 0 || sensitivity > 1 {
		sensitivity = 0.5
	}
	var chosen []float64
	switch mode {
	case "downbeats":
		chosen = a.Downbeats
	case "segments":
		every := beatsPerCut
		if every < 2 {
			every = 4
		}
		for i, b := range a.Beats {
			if i%every == 0 {
				chosen = append(chosen, b.Time)
			}
		}
	default:
		strength := 1 - sensitivity
		for _, b := range a.Beats {
			if b.Strength >= strength {
				chosen = append(chosen, b.Time)
			}
		}
	}
	points := []float64{start}
	for _, t := range chosen {
		if t > start+1e-6 {
			points = append(points, t)
		}
	}
	sort.Float64s(points)
	unique := make([]float64, 0, len(points))
	for _, p := range points {
		if len(unique) == 0 || p-unique[len(unique)-1] > 1e-6 {
			unique = append(unique, p)
		}
	}
	return unique
}

// ClipBeatsOf maps a source's beat analysis onto the timeline where the clip uses it.
func ClipBeatsOf(start, in, duration, speed float64, a BeatAnalysis) BeatAnalysis {
	if speed <= 0 {
		speed = 1
	}
	from := in
	to := in + duration*speed
	inside := func(t float64) bool { return t >= from-1e-9 && t <= to+1e-9 }
	mapTime := func(t float64) float64 { return start + (t-from)/speed }
	out := BeatAnalysis{BPM: a.BPM, Confidence: a.Confidence, Duration: duration}
	out.Onsets = make([]float64, 0)
	for _, t := range a.Onsets {
		if inside(t) {
			out.Onsets = append(out.Onsets, mapTime(t))
		}
	}
	out.Beats = make([]BeatPoint, 0)
	for _, b := range a.Beats {
		if inside(b.Time) {
			out.Beats = append(out.Beats, BeatPoint{Time: mapTime(b.Time), Strength: b.Strength, Index: b.Index})
		}
	}
	out.Downbeats = make([]float64, 0)
	for _, t := range a.Downbeats {
		if inside(t) {
			out.Downbeats = append(out.Downbeats, mapTime(t))
		}
	}
	return out
}

// ------------------------------------------------------------------ arrangement

// ArrangeSource is one source for ArrangeOnCutPoints.
type ArrangeSource struct {
	Src      string
	Duration float64
}

// ArrangeOptions tunes ArrangeOnCutPoints.
type ArrangeOptions struct {
	CutPoints       []float64
	Sources         []ArrangeSource
	MinClipDuration float64
	MaxClipDuration float64
	Start           float64
	TotalDuration   float64 // 0 = unbounded
	InPoint         string  // "walk" (default) | "hold"
}

// ArrangedClip is one planned clip.
type ArrangedClip struct {
	Src      string
	Start    float64
	In       float64
	Duration float64
	CutIndex int
}

// ArrangePlan is the answer of ArrangeOnCutPoints.
type ArrangePlan struct {
	Clips     []ArrangedClip
	Skipped   int
	Shortened int
}

// ArrangeOnCutPoints turns a beat grid into clips (same arrangement as the browser timeline's arrange.ts).
func ArrangeOnCutPoints(opts ArrangeOptions) ArrangePlan {
	plan := ArrangePlan{Clips: []ArrangedClip{}}
	if len(opts.Sources) == 0 {
		return plan
	}
	minClip := opts.MinClipDuration
	if minClip == 0 {
		minClip = 0.3
	}
	minClip = math.Max(0.02, minClip)
	maxClip := opts.MaxClipDuration
	if maxClip == 0 {
		maxClip = 10
	}
	if maxClip < minClip {
		maxClip = minClip
	}
	start := opts.Start
	if start == 0 && len(opts.CutPoints) > 0 {
		start = opts.CutPoints[0]
	}
	if start < 0 {
		start = 0
	}
	end := math.Inf(1)
	if opts.TotalDuration > 0 && opts.TotalDuration >= start {
		end = opts.TotalDuration
	}
	seen := map[float64]bool{}
	ordered := make([]float64, 0, len(opts.CutPoints))
	for _, p := range opts.CutPoints {
		if math.IsNaN(p) || math.IsInf(p, 0) || p < start-1e-6 {
			continue
		}
		key := math.Round(p*1e6) / 1e6
		if seen[key] {
			continue
		}
		seen[key] = true
		ordered = append(ordered, p)
	}
	sort.Float64s(ordered)
	points := ordered
	if len(ordered) == 0 || math.Abs(ordered[0]-start) >= 1e-6 {
		points = append([]float64{start}, ordered...)
	}
	accepted := make([]float64, 0)
	for _, p := range points {
		if len(accepted) == 0 || p-accepted[len(accepted)-1] >= minClip-1e-9 {
			accepted = append(accepted, p)
		}
	}
	plan.Skipped = len(points) - len(accepted)
	turn := 0
	sequence := 0
	for cutIndex := 0; cutIndex < len(accepted)-1; cutIndex++ {
		from := accepted[cutIndex]
		if from >= end {
			break
		}
		to := math.Min(accepted[cutIndex+1], end)
		gap := to - from
		if gap < minClip-1e-9 {
			continue
		}
		wanted := math.Min(gap, maxClip)
		chosen := -1
		for tries := 0; tries < len(opts.Sources); tries++ {
			idx := (turn + tries) % len(opts.Sources)
			if opts.Sources[idx].Duration >= wanted {
				chosen = idx
				break
			}
		}
		duration := wanted
		if chosen < 0 {
			longest := 0
			for i := 1; i < len(opts.Sources); i++ {
				if opts.Sources[i].Duration > opts.Sources[longest].Duration {
					longest = i
				}
			}
			chosen = longest
			duration = math.Min(wanted, opts.Sources[longest].Duration)
			if duration < minClip-1e-9 {
				continue
			}
			plan.Shortened++
		}
		source := opts.Sources[chosen]
		room := math.Max(0, source.Duration-duration)
		offset := 0.0
		if opts.InPoint != "hold" && room > 0 {
			offset = math.Mod(float64(sequence)*duration, room)
		}
		inPoint := math.Min(room, math.Max(0, offset))
		plan.Clips = append(plan.Clips, ArrangedClip{Src: source.Src, Start: from, In: inPoint, Duration: duration, CutIndex: cutIndex})
		sequence++
		turn = chosen + 1
	}
	return plan
}

// ------------------------------------------------------------------ ducking

// DuckingPresets mirrors the timeline engine's DUCKING_PRESETS (SourceTrackID is filled by the caller).
var DuckingPresets = map[string]DuckingSettings{
	"subtle":     {Threshold: -35, Reduction: 0.4, Attack: 0.15, Release: 0.5, HoldTime: 0.2},
	"moderate":   {Threshold: -30, Reduction: 0.6, Attack: 0.1, Release: 0.3, HoldTime: 0.2},
	"aggressive": {Threshold: -25, Reduction: 0.8, Attack: 0.05, Release: 0.2, HoldTime: 0.2},
	"podcast":    {Threshold: -28, Reduction: 0.75, Attack: 0.08, Release: 0.4, HoldTime: 0.3},
}

// DuckingEnvelope turns trigger peaks into volume keyframes (same as ducking.ts).
func DuckingEnvelope(peaks []float64, bucketSeconds, duration float64, settings DuckingSettings) []VolumePoint {
	if len(peaks) == 0 || duration <= 0 || bucketSeconds <= 0 {
		return nil
	}
	threshold := math.Pow(10, settings.Threshold/20)
	ducked := clampF(1-settings.Reduction, 0, 1)
	attack := math.Max(0.01, settings.Attack)
	release := math.Max(0.01, settings.Release)
	hold := math.Max(0, settings.HoldTime)

	points := []VolumePoint{{Time: 0, Value: 1}}
	gain := 1.0
	emitted := 1.0
	holdUntil := -1.0
	for i, rawPeak := range peaks {
		time := float64(i) * bucketSeconds
		if time >= duration {
			break
		}
		peak := math.Max(0, rawPeak)
		if peak > threshold {
			holdUntil = time + hold
		}
		target := 1.0
		if time <= holdUntil {
			target = ducked
		}
		rate := bucketSeconds / release
		if target < gain {
			rate = bucketSeconds / attack
		}
		gain += (target - gain) * clampF(rate, 0, 1)
		if math.Abs(gain-emitted) >= 0.01 {
			points = append(points, VolumePoint{Time: time, Value: gain})
			emitted = gain
		}
	}
	if gain < 1 {
		points = append(points, VolumePoint{Time: duration, Value: 1})
	}
	return points
}
