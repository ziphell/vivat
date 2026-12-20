package timeline

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

func otioStyledOverlay(track *Track, overlay Overlay) Overlay {
	if len(track.Style) == 0 {
		return overlay
	}
	merged := map[string]any{}
	for k, v := range track.Style {
		merged[k] = v
	}
	for k, v := range overlay.Style {
		merged[k] = v
	}
	overlay.Style = merged
	return overlay
}

func otioTextMaterial(ctx *otioBuildContext, overlay Overlay, style map[string]any) map[string]any {
	jianying := map[string]any{
		"material_id": ctx.uuid(),
		"text":        overlay.Text,
	}
	fontSizeRaw := jyNumber(style, "fontSize", 48)
	if math.IsNaN(fontSizeRaw) || fontSizeRaw == 0 {
		fontSizeRaw = 48
	}
	fontSize := math.Max(1, fontSizeRaw)
	jianying["font_size"] = jyRound(math.Max(1, fontSize*otioFontScale), 2)

	if otioHasValue(style["gradient"]) {
		ctx.warn("文字渐变未随草稿导出，已按纯色导出")
	}
	jianying["text_color"] = otioTextColorHex(jyString(style, "color"), "#FFFFFF")
	align := jyString(style, "align")
	if align == "" {
		align = "center"
	}
	jianying["alignment"] = align
	if jyBoolVal(style, "bold") || jyNumber(style, "fontWeight", 0) >= 600 {
		jianying["bold_width"] = 0.008
	}
	if jyBoolVal(style, "italic") {
		jianying["italic_degree"] = 10
	}
	if underline := jyMap(style["underline"]); underline != nil {
		jianying["has_underline"] = true
		underlineWidth := jyNumber(underline, "width", 0)
		if underlineWidth == 0 {
			underlineWidth = math.Max(2, fontSize*0.08)
		}
		jianying["underline_width"] = jyRound(clampF(underlineWidth/fontSize, 0, 1), 4)
		jianying["underline_offset"] = jyRound(clampF(0.22+jyNumber(underline, "offset", 0)/fontSize, -1, 2), 4)
	}
	lineHeight := jyNumber(style, "lineHeight", 1.3)
	jianying["line_spacing"] = math.Max(0, jyRound(lineHeight-1, 4))
	if ls := jyNumber(style, "letterSpacing", 0); ls != 0 {
		jianying["letter_spacing"] = jyRound(clampF(ls/fontSize, -0.5, 5), 4)
	}
	if jyString(style, "typesetting") == "vertical" {
		jianying["typesetting"] = 1
	}
	if overlay.Opacity != nil && *overlay.Opacity != 1 {
		jianying["opacity"] = clampF(*overlay.Opacity, 0, 1)
	}

	bgRaw := jyString(style, "backgroundColor")
	if bgRaw == "" {
		bgRaw = otioGradientFirstColor(style["backgroundGradient"])
	}
	if hex, alpha, ok := otioParseColor(bgRaw); ok {
		if otioHasValue(style["backgroundGradient"]) {
			ctx.warn("文字渐变背景未随草稿导出，已按纯色导出")
		}
		background := map[string]any{"enabled": true, "color": hex}
		if alpha < 1 {
			background["opacity"] = jyRound(alpha, 6)
		}
		switch jyString(style, "backgroundFit") {
		case "box":
			background["style"] = "square"
		case "text":
			background["style"] = "wrap"
		}
		if radius := jyNumber(style, "backgroundRadius", 0); radius > 0 {
			background["round_radius"] = jyRound(clampF(radius/fontSize, 0, 1), 4)
		}
		jianying["background"] = background
	}
	if hex, alpha, ok := otioParseColor(jyString(style, "strokeColor")); ok && jyNumber(style, "strokeWidth", 0) > 0 {
		border := map[string]any{"enabled": true, "color": hex}
		if alpha < 1 {
			border["opacity"] = jyRound(alpha, 6)
		}
		border["width"] = jyRound(clampF(jyNumber(style, "strokeWidth", 0)/fontSize, 0, 1), 4)
		jianying["border"] = border
	}
	if hex, alpha, ok := otioParseColor(jyString(style, "shadowColor")); ok {
		offsetX := jyNumber(style, "shadowOffsetX", 0)
		offsetY := jyNumber(style, "shadowOffsetY", 0)
		blur := math.Max(0, jyNumber(style, "shadowBlur", 0))
		distance := math.Hypot(offsetX, offsetY)
		shadow := map[string]any{"enabled": true, "color": hex}
		if alpha < 1 {
			shadow["opacity"] = jyRound(alpha, 6)
		}
		if blur > 0 {
			shadow["smoothing"] = jyRound(clampF(blur/20, 0, 3), 3)
		}
		if distance > 0 {
			shadow["distance"] = jyRound(distance, 2)
			shadow["angle"] = jyRound(math.Atan2(-offsetY, offsetX)*180/math.Pi, 2)
		}
		jianying["shadow"] = shadow
	}
	if jyString(style, "fontFamily") != "" {
		ctx.warn("字体使用剪映默认字体")
	}
	if len(overlay.Animation) > 0 {
		ctx.warn("文字动画未随草稿导出，可在剪映中重新选择")
	}
	if overlay.BlendMode != "" {
		ctx.warn("混合模式未随草稿导出")
	}
	return map[string]any{
		"OTIO_SCHEMA": "MissingReference.1",
		"metadata":    map[string]any{"jianying": jianying},
	}
}

