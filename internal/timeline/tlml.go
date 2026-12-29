package timeline

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// DefaultSourceFile is the timeline source file name (timeline-source@1).
const DefaultSourceFile = "index.tlml.html"

// RuntimeFile is the browser runtime script copied beside a previewed timeline.
const RuntimeFile = "timeline-runtime.js"

// The TLML grammar follows timeline-source@1: <timeline>, <track>, <clip>
// (+ <take>, <clip-marker>, <generation>, <keyframe>, <automation>, <ducking>,
// <effect> (+ <region>, <key>, <outline>), <audio-effect>), <cue>, <title>, <media>, <marker>
// and <mask> (+ <point>, <mask-keyframe>). <motion>/<shape> items are not
// implemented yet and are reported as unsupported errors.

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

var titlePattern = regexp.MustCompile(`(?is)<title>(.*?)</title>`)

func htmlTitle(html string) string {
	if m := titlePattern.FindStringSubmatch(html); len(m) == 2 {
		return strings.TrimSpace(unescapeEntities(m[1]))
	}
	return ""
}

func unescapeEntities(s string) string {
	r := strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&nbsp;", " ")
	return r.Replace(s)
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

// styleAttrMap maps a TLML attribute to the TextStyle key it carries.
var styleAttrMap = map[string]string{
	"font-family":         "fontFamily",
	"font-size":           "fontSize",
	"font-weight":         "fontWeight",
	"letter-spacing":      "letterSpacing",
	"color":               "color",
	"align":               "align",
	"bold":                "bold",
	"italic":              "italic",
	"stroke-color":        "strokeColor",
	"stroke-width":        "strokeWidth",
	"gradient":            "gradient",
	"background-color":    "backgroundColor",
	"background-gradient": "backgroundGradient",
	"background-radius":   "backgroundRadius",
	"background-stroke":   "backgroundStroke",
	"background-fit":      "backgroundFit",
	"background-padding":  "backgroundPadding",
	"shadow-color":        "shadowColor",
	"shadow-blur":         "shadowBlur",
	"shadow-offset-x":     "shadowOffsetX",
	"shadow-offset-y":     "shadowOffsetY",
	"rotate":              "rotate",
	"underline-color":     "underlineColor",
	"underline-width":     "underlineWidth",
	"underline-offset":    "underlineOffset",
	"line-height":         "lineHeight",
	"typesetting":         "typesetting",
}

var styleNumberKeys = map[string]bool{
	"fontSize": true, "fontWeight": true, "letterSpacing": true, "strokeWidth": true,
	"backgroundRadius": true, "backgroundPadding": true, "shadowBlur": true,
	"shadowOffsetX": true, "shadowOffsetY": true, "rotate": true,
	"underlineWidth": true, "underlineOffset": true, "lineHeight": true,
}
var styleBoolKeys = map[string]bool{"bold": true, "italic": true}

func isStyleAttr(name string) bool {
	_, ok := styleAttrMap[name]
	return ok
}

func readStyleAttrs(attrs map[string]string) map[string]any {
	style := map[string]any{}
	underline := map[string]any{}
	for attr, raw := range attrs {
		key, ok := styleAttrMap[attr]
		if !ok {
			continue
		}
		switch {
		case strings.HasPrefix(key, "underline"):
			short := strings.ToLower(key[len("underline"):])
			switch short {
			case "color":
				underline["color"] = raw
			case "width", "offset":
				if f, err := parseNumberValue(raw); err == nil {
					underline[short] = f
				}
			}
		case styleNumberKeys[key]:
			if f, err := parseNumberValue(strings.TrimSuffix(strings.TrimSpace(raw), "deg")); err == nil {
				style[key] = f
			} else {
				style[key] = raw
			}
		case styleBoolKeys[key]:
			style[key] = parseBoolAttr(raw)
		case key == "gradient" || key == "backgroundGradient":
			// Gradients are stored as {angle?, colors[], stops?} so every painter
			// (snapshot, export, WebUI preview) draws them; a bad value stays as the
			// raw string so CheckFile / Validate can report it.
			if g, err := parseLinearGradient(raw); err == nil {
				style[key] = g
			} else {
				style[key] = raw
			}
		default:
			style[key] = raw
		}
	}
	if len(underline) > 0 {
		style["underline"] = underline
	}
	if len(style) == 0 {
		return nil
	}
	return style
}

var blendModes = map[string]bool{
	"normal": true, "multiply": true, "screen": true, "overlay": true,
	"darken": true, "lighten": true, "soft-light": true, "difference": true,
}

var effectPresets = map[string]bool{
	"none": true, "cinema": true, "warm": true, "cool": true, "vivid": true, "mono": true, "fade": true,
}

var easingNames = map[string]bool{"linear": true, "ease-in": true, "ease-out": true, "ease-in-out": true}

var clipMarkerColors = map[string]bool{
	"red": true, "orange": true, "yellow": true, "green": true, "cyan": true,
	"blue": true, "purple": true, "pink": true, "magenta": true, "black": true, "white": true,
}

// Text animation / preset names come from the embedded motion catalog (data.go).
func isTextAnimationName(value string) bool {
	for _, name := range OverlayAnimationNames() {
		if name == value {
			return true
		}
	}
	return false
}

func isTextPresetName(value string) bool {
	_, ok := OverlayPresetDefinition(value)
	return ok
}

var transitionKinds = map[string]bool{
	"crossfade": true, "dip-black": true, "dip-white": true, "wipe-left": true, "slide-left": true, "zoom": true,
}

var audioTransitionKinds = map[string]bool{"crossfade": true}

var defaultMaskPolygon = []MaskPoint{{0.5, 0}, {1, 0.38}, {0.82, 1}, {0.18, 1}, {0, 0.38}}

type tlmlParser struct {
	doc      *Document
	warnings []string
	warn     func(string, ...any)
	used     map[string]bool
	autoClip int
	autoOv   int
	autoMask int
}

func (p *tlmlParser) warnf(format string, args ...any) {
	p.warnings = append(p.warnings, fmt.Sprintf(format, args...))
}

func (p *tlmlParser) claim(id, kind string) error {
	if p.used[id] {
		return fmt.Errorf("%s id %q is used more than once", kind, id)
	}
	p.used[id] = true
	return nil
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
	p := &tlmlParser{doc: &Document{FPS: 30, Name: htmlTitle(html)}, used: map[string]bool{}}
	p.warn = p.warnf
	doc := p.doc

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
			doc.Cover = strings.TrimSpace(value)
		case "fade-in", "fade-out":
			// Parsed after fps is known (attributes iterate in map order).
		default:
			return nil, nil, fmt.Errorf("unknown attribute %q on <timeline>", name)
		}
	}
	if doc.Width <= 0 || doc.Height <= 0 {
		return nil, nil, errors.New("timeline requires width and height")
	}
	{
		var fadeIn, fadeOut float64
		anyFade := false
		for attr, dest := range map[string]*float64{"fade-in": &fadeIn, "fade-out": &fadeOut} {
			raw, ok := root.attrs[attr]
			if !ok || strings.TrimSpace(raw) == "" {
				continue
			}
			t, err := parseTimeValue(raw, doc.FPS)
			if err != nil || t < 0 {
				return nil, nil, fmt.Errorf("timeline %s: %q must be a time >= 0", attr, raw)
			}
			*dest = t
			anyFade = true
		}
		if anyFade && (fadeIn > 0 || fadeOut > 0) {
			doc.MasterFade = &Fade{FadeIn: fadeIn, FadeOut: fadeOut}
		}
	}

	// First pass: tracks (masks need clip durations, which tracks provide).
	var maskNodes []*tnode
	for _, child := range root.children {
		switch child.name {
		case "track":
			track, err := p.parseTrackNode(child)
			if err != nil {
				return nil, nil, err
			}
			doc.Tracks = append(doc.Tracks, track)
		case "marker":
			marker, err := p.parseMarkerNode(child)
			if err != nil {
				return nil, nil, err
			}
			doc.Markers = append(doc.Markers, marker)
		case "mask":
			maskNodes = append(maskNodes, child)
		default:
			return nil, nil, fmt.Errorf("unknown element <%s> under <timeline>", child.name)
		}
	}
	sort.SliceStable(doc.Markers, func(i, j int) bool { return doc.Markers[i].At < doc.Markers[j].At })
	for _, node := range maskNodes {
		mask, err := p.parseMaskNode(node)
		if err != nil {
			return nil, nil, err
		}
		doc.Masks = append(doc.Masks, mask)
	}
	return doc, p.warnings, nil
}

