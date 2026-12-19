package timeline

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// DefaultSourceFile is the timeline source file name (Craft's timeline-source@1).
const DefaultSourceFile = "index.tlml.html"

// Document fields continue in timeline.go; TLML parsing/writing lives here.
//
// The TLML grammar follows Craft's timeline-source@1 for the parts vivat
// supports: <timeline>, <track>, <clip> (+ <keyframe>), <cue>, <title>, <media>.
// Elements and attributes outside this subset are reported as warnings (known
// Craft constructs) or errors (unknown names).

type tnode struct {
	name     string
	attrs    map[string]string
	text     string
	children []*tnode
}

func extractTLMLSource(html string) (string, error) {
	trimmed := strings.TrimSpace(html)
	if strings.HasPrefix(trimmed, "<timeline") {
		return trimmed, nil
	}
	i := strings.Index(html, "text/tlml")
	if i < 0 {
		return "", errors.New("no <script type=\"text/tlml\"> block found (expected a timeline source like index.tlml.html)")
	}
	open := strings.Index(html[i:], ">")
	if open < 0 {
		return "", errors.New("malformed <script> tag in timeline source")
	}
	start := i + open + 1
	endRel := strings.Index(html[start:], "</script>")
	if endRel < 0 {
		return "", errors.New("unterminated TLML <script> block")
	}
	return strings.TrimSpace(html[start : start+endRel]), nil
}

func parseTLMLTree(src string) (*tnode, error) {
	dec := xml.NewDecoder(strings.NewReader(src))
	var stack []*tnode
	var root *tnode
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("TLML parse error: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &tnode{name: t.Name.Local, attrs: make(map[string]string, len(t.Attr))}
			for _, a := range t.Attr {
				n.attrs[a.Name.Local] = a.Value
			}
			if len(stack) == 0 {
				root = n
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, errors.New("TLML has an unbalanced closing tag")
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text += string(t)
			}
		}
	}
	if root == nil {
		return nil, errors.New("TLML source is empty")
	}
	if root.name != "timeline" {
		return nil, fmt.Errorf("TLML root element must be <timeline>, got <%s>", root.name)
	}
	return root, nil
}

var styleAttrMap = map[string]string{
	"font-family":      "fontFamily",
	"font-size":        "fontSize",
	"font-weight":      "fontWeight",
	"letter-spacing":   "letterSpacing",
	"color":            "color",
	"align":            "align",
	"bold":             "bold",
	"italic":           "italic",
	"stroke-color":     "strokeColor",
	"stroke-width":     "strokeWidth",
	"background-color": "backgroundColor",
	"shadow-color":     "shadowColor",
	"shadow-blur":      "shadowBlur",
	"line-height":      "lineHeight",
	"typesetting":      "typesetting",
}

func isStyleAttr(name string) bool {
	_, ok := styleAttrMap[name]
	return ok
}

// ParseTLML parses a timeline source document (index.tlml.html or raw TLML).
func ParseTLML(html string) (*Document, []string, error) {
	src, err := extractTLMLSource(html)
	if err != nil {
		return nil, nil, err
	}
	root, err := parseTLMLTree(src)
	if err != nil {
		return nil, nil, err
	}
	doc := &Document{FPS: 30}
	var warnings []string
	warn := func(format string, args ...any) {
		warnings = append(warnings, fmt.Sprintf(format, args...))
	}

	for name, value := range root.attrs {
		switch name {
		case "width", "height":
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil {
				return nil, nil, fmt.Errorf("timeline %s: %q is not a number", name, value)
			}
			if name == "width" {
				doc.Width = n
			} else {
				doc.Height = n
			}
		case "fps":
			n, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil || n <= 0 {
				return nil, nil, fmt.Errorf("timeline fps: %q is not a number", value)
			}
			doc.FPS = n
		case "revision":
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil {
				return nil, nil, fmt.Errorf("timeline revision: %q is not a number", value)
			}
			doc.Revision = n
		case "cover":
			warn("timeline: cover is ignored by vivat")
		default:
			return nil, nil, fmt.Errorf("unknown attribute %q on <timeline>", name)
		}
	}
	if doc.Width <= 0 || doc.Height <= 0 {
		return nil, nil, errors.New("timeline requires width and height")
	}

	for _, child := range root.children {
		switch child.name {
		case "track":
			track, err := parseTrackNode(child, doc.FPS, warn)
			if err != nil {
				return nil, nil, err
			}
			doc.Tracks = append(doc.Tracks, track)
		case "marker", "mask":
			warn("timeline: <%s> is ignored by vivat", child.name)
		default:
			return nil, nil, fmt.Errorf("unknown element <%s> under <timeline>", child.name)
		}
	}
	return doc, warnings, nil
}