func otioTextClip(ctx *otioBuildContext, overlay Overlay, track *Track) map[string]any {
	effective := otioStyledOverlay(track, overlay)
	style := jyResolveTextStyle(effective)
	reference := otioTextMaterial(ctx, effective, style)
	return map[string]any{
		"OTIO_SCHEMA":     "Clip.1",
		"source_range":    otioDurationRange(overlay.For),
		"media_reference": reference,
		"metadata":        map[string]any{"jianying": map[string]any{"clip": otioTextClipBlock(effective, style)}},
	}
}

func otioPushGap(children *[]any, durationUs int64) {
	if durationUs < 1 {
		return
	}
	*children = append(*children, map[string]any{
		"OTIO_SCHEMA": "Gap.1",
		"source_range": map[string]any{
			"OTIO_SCHEMA": "TimeRange.1",
			"start_time":  otioRationalTime(0),
			"duration":    otioRationalTime(float64(durationUs) / 1e6),
		},
	})
}

func otioMediaTrackChildren(ctx *otioBuildContext, track *Track) []any {
	children := make([]any, 0)
	clips := append([]Clip(nil), track.Clips...)
	for i := 1; i < len(clips); i++ {
		for j := i; j > 0 && clips[j].At < clips[j-1].At; j-- {
			clips[j], clips[j-1] = clips[j-1], clips[j]
		}
	}
	var cursorUs int64
	for i := range clips {
		clip := &clips[i]
		startUs := jyMicros(clip.At)
		if startUs > cursorUs {
			otioPushGap(&children, startUs-cursorUs)
		}
		placedStart := startUs
		if startUs < cursorUs {
			ctx.warn("同一轨上重叠的片段已顺延导出")
			placedStart = cursorUs
		}
		children = append(children, otioMediaClip(ctx, clip, track))
		dur := jyMicros(clip.For)
		if dur < 1 {
			dur = 1
		}
		cursorUs = placedStart + dur
	}
	return children
}

