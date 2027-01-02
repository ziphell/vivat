package embed

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
)

// Gemma4 image preprocessing for the vision encoder, mirrored from the
// transformers.js Gemma4ImageProcessor the browser page uses:
//
//   - convert to RGB (alpha dropped)
//   - resize so the area is ≈ max_soft_tokens * pool² * patch² pixels, with
//     both sides rounded down to multiples of pool*patch (48)
//   - bicubic resample (resample=3 in processor_config.json)
//   - rescale 1/255, patchify into 16×16 patches (row-major, RGB interleaved)
//   - pixel_position_ids = (col, row) per patch
const (
	gemmaPatchSize   = 16
	gemmaPoolKernel  = 3
	gemmaMaxSoftToks = 280
)

type gemmaImageInput struct {
	patches   int       // number of 16×16 patches
	pixels    []float32 // [patches*768], RGB interleaved, 0..1
	positions []int64   // [patches*2], (col,row)
}

// gemmaTargetSize mirrors k2() of the Gemma4 image processor.
func gemmaTargetSize(h, w int) (newH, newW int, err error) {
	if h <= 0 || w <= 0 {
		return 0, 0, fmt.Errorf("invalid image size %dx%d", w, h)
	}
	n := float64(gemmaMaxSoftToks * gemmaPoolKernel * gemmaPoolKernel) // 2520
	r := float64(gemmaPatchSize)
	s := float64(gemmaPoolKernel)
	a := n * r * r
	o := math.Sqrt(a / (float64(h) * float64(w)))
	i := s * r
	l := math.Floor(o*float64(h)/i) * i
	c := math.Floor(o*float64(w)/i) * i
	if l == 0 && c == 0 {
		return 0, 0, fmt.Errorf("image %dx%d too small to resize to a %dx%d patch grid", w, h, gemmaPoolKernel*gemmaPatchSize, gemmaPoolKernel*gemmaPatchSize)
	}
	d := math.Floor(n/(s*s)) * i
	if l == 0 {
		l = i
		c = math.Min(math.Floor(float64(w)/float64(h))*i, d)
	} else if c == 0 {
		c = i
		l = math.Min(math.Floor(float64(h)/float64(w))*i, d)
	}
	return int(l), int(c), nil
}

// decodeRGB decodes an image file to an interleaved RGB float32 buffer in
// 0..1 (alpha dropped, like transformers.js RawImage.rgb()).
func decodeRGB(path string) (w, h int, rgb []float32, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return 0, 0, nil, fmt.Errorf("decode image: %w", err)
	}
	b := img.Bounds()
	w, h = b.Dx(), b.Dy()
	rgb = make([]float32, w*h*3)
	switch src := img.(type) {
	case *image.YCbCr:
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				yi := src.YOffset(b.Min.X+x, b.Min.Y+y)
				ci := src.COffset(b.Min.X+x, b.Min.Y+y)
				r, g, bl := color.YCbCrToRGB(src.Y[yi], src.Cb[ci], src.Cr[ci])
				o := (y*w + x) * 3
				rgb[o] = float32(r) / 255
				rgb[o+1] = float32(g) / 255
				rgb[o+2] = float32(bl) / 255
			}
		}
	case *image.NRGBA:
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				i := src.PixOffset(b.Min.X+x, b.Min.Y+y)
				o := (y*w + x) * 3
				rgb[o] = float32(src.Pix[i]) / 255
				rgb[o+1] = float32(src.Pix[i+1]) / 255
				rgb[o+2] = float32(src.Pix[i+2]) / 255
			}
		}
	case *image.RGBA:
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				i := src.PixOffset(b.Min.X+x, b.Min.Y+y)
				o := (y*w + x) * 3
				rgb[o] = float32(src.Pix[i]) / 255
				rgb[o+1] = float32(src.Pix[i+1]) / 255
				rgb[o+2] = float32(src.Pix[i+2]) / 255
			}
		}
	default:
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
				o := (y*w + x) * 3
				rgb[o] = float32(r>>8) / 255
				rgb[o+1] = float32(g>>8) / 255
				rgb[o+2] = float32(bl>>8) / 255
			}
		}
	}
	return w, h, rgb, nil
}

// bicubicKernel is the PIL/Mitchell-style bicubic filter with a = -0.5.
func bicubicKernel(x float64) float64 {
	const a = -0.5
	x = math.Abs(x)
	if x <= 1 {
		return ((a+2)*x-(a+3))*x*x + 1
	}
	if x < 2 {
		return ((a*x-5*a)*x+8*a)*x - 4*a
	}
	return 0
}

