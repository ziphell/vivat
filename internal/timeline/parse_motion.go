package timeline

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

func (p *tlmlParser) overlayID(node *tnode, ov *Overlay) error {
	if v, ok := node.attrs["id"]; ok && strings.TrimSpace(v) != "" {
		ov.ID = strings.TrimSpace(v)
		if err := p.claim(ov.ID, "overlay"); err != nil {
			return err
		}
		return nil
	}
	for {
		p.autoOv++
		id := fmt.Sprintf("ov-%d", p.autoOv)
		if !p.used[id] {
			p.used[id] = true
			ov.ID = id
			return nil
		}
	}
}

func (p *tlmlParser) overlayTiming(node *tnode, ov *Overlay) error {
	fps := p.doc.FPS
	if v, ok := node.attrs["at"]; ok && strings.TrimSpace(v) != "" {
		t, err := parseTimeValue(v, fps)
		if err != nil {
			return fmt.Errorf("%s at: %w", node.name, err)
		}
		if t < 0 {
			return fmt.Errorf("%s at cannot be negative", node.name)
		}
		ov.At = t
	}
	if v, ok := node.attrs["for"]; ok && strings.TrimSpace(v) != "" {
		t, err := parseTimeValue(v, fps)
		if err != nil {
			return fmt.Errorf("%s for: %w", node.name, err)
		}
		if t <= 0 {
			return fmt.Errorf("%s for must be > 0", node.name)
		}
		ov.For = t
	} else {
		return fmt.Errorf("<%s> requires a for attribute", node.name)
	}
	if v, ok := node.attrs["in"]; ok && strings.TrimSpace(v) != "" {
		t, err := parseTimeValue(v, fps)
		if err != nil || t < 0 {
			return fmt.Errorf("%s in: %q is invalid", node.name, v)
		}
		ov.In = t
	}
	if v, ok := node.attrs["opacity"]; ok && strings.TrimSpace(v) != "" {
		r, err := parseRatioValue(v)
		if err != nil || r < 0 || r > 1 {
			return fmt.Errorf("%s opacity: %q is invalid", node.name, v)
		}
		ov.Opacity = &r
	}
	if v, ok := node.attrs["blend"]; ok && strings.TrimSpace(v) != "" {
		mode := strings.TrimSpace(v)
		if !blendModes[mode] {
			return fmt.Errorf("unknown blend mode %q on <%s>", mode, node.name)
		}
		ov.BlendMode = mode
	}
	return nil
}

// parseMotionNode parses <motion component="…" at for [version in x y w h opacity blend seed]>
// with optional <param name value/> children.
func (p *tlmlParser) parseMotionNode(node *tnode) (Overlay, error) {
	ov := Overlay{Kind: "motion"}
	if err := p.overlayID(node, &ov); err != nil {
		return ov, err
	}
	component := strings.TrimSpace(node.attrs["component"])
	if component == "" {
		return ov, fmt.Errorf("<motion> needs component=\"…\" (the template id)")
	}
	ov.ComponentID = component
	if err := p.overlayTiming(node, &ov); err != nil {
		return ov, err
	}
	if err := p.parseOverlayAnimationInto(node, &ov); err != nil {
		return ov, err
	}
	if v, ok := node.attrs["version"]; ok && strings.TrimSpace(v) != "" {
		n, err := parseNumberValue(v)
		if err != nil || n < 1 || n != math.Trunc(n) {
			return ov, fmt.Errorf("version=%q must be a positive integer", v)
		}
		ov.ComponentVersion = int(n)
	}
	if v, ok := node.attrs["seed"]; ok && strings.TrimSpace(v) != "" {
		n, err := parseNumberValue(v)
		if err != nil {
			return ov, fmt.Errorf("seed=%q must be a number", v)
		}
		ov.Seed = &n
	}
	box := &Box{X: 0, Y: 0, W: 1, H: 1}
	hasBox := false
	for attr, key := range map[string]*float64{"x": &box.X, "y": &box.Y, "w": &box.W, "h": &box.H} {
		if v, ok := node.attrs[attr]; ok && strings.TrimSpace(v) != "" {
			r, err := parseRatioValue(v)
			if err != nil {
				return ov, fmt.Errorf("%s %s: %w", node.name, attr, err)
			}
			if (attr == "w" || attr == "h") && r <= 0 {
				return ov, fmt.Errorf("%s %s must be > 0", node.name, attr)
			}
			*key = r
			hasBox = true
		}
	}
	if hasBox {
		ov.Box = box
	}
	params := map[string]any{}
	for _, child := range node.children {
		if child.name != "param" {
			return ov, fmt.Errorf("<%s> cannot sit inside <motion> — only <param> children are allowed", child.name)
		}
		name := strings.TrimSpace(child.attrs["name"])
		if name == "" {
			return ov, fmt.Errorf("<param> requires a name")
		}
		if _, dup := params[name]; dup {
			return ov, fmt.Errorf("parameter %q appears more than once on <motion>", name)
		}
		value := child.attrs["value"]
		params[name] = value
	}
	if len(params) > 0 {
		ov.Params = params
	}
	for name := range node.attrs {
		switch name {
		case "id", "component", "version", "at", "for", "in", "x", "y", "w", "h", "opacity", "blend", "seed",
			"animation", "animation-in", "animation-out", "animation-delay", "animation-distance", "animation-easing", "animation-loop", "animation-loop-period", "keyframes":
		default:
			return ov, fmt.Errorf("unknown attribute %q on <%s>", name, node.name)
		}
	}
	return ov, nil
}

