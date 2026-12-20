package timeline

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// JianyingOtioOptions configures ToJianyingOtio.
type JianyingOtioOptions struct {
	Name  string
	Cover string
	UUID  func() string
}

// JianyingOtioMediaFile is one media file inside the package's media/ folder.
type JianyingOtioMediaFile struct {
	Src      string `json:"src"`
	DestName string `json:"destName"`
	ZipPath  string `json:"zipPath"`
}

// JianyingOtioPackage is the content.otio JSON and its media manifest.
type JianyingOtioPackage struct {
	Content  map[string]any          `json:"content"`
	Media    []JianyingOtioMediaFile `json:"media"`
	Warnings []string                `json:"warnings"`
}

const otioFontScale = 1.0 / 3.0

var otioRatios = map[string]bool{
	"16:9": true, "9:16": true, "1:1": true, "4:3": true, "3:4": true, "4:5": true,
	"21:9": true, "2.35:1": true, "1.85:1": true, "3:2": true, "2:3": true,
}

func otioRationalTime(seconds float64) map[string]any {
	ticks := jyMicros(seconds)
	return map[string]any{"OTIO_SCHEMA": "RationalTime.1", "value": jyRound(float64(ticks)/1e6, 6), "rate": 1}
}

func otioTimeRange(start, duration float64) map[string]any {
	return map[string]any{"OTIO_SCHEMA": "TimeRange.1", "start_time": otioRationalTime(start), "duration": otioRationalTime(duration)}
}

func otioDurationRange(seconds float64) map[string]any {
	return otioTimeRange(0, math.Max(1, float64(jyMicros(seconds)))/1e6)
}

func otioCanvasRatio(width, height int) string {
	w, h := width, height
	d := jyGCD(w, h)
	if d == 0 {
		d = 1
	}
	ratio := fmt.Sprintf("%d:%d", w/d, h/d)
	if otioRatios[ratio] {
		return ratio
	}
	return ""
}

var otioUnsafeNameRe = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f]`)

func otioSafeMediaName(src string) string {
	name := strings.TrimSpace(otioUnsafeNameRe.ReplaceAllString(jyBaseName(src), "_"))
	if name == "" || name == "." || name == ".." {
		return "media"
	}
	return name
}

func otioUniqueName(src string, used map[string]bool) string {
	original := otioSafeMediaName(src)
	if !used[original] {
		used[original] = true
		return original
	}
	dot := strings.LastIndex(original, ".")
	stem, ext := original, ""
	if dot > 0 {
		stem, ext = original[:dot], original[dot:]
	}
	for index := 2; ; index++ {
		name := fmt.Sprintf("%s_%d%s", stem, index, ext)
		if !used[name] {
			used[name] = true
			return name
		}
	}
}

// otioParseColor turns a CSS colour into #RRGGBB plus alpha; alpha is split out
// because the protocol rejects alpha inside text colours.
func otioParseColor(raw string) (hex string, alpha float64, ok bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", 1, false
	}
	if m := regexp.MustCompile(`(?i)^#([0-9a-f])([0-9a-f])([0-9a-f])([0-9a-f])?$`).FindStringSubmatch(value); m != nil {
		h := strings.ToUpper("#" + m[1] + m[1] + m[2] + m[2] + m[3] + m[3])
		a := 1.0
		if m[4] != "" {
			v, _ := strconv.ParseInt(m[4]+m[4], 16, 64)
			a = float64(v) / 255
		}
		return h, a, true
	}
	if m := regexp.MustCompile(`(?i)^#([0-9a-f]{6})([0-9a-f]{2})?$`).FindStringSubmatch(value); m != nil {
		a := 1.0
		if m[2] != "" {
			v, _ := strconv.ParseInt(m[2], 16, 64)
			a = float64(v) / 255
		}
		return strings.ToUpper("#" + m[1]), a, true
	}
	if m := regexp.MustCompile(`(?i)^rgba?\(([^)]+)\)$`).FindStringSubmatch(value); m != nil {
		parts := strings.FieldsFunc(m[1], func(r rune) bool {
			return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '/' || r == '\r'
		})
		if len(parts) >= 3 {
			channel := func(part string) float64 {
				if strings.HasSuffix(part, "%") {
					f, _ := strconv.ParseFloat(strings.TrimSuffix(part, "%"), 64)
					return math.Round(f / 100 * 255)
				}
				f, _ := strconv.ParseFloat(part, 64)
				return math.Round(f)
			}
			r, g, b := channel(parts[0]), channel(parts[1]), channel(parts[2])
			if !math.IsNaN(r) && !math.IsNaN(g) && !math.IsNaN(b) {
				toHex := func(v float64) string {
					return fmt.Sprintf("%02x", int(clampF(v, 0, 255)))
				}
				a := 1.0
				if len(parts) >= 4 {
					if strings.HasSuffix(parts[3], "%") {
						f, _ := strconv.ParseFloat(strings.TrimSuffix(parts[3], "%"), 64)
						a = f / 100
					} else {
						f, _ := strconv.ParseFloat(parts[3], 64)
						a = f
					}
				}
				if math.IsNaN(a) {
					a = 1
				}
				return strings.ToUpper("#" + toHex(r) + toHex(g) + toHex(b)), clampF(a, 0, 1), true
			}
		}
	}
	return "", 1, false
}

