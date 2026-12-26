package timeline

import (
	"math"
	"sort"
)

// BeatPoint is one point on a fitted beat grid (time in source or timeline seconds).
type BeatPoint struct {
	Time     float64 `json:"time"`
	Strength float64 `json:"strength"`
	Index    int     `json:"index"`
}

// BeatAnalysis is the answer of AnalyzeBeats (and of `vivat timeline beats`).
type BeatAnalysis struct {
	BPM        float64     `json:"bpm"`
	Confidence float64     `json:"confidence"`
	Duration   float64     `json:"duration"`
	Onsets     []float64   `json:"onsets"`
	Beats      []BeatPoint `json:"beats"`
	Downbeats  []float64   `json:"downbeats"`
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
	if len(onsets) < 4 {
		out := empty(duration)
		out.Onsets = onsets
		return out
	}

	// Tempo vote: the most common gap, with half/double tempo weighted weaker.
	minInterval := 60 / maxBPM
	maxInterval := 60 / minBPM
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
	bpm, best := 0.0, 0.0
	for candidate, score := range votes {
		if score > best {
			best = score
			bpm = candidate
		}
	}
	if bpm == 0 {
		out := empty(duration)
		out.Onsets = onsets
		return out
	}

	interval := 60 / bpm
	first := onsets[0]
	first -= math.Round(first/interval) * interval
	for first < 0 {
		first += interval
	}
	beats := make([]BeatPoint, 0)
	cursor := 0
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
		strength := 0.5
		t := at
		if found {
			t = snapped
			strength = 1
		}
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
	confidence := 0.0
	if expected > 0 {
		confidence = clampF(1-math.Abs(expected-float64(len(onsets)))/expected, 0, 1)
	}
	return BeatAnalysis{BPM: bpm, Confidence: confidence, Duration: duration, Onsets: onsets, Beats: beats, Downbeats: downbeats}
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
