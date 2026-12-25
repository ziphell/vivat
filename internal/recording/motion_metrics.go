package recording

import (
	"bytes"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"math"
)

// The picture-change metrics the motion page computes in JavaScript, ported to Go so a
// timeline's rendered frames can be measured without a video file. Formulas mirror
// pages/motion-page.js (and Craft's motion-metrics.ts) exactly.

type motionFeatures struct {
	gray       []byte
	brightness float64
	rgb        [3]uint8
	hist       []float64
	luma       []float64
}

func motionGridSize(width, height int) (int, int) {
	if width >= height {
		gh := int(math.Round(float64(32*height) / float64(width)))
		if gh < 4 {
			gh = 4
		}
		return 32, gh
	}
	gw := int(math.Round(float64(32*width) / float64(height)))
	if gw < 4 {
		gw = 4
	}
	return gw, 32
}

func jsRound(v float64) float64 { return math.Floor(v + 0.5) }

// motionFeaturesOf decodes one frame and reduces it to luma, brightness, HSV histogram and a
// downscaled luma grid.
func motionFeaturesOf(img image.Image, gw, gh int) (*motionFeatures, error) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, errImageEmpty
	}
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	pixels := rgba.Pix

	total := w * h
	gray := make([]byte, total)
	var brightSum int64
	var redSum, greenSum, blueSum int64
	for i, p := 0, 0; i < total; i, p = i+1, p+4 {
		rp, gp, bp := int(pixels[p]), int(pixels[p+1]), int(pixels[p+2])
		g := (rp*77 + gp*150 + bp*29) >> 8
		gray[i] = byte(g)
		brightSum += int64(g)
		redSum += int64(rp)
		greenSum += int64(gp)
		blueSum += int64(bp)
	}
	brightness := 0.0
	rgb := [3]uint8{}
	if total > 0 {
		brightness = float64(brightSum) / (255 * float64(total))
		rgb = [3]uint8{
			uint8(math.Round(float64(redSum) / float64(total))),
			uint8(math.Round(float64(greenSum) / float64(total))),
			uint8(math.Round(float64(blueSum) / float64(total))),
		}
	}

	hist := make([]float64, 128)
	counted := 0
	pixelStep := 1
	if total > 40000 {
		pixelStep = 2
	}
	for i, p := 0, 0; i < total; i, p = i+1, p+4 {
		if pixelStep == 2 && i%2 != 0 {
			continue
		}
		r := float64(pixels[p]) / 255
		g := float64(pixels[p+1]) / 255
		bl := float64(pixels[p+2]) / 255
		max := math.Max(r, math.Max(g, bl))
		min := math.Min(r, math.Min(g, bl))
		d := max - min
		s := 0.0
		if max != 0 {
			s = d / max
		}
		v := max
		hb := 0
		if s >= 0.15 && d > 1e-6 {
			hVal := 0.0
			switch {
			case max == r:
				hVal = math.Mod((g-bl)/d, 6)
			case max == g:
				hVal = (bl-r)/d + 2
			default:
				hVal = (r-g)/d + 4
			}
			if hVal < 0 {
				hVal += 6
			}
			hb = int(math.Floor(hVal*8/6)) % 8
			if hb < 0 {
				hb += 8
			}
		}
		sb := int(math.Floor(s * 4))
		if sb > 3 {
			sb = 3
		}
		vb := int(math.Floor(v * 4))
		if vb > 3 {
			vb = 3
		}
		hist[hb*16+sb*4+vb] += 1
		counted++
	}
	if counted > 0 {
		for i := range hist {
			hist[i] /= float64(counted)
		}
	}

	luma := make([]float64, gw*gh)
	counts := make([]float64, gw*gh)
	for y := 0; y < h; y++ {
		gy := int(math.Floor(float64(y*gh) / float64(h)))
		if gy >= gh {
			gy = gh - 1
		}
		for x := 0; x < w; x++ {
			gx := int(math.Floor(float64(x*gw) / float64(w)))
			if gx >= gw {
				gx = gw - 1
			}
			cell := gy*gw + gx
			luma[cell] += float64(gray[y*w+x])
			counts[cell] += 1
		}
	}
	for i := range luma {
		if counts[i] > 0 {
			luma[i] /= counts[i]
		}
	}
	return &motionFeatures{gray: gray, brightness: brightness, rgb: rgb, hist: hist, luma: luma}, nil
}

