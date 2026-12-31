package timeline

import (
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/subtitles"
)

// Minimum clip / cue durations, matching the timeline engine.
const minClip = 0.05

// ------------------------------------------------------------------ helpers

func trackIndexByID(doc *Document, id string) (int, error) {
	id = strings.TrimSpace(id)
	for i := range doc.Tracks {
		if doc.Tracks[i].ID == id {
			return i, nil
		}
	}
	return -1, fmt.Errorf("no track %s in this timeline", id)
}

func trackOfClipIndex(doc *Document, clipID string) (int, error) {
	for ti := range doc.Tracks {
		for _, c := range doc.Tracks[ti].Clips {
			if c.ID == clipID {
				return ti, nil
			}
		}
	}
	return -1, fmt.Errorf("clip %q not found", clipID)
}

func opID(op Op) string {
	if s, ok := opString(op, "id"); ok {
		return s
	}
	return ""
}

func opExplicitTrackID(op Op) string {
	for _, key := range []string{"trackId", "track_id"} {
		if s, ok := opString(op, key); ok {
			return s
		}
	}
	return ""
}

func opTrackID(op Op) string {
	for _, key := range []string{"trackId", "track_id"} {
		if s, ok := opString(op, key); ok {
			return s
		}
	}
	if s, ok := opString(op, "id"); ok {
		return s
	}
	return ""
}

func opFloatAlias(op Op, keys ...string) (float64, bool) {
	for _, key := range keys {
		if f, ok := opFloat(op, key); ok {
			return f, true
		}
	}
	return 0, false
}

func itemTrackKind(kind string) string {
	switch kind {
	case "caption":
		return "caption"
	case "media":
		return "graphics"
	default:
		return "text"
	}
}

func overlayFitsTrack(ov Overlay, trackKind string) bool {
	kind := ov.Kind
	if kind == "" {
		kind = "caption"
	}
	return itemTrackKind(kind) == trackKind
}

func trackHasItemID(doc *Document, trackID string) bool {
	ti, err := trackIndexByID(doc, trackID)
	return err == nil && ti >= 0
}

func pruneMasks(doc *Document) {
	if len(doc.Masks) == 0 {
		return
	}
	exists := map[string]bool{}
	for _, t := range doc.Tracks {
		for _, c := range t.Clips {
			exists[c.ID] = true
		}
	}
	kept := doc.Masks[:0:0]
	for _, m := range doc.Masks {
		if exists[m.ClipID] {
			kept = append(kept, m)
		}
	}
	doc.Masks = kept
}

// splitAtPoint splits one clip at a timeline moment; ok is false when the moment
// is not strictly inside the clip (with minClip margin).
func splitAtPoint(track *Track, ci int, at float64) (Clip, Clip, bool) {
	clip := track.Clips[ci]
	offset := at - clip.At
	if offset <= minClip || offset >= clip.For-minClip {
		return Clip{}, Clip{}, false
	}
	speed := ClipSpeed(&clip)
	head := clip
	head.For = offset
	tail := clip
	tail.At = at
	tail.For = clip.For - offset
	// The audio crossfade belongs to the incoming head; the tail joins the same shot.
	tail.AudioTransition = nil
	if !clip.Freeze {
		tail.In = clip.In + offset*speed
	}
	tail.Keyframes = clip.Keyframes
	// Clip-local keyframes/animation are re-anchored on the tail by dropping what is before the cut.
	if len(clip.Keyframes) > 0 {
		tail.Keyframes = nil
		for _, kf := range clip.Keyframes {
			if t := toFloat(kf["time"]); t > offset+1e-6 {
				next := map[string]any{}
				for k, v := range kf {
					next[k] = v
				}
				next["time"] = t - offset
				tail.Keyframes = append(tail.Keyframes, next)
			}
		}
	}
	if len(clip.Automation) > 0 {
		tail.Automation = nil
		for _, p := range clip.Automation {
			if p.Time > offset+1e-6 {
				tail.Automation = append(tail.Automation, VolumePoint{Time: p.Time - offset, Value: p.Value})
			}
		}
		if len(tail.Automation) == 0 {
			tail.Automation = nil
		}
	}
	if clip.Fade != nil {
		if clip.Fade.FadeIn > offset {
			head.Fade = &Fade{FadeIn: offset, FadeOut: 0}
		}
		if clip.Fade.FadeOut > clip.For-offset {
			tail.Fade = &Fade{FadeIn: 0, FadeOut: clip.For - offset}
		}
	}
	// The tail is a new clip: give it a fresh id.
	used := usedClipIDsFromTrack(track)
	head.ID = clip.ID
	tail.ID = nextID(used, "clip")
	if len(tail.Takes) > 0 {
		tail.Takes = append([]string(nil), clip.Takes...)
	}
	if len(tail.Markers) > 0 {
		cutSource := clip.In
		if !clip.Freeze {
			cutSource = clip.In + offset*speed
		}
		var kept []ClipMarker
		for _, m := range clip.Markers {
			if m.Time >= cutSource-1e-9 {
				kept = append(kept, m)
			}
		}
		tail.Markers = kept
	}
	return head, tail, true
}

func usedClipIDsFromTrack(track *Track) map[string]bool {
	used := map[string]bool{}
	for _, c := range track.Clips {
		if c.ID != "" {
			used[c.ID] = true
		}
	}
	return used
}

// ------------------------------------------------------------------ ops

func opCutAt(doc *Document, op Op) error {
	raw, ok := op["times"].([]any)
	if !ok || len(raw) == 0 {
		return errors.New("cut_at needs times[...] in seconds (e.g. a beat grid)")
	}
	seen := map[float64]bool{}
	var times []float64
	for _, item := range raw {
		f, ok := toNumber(item)
		if !ok || f < 0 || math.IsNaN(f) {
			continue
		}
		key := math.Round(f*1e6) / 1e6
		if !seen[key] {
			seen[key] = true
			times = append(times, f)
		}
	}
	if len(times) == 0 {
		return errors.New("cut_at needs at least one time >= 0")
	}
	sort.Float64s(times)
	before := countClips(doc)
	for _, t := range times {
		for ti := range doc.Tracks {
			track := &doc.Tracks[ti]
			for ci := 0; ci < len(track.Clips); ci++ {
				head, tail, ok := splitAtPoint(track, ci, t)
				if !ok {
					continue
				}
				track.Clips[ci] = head
				rest := append([]Clip{tail}, track.Clips[ci+1:]...)
				track.Clips = append(track.Clips[:ci+1], rest...)
				ci++
			}
		}
	}
	if countClips(doc) == before {
		return errors.New("cut_at found no clip spanning those times")
	}
	return nil
}

func countClips(doc *Document) int {
	n := 0
	for _, t := range doc.Tracks {
		n += len(t.Clips)
	}
	return n
}

func opRippleDelete(doc *Document, op Op) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	track := &doc.Tracks[ti]
	clip := track.Clips[ci]
	end := clip.At + clip.For
	kept := make([]Clip, 0, len(track.Clips)-1)
	for i, c := range track.Clips {
		if i == ci {
			continue
		}
		if c.At >= end-1e-6 {
			c.At = math.Max(0, c.At-clip.For)
		}
		kept = append(kept, c)
	}
	track.Clips = kept
	pruneMasks(doc)
	return nil
}

func opCloseGap(doc *Document, op Op) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	track := &doc.Tracks[ti]
	clip := &track.Clips[ci]
	prevEnd := 0.0
	for i, c := range track.Clips {
		if i == ci {
			continue
		}
		if end := c.At + c.For; end <= clip.At+1e-6 && end > prevEnd {
			prevEnd = end
		}
	}
	if prevEnd < clip.At {
		clip.At = prevEnd
	}
	return nil
}

func opRemoveGaps(doc *Document, op Op) error {
	trackID := opExplicitTrackID(op)
	if trackID != "" {
		if _, err := trackIndexByID(doc, trackID); err != nil {
			return err
		}
	}
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		if trackID != "" && track.ID != trackID {
			continue
		}
		sort.SliceStable(track.Clips, func(i, j int) bool {
			if track.Clips[i].At != track.Clips[j].At {
				return track.Clips[i].At < track.Clips[j].At
			}
			return track.Clips[i].ID < track.Clips[j].ID
		})
		at := 0.0
		for i := range track.Clips {
			track.Clips[i].At = at
			at += track.Clips[i].For
		}
	}
	return nil
}