var knownTrackAttrs = map[string]bool{"kind": true, "id": true, "name": true, "lang": true, "muted": true, "solo": true, "locked": true, "hidden": true}

func parseTrackNode(node *tnode, fps float64, warn func(string, ...any)) (Track, error) {
	track := Track{}
	kind := strings.TrimSpace(node.attrs["kind"])
	switch kind {
	case "video", "audio", "caption", "text", "graphics":
		track.Kind = kind
	case "":
		return track, errors.New("<track> requires a kind attribute")
	default:
		return track, fmt.Errorf("unknown track kind %q", kind)
	}
	lastEnd := 0.0
	for name, value := range node.attrs {
		if name == "kind" {
			continue
		}
		if knownTrackAttrs[name] || isStyleAttr(name) {
			switch name {
			case "hidden":
				track.Hidden = parseBoolAttr(value)
			case "name":
				track.Name = value
			default:
				if !isStyleAttr(name) {
					warn("track: attribute %q is ignored", name)
				}
			}
			continue
		}
		return track, fmt.Errorf("unknown attribute %q on <track>", name)
	}
	for _, child := range node.children {
		switch child.name {
		case "clip":
			if kind != "video" && kind != "audio" {
				return track, fmt.Errorf("<clip> is only allowed on video/audio tracks, not %q", kind)
			}
			clip, err := parseClipNode(child, fps, lastEnd, len(track.Clips), warn)
			if err != nil {
				return track, err
			}
			track.Clips = append(track.Clips, clip)
			if end := clip.At + clip.For; end > lastEnd {
				lastEnd = end
			}
		case "cue":
			if kind != "caption" {
				return track, fmt.Errorf("<cue> is only allowed on caption tracks, not %q", kind)
			}
			ov, err := parseOverlayNode(child, "caption", warn)
			if err != nil {
				return track, err
			}
			track.Overlays = append(track.Overlays, ov)
		case "title":
			if kind != "text" {
				return track, fmt.Errorf("<title> is only allowed on text tracks, not %q", kind)
			}
			ov, err := parseOverlayNode(child, "text", warn)
			if err != nil {
				return track, err
			}
			track.Overlays = append(track.Overlays, ov)
		case "media":
			if kind != "graphics" {
				return track, fmt.Errorf("<media> is only allowed on graphics tracks, not %q", kind)
			}
			ov, err := parseOverlayNode(child, "media", warn)
			if err != nil {
				return track, err
			}
			track.Overlays = append(track.Overlays, ov)
		default:
			return track, fmt.Errorf("unknown element <%s> under <track>", child.name)
		}
	}
	return track, nil
}