func otioTextColorHex(raw, fallback string) string {
	if hex, _, ok := otioParseColor(raw); ok {
		return hex
	}
	return fallback
}

// otioGradientFirstColor reads the first colour of a gradient stored either as
// {colors:[...], ...} or as its CSS linear-gradient string.
func otioGradientFirstColor(v any) string {
	switch g := v.(type) {
	case map[string]any:
		switch colors := g["colors"].(type) {
		case []string:
			if len(colors) > 0 {
				return colors[0]
			}
		case []any:
			if len(colors) > 0 {
				return fmt.Sprint(colors[0])
			}
		}
	case string:
		if parsed, err := parseLinearGradient(g); err == nil {
			if colors, ok := parsed["colors"].([]string); ok && len(colors) > 0 {
				return colors[0]
			}
		}
	}
	return ""
}

func otioHasValue(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(t) != ""
	}
	return true
}

type otioBuildContext struct {
	uuid        func() string
	materialIDs map[string]string
	mediaNames  map[string]string // src -> zipPath
	media       *[]JianyingOtioMediaFile
	warnSet     map[string]bool
	warnings    *[]string
}

func (c *otioBuildContext) warn(message string) {
	if c.warnSet[message] {
		return
	}
	c.warnSet[message] = true
	*c.warnings = append(*c.warnings, message)
}

func (c *otioBuildContext) materialIDFor(src string) string {
	if id, ok := c.materialIDs[src]; ok {
		return id
	}
	id := c.uuid()
	c.materialIDs[src] = id
	return id
}

func (c *otioBuildContext) mediaReferenceFor(src string) map[string]any {
	materialID := c.materialIDFor(src)
	zipPath := c.mediaNames[src]
	return map[string]any{
		"OTIO_SCHEMA": "ExternalReference.1",
		"target_url":  zipPath,
		"name":        jyBaseName(src),
		"metadata":    map[string]any{"jianying": map[string]any{"material_id": materialID}},
	}
}

// otioClipTransformBlock maps a clip transform to the normalised block 剪映 uses.
func otioClipTransformBlock(t *jyClipTransform) map[string]any {
	if t == nil {
		return nil
	}
	neutral := t.X == 0 && t.Y == 0 && t.Scale == 1 && t.Rotation == 0 && !t.FlipX
	if neutral {
		return nil
	}
	block := map[string]any{
		"transform": map[string]any{"x": jyRound(t.X*2, 6), "y": jyRound(-t.Y*2, 6)},
		"scale":     map[string]any{"x": t.Scale, "y": t.Scale},
	}
	if t.Rotation != 0 {
		block["rotation"] = t.Rotation
	}
	if t.FlipX {
		block["flip"] = map[string]any{"horizontal": true, "vertical": false}
	}
	return block
}

