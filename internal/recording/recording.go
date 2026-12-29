// Package recording inspects and extracts from source media (video / audio /
// image) without the shell: probe, sampled frames (timeline / movement-based
// changes / first+last), contact sheet, audio track (whole or windowed) and
// beats. It is the local deterministic side of the video-replication tool
// surface; model work (ASR, vision) stays in the cloud providers.
package recording

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/imageops"
	"github.com/vivat-ai/vivat/internal/mediaref"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// Probe is the container metadata for a media reference.
type Probe struct {
	Ref       string `json:"ref"`
	AssetID   string `json:"assetId,omitempty"`
	Path      string `json:"path"`
	Mime      string `json:"mime,omitempty"`
	MediaType string `json:"mediaType"`
	timeline.SourceInfo
}

// ProbeMedia reports media metadata. Images use the image decoder; video,
// audio and other containers use timeline.ProbeFile.
func ProbeMedia(ref string) (*Probe, error) {
	local, err := mediaref.Resolve(ref)
	if err != nil {
		return nil, err
	}
	out := &Probe{Ref: local.Ref, AssetID: local.AssetID, Path: local.Path, Mime: local.Mime, MediaType: local.MediaType}
	// Asset records carry probed media metadata; use it instead of reading the
	// container/image again on every probe.
	if local.AssetID != "" {
		if asset, aerr := assets.NewStore(config.Home()).Get(local.AssetID); aerr == nil && asset.Media != nil {
			info := asset.Media
			out.SourceInfo = timeline.SourceInfo{
				Path: local.Path, Duration: info.DurationSeconds, Width: info.Width, Height: info.Height,
				FPS: info.FPS, FrameCount: info.FrameCount, Codec: info.Codec,
				Rotation: info.Rotation, SampleRate: info.SampleRate, Channels: info.Channels,
				AudioCodec: info.AudioCodec, BitrateKbps: info.BitrateKbps, BitDepth: info.BitDepth,
				ColorTransfer: info.ColorTransfer,
			}
			if info.HasAudio != nil {
				out.HasAudio = *info.HasAudio
			}
			if info.HasVideo != nil {
				out.HasVideo = *info.HasVideo
			}
			if asset.MediaType != "" {
				out.MediaType = asset.MediaType
			}
			if asset.Mime != "" {
				out.Mime = asset.Mime
			}
			if out.MediaType == "image" && out.Duration == nil {
				d := 0.0
				out.Duration = &d
			}
			return out, nil
		}
	}
	if strings.HasPrefix(local.Mime, "image/") || local.MediaType == "image" {
		info, ierr := imageops.Inspect(local.Path)
		if ierr != nil {
			return nil, ierr
		}
		out.MediaType = "image"
		out.Mime = info.Mime
		out.Width = info.Width
		out.Height = info.Height
		out.Codec = info.Format
		d := 0.0
		out.Duration = &d
		return out, nil
	}
	si := timeline.ProbeFile(local.Path)
	out.SourceInfo = si
	if out.MediaType == "" {
		if si.Width > 0 || si.Height > 0 {
			out.MediaType = "video"
		} else if si.Duration != nil {
			out.MediaType = "audio"
		}
	}
	if si.Message != "" && si.Duration == nil && si.Width == 0 && si.Height == 0 {
		return out, fmt.Errorf("probe %s: %s", local.Path, si.Message)
	}
	return out, nil
}

// Frame is one extracted frame: stored as an asset by default, or written to
// a scratch file by default (Asset is empty then; FramesOptions.Save stores assets).
type Frame struct {
	At     float64      `json:"at"`
	Asset  assets.Asset `json:"asset"`
	Path   string       `json:"path"`
	Width  int          `json:"width,omitempty"`
	Height int          `json:"height,omitempty"`
	Mime   string       `json:"mime,omitempty"`
}

// MarshalJSON omits the asset object for scratch frames.
func (f Frame) MarshalJSON() ([]byte, error) {
	type frameJSON struct {
		At     float64       `json:"at"`
		Asset  *assets.Asset `json:"asset,omitempty"`
		Path   string        `json:"path"`
		Width  int           `json:"width,omitempty"`
		Height int           `json:"height,omitempty"`
		Mime   string        `json:"mime,omitempty"`
	}
	out := frameJSON{At: f.At, Path: f.Path, Width: f.Width, Height: f.Height, Mime: f.Mime}
	if f.Asset.ID != "" {
		a := f.Asset
		out.Asset = &a
	}
	return json.Marshal(out)
}