func parseClipNode(node *tnode, fps float64, lastEnd float64, index int, warn func(string, ...any)) (Clip, error) {
	clip := Clip{}
	src := strings.TrimSpace(node.attrs["src"])
	if src == "" {
		return clip, errors.New("<clip> requires a src attribute")
	}
	clip.Src = src
	if v, ok := node.attrs["id"]; ok && strings.TrimSpace(v) != "" {
		clip.ID = strings.TrimSpace(v)
	}
	if v, ok := node.attrs["for"]; ok {
		d, err := parseTimeValue(v, fps)
		if err != nil {
			return clip, fmt.Errorf("clip for: %w", err)
		}
		clip.For = d
	} else {
		return clip, errors.New("<clip> requires a for (duration) attribute")
	}
	if clip.For <= 0 {
		return clip, errors.New("<clip> for must be > 0")
	}
	if v, ok := node.attrs["at"]; ok && strings.TrimSpace(v) != "" {
		t, err := parseTimeValue(v, fps)
		if err != nil {
			return clip, fmt.Errorf("clip at: %w", err)
		}
		clip.At = t
	} else {
		clip.At = lastEnd
	}
	if v, ok := node.attrs["in"]; ok && strings.TrimSpace(v) != "" {
		t, err := parseTimeValue(v, fps)
		if err != nil {
			return clip, fmt.Errorf("clip in: %w", err)
		}
		clip.In = t
	}
	if v, ok := node.attrs["speed"]; ok {
		f, err := parseNumberValue(v)
		if err != nil || f <= 0 {
			return clip, fmt.Errorf("clip speed: %q is invalid", v)
		}
		clip.Speed = f
	}
	if v, ok := node.attrs["opacity"]; ok {
		r, err := parseRatioValue(v)
		if err != nil {
			return clip, fmt.Errorf("clip opacity: %w", err)
		}
		clip.Opacity = &r
	}
	if v, ok := node.attrs["freeze"]; ok {
		clip.Freeze = parseBoolAttr(v)
	}
	if v, ok := node.attrs["blend"]; ok && strings.TrimSpace(v) != "" {
		clip.BlendMode = strings.TrimSpace(v)
	}
	// transform attributes
	transform := map[string]any{}
	for attr, key := range map[string]string{"x": "x", "y": "y", "scale": "scale", "rotate": "rotation", "border-radius": "radius"} {
		if v, ok := node.attrs[attr]; ok && strings.TrimSpace(v) != "" {
			var f float64
			var err error
			switch attr {
			case "rotate":
				f, err = parseAngleValue(v)
			case "x", "y", "border-radius":
				f, err = parseRatioValue(v)
			default:
				f, err = parseNumberValue(v)
			}
			if err != nil {
				return clip, fmt.Errorf("clip %s: %w", attr, err)
			}
			transform[key] = f
		}
	}
	if v, ok := node.attrs["flip-x"]; ok && parseBoolAttr(v) {
		transform["flipX"] = true
	}
	if len(transform) > 0 {
		clip.Transform = transform
	}
	// crop
	crop := map[string]any{}
	cropKeys := map[string]string{"crop-x": "x", "crop-y": "y", "crop-w": "w", "crop-h": "h"}
	anyCrop := false
	for attr, key := range cropKeys {
		if v, ok := node.attrs[attr]; ok && strings.TrimSpace(v) != "" {
			r, err := parseRatioValue(v)
			if err != nil {
				return clip, fmt.Errorf("clip %s: %w", attr, err)
			}
			crop[key] = r
			anyCrop = true
		}
	}
	if anyCrop {
		if _, ok := crop["x"]; !ok {
			crop["x"] = 0.0
		}
		if _, ok := crop["y"]; !ok {
			crop["y"] = 0.0
		}
		if _, ok := crop["w"]; !ok {
			crop["w"] = 1.0
		}
		if _, ok := crop["h"]; !ok {
			crop["h"] = 1.0
		}
		clip.Crop = crop
	}
	if v, ok := node.attrs["transition"]; ok && strings.TrimSpace(v) != "" {
		kind, dur, err := parseTransitionValue(v, fps)
		if err != nil {
			return clip, fmt.Errorf("clip transition: %w", err)
		}
		clip.Transition = map[string]any{"kind": kind, "duration": dur}
	}
	knownClipAttrs := map[string]bool{
		"id": true, "src": true, "at": true, "in": true, "for": true, "speed": true, "opacity": true,
		"freeze": true, "blend": true, "x": true, "y": true, "scale": true, "rotate": true,
		"border-radius": true, "flip-x": true, "transition": true, "crop-x": true, "crop-y": true,
		"crop-w": true, "crop-h": true, "volume": true, "muted": true, "fade-in": true, "fade-out": true,
	}
	for name := range node.attrs {
		if !knownClipAttrs[name] {
			return clip, fmt.Errorf("unknown attribute %q on <clip>", name)
		}
		if name == "volume" || name == "muted" || name == "fade-in" || name == "fade-out" {
			warn("clip: attribute %q is ignored", name)
		}
	}
	for _, child := range node.children {
		switch child.name {
		case "keyframe":
			kf, err := parseKeyframeNode(child, fps, clip.For)
			if err != nil {
				return clip, err
			}
			clip.Keyframes = append(clip.Keyframes, kf)
		case "clip-marker", "generation", "take", "automation", "ducking", "effect", "audio-effect":
			warn("clip: <%s> is ignored by vivat", child.name)
		default:
			return clip, fmt.Errorf("unknown element <%s> under <clip>", child.name)
		}
	}
	return clip, nil
}

