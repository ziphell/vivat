package timeline

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
)

const (
	// DefaultRenderCheckSamples is how many evenly spaced frames check --render
	// draws when no explicit sampling flags are given.
	DefaultRenderCheckSamples = 6
	// MaxRenderCheckFrames bounds one check --render pass.
	MaxRenderCheckFrames = 48
)

// CheckRenderFrame is one sampled frame's double-render result.
type CheckRenderFrame struct {
	Time      float64 `json:"time"`
	Bytes     int     `json:"bytes"`
	Identical bool    `json:"identical"`
}

// CheckRenderInfo is the answer of `check --render`.
type CheckRenderInfo struct {
	Times         []float64          `json:"times"`
	Deterministic bool               `json:"deterministic"`
	Frames        []CheckRenderFrame `json:"frames"`
}

// RenderCheckOptions controls which times check --render samples.
type RenderCheckOptions struct {
	Start   float64   `json:"start,omitempty"`   // range start (seconds)
	End     float64   `json:"end,omitempty"`     // range end (0 = timeline end)
	Every   float64   `json:"every,omitempty"`   // grid step; 0 = uniform Samples within [Start,End)
	At      []float64 `json:"at,omitempty"`      // explicit times; ignores Start/End/Every/Samples
	Samples int       `json:"samples,omitempty"` // uniform points when no Every/At (default 6)
}

// RenderCheckTimes resolves which timestamps a render check will sample.
// With no options it spreads DefaultRenderCheckSamples frames across the whole
// timeline (centres of equal slices, never only the opening seconds) and adds
// a representative time for every motion overlay; explicit options override that.
func RenderCheckTimes(doc *Document, opts RenderCheckOptions) ([]float64, error) {
	if doc == nil {
		return nil, errors.New("document is required")
	}
	total := doc.Duration()
	clamp := func(t float64) float64 {
		if t < 0 {
			return 0
		}
		if total > 0 && t > total-1e-3 {
			return math.Max(0, total-1e-3)
		}
		return t
	}
	round := func(t float64) float64 { return math.Round(t*1000) / 1000 }
	dedupeSorted := func(in []float64) []float64 {
		sort.Float64s(in)
		out := in[:0]
		for _, t := range in {
			if len(out) == 0 || math.Abs(out[len(out)-1]-t) >= 1e-3 {
				out = append(out, t)
			}
		}
		return out
	}

	if len(opts.At) > 0 {
		times := make([]float64, 0, len(opts.At))
		for _, t := range opts.At {
			if math.IsNaN(t) || math.IsInf(t, 0) || t < 0 {
				return nil, fmt.Errorf("sample time %v is invalid (need a non-negative number)", t)
			}
			if total > 0 && t > total+1e-9 {
				return nil, fmt.Errorf("sample time %v is beyond the timeline duration %v", t, total)
			}
			times = append(times, round(clamp(t)))
		}
		times = dedupeSorted(times)
		if len(times) > MaxRenderCheckFrames {
			return nil, fmt.Errorf("check --render takes at most %d frames (got %d)", MaxRenderCheckFrames, len(times))
		}
		return times, nil
	}

	samples := opts.Samples
	if samples <= 0 {
		samples = DefaultRenderCheckSamples
	}
	if samples > MaxRenderCheckFrames {
		return nil, fmt.Errorf("--samples must be between 1 and %d", MaxRenderCheckFrames)
	}
	start := opts.Start
	end := opts.End
	if end <= 0 {
		end = total
	}
	if start < 0 || opts.Every < 0 {
		return nil, errors.New("render check range values must be >= 0")
	}

	times := make([]float64, 0, samples+4)
	hasRange := opts.Start > 0 || opts.End > 0
	switch {
	case opts.Every > 0:
		if end <= start {
			return nil, fmt.Errorf("render check range is empty (start %v >= end %v)", start, end)
		}
		for t := start; t < end-1e-9; t += opts.Every {
			times = append(times, round(clamp(t)))
			if len(times) > MaxRenderCheckFrames {
				return nil, fmt.Errorf("check --render would need more than %d frames; increase --every or narrow --from/--to", MaxRenderCheckFrames)
			}
		}
	case hasRange:
		if end <= start {
			return nil, fmt.Errorf("render check range is empty (start %v >= end %v)", start, end)
		}
		span := end - start
		for i := 0; i < samples; i++ {
			t := start + span*(float64(i)+0.5)/float64(samples)
			times = append(times, round(clamp(t)))
		}
	default:
		if total > 0 {
			for i := 0; i < samples; i++ {
				t := total * (float64(i) + 0.5) / float64(samples)
				times = append(times, round(clamp(t)))
			}
		} else {
			times = append(times, 0)
		}
		// Keep operation-specific probes for every motion overlay so a throwing
		// component is caught even when its window is off-centre (e.g. a late act).
		for ti := range doc.Tracks {
			for oi := range doc.Tracks[ti].Overlays {
				item := &doc.Tracks[ti].Overlays[oi]
				if item.Kind != "motion" {
					continue
				}
				at := clamp(item.At + item.For*0.5)
				times = append(times, round(at))
			}
		}
	}
	times = dedupeSorted(times)
	if len(times) > MaxRenderCheckFrames {
		return nil, fmt.Errorf("check --render takes at most %d frames (got %d); reduce --samples", MaxRenderCheckFrames, len(times))
	}
	return times, nil
}

