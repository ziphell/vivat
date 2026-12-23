// Package videoops implements deterministic single-file video operations
// (trim, split, compress, crop, mute, extract audio) without requiring the
// caller to create a timeline. The heavy lifting reuses the existing local
// Chromium pipelines: recording.Mute (lossless MediaBunny remux),
// recording.AudioWithOptions and timeline.Export (WebCodecs).
package videoops

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/mediaref"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

const DefaultTimeout = 30 * time.Minute

// RenderOptions are shared encoder/output settings for video transforms.
type RenderOptions struct {
	Container   string        // mp4 | webm (default: keep source container family)
	Width       int           // output width in pixels (0 = source / preserve aspect)
	Height      int           // output height in pixels (0 = source / preserve aspect)
	FPS         float64       // output frame rate (0 = source)
	BitrateKbps int           // video bitrate in kbps (0 = quality default)
	Quality     string        // low | medium | high | very-high
	Timeout     time.Duration // whole render timeout (default 30m)
}

// Result is one stored video output asset.
type Result struct {
	Asset     assets.Asset `json:"asset"`
	Path      string       `json:"path"`
	Mime      string       `json:"mime"`
	Container string       `json:"container"`
	Bytes     int          `json:"bytes"`
	Width     int          `json:"width,omitempty"`
	Height    int          `json:"height,omitempty"`
	FPS       float64      `json:"fps,omitempty"`
	Bitrate   int          `json:"bitrate,omitempty"`
	Quality   string       `json:"quality,omitempty"`
	Duration  float64      `json:"duration,omitempty"`
	From      float64      `json:"from,omitempty"`
	To        float64      `json:"to,omitempty"`
}

// TrimOptions selects a [From, To] window of the source video.
type TrimOptions struct {
	From float64 // seconds (0 = start)
	To   float64 // seconds (0 = end of video)
	RenderOptions
}

// CompressOptions re-encodes the source at the requested size / frame rate /
// bitrate / quality. At least one of Width, Height, FPS, BitrateKbps, Quality
// or Container must be set.
type CompressOptions = RenderOptions

// CropOptions crops a pixel rectangle out of the source frame. X/Y/W/H are in
// source pixels; the output canvas defaults to the cropped size unless Width /
// Height are given.
type CropOptions struct {
	X int
	Y int
	W int
	H int
	RenderOptions
}

// SplitOptions cuts the source at ascending time points (seconds).
type SplitOptions struct {
	At []float64
	RenderOptions
}

// SplitResult is the outcome of Split: one stored video per segment.
type SplitResult struct {
	Source   string    `json:"source"`
	Duration float64   `json:"duration"`
	Segments []Segment `json:"segments"`
}

// Segment is one split piece with its timeline-relative source window.
type Segment struct {
	Index int     `json:"index"`
	From  float64 `json:"from"`
	To    float64 `json:"to"`
	Result
}

type videoSource struct {
	local    mediaref.Local
	probe    *recording.Probe
	duration float64
	src      string
}

func loadVideo(ref string) (*videoSource, error) {
	local, err := mediaref.Resolve(ref)
	if err != nil {
		return nil, err
	}
	probe, err := recording.ProbeMedia(ref)
	if err != nil {
		return nil, err
	}
	if probe.MediaType != "video" {
		return nil, fmt.Errorf("%s is %s, not a video", local.Path, probe.MediaType)
	}
	if probe.Duration == nil || *probe.Duration <= 0 {
		return nil, fmt.Errorf("cannot determine duration of %s", local.Path)
	}
	abs, aerr := pathx.Abs(local.Path)
	if aerr != nil {
		abs = local.Path
	}
	return &videoSource{local: local, probe: probe, duration: *probe.Duration, src: abs}, nil
}

func resolveContainer(requested string, sourceMime string) (string, string, error) {
	c := strings.ToLower(strings.TrimSpace(requested))
	if c == "" {
		if strings.Contains(strings.ToLower(sourceMime), "webm") {
			c = "webm"
		} else {
			c = "mp4"
		}
	}
	switch c {
	case "mp4":
		return c, "video/mp4", nil
	case "webm":
		return c, "video/webm", nil
	default:
		return "", "", fmt.Errorf("unknown container %q (mp4|webm)", requested)
	}
}

func roundEven(v float64) int {
	n := int(math.Round(v/2)) * 2
	if n < 2 {
		n = 2
	}
	return n
}