func parseKeyframeNode(node *tnode, fps float64, clipFor float64) (map[string]any, error) {
	atRaw := strings.TrimSpace(node.attrs["at"])
	if atRaw == "" {
		return nil, errors.New("<keyframe> requires an at attribute")
	}
	var timeSec float64
	if strings.HasSuffix(atRaw, "%") {
		pct, err := strconv.ParseFloat(strings.TrimSuffix(atRaw, "%"), 64)
		if err != nil {
			return nil, fmt.Errorf("keyframe at: %q is invalid", atRaw)
		}
		timeSec = pct / 100 * clipFor
	} else {
		t, err := parseTimeValue(atRaw, fps)
		if err != nil {
			return nil, fmt.Errorf("keyframe at: %w", err)
		}
		timeSec = t
	}
	transform := map[string]any{"x": 0.0, "y": 0.0, "scale": 1.0, "rotation": 0.0, "radius": 0.0}
	kf := map[string]any{"time": timeSec}
	for name, value := range node.attrs {
		switch name {
		case "at":
		case "x", "y", "border-radius":
			f, err := parseRatioValue(value)
			if err != nil {
				return nil, fmt.Errorf("keyframe %s: %w", name, err)
			}
			key := map[string]string{"x": "x", "y": "y", "border-radius": "radius"}[name]
			transform[key] = f
		case "scale":
			f, err := parseNumberValue(value)
			if err != nil {
				return nil, fmt.Errorf("keyframe scale: %w", err)
			}
			transform["scale"] = f
		case "rotate":
			f, err := parseAngleValue(value)
			if err != nil {
				return nil, fmt.Errorf("keyframe rotate: %w", err)
			}
			transform["rotation"] = f
		case "flip-x":
			if parseBoolAttr(value) {
				transform["flipX"] = true
			}
		case "opacity":
			r, err := parseRatioValue(value)
			if err != nil {
				return nil, fmt.Errorf("keyframe opacity: %w", err)
			}
			kf["opacity"] = r
		case "easing":
			kf["easing"] = value
		default:
			return nil, fmt.Errorf("unknown attribute %q on <keyframe>", name)
		}
	}
	kf["transform"] = transform
	return kf, nil
}

