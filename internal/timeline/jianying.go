package timeline

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"
)

// JianyingFlavor selects which editor's draft schema is written.
type JianyingFlavor string

const (
	JianyingFlavorJianying JianyingFlavor = "jianying"
	JianyingFlavorCapCut   JianyingFlavor = "capcut"
)

// JianyingOptions configures ToJianyingDraft.
type JianyingOptions struct {
	// DraftName is shown in 剪映; defaults to the cut's name.
	DraftName string
	Flavor    JianyingFlavor
	// OS is "windows" (default) or "mac" in the platform block.
	OS string
	// NowMillis is milliseconds since the epoch (tests pass a fixed value).
	NowMillis int64
	// NameFor overrides the destination file name for a source.
	NameFor func(src string) string
	// UUID is the id source (tests pass a deterministic one).
	UUID func() string
}

// JianyingMediaFile maps a project-relative source to its file name inside Resources/.
type JianyingMediaFile struct {
	Src      string `json:"src"`
	DestName string `json:"destName"`
}

// JianyingDraft is the JSON pair 剪映/CapCut opens, plus what could not travel.
type JianyingDraft struct {
	Content  map[string]any      `json:"content"`
	Meta     map[string]any      `json:"meta"`
	Media    []JianyingMediaFile `json:"media"`
	Warnings []string            `json:"warnings"`
}

const (
	jyMicrosPerSecond = 1_000_000
	jyFreezeSpeed     = 0.01
	jyNewVersion      = "110.0.0"
	jyDraftVersion    = 360000
	jyTextRenderBase  = 14000
)

var jyImageRe = regexp.MustCompile(`(?i)\.(png|jpe?g|webp|gif|avif|bmp|tiff?)$`)
var jyVideoRe = regexp.MustCompile(`(?i)\.(mp4|mov|m4v|webm|mkv)$`)

func jyMicros(seconds float64) int64 {
	if math.IsNaN(seconds) || seconds <= 0 {
		return 0
	}
	return int64(math.Round(seconds * jyMicrosPerSecond))
}

// jyRound rounds to the given decimal places the way the exporter writes numbers.
func jyRound(v float64, places int) float64 {
	factor := math.Pow(10, float64(places))
	r := math.Round(v*factor) / factor
	if r == 0 {
		return 0
	}
	return r
}

func jyUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "00000000-0000-4000-8000-000000000000"
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