func (p *tlmlParser) parseTrackNode(node *tnode) (Track, error) {
	doc := p.doc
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
	allowed := map[string]bool{
		// "name" is accepted on legacy files but ignored: tracks have no custom names.
		"kind": true, "id": true, "name": true, "lang": true, "muted": true, "solo": true,
		"volume": true, "fade-in": true, "fade-out": true, "locked": true, "hidden": true,
	}
	for name := range node.attrs {
		if !allowed[name] && !isStyleAttr(name) {
			return track, fmt.Errorf("unknown attribute %q on <track>", name)
		}
	}
	if kind != "video" && kind != "audio" &&
		(node.attrs["volume"] != "" || node.attrs["fade-in"] != "" || node.attrs["fade-out"] != "") {
		return track, fmt.Errorf("<track kind=%q> cannot carry volume, fade-in or fade-out; those belong to sound tracks", kind)
	}
	if id := strings.TrimSpace(node.attrs["id"]); id != "" {
		if err := p.claim(id, "track"); err != nil {
			return track, err
		}
		track.ID = id
	} else {
		n := 1
		for _, t := range doc.Tracks {
			if t.Kind == kind {
				n++
			}
		}
		id := fmt.Sprintf("%s-%d", kind, n)
		for p.used[id] {
			n++
			id = fmt.Sprintf("%s-%d", kind, n)
		}
		p.used[id] = true
		track.ID = id
	}
	track.Language = strings.TrimSpace(node.attrs["lang"])
	for name, value := range node.attrs {
		switch name {
		case "muted":
			track.Muted = parseBoolAttr(value)
		case "solo":
			track.Solo = parseBoolAttr(value)
		case "locked":
			track.Locked = parseBoolAttr(value)
		case "hidden":
			track.Hidden = parseBoolAttr(value)
		case "volume":
			if kind == "video" || kind == "audio" {
				f, err := parseNumberValue(value)
				if err != nil || f < 0 || f > 1 {
					return track, fmt.Errorf("track volume %q must be a number between 0 and 1", value)
				}
				track.Volume = &f
			}
		}
	}
	if kind == "video" || kind == "audio" {
		var fadeIn, fadeOut float64
		anyFade := false
		if raw, ok := node.attrs["fade-in"]; ok && strings.TrimSpace(raw) != "" {
			t, err := parseTimeValue(raw, doc.FPS)
			if err != nil || t < 0 {
				return track, fmt.Errorf("track fade-in: %q must be a time >= 0", raw)
			}
			fadeIn = t
			anyFade = true
		}
		if raw, ok := node.attrs["fade-out"]; ok && strings.TrimSpace(raw) != "" {
			t, err := parseTimeValue(raw, doc.FPS)
			if err != nil || t < 0 {
				return track, fmt.Errorf("track fade-out: %q must be a time >= 0", raw)
			}
			fadeOut = t
			anyFade = true
		}
		if anyFade && (fadeIn > 0 || fadeOut > 0) {
			track.Fade = &Fade{FadeIn: fadeIn, FadeOut: fadeOut}
		}
	}
	track.Style = readStyleAttrs(node.attrs)

	lastEnd := 0.0
	for _, child := range node.children {
		switch child.name {
		case "clip":
			if kind != "video" && kind != "audio" {
				return track, fmt.Errorf("<clip> is only allowed on video/audio tracks, not %q", kind)
			}
			clip, err := p.parseClipNode(child, lastEnd)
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
			ov, err := p.parseOverlayNode(child, "caption")
			if err != nil {
				return track, err
			}
			track.Overlays = append(track.Overlays, ov)
			if end := ov.At + ov.For; end > lastEnd {
				lastEnd = end
			}
		case "title":
			if kind != "text" {
				return track, fmt.Errorf("<title> is only allowed on text tracks, not %q", kind)
			}
			ov, err := p.parseOverlayNode(child, "text")
			if err != nil {
				return track, err
			}
			track.Overlays = append(track.Overlays, ov)
			if end := ov.At + ov.For; end > lastEnd {
				lastEnd = end
			}
		case "media":
			if kind != "graphics" {
				return track, fmt.Errorf("<media> is only allowed on graphics tracks, not %q", kind)
			}
			ov, err := p.parseOverlayNode(child, "media")
			if err != nil {
				return track, err
			}
			track.Overlays = append(track.Overlays, ov)
			if end := ov.At + ov.For; end > lastEnd {
				lastEnd = end
			}
		case "motion":
			if kind != "graphics" {
				return track, fmt.Errorf("<motion> is only allowed on graphics tracks, not %q", kind)
			}
			ov, err := p.parseMotionNode(child)
			if err != nil {
				return track, err
			}
			track.Overlays = append(track.Overlays, ov)
			if end := ov.At + ov.For; end > lastEnd {
				lastEnd = end
			}
		case "shape":
			if kind != "graphics" {
				return track, fmt.Errorf("<shape> is only allowed on graphics tracks, not %q", kind)
			}
			ov, err := p.parseShapeNode(child)
			if err != nil {
				return track, err
			}
			track.Overlays = append(track.Overlays, ov)
			if end := ov.At + ov.For; end > lastEnd {
				lastEnd = end
			}
		default:
			return track, fmt.Errorf("unknown element <%s> under <track>", child.name)
		}
	}
	return track, nil
}