// parseShapeNode parses <shape at for x y w h shape fill gradient stroke radius rotate opacity blend/>.
func (p *tlmlParser) parseShapeNode(node *tnode) (Overlay, error) {
	ov := Overlay{Kind: "shape"}
	if err := p.overlayID(node, &ov); err != nil {
		return ov, err
	}
	if err := p.overlayTiming(node, &ov); err != nil {
		return ov, err
	}
	if err := p.parseOverlayAnimationInto(node, &ov); err != nil {
		return ov, err
	}
	box := &Box{X: 0, Y: 0, W: 1, H: 1}
	hasBox := false
	for attr, key := range map[string]*float64{"x": &box.X, "y": &box.Y, "w": &box.W, "h": &box.H} {
		if v, ok := node.attrs[attr]; ok && strings.TrimSpace(v) != "" {
			r, err := parseRatioValue(v)
			if err != nil {
				return ov, fmt.Errorf("%s %s: %w", node.name, attr, err)
			}
			*key = r
			hasBox = true
		}
	}
	if hasBox {
		ov.Box = box
	} else {
		ov.Box = &Box{X: 0.1, Y: 0.3, W: 0.8, H: 0.4}
	}
	shape := strings.TrimSpace(node.attrs["shape"])
	if shape == "" {
		shape = "rect"
	}
	switch shape {
	case "rect", "ellipse", "line", "arrow":
		ov.Shape = shape
	default:
		return ov, fmt.Errorf("shape=%q must be rect, ellipse, line or arrow", shape)
	}
	if v := strings.TrimSpace(node.attrs["fill"]); v != "" {
		ov.Fill = v
	}
	if v, ok := node.attrs["gradient"]; ok && strings.TrimSpace(v) != "" {
		g, err := parseLinearGradient(v)
		if err != nil {
			return ov, fmt.Errorf("%s gradient: %w", node.name, err)
		}
		ov.Gradient = g
	}
	if v, ok := node.attrs["stroke"]; ok && strings.TrimSpace(v) != "" {
		st, err := parseShapeStroke(v)
		if err != nil {
			return ov, fmt.Errorf("%s stroke: %w", node.name, err)
		}
		ov.Stroke = st
	}
	if v, ok := node.attrs["radius"]; ok && strings.TrimSpace(v) != "" {
		n, err := parseNumberValue(v)
		if err != nil || n < 0 || n > 0.5 {
			return ov, fmt.Errorf("%s radius: %q is invalid (0..0.5)", node.name, v)
		}
		ov.Radius = &n
	}
	if v, ok := node.attrs["rotate"]; ok && strings.TrimSpace(v) != "" {
		raw := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(v)), "deg")
		n, err := parseNumberValue(raw)
		if err != nil || n < -360 || n > 360 {
			return ov, fmt.Errorf("%s rotate: %q is invalid (-360..360)", node.name, v)
		}
		ov.Rotate = &n
	}
	for name := range node.attrs {
		switch name {
		case "id", "at", "for", "x", "y", "w", "h", "shape", "fill", "gradient", "stroke", "radius", "rotate", "opacity", "blend",
			"animation", "animation-in", "animation-out", "animation-delay", "animation-distance", "animation-easing", "animation-loop", "animation-loop-period", "keyframes":
		default:
			return ov, fmt.Errorf("unknown attribute %q on <%s>", name, node.name)
		}
	}
	if len(node.children) > 0 {
		return ov, fmt.Errorf("<shape> has no child elements")
	}
	return ov, nil
}