// targetDimensions resolves output dimensions from the source and requested
// settings, preserving the source aspect ratio when only one side is given.
func targetDimensions(sw, sh, reqW, reqH int) (int, int, error) {
	if reqW < 0 || reqH < 0 {
		return 0, 0, errors.New("width and height must be positive")
	}
	if sw <= 0 || sh <= 0 {
		sw, sh = 1280, 720
	}
	w, h := reqW, reqH
	if w > 0 && h > 0 {
		return roundEven(float64(w)), roundEven(float64(h)), nil
	}
	switch {
	case w > 0:
		h = int(math.Round(float64(sh) * float64(w) / float64(sw)))
	case h > 0:
		w = int(math.Round(float64(sw) * float64(h) / float64(sh)))
	default:
		return roundEven(float64(sw)), roundEven(float64(sh)), nil
	}
	if h < 1 || w < 1 {
		return 0, 0, errors.New("invalid target size")
	}
	return roundEven(float64(w)), roundEven(float64(h)), nil
}

func validateContent(container string, quality string) error {
	_ = container
	if quality != "" {
		switch strings.ToLower(strings.TrimSpace(quality)) {
		case "low", "medium", "high", "very-high":
		default:
			return fmt.Errorf("unknown quality %q (low|medium|high|very-high)", quality)
		}
	}
	return nil
}