func opFreezeFrame(doc *Document, op Op) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	at, ok := opFloatAlias(op, "at")
	if !ok || at < 0 {
		return errors.New("freeze_frame needs `at` — the timeline moment to hold, in seconds")
	}
	duration, ok := opFloatAlias(op, "duration", "for")
	if !ok || duration <= 0 {
		return errors.New("freeze_frame needs a duration > 0")
	}
	if duration > 60 {
		return errors.New("a freeze frame holds for at most 60 seconds")
	}
	duration = math.Max(minClip, duration)
	ripple := "all"
	if r, ok := opString(op, "ripple"); ok {
		ripple = r
	}
	if ripple != "track" && ripple != "all" {
		return errors.New("freeze_frame.ripple must be \"track\" or \"all\"")
	}
	track := &doc.Tracks[ti]
	clip := track.Clips[ci]
	offset := at - clip.At
	if offset <= minClip || offset >= clip.For-minClip {
		return fmt.Errorf("nothing to hold at %vs in %s — the moment is on or outside its edges", at, id)
	}
	head, tail, _ := splitAtPoint(track, ci, at)
	freeze := Clip{
		ID: "", Src: clip.Src, At: at, In: clip.In, For: duration, Freeze: true, Muted: true,
	}
	if clip.Freeze {
		freeze.In = clip.In
	} else {
		speed := ClipSpeed(&clip)
		freeze.In = math.Min(clip.In+clip.For*speed-1e-3, math.Max(clip.In, clip.In+offset*speed))
	}
	if clip.Transform != nil {
		freeze.Transform = clip.Transform
	}
	if clip.Opacity != nil {
		freeze.Opacity = clip.Opacity
	}
	if clip.Crop != nil {
		freeze.Crop = clip.Crop
	}
	if clip.Effect != nil {
		freeze.Effect = clip.Effect
	}
	used := usedClipIDs(doc)
	freeze.ID = nextID(used, "clip")
	tail.At += duration
	newClips := make([]Clip, 0, len(track.Clips)+2)
	for i := range track.Clips {
		if i == ci {
			newClips = append(newClips, head, freeze, tail)
			continue
		}
		c := track.Clips[i]
		if c.At >= at {
			c.At += duration
		}
		newClips = append(newClips, c)
	}
	track.Clips = newClips
	if ripple == "all" {
		for oi := range doc.Tracks {
			if oi == ti {
				continue
			}
			other := &doc.Tracks[oi]
			for ci := range other.Clips {
				if other.Clips[ci].At >= at {
					other.Clips[ci].At += duration
				}
			}
			for ii := range other.Overlays {
				if other.Overlays[ii].At >= at {
					other.Overlays[ii].At += duration
				}
			}
		}
	}
	return nil
}

func opSetCrop(doc *Document, op Op) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	clip := &doc.Tracks[ti].Clips[ci]
	if clear, ok := opBool(op, "clear"); ok && clear {
		clip.Crop = nil
		return nil
	}
	crop := map[string]any{"x": 0.0, "y": 0.0, "w": 1.0, "h": 1.0}
	for k, v := range clip.Crop {
		crop[k] = v
	}
	changed := false
	for _, key := range []string{"x", "y", "w", "h"} {
		if v, ok := opFloat(op, key); ok {
			if v < 0 || v > 1 {
				return fmt.Errorf("set_crop.%s must be a number between 0 and 1", key)
			}
			crop[key] = v
			changed = true
		}
	}
	if !changed {
		return errors.New("set_crop needs x, y, w, h or clear")
	}
	w, h := toFloat(crop["w"]), toFloat(crop["h"])
	if w <= 0.02 || h <= 0.02 {
		return errors.New("set_crop w/h must be > 0.02")
	}
	x, y := toFloat(crop["x"]), toFloat(crop["y"])
	if x+w > 1.0000001 || y+h > 1.0000001 {
		return errors.New("set_crop rectangle must stay inside the source frame")
	}
	if x == 0 && y == 0 && w == 1 && h == 1 {
		clip.Crop = nil
		return nil
	}
	clip.Crop = crop
	return nil
}

func opSetBlendMode(doc *Document, op Op) error {
	id := opID(op)
	mode := ""
	for _, key := range []string{"mode", "blend"} {
		if s, ok := opString(op, key); ok {
			mode = strings.ToLower(s)
		}
	}
	if mode == "" {
		return errors.New("set_blend_mode needs a mode")
	}
	if !blendModes[mode] {
		return fmt.Errorf("set_blend_mode.mode must be one of: normal, multiply, screen, overlay, darken, lighten, soft-light, difference")
	}
	if mode == "normal" {
		mode = ""
	}
	if ti, ci, err := findClip(doc, id); err == nil {
		doc.Tracks[ti].Clips[ci].BlendMode = mode
		return nil
	}
	if ti, oi, err := findOverlay(doc, id); err == nil {
		doc.Tracks[ti].Overlays[oi].BlendMode = mode
		return nil
	}
	return fmt.Errorf("no clip or overlay %s in this timeline", id)
}

func normalizeEffectMap(raw map[string]any) map[string]any {
	if raw == nil {
		return nil
	}
	effect := map[string]any{}
	finite := func(key string) (float64, bool) {
		v, ok := raw[key]
		if !ok {
			return 0, false
		}
		f, ok := toNumber(v)
		return f, ok
	}
	if v, ok := finite("brightness"); ok && v != 1 {
		effect["brightness"] = clampF(v, 0, 2)
	}
	if v, ok := finite("contrast"); ok && v != 1 {
		effect["contrast"] = clampF(v, 0, 2)
	}
	if v, ok := finite("saturation"); ok && v != 1 {
		effect["saturation"] = clampF(v, 0, 2)
	}
	if v, ok := finite("hue"); ok && v != 0 {
		effect["hue"] = clampF(v, -180, 180)
	}
	if v, ok := finite("blur"); ok && v > 0 {
		effect["blur"] = clampF(v, 0, 20)
	}
	if preset, ok := raw["preset"].(string); ok && preset != "" && preset != "none" && effectPresets[preset] {
		effect["preset"] = preset
	}
	if regions, ok := raw["regions"].([]any); ok {
		out := make([]any, 0, len(regions))
		for _, rawRegion := range regions {
			rr, ok := rawRegion.(map[string]any)
			if !ok {
				continue
			}
			mode := "blur"
			if m, _ := rr["mode"].(string); m == "mosaic" {
				mode = "mosaic"
			}
			w := clampF(floatOr(rr["w"], 0.2), 0.01, 1)
			h := clampF(floatOr(rr["h"], 0.2), 0.01, 1)
			x := clampF(floatOr(rr["x"], 0), 0, 1-w)
			y := clampF(floatOr(rr["y"], 0), 0, 1-h)
			def := 12.0
			if mode == "mosaic" {
				def = 16
			}
			strength := clampF(floatOr(rr["strength"], def), 1, 60)
			out = append(out, map[string]any{"x": x, "y": y, "w": w, "h": h, "mode": mode, "strength": strength})
		}
		if len(out) > 0 {
			effect["regions"] = out
		}
	}
	if key := normalizeChromaKey(raw["key"]); key != nil {
		effect["key"] = key
	}
	if outline := normalizeOutline(raw["outline"]); outline != nil {
		effect["outline"] = outline
	}
	if len(effect) == 0 {
		return nil
	}
	return effect
}

func floatOr(v any, def float64) float64 {
	if f, ok := toNumber(v); ok {
		return f
	}
	return def
}

