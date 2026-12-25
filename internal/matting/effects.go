package matting

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strconv"
	"strings"
)

const (
	defaultContourColor = "#FFFFFF"
	defaultContourSize  = 10
	maxContourSize      = 100
)

// cutoutEffects is the normalized post-processing request for a local cutout.
type cutoutEffects struct {
	contour bool
	color   color.NRGBA
	size    int
	crop    bool
}

func (e cutoutEffects) active() bool { return e.contour || e.crop }

func normalizeCutoutEffects(opts Options) (cutoutEffects, error) {
	fx := cutoutEffects{contour: opts.Contour, crop: opts.CropBackground}
	if !fx.contour {
		return fx, nil
	}
	raw := strings.TrimSpace(opts.ContourColor)
	if raw == "" {
		raw = defaultContourColor
	}
	col, err := parseHexColor(raw)
	if err != nil {
		return fx, fmt.Errorf("contour color: %w", err)
	}
	fx.color = col
	size := opts.ContourSize
	if size == 0 {
		size = defaultContourSize
	}
	if size < 1 || size > maxContourSize {
		return fx, fmt.Errorf("contour size must be 1..%d px (got %d)", maxContourSize, size)
	}
	fx.size = size
	return fx, nil
}

func parseHexColor(raw string) (color.NRGBA, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return color.NRGBA{}, fmt.Errorf("expected #RRGGBB, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("expected #RRGGBB, got %q", raw)
	}
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}, nil
}

// apply renders the requested post-processing on a transparent cutout PNG.
func (e cutoutEffects) apply(pngData []byte) ([]byte, error) {
	if !e.active() {
		return pngData, nil
	}
	src, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		return nil, fmt.Errorf("decode cutout PNG: %w", err)
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("cutout PNG has empty bounds")
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), src, b.Min, draw.Src)
	if e.contour {
		addContour(img, e.color, e.size)
	}
	out := img
	if e.crop {
		out = cropOpaque(img)
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := enc.Encode(&buf, out); err != nil {
		return nil, fmt.Errorf("encode cutout PNG: %w", err)
	}
	return buf.Bytes(), nil
}

// addContour draws a solid outline of size px around the alpha silhouette. The
// distance field is an approximate Euclidean chamfer transform, so the outline
// follows curves without doing a per-pixel disk scan.
func addContour(img *image.NRGBA, col color.NRGBA, size int) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return
	}
	const inf = float32(1e9)
	const diag = float32(math.Sqrt2)
	dist := make([]float32, w*h)
	hasForeground := false
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride:]
		for x := 0; x < w; x++ {
			if row[x*4+3] > 16 {
				dist[y*w+x] = 0
				hasForeground = true
			} else {
				dist[y*w+x] = inf
			}
		}
	}
	if !hasForeground {
		return
	}
	// Forward pass: left, up-left, up, up-right.
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			if dist[i] == 0 {
				continue
			}
			d := dist[i]
			if x > 0 && dist[i-1]+1 < d {
				d = dist[i-1] + 1
			}
			if y > 0 {
				if x > 0 && dist[i-w-1]+diag < d {
					d = dist[i-w-1] + diag
				}
				if dist[i-w]+1 < d {
					d = dist[i-w] + 1
				}
				if x+1 < w && dist[i-w+1]+diag < d {
					d = dist[i-w+1] + diag
				}
			}
			dist[i] = d
		}
	}
	// Backward pass: right, down-right, down, down-left.
	for y := h - 1; y >= 0; y-- {
		for x := w - 1; x >= 0; x-- {
			i := y*w + x
			if dist[i] == 0 {
				continue
			}
			d := dist[i]
			if x+1 < w && dist[i+1]+1 < d {
				d = dist[i+1] + 1
			}
			if y+1 < h {
				if x+1 < w && dist[i+w+1]+diag < d {
					d = dist[i+w+1] + diag
				}
				if dist[i+w]+1 < d {
					d = dist[i+w] + 1
				}
				if x > 0 && dist[i+w-1]+diag < d {
					d = dist[i+w-1] + diag
				}
			}
			dist[i] = d
		}
	}

	limit := float32(size) + 0.5
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride:]
		for x := 0; x < w; x++ {
			d := dist[y*w+x]
			if d > limit {
				continue
			}
			coverage := limit - d
			if coverage > 1 {
				coverage = 1
			}
			if coverage <= 0 {
				continue
			}
			o := x * 4
			sa := float64(row[o+3]) / 255
			ba := float64(coverage)
			inv := ba * (1 - sa)
			outA := sa + inv
			if outA <= 0 {
				continue
			}
			r := (float64(row[o])*sa + float64(col.R)*inv) / outA
			g := (float64(row[o+1])*sa + float64(col.G)*inv) / outA
			bl := (float64(row[o+2])*sa + float64(col.B)*inv) / outA
			row[o] = uint8(math.Round(r))
			row[o+1] = uint8(math.Round(g))
			row[o+2] = uint8(math.Round(bl))
			row[o+3] = uint8(math.Round(outA * 255))
		}
	}
}

// cropOpaque trims fully transparent edges so the result tightly wraps the
// subject's alpha bounding box.
func cropOpaque(img *image.NRGBA) *image.NRGBA {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	minX, minY, maxX, maxY := w, h, -1, -1
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride:]
		for x := 0; x < w; x++ {
			if row[x*4+3] == 0 {
				continue
			}
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if maxX < minX || maxY < minY {
		return img
	}
	cw, ch := maxX-minX+1, maxY-minY+1
	if cw == w && ch == h && minX == 0 && minY == 0 {
		return img
	}
	out := image.NewNRGBA(image.Rect(0, 0, cw, ch))
	for y := 0; y < ch; y++ {
		srcOff := (minY+y)*img.Stride + minX*4
		dstOff := y * out.Stride
		copy(out.Pix[dstOff:dstOff+cw*4], img.Pix[srcOff:srcOff+cw*4])
	}
	return out
}
