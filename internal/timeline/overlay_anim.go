package timeline

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
)

// Overlay animation helpers shared by TLML (parse/print), ops and check.
//
// An overlay animation is a map: {preset, inDuration?, outDuration?, delay?, easing?,
// distance?, loop?, loopPeriod?}. Any overlay kind (caption/text/media/motion/shape) may carry
// one; typewriter only reveals characters on text-like overlays and acts like fade elsewhere.
// Overlay keyframes are an optional ordered list of maps {at, x?, y?, scale?, rotate?, opacity?,
// easing?} keyed in local seconds from the overlay start.

var overlayAnimationEasingNames = []string{"linear", "ease-in", "ease-out", "ease-in-out", "back"}
var overlayAnimationLoopNames = []string{"none", "pulse", "float", "sway", "spin"}

func isOverlayAnimationEasing(v string) bool {
	for _, name := range overlayAnimationEasingNames {
		if v == name {
			return true
		}
	}
	return false
}

func isOverlayAnimationLoop(v string) bool {
	for _, name := range overlayAnimationLoopNames {
		if v == name {
			return true
		}
	}
	return false
}

// validateOverlayAnimation checks field types/ranges of an animation map; nil is valid.
func validateOverlayAnimation(m map[string]any) error {
	if m == nil {
		return nil
	}
	if preset, ok := m["preset"].(string); ok && preset != "" {
		if !isTextAnimationName(preset) {
			return fmt.Errorf("unknown animation %q", preset)
		}
	} else if _, exists := m["preset"]; exists {
		return fmt.Errorf("animation.preset must be a string")
	}
	for _, key := range []string{"inDuration", "outDuration", "delay"} {
		if v, exists := m[key]; exists {
			n, ok := toNumber(v)
			if !ok || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
				return fmt.Errorf("animation.%s must be a number >= 0", key)
			}
		}
	}
	if v, exists := m["distance"]; exists {
		n, ok := toNumber(v)
		if !ok || math.IsNaN(n) || n < 0 || n > 1 {
			return fmt.Errorf("animation.distance must be a number between 0 and 1")
		}
	}
	if v, exists := m["loopPeriod"]; exists {
		n, ok := toNumber(v)
		if !ok || math.IsNaN(n) || n <= 0 || n > 60 {
			return fmt.Errorf("animation.loopPeriod must be a number in (0, 60]")
		}
	}
	if v, exists := m["easing"]; exists {
		s, ok := v.(string)
		if !ok || !isOverlayAnimationEasing(s) {
			return fmt.Errorf("animation.easing must be one of %s", strings.Join(overlayAnimationEasingNames, ", "))
		}
	}
	if v, exists := m["loop"]; exists {
		s, ok := v.(string)
		if !ok || !isOverlayAnimationLoop(s) {
			return fmt.Errorf("animation.loop must be one of %s", strings.Join(overlayAnimationLoopNames, ", "))
		}
	}
	return nil
}

var overlayKeyframeFields = map[string]bool{
	"at": true, "x": true, "y": true, "scale": true, "rotate": true, "opacity": true, "easing": true,
}