func opSetEffect(doc *Document, op Op) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	clip := &doc.Tracks[ti].Clips[ci]
	if clear, ok := opBool(op, "clear"); ok && clear {
		clip.Effect = nil
		return nil
	}
	// Merge over the existing grade; clearRegions drops blur regions and clearKey drops the key.
	merged := map[string]any{}
	for k, v := range clip.Effect {
		merged[k] = v
	}
	changed := false
	if clearRegions, ok := opBool(op, "clearRegions"); ok && clearRegions {
		if _, had := merged["regions"]; had {
			delete(merged, "regions")
			changed = true
		}
	}
	clearKey, hasClearKey := opBool(op, "clearKey")
	rawKey, hasKey := op["key"]
	hasKey = hasKey && rawKey != nil
	if hasKey && hasClearKey && clearKey {
		return errors.New("set_effect takes either key or clearKey, not both")
	}
	if hasClearKey && clearKey {
		if _, had := merged["key"]; had {
			delete(merged, "key")
			changed = true
		}
	}
	clearOutline, hasClearOutline := opBool(op, "clearOutline")
	rawOutline, hasOutline := op["outline"]
	hasOutline = hasOutline && rawOutline != nil
	if hasOutline && hasClearOutline && clearOutline {
		return errors.New("set_effect takes either outline or clearOutline, not both")
	}
	if hasClearOutline && clearOutline {
		if _, had := merged["outline"]; had {
			delete(merged, "outline")
			changed = true
		}
	}
	for _, key := range []string{"preset", "brightness", "contrast", "saturation", "hue", "blur"} {
		if v, ok := op[key]; ok {
			if key == "preset" {
				s, _ := v.(string)
				if s == "none" {
					delete(merged, "preset")
				} else if !effectPresets[s] {
					return fmt.Errorf("unknown effect preset %q", s)
				} else {
					merged["preset"] = s
				}
			} else {
				merged[key] = v
			}
			changed = true
		}
	}
	if regions, ok := op["regions"]; ok && regions != nil {
		merged["regions"] = regions
		changed = true
	}
	if hasKey {
		keyOp, ok := rawKey.(map[string]any)
		if !ok {
			return errors.New("set_effect.key must be an object { color, similarity?, softness?, spill? }")
		}
		existing, _ := merged["key"].(map[string]any)
		next := map[string]any{}
		for k, v := range existing {
			next[k] = v
		}
		if rawColor, ok := keyOp["color"]; ok && rawColor != nil {
			s, _ := rawColor.(string)
			color := normalizeHexColor(s)
			if color == "" {
				return errors.New(`set_effect.key.color must be a hex colour like "#00ff00"`)
			}
			next["color"] = color
		} else if _, has := next["color"]; !has {
			return errors.New(`set_effect.key.color must be a hex colour like "#00ff00"`)
		}
		for _, field := range []string{"similarity", "softness", "spill"} {
			rawVal, ok := keyOp[field]
			if !ok || rawVal == nil {
				if _, has := next[field]; !has {
					next[field] = chromaKeyDefault(field)
				}
				continue
			}
			f, ok := toNumber(rawVal)
			if !ok || f < 0 || f > 1 {
				return fmt.Errorf("set_effect.key.%s must be 0..1", field)
			}
			next[field] = f
		}
		merged["key"] = next
		changed = true
	}
	if hasOutline {
		outlineOp, ok := rawOutline.(map[string]any)
		if !ok {
			return errors.New("set_effect.outline must be an object { color?, width? }")
		}
		existing, _ := merged["outline"].(map[string]any)
		next := map[string]any{}
		for k, v := range existing {
			next[k] = v
		}
		if rawColor, ok := outlineOp["color"]; ok && rawColor != nil {
			s, _ := rawColor.(string)
			color := normalizeHexColor(s)
			if color == "" {
				return errors.New(`set_effect.outline.color must be a hex colour like "#ffffff"`)
			}
			next["color"] = color
		} else if _, has := next["color"]; !has {
			next["color"] = outlineDefaultColor
		}
		if rawWidth, ok := outlineOp["width"]; ok && rawWidth != nil {
			f, ok := toNumber(rawWidth)
			if !ok || f < 0 || f > outlineMaxWidth {
				return fmt.Errorf("set_effect.outline.width must be 0..%v (composition px)", outlineMaxWidth)
			}
			next["width"] = f
		} else if _, has := next["width"]; !has {
			next["width"] = outlineDefaultWidth
		}
		if w := floatOr(next["width"], outlineDefaultWidth); w > 0 {
			merged["outline"] = map[string]any{"color": next["color"], "width": w}
		} else {
			delete(merged, "outline")
		}
		changed = true
	}
	if !changed && len(clip.Effect) == 0 {
		return errors.New("set_effect needs a preset, brightness, contrast, saturation, hue, blur, regions, key, outline or clear")
	}
	if !changed {
		return nil
	}
	clip.Effect = normalizeEffectMap(merged)
	return nil
}

func normalizeKeyframes(raw []any, duration float64) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(raw))
	for i, entry := range raw {
		value, ok := entry.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("keyframe %d must be an object", i)
		}
		timeVal := floatOr(value["time"], -1)
		if timeVal < 0 {
			if at, ok := value["at"]; ok {
				if f, ok := toNumber(at); ok {
					timeVal = f
				}
			}
		}
		if timeVal < 0 || math.IsNaN(timeVal) {
			return nil, fmt.Errorf("keyframe %d needs a time in seconds >= 0", i)
		}
		timeVal = math.Min(duration, math.Max(0, timeVal))
		transform := map[string]any{"x": 0.0, "y": 0.0, "scale": 1.0, "rotation": 0.0, "radius": 0.0}
		srcTransform, _ := value["transform"].(map[string]any)
		for _, key := range []string{"x", "y", "scale", "rotation", "radius"} {
			if field, ok := srcTransform[key]; ok {
				f, ok := toNumber(field)
				if !ok {
					return nil, fmt.Errorf("keyframe %d.%s must be a number", i, key)
				}
				transform[key] = f
			}
		}
		if v, ok := srcTransform["flipX"].(bool); ok && v {
			transform["flipX"] = true
		}
		// top-level aliases (x, y, scale, rotate, border-radius, flip-x) tolerated
		for key, alias := range map[string]string{"x": "x", "y": "y", "scale": "scale", "rotate": "rotation", "border-radius": "radius"} {
			if field, ok := value[key]; ok {
				if f, ok := toNumber(field); ok {
					transform[alias] = f
				}
			}
		}
		if v, ok := value["flipX"].(bool); ok && v {
			transform["flipX"] = true
		}
		kf := map[string]any{"time": timeVal, "transform": transform}
		if opacity, ok := value["opacity"]; ok && opacity != nil {
			f, ok := toNumber(opacity)
			if !ok || f < 0 || f > 1 {
				return nil, fmt.Errorf("keyframe %d.opacity must be a number between 0 and 1", i)
			}
			kf["opacity"] = f
		}
		if e, ok := value["easing"].(string); ok && e != "" {
			if !easingNames[e] {
				return nil, fmt.Errorf("keyframe %d.easing must be linear, ease-in, ease-out or ease-in-out", i)
			}
			kf["easing"] = e
		}
		out = append(out, kf)
	}
	return out, nil
}

func opSetKeyframes(doc *Document, op Op) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	raw, ok := op["keyframes"].([]any)
	if !ok || len(raw) == 0 {
		return errors.New("set_keyframes needs at least one keyframe; use clear_keyframes to remove them")
	}
	if len(raw) > 50 {
		return errors.New("a clip takes at most 50 placement keyframes")
	}
	frames, err := normalizeKeyframes(raw, doc.Tracks[ti].Clips[ci].For)
	if err != nil {
		return err
	}
	sort.SliceStable(frames, func(i, j int) bool { return toFloat(frames[i]["time"]) < toFloat(frames[j]["time"]) })
	doc.Tracks[ti].Clips[ci].Keyframes = frames
	return nil
}

func opClearKeyframes(doc *Document, op Op) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	doc.Tracks[ti].Clips[ci].Keyframes = nil
	return nil
}