func otioTextClipBlock(overlay Overlay, style map[string]any) map[string]any {
	box := jyResolveOverlayBox(overlay)
	block := map[string]any{
		"transform": map[string]any{
			"x": jyRound((box.X+box.W/2)*2-1, 6),
			"y": jyRound(1-(box.Y+box.H/2)*2, 6),
		},
		"scale": map[string]any{"x": 1, "y": 1},
	}
	if rotate := jyNumber(style, "rotate", 0); rotate != 0 {
		block["rotation"] = rotate
	}
	return block
}

type otioKeyframesResult struct {
	Keyframes map[string]any
	Base      *jyClipTransform
}

// otioKeyframesBlock builds linear X/Y/scale/rotation keyframes and reports what
// the protocol cannot animate.
func otioKeyframesBlock(clip *Clip, warn func(string)) otioKeyframesResult {
	if len(clip.Keyframes) == 0 {
		return otioKeyframesResult{}
	}
	playbackMicros := int64(1)
	if m := jyMicros(clip.For); m > 1 {
		playbackMicros = m
	}
	frames := append([]map[string]any(nil), clip.Keyframes...)
	sort.SliceStable(frames, func(i, j int) bool { return toFloat(frames[i]["time"]) < toFloat(frames[j]["time"]) })
	type frame struct {
		timeUs int64
		tf     jyClipTransform
	}
	byTime := map[int64]frame{}
	order := make([]int64, 0, len(frames))
	for _, rawFrame := range frames {
		timeUs := jyMicros(toFloat(rawFrame["time"]))
		if timeUs < 0 {
			timeUs = 0
		}
		if timeUs > playbackMicros-1 {
			timeUs = playbackMicros - 1
		}
		tfMap, _ := rawFrame["transform"].(map[string]any)
		tf := jyClipTransform{X: 0, Y: 0, Scale: 1, Rotation: 0, Radius: 0}
		if tfMap != nil {
			tf.X = jyNumber(tfMap, "x", 0)
			tf.Y = jyNumber(tfMap, "y", 0)
			tf.Scale = jyNumber(tfMap, "scale", 1)
			tf.Rotation = jyNumber(tfMap, "rotation", 0)
			tf.Radius = jyNumber(tfMap, "radius", 0)
			tf.FlipX = jyBoolVal(tfMap, "flipX")
		}
		if _, seen := byTime[timeUs]; !seen {
			order = append(order, timeUs)
		}
		byTime[timeUs] = frame{timeUs: timeUs, tf: tf}
		if easing, _ := rawFrame["easing"].(string); easing != "" && easing != "linear" {
			warn("关键帧缓动未随草稿导出（剪映按线性插值处理）")
		}
		if opacity, exists := rawFrame["opacity"]; exists && opacity != nil {
			if toFloat(opacity) != jyClipOpacity(clip) {
				warn("透明度动画未随草稿导出")
			}
		}
		if tf.Radius > 0 {
			warn("圆角未随草稿导出")
		}
		if tf.FlipX {
			warn("翻转动画未随草稿导出")
		}
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	x := make([]any, 0, len(order))
	y := make([]any, 0, len(order))
	scaleX := make([]any, 0, len(order))
	scaleY := make([]any, 0, len(order))
	rotation := make([]any, 0, len(order))
	for _, timeUs := range order {
		f := byTime[timeUs]
		x = append(x, map[string]any{"time_us": timeUs, "value": jyRound(f.tf.X*2, 6)})
		y = append(y, map[string]any{"time_us": timeUs, "value": jyRound(-f.tf.Y*2, 6)})
		scaleX = append(scaleX, map[string]any{"time_us": timeUs, "value": f.tf.Scale})
		scaleY = append(scaleY, map[string]any{"time_us": timeUs, "value": f.tf.Scale})
		rotation = append(rotation, map[string]any{"time_us": timeUs, "value": f.tf.Rotation})
	}
	transform := map[string]any{"x": x, "y": y}
	scale := map[string]any{"x": scaleX, "y": scaleY}
	kf := map[string]any{}
	if len(transform) > 0 {
		kf["transform"] = transform
	}
	if len(scale) > 0 {
		kf["scale"] = scale
	}
	if len(rotation) > 0 {
		kf["rotation"] = rotation
	}
	result := otioKeyframesResult{}
	if len(kf) > 0 {
		result.Keyframes = kf
	}
	if len(order) > 0 {
		base := byTime[order[0]].tf
		result.Base = &base
	}
	return result
}

// otioVolumeKeyframesBlock maps clip-local volume points to absolute gain 0..1.
func otioVolumeKeyframesBlock(clip *Clip, playbackMicros int64) []any {
	if len(clip.Automation) == 0 {
		return nil
	}
	base := clipVolumeOf(clip)
	points := append([]VolumePoint(nil), clip.Automation...)
	sort.SliceStable(points, func(i, j int) bool { return points[i].Time < points[j].Time })
	maxTime := playbackMicros - 1
	if maxTime < 0 {
		maxTime = 0
	}
	byTime := map[int64]float64{}
	order := make([]int64, 0, len(points))
	for _, point := range points {
		timeUs := jyMicros(point.Time)
		if timeUs < 0 {
			timeUs = 0
		}
		if timeUs > maxTime {
			timeUs = maxTime
		}
		value := base * point.Value
		if math.IsNaN(value) || value < 0 {
			value = 0
		}
		if _, seen := byTime[timeUs]; !seen {
			order = append(order, timeUs)
		}
		byTime[timeUs] = value
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	out := make([]any, 0, len(order))
	for _, timeUs := range order {
		out = append(out, map[string]any{"time_us": timeUs, "value": jyRound(byTime[timeUs], 6)})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// otioClipMarkersBlock maps source-time clip markers onto the clip's exported range.
func otioClipMarkersBlock(clip *Clip, isImage bool, movingSpeed float64, warn func(string)) []any {
	if len(clip.Markers) == 0 {
		return nil
	}
	sourceStart := 0.0
	speed := 1.0
	if !isImage {
		sourceStart = math.Max(0, clip.In)
		speed = movingSpeed
	}
	duration := math.Max(0, clip.For)
	markers := make([]any, 0)
	skipped := false
	for _, marker := range clip.Markers {
		offset := (marker.Time - sourceStart) / speed
		if offset < -1e-6 || offset > duration+1e-6 {
			skipped = true
			continue
		}
		start := math.Min(duration, math.Max(0, offset))
		length := math.Min(duration-start, math.Max(0, marker.Duration/speed))
		entry := map[string]any{
			"OTIO_SCHEMA":  "Marker.2",
			"marked_range": otioTimeRange(start, length),
		}
		if marker.Name != "" {
			entry["name"] = marker.Name
		}
		if marker.Comment != "" {
			entry["comment"] = marker.Comment
		}
		if marker.Color != "" {
			entry["color"] = strings.ToUpper(marker.Color)
		}
		markers = append(markers, entry)
	}
	if skipped {
		warn("片段使用范围外的剪辑标记未随草稿导出")
	}
	if len(markers) == 0 {
		return nil
	}
	return markers
}

func otioMediaClip(ctx *otioBuildContext, clip *Clip, track *Track) map[string]any {
	isAudio := track.Kind == "audio"
	isImage := !isAudio && jyImageRe.MatchString(clip.Src)
	playbackMicros := jyMicros(clip.For)
	if playbackMicros < 1 {
		playbackMicros = 1
	}
	jianying := map[string]any{}
	movingSpeed := math.Min(100, math.Max(0.1, ClipSpeed(clip)))
	if clip.Freeze {
		movingSpeed = 0.1
	}
	if clip.Freeze && !isImage {
		ctx.warn("定格按 0.1 倍速近似导出")
	}
	sourceDuration := clip.For * movingSpeed
	sourceStart := math.Max(0, clip.In)
	if isImage {
		sourceDuration = clip.For
		sourceStart = 0
	}
	if !isAudio {
		base := jyClipTransformOf(clip)
		var basePtr *jyClipTransform
		if clip.Transform != nil {
			b := base
			basePtr = &b
		}
		kb := otioKeyframesBlock(clip, ctx.warn)
		visual := basePtr
		if kb.Base != nil {
			visual = kb.Base
		}
		if block := otioClipTransformBlock(visual); block != nil {
			jianying["clip"] = block
		}
		if kb.Keyframes != nil {
			jianying["keyframes"] = kb.Keyframes
		}
		if visual != nil && visual.Radius > 0 {
			ctx.warn("圆角未随草稿导出")
		}
		if clip.Opacity != nil && *clip.Opacity != 1 {
			ctx.warn("透明度未随草稿导出")
		}
		if clip.Crop != nil {
			x := jyNumber(clip.Crop, "x", 0)
			y := jyNumber(clip.Crop, "y", 0)
			w := jyNumber(clip.Crop, "w", 1)
			h := jyNumber(clip.Crop, "h", 1)
			if x != 0 || y != 0 || w != 1 || h != 1 {
				left := clampF(x, 0, 1)
				top := clampF(y, 0, 1)
				right := clampF(x+w, 0, 1)
				bottom := clampF(y+h, 0, 1)
				if right > left && bottom > top {
					jianying["crop"] = map[string]any{"left": left, "top": top, "right": right, "bottom": bottom}
				}
			}
		}
		if !isImage {
			if movingSpeed != 1 {
				jianying["speed"] = movingSpeed
			}
			if volume := clipVolumeOf(clip); volume != 1 {
				jianying["volume"] = jyRound(volume, 6)
			}
			if clip.Fade != nil && (clip.Fade.FadeIn > 0 || clip.Fade.FadeOut > 0) {
				ctx.warn("视频自带声音的淡入淡出未随草稿导出")
			}
			if len(clip.Automation) > 0 {
				ctx.warn("视频自带声音的音量关键帧未随草稿导出")
			}
		}
	}
	if isAudio {
		speed := math.Min(100, math.Max(0.1, ClipSpeed(clip)))
		if speed != 1 {
			jianying["speed"] = speed
		}
		if volume := clipVolumeOf(clip); volume != 1 {
			jianying["volume"] = jyRound(volume, 6)
		}
		if clip.Fade != nil {
			if fadeIn := math.Max(0, clip.Fade.FadeIn); fadeIn > 0 {
				jianying["fade_in_us"] = jyMicros(fadeIn)
			}
			if fadeOut := math.Max(0, clip.Fade.FadeOut); fadeOut > 0 {
				jianying["fade_out_us"] = jyMicros(fadeOut)
			}
		}
		if vk := otioVolumeKeyframesBlock(clip, playbackMicros); vk != nil {
			jianying["keyframes"] = map[string]any{"volume": vk}
		}
	}
	if clip.Transition != nil {
		ctx.warn("转场需要剪映资源 ID，未随草稿导出")
	}
	if clip.Effect != nil {
		ctx.warn("调色与滤镜未随草稿导出，剪映使用自己的滤镜")
	}
	if clip.AudioEffect != nil {
		ctx.warn("音效未随草稿导出，剪映使用自己的音频面板")
	}
	if clip.BlendMode != "" {
		ctx.warn("混合模式未随草稿导出")
	}
	if clip.Generation != nil {
		ctx.warn("生成信息未随草稿导出")
	}
	sourceRange := otioTimeRange(sourceStart, math.Max(1, float64(jyMicros(sourceDuration)))/1e6)
	markers := otioClipMarkersBlock(clip, isImage, movingSpeed, ctx.warn)
	if len(clip.Takes) > 0 {
		refs := map[string]any{"DEFAULT_MEDIA": ctx.mediaReferenceFor(clip.Src)}
		for i, take := range clip.Takes {
			refs[fmt.Sprintf("take-%d", i+1)] = ctx.mediaReferenceFor(take)
		}
		result := map[string]any{
			"OTIO_SCHEMA":                "Clip.2",
			"media_references":           refs,
			"active_media_reference_key": "DEFAULT_MEDIA",
			"source_range":               sourceRange,
		}
		if markers != nil {
			result["markers"] = markers
		}
		if len(jianying) > 0 {
			result["metadata"] = map[string]any{"jianying": jianying}
		}
		return result
	}
	result := map[string]any{
		"OTIO_SCHEMA":     "Clip.1",
		"media_reference": ctx.mediaReferenceFor(clip.Src),
		"source_range":    sourceRange,
	}
	if markers != nil {
		result["markers"] = markers
	}
	if len(jianying) > 0 {
		result["metadata"] = map[string]any{"jianying": jianying}
	}
	return result
}
