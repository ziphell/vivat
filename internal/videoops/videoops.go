// Package videoops implements deterministic single-file video operations
// (trim, split, compress, crop, mute, extract audio) without requiring the
// caller to create a timeline. Rendering reuses timeline.ExportClip (WebCodecs)
// and lossless packet-copy operations reuse recording.Remux (MediaBunny).
package videoops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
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
	// Save stores the output in the asset library. Default writes scratch
	// files under $VIVAT_HOME/tmp — transforms never enter the library implicitly.
	Save        bool
	Container   string        // mp4 | webm (default: keep source container family)
	Width       int           // output width in pixels (0 = source / preserve aspect)
	Height      int           // output height in pixels (0 = source / preserve aspect)
	FPS         float64       // output frame rate (0 = source)
	BitrateKbps int           // video bitrate in kbps (0 = quality default)
	Quality     string        // low | medium | high | very-high
	Reencode    bool          // trim/split: force WebCodecs re-encode instead of lossless remux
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
	Lossless  bool         `json:"lossless,omitempty"`
}

// MarshalJSON omits the asset object when the output is a scratch file.
func (r Result) MarshalJSON() ([]byte, error) {
	type resultJSON struct {
		Asset     *assets.Asset `json:"asset,omitempty"`
		Path      string        `json:"path"`
		Mime      string        `json:"mime"`
		Container string        `json:"container"`
		Bytes     int           `json:"bytes"`
		Width     int           `json:"width,omitempty"`
		Height    int           `json:"height,omitempty"`
		FPS       float64       `json:"fps,omitempty"`
		Bitrate   int           `json:"bitrate,omitempty"`
		Quality   string        `json:"quality,omitempty"`
		Duration  float64       `json:"duration,omitempty"`
		From      float64       `json:"from,omitempty"`
		To        float64       `json:"to,omitempty"`
		Lossless  bool          `json:"lossless,omitempty"`
	}
	out := resultJSON{
		Path: r.Path, Mime: r.Mime, Container: r.Container, Bytes: r.Bytes,
		Width: r.Width, Height: r.Height, FPS: r.FPS, Bitrate: r.Bitrate, Quality: r.Quality,
		Duration: r.Duration, From: r.From, To: r.To, Lossless: r.Lossless,
	}
	if r.Asset.ID != "" {
		a := r.Asset
		out.Asset = &a
	}
	return json.Marshal(out)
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

// Engine routes the heavy operations to a render backend. The zero value uses
// Host (in-process Chromium); CLI callers can override ExportFn / RemuxFn to
// try the warm render daemon first. ExportFn and RemuxFn, when set, must return
// a final error (handled=false fallbacks belong inside the function).
type Engine struct {
	Host     *render.Host
	ExportFn func(context.Context, timeline.ExportOptions) (*timeline.ExportResult, error)
	RemuxFn  func(context.Context, string, recording.RemuxOptions) (*recording.RemuxResult, error)
	// Save stores outputs in the asset library; default writes scratch files
	// (or OutPath when the caller copies the returned path).
	Save bool
}

// HostEngine returns an Engine that runs everything on an in-process host.
func HostEngine(host *render.Host) Engine { return Engine{Host: host} }

func (e Engine) export(ctx context.Context, opts timeline.ExportOptions) (*timeline.ExportResult, error) {
	if e.ExportFn != nil {
		return e.ExportFn(ctx, opts)
	}
	return timeline.Export(ctx, e.Host, opts)
}

func (e Engine) remux(ctx context.Context, ref string, opts recording.RemuxOptions) (*recording.RemuxResult, error) {
	opts.Save = e.Save
	if e.RemuxFn != nil {
		return e.RemuxFn(ctx, ref, opts)
	}
	return recording.Remux(ctx, e.Host, ref, opts)
}

// storeOutput applies the destination rule: Save stores a library asset,
// otherwise the bytes are written to a scratch file and Asset stays empty.
func (e Engine) storeOutput(data []byte, mime, srcName string) (assets.Asset, string, error) {
	if e.Save {
		store := assets.NewStore(config.Home())
		asset, err := store.PutBytes(data, mime, assets.Source{Kind: "video", Name: srcName})
		if err != nil {
			return assets.Asset{}, "", err
		}
		blob, _ := store.BlobPath(asset.ID)
		if abs, aerr := pathx.Abs(blob); aerr == nil {
			blob = abs
		}
		return asset, blob, nil
	}
	dir, derr := config.NewScratchDir("video")
	if derr != nil {
		return assets.Asset{}, "", derr
	}
	ext := assets.ExtForMime(mime)
	if ext == "" {
		ext = ".bin"
	}
	dst := filepath.Join(dir, "video"+ext)
	if werr := os.WriteFile(dst, data, 0o644); werr != nil {
		return assets.Asset{}, "", werr
	}
	return assets.Asset{}, dst, nil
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

func validateQuality(quality string) error {
	if quality == "" {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(quality)) {
	case "low", "medium", "high", "very-high":
		return nil
	default:
		return fmt.Errorf("unknown quality %q (low|medium|high|very-high)", quality)
	}
}

func canRemux(opts RenderOptions) bool {
	return !opts.Reencode && opts.Width == 0 && opts.Height == 0 && opts.FPS == 0 &&
		opts.BitrateKbps == 0 && strings.TrimSpace(opts.Quality) == "" && strings.TrimSpace(opts.Container) == ""
}

func resultFromRemux(res *recording.RemuxResult, from, to float64) *Result {
	return &Result{
		Asset: res.Asset, Path: res.Path, Mime: res.Mime, Container: res.Container,
		Bytes: res.Bytes, Width: res.Width, Height: res.Height, Duration: res.Duration,
		From: from, To: to, Lossless: true,
	}
}

// exportSegment renders [from, to] of the source into one stored asset.
func (e Engine) exportSegment(ctx context.Context, src *videoSource, from, to float64, crop map[string]any, width, height int, opts RenderOptions) (*Result, error) {
	container, mime, err := resolveContainer(opts.Container, src.local.Mime)
	if err != nil {
		return nil, err
	}
	if err := validateQuality(opts.Quality); err != nil {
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
	expOpts := timeline.BuildClipExport(timeline.ClipExportOptions{
		Src: src.src, TrackKind: "video", In: from, For: to - from, Crop: crop,
		CanvasWidth: docW, CanvasHeight: docH, FPS: fps,
		Container: container, Settings: settings, Timeout: timeout, DocumentPath: src.local.Path,
	})
	res, err := e.export(ctx, expOpts)
	if err != nil {
		return nil, err
	}
	asset, blob, serr := e.storeOutput(res.Data, res.Mime, filepath.Base(src.local.Path))
	if serr != nil {
		return nil, serr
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

// Trim cuts [From, To] out of the source. With default settings it losslessly
// remuxes the packets (MediaBunny) — fast and no quality loss; pass render
// options (width/height/fps/bitrate/quality) or Reencode=true to re-encode via
// WebCodecs instead.
func (e Engine) Trim(ctx context.Context, ref string, opts TrimOptions) (*Result, error) {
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
	if opts.Container != "" || opts.Width > 0 || opts.Height > 0 || opts.FPS > 0 || opts.BitrateKbps > 0 || opts.Quality != "" {
		if err := validateQuality(opts.Quality); err != nil {
			return nil, err
		}
	}
	if canRemux(opts.RenderOptions) {
		remuxed, rerr := e.remux(ctx, ref, recording.RemuxOptions{
			TrimStart: from, TrimEnd: to, Timeout: opts.Timeout,
		})
		if rerr != nil {
			return nil, rerr
		}
		return resultFromRemux(remuxed, from, to), nil
	}
	w, h, derr := targetDimensions(src.probe.Width, src.probe.Height, opts.Width, opts.Height)
	if derr != nil {
		return nil, derr
	}
	return e.exportSegment(ctx, src, from, to, nil, w, h, opts.RenderOptions)
}

// Trim is the convenience wrapper around HostEngine(host).Trim.
func Trim(ctx context.Context, host *render.Host, ref string, opts TrimOptions) (*Result, error) {
	e := HostEngine(host)
	e.Save = opts.Save
	return e.Trim(ctx, ref, opts)
}

// Compress re-encodes the whole source with the requested delivery settings.
func (e Engine) Compress(ctx context.Context, ref string, opts CompressOptions) (*Result, error) {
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
	return e.exportSegment(ctx, src, 0, src.duration, nil, w, h, opts)
}

// Compress is the convenience wrapper around HostEngine(host).Compress.
func Compress(ctx context.Context, host *render.Host, ref string, opts CompressOptions) (*Result, error) {
	e := HostEngine(host)
	e.Save = opts.Save
	return e.Compress(ctx, ref, opts)
}

// Crop cuts a pixel rectangle from the source frame (and optionally resizes it
// to Width/Height, preserving the cropped aspect when only one is given).
func (e Engine) Crop(ctx context.Context, ref string, opts CropOptions) (*Result, error) {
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
	return e.exportSegment(ctx, src, 0, src.duration, crop, w, h, opts.RenderOptions)
}

// Crop is the convenience wrapper around HostEngine(host).Crop.
func Crop(ctx context.Context, host *render.Host, ref string, opts CropOptions) (*Result, error) {
	e := HostEngine(host)
	e.Save = opts.Save
	return e.Crop(ctx, ref, opts)
}

// Split cuts the source at each time point in opts.At into consecutive clips.
// Without render options each segment is a lossless remux; render options or
// Reencode=true switch to a WebCodecs re-encode.
func (e Engine) Split(ctx context.Context, ref string, opts SplitOptions) (*SplitResult, error) {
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
	lossless := canRemux(opts.RenderOptions)
	w, h := 0, 0
	if !lossless {
		var derr error
		w, h, derr = targetDimensions(src.probe.Width, src.probe.Height, opts.Width, opts.Height)
		if derr != nil {
			return nil, derr
		}
	}
	out := &SplitResult{Source: src.local.Ref, Duration: src.duration, Segments: make([]Segment, 0, len(boundaries)-1)}
	for i := 0; i < len(boundaries)-1; i++ {
		from, to := boundaries[i], boundaries[i+1]
		if to-from <= 0.02 {
			return nil, fmt.Errorf("split produces an empty segment at %.3fs", from)
		}
		var res *Result
		var rerr error
		if lossless {
			remuxed, merr := e.remux(ctx, ref, recording.RemuxOptions{TrimStart: from, TrimEnd: to, Timeout: opts.Timeout})
			if merr != nil {
				rerr = merr
			} else {
				res = resultFromRemux(remuxed, from, to)
			}
		} else {
			res, rerr = e.exportSegment(ctx, src, from, to, nil, w, h, opts.RenderOptions)
		}
		if rerr != nil {
			return nil, fmt.Errorf("split segment %d (%.3fs–%.3fs): %w", i+1, from, to, rerr)
		}
		out.Segments = append(out.Segments, Segment{Index: i + 1, From: from, To: to, Result: *res})
	}
	return out, nil
}

// Split is the convenience wrapper around HostEngine(host).Split.
func Split(ctx context.Context, host *render.Host, ref string, opts SplitOptions) (*SplitResult, error) {
	e := HostEngine(host)
	e.Save = opts.Save
	return e.Split(ctx, ref, opts)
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