func opSetMask(doc *Document, op Op) error {
	clipID := ""
	for _, key := range []string{"clip", "clipId", "id"} {
		if s, ok := opString(op, key); ok {
			clipID = s
			break
		}
	}
	if clipID == "" {
		return errors.New("set_mask needs clip (the clip it masks)")
	}
	ti, ci, err := findClip(doc, clipID)
	if err != nil {
		return err
	}
	duration := doc.Tracks[ti].Clips[ci].For
	var mask Mask
	found := false
	for _, existing := range doc.Masks {
		if existing.ClipID == clipID {
			mask = existing
			found = true
			break
		}
	}
	if !found {
		mask = Mask{ClipID: clipID, Shape: "rectangle", W: 0.5, H: 0.5, Combine: "add", Opacity: 1}
		mask.X = (1 - mask.W) / 2
		mask.Y = (1 - mask.H) / 2
		mask.ID = fmt.Sprintf("mask-%d", len(doc.Masks)+1)
		for {
			used := false
			for _, m := range doc.Masks {
				if m.ID == mask.ID {
					used = true
				}
			}
			if !used {
				break
			}
			mask.ID = mask.ID + "x"
		}
	}
	if s, ok := opString(op, "shape"); ok {
		if s != "rectangle" && s != "ellipse" && s != "polygon" {
			return fmt.Errorf("set_mask.shape must be rectangle, ellipse or polygon, got %q", s)
		}
		mask.Shape = s
	}
	if v, ok := opFloat(op, "w"); ok {
		mask.W = clampF(v, 0.02, 1)
	} else if v, ok := opFloat(op, "width"); ok {
		mask.W = clampF(v, 0.02, 1)
	}
	if v, ok := opFloat(op, "h"); ok {
		mask.H = clampF(v, 0.02, 1)
	} else if v, ok := opFloat(op, "height"); ok {
		mask.H = clampF(v, 0.02, 1)
	}
	if !found {
		mask.X = (1 - mask.W) / 2
		mask.Y = (1 - mask.H) / 2
	}
	hasX := false
	if v, ok := opFloat(op, "x"); ok {
		mask.X = v
		hasX = true
	}
	hasY := false
	if v, ok := opFloat(op, "y"); ok {
		mask.Y = v
		hasY = true
	}
	_ = hasX
	_ = hasY
	mask.X = clampF(mask.X, 0, 1-mask.W)
	mask.Y = clampF(mask.Y, 0, 1-mask.H)
	if v, ok := opFloat(op, "feather"); ok {
		mask.Feather = clampF(v, 0, 200)
	}
	if v, ok := opFloat(op, "expansion"); ok {
		mask.Expansion = clampF(v, -200, 200)
	}
	if s, ok := opString(op, "combine"); ok {
		combine := strings.ToLower(strings.TrimSpace(s))
		if combine != "add" && combine != "subtract" && combine != "intersect" {
			return fmt.Errorf("set_mask.combine must be add, subtract or intersect, got %q", s)
		}
		mask.Combine = combine
		mask.Inverted = combine == "subtract"
	} else if v, ok := opBool(op, "inverted"); ok {
		mask.Inverted = v
		if v {
			mask.Combine = "subtract"
		} else {
			mask.Combine = "add"
		}
	}
	if v, ok := opFloat(op, "opacity"); ok {
		mask.Opacity = clampF(v, 0, 1)
	}
	if rawPoints, ok := op["points"].([]any); ok {
		points := make([]MaskPoint, 0, len(rawPoints))
		for _, entry := range rawPoints {
			pm, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			x, okX := toNumber(pm["x"])
			y, okY := toNumber(pm["y"])
			if !okX || !okY {
				continue
			}
			points = append(points, MaskPoint{X: clampF(x, 0, 1), Y: clampF(y, 0, 1)})
		}
		if len(points) >= 3 {
			mask.Points = points
		}
	}
	if mask.Shape == "polygon" && len(mask.Points) < 3 {
		mask.Points = append([]MaskPoint(nil), defaultMaskPolygon...)
	}
	if mask.Shape != "polygon" {
		mask.Points = nil
	}
	if rawKF, ok := op["keyframes"].([]any); ok {
		mask.Keyframes = nil
		for _, entry := range rawKF {
			km, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			at, ok := toNumber(km["time"])
			if !ok {
				at, _ = toNumber(km["at"])
			}
			if at < 0 {
				continue
			}
			w := clampF(floatOr(km["width"], floatOr(km["w"], 0.5)), 0.02, 1)
			h := clampF(floatOr(km["height"], floatOr(km["h"], 0.5)), 0.02, 1)
			x := clampF(floatOr(km["x"], 0), 0, 1-w)
			y := clampF(floatOr(km["y"], 0), 0, 1-h)
			kf := map[string]any{"time": math.Min(duration, at), "x": x, "y": y, "width": w, "height": h}
			if v, ok := km["opacity"]; ok && v != nil {
				if f, ok := toNumber(v); ok {
					kf["opacity"] = clampF(f, 0, 1)
				}
			}
			if e, ok := km["easing"].(string); ok && easingNames[e] {
				kf["easing"] = e
			}
			mask.Keyframes = append(mask.Keyframes, kf)
		}
		if len(mask.Keyframes) > 0 {
			sort.SliceStable(mask.Keyframes, func(i, j int) bool {
				return toFloat(mask.Keyframes[i]["time"]) < toFloat(mask.Keyframes[j]["time"])
			})
		}
	}
	// Replace this clip's mask in place (one mask per clip), or append.
	replaced := false
	for i := range doc.Masks {
		if doc.Masks[i].ClipID == clipID {
			doc.Masks[i] = mask
			replaced = true
			break
		}
	}
	if !replaced {
		doc.Masks = append(doc.Masks, mask)
	}
	return nil
}

func opClearMask(doc *Document, op Op) error {
	clipID := ""
	for _, key := range []string{"clip", "clipId", "id"} {
		if s, ok := opString(op, key); ok {
			clipID = s
			break
		}
	}
	if clipID == "" {
		return errors.New("clear_mask needs clip (the clip whose mask to clear)")
	}
	if _, _, err := findClip(doc, clipID); err != nil {
		return err
	}
	kept := doc.Masks[:0:0]
	for _, m := range doc.Masks {
		if m.ClipID != clipID {
			kept = append(kept, m)
		}
	}
	doc.Masks = kept
	return nil
}

func opSetAudio(doc *Document, op Op) error {
	id := opID(op)
	volume, hasVolume := opFloat(op, "volume")
	muted, hasMuted := opBool(op, "muted")
	if !hasVolume && !hasMuted {
		return errors.New("set_audio needs volume (0..1) or muted")
	}
	if hasVolume && (volume < 0 || volume > 1) {
		return errors.New("set_audio.volume must be between 0 and 1")
	}
	if ti, ci, err := findClip(doc, id); err == nil {
		clip := &doc.Tracks[ti].Clips[ci]
		if hasVolume {
			v := volume
			clip.Volume = &v
		}
		if hasMuted {
			clip.Muted = muted
		}
		return nil
	}
	if ti, oi, err := findOverlay(doc, id); err == nil {
		ov := &doc.Tracks[ti].Overlays[oi]
		if ov.Kind != "media" {
			return fmt.Errorf("overlay %s has no sound", id)
		}
		if hasVolume {
			v := volume
			ov.Volume = &v
		}
		if hasMuted {
			m := muted
			ov.Muted = &m
		}
		return nil
	}
	return fmt.Errorf("no clip or overlay %s in this timeline", id)
}

func opSetFade(doc *Document, op Op) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	clip := &doc.Tracks[ti].Clips[ci]
	fade := Fade{}
	if clip.Fade != nil {
		fade = *clip.Fade
	}
	changed := false
	for key, dest := range map[string]*float64{"fadeIn": &fade.FadeIn, "fadeOut": &fade.FadeOut} {
		if v, ok := opFloat(op, key); ok {
			if v < 0 {
				return fmt.Errorf("set_fade.%s must be >= 0", key)
			}
			*dest = v
			changed = true
		}
	}
	if !changed {
		return errors.New("set_fade needs fadeIn or fadeOut")
	}
	if fade.FadeIn > 0 || fade.FadeOut > 0 {
		clip.Fade = &fade
	} else {
		clip.Fade = nil
	}
	return nil
}