func motionMad(a, b []byte) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return clamp01(0)
	}
	var sum float64
	for i := range a {
		sum += math.Abs(float64(int(a[i]) - int(b[i])))
	}
	return clamp01(sum / (float64(len(a)) * 255))
}

func motionHistDistance(a, b []float64) float64 {
	var sum float64
	for i := range a {
		x, y := a[i], b[i]
		if x+y > 0 {
			sum += ((x - y) * (x - y)) / (x + y)
		}
	}
	return clamp01(sum * 0.5)
}

func motionSSIM(a, b []float64, gw, gh int) float64 {
	w := 4
	if gw < w {
		w = gw
	}
	if gh < w {
		w = gh
	}
	windowStep := w / 2
	if windowStep < 1 {
		windowStep = 1
	}
	const C1 = 6.5025
	const C2 = 58.5225
	var total float64
	windows := 0
	for y := 0; y+w <= gh; y += windowStep {
		for x := 0; x+w <= gw; x += windowStep {
			var sumA, sumB, sumAA, sumBB, sumAB float64
			for dy := 0; dy < w; dy++ {
				for dx := 0; dx < w; dx++ {
					index := (y+dy)*gw + x + dx
					va, vb := a[index], b[index]
					sumA += va
					sumB += vb
					sumAA += va * va
					sumBB += vb * vb
					sumAB += va * vb
				}
			}
			cnt := float64(w * w)
			muA := sumA / cnt
			muB := sumB / cnt
			varA := math.Max(0, sumAA/cnt-muA*muA)
			varB := math.Max(0, sumBB/cnt-muB*muB)
			cov := sumAB/cnt - muA*muB
			total += ((2*muA*muB + C1) * (2*cov + C2)) / ((muA*muA + muB*muB + C1) * (varA + varB + C2))
			windows++
		}
	}
	if windows == 0 {
		return 1
	}
	return clamp01(total / float64(windows))
}

func motionNormalizeLuma(g []float64) []float64 {
	var mean float64
	for _, v := range g {
		mean += v
	}
	mean /= math.Max(1, float64(len(g)))
	var variance float64
	for _, v := range g {
		d := v - mean
		variance += d * d
	}
	sd := math.Sqrt(variance / math.Max(1, float64(len(g))))
	if sd == 0 {
		sd = 1
	}
	out := make([]float64, len(g))
	for i, v := range g {
		out[i] = (v - mean) / sd
	}
	return out
}

// motionAligned compares the best pan/zoom shift's residual MAD with the unshifted one.
func motionAligned(a, b []float64, gw, gh int) float64 {
	na := motionNormalizeLuma(a)
	nb := motionNormalizeLuma(b)
	var rawSum float64
	for i := range na {
		rawSum += math.Abs(na[i] - nb[i])
	}
	rawMad := rawSum / math.Max(1, float64(len(na)))
	if rawMad < 0.02 {
		return 1
	}
	cx := float64(gw-1) / 2
	cy := float64(gh-1) / 2
	maxShift := int(math.Floor(float64(int(math.Min(float64(gw), float64(gh)))) / 3))
	if maxShift < 2 {
		maxShift = 2
	}
	scales := []float64{0.55, 0.65, 0.75, 0.85, 0.95, 1, 1.08, 1.18, 1.3, 1.45, 1.65, 1.9}
	best := rawMad
	for _, scale := range scales {
		inv := 1 / scale
		for dy := -maxShift; dy <= maxShift; dy++ {
			for dx := -maxShift; dx <= maxShift; dx++ {
				if scale == 1 && dx == 0 && dy == 0 {
					continue
				}
				var sum float64
				n := 0
				for y := 0; y < gh; y += 2 {
					yy := int(jsRound(cy + float64(y-int(cy))*inv + float64(dy)))
					if yy < 0 || yy >= gh {
						continue
					}
					for x := 0; x < gw; x += 2 {
						xx := int(jsRound(cx + float64(x-int(cx))*inv + float64(dx)))
						if xx < 0 || xx >= gw {
							continue
						}
						sum += math.Abs(na[yy*gw+xx] - nb[y*gw+x])
						n++
					}
				}
				if n > 0 {
					mad := sum / float64(n)
					if mad < best {
						best = mad
					}
				}
			}
		}
		if best <= rawMad*0.25 {
			return clamp01(best / rawMad)
		}
	}
	return clamp01(best / rawMad)
}

