package recording

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// TimelinePicture is the cut's composition size, reported with an analysis.
type TimelinePicture struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// TimelineMotionResult is the same measurement shape as MotionAnalysis plus the cut's metadata.
type TimelineMotionResult struct {
	MotionAnalysis
	Name      string          `json:"name,omitempty"`
	Source    string          `json:"source,omitempty"`
	Picture   TimelinePicture `json:"picture"`
	FrameRate float64         `json:"frameRate,omitempty"`
	Warnings  []string        `json:"warnings,omitempty"`
}

func timelineHasContent(doc *timeline.Document) bool {
	for _, tr := range doc.Tracks {
		if len(tr.Clips) > 0 || len(tr.Overlays) > 0 {
			return true
		}
	}
	return false
}

// AnalyzeTimeline measures picture change on a timeline without exporting it: frames are drawn by
// the same compositor Snapshot uses and scored with the same classifier as Analyze.
func AnalyzeTimeline(ctx context.Context, host *render.Host, sourcePath string, opts MotionOptions) (*TimelineMotionResult, error) {
	if host == nil {
		return nil, errors.New("timeline motion analysis needs the system Chromium render host")
	}
	doc, _, err := timeline.Load(sourcePath)
	if err != nil {
		return nil, err
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	if !timelineHasContent(doc) {
		return nil, fmt.Errorf("%s is an empty timeline — add a clip before analyzing it", sourcePath)
	}
	total := doc.Duration()
	if total <= 0 {
		return nil, fmt.Errorf("timeline %s has no duration to analyze", sourcePath)
	}
	start := opts.Start
	if start < 0 {
		start = 0
	}
	end := opts.End
	if end <= 0 || end > total {
		end = total
	}
	if start >= end {
		return nil, fmt.Errorf("empty window: start %.3fs >= end %.3fs", start, end)
	}
	fps := opts.FPS
	if fps <= 0 {
		fps = MotionDefaultFPS
	}
	fps = math.Min(10, math.Max(0.1, fps))
	maxEdge := opts.MaxEdge
	if maxEdge <= 0 {
		maxEdge = MotionDefaultMaxEdge
	}
	maxEdge = int(math.Min(1024, math.Max(64, float64(maxEdge))))
	threshold := opts.Threshold
	if threshold <= 0 {
		threshold = MotionDefaultThreshold
	}
	threshold = math.Min(1, math.Max(0.01, threshold))
	maxSamples := opts.MaxSamples
	if maxSamples <= 0 {
		maxSamples = MotionDefaultMaxSamples
	}
	maxSamples = int(math.Min(1000, math.Max(10, float64(maxSamples))))

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	step := int64(math.Max(50, math.Round(1000/fps)))
	durationMs := int64(math.Round(total * 1000))
	rangeStart := int64(math.Round(math.Max(0, start) * 1000))
	rangeEnd := int64(math.Round(math.Min(total, end) * 1000))
	if rangeStart < 0 {
		rangeStart = 0
	}
	if rangeEnd > durationMs {
		rangeEnd = durationMs
	}
	times, stride := planMotionSampleTimes(rangeStart, rangeEnd, step, maxSamples)

	acc := newMotionAccumulator()
	warnings := make([]string, 0)
	seenWarn := map[string]bool{}
	perFrameTimeout := 30 * time.Second
	for _, tMs := range times {
		at := float64(tMs) / 1000
		if at > total-0.001 {
			at = math.Max(0, total-0.001)
		}
		if at < 0 {
			at = 0
		}
		res, serr := timeline.Snapshot(ctx, host, timeline.SnapshotOptions{
			DocumentPath: sourcePath, Doc: doc, At: at, MaxEdge: maxEdge, Timeout: perFrameTimeout,
		})
		if serr != nil {
			return nil, fmt.Errorf("frame at %.2fs: %w", at, serr)
		}
		for _, w := range res.Warnings {
			if w != "" && !seenWarn[w] {
				seenWarn[w] = true
				warnings = append(warnings, w)
			}
		}
		img, derr := decodeMotionImage(res.Image)
		if derr != nil {
			return nil, fmt.Errorf("decode frame at %.2fs: %w", at, derr)
		}
		if aerr := acc.add(int64(math.Round(at*1000)), img); aerr != nil {
			return nil, fmt.Errorf("measure frame at %.2fs: %w", at, aerr)
		}
	}
	raw := acc.raw(durationMs, 1000/float64(step), stride, threshold, stride > step)
	analysis := ClassifyMotion(raw)
	name := strings.TrimSpace(doc.Name)
	if name == "" {
		name = filepath.Base(timeline.SourceDir(sourcePath))
	}
	return &TimelineMotionResult{
		MotionAnalysis: analysis,
		Name:           name,
		Source:         sourcePath,
		Picture:        TimelinePicture{Width: doc.Width, Height: doc.Height},
		FrameRate:      doc.FPS,
		Warnings:       warnings,
	}, nil
}

// TimelineFrames extracts frames from a timeline project as stored assets, using the same
// timeline / changes / auto selection as Frames does for a video file.
func TimelineFrames(ctx context.Context, host *render.Host, sourcePath string, opts FramesOptions) ([]Frame, error) {
	if host == nil {
		return nil, errors.New("frame extraction needs the system Chromium render host")
	}
	doc, _, err := timeline.Load(sourcePath)
	if err != nil {
		return nil, err
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	if !timelineHasContent(doc) {
		return nil, fmt.Errorf("%s is an empty timeline — add a clip before sampling frames", sourcePath)
	}
	duration := doc.Duration()
	if duration <= 0 {
		return nil, fmt.Errorf("timeline %s has no duration", sourcePath)
	}
	end := opts.End
	if end <= 0 || end > duration {
		end = duration
	}
	start := opts.Start
	if start < 0 {
		start = 0
	}
	if start >= end {
		return nil, fmt.Errorf("empty window: start %.3fs >= end %.3fs", start, end)
	}
	endT := end - frameTailMargin
	if endT < start {
		endT = start
	}
	clampT := func(t float64) float64 {
		if t < start {
			t = start
		}
		if t > endT {
			t = endT
		}
		if t > duration-frameTailMargin {
			t = math.Max(0, duration-frameTailMargin)
		}
		return math.Round(t*1000) / 1000
	}
	perTimeout := opts.Timeout
	if perTimeout <= 0 {
		perTimeout = 60 * time.Second
	}
	store := assets.NewStore(config.Home())
	outDir := ""
	if !opts.Save {
		d, derr := config.ScratchDir(opts.OutDir, "frames")
		if derr != nil {
			return nil, derr
		}
		outDir = d
	}
	frameSeq := 0
	finishFrame := func(at float64, res *timeline.SnapshotResult) (Frame, error) {
		atR := math.Round(at*1000) / 1000
		if !opts.Save {
			name := fmt.Sprintf("frame-%04d_%.3fs%s", frameSeq, atR, frameFileExt(res.Mime))
			frameSeq++
			dst := filepath.Join(outDir, name)
			if werr := os.WriteFile(dst, res.Image, 0o644); werr != nil {
				return Frame{}, werr
			}
			return Frame{At: atR, Path: dst, Width: res.Width, Height: res.Height, Mime: res.Mime}, nil
		}
		name := filepath.Base(sourcePath)
		if n := strings.TrimSpace(doc.Name); n != "" {
			name = n
		}
		asset, perr := store.PutBytes(res.Image, res.Mime, assets.Source{Kind: "recording", Name: name})
		if perr != nil {
			return Frame{}, perr
		}
		blob, _ := store.BlobPath(asset.ID)
		if abs, aerr := pathx.Abs(blob); aerr == nil {
			blob = abs
		}
		return Frame{At: atR, Asset: asset, Path: blob, Width: res.Width, Height: res.Height, Mime: res.Mime}, nil
	}
	snapOpts := timeline.SnapshotOptions{DocumentPath: sourcePath, Doc: doc, MaxEdge: opts.MaxEdge, Timeout: perTimeout}
	capture := func(at float64) (Frame, error) {
		if cerr := ctx.Err(); cerr != nil {
			return Frame{}, cerr
		}
		res, serr := timeline.Snapshot(ctx, host, timeline.SnapshotOptions{
			DocumentPath: snapOpts.DocumentPath, Doc: snapOpts.Doc, At: at, MaxEdge: snapOpts.MaxEdge, Timeout: snapOpts.Timeout,
		})
		if serr != nil {
			return Frame{}, fmt.Errorf("frame at %.2fs: %w", at, serr)
		}
		return finishFrame(at, res)
	}
	captureMany := func(times []float64) ([]Frame, error) {
		if len(times) == 0 {
			return nil, nil
		}
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}
		results, serr := timeline.SnapshotTimes(ctx, host, snapOpts, times)
		if serr != nil {
			return nil, fmt.Errorf("snapshot frames: %w", serr)
		}
		out := make([]Frame, 0, len(results))
		for i, res := range results {
			fr, ferr := finishFrame(times[i], res)
			if ferr != nil {
				return out, fmt.Errorf("frame at %.2fs: %w", times[i], ferr)
			}
			out = append(out, fr)
		}
		return out, nil
	}
	return sampleFrameSet(ctx, opts, duration, start, end, endT, clampT, capture, captureMany)
}
