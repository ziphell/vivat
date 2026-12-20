package timeline

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"math"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
)

// MaxStoryboardFrames bounds one contact sheet.
const MaxStoryboardFrames = 36

// StoryboardOptions controls a contact-sheet render.
type StoryboardOptions struct {
	DocumentPath string
	Doc          *Document
	Every        float64 // seconds between frames (default 1)
	Start        float64
	End          float64 // 0 = document duration
	Columns      int     // default 4
	TileWidth    int     // longest edge of each tile in pixels (default 320)
	Timeout      time.Duration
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
	every := opts.Every
	if every <= 0 {
		every = 1
	}
	end := opts.End
	if end <= 0 {
		end = doc.Duration()
	}
	if end <= opts.Start {
		return nil, fmt.Errorf("storyboard range is empty (start %v >= end %v)", opts.Start, end)
	}
	var times []float64
	for t := opts.Start; t < end-1e-9; t += every {
		times = append(times, math.Round(t*1000)/1000)
		if len(times) > MaxStoryboardFrames {
			return nil, fmt.Errorf("storyboard would need more than %d frames; increase --every", MaxStoryboardFrames)
		}
	}
	if len(times) == 0 {
		times = []float64{opts.Start}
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
	if err := png.Encode(&buf, sheet); err != nil {
		return nil, err
	}
	return &StoryboardResult{
		Image:    buf.Bytes(),
		Mime:     "image/png",
		Width:    cols * tileW,
		Height:   rows * tileH,
		Columns:  cols,
		Times:    times,
		Warnings: warnings,
	}, nil
}