func opSetAutomation(doc *Document, op Op) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	raw, ok := op["points"].([]any)
	if !ok {
		return errors.New("set_automation needs points[{time,value}]")
	}
	points := make([]VolumePoint, 0, len(raw))
	for _, entry := range raw {
		pm, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		timeVal, okT := toNumber(pm["time"])
		value, okV := toNumber(pm["value"])
		if !okT || !okV || timeVal < 0 || value < 0 || value > 1 {
			return errors.New("set_automation points need time >= 0 and value between 0 and 1")
		}
		points = append(points, VolumePoint{Time: timeVal, Value: value})
	}
	sort.SliceStable(points, func(i, j int) bool { return points[i].Time < points[j].Time })
	if len(points) == 0 {
		points = nil
	}
	doc.Tracks[ti].Clips[ci].Automation = points
	return nil
}

func opClearDucking(doc *Document, op Op) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	doc.Tracks[ti].Clips[ci].Ducking = nil
	doc.Tracks[ti].Clips[ci].Automation = nil
	return nil
}

func opSetAudioEffect(doc *Document, op Op) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	clip := &doc.Tracks[ti].Clips[ci]
	if clear, ok := opBool(op, "clear"); ok && clear {
		clip.AudioEffect = nil
		return nil
	}
	merged := map[string]any{}
	for k, v := range clip.AudioEffect {
		merged[k] = v
	}
	changed := false
	ranges := []struct {
		key string
		min float64
		max float64
	}{
		{"highpass", 20, 500},
		{"lowpass", 500, 20000},
		{"bass", -12, 12},
		{"mid", -12, 12},
		{"treble", -12, 12},
		{"threshold", -60, 0},
		{"ratio", 1, 20},
		{"attack", 0, 1},
		{"release", 0, 2},
	}
	for _, item := range ranges {
		if v, ok := opFloat(op, item.key); ok {
			// A low cut / high cut of 0 switches the filter off; every other field keeps its range.
			offable := item.key == "highpass" || item.key == "lowpass"
			valid := v >= item.min && v <= item.max
			if offable && v == 0 {
				valid = true
			}
			if !valid {
				return fmt.Errorf("set_audio_effect.%s must be within %v..%v", item.key, item.min, item.max)
			}
			merged[item.key] = v
			changed = true
		}
	}
	for _, key := range []string{"compress", "normalize", "denoise"} {
		if v, ok := opBool(op, key); ok {
			merged[key] = v
			changed = true
		}
	}
	if !changed {
		return errors.New("set_audio_effect needs highpass, lowpass, bass, mid, treble, compress, threshold, ratio, attack, release, normalize or denoise")
	}
	next := map[string]any{}
	if v, ok := toNumber(merged["highpass"]); ok && v != 0 {
		next["highpass"] = clampF(v, 20, 500)
	}
	if v, ok := toNumber(merged["lowpass"]); ok && v != 0 {
		next["lowpass"] = clampF(v, 500, 20000)
	}
	for _, key := range []string{"bass", "mid", "treble"} {
		if v, ok := toNumber(merged[key]); ok && v != 0 {
			next[key] = clampF(v, -12, 12)
		}
	}
	compressorDefaults := map[string]float64{"threshold": -24, "ratio": 4, "attack": 0.003, "release": 0.25}
	hasCompressorParams := false
	for _, key := range []string{"threshold", "ratio", "attack", "release"} {
		if v, ok := toNumber(merged[key]); ok && v != compressorDefaults[key] {
			next[key] = v
			hasCompressorParams = true
		}
	}
	if b, ok := merged["compress"].(bool); ok {
		if b {
			next["compress"] = true
		} else if hasCompressorParams {
			next["compress"] = false
		}
	}
	for _, key := range []string{"normalize", "denoise"} {
		if b, ok := merged[key].(bool); ok && b {
			next[key] = true
		}
	}
	if len(next) == 0 {
		clip.AudioEffect = nil
	} else {
		clip.AudioEffect = next
	}
	return nil
}

func opSetTrackAudio(doc *Document, op Op) error {
	trackID := opTrackID(op)
	ti, err := trackIndexByID(doc, trackID)
	if err != nil {
		return err
	}
	track := &doc.Tracks[ti]
	if track.Kind != "video" && track.Kind != "audio" {
		return fmt.Errorf("%s is a %s track; mute, solo, volume and fades belong to sound tracks", trackID, track.Kind)
	}
	changed := false
	if v, ok := opBool(op, "muted"); ok {
		track.Muted = v
		changed = true
	}
	if v, ok := opBool(op, "solo"); ok {
		track.Solo = v
		changed = true
	}
	if v, ok := opFloat(op, "volume"); ok {
		if v < 0 || v > 1 {
			return errors.New("set_track_audio.volume must be between 0 and 1")
		}
		vol := v
		track.Volume = &vol
		changed = true
	}
	fadeChanged := false
	fade := Fade{}
	if track.Fade != nil {
		fade = *track.Fade
	}
	for key, dest := range map[string]*float64{"fadeIn": &fade.FadeIn, "fadeOut": &fade.FadeOut} {
		if v, ok := opFloat(op, key); ok {
			if v < 0 {
				return fmt.Errorf("set_track_audio.%s must be >= 0", key)
			}
			*dest = v
			fadeChanged = true
		}
	}
	if fadeChanged {
		if fade.FadeIn > 0 || fade.FadeOut > 0 {
			track.Fade = &fade
		} else {
			track.Fade = nil
		}
		changed = true
	}
	if !changed {
		return errors.New("set_track_audio needs muted, solo, volume, fadeIn or fadeOut")
	}
	return nil
}

func opSetTrack(doc *Document, op Op) error {
	trackID := opTrackID(op)
	ti, err := trackIndexByID(doc, trackID)
	if err != nil {
		return err
	}
	track := &doc.Tracks[ti]
	changed := false
	for _, key := range []string{"language", "lang"} {
		if v, present := op[key]; present {
			lang, _ := v.(string)
			track.Language = strings.TrimSpace(lang)
			changed = true
			break
		}
	}
	if v, present := op["style"]; present {
		if v == nil {
			track.Style = nil
		} else if m, ok := v.(map[string]any); ok {
			merged := map[string]any{}
			for k, val := range track.Style {
				merged[k] = val
			}
			for k, val := range m {
				merged[k] = val
			}
			if err := ValidateTextStyle(merged, "set_track.style"); err != nil {
				return err
			}
			if len(merged) > 0 {
				track.Style = merged
			} else {
				track.Style = nil
			}
		} else {
			return errors.New("set_track.style must be a style object or null")
		}
		changed = true
	}
	for _, key := range []string{"locked", "hidden", "muted", "solo"} {
		if v, ok := opBool(op, key); ok {
			switch key {
			case "locked":
				track.Locked = v
			case "hidden":
				track.Hidden = v
			case "muted":
				track.Muted = v
			case "solo":
				track.Solo = v
			}
			changed = true
		}
	}
	if !changed {
		return errors.New("set_track needs a language, style, locked, hidden, muted or solo")
	}
	return nil
}

func opRename(doc *Document, op Op) error {
	name, ok := opString(op, "name")
	if !ok {
		return errors.New("rename needs a name")
	}
	doc.Name = name
	return nil
}

func opAddMarker(doc *Document, op Op) error {
	return opAddMarkerIndexed(doc, op, nil)
}

// opAddMarkerIndexed adds a marker. With a build index (Build) the id check is
// incremental and the marker list is left unsorted — Build sorts it once at
// the end; without one (Apply) the generic full-scan path runs.
func opAddMarkerIndexed(doc *Document, op Op, idx *buildIndex) error {
	at, ok := opFloatAlias(op, "time", "at")
	if !ok || at < 0 {
		return errors.New("add_marker needs a time >= 0 (timeline seconds)")
	}
	marker := Marker{At: at}
	if name, ok := opString(op, "name"); ok {
		marker.Name = name
	}
	if idx != nil {
		id, err := idx.markerID(op)
		if err != nil {
			return err
		}
		marker.ID = id
		doc.Markers = append(doc.Markers, marker)
		return nil
	}
	used := map[string]bool{}
	for _, m := range doc.Markers {
		used[m.ID] = true
	}
	if id, ok := opString(op, "id"); ok {
		if used[id] {
			return fmt.Errorf("marker id %q is already in use", id)
		}
		marker.ID = id
	} else {
		marker.ID = nextID(used, "marker")
	}
	doc.Markers = append(doc.Markers, marker)
	sort.SliceStable(doc.Markers, func(i, j int) bool { return doc.Markers[i].At < doc.Markers[j].At })
	return nil
}

