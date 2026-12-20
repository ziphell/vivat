package timeline

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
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

// RunRenderCheck draws sample frames twice through the snapshot renderer and
// compares the encoded bytes: catches components that throw, draw nothing, or
// render differently at the same timestamp.
func RunRenderCheck(ctx context.Context, host *render.Host, arg string) ([]CheckIssue, *CheckRenderInfo, error) {
	if host == nil {
		return []CheckIssue{{Severity: "error", Code: "no-renderer", Message: "check --render needs the host picture renderer"}}, nil, nil
	}
	doc, _, err := Load(arg)
	if err != nil {
		return nil, nil, err
	}
	total := doc.Duration()
	issues := make([]CheckIssue, 0)
	add := func(severity, code, message string) {
		issues = append(issues, CheckIssue{Severity: severity, Code: code, Message: message})
	}
	times := make([]float64, 0)
	motionCount := 0
	for ti := range doc.Tracks {
		for oi := range doc.Tracks[ti].Overlays {
			item := &doc.Tracks[ti].Overlays[oi]
			if item.Kind != "motion" {
				continue
			}
			if motionCount >= 2 {
				break
			}
			motionCount++
			for _, fraction := range []float64{1.0 / 3.0, 2.0 / 3.0} {
				at := item.At + item.For*fraction
				at = math.Min(math.Max(0, total-1e-3), at)
				rounded := math.Round(at*1000) / 1000
				dup := false
				for _, seen := range times {
					if math.Abs(seen-rounded) < 1e-3 {
						dup = true
						break
					}
				}
				if !dup {
					times = append(times, rounded)
				}
			}
		}
	}
	if len(times) == 0 {
		times = append(times, 0)
	}
	frames := make([]CheckRenderFrame, 0, len(times))
	for _, at := range times {
		label := fmt.Sprintf("at %ss", trimFloat(at))
		first, aerr := Snapshot(ctx, host, SnapshotOptions{DocumentPath: arg, Doc: doc, At: at, MaxEdge: 480, Timeout: 60 * time.Second})
		if aerr != nil {
			add("error", "render-failed", fmt.Sprintf("%s: frame did not render: %v", label, aerr))
			continue
		}
		second, berr := Snapshot(ctx, host, SnapshotOptions{DocumentPath: arg, Doc: doc, At: at, MaxEdge: 480, Timeout: 60 * time.Second})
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