// RunRenderCheck draws sample frames twice through the snapshot renderer and
// compares the encoded bytes: catches components that throw, draw nothing, or
// render differently at the same timestamp.
func RunRenderCheck(ctx context.Context, host *render.Host, arg string) ([]CheckIssue, *CheckRenderInfo, error) {
	return RunRenderCheckWithOptions(ctx, host, arg, RenderCheckOptions{})
}

// RunRenderCheckWithOptions is RunRenderCheck with explicit sampling options.
func RunRenderCheckWithOptions(ctx context.Context, host *render.Host, arg string, opts RenderCheckOptions) ([]CheckIssue, *CheckRenderInfo, error) {
	if host == nil {
		return []CheckIssue{{Severity: "error", Code: "no-renderer", Message: "check --render needs the host picture renderer"}}, nil, nil
	}
	doc, _, err := Load(arg)
	if err != nil {
		return nil, nil, err
	}
	times, terr := RenderCheckTimes(doc, opts)
	if terr != nil {
		return nil, nil, terr
	}
	issues := make([]CheckIssue, 0)
	add := func(severity, code, message string) {
		issues = append(issues, CheckIssue{Severity: severity, Code: code, Message: message})
	}
	frames := make([]CheckRenderFrame, 0, len(times))
	snap := func(at float64) (*SnapshotResult, error) {
		res, serr := Snapshot(ctx, host, SnapshotOptions{DocumentPath: arg, Doc: doc, At: at, MaxEdge: 480, Timeout: 60 * time.Second})
		if serr != nil && ctx.Err() == nil && strings.Contains(strings.ToLower(serr.Error()), "devtools endpoint") {
			// One retry for a cold browser launch that did not expose its endpoint.
			res, serr = Snapshot(ctx, host, SnapshotOptions{DocumentPath: arg, Doc: doc, At: at, MaxEdge: 480, Timeout: 60 * time.Second})
		}
		return res, serr
	}
	for _, at := range times {
		label := fmt.Sprintf("at %ss", trimFloat(at))
		first, aerr := snap(at)
		if aerr != nil {
			add("error", "render-failed", fmt.Sprintf("%s: frame did not render: %v", label, aerr))
			continue
		}
		second, berr := snap(at)
		if berr != nil {
			add("error", "render-failed", fmt.Sprintf("%s: frame did not render: %v", label, berr))
			continue
		}
		identical := bytes.Equal(first.Image, second.Image)
		frames = append(frames, CheckRenderFrame{Time: at, Bytes: len(first.Image), Identical: identical})
		var motionFailure string
		for _, warning := range append(append([]string{}, first.Warnings...), second.Warnings...) {
			if strings.HasPrefix(warning, "motion ") {
				motionFailure = warning
				break
			}
		}
		if motionFailure != "" {
			add("error", "render-component-failed", fmt.Sprintf("%s: motion component failed: %s", label, motionFailure))
		}
		if !identical {
			add("error", "render-nondeterministic", fmt.Sprintf("%s: rendering twice produced different frames — the component is not deterministic", label))
		}
		if len(first.Image) < 500 {
			add("warning", "render-blank", fmt.Sprintf("%s: frame is suspiciously small (%d bytes) — the component may have drawn nothing", label, len(first.Image)))
		}
	}
	info := &CheckRenderInfo{Times: times, Deterministic: true, Frames: frames}
	for _, frame := range frames {
		if !frame.Identical {
			info.Deterministic = false
		}
	}
	return issues, info, nil
}