func parseOverlayNode(node *tnode, kind string, warn func(string, ...any)) (Overlay, error) {
	ov := Overlay{Kind: kind, Text: strings.TrimSpace(node.text)}
	if v, ok := node.attrs["id"]; ok {
		ov.ID = strings.TrimSpace(v)
	}
	if v, ok := node.attrs["at"]; ok && strings.TrimSpace(v) != "" {
		t, err := parseTimeValue(v, 30)
		if err != nil {
			return ov, fmt.Errorf("%s at: %w", node.name, err)
		}
		ov.At = t
	}
	if v, ok := node.attrs["for"]; ok && strings.TrimSpace(v) != "" {
		t, err := parseTimeValue(v, 30)
		if err != nil {
			return ov, fmt.Errorf("%s for: %w", node.name, err)
		}
		ov.For = t
	} else {
		return ov, fmt.Errorf("<%s> requires a for attribute", node.name)
	}
	if v, ok := node.attrs["in"]; ok {
		if t, err := parseTimeValue(v, 30); err == nil {
			ov.In = t
		}
	}
	if v, ok := node.attrs["opacity"]; ok {
		r, err := parseRatioValue(v)
		if err != nil {
			return ov, fmt.Errorf("%s opacity: %w", node.name, err)
		}
		ov.Opacity = &r
	}
	if v, ok := node.attrs["preset"]; ok && strings.TrimSpace(v) != "" {
		ov.Preset = strings.TrimSpace(v)
	}
	if v, ok := node.attrs["src"]; ok {
		ov.Src = strings.TrimSpace(v)
	}
	box := &Box{X: 0, Y: 0, W: 0, H: 0}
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
	}
	style := map[string]any{}
	for name, value := range node.attrs {
		switch name {
		case "id", "at", "for", "in", "opacity", "preset", "src", "x", "y", "w", "h":
			continue
		}
		if key, ok := styleAttrMap[name]; ok {
			switch key {
			case "fontSize", "fontWeight", "letterSpacing", "strokeWidth", "shadowBlur":
				if f, err := parseNumberValue(value); err == nil {
					style[key] = f
				}
			case "bold", "italic":
				style[key] = parseBoolAttr(value)
			default:
				style[key] = value
			}
			continue
		}
		switch name {
		case "blend", "volume", "muted", "animation", "animation-in", "animation-out",
			"frame-width", "frame-color", "frame-radius",
			"underline-color", "underline-width", "underline-offset":
			warn("%s: attribute %q is ignored", node.name, name)
		default:
			return ov, fmt.Errorf("unknown attribute %q on <%s>", name, node.name)
		}
	}
	if len(style) > 0 {
		ov.Style = style
	}
	if len(node.children) > 0 {
		warn("%s: child elements are ignored", node.name)
	}
	return ov, nil
}

func parseBoolAttr(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "1", "yes":
		return true
	default:
		return false
	}
}

func parseNumberValue(v string) (float64, error) {
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a number", v)
	}
	return f, nil
}

// parseTimeValue parses "4s" (seconds), "120f" (frames at fps), or a bare number (seconds).
func parseTimeValue(v string, fps float64) (float64, error) {
	s := strings.TrimSpace(v)
	if s == "" {
		return 0, errors.New("empty time value")
	}
	if strings.HasSuffix(s, "s") {
		return parseNumberValue(strings.TrimSuffix(s, "s"))
	}
	if strings.HasSuffix(s, "f") {
		frames, err := parseNumberValue(strings.TrimSuffix(s, "f"))
		if err != nil {
			return 0, err
		}
		if fps <= 0 {
			fps = 30
		}
		return frames / fps, nil
	}
	return parseNumberValue(s)
}

// parseRatioValue parses a fraction ("0.25") or percent ("25%").
func parseRatioValue(v string) (float64, error) {
	s := strings.TrimSpace(v)
	if strings.HasSuffix(s, "%") {
		pct, err := parseNumberValue(strings.TrimSuffix(s, "%"))
		if err != nil {
			return 0, err
		}
		return pct / 100, nil
	}
	return parseNumberValue(s)
}

// parseAngleValue parses degrees ("15deg" or "15").
func parseAngleValue(v string) (float64, error) {
	s := strings.TrimSpace(v)
	s = strings.TrimSuffix(s, "deg")
	return parseNumberValue(s)
}

func parseTransitionValue(v string, fps float64) (string, float64, error) {
	fields := strings.Fields(strings.TrimSpace(v))
	if len(fields) == 0 {
		return "", 0, errors.New("empty transition")
	}
	kind := fields[0]
	duration := 0.5
	if len(fields) > 1 {
		d, err := parseTimeValue(fields[1], fps)
		if err != nil {
			return "", 0, err
		}
		duration = d
	}
	switch kind {
	case "crossfade", "dip-black", "dip-white", "wipe-left", "slide-left", "zoom":
		return kind, duration, nil
	default:
		return "", 0, fmt.Errorf("unknown transition kind %q", kind)
	}
}

func formatTimeValue(seconds float64) string {
	return trimFloat(seconds) + "s"
}