// normalizeOverlayKeyframes validates keyframes and returns a copy sorted by `at`.
func normalizeOverlayKeyframes(raw []map[string]any) ([]map[string]any, error) {
	if len(raw) > 200 {
		return nil, fmt.Errorf("too many keyframes (%d > 200)", len(raw))
	}
	out := make([]map[string]any, 0, len(raw))
	for i, kf := range raw {
		if kf == nil {
			return nil, fmt.Errorf("keyframe %d must be an object", i+1)
		}
		for name := range kf {
			if !overlayKeyframeFields[name] {
				return nil, fmt.Errorf("keyframe %d: unknown field %q (allowed: at, x, y, scale, rotate, opacity, easing)", i+1, name)
			}
		}
		atRaw, ok := kf["at"]
		if !ok {
			return nil, fmt.Errorf("keyframe %d needs at (local seconds from the overlay start)", i+1)
		}
		at, ok := toNumber(atRaw)
		if !ok || math.IsNaN(at) || math.IsInf(at, 0) || at < 0 {
			return nil, fmt.Errorf("keyframe %d: at must be a number >= 0", i+1)
		}
		item := map[string]any{"at": at}
		for _, key := range []string{"x", "y", "rotate"} {
			if v, exists := kf[key]; exists {
				n, ok := toNumber(v)
				if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
					return nil, fmt.Errorf("keyframe %d: %s must be a finite number", i+1, key)
				}
				if key == "rotate" && (n < -3600 || n > 3600) {
					return nil, fmt.Errorf("keyframe %d: rotate must be between -3600 and 3600", i+1)
				}
				item[key] = n
			}
		}
		if v, exists := kf["scale"]; exists {
			n, ok := toNumber(v)
			if !ok || math.IsNaN(n) || n < 0 || n > 20 {
				return nil, fmt.Errorf("keyframe %d: scale must be a number between 0 and 20", i+1)
			}
			item["scale"] = n
		}
		if v, exists := kf["opacity"]; exists {
			n, ok := toNumber(v)
			if !ok || math.IsNaN(n) || n < 0 || n > 1 {
				return nil, fmt.Errorf("keyframe %d: opacity must be a number between 0 and 1", i+1)
			}
			item["opacity"] = n
		}
		if v, exists := kf["easing"]; exists {
			s, ok := v.(string)
			if !ok || !isOverlayAnimationEasing(s) {
				return nil, fmt.Errorf("keyframe %d: easing must be one of %s", i+1, strings.Join(overlayAnimationEasingNames, ", "))
			}
			item["easing"] = s
		}
		out = append(out, item)
	}
	sort.SliceStable(out, func(i, j int) bool { return toFloat(out[i]["at"]) < toFloat(out[j]["at"]) })
	return out, nil
}

// parseOverlayAnimationAttrs reads animation* attributes from one overlay element.
// Returns nil when none are present; a preset defaults to fade when only tuning attrs are set.
func parseOverlayAnimationAttrs(attrs map[string]string, fps float64) (map[string]any, error) {
	anim := map[string]any{}
	if v := strings.TrimSpace(attrs["animation"]); v != "" {
		if !isTextAnimationName(v) {
			return nil, fmt.Errorf("unknown animation %q", v)
		}
		anim["preset"] = v
	}
	for attr, key := range map[string]string{"animation-in": "inDuration", "animation-out": "outDuration"} {
		if v := strings.TrimSpace(attrs[attr]); v != "" {
			t, err := parseTimeValue(v, fps)
			if err != nil || t < 0 {
				return nil, fmt.Errorf("%s: %q is invalid", attr, v)
			}
			anim[key] = t
		}
	}
	if v := strings.TrimSpace(attrs["animation-delay"]); v != "" {
		t, err := parseTimeValue(v, fps)
		if err != nil || t < 0 {
			return nil, fmt.Errorf("animation-delay: %q is invalid", v)
		}
		anim["delay"] = t
	}
	if v := strings.TrimSpace(attrs["animation-distance"]); v != "" {
		n, err := parseNumberValue(v)
		if err != nil || n < 0 || n > 1 {
			return nil, fmt.Errorf("animation-distance: %q is invalid (0..1)", v)
		}
		anim["distance"] = n
	}
	if v := strings.TrimSpace(attrs["animation-easing"]); v != "" {
		if !isOverlayAnimationEasing(v) {
			return nil, fmt.Errorf("animation-easing: %q is not %s", v, strings.Join(overlayAnimationEasingNames, ", "))
		}
		anim["easing"] = v
	}
	if v := strings.TrimSpace(attrs["animation-loop"]); v != "" {
		if !isOverlayAnimationLoop(v) {
			return nil, fmt.Errorf("animation-loop: %q is not %s", v, strings.Join(overlayAnimationLoopNames, ", "))
		}
		anim["loop"] = v
	}
	if v := strings.TrimSpace(attrs["animation-loop-period"]); v != "" {
		t, err := parseTimeValue(v, fps)
		if err != nil || t <= 0 || t > 60 {
			return nil, fmt.Errorf("animation-loop-period: %q is invalid (0 < period <= 60s)", v)
		}
		anim["loopPeriod"] = t
	}
	if len(anim) == 0 {
		return nil, nil
	}
	if _, has := anim["preset"]; !has {
		anim["preset"] = "fade"
	}
	if err := validateOverlayAnimation(anim); err != nil {
		return nil, err
	}
	return anim, nil
}

