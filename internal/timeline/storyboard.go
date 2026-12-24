package timeline

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
)

// MaxStoryboardFrames bounds one contact sheet.
const MaxStoryboardFrames = 100

// StoryboardOptions controls a contact-sheet render.
type StoryboardOptions struct {
	DocumentPath string
	Doc          *Document
	Every        float64   // seconds between frames (default 1)
	Start        float64   // first grid time (default 0)
	End          float64   // exclusive upper bound (0 = document duration)
	Offset       float64   // seconds added to Start (phase shift for the Every grid)
	At           []float64 // explicit frame times; when set, Every/Start/End/Offset are ignored
	Columns      int       // default 4
	TileWidth    int       // longest edge of each tile in pixels (default 320)
	Timeout      time.Duration
	// Format is "png" (default) or "jpeg"/"jpg"; inferred by the CLI from --out.
	Format string
	// AllowFontFallback is passed through to each Snapshot.
	AllowFontFallback bool
}

// StoryboardResult is a finished contact sheet plus per-frame metadata.
type StoryboardResult struct {
	Image    []byte
	Mime     string
	Width    int
	Height   int
	Columns  int
	Times    []float64
	Warnings []string
}

// Storyboard renders one frame per interval and tiles them into a grid PNG.
func Storyboard(ctx context.Context, host *render.Host, opts StoryboardOptions) (*StoryboardResult, error) {
	if host == nil {
		return nil, errors.New("render host is required")
	}
	var doc *Document
	if opts.Doc != nil {
		doc = opts.Doc
	} else {
		if strings.TrimSpace(opts.DocumentPath) == "" {
			return nil, errors.New("DocumentPath or Doc is required")
		}
		loaded, _, err := Load(opts.DocumentPath)
		if err != nil {
			return nil, err
		}
		doc = loaded
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	total := doc.Duration()
	every := opts.Every
	if every <= 0 {
		every = 1
	}
	end := opts.End
	if end <= 0 {
		end = total
	}
	var times []float64
	if len(opts.At) > 0 {
		times = append(times, opts.At...)
		for i, t := range times {
			if math.IsNaN(t) || math.IsInf(t, 0) || t < 0 {
				return nil, fmt.Errorf("storyboard --at time %v is invalid (need a non-negative number)", t)
			}
			if total > 0 && t > total+1e-9 {
				return nil, fmt.Errorf("storyboard --at time %v is beyond the timeline duration %v", t, total)
			}
			if total > 0 && t > total-1e-3 {
				t = math.Max(0, total-1e-3)
			}
			times[i] = math.Round(t*1000) / 1000
		}
		sort.Float64s(times)
		deduped := times[:0]
		for _, t := range times {
			if len(deduped) == 0 || math.Abs(deduped[len(deduped)-1]-t) >= 1e-3 {
				deduped = append(deduped, t)
			}
		}
		times = deduped
		if len(times) > MaxStoryboardFrames {
			return nil, fmt.Errorf("storyboard takes at most %d frames (got %d)", MaxStoryboardFrames, len(times))
		}
	} else {
		start := opts.Start + opts.Offset
		if start < 0 {
			return nil, fmt.Errorf("storyboard start must be >= 0 (start %v + offset %v)", opts.Start, opts.Offset)
		}
		if end <= start {
			return nil, fmt.Errorf("storyboard range is empty (start %v >= end %v)", start, end)
		}
		for t := start; t < end-1e-9; t += every {
			times = append(times, math.Round(t*1000)/1000)
			if len(times) > MaxStoryboardFrames {
				return nil, fmt.Errorf("storyboard would need more than %d frames; increase --every or use --at/--from/--to", MaxStoryboardFrames)
			}
		}
		if len(times) == 0 {
			times = []float64{math.Round(start*1000) / 1000}
		}
	}
	cols := opts.Columns
	if cols <= 0 {
		cols = 4
	}
	if cols > len(times) {
		cols = len(times)
	}
	tile := opts.TileWidth
	if tile <= 0 {
		tile = 320
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	frames := make([]image.Image, 0, len(times))
	var warnings []string
	seenWarn := map[string]bool{}
	tileW, tileH := 0, 0
	for _, at := range times {
		res, err := Snapshot(ctx, host, SnapshotOptions{
			DocumentPath: opts.DocumentPath, Doc: doc, At: at, MaxEdge: tile, Timeout: timeout,
			AllowFontFallback: opts.AllowFontFallback,
		})
		if err != nil {
			return nil, fmt.Errorf("frame at %vs: %w", at, err)
		}
		img, _, err := image.Decode(bytes.NewReader(res.Image))
		if err != nil {
			return nil, fmt.Errorf("decode frame at %vs: %w", at, err)
		}
		for _, w := range res.Warnings {
			if !seenWarn[w] {
				seenWarn[w] = true
				warnings = append(warnings, w)
			}
		}
		if b := img.Bounds(); b.Dx() > tileW {
			tileW = b.Dx()
		}
		if b := img.Bounds(); b.Dy() > tileH {
			tileH = b.Dy()
		}
		frames = append(frames, img)
	}
	rows := (len(frames) + cols - 1) / cols
	sheet := image.NewRGBA(image.Rect(0, 0, cols*tileW, rows*tileH))
	// dark gutter so tiles are visually separated
	draw.Draw(sheet, sheet.Bounds(), &image.Uniform{color.RGBA{R: 0x11, G: 0x11, B: 0x11, A: 0xff}}, image.Point{}, draw.Src)
	for i, img := range frames {
		col := i % cols
		row := i / cols
		b := img.Bounds()
		// center each tile in its cell
		ox := col*tileW + (tileW-b.Dx())/2
		oy := row*tileH + (tileH-b.Dy())/2
		draw.Draw(sheet, image.Rect(ox, oy, ox+b.Dx(), oy+b.Dy()), img, b.Min, draw.Src)
	}
	var buf bytes.Buffer
	format := strings.ToLower(strings.TrimSpace(opts.Format))
	mime := "image/png"
	switch format {
	case "", "png":
		if err := png.Encode(&buf, sheet); err != nil {
			return nil, err
		}
	case "jpg", "jpeg":
		mime = "image/jpeg"
		if err := jpeg.Encode(&buf, sheet, &jpeg.Options{Quality: 90}); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported storyboard format %q (use png or jpeg)", opts.Format)
	}
	return &StoryboardResult{
		Image:    buf.Bytes(),
		Mime:     mime,
		Width:    cols * tileW,
		Height:   rows * tileH,
		Columns:  cols,
		Times:    times,
		Warnings: warnings,
	}, nil
}