func trimFloat(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-9 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func escapeAttr(value string) string {
	r := strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;")
	return r.Replace(value)
}

func escapeText(value string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(value)
}

func reverseStyleMap() map[string]string {
	out := make(map[string]string, len(styleAttrMap))
	for attr, key := range styleAttrMap {
		out[key] = attr
	}
	return out
}

// PrintTLML renders a document back to the TLML source format.
func PrintTLML(doc *Document) string {
	var b strings.Builder
	b.WriteString("<!doctype html>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<script type=\"text/tlml\" id=\"timeline-source\">\n")
	fps := doc.FPS
	if fps <= 0 {
		fps = 30
	}
	fmt.Fprintf(&b, "<timeline width=\"%d\" height=\"%d\" fps=\"%s\" revision=\"%d\">\n", doc.Width, doc.Height, trimFloat(fps), doc.Revision)
	styleKeys := reverseStyleMap()
	for _, track := range doc.Tracks {
		b.WriteString("  <track kind=\"" + escapeAttr(track.Kind) + "\"")
		if track.Name != "" {
			b.WriteString(" name=\"" + escapeAttr(track.Name) + "\"")
		}
		if track.Hidden {
			b.WriteString(" hidden=\"true\"")
		}
		b.WriteString(">\n")
		for _, clip := range track.Clips {
			var attrs []string
			if clip.ID != "" {
				attrs = append(attrs, fmt.Sprintf("id=\"%s\"", escapeAttr(clip.ID)))
			}
			attrs = append(attrs, fmt.Sprintf("src=\"%s\"", escapeAttr(clip.Src)))
			attrs = append(attrs, fmt.Sprintf("at=\"%s\"", formatTimeValue(clip.At)))
			if clip.In > 0 {
				attrs = append(attrs, fmt.Sprintf("in=\"%s\"", formatTimeValue(clip.In)))
			}
			attrs = append(attrs, fmt.Sprintf("for=\"%s\"", formatTimeValue(clip.For)))
			if clip.Speed > 0 && clip.Speed != 1 {
				attrs = append(attrs, fmt.Sprintf("speed=\"%s\"", trimFloat(clip.Speed)))
			}
			if clip.Opacity != nil {
				attrs = append(attrs, fmt.Sprintf("opacity=\"%s\"", trimFloat(*clip.Opacity)))
			}
			if clip.Freeze {
				attrs = append(attrs, "freeze=\"true\"")
			}
			if clip.BlendMode != "" {
				attrs = append(attrs, fmt.Sprintf("blend=\"%s\"", escapeAttr(clip.BlendMode)))
			}
			if clip.Transform != nil {
				for attr, key := range map[string]string{"x": "x", "y": "y", "scale": "scale", "rotate": "rotation", "border-radius": "radius"} {
					if v, ok := clip.Transform[key]; ok {
						switch attr {
						case "rotate":
							attrs = append(attrs, fmt.Sprintf("rotate=\"%sdeg\"", trimFloat(toFloat(v))))
						default:
							attrs = append(attrs, fmt.Sprintf("%s=\"%s\"", attr, trimFloat(toFloat(v))))
						}
					}
				}
				if v, ok := clip.Transform["flipX"].(bool); ok && v {
					attrs = append(attrs, "flip-x=\"true\"")
				}
			}
			if clip.Crop != nil {
				for attr, key := range map[string]string{"crop-x": "x", "crop-y": "y", "crop-w": "w", "crop-h": "h"} {
					if v, ok := clip.Crop[key]; ok {
						attrs = append(attrs, fmt.Sprintf("%s=\"%s\"", attr, trimFloat(toFloat(v))))
					}
				}
			}
			if clip.Transition != nil {
				kind, _ := clip.Transition["kind"].(string)
				if kind != "" {
					dur := toFloat(clip.Transition["duration"])
					attrs = append(attrs, fmt.Sprintf("transition=\"%s %s\"", escapeAttr(kind), formatTimeValue(dur)))
				}
			}
			if len(clip.Keyframes) == 0 {
				fmt.Fprintf(&b, "    <clip %s/>\n", strings.Join(attrs, " "))
				continue
			}
			fmt.Fprintf(&b, "    <clip %s>\n", strings.Join(attrs, " "))
			for _, kf := range clip.Keyframes {
				kt := toFloat(kf["time"])
				kattrs := []string{fmt.Sprintf("at=\"%s\"", formatTimeValue(kt))}
				if tr, ok := kf["transform"].(map[string]any); ok {
					for attr, key := range map[string]string{"x": "x", "y": "y", "scale": "scale", "rotate": "rotation", "border-radius": "radius"} {
						if v, ok := tr[key]; ok {
							if attr == "rotate" {
								kattrs = append(kattrs, fmt.Sprintf("rotate=\"%sdeg\"", trimFloat(toFloat(v))))
							} else {
								kattrs = append(kattrs, fmt.Sprintf("%s=\"%s\"", attr, trimFloat(toFloat(v))))
							}
						}
					}
					if v, ok := tr["flipX"].(bool); ok && v {
						kattrs = append(kattrs, "flip-x=\"true\"")
					}
				}
				if v, ok := kf["opacity"]; ok {
					kattrs = append(kattrs, fmt.Sprintf("opacity=\"%s\"", trimFloat(toFloat(v))))
				}
				if e, ok := kf["easing"].(string); ok && e != "" {
					kattrs = append(kattrs, fmt.Sprintf("easing=\"%s\"", escapeAttr(e)))
				}
				fmt.Fprintf(&b, "      <keyframe %s/>\n", strings.Join(kattrs, " "))
			}
			b.WriteString("    </clip>\n")
		}
		for _, ov := range track.Overlays {
			tag := "cue"
			kind := ov.Kind
			if kind == "" {
				if track.Kind == "caption" {
					kind = "caption"
				} else {
					kind = "text"
				}
			}
			switch kind {
			case "caption":
				tag = "cue"
			case "text":
				tag = "title"
			case "media":
				tag = "media"
			}
			var attrs []string
			if ov.ID != "" {
				attrs = append(attrs, fmt.Sprintf("id=\"%s\"", escapeAttr(ov.ID)))
			}
			attrs = append(attrs, fmt.Sprintf("at=\"%s\"", formatTimeValue(ov.At)))
			attrs = append(attrs, fmt.Sprintf("for=\"%s\"", formatTimeValue(ov.For)))
			if ov.Box != nil {
				attrs = append(attrs, fmt.Sprintf("x=\"%s\" y=\"%s\" w=\"%s\" h=\"%s\"", trimFloat(ov.Box.X), trimFloat(ov.Box.Y), trimFloat(ov.Box.W), trimFloat(ov.Box.H)))
			}
			if ov.Preset != "" {
				attrs = append(attrs, fmt.Sprintf("preset=\"%s\"", escapeAttr(ov.Preset)))
			}
			if ov.Src != "" {
				attrs = append(attrs, fmt.Sprintf("src=\"%s\"", escapeAttr(ov.Src)))
			}
			if ov.Opacity != nil {
				attrs = append(attrs, fmt.Sprintf("opacity=\"%s\"", trimFloat(*ov.Opacity)))
			}
			for key, val := range ov.Style {
				attr, ok := styleKeys[key]
				if !ok {
					continue
				}
				switch t := val.(type) {
				case string:
					attrs = append(attrs, fmt.Sprintf("%s=\"%s\"", attr, escapeAttr(t)))
				case bool:
					attrs = append(attrs, fmt.Sprintf("%s=\"%v\"", attr, t))
				default:
					attrs = append(attrs, fmt.Sprintf("%s=\"%s\"", attr, trimFloat(toFloat(t))))
				}
			}
			if ov.Text != "" || tag != "media" {
				fmt.Fprintf(&b, "    <%s %s>%s</%s>\n", tag, strings.Join(attrs, " "), escapeText(ov.Text), tag)
			} else {
				fmt.Fprintf(&b, "    <%s %s/>\n", tag, strings.Join(attrs, " "))
			}
		}
		b.WriteString("  </track>\n")
	}
	b.WriteString("</timeline>\n")
	b.WriteString("</script>\n")
	return b.String()
}

func toFloat(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case int64:
		return float64(t)
	default:
		return 0
	}
}