func opRenameMarker(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	for i := range doc.Markers {
		if doc.Markers[i].ID == id {
			name, _ := op["name"].(string)
			doc.Markers[i].Name = strings.TrimSpace(name)
			return nil
		}
	}
	return fmt.Errorf("no marker %s in this timeline", id)
}

func opRemoveMarker(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	for i := range doc.Markers {
		if doc.Markers[i].ID == id {
			doc.Markers = append(doc.Markers[:i], doc.Markers[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no marker %s in this timeline", id)
}

func opMoveOverlay(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, oi, err := findOverlay(doc, id)
	if err != nil {
		return err
	}
	targetID := opExplicitTrackID(op)
	if targetID == "" {
		return errors.New("move_overlay needs trackId")
	}
	dest, err := trackIndexByID(doc, targetID)
	if err != nil {
		return err
	}
	ov := doc.Tracks[ti].Overlays[oi]
	if !overlayFitsTrack(ov, doc.Tracks[dest].Kind) {
		return fmt.Errorf("overlay %s (%s) cannot sit on %s (%s)", id, ov.Kind, targetID, doc.Tracks[dest].Kind)
	}
	if dest == ti {
		return nil
	}
	doc.Tracks[ti].Overlays = append(doc.Tracks[ti].Overlays[:oi], doc.Tracks[ti].Overlays[oi+1:]...)
	doc.Tracks[dest].Overlays = append(doc.Tracks[dest].Overlays, ov)
	sort.SliceStable(doc.Tracks[dest].Overlays, func(i, j int) bool {
		return doc.Tracks[dest].Overlays[i].At < doc.Tracks[dest].Overlays[j].At
	})
	return nil
}

// ------------------------------------------------------------ subtitles ops

func subtitleTrackByName(doc *Document, op Op, fallback bool) (string, error) {
	raw := ""
	for _, key := range []string{"trackId", "track_id"} {
		if s, ok := opString(op, key); ok {
			raw = s
			break
		}
	}
	if raw == "" {
		if !fallback {
			return "", nil
		}
		for _, t := range doc.Tracks {
			if t.Kind == "caption" {
				return t.ID, nil
			}
		}
		return "", nil
	}
	ti, err := trackIndexByID(doc, raw)
	if err != nil {
		return "", err
	}
	if doc.Tracks[ti].Kind != "caption" {
		return "", fmt.Errorf("track %s is a %s track; subtitles need a caption track", raw, doc.Tracks[ti].Kind)
	}
	return doc.Tracks[ti].ID, nil
}

type subtitleRangeOpts struct {
	from, to       *float64
	trackID        string
	hasTrackFilter bool
}

func readSubtitleRange(doc *Document, op Op, fallbackTrack bool) (subtitleRangeOpts, error) {
	var r subtitleRangeOpts
	for _, key := range []string{"from", "to"} {
		if v, ok := opFloat(op, key); ok {
			if v < 0 {
				return r, fmt.Errorf("subtitle range %s must be >= 0", key)
			}
			f := v
			if key == "from" {
				r.from = &f
			} else {
				r.to = &f
			}
		}
	}
	trackID, err := subtitleTrackByName(doc, op, fallbackTrack)
	if err != nil {
		return r, err
	}
	r.trackID = trackID
	return r, nil
}

func (r subtitleRangeOpts) matches(ov Overlay) bool {
	if ov.Kind != "caption" {
		return false
	}
	if r.from != nil && ov.At < *r.from {
		return false
	}
	if r.to != nil && ov.At >= *r.to {
		return false
	}
	return true
}

func captionOverlays(doc *Document, trackID string) int {
	n := 0
	for _, t := range doc.Tracks {
		if t.Kind != "caption" {
			continue
		}
		if trackID != "" && t.ID != trackID {
			continue
		}
		for _, o := range t.Overlays {
			if o.Kind == "caption" {
				n++
			}
		}
	}
	return n
}

func opAddSubtitles(doc *Document, op Op) error {
	type cue struct {
		Start, End float64
		Text       string
	}
	var cues []cue
	switch {
	case opStringPresent(op, "srt"):
		srtText, _ := opString(op, "srt")
		parsed, err := subtitles.ParseSRT(srtText)
		if err != nil {
			return err
		}
		for _, c := range parsed {
			cues = append(cues, cue{Start: float64(c.StartMs) / 1000, End: float64(c.EndMs) / 1000, Text: strings.TrimSpace(c.Text)})
		}
	case opStringPresent(op, "path"):
		path, _ := opString(op, "path")
		// Same reference rules as clip sources: asset:<id> (e.g. an SRT uploaded
		// via a remote MCP upload_required hint) or a local path.
		path = ResolveSrc("", path)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		parsed, err := subtitles.ParseSRT(string(data))
		if err != nil {
			return err
		}
		for _, c := range parsed {
			cues = append(cues, cue{Start: float64(c.StartMs) / 1000, End: float64(c.EndMs) / 1000, Text: strings.TrimSpace(c.Text)})
		}
	case op["cues"] != nil:
		raw, ok := op["cues"].([]any)
		if !ok {
			return errors.New("add_subtitles needs srt text, a path to an .srt file, or cues[{start,end,text}] — and found no cues")
		}
		for _, entry := range raw {
			m, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			start, okS := toNumber(m["start"])
			end, okE := toNumber(m["end"])
			if !okE && okS {
				if d, ok := toNumber(m["duration"]); ok {
					end = start + d
				}
			}
			text, _ := m["text"].(string)
			text = strings.TrimSpace(text)
			if !okS || !okE || text == "" || start < 0 || end <= start {
				continue
			}
			cues = append(cues, cue{Start: start, End: end, Text: text})
		}
	}
	if len(cues) == 0 {
		return errors.New("add_subtitles needs srt text, a path to an .srt file, or cues[{start,end,text}] — and found no cues")
	}
	if sourceClipID, _ := opString(op, "sourceClipId"); strings.TrimSpace(sourceClipID) != "" {
		sourceClipID = strings.TrimSpace(sourceClipID)
		var target *Clip
		for ti := range doc.Tracks {
			for ci := range doc.Tracks[ti].Clips {
				if doc.Tracks[ti].Clips[ci].ID == sourceClipID {
					c := doc.Tracks[ti].Clips[ci]
					target = &c
				}
			}
		}
		if target == nil {
			return fmt.Errorf("add_subtitles.sourceClipId: no clip %s in this timeline", sourceClipID)
		}
		speed := target.Speed
		if speed <= 0 {
			speed = 1
		}
		if speed < 0.1 {
			speed = 0.1
		}
		mapped := make([]cue, 0, len(cues))
		for _, c := range cues {
			from := math.Max(c.Start, target.In)
			to := math.Min(c.End, target.In+target.For*speed)
			if to-from <= 0.01 {
				continue
			}
			mapped = append(mapped, cue{
				Start: target.At + (from-target.In)/speed,
				End:   target.At + (to-target.In)/speed,
				Text:  c.Text,
			})
		}
		if len(mapped) == 0 {
			return fmt.Errorf("add_subtitles.sourceClipId: no cue falls inside clip %s's source window", target.ID)
		}
		cues = mapped
	}
	var tpl *TextTemplate
	if templateID, ok := opString(op, "template"); ok && templateID != "" {
		found, exists := TemplateByID(templateID)
		if !exists {
			return fmt.Errorf("unknown text template %s", templateID)
		}
		tpl = &found
	}
	trackID, err := subtitleTrackByName(doc, op, true)
	if err != nil {
		return err
	}
	if trackID == "" {
		ti := insertTrack(doc, Track{ID: nextTrackID(doc, "caption"), Kind: "caption"})
		trackID = doc.Tracks[ti].ID
	}
	ti, _ := trackIndexByID(doc, trackID)
	track := &doc.Tracks[ti]
	if replace, ok := opBool(op, "replace"); ok && replace {
		kept := track.Overlays[:0:0]
		for _, o := range track.Overlays {
			if o.Kind != "caption" {
				kept = append(kept, o)
			}
		}
		track.Overlays = kept
	}
	preset := DefaultCaptionPreset
	if tpl != nil && tpl.Preset != "" {
		preset = tpl.Preset
	}
	if p, ok := opString(op, "preset"); ok {
		if !isTextPresetName(p) {
			return fmt.Errorf("unknown preset %q", p)
		}
		preset = p
	}
	var style map[string]any
	if tpl != nil {
		style = map[string]any{}
		for k, v := range tpl.Style {
			style[k] = v
		}
	}
	if m, ok := opMap(op, "style"); ok {
		if style == nil {
			style = map[string]any{}
		}
		for k, v := range m {
			style[k] = v
		}
	}
	if err := ValidateTextStyle(style, "add_subtitles.style"); err != nil {
		return err
	}
	var box *Box
	if tpl != nil {
		b := tpl.Box
		box = &b
	}
	if m, ok := opMap(op, "box"); ok {
		box = &Box{X: floatOr(m["x"], 0), Y: floatOr(m["y"], 0), W: floatOr(m["w"], 1), H: floatOr(m["h"], 1)}
	}
	var animation map[string]any
	if tpl != nil && tpl.Animation != nil {
		animation = copyAnyMap(tpl.Animation)
	}
	if m, ok := opMap(op, "animation"); ok {
		animation = copyAnyMap(m)
	}
	var opacity *float64
	if v, ok := opFloat(op, "opacity"); ok {
		opacity = &v
	}
	used := map[string]bool{}
	for _, t := range doc.Tracks {
		for _, o := range t.Overlays {
			if o.ID != "" {
				used[o.ID] = true
			}
		}
	}
	for _, c := range cues {
		ov := Overlay{Kind: "caption", Text: c.Text, At: c.Start, For: math.Max(minClip, c.End-c.Start), Preset: preset}
		if style != nil {
			ov.Style = copyAnyMap(style)
		}
		if animation != nil {
			ov.Animation = copyAnyMap(animation)
		}
		if box != nil {
			b := *box
			ov.Box = &b
		}
		if opacity != nil {
			v := *opacity
			ov.Opacity = &v
		}
		ov.ID = nextID(used, "ov")
		track.Overlays = append(track.Overlays, ov)
	}
	sort.SliceStable(track.Overlays, func(i, j int) bool { return track.Overlays[i].At < track.Overlays[j].At })
	return nil
}

func nextTrackID(doc *Document, kind string) string {
	used := map[string]bool{}
	for _, t := range doc.Tracks {
		used[t.ID] = true
	}
	n := 0
	for _, t := range doc.Tracks {
		if t.Kind == kind {
			n++
		}
	}
	for {
		n++
		id := fmt.Sprintf("%s-%d", kind, n)
		if !used[id] {
			return id
		}
	}
}

func opStringPresent(op Op, key string) bool {
	s, ok := opString(op, key)
	return ok && s != ""
}

func opClearSubtitles(doc *Document, op Op) error {
	r, err := readSubtitleRange(doc, op, false)
	if err != nil {
		return err
	}
	if captionOverlays(doc, r.trackID) == 0 {
		return errors.New("this timeline has no subtitle overlays to clear")
	}
	removed := 0
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		if track.Kind != "caption" || (r.trackID != "" && track.ID != r.trackID) {
			continue
		}
		kept := track.Overlays[:0:0]
		for _, o := range track.Overlays {
			if r.matches(o) {
				removed++
				continue
			}
			kept = append(kept, o)
		}
		track.Overlays = kept
	}
	if removed == 0 {
		return errors.New("clear_subtitles found no subtitle starting inside that from/to range")
	}
	return nil
}

func opShiftSubtitles(doc *Document, op Op) error {
	r, err := readSubtitleRange(doc, op, false)
	if err != nil {
		return err
	}
	if captionOverlays(doc, r.trackID) == 0 {
		return errors.New("this timeline has no subtitle overlays to shift")
	}
	by, ok := opFloat(op, "by")
	if !ok {
		return errors.New("shift_subtitles needs `by` in seconds")
	}
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		if track.Kind != "caption" || (r.trackID != "" && track.ID != r.trackID) {
			continue
		}
		for oi := range track.Overlays {
			if r.matches(track.Overlays[oi]) {
				track.Overlays[oi].At = math.Max(0, track.Overlays[oi].At+by)
			}
		}
	}
	return nil
}

func opReplaceSubtitleText(doc *Document, op Op) error {
	trackID, err := subtitleTrackByName(doc, op, false)
	if err != nil {
		return err
	}
	if captionOverlays(doc, trackID) == 0 {
		return errors.New("this timeline has no subtitle overlays to edit")
	}
	find, ok := opString(op, "find")
	if !ok {
		return errors.New("replace_subtitle_text needs a non-empty `find`")
	}
	replace, _ := op["replace"].(string)
	matchCase, _ := opBool(op, "matchCase")
	wholeWords, _ := opBool(op, "wholeWords")
	pattern := regexp.QuoteMeta(find)
	if wholeWords {
		pattern = `\b` + pattern + `\b`
	}
	if !matchCase {
		pattern = `(?i)` + pattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return err
	}
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		if track.Kind != "caption" || (trackID != "" && track.ID != trackID) {
			continue
		}
		for oi := range track.Overlays {
			ov := &track.Overlays[oi]
			if ov.Kind != "caption" {
				continue
			}
			ov.Text = re.ReplaceAllString(ov.Text, replace)
		}
	}
	return nil
}

func compactSubtitleText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func opDedupeSubtitles(doc *Document, op Op) error {
	trackID, err := subtitleTrackByName(doc, op, false)
	if err != nil {
		return err
	}
	if captionOverlays(doc, trackID) == 0 {
		return errors.New("this timeline has no subtitle overlays to dedupe")
	}
	window := 0.02
	if v, ok := opFloat(op, "window"); ok {
		if v < 0 {
			return errors.New("dedupe_subtitles.window must be >= 0")
		}
		window = v
	}
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		if track.Kind != "caption" || (trackID != "" && track.ID != trackID) {
			continue
		}
		items := make([]Overlay, 0, len(track.Overlays))
		for _, o := range track.Overlays {
			if o.Kind == "caption" {
				items = append(items, o)
			}
		}
		sort.SliceStable(items, func(i, j int) bool { return items[i].At < items[j].At })
		dropped := map[string]bool{}
		for i := 0; i < len(items); i++ {
			cur := items[i]
			if dropped[cur.ID] {
				continue
			}
			for j := i + 1; j < len(items); j++ {
				cand := items[j]
				if cand.At-cur.At > window {
					break
				}
				if compactSubtitleText(cand.Text) != compactSubtitleText(cur.Text) {
					continue
				}
				if cur.For >= cand.For {
					dropped[cand.ID] = true
				} else {
					dropped[cur.ID] = true
					break
				}
			}
		}
		if len(dropped) > 0 {
			kept := track.Overlays[:0:0]
			for _, o := range track.Overlays {
				if !dropped[o.ID] {
					kept = append(kept, o)
				}
			}
			track.Overlays = kept
		}
	}
	return nil
}