// resizeBicubic resamples an interleaved RGB float buffer (srcW×srcH) to
// dstW×dstH with a separable bicubic filter whose support scales with the
// downscale factor (PIL ImagingResample antialias behaviour).
func resizeBicubic(src []float32, srcW, srcH, dstW, dstH int) []float32 {
	tmp := make([]float32, dstW*srcH*3)
	// Horizontal pass. PIL's resample evaluates the bicubic filter at
	// (i-center)/filterscale with filterscale = max(1, downscale), and the
	// filter's own support reaches 2 in those units.
	hScale := float64(srcW) / float64(dstW)
	hSupport := 2.0
	hFilterScale := 1.0
	if hScale > 1 {
		hSupport *= hScale
		hFilterScale = hScale
	}
	contrib := make([][]struct {
		idx int
		w   float64
	}, dstW)
	for x := 0; x < dstW; x++ {
		center := (float64(x)+0.5)*hScale - 0.5
		lo := int(math.Floor(center-hSupport)) + 1
		hi := int(math.Floor(center + hSupport))
		var ws []float64
		var idxs []int
		sum := 0.0
		for i := lo; i <= hi; i++ {
			if i < 0 || i >= srcW {
				continue
			}
			w := bicubicKernel((float64(i) - center) / hFilterScale)
			if w == 0 {
				continue
			}
			ws = append(ws, w)
			idxs = append(idxs, i)
			sum += w
		}
		if sum == 0 {
			// Degenerate: nearest neighbour.
			i := int(math.Floor(center + 0.5))
			if i < 0 {
				i = 0
			}
			if i >= srcW {
				i = srcW - 1
			}
			contrib[x] = []struct {
				idx int
				w   float64
			}{{i, 1}}
			continue
		}
		c := make([]struct {
			idx int
			w   float64
		}, len(ws))
		for j := range ws {
			c[j].idx, c[j].w = idxs[j], ws[j]/sum
		}
		contrib[x] = c
	}
	for y := 0; y < srcH; y++ {
		srow := y * srcW * 3
		drow := y * dstW * 3
		for x := 0; x < dstW; x++ {
			var r, g, b float64
			for _, c := range contrib[x] {
				o := srow + c.idx*3
				r += float64(src[o]) * c.w
				g += float64(src[o+1]) * c.w
				b += float64(src[o+2]) * c.w
			}
			o := drow + x*3
			tmp[o] = float32(r)
			tmp[o+1] = float32(g)
			tmp[o+2] = float32(b)
		}
	}
	// Vertical pass.
	out := make([]float32, dstW*dstH*3)
	vScale := float64(srcH) / float64(dstH)
	vSupport := 2.0
	vFilterScale := 1.0
	if vScale > 1 {
		vSupport *= vScale
		vFilterScale = vScale
	}
	for y := 0; y < dstH; y++ {
		center := (float64(y)+0.5)*vScale - 0.5
		lo := int(math.Floor(center-vSupport)) + 1
		hi := int(math.Floor(center + vSupport))
		type cw struct {
			idx int
			w   float64
		}
		var cs []cw
		sum := 0.0
		for i := lo; i <= hi; i++ {
			if i < 0 || i >= srcH {
				continue
			}
			w := bicubicKernel((float64(i) - center) / vFilterScale)
			if w == 0 {
				continue
			}
			cs = append(cs, cw{i, w})
			sum += w
		}
		orow := y * dstW * 3
		if sum == 0 {
			i := int(math.Floor(center + 0.5))
			if i < 0 {
				i = 0
			}
			if i >= srcH {
				i = srcH - 1
			}
			copy(out[orow:orow+dstW*3], tmp[i*dstW*3:(i+1)*dstW*3])
			continue
		}
		for x := 0; x < dstW; x++ {
			var r, g, b float64
			for _, c := range cs {
				o := c.idx*dstW*3 + x*3
				w := c.w / sum
				r += float64(tmp[o]) * w
				g += float64(tmp[o+1]) * w
				b += float64(tmp[o+2]) * w
			}
			o := orow + x*3
			out[o] = float32(clamp01(r))
			out[o+1] = float32(clamp01(g))
			out[o+2] = float32(clamp01(b))
		}
	}
	return out
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// preprocessGemmaImage runs the Gemma4 image pipeline on one image file and
// returns the vision encoder's two input tensors.
func preprocessGemmaImage(path string) (*gemmaImageInput, error) {
	w, h, rgb, err := decodeRGB(path)
	if err != nil {
		return nil, err
	}
	newH, newW, err := gemmaTargetSize(h, w)
	if err != nil {
		return nil, err
	}
	resized := rgb
	if newH != h || newW != w {
		resized = resizeBicubic(rgb, w, h, newW, newH)
	}
	rows := newH / gemmaPatchSize
	cols := newW / gemmaPatchSize
	if rows == 0 || cols == 0 || rows%gemmaPoolKernel != 0 || cols%gemmaPoolKernel != 0 {
		return nil, errors.New("internal: resized grid is not a multiple of the pooling kernel")
	}
	patches := rows * cols
	dim := gemmaPatchSize * gemmaPatchSize * 3
	pixels := make([]float32, patches*dim)
	positions := make([]int64, 0, patches*2)
	k := 0
	for v := 0; v < rows; v++ {
		for b := 0; b < cols; b++ {
			for y := 0; y < gemmaPatchSize; y++ {
				srow := (v*gemmaPatchSize + y) * newW * 3
				for x := 0; x < gemmaPatchSize; x++ {
					o := srow + (b*gemmaPatchSize+x)*3
					pixels[k] = resized[o]
					pixels[k+1] = resized[o+1]
					pixels[k+2] = resized[o+2]
					k += 3
				}
			}
			positions = append(positions, int64(b), int64(v))
		}
	}
	return &gemmaImageInput{patches: patches, pixels: pixels, positions: positions}, nil
}
