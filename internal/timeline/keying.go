package timeline

import (
	"regexp"
	"strings"
)

// Chroma key defaults — kept in step with the browser timeline's `timeline/keying.ts`.
const (
	chromaKeyDefaultColor      = "#00ff00"
	chromaKeyDefaultSimilarity = 0.25
	chromaKeyDefaultSoftness   = 0.1
	chromaKeyDefaultSpill      = 0.5
)

var hexColorPattern = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// normalizeHexColor canonicalises `#rgb` / `#rrggbb` to lowercase `#rrggbb`; "" when not a colour.
func normalizeHexColor(raw string) string {
	m := hexColorPattern.FindStringSubmatch(strings.TrimSpace(raw))
	if m == nil {
		return ""
	}
	hex := strings.ToLower(m[1])
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	return "#" + hex
}

// normalizeChromaKey fills the defaults and clamps the numbers; nil when there is no usable
// screen colour. Mirrors normalizeChromaKey (a hand-edited doc keeps only usable keys).
func normalizeChromaKey(raw any) map[string]any {
	km, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	color, _ := km["color"].(string)
	color = normalizeHexColor(color)
	if color == "" {
		return nil
	}
	return map[string]any{
		"color":      color,
		"similarity": clampF(floatOr(km["similarity"], chromaKeyDefaultSimilarity), 0, 1),
		"softness":   clampF(floatOr(km["softness"], chromaKeyDefaultSoftness), 0, 1),
		"spill":      clampF(floatOr(km["spill"], chromaKeyDefaultSpill), 0, 1),
	}
}

func chromaKeyDefault(field string) float64 {
	switch field {
	case "similarity":
		return chromaKeyDefaultSimilarity
	case "softness":
		return chromaKeyDefaultSoftness
	default:
		return chromaKeyDefaultSpill
	}
}

// Sticker outline defaults — kept in step with the browser timeline's `timeline/outline.ts`.
const (
	outlineDefaultColor = "#ffffff"
	outlineDefaultWidth = 4.0
	outlineMaxWidth     = 200.0
)

// normalizeOutline fills the defaults and clamps the width; nil when there is no usable stroke.
// Mirrors normalizeOutline.
func normalizeOutline(raw any) map[string]any {
	om, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	color := outlineDefaultColor
	if rawColor, ok := om["color"]; ok && rawColor != nil {
		s, _ := rawColor.(string)
		color = normalizeHexColor(s)
		if color == "" {
			return nil
		}
	}
	width := clampF(floatOr(om["width"], outlineDefaultWidth), 0, outlineMaxWidth)
	if width <= 0 {
		return nil
	}
	return map[string]any{"color": color, "width": width}
}