func opStyleSubtitles(doc *Document, op Op) error {
	r, err := readSubtitleRange(doc, op, false)
	if err != nil {
		return err
	}
	if captionOverlays(doc, r.trackID) == 0 {
		return errors.New("this timeline has no subtitle overlays to style")
	}
	style, ok := opMap(op, "style")
	if !ok {
		return errors.New("style_subtitles needs a style object")
	}
	if err := ValidateTextStyle(style, "style_subtitles.style"); err != nil {
		return err
	}
	preset := ""
	if p, ok := opString(op, "preset"); ok {
		if !isTextPresetName(p) {
			return fmt.Errorf("unknown subtitle preset %q", p)
		}
		preset = p
	}
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		if track.Kind != "caption" || (r.trackID != "" && track.ID != r.trackID) {
			continue
		}
		for oi := range track.Overlays {
			ov := &track.Overlays[oi]
			if !r.matches(*ov) {
				continue
			}
			if preset != "" {
				ov.Preset = preset
			}
			if ov.Style == nil {
				ov.Style = map[string]any{}
			}
			for k, v := range style {
				ov.Style[k] = v
			}
		}
	}
	return nil
}

// ------------------------------------------------------- takes etc.

func opAddClipTake(doc *Document, op Op) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	src, ok := opString(op, "src")
	if !ok {
		return errors.New("add_clip_take needs src")
	}
	src = pathx.Normalize(src)
	if IsNetworkSrc(src) {
		return NetworkSrcError(src)
	}
	clip := &doc.Tracks[ti].Clips[ci]
	if src == clip.Src {
		return nil
	}
	for _, t := range clip.Takes {
		if t == src {
			return nil
		}
	}
	clip.Takes = append(clip.Takes, src)
	return nil
}