type motionAccumulator struct {
	gw, gh  int
	samples []MotionSample
	steps   []MotionStep
	prev    *motionFeatures
	prevMs  int64
	hasPrev bool
}

func newMotionAccumulator() *motionAccumulator {
	return &motionAccumulator{samples: make([]MotionSample, 0), steps: make([]MotionStep, 0)}
}

func (a *motionAccumulator) add(tMs int64, frame image.Image) error {
	if a.gw == 0 || a.gh == 0 {
		b := frame.Bounds()
		a.gw, a.gh = motionGridSize(b.Dx(), b.Dy())
	}
	feature, err := motionFeaturesOf(frame, a.gw, a.gh)
	if err != nil {
		return err
	}
	a.samples = append(a.samples, MotionSample{TMs: tMs, Brightness: roundTo(feature.brightness, 4), RGB: feature.rgb})
	if a.hasPrev {
		a.steps = append(a.steps, MotionStep{
			FromMs:  a.prevMs,
			ToMs:    tMs,
			DTms:    maxInt64(0, tMs-a.prevMs),
			Mad:     roundTo(motionMad(a.prev.gray, feature.gray), 4),
			Hist:    roundTo(motionHistDistance(a.prev.hist, feature.hist), 4),
			SSim:    roundTo(motionSSIM(a.prev.luma, feature.luma, a.gw, a.gh), 4),
			Aligned: roundTo(motionAligned(a.prev.luma, feature.luma, a.gw, a.gh), 4),
		})
	}
	a.prev = feature
	a.prevMs = tMs
	a.hasPrev = true
	return nil
}

func (a *motionAccumulator) raw(durationMs int64, requestedFps float64, stride int64, threshold float64, truncated bool) RawMotionAnalysis {
	firstMs, lastMs := int64(0), int64(0)
	if len(a.samples) > 0 {
		firstMs = a.samples[0].TMs
		lastMs = a.samples[len(a.samples)-1].TMs
	}
	actualFps := 1000 / math.Max(1, float64(stride))
	if len(a.samples) > 1 && lastMs > firstMs {
		actualFps = (1000 * float64(len(a.samples)-1)) / float64(lastMs-firstMs)
	}
	return RawMotionAnalysis{
		DurationMs:   durationMs,
		RequestedFPS: requestedFps,
		SampleFPS:    actualFps,
		Threshold:    threshold,
		Truncated:    truncated,
		Samples:      a.samples,
		Steps:        a.steps,
	}
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// planMotionSampleTimes mirrors the page's analysis grid: when the ceiling is smaller than the
// interval grid, samples spread evenly over the whole range.
func planMotionSampleTimes(rangeStart, rangeEnd, step int64, ceiling int) ([]int64, int64) {
	if ceiling < 1 {
		ceiling = 1
	}
	span := rangeEnd - rangeStart
	if span < 0 {
		span = 0
	}
	stride := int64(math.Ceil(float64(span) / float64(ceiling)))
	if stride < step {
		stride = step
	}
	times := make([]int64, 0, ceiling)
	if stride > step {
		denom := int64(ceiling - 1)
		if denom < 1 {
			denom = 1
		}
		for i := 0; i < ceiling; i++ {
			times = append(times, rangeStart+int64(jsRound(float64(span)*float64(i)/float64(denom))))
		}
	} else {
		for t := rangeStart; t <= rangeEnd; t += stride {
			times = append(times, t)
		}
		// Always include the tail when the grid leaves any gap > 1ms: a half-stride
		// threshold silently dropped the end of non-multiple ranges.
		if len(times) > 0 && rangeEnd-times[len(times)-1] > 1 {
			times = append(times, rangeEnd)
		}
	}
	return times, stride
}

var errImageEmpty = errorString("image has no pixels")

type errorString string

func (e errorString) Error() string { return string(e) }

// decodeMotionImage decodes rendered JPEG/PNG bytes for the measurement.
func decodeMotionImage(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}