func frameFileExt(mime string) string {
	switch {
	case strings.Contains(mime, "png"):
		return ".png"
	case strings.Contains(mime, "webp"):
		return ".webp"
	case strings.Contains(mime, "jpeg"), strings.Contains(mime, "jpg"):
		return ".jpg"
	}
	return ".bin"
}

// imageOutExt reports whether path names an image file (not a directory), so
// --out work/sheet.png can be honoured as an exact file path.
func imageOutExt(path string) string {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(path))) {
	case ".png", ".jpg", ".jpeg", ".webp":
		return strings.ToLower(filepath.Ext(strings.TrimSpace(path)))
	}
	return ""
}

// Sampling strategies for Frames.
const (
	SamplingAuto     = "auto"     // <60s window: timeline; >=60s: changes (auto falls back to timeline when too little moves)
	SamplingTimeline = "timeline" // uniform across the window
	SamplingChanges  = "changes"  // movement only (pixel difference threshold)
)

// DefaultChangeThreshold is the fraction of sampled pixels that must change for
// a changes-mode frame to be kept (smaller keeps more).
const DefaultChangeThreshold = 0.01

// FramesOptions selects which frames to extract.
type FramesOptions struct {
	Times       []float64 // explicit timestamps (seconds); overrides the samplers
	Count       int       // frames to sample when neither Every/FPS is set (default 6)
	Every       float64   // one frame every N seconds
	FPS         float64   // one frame every 1/fps seconds (0.1..10, capped by Count/48)
	Sampling    string    // auto | timeline | changes (default timeline unless IncludeEnds used by understand)
	Threshold   float64   // changes mode pixel change ratio in (0,1] (default 0.01)
	Start       float64
	End         float64 // 0 = full duration
	First       bool    // first frame only (or with Last: both ends only)
	Last        bool    // last frame only
	IncludeEnds bool    // always include the first and last frame of the window
	MaxEdge     int     // cap longest edge
	Timeout     time.Duration
	// Save stores the frames in the asset library. Default (false) writes
	// scratch files into OutDir (or a fresh directory under $VIVAT_HOME/tmp —
	// the 草稿 area, never listed or indexed, removed by `vivat storage gc`).
	Save   bool
	OutDir string
}

// frameTailMargin keeps the tail sample 1ms inside the media end: the snapshot
// page decodes via MediaBunny/WebCodecs and looks up an exact sample timestamp
// (duration-0.0001 still returns the true last frame, exact duration draws black).
const frameTailMargin = 0.001