func opSetClipTake(doc *Document, op Op) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	src, ok := opString(op, "src")
	if !ok {
		return errors.New("set_clip_take needs src")
	}
	src = pathx.Normalize(src)
	if IsNetworkSrc(src) {
		return NetworkSrcError(src)
	}
	clip := &doc.Tracks[ti].Clips[ci]
	if src == clip.Src {
		return nil
	}
	for i, t := range clip.Takes {
		if t == src {
			clip.Takes[i] = clip.Src
			clip.Src = src
			return nil
		}
	}
	clip.Takes = append(clip.Takes, clip.Src)
	clip.Src = src
	return nil
}

func opRemoveClipTake(doc *Document, op Op) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	src, ok := opString(op, "src")
	if !ok {
		return errors.New("remove_clip_take needs src")
	}
	src = pathx.Normalize(src)
	clip := &doc.Tracks[ti].Clips[ci]
	kept := clip.Takes[:0:0]
	for _, t := range clip.Takes {
		if t != src {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		kept = nil
	}
	clip.Takes = kept
	return nil
}

func opSetGeneration(doc *Document, op Op) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	clip := &doc.Tracks[ti].Clips[ci]
	if v, present := op["generation"]; present && v == nil {
		clip.Generation = nil
		return nil
	}
	if clear, ok := opBool(op, "clear"); ok && clear {
		clip.Generation = nil
		return nil
	}
	source := op
	if m, ok := op["generation"].(map[string]any); ok {
		source = Op(m)
	}
	gen := map[string]any{}
	if s, ok := source["prompt"].(string); ok {
		gen["prompt"] = s
	}
	if s, ok := source["model"].(string); ok {
		gen["model"] = s
	}
	if v, present := source["params"]; present {
		if _, ok := v.(map[string]any); !ok {
			return errors.New("set_generation.params must be a JSON object")
		}
		gen["params"] = v
	}
	if v, present := source["references"]; present {
		items, ok := v.([]any)
		if !ok {
			return errors.New("set_generation.references must be an array of source paths")
		}
		refs := make([]any, 0, len(items))
		for _, item := range items {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				refs = append(refs, s)
			}
		}
		gen["references"] = refs
	}
	if len(gen) == 0 {
		return errors.New("set_generation needs prompt, model, params or references (or clear: true)")
	}
	clip.Generation = gen
	return nil
}

func opAddClipMarker(doc *Document, op Op) error {
	id := ""
	if s, ok := opString(op, "clipId"); ok {
		id = s
	} else {
		id = opID(op)
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	timeVal, ok := opFloat(op, "time")
	if !ok || timeVal < 0 {
		return errors.New("add_clip_marker needs time >= 0 (source seconds)")
	}
	marker := ClipMarker{Time: timeVal}
	if v, ok := opFloat(op, "duration"); ok {
		if v <= 0 {
			return errors.New("add_clip_marker.duration must be greater than 0 (source seconds)")
		}
		marker.Duration = v
	} else if _, present := op["duration"]; present && op["duration"] == nil {
		// explicit null: point marker
	}
	if name, ok := opString(op, "name"); ok {
		marker.Name = name
	}
	if comment, ok := op["comment"].(string); ok {
		marker.Comment = strings.TrimSpace(comment)
	}
	if color, ok := opString(op, "color"); ok {
		lower := strings.ToLower(color)
		if !clipMarkerColors[lower] {
			return fmt.Errorf("add_clip_marker.color must be one of: red, orange, yellow, green, cyan, blue, purple, pink, magenta, black, white")
		}
		marker.Color = lower
	}
	clip := &doc.Tracks[ti].Clips[ci]
	used := map[string]bool{}
	for _, m := range clip.Markers {
		used[m.ID] = true
	}
	marker.ID = nextID(used, "cm")
	clip.Markers = append(clip.Markers, marker)
	sort.SliceStable(clip.Markers, func(i, j int) bool { return clip.Markers[i].Time < clip.Markers[j].Time })
	return nil
}

func opUpdateClipMarker(doc *Document, op Op) error {
	id := ""
	if s, ok := opString(op, "clipId"); ok {
		id = s
	} else {
		id = opID(op)
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	markerID := ""
	for _, key := range []string{"markerId", "marker"} {
		if s, ok := opString(op, key); ok {
			markerID = s
			break
		}
	}
	if markerID == "" {
		return errors.New("update_clip_marker needs markerId")
	}
	clip := &doc.Tracks[ti].Clips[ci]
	idx := -1
	for i := range clip.Markers {
		if clip.Markers[i].ID == markerID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("no clip marker %s on clip %s", markerID, id)
	}
	m := &clip.Markers[idx]
	if v, ok := opFloat(op, "time"); ok {
		if v < 0 {
			return errors.New("update_clip_marker.time must be >= 0 (source seconds)")
		}
		m.Time = v
	}
	if v, present := op["duration"]; present {
		if v == nil {
			m.Duration = 0
		} else if f, ok := toNumber(v); ok && f > 0 {
			m.Duration = f
		} else {
			return errors.New("update_clip_marker.duration must be > 0 or null")
		}
	}
	if v, present := op["name"]; present {
		if v == nil {
			m.Name = ""
		} else if s, ok := v.(string); ok {
			m.Name = strings.TrimSpace(s)
		}
	}
	if v, present := op["comment"]; present {
		if v == nil {
			m.Comment = ""
		} else if s, ok := v.(string); ok {
			m.Comment = strings.TrimSpace(s)
		}
	}
	if v, present := op["color"]; present {
		if v == nil {
			m.Color = ""
		} else if s, ok := v.(string); ok {
			lower := strings.ToLower(s)
			if !clipMarkerColors[lower] {
				return errors.New("update_clip_marker.color is unknown")
			}
			m.Color = lower
		}
	}
	sort.SliceStable(clip.Markers, func(i, j int) bool { return clip.Markers[i].Time < clip.Markers[j].Time })
	return nil
}

func opRemoveClipMarker(doc *Document, op Op) error {
	id := ""
	if s, ok := opString(op, "clipId"); ok {
		id = s
	} else {
		id = opID(op)
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	markerID := ""
	for _, key := range []string{"markerId", "marker"} {
		if s, ok := opString(op, key); ok {
			markerID = s
			break
		}
	}
	if markerID == "" {
		return errors.New("remove_clip_marker needs markerId")
	}
	clip := &doc.Tracks[ti].Clips[ci]
	kept := clip.Markers[:0:0]
	found := false
	for _, m := range clip.Markers {
		if m.ID == markerID {
			found = true
			continue
		}
		kept = append(kept, m)
	}
	if !found {
		return fmt.Errorf("no clip marker %s on clip %s", markerID, id)
	}
	if len(kept) == 0 {
		kept = nil
	}
	clip.Markers = kept
	return nil
}

func copyAnyMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