// exportSegment renders [from, to] of the source into one stored asset.
func exportSegment(ctx context.Context, host *render.Host, src *videoSource, from, to float64, crop map[string]any, width, height int, opts RenderOptions) (*Result, error) {
	if host == nil {
		return nil, errors.New("video transforms need the system Chromium render host")
	}
	container, mime, err := resolveContainer(opts.Container, src.local.Mime)
	if err != nil {
		return nil, err
	}
	if err := validateContent(container, opts.Quality); err != nil {
		return nil, err
	}
	fps := opts.FPS
	if fps <= 0 {
		fps = src.probe.FPS
	}
	if fps <= 0 {
		fps = 30
	}
	docW, docH := aroundSource(src.probe.Width, src.probe.Height)
	if width <= 0 {
		width = docW
	}
	if height <= 0 {
		height = docH
	}
	clip := timeline.Clip{ID: "source", Src: src.src, At: 0, In: from, For: to - from, Crop: crop}
	doc := &timeline.Document{
		Width: docW, Height: docH, FPS: fps, Revision: 1,
		Tracks: []timeline.Track{{ID: "video", Kind: "video", Clips: []timeline.Clip{clip}}},
	}
	settings := timeline.ExportSettings{
		Width: width, Height: height, FPS: fps,
		Quality: strings.ToLower(strings.TrimSpace(opts.Quality)),
	}
	if opts.BitrateKbps > 0 {
		settings.Bitrate = opts.BitrateKbps * 1000
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	res, err := timeline.Export(ctx, host, timeline.ExportOptions{
		Doc: doc, DocumentPath: src.local.Path, Container: container, Settings: settings, Timeout: timeout,
	})
	if err != nil {
		return nil, err
	}
	store := assets.NewStore(config.Home())
	asset, err := store.PutBytes(res.Data, res.Mime, assets.Source{Kind: "video", Name: filepath.Base(src.local.Path)})
	if err != nil {
		return nil, err
	}
	blob, _ := store.BlobPath(asset.ID)
	if abs, aerr := pathx.Abs(blob); aerr == nil {
		blob = abs
	}
	return &Result{
		Asset: asset, Path: blob, Mime: mime, Container: container, Bytes: len(res.Data),
		Width: res.Width, Height: res.Height, FPS: res.FPS, Bitrate: res.Bitrate, Quality: res.Quality,
		Duration: res.Duration, From: from, To: to,
	}, nil
}

func aroundSource(w, h int) (int, int) {
	if w <= 0 || h <= 0 {
		return 1280, 720
	}
	return w, h
}

// Trim cuts [From, To] out of the source and stores the re-encoded clip.
func Trim(ctx context.Context, host *render.Host, ref string, opts TrimOptions) (*Result, error) {
	src, err := loadVideo(ref)
	if err != nil {
		return nil, err
	}
	if opts.From < 0 {
		return nil, errors.New("from must be >= 0")
	}
	if opts.From <= 0 && opts.To <= 0 {
		return nil, errors.New("trim needs --from and/or --to")
	}
	from := opts.From
	if from >= src.duration {
		return nil, fmt.Errorf("from %.3fs is past the end of the video (%.3fs)", from, src.duration)
	}
	to := opts.To
	if to <= 0 || to > src.duration {
		to = src.duration
	}
	if to <= from {
		return nil, fmt.Errorf("empty trim window: from %.3fs >= to %.3fs", from, to)
	}
	w, h, err := targetDimensions(src.probe.Width, src.probe.Height, opts.Width, opts.Height)
	if err != nil {
		return nil, err
	}
	return exportSegment(ctx, host, src, from, to, nil, w, h, opts.RenderOptions)
}

// Compress re-encodes the whole source with the requested delivery settings.
func Compress(ctx context.Context, host *render.Host, ref string, opts CompressOptions) (*Result, error) {
	if opts.Width <= 0 && opts.Height <= 0 && opts.FPS <= 0 && opts.BitrateKbps <= 0 &&
		strings.TrimSpace(opts.Quality) == "" && strings.TrimSpace(opts.Container) == "" {
		return nil, errors.New("compress needs at least one of width, height, fps, bitrate, quality or container")
	}
	src, err := loadVideo(ref)
	if err != nil {
		return nil, err
	}
	w, h, err := targetDimensions(src.probe.Width, src.probe.Height, opts.Width, opts.Height)
	if err != nil {
		return nil, err
	}
	return exportSegment(ctx, host, src, 0, src.duration, nil, w, h, opts)
}

// Crop cuts a pixel rectangle from the source frame (and optionally resizes it
// to Width/Height, preserving the cropped aspect when only one is given).
func Crop(ctx context.Context, host *render.Host, ref string, opts CropOptions) (*Result, error) {
	src, err := loadVideo(ref)
	if err != nil {
		return nil, err
	}
	sw, sh := aroundSource(src.probe.Width, src.probe.Height)
	if opts.W <= 0 || opts.H <= 0 {
		return nil, errors.New("crop needs --w and --h (pixels)")
	}
	if opts.X < 0 || opts.Y < 0 || opts.X+opts.W > sw || opts.Y+opts.H > sh {
		return nil, fmt.Errorf("crop rectangle x=%d y=%d w=%d h=%d is outside the %dx%d source frame", opts.X, opts.Y, opts.W, opts.H, sw, sh)
	}
	w, h := opts.W, opts.H
	if opts.Width > 0 || opts.Height > 0 {
		w, h, err = targetDimensions(opts.W, opts.H, opts.Width, opts.Height)
		if err != nil {
			return nil, err
		}
	}
	crop := map[string]any{
		"x": float64(opts.X) / float64(sw), "y": float64(opts.Y) / float64(sh),
		"w": float64(opts.W) / float64(sw), "h": float64(opts.H) / float64(sh),
	}
	return exportSegment(ctx, host, src, 0, src.duration, crop, w, h, opts.RenderOptions)
}

// Split cuts the source at each time point in opts.At into consecutive clips.
func Split(ctx context.Context, host *render.Host, ref string, opts SplitOptions) (*SplitResult, error) {
	src, err := loadVideo(ref)
	if err != nil {
		return nil, err
	}
	if len(opts.At) == 0 {
		return nil, errors.New("split needs at least one cut time (--at)")
	}
	cuts := make([]float64, 0, len(opts.At))
	for _, t := range opts.At {
		if math.IsNaN(t) || math.IsInf(t, 0) {
			return nil, fmt.Errorf("invalid split time %v", t)
		}
		if t <= 0 || t >= src.duration {
			return nil, fmt.Errorf("split time %.3fs must be inside (0, %.3fs)", t, src.duration)
		}
		cuts = append(cuts, t)
	}
	sort.Float64s(cuts)
	uniq := cuts[:0]
	for _, t := range cuts {
		if len(uniq) == 0 || t-uniq[len(uniq)-1] > 0.02 {
			uniq = append(uniq, t)
		}
	}
	cuts = uniq
	boundaries := make([]float64, 0, len(cuts)+2)
	boundaries = append(boundaries, 0)
	boundaries = append(boundaries, cuts...)
	boundaries = append(boundaries, src.duration)
	w, h, derr := targetDimensions(src.probe.Width, src.probe.Height, opts.Width, opts.Height)
	if derr != nil {
		return nil, derr
	}
	out := &SplitResult{Source: src.local.Ref, Duration: src.duration, Segments: make([]Segment, 0, len(boundaries)-1)}
	for i := 0; i < len(boundaries)-1; i++ {
		from, to := boundaries[i], boundaries[i+1]
		if to-from <= 0.02 {
			return nil, fmt.Errorf("split produces an empty segment at %.3fs", from)
		}
		res, rerr := exportSegment(ctx, host, src, from, to, nil, w, h, opts.RenderOptions)
		if rerr != nil {
			return nil, fmt.Errorf("split segment %d (%.3fs–%.3fs): %w", i+1, from, to, rerr)
		}
		out.Segments = append(out.Segments, Segment{Index: i + 1, From: from, To: to, Result: *res})
	}
	return out, nil
}

// Mute removes every audio track losslessly (delegates to recording.Mute).
func Mute(ctx context.Context, host *render.Host, ref string, opts recording.MuteOptions) (*recording.MuteResult, error) {
	return recording.Mute(ctx, host, ref, opts)
}

// ExtractAudio extracts the soundtrack (optionally a [From, To] window) as an
// MP3 asset (delegates to recording.AudioWithOptions).
func ExtractAudio(ctx context.Context, host *render.Host, ref string, opts recording.AudioOptions) (*recording.AudioResult, error) {
	return recording.AudioWithOptions(ctx, host, ref, opts)
}