// parseOverlayAnimationInto reads animation* and keyframes attributes into an overlay.
func (p *tlmlParser) parseOverlayAnimationInto(node *tnode, ov *Overlay) error {
	fps := p.doc.FPS
	if anim, err := parseOverlayAnimationAttrs(node.attrs, fps); err != nil {
		return fmt.Errorf("%s: %w", node.name, err)
	} else if anim != nil {
		ov.Animation = anim
	}
	if raw, ok := node.attrs["keyframes"]; ok && strings.TrimSpace(raw) != "" {
		kfs, err := parseOverlayKeyframesAttr(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", node.name, err)
		}
		ov.Keyframes = kfs
	}
	return nil
}

// parseOverlayKeyframesAttr reads the `keyframes` TLML/JSON attribute (a JSON array of objects).
func parseOverlayKeyframesAttr(raw string) ([]map[string]any, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var items []map[string]any
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, fmt.Errorf("keyframes must be a JSON array of objects: %w", err)
	}
	return normalizeOverlayKeyframes(items)
}

// keyframesFromValue reads keyframes from an op value ([]any of objects or []map[string]any).
func keyframesFromValue(raw any) ([]map[string]any, error) {
	if raw == nil {
		return nil, nil
	}
	switch list := raw.(type) {
	case []map[string]any:
		return normalizeOverlayKeyframes(list)
	case []any:
		items := make([]map[string]any, 0, len(list))
		for i, entry := range list {
			item, ok := entry.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("keyframe %d must be an object", i+1)
			}
			items = append(items, item)
		}
		return normalizeOverlayKeyframes(items)
	default:
		return nil, fmt.Errorf("keyframes must be an array of objects")
	}
}

// overlayAnimationAttrPairs renders animation fields as TLML attribute pairs.
func overlayAnimationAttrPairs(ov Overlay) [][2]string {
	if len(ov.Animation) == 0 {
		return nil
	}
	var out [][2]string
	add := func(name, value string) { out = append(out, [2]string{name, value}) }
	if preset, _ := ov.Animation["preset"].(string); preset != "" {
		add("animation", preset)
	}
	if v, ok := ov.Animation["inDuration"]; ok {
		add("animation-in", formatTimeValue(toFloat(v)))
	}
	if v, ok := ov.Animation["outDuration"]; ok {
		add("animation-out", formatTimeValue(toFloat(v)))
	}
	if v, ok := ov.Animation["delay"]; ok && toFloat(v) > 0 {
		add("animation-delay", formatTimeValue(toFloat(v)))
	}
	if v, ok := ov.Animation["distance"]; ok {
		add("animation-distance", trimFloat(toFloat(v)))
	}
	if e, ok := ov.Animation["easing"].(string); ok && e != "" {
		add("animation-easing", e)
	}
	if l, ok := ov.Animation["loop"].(string); ok && l != "" {
		add("animation-loop", l)
	}
	if v, ok := ov.Animation["loopPeriod"]; ok {
		add("animation-loop-period", formatTimeValue(toFloat(v)))
	}
	return out
}

// overlayKeyframesAttr renders keyframes as a compact JSON attribute value.
func overlayKeyframesAttr(ov Overlay) (string, bool) {
	if len(ov.Keyframes) == 0 {
		return "", false
	}
	data, err := json.Marshal(ov.Keyframes)
	if err != nil {
		return "", false
	}
	return string(data), true
}

// overlayAnimationProblem checks a stored overlay animation map; "" means valid.
func overlayAnimationProblem(m map[string]any) string {
	if err := validateOverlayAnimation(m); err != nil {
		return err.Error()
	}
	return ""
}

// overlayKeyframesProblem checks stored overlay keyframes (re-validating hand-edited JSON); "" means valid.
func overlayKeyframesProblem(kfs []map[string]any) string {
	if len(kfs) == 0 {
		return ""
	}
	if _, err := normalizeOverlayKeyframes(kfs); err != nil {
		return err.Error()
	}
	return ""
}
