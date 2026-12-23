package timeline

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// parseLinearGradient parses the CSS-shaped linear-gradient(180deg, #a, #b 30%)
// attribute into {angle?, colors[], stops?}.
func parseLinearGradient(raw string) (map[string]any, error) {
	text := strings.TrimSpace(raw)
	lower := strings.ToLower(text)
	if !strings.HasPrefix(lower, "linear-gradient(") || !strings.HasSuffix(text, ")") {
		return nil, fmt.Errorf("%q is not a linear gradient", raw)
	}
	inner := text[len("linear-gradient(") : len(text)-1]
	parts := splitTopLevelCommas(inner)
	angle := 0.0
	hasAngle := false
	first := 0
	if len(parts) > 0 {
		if m := regexp.MustCompile(`^(-?\d+(?:\.\d+)?)deg$`).FindStringSubmatch(strings.TrimSpace(parts[0])); m != nil {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil {
				angle = v
				hasAngle = true
				first = 1
			}
		}
	}
	stopRe := regexp.MustCompile(`^(.*?)\s+(-?\d+(?:\.\d+)?)%$`)
	colors := make([]string, 0, len(parts))
	stops := make([]float64, 0, len(parts))
	hasStops := false
	explicit := make([]bool, 0, len(parts))
	for _, part := range parts[first:] {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if m := stopRe.FindStringSubmatch(part); m != nil && strings.TrimSpace(m[1]) != "" {
			pct, _ := strconv.ParseFloat(m[2], 64)
			colors = append(colors, strings.TrimSpace(m[1]))
			stops = append(stops, math.Min(1, math.Max(0, pct/100)))
			explicit = append(explicit, true)
			hasStops = true
		} else {
			colors = append(colors, part)
			stops = append(stops, 0)
			explicit = append(explicit, false)
		}
	}
	if len(colors) < 2 {
		return nil, fmt.Errorf("%q is not a linear gradient", raw)
	}
	if len(colors) > 8 {
		colors = colors[:8]
		stops = stops[:8]
		explicit = explicit[:8]
	}
	out := map[string]any{"colors": colors}
	if hasAngle {
		out["angle"] = angle
	}
	if hasStops {
		// Fill missing offsets by even spacing fallbacks (a 0 stands in for unset).
		filled := make([]float64, len(stops))
		for i := range stops {
			if explicit[i] {
				filled[i] = stops[i]
			} else {
				filled[i] = float64(i) / float64(len(stops)-1)
			}
		}
		out["stops"] = filled
	}
	return out, nil
}

// gradientValue accepts a gradient stored either as its CSS linear-gradient
// string or as its {angle?, colors[], stops?} object and returns the object.
func gradientValue(v any) (map[string]any, error) {
	switch g := v.(type) {
	case string:
		parsed, err := parseLinearGradient(g)
		if err != nil {
			return nil, err
		}
		return parsed, nil
	case map[string]any:
		if err := validateGradientObject(g); err != nil {
			return nil, err
		}
		return g, nil
	default:
		return nil, fmt.Errorf("gradient must be a linear-gradient(...) string or a {colors:[...]} object")
	}
}

func validateGradientObject(g map[string]any) error {
	colors, ok := g["colors"]
	if !ok {
		return fmt.Errorf("gradient needs colors")
	}
	n := 0
	switch list := colors.(type) {
	case []string:
		n = len(list)
	case []any:
		n = len(list)
	default:
		return fmt.Errorf("gradient colors must be a list of colours")
	}
	if n < 2 {
		return fmt.Errorf("gradient needs at least two colours")
	}
	return nil
}

// normalizeStyleGradients turns style.gradient / style.backgroundGradient into
// the {angle?, colors[], stops?} object the painters expect (a CSS string is
// parsed in place; an invalid value is an error).
func normalizeStyleGradients(style map[string]any) error {
	if style == nil {
		return nil
	}
	for _, key := range []string{"gradient", "backgroundGradient"} {
		raw, ok := style[key]
		if !ok || raw == nil {
			continue
		}
		g, err := gradientValue(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if _, isString := raw.(string); isString {
			style[key] = g
		}
	}
	return nil
}

// styleGradientProblem reports the first invalid style gradient without
// modifying the style map (used by timeline check).
func styleGradientProblem(style map[string]any) error {
	if style == nil {
		return nil
	}
	for _, key := range []string{"gradient", "backgroundGradient"} {
		raw, ok := style[key]
		if !ok || raw == nil {
			continue
		}
		if _, err := gradientValue(raw); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
	}
	return nil
}

func splitTopLevelCommas(s string) []string {
	out := make([]string, 0)
	depth := 0
	start := 0
	for i, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, s[start:])
	return out
}

// formatLinearGradient renders a gradient back to its CSS-shaped attribute.
func formatLinearGradient(g map[string]any) string {
	angle := 180.0
	if v, ok := toNumber(g["angle"]); ok {
		angle = v
	}
	colors := make([]string, 0)
	switch list := g["colors"].(type) {
	case []string:
		colors = append(colors, list...)
	case []any:
		for _, c := range list {
			colors = append(colors, fmt.Sprint(c))
		}
	}
	stops, _ := g["stops"].([]float64)
	if len(stops) == 0 {
		if raw, ok := g["stops"].([]any); ok {
			for _, v := range raw {
				stops = append(stops, toFloat(v))
			}
		}
	}
	parts := make([]string, 0, len(colors))
	for i, c := range colors {
		if i < len(stops) {
			parts = append(parts, fmt.Sprintf("%s %s%%", c, trimFloat(math.Round(stops[i]*1000)/10)))
		} else {
			parts = append(parts, c)
		}
	}
	return fmt.Sprintf("linear-gradient(%sdeg, %s)", trimFloat(angle), strings.Join(parts, ", "))
}

var shapeStrokeRe = regexp.MustCompile(`^\s*(\d+(?:\.\d+)?)(?:px)?\s+(.+)$`)

// parseShapeStroke parses a "<width>px <colour>" stroke attribute.
func parseShapeStroke(raw string) (map[string]any, error) {
	m := shapeStrokeRe.FindStringSubmatch(raw)
	if m == nil {
		return nil, fmt.Errorf("%q must be \"<width>px <colour>\"", raw)
	}
	width, _ := strconv.ParseFloat(m[1], 64)
	color := strings.TrimSpace(m[2])
	if width <= 0 || color == "" {
		return nil, fmt.Errorf("%q must be \"<width>px <colour>\"", raw)
	}
	return map[string]any{"width": width, "color": color}, nil
}

func formatShapeStroke(stroke map[string]any) string {
	return trimFloat(toFloat(stroke["width"])) + "px " + fmt.Sprint(stroke["color"])
}