// Frames extracts frames via the Chromium render host. Images return a single
// frame without needing the render host. Frames are scratch files by default;
// set Save to store them as library assets.
func Frames(ctx context.Context, host *render.Host, ref string, opts FramesOptions) ([]Frame, error) {
	local, err := mediaref.Resolve(ref)
	if err != nil {
		return nil, err
	}
	store := assets.NewStore(config.Home())
	if strings.HasPrefix(local.Mime, "image/") || local.MediaType == "image" {
		info, ierr := imageops.Inspect(local.Path)
		if ierr != nil {
			return nil, ierr
		}
		if !opts.Save {
			out := Frame{At: 0, Path: local.Path, Width: info.Width, Height: info.Height, Mime: info.Mime}
			if local.Asset != nil {
				out.Asset = *local.Asset
			}
			return []Frame{out}, nil
		}
		asset := local.Asset
		if asset == nil {
			data, rerr := os.ReadFile(local.Path)
			if rerr != nil {
				return nil, rerr
			}
			a, perr := store.PutBytes(data, info.Mime, assets.Source{Kind: "recording", Name: filepath.Base(local.Path)})
			if perr != nil {
				return nil, perr
			}
			asset = &a
		}
		return []Frame{{At: 0, Asset: *asset, Path: local.Path, Width: info.Width, Height: info.Height, Mime: info.Mime}}, nil
	}
	if host == nil {
		return nil, errors.New("frame extraction needs the system Chromium render host")
	}
	probe, err := ProbeMedia(ref)
	if err != nil {
		return nil, err
	}
	if probe.MediaType == "audio" || (probe.Width == 0 && probe.Height == 0) {
		return nil, fmt.Errorf("%s is audio-only; frame extraction needs a video or image", local.Path)
	}
	duration := 0.0
	if probe.Duration != nil {
		duration = *probe.Duration
	}
	if duration <= 0 {
		return nil, fmt.Errorf("cannot determine duration of %s (probe: %s)", local.Path, probe.Message)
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
	width, height := probe.Width, probe.Height
	if width <= 0 || height <= 0 {
		width, height = 1280, 720
	}
	fps := probe.FPS
	if fps <= 0 {
		fps = 30
	}
	doc := &timeline.Document{
		Width: width, Height: height, FPS: fps, Revision: 1,
		Tracks: []timeline.Track{{
			ID: "media", Kind: "video",
			Clips: []timeline.Clip{{ID: "source", Src: local.Path, At: 0, For: duration}},
		}},
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	perTimeout := opts.Timeout
	if perTimeout <= 0 {
		perTimeout = 60 * time.Second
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
	if !opts.Save {
		dir, derr := config.ScratchDir(opts.OutDir, "frames")
		if derr != nil {
			return nil, derr
		}
		opts.OutDir = dir
	}
	frameSeq := 0
	finishFrame := func(at float64, res *timeline.SnapshotResult) (Frame, error) {
		atR := math.Round(at*1000) / 1000
		if !opts.Save {
			name := fmt.Sprintf("frame-%04d_%.3fs%s", frameSeq, atR, frameFileExt(res.Mime))
			frameSeq++
			dst := filepath.Join(opts.OutDir, name)
			if werr := os.WriteFile(dst, res.Image, 0o644); werr != nil {
				return Frame{}, werr
			}
			return Frame{At: atR, Path: dst, Width: res.Width, Height: res.Height, Mime: res.Mime}, nil
		}
		srcName := filepath.Base(local.Path)
		if local.Asset != nil {
			if n := strings.TrimSpace(local.Asset.Source.Name); n != "" {
				srcName = n
			} else if pr := strings.TrimSpace(local.Asset.Source.Prompt); pr != "" {
				srcName = pr
			} else if local.AssetID != "" {
				srcName = local.AssetID
			}
		}
		asset, perr := store.PutBytes(res.Image, res.Mime, assets.Source{
			Kind: "recording", Name: srcName, Parent: local.AssetID, AtSec: atR,
		})
		if perr != nil {
			return Frame{}, perr
		}
		blob, _ := store.BlobPath(asset.ID)
		if abs, aerr := pathx.Abs(blob); aerr == nil {
			blob = abs
		}
		return Frame{At: atR, Asset: asset, Path: blob, Width: res.Width, Height: res.Height, Mime: res.Mime}, nil
	}
	snapOpts := timeline.SnapshotOptions{Doc: doc, DocumentPath: local.Path, MaxEdge: opts.MaxEdge, Timeout: perTimeout}
	capture := func(at float64) (Frame, error) {
		if cerr := ctx.Err(); cerr != nil {
			return Frame{}, cerr
		}
		res, serr := timeline.Snapshot(ctx, host, timeline.SnapshotOptions{
			Doc: snapOpts.Doc, DocumentPath: snapOpts.DocumentPath, At: at, MaxEdge: snapOpts.MaxEdge, Timeout: snapOpts.Timeout,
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

// spanFrameCount counts frames covering a half-open [start, end) span on a millisecond timebase.
// The epsilon (in frame units) absorbs binary float error so an exact frame boundary — 1.000s at
// 30fps = 30 frames — never gains an extra trailing frame.
func spanFrameCount(spanMs int64, rate float64) int {
	if spanMs <= 0 || rate <= 0 {
		return 1
	}
	n := int(math.Ceil(float64(spanMs)*rate/1000 - 1e-6))
	if n < 1 {
		return 1
	}
	return n
}

func sampleFrameSet(ctx context.Context, opts FramesOptions, duration, start, end, endT float64, clampT func(float64) float64, capture func(float64) (Frame, error), captureMany func([]float64) ([]Frame, error)) ([]Frame, error) {
	store := assets.NewStore(config.Home())
	// Explicit timestamps (and --first/--last alone) are taken literally.
	if len(opts.Times) > 0 {
		times := make([]float64, 0, len(opts.Times))
		for _, t := range opts.Times {
			if t < 0 || t > duration+1e-6 {
				return nil, fmt.Errorf("frame time %.3fs is outside the %.3fs media", t, duration)
			}
			times = append(times, clampT(t))
		}
		if captureMany != nil {
			return captureMany(times)
		}
		out := make([]Frame, 0, len(times))
		for _, t := range times {
			fr, cerr := capture(t)
			if cerr != nil {
				return out, cerr
			}
			out = append(out, fr)
		}
		return out, nil
	}
	if opts.First || opts.Last {
		times := []float64{}
		if opts.First {
			times = append(times, start)
		}
		if opts.Last && endT > start {
			times = append(times, endT)
		} else if opts.Last && len(times) == 0 {
			times = append(times, endT)
		}
		times = dedupeTimes(times, 0.001)
		if captureMany != nil {
			clamped := make([]float64, len(times))
			for i, t := range times {
				clamped[i] = clampT(t)
			}
			return captureMany(clamped)
		}
		out := make([]Frame, 0, len(times))
		for _, t := range times {
			fr, cerr := capture(clampT(t))
			if cerr != nil {
				return out, cerr
			}
			out = append(out, fr)
		}
		return out, nil
	}

	// Measure the span on the millisecond timebase and count frames over a half-open [start, end)
	// interval: a range like 5.6 - 4.6 must not let float error push an exact frame boundary over
	// ceil and add an extra frame.
	spanMs := int64(math.Round(end*1000)) - int64(math.Round(start*1000))
	if spanMs < 0 {
		spanMs = 0
	}
	window := float64(spanMs) / 1000
	count := opts.Count
	switch {
	case opts.FPS > 0:
		fpsClamped := math.Min(10, math.Max(0.1, opts.FPS))
		count = spanFrameCount(spanMs, fpsClamped)
	case opts.Every > 0:
		count = spanFrameCount(spanMs, 1/opts.Every)
	case count <= 0:
		count = 6
	}
	if count < 1 {
		count = 1
	}
	if count > 48 {
		return nil, fmt.Errorf("would extract %d frames (max 48); increase every/fps or use a narrower --from/--to window", count)
	}

	mode := strings.ToLower(strings.TrimSpace(opts.Sampling))
	if mode == "" {
		mode = SamplingTimeline
	}
	if mode != SamplingAuto && mode != SamplingTimeline && mode != SamplingChanges {
		return nil, fmt.Errorf("unknown sampling %q (auto | timeline | changes)", opts.Sampling)
	}

	sampleTimeline := func() ([]Frame, error) {
		times := make([]float64, 0, count)
		if count == 1 {
			times = append(times, start)
		} else {
			for i := 0; i < count; i++ {
				t := start + window*float64(i)/float64(count-1)
				if i == count-1 {
					t = endT
				}
				times = append(times, clampT(t))
			}
		}
		if captureMany != nil {
			return captureMany(times)
		}
		out := make([]Frame, 0, len(times))
		for _, t := range times {
			fr, cerr := capture(t)
			if cerr != nil {
				return out, cerr
			}
			out = append(out, fr)
		}
		return out, nil
	}

	sampleChanges := func() ([]Frame, error) {
		// Look a few times finer than we keep so movement has samples to hit.
		candidates := count * 3
		if candidates < 8 {
			candidates = 8
		}
		if candidates > 32 {
			candidates = 32
		}
		threshold := opts.Threshold
		if threshold <= 0 {
			threshold = DefaultChangeThreshold
		}
		if threshold > 1 {
			threshold = 1
		}
		if threshold < 0.0005 {
			threshold = 0.0005
		}
		out := make([]Frame, 0, count)
		var lastSig []float64
		// Walk the whole range before trimming: stopping once `count` changed moments were found
		// let a busy opening fill the budget and left the rest of the recording unexamined.
		for i := 0; i < candidates; i++ {
			t := start
			if candidates > 1 {
				t = start + (endT-start)*float64(i)/float64(candidates-1)
			}
			t = clampT(t)
			fr, cerr := capture(t)
			if cerr != nil {
				return out, cerr
			}
			sig, derr := frameSignature(fr, store)
			if len(out) == 0 || derr != nil || lastSig == nil {
				out = append(out, fr)
				if derr == nil {
					lastSig = sig
				}
				continue
			}
			if signatureDiff(lastSig, sig) >= threshold {
				out = append(out, fr)
				lastSig = sig
			}
		}
		return trimFramesEvenly(out, count), nil
	}

	var frames []Frame
	var ferr error
	chosen := mode
	if mode == SamplingAuto {
		if window < 60 {
			chosen = SamplingTimeline
		} else {
			chosen = SamplingChanges
		}
	}
	switch chosen {
	case SamplingChanges:
		frames, ferr = sampleChanges()
		if ferr != nil {
			return frames, ferr
		}
		if mode == SamplingAuto && len(frames) < minInt(3, count) {
			frames, ferr = sampleTimeline()
			if ferr != nil {
				return frames, ferr
			}
		}
	default:
		frames, ferr = sampleTimeline()
		if ferr != nil {
			return frames, ferr
		}
	}
	if opts.IncludeEnds && len(frames) > 0 {
		frames, ferr = ensureEnds(ctx, frames, capture, start, endT, count, clampT)
		if ferr != nil {
			return frames, ferr
		}
	}
	return frames, nil
}

func ensureEnds(ctx context.Context, frames []Frame, capture func(float64) (Frame, error), start, endT float64, count int, clampT func(float64) float64) ([]Frame, error) {
	_ = ctx
	if count >= 2 {
		hasFirst, hasLast := false, false
		// Timestamps are rounded to milliseconds; treat only frames within a
		// couple of ms of an end as that end (a 0.5s tolerance used to treat a
		// frame near the middle of a short clip as the tail and skipped the
		// tail frame).
		for _, f := range frames {
			if math.Abs(f.At-start) < 0.002 {
				hasFirst = true
			}
			if math.Abs(f.At-endT) < 0.002 {
				hasLast = true
			}
		}
		var ends []Frame
		if !hasFirst {
			fr, err := capture(clampT(start))
			if err != nil {
				return frames, err
			}
			ends = append(ends, fr)
		}
		if !hasLast && math.Abs(endT-start) >= 0.002 {
			fr, err := capture(clampT(endT))
			if err != nil {
				return frames, err
			}
			ends = append(ends, fr)
		}
		frames = append(ends, frames...)
	}
	// sort by time, keep ends when trimming
	sortFrames(frames)
	return trimFramesEvenly(frames, count), nil
}

// trimFramesEvenly keeps the first and last frame and thins the rest evenly to count.
func trimFramesEvenly(frames []Frame, count int) []Frame {
	out := frames
	if count < 1 {
		return nil
	}
	if len(out) > count {
		if count == 1 {
			return []Frame{out[0]}
		}
		first, last := out[0], out[len(out)-1]
		middle := out[1 : len(out)-1]
		keep := count - 2
		if len(middle) > keep {
			trimmed := make([]Frame, 0, keep)
			for i := 0; i < keep; i++ {
				idx := 0
				if keep > 1 {
					idx = int(math.Round(float64(i) * float64(len(middle)-1) / float64(keep-1)))
				}
				trimmed = append(trimmed, middle[idx])
			}
			middle = trimmed
		}
		out = append([]Frame{first}, middle...)
		out = append(out, last)
	}
	return out
}

func sortFrames(frames []Frame) {
	for i := 1; i < len(frames); i++ {
		for j := i; j > 0 && frames[j].At < frames[j-1].At; j-- {
			frames[j], frames[j-1] = frames[j-1], frames[j]
		}
	}
}

func dedupeTimes(times []float64, tolerance float64) []float64 {
	out := make([]float64, 0, len(times))
	for _, t := range times {
		dup := false
		for _, existing := range out {
			if math.Abs(existing-t) < tolerance {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, t)
		}
	}
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// frameSignature downsamples a JPEG frame to a small grayscale grid for the
// changes sampler.
func frameSignature(fr Frame, store *assets.Store) ([]float64, error) {
	var data []byte
	var err error
	if fr.Asset.ID != "" {
		data, err = store.Read(fr.Asset.ID)
	} else {
		data, err = os.ReadFile(fr.Path)
	}
	if err != nil {
		return nil, err
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		// PNG or other format (MaxEdge snapshots are JPEG; fall back gracefully)
		return nil, err
	}
	return imageSignature(img), nil
}

const sigW, sigH = 32, 18

func imageSignature(img image.Image) []float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	out := make([]float64, sigW*sigH)
	if w == 0 || h == 0 {
		return out
	}
	for gy := 0; gy < sigH; gy++ {
		for gx := 0; gx < sigW; gx++ {
			sx := b.Min.X + int((float64(gx)+0.5)*float64(w)/sigW)
			sy := b.Min.Y + int((float64(gy)+0.5)*float64(h)/sigH)
			r, g, bl, _ := img.At(sx, sy).RGBA()
			out[gy*sigW+gx] = 0.299*float64(r>>8) + 0.587*float64(g>>8) + 0.114*float64(bl>>8)
		}
	}
	return out
}

func signatureDiff(a, b []float64) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 1
	}
	changed := 0
	for i := range a {
		if math.Abs(a[i]-b[i]) > 24 {
			changed++
		}
	}
	return float64(changed) / float64(len(a))
}

// SheetOptions configures a contact sheet of a source video/image.
type SheetOptions struct {
	Every     float64
	Start     float64
	End       float64
	Columns   int
	TileWidth int
	Timeout   time.Duration
	// Save stores the sheet in the asset library; default writes a scratch
	// file into OutDir (or a fresh directory under $VIVAT_HOME/tmp).
	Save   bool
	OutDir string
	// OutFile, when set (scratch mode only), is the exact output file path
	// — e.g. --out work/sheets/v1-base.png. Its parent directory is created.
	OutFile string `json:"outFile,omitempty"`
}

// SheetResult is a stored contact sheet.
type SheetResult struct {
	Asset   assets.Asset `json:"asset"`
	Path    string       `json:"path"`
	Mime    string       `json:"mime"`
	Width   int          `json:"width"`
	Height  int          `json:"height"`
	Columns int          `json:"columns"`
	Times   []float64    `json:"times,omitempty"`
	Image   []byte       `json:"-"`
}

// MarshalJSON omits the asset object for scratch sheets.
func (s SheetResult) MarshalJSON() ([]byte, error) {
	type sheetJSON struct {
		Asset   *assets.Asset `json:"asset,omitempty"`
		Path    string        `json:"path"`
		Mime    string        `json:"mime"`
		Width   int           `json:"width"`
		Height  int           `json:"height"`
		Columns int           `json:"columns"`
		Times   []float64     `json:"times,omitempty"`
	}
	out := sheetJSON{Path: s.Path, Mime: s.Mime, Width: s.Width, Height: s.Height, Columns: s.Columns, Times: s.Times}
	if s.Asset.ID != "" {
		a := s.Asset
		out.Asset = &a
	}
	return json.Marshal(out)
}

// Sheet renders a contact sheet of a source video (or a single image) into a
// scratch file by default (SheetOptions.Save stores it as a library asset).
func Sheet(ctx context.Context, host *render.Host, ref string, opts SheetOptions) (*SheetResult, error) {
	local, err := mediaref.Resolve(ref)
	if err != nil {
		return nil, err
	}
	store := assets.NewStore(config.Home())
	outDir := ""
	if !opts.Save {
		switch {
		case strings.TrimSpace(opts.OutFile) != "":
			d := filepath.Dir(opts.OutFile)
			if d != "" && d != "." {
				if mkerr := os.MkdirAll(d, 0o700); mkerr != nil {
					return nil, mkerr
				}
			}
			outDir = d
		case strings.TrimSpace(opts.OutDir) != "" && imageOutExt(opts.OutDir) != "":
			// --out given a file name with an image extension: write exactly there.
			opts.OutFile = opts.OutDir
			if d := filepath.Dir(opts.OutFile); d != "" && d != "." {
				if mkerr := os.MkdirAll(d, 0o700); mkerr != nil {
					return nil, mkerr
				}
			}
			outDir = filepath.Dir(opts.OutFile)
		default:
			d, derr := config.ScratchDir(opts.OutDir, "sheet")
			if derr != nil {
				return nil, derr
			}
			outDir = d
		}
	}
	if strings.HasPrefix(local.Mime, "image/") || local.MediaType == "image" {
		info, ierr := imageops.Inspect(local.Path)
		if ierr != nil {
			return nil, ierr
		}
		mime := local.Mime
		if mime == "" {
			mime = info.Mime
		}
		if !opts.Save {
			// An image is already its own sheet: point at the source file.
			out := &SheetResult{Path: local.Path, Mime: mime, Width: info.Width, Height: info.Height, Times: []float64{0}}
			if local.Asset != nil {
				out.Asset = *local.Asset
			}
			return out, nil
		}
		data, rerr := os.ReadFile(local.Path)
		if rerr != nil {
			return nil, rerr
		}
		asset, perr := store.PutBytes(data, mime, assets.Source{Kind: "recording", Name: filepath.Base(local.Path)})
		if perr != nil {
			return nil, perr
		}
		blob, _ := store.BlobPath(asset.ID)
		if abs, aerr := pathx.Abs(blob); aerr == nil {
			blob = abs
		}
		return &SheetResult{Asset: asset, Path: blob, Mime: mime, Width: info.Width, Height: info.Height, Times: []float64{0}}, nil
	}
	if host == nil {
		return nil, errors.New("contact sheet needs the system Chromium render host")
	}
	probe, err := ProbeMedia(ref)
	if err != nil {
		return nil, err
	}
	duration := 0.0
	if probe.Duration != nil {
		duration = *probe.Duration
	}
	if duration <= 0 {
		return nil, fmt.Errorf("cannot determine duration of %s (probe: %s)", local.Path, probe.Message)
	}
	width, height := probe.Width, probe.Height
	if width <= 0 || height <= 0 {
		width, height = 1280, 720
	}
	fps := probe.FPS
	if fps <= 0 {
		fps = 30
	}
	doc := &timeline.Document{
		Width: width, Height: height, FPS: fps, Revision: 1,
		Tracks: []timeline.Track{{
			ID: "media", Kind: "video",
			Clips: []timeline.Clip{{ID: "source", Src: local.Path, At: 0, For: duration}},
		}},
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 180 * time.Second
	}
	res, err := timeline.Storyboard(ctx, host, timeline.StoryboardOptions{
		Doc: doc, Every: opts.Every, Start: opts.Start, End: opts.End,
		Columns: opts.Columns, TileWidth: opts.TileWidth, Timeout: timeout,
	})
	if err != nil {
		return nil, err
	}
	if !opts.Save {
		dst := strings.TrimSpace(opts.OutFile)
		if dst == "" {
			dst = filepath.Join(outDir, "sheet"+frameFileExt(res.Mime))
		}
		if werr := os.WriteFile(dst, res.Image, 0o644); werr != nil {
			return nil, werr
		}
		return &SheetResult{Path: dst, Mime: res.Mime, Width: res.Width, Height: res.Height, Columns: res.Columns, Times: res.Times, Image: res.Image}, nil
	}
	asset, err := store.PutBytes(res.Image, res.Mime, assets.Source{Kind: "recording", Name: filepath.Base(local.Path)})
	if err != nil {
		return nil, err
	}
	blob, _ := store.BlobPath(asset.ID)
	if abs, aerr := pathx.Abs(blob); aerr == nil {
		blob = abs
	}
	return &SheetResult{Asset: asset, Path: blob, Mime: res.Mime, Width: res.Width, Height: res.Height, Columns: res.Columns, Times: res.Times, Image: res.Image}, nil
}

// AudioResult is a stored audio track extracted from a video (or the audio
// source itself as an MP3 asset).
type AudioResult struct {
	Asset    assets.Asset `json:"asset"`
	Path     string       `json:"path"`
	Mime     string       `json:"mime"`
	Bytes    int          `json:"bytes"`
	Format   string       `json:"format"`
	From     float64      `json:"from,omitempty"`
	To       float64      `json:"to,omitempty"`
	Duration float64      `json:"duration,omitempty"`
}

// AudioOptions selects a window of the soundtrack.
type AudioOptions struct {
	From float64 // seconds
	To   float64 // seconds; 0 = to the end
	// Save stores the extracted audio in the asset library; default writes a
	// scratch MP3 into OutDir (or a fresh directory under $VIVAT_HOME/tmp).
	Save   bool
	OutDir string
}

// MarshalJSON omits the asset object for scratch audio files.
func (a AudioResult) MarshalJSON() ([]byte, error) {
	type audioJSON struct {
		Asset    *assets.Asset `json:"asset,omitempty"`
		Path     string        `json:"path"`
		Mime     string        `json:"mime"`
		Bytes    int           `json:"bytes"`
		Format   string        `json:"format"`
		From     float64       `json:"from,omitempty"`
		To       float64       `json:"to,omitempty"`
		Duration float64       `json:"duration,omitempty"`
	}
	out := audioJSON{Path: a.Path, Mime: a.Mime, Bytes: a.Bytes, Format: a.Format, From: a.From, To: a.To, Duration: a.Duration}
	if a.Asset.ID != "" {
		asset := a.Asset
		out.Asset = &asset
	}
	return json.Marshal(out)
}

// Audio extracts the full audio track of a source video/audio as an MP3.
func Audio(ctx context.Context, host *render.Host, ref string) (*AudioResult, error) {
	return AudioWithOptions(ctx, host, ref, AudioOptions{})
}

// AudioWithOptions extracts the audio track (optionally a [From, To] window,
// cut from 0 in the returned MP3) via the timeline export pipeline.
func AudioWithOptions(ctx context.Context, host *render.Host, ref string, opts AudioOptions) (*AudioResult, error) {
	local, err := mediaref.Resolve(ref)
	if err != nil {
		return nil, err
	}
	store := assets.NewStore(config.Home())
	outDir := ""
	if !opts.Save {
		d, derr := config.ScratchDir(opts.OutDir, "audio")
		if derr != nil {
			return nil, derr
		}
		outDir = d
	}
	if strings.HasPrefix(local.Mime, "audio/mpeg") && opts.From <= 0 && opts.To <= 0 {
		if local.Asset != nil {
			return &AudioResult{Asset: *local.Asset, Path: local.Path, Mime: local.Mime, Bytes: int(local.Asset.Size), Format: "mp3"}, nil
		}
		data, rerr := os.ReadFile(local.Path)
		if rerr != nil {
			return nil, rerr
		}
		if !opts.Save {
			return &AudioResult{Path: local.Path, Mime: "audio/mpeg", Bytes: len(data), Format: "mp3"}, nil
		}
		asset, perr := store.PutBytes(data, "audio/mpeg", assets.Source{Kind: "recording", Name: filepath.Base(local.Path)})
		if perr != nil {
			return nil, perr
		}
		blob, _ := store.BlobPath(asset.ID)
		if abs, aerr := pathx.Abs(blob); aerr == nil {
			blob = abs
		}
		return &AudioResult{Asset: asset, Path: blob, Mime: "audio/mpeg", Bytes: len(data), Format: "mp3"}, nil
	}
	if host == nil {
		return nil, errors.New("audio extraction needs the system Chromium render host")
	}
	probe, err := ProbeMedia(ref)
	if err != nil {
		return nil, err
	}
	duration := 0.0
	if probe.Duration != nil {
		duration = *probe.Duration
	}
	if duration <= 0 {
		return nil, fmt.Errorf("cannot determine duration of %s (probe: %s)", local.Path, probe.Message)
	}
	from := opts.From
	if from < 0 {
		from = 0
	}
	to := opts.To
	if to <= 0 || to > duration {
		to = duration
	}
	if from >= to {
		return nil, fmt.Errorf("empty audio window: from %.3fs >= to %.3fs", from, to)
	}
	width, height := probe.Width, probe.Height
	if width <= 0 || height <= 0 {
		width, height = 1280, 720
	}
	fps := probe.FPS
	if fps <= 0 {
		fps = 30
	}
	trackKind := "video"
	if probe.MediaType == "audio" || (probe.Width == 0 && probe.Height == 0) {
		if !strings.HasPrefix(local.Mime, "audio/") && probe.MediaType != "audio" {
			return nil, fmt.Errorf("%s has no audio track", local.Path)
		}
		trackKind = "audio"
	} else if !probe.HasAudio {
		return nil, fmt.Errorf("%s has no audio track", local.Path)
	}
	res, err := timeline.ExportClip(ctx, host, timeline.ClipExportOptions{
		Src: local.Path, TrackKind: trackKind, In: from, For: to - from,
		CanvasWidth: width, CanvasHeight: height, FPS: fps,
		Container: "mp3", AudioOnly: true, Timeout: 180 * time.Second, DocumentPath: local.Path,
	})
	if err != nil {
		return nil, err
	}
	if !opts.Save {
		dst := filepath.Join(outDir, "audio.mp3")
		if werr := os.WriteFile(dst, res.Data, 0o644); werr != nil {
			return nil, werr
		}
		return &AudioResult{Path: dst, Mime: res.Mime, Bytes: res.Bytes, Format: "mp3", From: from, To: to, Duration: to - from}, nil
	}
	asset, err := store.PutBytes(res.Data, res.Mime, assets.Source{Kind: "recording", Name: filepath.Base(local.Path)})
	if err != nil {
		return nil, err
	}
	blob, _ := store.BlobPath(asset.ID)
	if abs, aerr := pathx.Abs(blob); aerr == nil {
		blob = abs
	}
	return &AudioResult{Asset: asset, Path: blob, Mime: res.Mime, Bytes: res.Bytes, Format: "mp3", From: from, To: to, Duration: to - from}, nil
}

// BeatsResult is the beat analysis of a media audio track.
type BeatsResult struct {
	Ref      string                `json:"ref"`
	Duration float64               `json:"duration"`
	HasAudio bool                  `json:"hasAudio"`
	Analysis timeline.BeatAnalysis `json:"analysis"`
}

// Beats analyses the audio of a source video/audio with WebAudio + onset
// detection (no shell, no ffmpeg).
func Beats(ctx context.Context, host *render.Host, ref string, bucketSeconds, sensitivity float64) (*BeatsResult, error) {
	local, err := mediaref.Resolve(ref)
	if err != nil {
		return nil, err
	}
	if host == nil {
		return nil, errors.New("beat analysis needs the system Chromium render host")
	}
	probe, err := ProbeMedia(ref)
	if err != nil {
		return nil, err
	}
	if probe.MediaType == "image" {
		return nil, fmt.Errorf("%s is an image; beat analysis needs audio", local.Path)
	}
	if probe.Width > 0 && !probe.HasAudio {
		return nil, fmt.Errorf("%s has no audio track", local.Path)
	}
	if bucketSeconds <= 0 {
		bucketSeconds = 0.02
	}
	levels, err := timeline.AudioLevels(ctx, host, local.Path, bucketSeconds)
	if err != nil {
		return nil, err
	}
	if !levels.OK {
		return nil, fmt.Errorf("audio levels: %s", levels.Message)
	}
	analysis := timeline.AnalyzeBeats(levels.RMS, timeline.BeatAnalyzeOptions{
		BucketSeconds: levels.BucketSeconds, Sensitivity: sensitivity,
	})
	return &BeatsResult{Ref: local.Ref, Duration: levels.Duration, HasAudio: true, Analysis: analysis}, nil
}