func printMotionOverlay(ov Overlay) string {
	attrs := []string{}
	push := func(name, value string) { attrs = append(attrs, fmt.Sprintf("%s=\"%s\"", name, escapeAttr(value))) }
	if ov.ID != "" {
		push("id", ov.ID)
	}
	push("component", ov.ComponentID)
	if ov.ComponentVersion > 0 {
		push("version", fmt.Sprint(ov.ComponentVersion))
	}
	push("at", formatTimeValue(ov.At))
	push("for", formatTimeValue(ov.For))
	if ov.In > 0 {
		push("in", formatTimeValue(ov.In))
	}
	if ov.Box != nil {
		push("x", trimFloat(ov.Box.X))
		push("y", trimFloat(ov.Box.Y))
		push("w", trimFloat(ov.Box.W))
		push("h", trimFloat(ov.Box.H))
	}
	if ov.Opacity != nil {
		push("opacity", trimFloat(*ov.Opacity))
	}
	if ov.BlendMode != "" {
		push("blend", ov.BlendMode)
	}
	if ov.Seed != nil {
		push("seed", trimFloat(*ov.Seed))
	}
	for _, pair := range overlayAnimationAttrPairs(ov) {
		push(pair[0], pair[1])
	}
	if raw, ok := overlayKeyframesAttr(ov); ok {
		push("keyframes", raw)
	}
	open := "<motion " + strings.Join(attrs, " ")
	if len(ov.Params) == 0 {
		return open + "/>"
	}
	keys := make([]string, 0, len(ov.Params))
	for k := range ov.Params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	lines := []string{open + ">"}
	for _, k := range keys {
		lines = append(lines, fmt.Sprintf("  <param name=\"%s\" value=\"%s\"/>", escapeAttr(k), escapeAttr(motionParamText(ov.Params[k]))))
	}
	lines = append(lines, "</motion>")
	return strings.Join(lines, "\n")
}

func printShapeOverlay(ov Overlay) string {
	attrs := []string{}
	push := func(name, value string) { attrs = append(attrs, fmt.Sprintf("%s=\"%s\"", name, escapeAttr(value))) }
	if ov.ID != "" {
		push("id", ov.ID)
	}
	push("at", formatTimeValue(ov.At))
	push("for", formatTimeValue(ov.For))
	box := ov.Box
	if box == nil {
		box = &Box{X: 0.1, Y: 0.3, W: 0.8, H: 0.4}
	}
	push("x", trimFloat(box.X))
	push("y", trimFloat(box.Y))
	push("w", trimFloat(box.W))
	push("h", trimFloat(box.H))
	if ov.Shape != "" && ov.Shape != "rect" {
		push("shape", ov.Shape)
	}
	if ov.Fill != "" {
		push("fill", ov.Fill)
	}
	if ov.Gradient != nil {
		push("gradient", formatLinearGradient(ov.Gradient))
	}
	if ov.Stroke != nil {
		push("stroke", formatShapeStroke(ov.Stroke))
	}
	if ov.Radius != nil {
		push("radius", trimFloat(*ov.Radius))
	}
	if ov.Rotate != nil {
		push("rotate", trimFloat(*ov.Rotate)+"deg")
	}
	if ov.Opacity != nil {
		push("opacity", trimFloat(*ov.Opacity))
	}
	if ov.BlendMode != "" {
		push("blend", ov.BlendMode)
	}
	for _, pair := range overlayAnimationAttrPairs(ov) {
		push(pair[0], pair[1])
	}
	if raw, ok := overlayKeyframesAttr(ov); ok {
		push("keyframes", raw)
	}
	return "<shape " + strings.Join(attrs, " ") + "/>"
}

// motionParamText renders a motion parameter value the way <param value> carries it.
func motionParamText(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		return trimFloat(v)
	case float32:
		return trimFloat(float64(v))
	case int:
		return fmt.Sprint(v)
	case []string:
		parts := make([]string, len(v))
		for i, s := range v {
			parts[i] = fmt.Sprintf("%q", s)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case []any:
		parts := make([]string, len(v))
		for i, s := range v {
			parts[i] = fmt.Sprintf("%q", fmt.Sprint(s))
		}
		return "[" + strings.Join(parts, ",") + "]"
	default:
		return fmt.Sprint(v)
	}
}