func otioTextTrackLanes(ctx *otioBuildContext, track *Track) [][]Overlay {
	overlays := make([]Overlay, 0)
	for _, overlay := range track.Overlays {
		switch overlay.Kind {
		case "media":
			if overlay.BlendMode != "" {
				ctx.warn("混合模式未随草稿导出")
			}
			ctx.warn("画中画素材未随草稿导出，需要时请在剪映中重新添加")
			continue
		case "motion":
			ctx.warn("动画组件未随草稿导出，可在剪映中重新制作")
			continue
		case "shape":
			ctx.warn("图形元素未随草稿导出")
			continue
		}
		if overlay.Kind != "text" && overlay.Kind != "caption" {
			continue
		}
		if overlay.For <= 0 || strings.TrimSpace(overlay.Text) == "" {
			continue
		}
		overlays = append(overlays, overlay)
	}
	for i := 1; i < len(overlays); i++ {
		for j := i; j > 0 && overlays[j].At < overlays[j-1].At; j-- {
			overlays[j], overlays[j-1] = overlays[j-1], overlays[j]
		}
	}
	lanes := make([][]Overlay, 0)
	for _, overlay := range overlays {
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

func otioTextLaneChildren(ctx *otioBuildContext, track *Track, overlays []Overlay) []any {
	children := make([]any, 0)
	var cursorUs int64
	for _, overlay := range overlays {
		startUs := jyMicros(overlay.At)
		if startUs > cursorUs {
			otioPushGap(&children, startUs-cursorUs)
		}
		children = append(children, otioTextClip(ctx, overlay, track))
		dur := jyMicros(overlay.For)
		if dur < 1 {
			dur = 1
		}
		base := cursorUs
		if startUs > base {
			base = startUs
		}
		cursorUs = base + dur
	}
	return children
}

// ToJianyingOtio builds the 剪映专业版 OTIO content (Timeline.1) and the media
// manifest the OTIOZ packer reads from disk.
func ToJianyingOtio(doc *Document, opts JianyingOtioOptions) *JianyingOtioPackage {
	uuid := opts.UUID
	if uuid == nil {
		uuid = jyUUID
	}
	warnings := make([]string, 0)
	warnSet := map[string]bool{}
	media := make([]JianyingOtioMediaFile, 0)
	mediaNames := map[string]string{}
	usedMediaNames := map[string]bool{}
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		if track.Kind != "video" && track.Kind != "audio" {
			continue
		}
		for ci := range track.Clips {
			clip := &track.Clips[ci]
			sources := append([]string{clip.Src}, clip.Takes...)
			for _, src := range sources {
				if _, ok := mediaNames[src]; ok {
					continue
				}
				destName := otioUniqueName(src, usedMediaNames)
				zipPath := "media/" + destName
				mediaNames[src] = zipPath
				media = append(media, JianyingOtioMediaFile{Src: src, DestName: destName, ZipPath: zipPath})
			}
		}
	}
	// A cover is declared as an extra image media reference.
	var coverRef map[string]any
	if coverSrc := strings.TrimSpace(opts.Cover); coverSrc != "" {
		destName := otioUniqueName(coverSrc, usedMediaNames)
		zipPath := "media/" + destName
		media = append(media, JianyingOtioMediaFile{Src: coverSrc, DestName: destName, ZipPath: zipPath})
		coverRef = map[string]any{"materialId": uuid(), "zipPath": zipPath, "name": destName}
	}
	ctx := &otioBuildContext{
		uuid: uuid, materialIDs: map[string]string{}, mediaNames: mediaNames,
		media: &media, warnSet: warnSet, warnings: &warnings,
	}
	anySolo := false
	for ti := range doc.Tracks {
		if doc.Tracks[ti].Solo {
			anySolo = true
			break
		}
	}
	tracks := make([]any, 0)
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		if track.Kind == "video" || track.Kind == "audio" {
			if len(track.Clips) == 0 {
				continue
			}
			children := otioMediaTrackChildren(ctx, track)
			if len(children) == 0 {
				continue
			}
			jianyingMetadata := map[string]any{}
			if track.Muted || (anySolo && !track.Solo) {
				jianyingMetadata["muted"] = true
			}
			kind := "Video"
			if track.Kind == "audio" {
				kind = "Audio"
			}
			trackObject := map[string]any{"OTIO_SCHEMA": "Track.1", "kind": kind, "children": children}
			if track.Hidden {
				trackObject["enabled"] = false
			}
			if len(jianyingMetadata) > 0 {
				trackObject["metadata"] = map[string]any{"jianying": jianyingMetadata}
			}
			tracks = append(tracks, trackObject)
			continue
		}
		if !jyIsItemTrackKind(track.Kind) {
			continue
		}
		for _, lane := range otioTextTrackLanes(ctx, track) {
			children := otioTextLaneChildren(ctx, track, lane)
			if len(children) == 0 {
				continue
			}
			trackObject := map[string]any{"OTIO_SCHEMA": "Track.1", "kind": "Video", "children": children}
			if track.Hidden {
				trackObject["enabled"] = false
			}
			tracks = append(tracks, trackObject)
		}
	}
	if len(doc.Markers) > 0 {
		ctx.warn("时间线标记未随草稿导出")
	}
	if len(doc.Masks) > 0 {
		ctx.warn("蒙版未随草稿导出，可在剪映中重新设置")
	}
	width := int(clampF(math.Round(float64(doc.Width)), 1, 2147483647))
	height := int(clampF(math.Round(float64(doc.Height)), 1, 2147483647))
	canvas := map[string]any{"width": width, "height": height}
	if ratio := otioCanvasRatio(width, height); ratio != "" {
		canvas["ratio"] = ratio
	}
	jianyingTimelineMeta := map[string]any{"canvas": canvas}
	if coverRef != nil {
		jianyingTimelineMeta["cover"] = coverRef["materialId"]
		jianyingTimelineMeta["media_references"] = []any{map[string]any{
			"OTIO_SCHEMA": "ExternalReference.1",
			"target_url":  coverRef["zipPath"],
			"name":        coverRef["name"],
			"metadata":    map[string]any{"jianying": map[string]any{"material_id": coverRef["materialId"]}},
		}}
	}
	name := doc.Name
	if opts.Name != "" {
		name = opts.Name
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = doc.Name
	}
	content := map[string]any{
		"OTIO_SCHEMA": "Timeline.1",
		"name":        name,
		"metadata":    map[string]any{"jianying": jianyingTimelineMeta},
		"tracks": map[string]any{
			"OTIO_SCHEMA": "Stack.1",
			"children":    tracks,
		},
	}
	return &JianyingOtioPackage{Content: content, Media: media, Warnings: warnings}
}

// OtiozMediaEntry is one media file stored in the OTIOZ archive.
type OtiozMediaEntry struct {
	ZipPath string
	Data    []byte
}

// BuildOtioz packs content.otio (pretty JSON) plus media/ files into an OTIOZ
// zip. Media are stored uncompressed; content.otio is deflated.
func BuildOtioz(content map[string]any, media []OtiozMediaEntry) ([]byte, error) {
	var contentBuf bytes.Buffer
	enc := json.NewEncoder(&contentBuf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(content); err != nil {
		return nil, err
	}
	contentBytes := bytes.TrimSuffix(contentBuf.Bytes(), []byte("\n"))
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	writeEntry := func(name string, data []byte, method uint16) error {
		hdr := &zip.FileHeader{Name: name, Method: method}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	if err := writeEntry("content.otio", contentBytes, zip.Deflate); err != nil {
		return nil, err
	}
	for _, file := range media {
		if err := writeEntry(file.ZipPath, file.Data, zip.Store); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

var _ = fmt.Sprintf