func (p *tlmlParser) parseClipNode(node *tnode, lastEnd float64) (Clip, error) {
	doc := p.doc
	fps := doc.FPS
	clip := Clip{}
	src := strings.TrimSpace(node.attrs["src"])
	if src == "" {
		return clip, errors.New("<clip> requires a src attribute")
	}
	clip.Src = src
	if v, ok := node.attrs["id"]; ok && strings.TrimSpace(v) != "" {
		clip.ID = strings.TrimSpace(v)
		if err := p.claim(clip.ID, "clip"); err != nil {
			return clip, err
		}
	} else {
		for {
			p.autoClip++
			id := fmt.Sprintf("clip-%d", p.autoClip)
			if !p.used[id] {
				p.used[id] = true
				clip.ID = id
				break
			}
		}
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
		if t < 0 {
			return clip, errors.New("clip at cannot be negative")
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
		if t < 0 {
			return clip, errors.New("clip in cannot be negative")
		}
		clip.In = t
	}
	if v, ok := node.attrs["speed"]; ok {
		f, err := parseNumberValue(v)
		if err != nil || f <= 0 {
			return clip, fmt.Errorf("clip speed: %q is invalid", v)
		}
		if f < 0.1 || f > 100 {
			return clip, fmt.Errorf("clip speed %v is out of range (0.1..100)", f)
		}
		if f != 1 {
			clip.Speed = f
		}
	}
	if v, ok := node.attrs["opacity"]; ok {
		r, err := parseRatioValue(v)
		if err != nil {
			return clip, fmt.Errorf("clip opacity: %w", err)
		}
		if r < 0 || r > 1 {
			return clip, fmt.Errorf("clip opacity %v is out of range (0..1)", r)
		}
		clip.Opacity = &r
	}
	if v, ok := node.attrs["freeze"]; ok {
		clip.Freeze = parseBoolAttr(v)
	}
	if v, ok := node.attrs["blend"]; ok && strings.TrimSpace(v) != "" {
		mode := strings.TrimSpace(v)
		if !blendModes[mode] {
			return clip, fmt.Errorf("unknown blend mode %q", mode)
		}
		clip.BlendMode = mode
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
	if v, ok := node.attrs["fit"]; ok && strings.TrimSpace(v) != "" {
		fit, err := parsePictureFit(v)
		if err != nil {
			return clip, fmt.Errorf("clip fit: %w", err)
		}
		clip.Fit = fit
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
	if v, ok := node.attrs["volume"]; ok {
		f, err := parseNumberValue(v)
		if err != nil || f < 0 || f > 1 {
			return clip, fmt.Errorf("clip volume %q must be a number between 0 and 1", v)
		}
		clip.Volume = &f
	}
	if v, ok := node.attrs["muted"]; ok {
		clip.Muted = parseBoolAttr(v)
	}
	{
		var fadeIn, fadeOut float64
		anyFade := false
		if v, ok := node.attrs["fade-in"]; ok && strings.TrimSpace(v) != "" {
			t, err := parseTimeValue(v, fps)
			if err != nil || t < 0 {
				return clip, fmt.Errorf("clip fade-in: %q must be a time >= 0", v)
			}
			fadeIn = t
			anyFade = true
		}
		if v, ok := node.attrs["fade-out"]; ok && strings.TrimSpace(v) != "" {
			t, err := parseTimeValue(v, fps)
			if err != nil || t < 0 {
				return clip, fmt.Errorf("clip fade-out: %q must be a time >= 0", v)
			}
			fadeOut = t
			anyFade = true
		}
		if anyFade && (fadeIn > 0 || fadeOut > 0) {
			clip.Fade = &Fade{FadeIn: fadeIn, FadeOut: fadeOut}
		}
	}
	if v, ok := node.attrs["transition"]; ok && strings.TrimSpace(v) != "" {
		kind, dur, err := parseTransitionValue(v, fps)
		if err != nil {
			return clip, fmt.Errorf("clip transition: %w", err)
		}
		clip.Transition = map[string]any{"kind": kind, "duration": dur}
	}
	if v, ok := node.attrs["audio-transition"]; ok && strings.TrimSpace(v) != "" {
		kind, dur, err := parseAudioTransitionValue(v, fps)
		if err != nil {
			return clip, fmt.Errorf("clip audio-transition: %w", err)
		}
		clip.AudioTransition = map[string]any{"kind": kind, "duration": dur}
	}
	knownClipAttrs := map[string]bool{
		"id": true, "src": true, "at": true, "in": true, "for": true, "speed": true, "opacity": true,
		"freeze": true, "blend": true, "x": true, "y": true, "scale": true, "rotate": true,
		"border-radius": true, "flip-x": true, "transition": true, "audio-transition": true,
		"crop-x": true, "crop-y": true, "crop-w": true, "crop-h": true, "volume": true, "muted": true,
		"fade-in": true, "fade-out": true, "fit": true,
	}
	for name := range node.attrs {
		if !knownClipAttrs[name] {
			return clip, fmt.Errorf("unknown attribute %q on <clip>", name)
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
		case "take":
			takeSrc := strings.TrimSpace(child.attrs["src"])
			if takeSrc == "" {
				return clip, errors.New("<take> requires a src attribute")
			}
			clip.Takes = append(clip.Takes, takeSrc)
		case "clip-marker":
			marker, err := p.parseClipMarkerNode(child, clip.ID, len(clip.Markers))
			if err != nil {
				return clip, err
			}
			clip.Markers = append(clip.Markers, marker)
		case "generation":
			gen, err := parseGenerationNode(child)
			if err != nil {
				return clip, err
			}
			clip.Generation = gen
		case "automation":
			points, err := parseAutomationNode(child, fps)
			if err != nil {
				return clip, err
			}
			clip.Automation = points
		case "ducking":
			ducking, err := parseDuckingNode(child)
			if err != nil {
				return clip, err
			}
			clip.Ducking = ducking
		case "effect":
			effect, err := parseEffectNode(child)
			if err != nil {
				return clip, err
			}
			clip.Effect = effect
		case "audio-effect":
			tone, err := parseAudioEffectNode(child)
			if err != nil {
				return clip, err
			}
			clip.AudioEffect = tone
		default:
			return clip, fmt.Errorf("unknown element <%s> under <clip>", child.name)
		}
	}
	sort.SliceStable(clip.Markers, func(i, j int) bool { return clip.Markers[i].Time < clip.Markers[j].Time })
	return clip, nil
}

func (p *tlmlParser) parseClipMarkerNode(node *tnode, clipID string, index int) (ClipMarker, error) {
	marker := ClipMarker{}
	atRaw, ok := node.attrs["at"]
	if !ok {
		return marker, errors.New("<clip-marker> requires an at attribute")
	}
	t, err := parseTimeValue(atRaw, p.doc.FPS)
	if err != nil || t < 0 {
		return marker, fmt.Errorf("<clip-marker> at: %q is invalid", atRaw)
	}
	marker.Time = t
	if v, ok := node.attrs["for"]; ok {
		d, err := parseTimeValue(v, p.doc.FPS)
		if err != nil || d <= 0 {
			return marker, fmt.Errorf("<clip-marker> for: %q is invalid", v)
		}
		marker.Duration = d
	}
	marker.Name = strings.TrimSpace(node.attrs["name"])
	marker.Comment = strings.TrimSpace(node.attrs["comment"])
	if color := strings.ToLower(strings.TrimSpace(node.attrs["color"])); color != "" {
		if !clipMarkerColors[color] {
			return marker, fmt.Errorf("<clip-marker> color %q is unknown", color)
		}
		marker.Color = color
	}
	marker.ID = strings.TrimSpace(node.attrs["id"])
	if marker.ID == "" {
		marker.ID = fmt.Sprintf("cm-%s-%d", clipID, index+1)
	}
	return marker, nil
}

func parseGenerationNode(node *tnode) (map[string]any, error) {
	gen := map[string]any{}
	if v := strings.TrimSpace(node.attrs["prompt"]); v != "" {
		gen["prompt"] = v
	}
	if v := strings.TrimSpace(node.attrs["model"]); v != "" {
		gen["model"] = v
	}
	if raw, ok := node.attrs["params"]; ok && strings.TrimSpace(raw) != "" {
		var params map[string]any
		if err := json.Unmarshal([]byte(raw), &params); err != nil {
			return nil, fmt.Errorf("generation params is not a JSON object: %w", err)
		}
		gen["params"] = params
	}
	if raw, ok := node.attrs["references"]; ok && strings.TrimSpace(raw) != "" {
		var refs []string
		if err := json.Unmarshal([]byte(raw), &refs); err != nil {
			return nil, fmt.Errorf("generation references must be a JSON string array: %w", err)
		}
		if len(refs) > 0 {
			gen["references"] = refs
		}
	}
	if len(gen) == 0 {
		return nil, nil
	}
	return gen, nil
}

func parseAutomationNode(node *tnode, fps float64) ([]VolumePoint, error) {
	points := make([]VolumePoint, 0, len(node.children))
	for _, child := range node.children {
		if child.name != "gain" {
			return nil, fmt.Errorf("unknown element <%s> under <automation>", child.name)
		}
		atRaw, ok := child.attrs["at"]
		if !ok {
			return nil, errors.New("<gain> requires an at attribute")
		}
		t, err := parseTimeValue(atRaw, fps)
		if err != nil || t < 0 {
			return nil, fmt.Errorf("<gain> at: %q is invalid", atRaw)
		}
		valueRaw, ok := child.attrs["value"]
		if !ok {
			return nil, errors.New("<gain> requires a value attribute")
		}
		value, err := parseNumberValue(valueRaw)
		if err != nil || value < 0 || value > 1 {
			return nil, fmt.Errorf("<gain> value %q must be between 0 and 1", valueRaw)
		}
		points = append(points, VolumePoint{Time: t, Value: value})
	}
	sort.SliceStable(points, func(i, j int) bool { return points[i].Time < points[j].Time })
	return points, nil
}

func parseDuckingNode(node *tnode) (*DuckingSettings, error) {
	source := strings.TrimSpace(node.attrs["source-track"])
	if source == "" {
		return nil, errors.New("<ducking> needs source-track=\"…\"")
	}
	d := &DuckingSettings{SourceTrackID: source, Threshold: -30, Reduction: 0.6, Attack: 0.1, Release: 0.3, HoldTime: 0.2}
	for attr, dest := range map[string]*float64{
		"threshold": &d.Threshold, "reduction": &d.Reduction, "attack": &d.Attack, "release": &d.Release, "hold-time": &d.HoldTime,
	} {
		if v, ok := node.attrs[attr]; ok && strings.TrimSpace(v) != "" {
			f, err := parseNumberValue(v)
			if err != nil {
				return nil, fmt.Errorf("<ducking> %s: %w", attr, err)
			}
			*dest = f
		}
	}
	return d, nil
}

func parseEffectNode(node *tnode) (map[string]any, error) {
	effect := map[string]any{}
	if v, ok := node.attrs["preset"]; ok && strings.TrimSpace(v) != "" {
		if !effectPresets[v] {
			return nil, fmt.Errorf("unknown effect preset %q", v)
		}
		if v != "none" {
			effect["preset"] = v
		}
	}
	for attr, lim := range map[string][2]float64{
		"brightness": {0, 2}, "contrast": {0, 2}, "saturation": {0, 2}, "hue": {-180, 180}, "blur": {0, 20},
	} {
		if v, ok := node.attrs[attr]; ok && strings.TrimSpace(v) != "" {
			f, err := parseNumberValue(v)
			if err != nil || f < lim[0] || f > lim[1] {
				return nil, fmt.Errorf("<effect> %s %q is out of range", attr, v)
			}
			effect[attr] = f
		}
	}
	regions := make([]any, 0)
	for _, child := range node.children {
		switch child.name {
		case "region":
			region := map[string]any{}
			for _, key := range []string{"x", "y", "w", "h"} {
				def := 0.0
				if key == "w" || key == "h" {
					def = 0.2
				}
				if v, ok := child.attrs[key]; ok && strings.TrimSpace(v) != "" {
					f, err := parseRatioValue(v)
					if err != nil {
						return nil, fmt.Errorf("<region> %s: %w", key, err)
					}
					region[key] = f
				} else {
					region[key] = def
				}
			}
			mode := "blur"
			if v, ok := child.attrs["mode"]; ok && strings.TrimSpace(v) != "" {
				if v != "blur" && v != "mosaic" {
					return nil, fmt.Errorf("<region> mode %q must be blur or mosaic", v)
				}
				mode = v
			}
			region["mode"] = mode
			if v, ok := child.attrs["strength"]; ok && strings.TrimSpace(v) != "" {
				f, err := parseNumberValue(v)
				if err != nil || f < 1 || f > 60 {
					return nil, fmt.Errorf("<region> strength %q is out of range (1..60)", v)
				}
				region["strength"] = f
			} else if mode == "mosaic" {
				region["strength"] = 16.0
			} else {
				region["strength"] = 12.0
			}
			regions = append(regions, region)
		case "key":
			// Chroma key: the screen colour becomes transparent so lower tracks show through.
			color := normalizeHexColor(child.attrs["color"])
			if color == "" {
				return nil, errors.New(`<key> needs color="…" (a hex colour like #00ff00)`)
			}
			key := map[string]any{"color": color}
			for _, attr := range []string{"similarity", "softness", "spill"} {
				if v, ok := child.attrs[attr]; ok && strings.TrimSpace(v) != "" {
					f, err := parseNumberValue(v)
					if err != nil || f < 0 || f > 1 {
						return nil, fmt.Errorf("<key> %s %q is out of range (0..1)", attr, v)
					}
					key[attr] = f
				} else {
					key[attr] = chromaKeyDefault(attr)
				}
			}
			effect["key"] = key
		case "outline":
			// Sticker outline: a stroke behind the visible silhouette (after the key cut).
			color := outlineDefaultColor
			if v, ok := child.attrs["color"]; ok && strings.TrimSpace(v) != "" {
				color = normalizeHexColor(v)
				if color == "" {
					return nil, fmt.Errorf("<outline> color %q is not a colour", v)
				}
			}
			width := outlineDefaultWidth
			if v, ok := child.attrs["width"]; ok && strings.TrimSpace(v) != "" {
				f, err := parseNumberValue(v)
				if err != nil || f < 0 || f > outlineMaxWidth {
					return nil, fmt.Errorf("<outline> width %q is out of range (0..200)", v)
				}
				width = f
			}
			if width > 0 {
				effect["outline"] = map[string]any{"color": color, "width": width}
			}
		default:
			return nil, fmt.Errorf("unknown element <%s> under <effect>", child.name)
		}
	}
	if len(regions) > 0 {
		effect["regions"] = regions
	}
	if len(effect) == 0 {
		return nil, nil
	}
	return effect, nil
}

func parseAudioEffectNode(node *tnode) (map[string]any, error) {
	tone := map[string]any{}
	numeric := []struct {
		attr string
		min  float64
		max  float64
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
	for _, item := range numeric {
		if v, ok := node.attrs[item.attr]; ok && strings.TrimSpace(v) != "" {
			f, err := parseNumberValue(v)
			if err != nil || f < item.min || f > item.max {
				return nil, fmt.Errorf("<audio-effect> %s %q is out of range", item.attr, v)
			}
			tone[item.attr] = f
		}
	}
	for _, key := range []string{"compress", "normalize", "denoise"} {
		if v, ok := node.attrs[key]; ok && strings.TrimSpace(v) != "" {
			tone[key] = parseBoolAttr(v)
		}
	}
	if len(tone) == 0 {
		return nil, nil
	}
	return tone, nil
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
	if timeSec < 0 {
		timeSec = 0
	}
	if timeSec > clipFor {
		timeSec = clipFor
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
			if !easingNames[value] {
				return nil, fmt.Errorf("unknown keyframe easing %q", value)
			}
			kf["easing"] = value
		default:
			return nil, fmt.Errorf("unknown attribute %q on <keyframe>", name)
		}
	}
	kf["transform"] = transform
	return kf, nil
}

func (p *tlmlParser) parseOverlayNode(node *tnode, kind string) (Overlay, error) {
	fps := p.doc.FPS
	ov := Overlay{Kind: kind, Text: strings.TrimSpace(node.text)}
	if v, ok := node.attrs["id"]; ok && strings.TrimSpace(v) != "" {
		ov.ID = strings.TrimSpace(v)
		if err := p.claim(ov.ID, "overlay"); err != nil {
			return ov, err
		}
	} else {
		for {
			p.autoOv++
			id := fmt.Sprintf("ov-%d", p.autoOv)
			if !p.used[id] {
				p.used[id] = true
				ov.ID = id
				break
			}
		}
	}
	if v, ok := node.attrs["at"]; ok && strings.TrimSpace(v) != "" {
		t, err := parseTimeValue(v, fps)
		if err != nil {
			return ov, fmt.Errorf("%s at: %w", node.name, err)
		}
		if t < 0 {
			return ov, fmt.Errorf("%s at cannot be negative", node.name)
		}
		ov.At = t
	}
	if v, ok := node.attrs["for"]; ok && strings.TrimSpace(v) != "" {
		t, err := parseTimeValue(v, fps)
		if err != nil {
			return ov, fmt.Errorf("%s for: %w", node.name, err)
		}
		if t <= 0 {
			return ov, fmt.Errorf("%s for must be > 0", node.name)
		}
		ov.For = t
	} else {
		return ov, fmt.Errorf("<%s> requires a for attribute", node.name)
	}
	if v, ok := node.attrs["in"]; ok {
		if t, err := parseTimeValue(v, fps); err == nil && t >= 0 {
			ov.In = t
		}
	}
	if v, ok := node.attrs["opacity"]; ok {
		r, err := parseRatioValue(v)
		if err != nil || r < 0 || r > 1 {
			return ov, fmt.Errorf("%s opacity: %q is invalid", node.name, v)
		}
		ov.Opacity = &r
	}
	if v, ok := node.attrs["preset"]; ok && strings.TrimSpace(v) != "" {
		preset := strings.TrimSpace(v)
		if !isTextPresetName(preset) {
			return ov, fmt.Errorf("unknown preset %q on <%s>", preset, node.name)
		}
		ov.Preset = preset
	}
	if v, ok := node.attrs["src"]; ok {
		ov.Src = strings.TrimSpace(v)
	}
	if v, ok := node.attrs["blend"]; ok && strings.TrimSpace(v) != "" {
		mode := strings.TrimSpace(v)
		if !blendModes[mode] {
			return ov, fmt.Errorf("unknown blend mode %q on <%s>", mode, node.name)
		}
		ov.BlendMode = mode
	}
	if v, ok := node.attrs["volume"]; ok && strings.TrimSpace(v) != "" {
		f, err := parseNumberValue(v)
		if err != nil || f < 0 || f > 1 {
			return ov, fmt.Errorf("%s volume: %q is invalid", node.name, v)
		}
		ov.Volume = &f
	}
	if v, ok := node.attrs["muted"]; ok {
		muted := parseBoolAttr(v)
		ov.Muted = &muted
	}
	if anim, aerr := parseOverlayAnimationAttrs(node.attrs, fps); aerr != nil {
		return ov, fmt.Errorf("%s: %w", node.name, aerr)
	} else if anim != nil {
		ov.Animation = anim
	}
	if raw, ok := node.attrs["keyframes"]; ok && strings.TrimSpace(raw) != "" {
		kfs, kerr := parseOverlayKeyframesAttr(raw)
		if kerr != nil {
			return ov, fmt.Errorf("%s: %w", node.name, kerr)
		}
		ov.Keyframes = kfs
	}
	{
		var width, radius float64
		color := ""
		hasFrame := false
		if v, ok := node.attrs["frame-width"]; ok && strings.TrimSpace(v) != "" {
			f, err := parseNumberValue(v)
			if err != nil || f < 0 {
				return ov, fmt.Errorf("%s frame-width: %q is invalid", node.name, v)
			}
			width, hasFrame = f, true
		}
		if v, ok := node.attrs["frame-radius"]; ok && strings.TrimSpace(v) != "" {
			f, err := parseNumberValue(v)
			if err != nil || f < 0 {
				return ov, fmt.Errorf("%s frame-radius: %q is invalid", node.name, v)
			}
			radius = f
		}
		if v, ok := node.attrs["frame-color"]; ok && strings.TrimSpace(v) != "" {
			color = strings.TrimSpace(v)
		}
		if hasFrame && width > 0 && kind == "media" {
			ov.Frame = map[string]any{"width": width, "color": defaultString(color, "#ffffff"), "radius": radius}
		}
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
	ov.Style = readStyleAttrs(node.attrs)
	for name := range node.attrs {
		switch name {
		case "id", "at", "for", "in", "opacity", "preset", "src", "x", "y", "w", "h", "blend", "volume", "muted", "animation", "animation-in", "animation-out",
			"animation-delay", "animation-distance", "animation-easing", "animation-loop", "animation-loop-period", "keyframes",
			"frame-width", "frame-color", "frame-radius":
			continue
		default:
			if isStyleAttr(name) {
				continue
			}
			return ov, fmt.Errorf("unknown attribute %q on <%s>", name, node.name)
		}
	}
	if len(node.children) > 0 {
		p.warnf("%s: child elements are ignored", node.name)
	}
	return ov, nil
}

func (p *tlmlParser) parseMarkerNode(node *tnode) (Marker, error) {
	atRaw, ok := node.attrs["at"]
	if !ok {
		return Marker{}, errors.New("<marker> requires an at attribute")
	}
	at, err := parseTimeValue(atRaw, p.doc.FPS)
	if err != nil || at < 0 {
		return Marker{}, fmt.Errorf("<marker> at: %q is invalid", atRaw)
	}
	marker := Marker{At: at, Name: strings.TrimSpace(node.attrs["name"])}
	if id := strings.TrimSpace(node.attrs["id"]); id != "" {
		if err := p.claim(id, "marker"); err != nil {
			return Marker{}, err
		}
		marker.ID = id
	} else {
		for i := len(p.doc.Markers) + 1; ; i++ {
			id := fmt.Sprintf("marker-%d", i)
			if !p.used[id] {
				p.used[id] = true
				marker.ID = id
				break
			}
		}
	}
	return marker, nil
}

func clampF(v, lo, hi float64) float64 { return math.Min(hi, math.Max(lo, v)) }

func (p *tlmlParser) parseMaskNode(node *tnode) (Mask, error) {
	fps := p.doc.FPS
	mask := Mask{Shape: "rectangle", Opacity: 1}
	clipID := strings.TrimSpace(node.attrs["clip"])
	if clipID == "" {
		return mask, errors.New("<mask> needs clip=\"…\" (the clip it masks)")
	}
	mask.ClipID = clipID
	if id := strings.TrimSpace(node.attrs["id"]); id != "" {
		if err := p.claim(id, "mask"); err != nil {
			return mask, err
		}
		mask.ID = id
	} else {
		p.autoMask++
		mask.ID = fmt.Sprintf("mask-%d", p.autoMask)
		for p.used[mask.ID] {
			p.autoMask++
			mask.ID = fmt.Sprintf("mask-%d", p.autoMask)
		}
		p.used[mask.ID] = true
	}
	if shape := strings.TrimSpace(node.attrs["shape"]); shape != "" {
		if shape != "rectangle" && shape != "ellipse" && shape != "polygon" {
			return mask, fmt.Errorf("<mask> shape %q must be rectangle, ellipse or polygon", shape)
		}
		mask.Shape = shape
	}
	mask.W = 0.5
	mask.H = 0.5
	if v, ok := node.attrs["w"]; ok {
		f, err := parseRatioValue(v)
		if err != nil {
			return mask, fmt.Errorf("<mask> w: %w", err)
		}
		mask.W = f
	}
	if v, ok := node.attrs["h"]; ok {
		f, err := parseRatioValue(v)
		if err != nil {
			return mask, fmt.Errorf("<mask> h: %w", err)
		}
		mask.H = f
	}
	mask.W = clampF(mask.W, 0.02, 1)
	mask.H = clampF(mask.H, 0.02, 1)
	mask.X = (1 - mask.W) / 2
	mask.Y = (1 - mask.H) / 2
	if v, ok := node.attrs["x"]; ok {
		f, err := parseRatioValue(v)
		if err != nil {
			return mask, fmt.Errorf("<mask> x: %w", err)
		}
		mask.X = f
	}
	if v, ok := node.attrs["y"]; ok {
		f, err := parseRatioValue(v)
		if err != nil {
			return mask, fmt.Errorf("<mask> y: %w", err)
		}
		mask.Y = f
	}
	mask.X = clampF(mask.X, 0, 1-mask.W)
	mask.Y = clampF(mask.Y, 0, 1-mask.H)
	if v, ok := node.attrs["feather"]; ok {
		f, err := parseNumberValue(v)
		if err != nil {
			return mask, fmt.Errorf("<mask> feather: %w", err)
		}
		mask.Feather = clampF(f, 0, 200)
	}
	if v, ok := node.attrs["expansion"]; ok {
		f, err := parseNumberValue(v)
		if err != nil {
			return mask, fmt.Errorf("<mask> expansion: %w", err)
		}
		mask.Expansion = clampF(f, -200, 200)
	}
	combine := ""
	if v, ok := node.attrs["combine"]; ok && strings.TrimSpace(v) != "" {
		combine = strings.ToLower(strings.TrimSpace(v))
		if combine != "add" && combine != "subtract" && combine != "intersect" {
			return mask, fmt.Errorf("<mask> combine %q must be add, subtract or intersect", v)
		}
	}
	inverted := false
	if v, ok := node.attrs["inverted"]; ok {
		inverted = parseBoolAttr(v)
	}
	if combine == "" {
		if inverted {
			combine = "subtract"
		} else {
			combine = "add"
		}
	}
	mask.Combine = combine
	mask.Inverted = combine == "subtract"
	if v, ok := node.attrs["opacity"]; ok {
		f, err := parseRatioValue(v)
		if err != nil {
			return mask, fmt.Errorf("<mask> opacity: %w", err)
		}
		mask.Opacity = clampF(f, 0, 1)
	}
	clipDuration := math.Inf(1)
	for _, t := range p.doc.Tracks {
		for _, c := range t.Clips {
			if c.ID == clipID {
				clipDuration = c.For
			}
		}
	}
	for _, child := range node.children {
		switch child.name {
		case "point":
			x, errX := parseRatioValue(child.attrs["x"])
			y, errY := parseRatioValue(child.attrs["y"])
			if errX != nil || errY != nil {
				return mask, errors.New("<point> needs numeric x and y")
			}
			mask.Points = append(mask.Points, MaskPoint{X: clampF(x, 0, 1), Y: clampF(y, 0, 1)})
		case "mask-keyframe":
			atRaw, ok := child.attrs["at"]
			if !ok {
				return mask, errors.New("<mask-keyframe> needs an at attribute")
			}
			at, err := parseTimeValue(atRaw, fps)
			if err != nil || at < 0 {
				return mask, fmt.Errorf("<mask-keyframe> at: %q is invalid", atRaw)
			}
			kf := map[string]any{}
			width, height := 0.5, 0.5
			if v, ok := child.attrs["w"]; ok {
				f, err := parseRatioValue(v)
				if err != nil {
					return mask, fmt.Errorf("<mask-keyframe> w: %w", err)
				}
				width = clampF(f, 0.02, 1)
			}
			if v, ok := child.attrs["h"]; ok {
				f, err := parseRatioValue(v)
				if err != nil {
					return mask, fmt.Errorf("<mask-keyframe> h: %w", err)
				}
				height = clampF(f, 0.02, 1)
			}
			x, y := 0.0, 0.0
			if v, ok := child.attrs["x"]; ok {
				f, err := parseRatioValue(v)
				if err != nil {
					return mask, fmt.Errorf("<mask-keyframe> x: %w", err)
				}
				x = f
			}
			if v, ok := child.attrs["y"]; ok {
				f, err := parseRatioValue(v)
				if err != nil {
					return mask, fmt.Errorf("<mask-keyframe> y: %w", err)
				}
				y = f
			}
			at = math.Min(at, clipDuration)
			kf["time"] = at
			kf["width"] = width
			kf["height"] = height
			kf["x"] = clampF(x, 0, 1-width)
			kf["y"] = clampF(y, 0, 1-height)
			if v, ok := child.attrs["opacity"]; ok {
				f, err := parseRatioValue(v)
				if err != nil {
					return mask, fmt.Errorf("<mask-keyframe> opacity: %w", err)
				}
				kf["opacity"] = clampF(f, 0, 1)
			}
			if v, ok := child.attrs["easing"]; ok && strings.TrimSpace(v) != "" {
				if !easingNames[v] {
					return mask, fmt.Errorf("unknown easing %q on <mask-keyframe>", v)
				}
				kf["easing"] = v
			}
			mask.Keyframes = append(mask.Keyframes, kf)
		default:
			return mask, fmt.Errorf("unknown element <%s> under <mask>", child.name)
		}
	}
	if mask.Shape == "polygon" && len(mask.Points) < 3 {
		mask.Points = append([]MaskPoint(nil), defaultMaskPolygon...)
	}
	if mask.Shape != "polygon" {
		mask.Points = nil
	}
	if len(mask.Keyframes) > 0 {
		sort.SliceStable(mask.Keyframes, func(i, j int) bool {
			return toFloat(mask.Keyframes[i]["time"]) < toFloat(mask.Keyframes[j]["time"])
		})
	}
	return mask, nil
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
	if !transitionKinds[kind] {
		return "", 0, fmt.Errorf("unknown transition kind %q", kind)
	}
	return kind, duration, nil
}

func parseAudioTransitionValue(v string, fps float64) (string, float64, error) {
	fields := strings.Fields(strings.TrimSpace(v))
	if len(fields) == 0 {
		return "", 0, errors.New("empty audio transition")
	}
	kind := fields[0]
	duration := 0.5
	if len(fields) > 1 {
		d, err := parseTimeValue(fields[1], fps)
		if err != nil || d <= 0 {
			return "", 0, fmt.Errorf("%q is not a positive time", fields[1])
		}
		duration = d
	}
	if !audioTransitionKinds[kind] {
		return "", 0, fmt.Errorf("unknown audio transition kind %q", kind)
	}
	return kind, duration, nil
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
	// Newlines inside attribute values are written as numeric character
	// references so the serializer's line indentation never gets inserted
	// into the value (the XML parser decodes them back to the exact bytes).
	r := strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;", "\r", "&#13;", "\n", "&#10;")
	return r.Replace(value)
}

func escapeText(value string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(value)
}

func styleAttrPairs(style map[string]any) []string {
	if len(style) == 0 {
		return nil
	}
	keys := make([]string, 0, len(style))
	for k := range style {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, key := range keys {
		val := style[key]
		if key == "underline" {
			if m, ok := val.(map[string]any); ok {
				for _, sub := range []string{"color", "width", "offset"} {
					if v, ok := m[sub]; ok {
						out = append(out, fmt.Sprintf("underline-%s=\"%s\"", sub, styleValueText(v, sub == "color")))
					}
				}
			}
			continue
		}
		attr := ""
		for a, k := range styleAttrMap {
			if k == key {
				attr = a
				break
			}
		}
		if attr == "" {
			continue
		}
		if key == "rotate" {
			out = append(out, fmt.Sprintf("rotate=\"%sdeg\"", trimFloat(toFloat(val))))
			continue
		}
		if key == "gradient" || key == "backgroundGradient" {
			if g, ok := val.(map[string]any); ok {
				out = append(out, fmt.Sprintf("%s=\"%s\"", attr, escapeAttr(formatLinearGradient(g))))
				continue
			}
		}
		out = append(out, fmt.Sprintf("%s=\"%s\"", attr, escapeAttr(styleValueText(val, false))))
	}
	sort.Strings(out)
	return out
}

func styleValueText(v any, rawString bool) string {
	switch t := v.(type) {
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		return trimFloat(t)
	case int:
		return strconv.Itoa(t)
	default:
		return fmt.Sprint(t)
	}
}

// PrintTLML renders a document back to the TLML source format.
func PrintTLML(doc *Document) string {
	var b strings.Builder
	name := strings.TrimSpace(doc.Name)
	if name == "" {
		name = "timeline"
	}
	b.WriteString("<!doctype html>\n<meta charset=\"utf-8\">\n")
	fmt.Fprintf(&b, "<title>%s</title>\n", escapeText(name))
	fmt.Fprintf(&b, "<script src=\"%s\"></script>\n\n", RuntimeFile)
	b.WriteString("<script type=\"text/tlml\" id=\"timeline-source\">\n")
	fps := doc.FPS
	if fps <= 0 {
		fps = 30
	}
	fmt.Fprintf(&b, "<timeline width=\"%d\" height=\"%d\" fps=\"%s\"", doc.Width, doc.Height, trimFloat(fps))
	if doc.MasterFade != nil {
		if doc.MasterFade.FadeIn > 0 {
			fmt.Fprintf(&b, " fade-in=\"%s\"", formatTimeValue(doc.MasterFade.FadeIn))
		}
		if doc.MasterFade.FadeOut > 0 {
			fmt.Fprintf(&b, " fade-out=\"%s\"", formatTimeValue(doc.MasterFade.FadeOut))
		}
	}
	if doc.Cover != "" {
		fmt.Fprintf(&b, " cover=\"%s\"", escapeAttr(doc.Cover))
	}
	if doc.Revision > 0 {
		fmt.Fprintf(&b, " revision=\"%d\"", doc.Revision)
	}
	b.WriteString(">\n")
	for _, track := range doc.Tracks {
		attrs := []string{fmt.Sprintf("kind=\"%s\"", escapeAttr(track.Kind))}
		if track.ID != "" {
			attrs = append(attrs, fmt.Sprintf("id=\"%s\"", escapeAttr(track.ID)))
		}
		if track.Language != "" {
			attrs = append(attrs, fmt.Sprintf("lang=\"%s\"", escapeAttr(track.Language)))
		}
		if track.Muted {
			attrs = append(attrs, "muted=\"true\"")
		}
		if track.Solo {
			attrs = append(attrs, "solo=\"true\"")
		}
		if track.Volume != nil {
			attrs = append(attrs, fmt.Sprintf("volume=\"%s\"", trimFloat(*track.Volume)))
		}
		if track.Fade != nil {
			if track.Fade.FadeIn > 0 {
				attrs = append(attrs, fmt.Sprintf("fade-in=\"%s\"", formatTimeValue(track.Fade.FadeIn)))
			}
			if track.Fade.FadeOut > 0 {
				attrs = append(attrs, fmt.Sprintf("fade-out=\"%s\"", formatTimeValue(track.Fade.FadeOut)))
			}
		}
		if track.Locked {
			attrs = append(attrs, "locked=\"true\"")
		}
		if track.Hidden {
			attrs = append(attrs, "hidden=\"true\"")
		}
		attrs = append(attrs, styleAttrPairs(track.Style)...)
		fmt.Fprintf(&b, "  <track %s>\n", strings.Join(attrs, " "))
		for _, clip := range track.Clips {
			for _, line := range printClip(clip) {
				b.WriteString("    " + line + "\n")
			}
		}
		for _, ov := range track.Overlays {
			for _, line := range strings.Split(printOverlay(ov, track.Kind), "\n") {
				b.WriteString("    " + line + "\n")
			}
		}
		b.WriteString("  </track>\n")
	}
	for _, marker := range doc.Markers {
		line := fmt.Sprintf("  <marker id=\"%s\" at=\"%s\"", escapeAttr(marker.ID), formatTimeValue(marker.At))
		if marker.Name != "" {
			line += fmt.Sprintf(" name=\"%s\"", escapeAttr(marker.Name))
		}
		b.WriteString(line + "/>\n")
	}
	for _, mask := range doc.Masks {
		b.WriteString(printMask(mask) + "\n")
	}
	b.WriteString("</timeline>\n")
	b.WriteString("</script>\n")
	return b.String()
}

func printClip(clip Clip) []string {
	attrs := []string{}
	push := func(name, value string) { attrs = append(attrs, fmt.Sprintf("%s=\"%s\"", name, escapeAttr(value))) }
	if clip.ID != "" {
		push("id", clip.ID)
	}
	push("src", clip.Src)
	push("at", formatTimeValue(clip.At))
	if clip.In > 0 {
		push("in", formatTimeValue(clip.In))
	}
	push("for", formatTimeValue(clip.For))
	if clip.Speed > 0 && clip.Speed != 1 {
		push("speed", trimFloat(clip.Speed))
	}
	if clip.Freeze {
		push("freeze", "true")
	}
	if clip.BlendMode != "" && clip.BlendMode != "normal" {
		push("blend", clip.BlendMode)
	}
	if clip.Transition != nil {
		if kind, _ := clip.Transition["kind"].(string); kind != "" {
			push("transition", fmt.Sprintf("%s %s", kind, formatTimeValue(toFloat(clip.Transition["duration"]))))
		}
	}
	if clip.AudioTransition != nil {
		if kind, _ := clip.AudioTransition["kind"].(string); kind != "" {
			push("audio-transition", fmt.Sprintf("%s %s", kind, formatTimeValue(toFloat(clip.AudioTransition["duration"]))))
		}
	}
	if clip.Transform != nil {
		for _, item := range []struct{ attr, key string }{{"x", "x"}, {"y", "y"}, {"scale", "scale"}, {"rotate", "rotation"}, {"border-radius", "radius"}} {
			if v, ok := clip.Transform[item.key]; ok {
				f := toFloat(v)
				if item.key == "x" || item.key == "y" || item.key == "radius" {
					if f == 0 {
						continue
					}
				} else if item.key == "scale" {
					if f == 1 {
						continue
					}
				} else if f == 0 {
					continue
				}
				if item.attr == "rotate" {
					push("rotate", trimFloat(f)+"deg")
				} else {
					push(item.attr, trimFloat(f))
				}
			}
		}
		if v, ok := clip.Transform["flipX"].(bool); ok && v {
			push("flip-x", "true")
		}
	}
	if clip.Opacity != nil {
		push("opacity", trimFloat(*clip.Opacity))
	}
	if clip.Fit != "" {
		push("fit", clip.Fit)
	}
	if clip.Crop != nil {
		for _, item := range []struct{ attr, key string }{{"crop-x", "x"}, {"crop-y", "y"}, {"crop-w", "w"}, {"crop-h", "h"}} {
			if v, ok := clip.Crop[item.key]; ok {
				push(item.attr, trimFloat(toFloat(v)))
			}
		}
	}
	if clip.Volume != nil {
		push("volume", trimFloat(*clip.Volume))
	}
	if clip.Muted {
		push("muted", "true")
	}
	if clip.Fade != nil {
		if clip.Fade.FadeIn > 0 {
			push("fade-in", formatTimeValue(clip.Fade.FadeIn))
		}
		if clip.Fade.FadeOut > 0 {
			push("fade-out", formatTimeValue(clip.Fade.FadeOut))
		}
	}
	var children []string
	children = append(children, styleChildrenForClip(clip)...)
	if len(children) == 0 {
		return []string{fmt.Sprintf("<clip %s/>", strings.Join(attrs, " "))}
	}
	out := []string{fmt.Sprintf("<clip %s>", strings.Join(attrs, " "))}
	for _, child := range children {
		out = append(out, "  "+child)
	}
	out = append(out, "</clip>")
	return out
}

func clipHasChildren(clip Clip) bool {
	if len(clip.Takes) > 0 || len(clip.Markers) > 0 || clip.Generation != nil || len(clip.Keyframes) > 0 ||
		len(clip.Automation) > 0 || clip.Ducking != nil || clip.Effect != nil || clip.AudioEffect != nil {
		return true
	}
	return false
}

func styleChildrenForClip(clip Clip) []string {
	if !clipHasChildren(clip) {
		return nil
	}
	var out []string
	for _, take := range clip.Takes {
		out = append(out, fmt.Sprintf("<take src=\"%s\"/>", escapeAttr(take)))
	}
	for _, marker := range clip.Markers {
		line := fmt.Sprintf("<clip-marker id=\"%s\" at=\"%s\"", escapeAttr(marker.ID), formatTimeValue(marker.Time))
		if marker.Duration > 0 {
			line += fmt.Sprintf(" for=\"%s\"", formatTimeValue(marker.Duration))
		}
		if marker.Name != "" {
			line += fmt.Sprintf(" name=\"%s\"", escapeAttr(marker.Name))
		}
		if marker.Comment != "" {
			line += fmt.Sprintf(" comment=\"%s\"", escapeAttr(marker.Comment))
		}
		if marker.Color != "" {
			line += fmt.Sprintf(" color=\"%s\"", escapeAttr(marker.Color))
		}
		out = append(out, line+"/>")
	}
	if clip.Generation != nil {
		var ga []string
		if v, _ := clip.Generation["model"].(string); v != "" {
			ga = append(ga, fmt.Sprintf("model=\"%s\"", escapeAttr(v)))
		}
		if v, _ := clip.Generation["prompt"].(string); v != "" {
			ga = append(ga, fmt.Sprintf("prompt=\"%s\"", escapeAttr(v)))
		}
		if params, ok := clip.Generation["params"]; ok && params != nil {
			if data, err := json.Marshal(params); err == nil {
				ga = append(ga, fmt.Sprintf("params=\"%s\"", escapeAttr(string(data))))
			}
		}
		if refs, ok := clip.Generation["references"]; ok && refs != nil {
			if data, err := json.Marshal(refs); err == nil {
				ga = append(ga, fmt.Sprintf("references=\"%s\"", escapeAttr(string(data))))
			}
		}
		if len(ga) > 0 {
			out = append(out, "<generation "+strings.Join(ga, " ")+"/>")
		} else {
			out = append(out, "<generation/>")
		}
	}
	for _, kf := range clip.Keyframes {
		attrs := []string{fmt.Sprintf("at=\"%s\"", formatTimeValue(toFloat(kf["time"])))}
		if tr, ok := kf["transform"].(map[string]any); ok {
			for _, item := range []struct{ attr, key string }{{"x", "x"}, {"y", "y"}, {"scale", "scale"}, {"rotate", "rotation"}, {"border-radius", "radius"}} {
				if v, ok := tr[item.key]; ok {
					f := toFloat(v)
					if item.key == "scale" && f == 1 {
						continue
					}
					if item.key != "scale" && f == 0 {
						continue
					}
					if item.attr == "rotate" {
						attrs = append(attrs, fmt.Sprintf("rotate=\"%sdeg\"", trimFloat(f)))
					} else {
						attrs = append(attrs, fmt.Sprintf("%s=\"%s\"", item.attr, trimFloat(f)))
					}
				}
			}
			if v, ok := tr["flipX"].(bool); ok && v {
				attrs = append(attrs, "flip-x=\"true\"")
			}
		}
		if v, ok := kf["opacity"]; ok {
			attrs = append(attrs, fmt.Sprintf("opacity=\"%s\"", trimFloat(toFloat(v))))
		}
		if e, ok := kf["easing"].(string); ok && e != "" {
			attrs = append(attrs, fmt.Sprintf("easing=\"%s\"", escapeAttr(e)))
		}
		out = append(out, fmt.Sprintf("<keyframe %s/>", strings.Join(attrs, " ")))
	}
	if len(clip.Automation) > 0 {
		out = append(out, "<automation>")
		for _, point := range clip.Automation {
			out = append(out, fmt.Sprintf("  <gain at=\"%s\" value=\"%s\"/>", formatTimeValue(point.Time), trimFloat(point.Value)))
		}
		out = append(out, "</automation>")
	}
	if clip.Ducking != nil {
		d := clip.Ducking
		out = append(out, fmt.Sprintf("<ducking source-track=\"%s\" threshold=\"%s\" reduction=\"%s\" attack=\"%s\" release=\"%s\" hold-time=\"%s\"/>",
			escapeAttr(d.SourceTrackID), trimFloat(d.Threshold), trimFloat(d.Reduction), trimFloat(d.Attack), trimFloat(d.Release), trimFloat(d.HoldTime)))
	}
	if clip.Effect != nil {
		var ea []string
		if v, ok := clip.Effect["preset"].(string); ok && v != "" {
			ea = append(ea, fmt.Sprintf("preset=\"%s\"", escapeAttr(v)))
		}
		for _, key := range []string{"brightness", "contrast", "saturation", "hue", "blur"} {
			if v, ok := clip.Effect[key]; ok {
				ea = append(ea, fmt.Sprintf("%s=\"%s\"", key, trimFloat(toFloat(v))))
			}
		}
		regions := manifestAnySlice(clip.Effect["regions"])
		keyNode, _ := clip.Effect["key"].(map[string]any)
		outlineNode, _ := clip.Effect["outline"].(map[string]any)
		if len(regions) > 0 || keyNode != nil || outlineNode != nil {
			out = append(out, "<effect"+attrSuffix(ea)+">")
			for _, raw := range regions {
				region, _ := raw.(map[string]any)
				out = append(out, fmt.Sprintf("  <region x=\"%s\" y=\"%s\" w=\"%s\" h=\"%s\" mode=\"%s\" strength=\"%s\"/>",
					trimFloat(toFloat(region["x"])), trimFloat(toFloat(region["y"])), trimFloat(toFloat(region["w"])), trimFloat(toFloat(region["h"])),
					escapeAttr(fmt.Sprint(defaultString(region["mode"], "blur"))), trimFloat(toFloat(region["strength"]))))
			}
			if keyNode != nil {
				out = append(out, fmt.Sprintf("  <key color=\"%s\" similarity=\"%s\" softness=\"%s\" spill=\"%s\"/>",
					escapeAttr(defaultString(keyNode["color"], chromaKeyDefaultColor)),
					trimFloat(toFloat(keyNode["similarity"])), trimFloat(toFloat(keyNode["softness"])), trimFloat(toFloat(keyNode["spill"]))))
			}
			if outlineNode != nil {
				out = append(out, fmt.Sprintf("  <outline color=\"%s\" width=\"%s\"/>",
					escapeAttr(defaultString(outlineNode["color"], outlineDefaultColor)),
					trimFloat(toFloat(outlineNode["width"]))))
			}
			out = append(out, "</effect>")
		} else {
			out = append(out, "<effect"+attrSuffix(ea)+"/>")
		}
	}
	if clip.AudioEffect != nil {
		var parts []string
		for _, key := range []string{"highpass", "lowpass", "bass", "mid", "treble"} {
			if v, ok := clip.AudioEffect[key]; ok {
				parts = append(parts, fmt.Sprintf("%s=\"%s\"", key, trimFloat(toFloat(v))))
			}
		}
		if v, ok := clip.AudioEffect["compress"]; ok {
			if b, okb := v.(bool); okb {
				parts = append(parts, fmt.Sprintf("compress=\"%v\"", b))
			}
		}
		for _, key := range []string{"threshold", "ratio", "attack", "release"} {
			if v, ok := clip.AudioEffect[key]; ok {
				parts = append(parts, fmt.Sprintf("%s=\"%s\"", key, trimFloat(toFloat(v))))
			}
		}
		for _, key := range []string{"normalize", "denoise"} {
			if v, ok := clip.AudioEffect[key]; ok {
				if b, okb := v.(bool); okb {
					parts = append(parts, fmt.Sprintf("%s=\"%v\"", key, b))
				}
			}
		}
		out = append(out, "<audio-effect"+attrSuffix(parts)+"/>")
	}
	return out
}

func attrSuffix(attrs []string) string {
	if len(attrs) == 0 {
		return ""
	}
	return " " + strings.Join(attrs, " ")
}

func defaultString(v any, def string) string {
	if s, ok := v.(string); ok && s != "" {
		return s
	}
	return def
}

func manifestAnySlice(v any) []any {
	switch t := v.(type) {
	case []any:
		return t
	case []map[string]any:
		out := make([]any, 0, len(t))
		for _, item := range t {
			out = append(out, item)
		}
		return out
	}
	return nil
}

func printOverlay(ov Overlay, trackKind string) string {
	tag := "cue"
	kind := ov.Kind
	if kind == "" {
		if trackKind == "caption" {
			kind = "caption"
		} else {
			kind = "text"
		}
	}
	if kind == "motion" {
		return printMotionOverlay(ov)
	}
	if kind == "shape" {
		return printShapeOverlay(ov)
	}
	switch kind {
	case "caption":
		tag = "cue"
	case "text":
		tag = "title"
	case "media":
		tag = "media"
	default:
		tag = "title"
	}
	attrs := []string{}
	push := func(name, value string) { attrs = append(attrs, fmt.Sprintf("%s=\"%s\"", name, escapeAttr(value))) }
	if ov.ID != "" {
		push("id", ov.ID)
	}
	push("at", formatTimeValue(ov.At))
	push("for", formatTimeValue(ov.For))
	if tag == "media" && ov.Src != "" {
		push("src", ov.Src)
	}
	if ov.Box != nil {
		push("x", trimFloat(ov.Box.X))
		push("y", trimFloat(ov.Box.Y))
		push("w", trimFloat(ov.Box.W))
		push("h", trimFloat(ov.Box.H))
	}
	if ov.In > 0 {
		push("in", formatTimeValue(ov.In))
	}
	if ov.Preset != "" {
		push("preset", ov.Preset)
	}
	if ov.Opacity != nil {
		push("opacity", trimFloat(*ov.Opacity))
	}
	if ov.BlendMode != "" {
		push("blend", ov.BlendMode)
	}
	if ov.Volume != nil {
		push("volume", trimFloat(*ov.Volume))
	}
	if ov.Muted != nil {
		push("muted", fmt.Sprintf("%v", *ov.Muted))
	}
	for _, pair := range overlayAnimationAttrPairs(ov) {
		push(pair[0], pair[1])
	}
	if raw, ok := overlayKeyframesAttr(ov); ok {
		push("keyframes", raw)
	}
	if ov.Frame != nil {
		if v, ok := toNumber(ov.Frame["width"]); ok {
			push("frame-width", trimFloat(v))
		}
		if c, ok := ov.Frame["color"].(string); ok && c != "" {
			push("frame-color", c)
		}
		if v, ok := toNumber(ov.Frame["radius"]); ok && v != 0 {
			push("frame-radius", trimFloat(v))
		}
	}
	attrs = append(attrs, styleAttrPairs(ov.Style)...)
	if tag == "media" {
		return fmt.Sprintf("<media %s/>", strings.Join(attrs, " "))
	}
	return fmt.Sprintf("<%s %s>%s</%s>", tag, strings.Join(attrs, " "), escapeText(ov.Text), tag)
}

func printMask(mask Mask) string {
	attrs := []string{
		fmt.Sprintf("id=\"%s\"", escapeAttr(mask.ID)),
		fmt.Sprintf("clip=\"%s\"", escapeAttr(mask.ClipID)),
		fmt.Sprintf("shape=\"%s\"", escapeAttr(defaultString(mask.Shape, "rectangle"))),
		fmt.Sprintf("x=\"%s\"", trimFloat(mask.X)),
		fmt.Sprintf("y=\"%s\"", trimFloat(mask.Y)),
		fmt.Sprintf("w=\"%s\"", trimFloat(mask.W)),
		fmt.Sprintf("h=\"%s\"", trimFloat(mask.H)),
		fmt.Sprintf("feather=\"%s\"", trimFloat(mask.Feather)),
		fmt.Sprintf("expansion=\"%s\"", trimFloat(mask.Expansion)),
	}
	if combine := MaskCombineOf(mask); combine != "add" {
		attrs = append(attrs, fmt.Sprintf("combine=\"%s\"", combine))
	}
	opacity := mask.Opacity
	if opacity == 0 {
		opacity = 1
	}
	attrs = append(attrs, fmt.Sprintf("opacity=\"%s\"", trimFloat(opacity)))
	var children []string
	if mask.Shape == "polygon" {
		for _, pt := range mask.Points {
			children = append(children, fmt.Sprintf("  <point x=\"%s\" y=\"%s\"/>", trimFloat(pt.X), trimFloat(pt.Y)))
		}
	}
	for _, kf := range mask.Keyframes {
		line := fmt.Sprintf("  <mask-keyframe at=\"%s\" x=\"%s\" y=\"%s\" w=\"%s\" h=\"%s\"",
			formatTimeValue(toFloat(kf["time"])), trimFloat(toFloat(kf["x"])), trimFloat(toFloat(kf["y"])),
			trimFloat(toFloat(kf["width"])), trimFloat(toFloat(kf["height"])))
		if v, ok := kf["opacity"]; ok {
			line += fmt.Sprintf(" opacity=\"%s\"", trimFloat(toFloat(v)))
		}
		if e, ok := kf["easing"].(string); ok && e != "" {
			line += fmt.Sprintf(" easing=\"%s\"", escapeAttr(e))
		}
		children = append(children, line+"/>")
	}
	if len(children) == 0 {
		return fmt.Sprintf("  <mask %s/>", strings.Join(attrs, " "))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "  <mask %s>\n", strings.Join(attrs, " "))
	for _, child := range children {
		b.WriteString("  " + child + "\n")
	}
	b.WriteString("  </mask>")
	return b.String()
}

func toFloat(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case float32:
		return float64(t)
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case json.Number:
		f, _ := t.Float64()
		return f
	default:
		return 0
	}
}