func jyBaseName(path string) string {
	if i := strings.LastIndexAny(path, `/\`); i >= 0 {
		return path[i+1:]
	}
	return path
}

func jyGCD(a, b int) int {
	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// jyDeriveRatio turns 1920×1080 into "16:9" (the reduced fraction 剪映 stores).
func jyDeriveRatio(width, height int) string {
	w, h := int(math.Round(float64(width))), int(math.Round(float64(height)))
	d := jyGCD(w, h)
	if d == 0 {
		d = 1
	}
	return fmt.Sprintf("%d:%d", w/d, h/d)
}

func jyMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func jyString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if s, ok := m[key].(string); ok {
		return s
	}
	return ""
}

func jyNumber(m map[string]any, key string, def float64) float64 {
	if m == nil {
		return def
	}
	if v, ok := m[key]; ok {
		if f, ok := toNumber(v); ok {
			return f
		}
	}
	return def
}

func jyBoolVal(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	b, _ := m[key].(bool)
	return b
}

func jyIsItemTrackKind(kind string) bool {
	return kind == "caption" || kind == "text" || kind == "graphics"
}

func jyTrackAudible(doc *Document, track *Track) bool {
	if track.Muted {
		return false
	}
	anySolo := false
	for i := range doc.Tracks {
		if doc.Tracks[i].Solo {
			anySolo = true
			break
		}
	}
	return !anySolo || track.Solo
}

// jyResolveOverlayBox mirrors the editor's resolveOverlayBox: explicit box, preset box,
// then the kind's default; clamped to the composition.
func jyResolveOverlayBox(ov Overlay) Box {
	var box *Box
	if ov.Box != nil {
		box = ov.Box
	} else if ov.Preset != "" {
		if def, ok := OverlayPresetDefinition(ov.Preset); ok {
			if m := jyMap(def["box"]); m != nil {
				box = &Box{X: jyNumber(m, "x", 0), Y: jyNumber(m, "y", 0), W: jyNumber(m, "w", 1), H: jyNumber(m, "h", 1)}
			}
		}
	}
	if box == nil {
		switch ov.Kind {
		case "media":
			box = &Box{X: 0.68, Y: 0.06, W: 0.28, H: 0.28}
		case "motion":
			box = &Box{X: 0, Y: 0, W: 1, H: 1}
		case "shape":
			box = &Box{X: 0.1, Y: 0.3, W: 0.8, H: 0.4}
		default:
			box = &Box{X: 0.08, Y: 0.78, W: 0.84, H: 0.16}
		}
	}
	return Box{
		X: clampF(box.X, 0, 1),
		Y: clampF(box.Y, 0, 1),
		W: clampF(box.W, 0.01, 1),
		H: clampF(box.H, 0.01, 1),
	}
}

// jyResolveTextStyle mirrors the editor's resolveTextStyle: defaults, preset, overlay.
func jyResolveTextStyle(ov Overlay) map[string]any {
	style := map[string]any{"fontSize": 48.0, "color": "#ffffff", "align": "center", "lineHeight": 1.3}
	if ov.Preset != "" {
		if def, ok := OverlayPresetDefinition(ov.Preset); ok {
			if ps := jyMap(def["style"]); ps != nil {
				for k, v := range ps {
					style[k] = v
				}
			}
		}
	}
	for k, v := range ov.Style {
		style[k] = v
	}
	return style
}

// jyRenderItems mirrors the editor's renderItemsOf: overlays from visible item tracks, with
// the track style under the overlay style.
func jyRenderItems(doc *Document) []Overlay {
	out := make([]Overlay, 0)
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		if !jyIsItemTrackKind(track.Kind) || track.Hidden {
			continue
		}
		for _, item := range track.Overlays {
			if len(track.Style) > 0 {
				merged := map[string]any{}
				for k, v := range track.Style {
					merged[k] = v
				}
				for k, v := range item.Style {
					merged[k] = v
				}
				item.Style = merged
			}
			out = append(out, item)
		}
	}
	return out
}

type jyClipTransform struct {
	X, Y, Scale, Rotation, Radius float64
	FlipX                         bool
}

func jyClipTransformOf(clip *Clip) jyClipTransform {
	t := jyClipTransform{X: 0, Y: 0, Scale: 1, Rotation: 0, Radius: 0}
	if clip == nil || clip.Transform == nil {
		return t
	}
	t.X = jyNumber(clip.Transform, "x", 0)
	t.Y = jyNumber(clip.Transform, "y", 0)
	t.Scale = jyNumber(clip.Transform, "scale", 1)
	t.Rotation = jyNumber(clip.Transform, "rotation", 0)
	t.Radius = jyNumber(clip.Transform, "radius", 0)
	t.FlipX = jyBoolVal(clip.Transform, "flipX")
	return t
}

func jyClipOpacity(clip *Clip) float64 {
	if clip.Opacity == nil {
		return 1
	}
	return *clip.Opacity
}

func jyHexToRgbFloat(color string) [3]float64 {
	out := [3]float64{1, 1, 1}
	m := regexp.MustCompile(`(?i)^#?([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$`).FindStringSubmatch(strings.TrimSpace(color))
	if m == nil {
		return out
	}
	for i := 0; i < 3; i++ {
		var v int
		_, _ = fmt.Sscanf(m[i+1], "%x", &v)
		out[i] = float64(v) / 255
	}
	return out
}

func jyMarshalNoEscape(v any) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "{}"
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// jyTextContent builds the rich-text document 剪映 paints for a text segment.
func jyTextContent(text, color string, size float64) string {
	rgb := jyHexToRgbFloat(color)
	end := len(utf16.Encode([]rune(text)))
	doc := map[string]any{
		"text": text,
		"styles": []any{
			map[string]any{
				"fill": map[string]any{
					"alpha":   1,
					"content": map[string]any{"render_type": "solid", "solid": map[string]any{"color": []float64{rgb[0], rgb[1], rgb[2]}}},
				},
				"font":  map[string]any{"id": "", "path": ""},
				"range": []any{0, end},
				"size":  size,
			},
		},
	}
	return jyMarshalNoEscape(doc)
}

func jyUniqueName(src string, used map[string]bool, nameFor func(string) string) string {
	original := jyBaseName(src)
	if nameFor != nil {
		original = nameFor(src)
	}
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

type jyPlatform struct {
	appID      int
	appSource  string
	appVersion string
}

func jyPlatformFor(flavor JianyingFlavor) jyPlatform {
	if flavor == JianyingFlavorCapCut {
		return jyPlatform{359289, "cc", "8.5.0"}
	}
	return jyPlatform{3704, "lv", "5.0.0"}
}

type jySegmentContext struct {
	doc           *Document
	materials     *jyMaterials
	videoID       map[string]string
	audioID       map[string]string
	media         []JianyingMediaFile
	mediaNames    map[string]string
	width, height int
	nowSeconds    int64
	uuid          func() string
}

type jyMaterials struct {
	videos               []map[string]any
	audios               []map[string]any
	speeds               []map[string]any
	soundChannelMappings []map[string]any
	canvases             []map[string]any
	audioFades           []map[string]any
	texts                []map[string]any
}

func jyVideoMaterial(ctx *jySegmentContext, clip *Clip) string {
	if id, ok := ctx.videoID[clip.Src]; ok {
		return id
	}
	id := ctx.uuid()
	ctx.videoID[clip.Src] = id
	destName := ctx.mediaNames[clip.Src]
	image := jyImageRe.MatchString(clip.Src)
	ctx.materials.videos = append(ctx.materials.videos, map[string]any{
		"id":            id,
		"type":          "video",
		"path":          destName,
		"material_name": destName,
		"duration":      jyMicros(clip.In + clip.For*ClipSpeed(clip)),
		"width":         ctx.width,
		"height":        ctx.height,
		"create_time":   ctx.nowSeconds,
		"crop": map[string]any{
			"lower_left_x": 0, "lower_left_y": 1,
			"lower_right_x": 1, "lower_right_y": 1,
			"upper_left_x": 0, "upper_left_y": 0,
			"upper_right_x": 1, "upper_right_y": 0,
		},
		"crop_ratio":             "free",
		"crop_scale":             1,
		"category_name":          "local",
		"category_id":            "",
		"check_flag":             63487,
		"extra_type_option":      0,
		"formula_id":             "",
		"gameplay":               nil,
		"has_audio":              !image,
		"has_sound_separated":    false,
		"hdr_type":               0,
		"intensifies_audio_path": "",
		"intensifies_path":       "",
		"is_ai_generate_content": false,
		"is_copyright":           false,
		"is_text_edit_overdub":   false,
		"is_unified_beauty_mode": false,
		"local_id":               "",
		"local_material_id":      "",
		"material_id":            "",
		"matting": map[string]any{
			"flag": 0, "has_use_quick_brush": false, "has_use_quick_eraser": false,
			"interactiveTime": []any{}, "path": "", "strokes": []any{},
		},
		"media_path":                "",
		"object_locked":             nil,
		"origin_material_id":        "",
		"picture_from":              "none",
		"picture_set_category_id":   "",
		"picture_set_category_name": "",
		"request_id":                "",
		"reverse_intensifies_path":  "",
		"reverse_path":              "",
		"smart_motion":              nil,
		"source":                    0,
		"source_platform":           0,
		"stable":                    map[string]any{"matrix_path": "", "stable_level": 0, "time_range": map[string]any{"duration": 0, "start": 0}},
		"team_id":                   "",
		"video_algorithm": map[string]any{
			"algorithms": []any{}, "complement_frame_config": nil, "deflicker": nil,
			"gameplay_configs": []any{}, "motion_blur_config": nil, "mouth_shape_driver": nil,
			"noise_reduction": nil, "path": "", "quality_enhance": nil, "time_range": nil,
		},
	})
	return id
}

func jyAudioMaterial(ctx *jySegmentContext, clip *Clip) string {
	if id, ok := ctx.audioID[clip.Src]; ok {
		return id
	}
	id := ctx.uuid()
	ctx.audioID[clip.Src] = id
	destName := ctx.mediaNames[clip.Src]
	ctx.materials.audios = append(ctx.materials.audios, map[string]any{
		"id":                        id,
		"type":                      "extract_music",
		"path":                      destName,
		"name":                      destName,
		"duration":                  jyMicros(clip.In + clip.For*ClipSpeed(clip)),
		"category_id":               "local",
		"category_name":             "local",
		"check_flag":                1,
		"id_internal":               "",
		"is_ai_clone_tone":          false,
		"is_text_edit_overdub":      false,
		"is_ugc":                    false,
		"local_material_id":         "",
		"music_id":                  "",
		"query":                     "",
		"request_id":                "",
		"resource_id":               "",
		"search_id":                 "",
		"source_from":               "",
		"source_platform":           0,
		"team_id":                   "",
		"text_id":                   "",
		"tone_category_id":          "",
		"tone_category_name":        "",
		"tone_effect_id":            "",
		"tone_effect_name":          "",
		"tone_platform":             "",
		"tone_second_category_id":   "",
		"tone_second_category_name": "",
		"tone_speaker":              "",
		"tone_type":                 "",
		"wave_points":               []any{},
	})
	return id
}

func jyVolumeKeyframes(ctx *jySegmentContext, clip *Clip) []any {
	if len(clip.Automation) == 0 {
		return nil
	}
	points := make([]VolumePoint, 0, len(clip.Automation))
	for _, p := range clip.Automation {
		if p.Time >= 0 && p.Time <= clip.For {
			points = append(points, p)
		}
	}
	// stable sort by time
	for i := 1; i < len(points); i++ {
		for j := i; j > 0 && points[j].Time < points[j-1].Time; j-- {
			points[j], points[j-1] = points[j-1], points[j]
		}
	}
	list := make([]any, 0, len(points))
	for _, p := range points {
		list = append(list, map[string]any{
			"id":            ctx.uuid(),
			"time_offset":   jyMicros(p.Time),
			"values":        []any{p.Value},
			"curveType":     "Line",
			"graphID":       "",
			"left_control":  map[string]any{"x": 0, "y": 0},
			"right_control": map[string]any{"x": 0, "y": 0},
		})
	}
	return []any{map[string]any{
		"id":            ctx.uuid(),
		"keyframe_list": list,
		"material_id":   "",
		"property_type": "KFTypeVolume",
	}}
}

func jySegmentFor(ctx *jySegmentContext, clip *Clip, track *Track, renderIndex int, isVideo bool) map[string]any {
	materialID := ""
	if isVideo {
		materialID = jyVideoMaterial(ctx, clip)
	} else {
		materialID = jyAudioMaterial(ctx, clip)
	}
	speed := ClipSpeed(clip)
	if clip.Freeze {
		speed = jyFreezeSpeed
	}
	speedID := ctx.uuid()
	ctx.materials.speeds = append(ctx.materials.speeds, map[string]any{"id": speedID, "type": "speed", "mode": 0, "speed": speed, "curve_speed": nil})
	channelID := ctx.uuid()
	ctx.materials.soundChannelMappings = append(ctx.materials.soundChannelMappings, map[string]any{
		"id": channelID, "audio_channel_mapping": 0, "is_config_open": false, "type": "none",
	})
	extra := []any{speedID, channelID}
	if isVideo {
		canvasID := ctx.uuid()
		ctx.materials.canvases = append(ctx.materials.canvases, map[string]any{
			"id": canvasID, "type": "canvas_color", "album_image": "", "blur": 0, "color": "", "image": "",
			"image_id": "", "image_name": "", "source_platform": 0, "team_id": "",
		})
		extra = append(extra, canvasID)
	}
	fadeIn, fadeOut := 0.0, 0.0
	if clip.Fade != nil {
		fadeIn = math.Max(0, clip.Fade.FadeIn)
		fadeOut = math.Max(0, clip.Fade.FadeOut)
	}
	if fadeIn > 0 || fadeOut > 0 {
		fadeID := ctx.uuid()
		ctx.materials.audioFades = append(ctx.materials.audioFades, map[string]any{
			"id": fadeID, "type": "audio_fade", "fade_in_duration": jyMicros(fadeIn), "fade_out_duration": jyMicros(fadeOut), "fade_type": 0,
		})
		extra = append(extra, fadeID)
	}
	transform := jyClipTransformOf(clip)
	audible := jyTrackAudible(ctx.doc, track) && !clip.Muted
	volume := 0.0
	if audible {
		volume = clipVolumeOf(clip)
	}
	keyframes := []any{}
	for _, kf := range jyVolumeKeyframes(ctx, clip) {
		m := jyMap(kf)
		if m != nil {
			m["material_id"] = materialID
			keyframes = append(keyframes, m)
		}
	}
	return map[string]any{
		"id":          ctx.uuid(),
		"material_id": materialID,
		"source_timerange": map[string]any{
			"start":    jyMicros(clip.In),
			"duration": jyMicros(clip.For * speed),
		},
		"target_timerange": map[string]any{
			"start":    jyMicros(clip.At),
			"duration": jyMicros(clip.For),
		},
		"extra_material_refs": extra,
		"speed":               speed,
		"volume":              volume,
		"visible":             !track.Hidden,
		"clip": map[string]any{
			"alpha":    clampF(jyClipOpacity(clip), 0, 1),
			"flip":     map[string]any{"horizontal": false, "vertical": false},
			"rotation": transform.Rotation * math.Pi / 180,
			"scale":    map[string]any{"x": transform.Scale, "y": transform.Scale},
			"transform": map[string]any{
				"x": transform.X * 2,
				"y": -transform.Y * 2,
			},
		},
		"common_keyframes":          keyframes,
		"render_index":              renderIndex,
		"track_attribute":           0,
		"track_render_index":        0,
		"uniform_scale":             map[string]any{"on": true, "value": 1},
		"enable_adjust":             true,
		"enable_lut":                true,
		"enable_color_wheels":       true,
		"enable_color_curves":       true,
		"enable_color_match_adjust": false,
		"enable_smart_color_adjust": false,
		"enable_video_mask":         true,
		"is_placeholder":            false,
		"is_tone_modify":            false,
		"last_nonzero_volume":       clipVolumeOf(clip),
		"reverse":                   false,
		"template_id":               "",
		"template_scene":            "default",
		"intensifies_audio":         false,
		"lyric_keyframes":           nil,
		"keyframe_refs":             []any{},
		"group_id":                  "",
		"hdr_settings":              nil,
		"cartoon":                   false,
	}
}

// jyTextMaterialFields returns the text material (without the position key) and
// the position the segment's transform should carry.
func jyTextMaterialFields(ctx *jySegmentContext, overlay Overlay, position map[string]any, width float64) map[string]any {
	style := jyResolveTextStyle(overlay)
	size := math.Max(0.1, jyNumber(style, "fontSize", 48)/3)
	alignName := jyString(style, "align")
	alignment := 1
	if alignName == "left" {
		alignment = 0
	} else if alignName == "right" {
		alignment = 2
	}
	alpha := clampF(jyClipOpacity2(overlay), 0, 1)
	color := jyString(style, "color")
	if color == "" {
		color = "#ffffff"
	}
	strokeColor := jyString(style, "strokeColor")
	if strokeColor == "" {
		strokeColor = "#000000"
	}
	shadowColor := jyString(style, "shadowColor")
	bgColor := jyString(style, "backgroundColor")
	lineHeight := jyNumber(style, "lineHeight", 1.3)
	id := ctx.uuid()
	return map[string]any{
		"id":                                  id,
		"type":                                "text",
		"content":                             jyTextContent(overlay.Text, color, size),
		"font_name":                           jyString(style, "fontFamily"),
		"font_size":                           size,
		"font_path":                           "",
		"text_color":                          color,
		"border_color":                        strokeColor,
		"border_width":                        math.Min(0.2, jyNumber(style, "strokeWidth", 0)/30),
		"has_shadow":                          shadowColor != "" && jyNumber(style, "shadowBlur", 0) > 0,
		"shadow_color":                        shadowColor,
		"shadow_distance":                     0,
		"shadow_alpha":                        0.8,
		"shadow_angle":                        -45,
		"shadow_smoothing":                    jyNumber(style, "shadowBlur", 0),
		"bold_width":                          map[bool]float64{true: 0.08, false: 0}[jyBoolVal(style, "bold")],
		"italic_degree":                       map[bool]int{true: 15, false: 0}[jyBoolVal(style, "italic")],
		"underline":                           false,
		"underline_offset":                    0.22,
		"underline_width":                     0.05,
		"alignment":                           alignment,
		"line_feed":                           1,
		"line_max_width":                      clampF(width, 0.1, 1),
		"letter_spacing":                      0,
		"line_spacing":                        math.Max(0, lineHeight-1),
		"background_color":                    bgColor,
		"background_alpha":                    1,
		"background_height":                   0.14,
		"background_horizontal_offset":        0,
		"background_round_radius":             0,
		"background_style":                    boolInt(bgColor != ""),
		"background_vertical_offset":          0,
		"background_width":                    0.14,
		"check_flag":                          7,
		"combo_info":                          map[string]any{"text_templates": []any{}},
		"force_apply_line_max_width":          false,
		"global_alpha":                        alpha,
		"group_id":                            "",
		"is_rich_text":                        false,
		"ktv_color":                           "",
		"layer_weight":                        1,
		"recognize_task_id":                   "",
		"recognize_type":                      0,
		"relevance_segment":                   []any{},
		"shape_clip_x":                        false,
		"shape_clip_y":                        false,
		"style_name":                          "",
		"sub_type":                            0,
		"subtitle_keywords":                   nil,
		"subtitle_template_original_fontsize": 0,
		"text_alpha":                          alpha,
		"text_curve":                          nil,
		"text_preset_resource_id":             "",
		"text_size":                           size,
		"text_to_audio_ids":                   []any{},
		"tts_auto_update":                     false,
		"typesetting":                         0,
		"underline_color":                     color,
		"use_effect_default_color":            true,
		"words":                               map[string]any{"end_time": []any{}, "start_time": []any{}, "text": []any{}},
	}
}

func jyClipOpacity2(ov Overlay) float64 {
	if ov.Opacity == nil {
		return 1
	}
	return *ov.Opacity
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func jyTextLanes(overlays []Overlay) [][]Overlay {
	sorted := append([]Overlay(nil), overlays...)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && sorted[j].At < sorted[j-1].At; j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}
	lanes := make([][]Overlay, 0)
	for _, overlay := range sorted {
		placed := false
		for li := range lanes {
			last := lanes[li][len(lanes[li])-1]
			if overlay.At >= last.At+last.For-1e-6 {
				lanes[li] = append(lanes[li], overlay)
				placed = true
				break
			}
		}
		if !placed {
			lanes = append(lanes, []Overlay{overlay})
		}
	}
	return lanes
}

func jyIsSafeMainTrack(track *Track) bool {
	if len(track.Clips) == 0 {
		return false
	}
	sorted := append([]Clip(nil), track.Clips...)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && sorted[j].At < sorted[j-1].At; j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}
	if sorted[0].At > 0.001 {
		return false
	}
	end := 0.0
	for _, clip := range sorted {
		if clip.At-end > 0.001 {
			return false
		}
		end = math.Max(end, clip.At+clip.For)
	}
	return true
}

// ToJianyingDraft builds the 剪映 / CapCut draft for a cut. Media are referenced
// by file name; the installer copies them into Resources/ and rewrites paths.
func ToJianyingDraft(doc *Document, opts JianyingOptions) *JianyingDraft {
	flavor := opts.Flavor
	if flavor == "" {
		flavor = JianyingFlavorJianying
	}
	uuid := opts.UUID
	if uuid == nil {
		uuid = jyUUID
	}
	nowMillis := opts.NowMillis
	if nowMillis == 0 {
		nowMillis = time.Now().UnixMilli()
	}
	nowSeconds := nowMillis / 1000
	nowMicros := nowMillis * 1000
	width, height := doc.Width, doc.Height
	warnings := make([]string, 0)

	materials := &jyMaterials{
		videos: []map[string]any{}, audios: []map[string]any{}, speeds: []map[string]any{},
		soundChannelMappings: []map[string]any{}, canvases: []map[string]any{},
		audioFades: []map[string]any{}, texts: []map[string]any{},
	}
	usedNames := map[string]bool{}
	mediaNames := map[string]string{}
	media := make([]JianyingMediaFile, 0)
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		for ci := range track.Clips {
			src := track.Clips[ci].Src
			if _, ok := mediaNames[src]; ok {
				continue
			}
			destName := jyUniqueName(src, usedNames, opts.NameFor)
			mediaNames[src] = destName
			media = append(media, JianyingMediaFile{Src: src, DestName: destName})
		}
	}
	ctx := &jySegmentContext{
		doc: doc, materials: materials, videoID: map[string]string{}, audioID: map[string]string{},
		media: media, mediaNames: mediaNames, width: width, height: height, nowSeconds: nowSeconds, uuid: uuid,
	}

	videoTracks := make([]*Track, 0)
	for ti := range doc.Tracks {
		if doc.Tracks[ti].Kind == "video" {
			videoTracks = append(videoTracks, &doc.Tracks[ti])
		}
	}
	// reverse (document order bottom→top becomes top→bottom; topmost becomes the main track)
	for i, j := 0, len(videoTracks)-1; i < j; i, j = i+1, j-1 {
		videoTracks[i], videoTracks[j] = videoTracks[j], videoTracks[i]
	}
	if len(videoTracks) > 0 {
		safeIndex := -1
		for i, track := range videoTracks {
			if jyIsSafeMainTrack(track) {
				safeIndex = i
				break
			}
		}
		if safeIndex > 0 {
			main := videoTracks[safeIndex]
			copy(videoTracks[1:safeIndex+1], videoTracks[0:safeIndex])
			videoTracks[0] = main
		} else if safeIndex < 0 {
			warnings = append(warnings, "剪映主轨不支持起始空隙，最下方轨道的片段位置可能被剪映自动前移")
		}
	}
	audioTracks := make([]*Track, 0)
	for ti := range doc.Tracks {
		if doc.Tracks[ti].Kind == "audio" {
			audioTracks = append(audioTracks, &doc.Tracks[ti])
		}
	}
	tracks := make([]any, 0)
	videoRender, audioRender := 0, 0
	ordered := append(append([]*Track{}, videoTracks...), audioTracks...)
	for _, track := range ordered {
		if len(track.Clips) == 0 {
			continue
		}
		isVideo := track.Kind == "video"
		renderIndex := audioRender
		if isVideo {
			renderIndex = videoRender
			videoRender++
		} else {
			audioRender++
		}
		clips := append([]Clip(nil), track.Clips...)
		for i := 1; i < len(clips); i++ {
			for j := i; j > 0 && clips[j].At < clips[j-1].At; j-- {
				clips[j], clips[j-1] = clips[j-1], clips[j]
			}
		}
		segments := make([]any, 0, len(clips))
		for ci := range clips {
			segments = append(segments, jySegmentFor(ctx, &clips[ci], track, renderIndex, isVideo))
		}
		trackType := "audio"
		if isVideo {
			trackType = "video"
		}
		tracks = append(tracks, map[string]any{
			"id": uuid(), "type": trackType, "attribute": 0, "flag": 0, "segments": segments,
		})
	}

	// Text overlays, one 剪映 track per overlapping group.
	texts := make([]Overlay, 0)
	for _, ov := range jyRenderItems(doc) {
		if ov.Kind == "media" {
			continue
		}
		if strings.TrimSpace(ov.Text) == "" || ov.For <= 0 {
			continue
		}
		texts = append(texts, ov)
	}
	textRender := jyTextRenderBase
	for _, lane := range jyTextLanes(texts) {
		segments := make([]any, 0, len(lane))
		for _, overlay := range lane {
			box := jyResolveOverlayBox(overlay)
			position := map[string]any{
				"x": (box.X+box.W/2)*2 - 1,
				"y": 1 - (box.Y+box.H/2)*2,
			}
			material := jyTextMaterialFields(ctx, overlay, position, math.Min(1, math.Max(0.1, box.W)))
			materials.texts = append(materials.texts, material)
			segments = append(segments, map[string]any{
				"id":                  uuid(),
				"material_id":         material["id"],
				"source_timerange":    map[string]any{"start": 0, "duration": jyMicros(overlay.For)},
				"target_timerange":    map[string]any{"start": jyMicros(overlay.At), "duration": jyMicros(overlay.For)},
				"extra_material_refs": []any{},
				"speed":               1,
				"volume":              1,
				"visible":             true,
				"clip": map[string]any{
					"alpha":     material["global_alpha"],
					"flip":      map[string]any{"horizontal": false, "vertical": false},
					"rotation":  0,
					"scale":     map[string]any{"x": 1, "y": 1},
					"transform": position,
				},
				"common_keyframes":          []any{},
				"render_index":              textRender,
				"track_attribute":           0,
				"track_render_index":        0,
				"uniform_scale":             map[string]any{"on": true, "value": 1},
				"enable_adjust":             false,
				"enable_lut":                false,
				"enable_color_wheels":       false,
				"enable_color_curves":       false,
				"enable_color_match_adjust": false,
				"enable_smart_color_adjust": false,
				"enable_video_mask":         false,
				"is_placeholder":            false,
				"is_tone_modify":            false,
				"last_nonzero_volume":       1,
				"reverse":                   false,
				"template_id":               "",
				"template_scene":            "default",
				"intensifies_audio":         false,
				"lyric_keyframes":           nil,
				"keyframe_refs":             []any{},
				"group_id":                  "",
				"hdr_settings":              nil,
				"cartoon":                   false,
			})
			textRender++
		}
		tracks = append(tracks, map[string]any{
			"id": uuid(), "type": "text", "attribute": 0, "flag": 0, "segments": segments,
		})
	}

	// What the draft cannot carry.
	var allOverlays []Overlay
	hasClipTransition, hasClipEffect := false, false
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		allOverlays = append(allOverlays, track.Overlays...)
		for ci := range track.Clips {
			clip := &track.Clips[ci]
			if clip.Transition != nil {
				hasClipTransition = true
			}
			if clip.Effect != nil || clip.AudioEffect != nil {
				hasClipEffect = true
			}
		}
	}
	hasMedia, hasAnimation := false, false
	for _, ov := range allOverlays {
		if ov.Kind == "media" {
			hasMedia = true
		}
		if len(ov.Animation) > 0 {
			hasAnimation = true
		}
	}
	if hasMedia {
		warnings = append(warnings, "画中画素材未随草稿导出，需要时请在剪映中重新添加")
	}
	if hasAnimation {
		warnings = append(warnings, "文字动画未随草稿导出，可在剪映中重新选择")
	}
	if hasClipTransition {
		warnings = append(warnings, "转场未随草稿导出，剪映有自己的转场库")
	}
	if hasClipEffect {
		warnings = append(warnings, "调色与音色未随草稿导出，剪映使用自己的滤镜与音频面板")
	}

	platform := jyPlatformFor(flavor)
	draftID := uuid()
	durationMicros := jyMicros(doc.Duration())
	osName := opts.OS
	if osName == "" {
		osName = "windows"
	}
	platformBlock := map[string]any{
		"app_id": platform.appID, "app_source": platform.appSource, "app_version": platform.appVersion,
		"device_id": "", "hard_disk_id": "", "mac_address": "", "os": osName, "os_version": "",
	}
	fps := math.Max(1, math.Round(doc.FPS))

	content := map[string]any{
		"canvas_config":             map[string]any{"width": width, "height": height, "ratio": jyDeriveRatio(width, height)},
		"color_space":               0,
		"config":                    map[string]any{"adjust_max_index": 1, "attachment_info": nil, "combination_max_index": 1},
		"cover":                     nil,
		"create_time":               nowSeconds,
		"duration":                  durationMicros,
		"extra_info":                nil,
		"fps":                       fps,
		"free_render_index_mode_on": false,
		"group_container":           nil,
		"id":                        draftID,
		"keyframe_graph_list":       []any{},
		"keyframes": map[string]any{
			"adjusts": []any{}, "audios": []any{}, "effects": []any{}, "filters": []any{},
			"handwrites": []any{}, "stickers": []any{}, "texts": []any{}, "videos": []any{},
		},
		"last_modified_platform": platformBlock,
		"materials": map[string]any{
			"adjusts": []any{}, "ai_translates": []any{}, "audio_balances": []any{}, "audio_effects": []any{},
			"audio_fades": jyAnySlice(materials.audioFades), "audio_track_indexes": []any{}, "audios": jyAnySlice(materials.audios),
			"beats": []any{}, "canvases": jyAnySlice(materials.canvases), "chromas": []any{}, "color_curves": []any{},
			"common_mask": []any{}, "digital_humans": []any{}, "drafts": []any{}, "effects": []any{},
			"filters": []any{}, "flowers": []any{}, "green_screens": []any{}, "handwrites": []any{},
			"hsl": []any{}, "images": []any{}, "log_color_wheels": []any{}, "loudnesses": []any{},
			"manual_deformations": []any{}, "masks": []any{}, "material_animations": []any{},
			"material_colors": []any{}, "multi_language_refs": []any{}, "placeholders": []any{},
			"plugin_effects": []any{}, "primary_color_wheels": []any{}, "realtime_denoises": []any{},
			"shapes": []any{}, "smart_crops": []any{}, "smart_relights": []any{},
			"sound_channel_mappings": jyAnySlice(materials.soundChannelMappings), "speeds": jyAnySlice(materials.speeds),
			"stickers": []any{}, "tail_leaders": []any{}, "text_templates": []any{}, "texts": jyAnySlice(materials.texts),
			"time_marks": []any{}, "transitions": []any{}, "video_effects": []any{}, "video_trackings": []any{},
			"videos": jyAnySlice(materials.videos), "vocal_beautifys": []any{}, "vocal_separations": []any{},
		},
		"mutable_config":             nil,
		"name":                       "",
		"new_version":                jyNewVersion,
		"platform":                   platformBlock,
		"relationships":              []any{},
		"render_index_track_mode_on": false,
		"retouch_cover":              nil,
		"source":                     "default",
		"static_cover_image_path":    "",
		"time_marks":                 nil,
		"tracks":                     tracks,
		"update_time":                nowSeconds,
		"version":                    jyDraftVersion,
	}

	// Material table for meta: one entry per media file, duration filled from the
	// video/audio material that references it.
	usedMaterials := make([]any, 0, len(media))
	for _, file := range media {
		id := ctx.videoID[file.Src]
		if id == "" {
			id = ctx.audioID[file.Src]
		}
		if id == "" {
			id = uuid()
		}
		metetype := "audio"
		if jyVideoRe.MatchString(file.Src) || jyImageRe.MatchString(file.Src) {
			metetype = "video"
		}
		entry := map[string]any{
			"create_time": nowSeconds, "duration": jyMicros(0), "extra_info": file.DestName,
			"file_Path": file.DestName, "id": id, "import_time": nowSeconds, "import_time_ms": nowMicros,
			"item_source": 1, "md5": "", "metetype": metetype,
			"roughcut_time_range": map[string]any{"duration": -1, "start": -1},
			"sub_time_range":      map[string]any{"duration": -1, "start": -1},
			"type":                0,
		}
		for _, list := range [][]map[string]any{materials.videos, materials.audios} {
			for _, material := range list {
				if material["id"] == id {
					if f, ok := toNumber(material["duration"]); ok {
						entry["duration"] = int64(f)
					}
				}
			}
		}
		usedMaterials = append(usedMaterials, entry)
	}
	baseName := doc.Name
	if opts.DraftName != "" {
		baseName = opts.DraftName
	}
	draftName := strings.TrimSpace(baseName)
	if draftName == "" {
		draftName = doc.Name
	}
	meta := map[string]any{
		"cloud_package_completed_time":       "",
		"draft_cloud_capcut_purchase_info":   "",
		"draft_cloud_last_action_download":   false,
		"draft_cloud_materials":              []any{},
		"draft_cloud_purchase_info":          "",
		"draft_cloud_template_id":            "",
		"draft_cloud_tutorial_info":          "",
		"draft_cloud_videocut_purchase_info": "",
		"draft_cover":                        "draft_cover.jpg",
		"draft_deeplink_url":                 "",
		"draft_enterprise_info": map[string]any{
			"draft_enterprise_extra": "", "draft_enterprise_id": "", "draft_enterprise_name": "", "enterprise_material": []any{},
		},
		"draft_fold_path":            "",
		"draft_id":                   draftID,
		"draft_is_ai_packaging_used": false, "draft_is_ai_shorts": false, "draft_is_ai_translate": false,
		"draft_is_article_video_draft": false, "draft_is_from_deeplink": "false", "draft_is_invisible": false,
		"draft_materials":                []any{map[string]any{"type": 0, "value": usedMaterials}},
		"draft_materials_copied_info":    []any{},
		"draft_name":                     draftName,
		"draft_new_version":              jyNewVersion,
		"draft_removable_storage_device": "",
		"draft_root_path":                "",
		"draft_segment_extra_info":       []any{},
		"draft_timeline_materials_size_": 0,
		"draft_type":                     "",
		"tm_draft_cloud_completed":       "",
		"tm_draft_cloud_modified":        0,
		"tm_draft_create":                nowMicros,
		"tm_draft_modified":              nowMicros,
		"tm_draft_removed":               0,
		"tm_duration":                    durationMicros,
	}
	return &JianyingDraft{Content: content, Meta: meta, Media: media, Warnings: warnings}
}

func jyAnySlice[T any](in []T) []any {
	out := make([]any, len(in))
	for i := range in {
		out[i] = in[i]
	}
	return out
}
