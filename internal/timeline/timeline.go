// Package timeline implements vivat's cut documents (a trimmed subset of the
// browser timeline model) and renders single frames through the Chromium render
// host using the embedded canvas compositor bundle.
package timeline

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pathx"
)

// Document is a timeline source document (index.tlml.html): composition settings + tracks.
type Document struct {
	Version    int      `json:"version,omitempty"`
	Name       string   `json:"name,omitempty"`
	Width      int      `json:"width"`
	Height     int      `json:"height"`
	FPS        float64  `json:"fps,omitempty"`
	Revision   int      `json:"revision,omitempty"`
	Cover      string   `json:"cover,omitempty"`
	MasterFade *Fade    `json:"masterFade,omitempty"`
	Tracks     []Track  `json:"tracks"`
	Markers    []Marker `json:"markers,omitempty"`
	Masks      []Mask   `json:"masks,omitempty"`
}

// Track is a lane of clips (media tracks) or overlays (caption/text/graphics).
type Track struct {
	ID       string         `json:"id,omitempty"`
	Kind     string         `json:"kind"` // video | audio | image | caption | text | graphics
	Language string         `json:"language,omitempty"`
	Style    map[string]any `json:"style,omitempty"`
	Muted    bool           `json:"muted,omitempty"`
	Solo     bool           `json:"solo,omitempty"`
	Volume   *float64       `json:"volume,omitempty"`
	Fade     *Fade          `json:"fade,omitempty"`
	Locked   bool           `json:"locked,omitempty"`
	Hidden   bool           `json:"hidden,omitempty"`
	Clips    []Clip         `json:"clips,omitempty"`
	Overlays []Overlay      `json:"overlays,omitempty"`
}

// Clip is one piece of media on a track.
type Clip struct {
	ID         string           `json:"id,omitempty"`
	Src        string           `json:"src"` // relative to the timeline file, absolute, or asset:<id>
	Takes      []string         `json:"takes,omitempty"`
	Markers    []ClipMarker     `json:"markers,omitempty"`
	BlendMode  string           `json:"blendMode,omitempty"`
	Generation map[string]any   `json:"generation,omitempty"`
	At         float64          `json:"at"` // timeline seconds
	In         float64          `json:"in,omitempty"`
	For        float64          `json:"for"` // duration in seconds
	Speed      float64          `json:"speed,omitempty"`
	Freeze     bool             `json:"freeze,omitempty"`
	Volume     *float64         `json:"volume,omitempty"`
	Muted      bool             `json:"muted,omitempty"`
	Fade       *Fade            `json:"fade,omitempty"`
	Automation []VolumePoint    `json:"automation,omitempty"`
	Ducking    *DuckingSettings `json:"ducking,omitempty"`
	Transform  map[string]any   `json:"transform,omitempty"`
	Crop       map[string]any   `json:"crop,omitempty"`
	// Fit is how a picture whose aspect ratio differs from the composition fills it: "cover"
	// (fill the frame and crop the overflow) or "fill" (stretch). Empty means contain — the
	// default: letterbox the whole picture inside the frame.
	Fit         string         `json:"fit,omitempty"`
	Opacity     *float64       `json:"opacity,omitempty"`
	Effect      map[string]any `json:"effect,omitempty"`
	AudioEffect map[string]any `json:"audioEffect,omitempty"`
	Transition  map[string]any `json:"transition,omitempty"`
	// AudioTransition is the sound crossfade bringing this clip in from the one before it.
	AudioTransition map[string]any   `json:"audioTransition,omitempty"`
	Keyframes       []map[string]any `json:"keyframes,omitempty"`
}

// ClipMarker is a note pinned to a moment of a clip's source time.
type ClipMarker struct {
	ID       string  `json:"id"`
	Time     float64 `json:"time"`
	Duration float64 `json:"duration,omitempty"`
	Name     string  `json:"name,omitempty"`
	Comment  string  `json:"comment,omitempty"`
	Color    string  `json:"color,omitempty"`
}

// Fade is the sound fade-in / fade-out of a clip (seconds from each edge).
type Fade struct {
	FadeIn  float64 `json:"fadeIn"`
	FadeOut float64 `json:"fadeOut"`
}

// VolumePoint is one point of a clip's volume automation (clip-local seconds).
type VolumePoint struct {
	Time  float64 `json:"time"`
	Value float64 `json:"value"`
}

// DuckingSettings records the settings a ducking envelope was baked from.
type DuckingSettings struct {
	SourceTrackID string  `json:"sourceTrackId"`
	Threshold     float64 `json:"threshold"`
	Reduction     float64 `json:"reduction"`
	Attack        float64 `json:"attack"`
	Release       float64 `json:"release"`
	HoldTime      float64 `json:"holdTime"`
}

// Marker is a named point on the timeline (timeline seconds).
type Marker struct {
	ID   string  `json:"id"`
	At   float64 `json:"at"`
	Name string  `json:"name,omitempty"`
}

// MaskPoint is a polygon vertex, normalized inside the mask bounds.
type MaskPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Mask is a shape mask over one clip's painted picture (composition fractions).
type Mask struct {
	ID        string           `json:"id"`
	ClipID    string           `json:"clipId"`
	Shape     string           `json:"shape"` // rectangle | ellipse | polygon
	X         float64          `json:"x"`
	Y         float64          `json:"y"`
	W         float64          `json:"w"`
	H         float64          `json:"h"`
	Points    []MaskPoint      `json:"points,omitempty"`
	Feather   float64          `json:"feather,omitempty"`
	Expansion float64          `json:"expansion,omitempty"`
	Combine   string           `json:"combine,omitempty"`  // add | subtract | intersect; empty reads as add
	Inverted  bool             `json:"inverted,omitempty"` // legacy flag: true exactly when combine is subtract
	Opacity   float64          `json:"opacity"`
	Keyframes []map[string]any `json:"keyframes,omitempty"` // {time,x,y,width,height,opacity?,easing?}
}

// Box is an overlay rectangle in composition fractions.
type Box struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Overlay is a caption, title or other item overlay.
type Overlay struct {
	ID        string           `json:"id,omitempty"`
	Kind      string           `json:"kind"` // caption | text | media | motion | shape
	Text      string           `json:"text,omitempty"`
	Src       string           `json:"src,omitempty"`
	At        float64          `json:"at"`
	For       float64          `json:"for"`
	In        float64          `json:"in,omitempty"`
	Box       *Box             `json:"box,omitempty"`
	Preset    string           `json:"preset,omitempty"`
	Style     map[string]any   `json:"style,omitempty"`
	Opacity   *float64         `json:"opacity,omitempty"`
	BlendMode string           `json:"blendMode,omitempty"`
	Volume    *float64         `json:"volume,omitempty"`
	Muted     *bool            `json:"muted,omitempty"`
	Animation map[string]any   `json:"animation,omitempty"` // {preset, inDuration?, outDuration?, delay?, easing?, distance?, loop?, loopPeriod?}
	Keyframes []map[string]any `json:"keyframes,omitempty"` // overlay timeline: [{at, x?, y?, scale?, rotate?, opacity?, easing?}]
	Frame     map[string]any   `json:"frame,omitempty"`     // media overlay frame: {width, color, radius}

	// Motion component items (kind=motion): a code-rendered template.
	ComponentID      string         `json:"componentId,omitempty"`
	ComponentVersion int            `json:"componentVersion,omitempty"`
	Params           map[string]any `json:"params,omitempty"`
	Seed             *float64       `json:"seed,omitempty"`

	// Shape items (kind=shape): geometry drawn inside the box.
	Shape    string         `json:"shape,omitempty"` // rect | ellipse | line | arrow
	Fill     string         `json:"fill,omitempty"`
	Gradient map[string]any `json:"gradient,omitempty"`
	Stroke   map[string]any `json:"stroke,omitempty"` // {width, color}
	Radius   *float64       `json:"radius,omitempty"`
	Rotate   *float64       `json:"rotate,omitempty"`
}

// ResolveSource resolves a timeline source argument: a directory holding
// index.tlml.html, or a path to the source file itself.
func ResolveSource(arg string) (file string, dir string, err error) {
	arg = pathx.Normalize(strings.TrimSpace(arg))
	if arg == "" {
		return "", "", errors.New("timeline source path is required")
	}
	info, err := os.Stat(arg)
	if err != nil {
		return "", "", err
	}
	if info.IsDir() {
		return filepath.Join(arg, DefaultSourceFile), arg, nil
	}
	return arg, filepath.Dir(arg), nil
}

// SourceDir returns the directory that relative clip sources resolve against.
func SourceDir(arg string) string {
	_, dir, err := ResolveSource(arg)
	if err != nil {
		return filepath.Dir(arg)
	}
	return dir
}

// Load reads and parses a timeline source (index.tlml.html or a directory).
func Load(arg string) (*Document, []string, error) {
	file, _, err := ResolveSource(arg)
	if err != nil {
		return nil, nil, err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, fmt.Errorf("read timeline: %w", err)
	}
	doc, warnings, err := ParseTLML(string(data))
	if err != nil {
		return nil, warnings, fmt.Errorf("%s: %w", file, err)
	}
	return doc, warnings, nil
}

// MaskCombineOf resolves how a mask joins the ones before it: add paints the
// shape, subtract cuts it away, intersect clips to the overlap. Masks written
// with only the legacy inverted flag read as subtract.
func MaskCombineOf(m Mask) string {
	switch m.Combine {
	case "add", "subtract", "intersect":
		return m.Combine
	}
	if m.Inverted {
		return "subtract"
	}
	return "add"
}

// MasksForClip returns the masks attached to one clip, in document order.
func (d *Document) MasksForClip(clipID string) []Mask {
	if clipID == "" {
		return nil
	}
	var out []Mask
	for _, m := range d.Masks {
		if m.ClipID == clipID {
			out = append(out, m)
		}
	}
	return out
}

// ClipSpeed returns the clip's effective playback speed (default 1, clamped 0.1..100).
func ClipSpeed(c *Clip) float64 {
	if c == nil || c.Speed <= 0 {
		return 1
	}
	return math.Min(100, math.Max(0.1, c.Speed))
}

const clipAdjacency = 1e-4

// TrackVolumeOf is the track's own sound level (0..1, default 1).
func TrackVolumeOf(track *Track) float64 {
	if track == nil || track.Volume == nil {
		return 1
	}
	return clampF(*track.Volume, 0, 1)
}

// TrackSoundSpan is the track's own audible span (first clip start to last end).
func TrackSoundSpan(track *Track) (start, end float64, ok bool) {
	if track == nil || len(track.Clips) == 0 {
		return 0, 0, false
	}
	start = math.Inf(1)
	end = math.Inf(-1)
	for _, clip := range track.Clips {
		if clip.At < start {
			start = clip.At
		}
		if clip.At+clip.For > end {
			end = clip.At + clip.For
		}
	}
	return start, end, end > start
}

func audioTransitionHalf(incoming, outgoing *Clip) float64 {
	if incoming == nil || outgoing == nil || incoming.AudioTransition == nil {
		return 0
	}
	kind, _ := incoming.AudioTransition["kind"].(string)
	if kind != "crossfade" {
		return 0
	}
	wanted := toFloat(incoming.AudioTransition["duration"])
	if wanted <= 0 {
		return 0
	}
	return math.Min(wanted/2, math.Min(incoming.For, outgoing.For))
}

// AudioTransitionHalves returns the crossfade half-lengths affecting clips[index]:
// fadeIn ramps the incoming head, fadeOut ramps the outgoing tail.
func AudioTransitionHalves(clips []Clip, index int) (fadeIn, fadeOut float64) {
	if index < 0 || index >= len(clips) {
		return 0, 0
	}
	clip := &clips[index]
	if clip.AudioTransition != nil {
		var previous *Clip
		for i := range clips {
			if i == index {
				continue
			}
			candidate := &clips[i]
			if math.Abs(candidate.At+candidate.For-clip.At) <= clipAdjacency {
				if previous == nil || candidate.At > previous.At {
					previous = candidate
				}
			}
		}
		if previous != nil {
			fadeIn = audioTransitionHalf(clip, previous)
		}
	}
	var next *Clip
	for i := range clips {
		if i == index {
			continue
		}
		candidate := &clips[i]
		if math.Abs(candidate.At-(clip.At+clip.For)) <= clipAdjacency && candidate.AudioTransition != nil {
			if next == nil || candidate.At < next.At {
				next = candidate
			}
		}
	}
	if next != nil {
		fadeOut = audioTransitionHalf(next, clip)
	}
	return fadeIn, fadeOut
}

// Validate checks the basic document contract.
func (d *Document) Validate() error {
	if d.Width <= 0 || d.Height <= 0 {
		return fmt.Errorf("timeline width and height are required")
	}
	for ti := range d.Tracks {
		track := &d.Tracks[ti]
		for ci, clip := range track.Clips {
			if strings.TrimSpace(clip.Src) == "" {
				return fmt.Errorf("track %d clip %d: src is required", ti, ci)
			}
			if clip.For <= 0 {
				return fmt.Errorf("track %d clip %d: for (duration) must be > 0", ti, ci)
			}
			if clip.AudioTransition != nil {
				kind, _ := clip.AudioTransition["kind"].(string)
				if !audioTransitionKinds[kind] {
					return fmt.Errorf("track %d clip %d: unknown audio transition kind %q", ti, ci, kind)
				}
				if toFloat(clip.AudioTransition["duration"]) <= 0 {
					return fmt.Errorf("track %d clip %d: audio transition duration must be > 0", ti, ci)
				}
			}
		}
		if err := normalizeStyleGradients(track.Style); err != nil {
			return fmt.Errorf("track %s: %w", firstNonEmpty(track.ID, fmt.Sprintf("%d", ti)), err)
		}
		for oi := range track.Overlays {
			ov := &track.Overlays[oi]
			if err := normalizeStyleGradients(ov.Style); err != nil {
				return fmt.Errorf("overlay %s: %w", firstNonEmpty(ov.ID, fmt.Sprintf("%d:%d", ti, oi)), err)
			}
		}
	}
	return nil
}

// Duration returns the end of the last clip or overlay in timeline seconds.
func (d *Document) Duration() float64 {
	maxEnd := 0.0
	for _, track := range d.Tracks {
		for _, clip := range track.Clips {
			if end := clip.At + clip.For; end > maxEnd {
				maxEnd = end
			}
		}
		for _, ov := range track.Overlays {
			if end := ov.At + ov.For; end > maxEnd {
				maxEnd = end
			}
		}
	}
	return maxEnd
}

var stillPattern = regexp.MustCompile(`(?i)\.(png|jpe?g|webp|gif|avif|bmp|tiff?|svg)$`)

// pictureFits are the ways a picture whose aspect ratio differs from the composition can fill it.
// "contain" (the default, like standard NLE fit-to-frame) letterboxes the whole picture inside
// the frame; "cover" fills the frame and crops the overflow; "fill" stretches it. contain is
// stored as absent.
var pictureFits = []string{"contain", "cover", "fill"}

func parsePictureFit(raw string) (string, error) {
	fit := strings.ToLower(strings.TrimSpace(raw))
	if fit == "" || fit == "contain" {
		return "", nil
	}
	if fit == "cover" || fit == "fill" {
		return fit, nil
	}
	return "", fmt.Errorf("%q must be contain, cover or fill", raw)
}

// IsStill reports whether the source looks like a still picture.
func IsStill(src string) bool { return stillPattern.MatchString(src) }

// ResolveSrc turns a clip source (relative path, absolute path, or asset:<id>)
// into an absolute file path.
// IsNetworkSrc reports whether src is an http(s) URL. Timeline sources must be
// local files or asset:<id> handles: rendering, probing and export all read
// local files, so a network URL would silently fail. Import/download remote
// media into the project first (vivat project media add).
func IsNetworkSrc(src string) bool {
	l := strings.ToLower(strings.TrimSpace(src))
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

// NetworkSrcError is the error returned when a network URL is used as a
// timeline source.
func NetworkSrcError(src string) error {
	return fmt.Errorf("timeline sources must be local files or asset:<id>, not a network URL (%s); import the media into the project first (vivat project media add <project> <path>)", src)
}

func ResolveSrc(baseDir, src string) string {
	src = strings.TrimSpace(src)
	if strings.HasPrefix(src, "asset:") {
		id := strings.TrimPrefix(src, "asset:")
		if p, err := assets.NewStore(config.Home()).BlobPath(id); err == nil {
			return p
		}
	}
	src = pathx.Normalize(src)
	if src != "" && !filepath.IsAbs(src) {
		return filepath.Join(baseDir, filepath.FromSlash(src))
	}
	return src
}

// RenderClips projects the document into the painter's clip list.
func (d *Document) RenderClips(baseDir string) []map[string]any {
	out := make([]map[string]any, 0)
	anySolo := false
	for i := range d.Tracks {
		if d.Tracks[i].Solo {
			anySolo = true
			break
		}
	}
	for trackIndex, track := range d.Tracks {
		trackGain := TrackVolumeOf(&track)
		spanStart, spanEnd, hasSpan := TrackSoundSpan(&track)
		for clipIndex, clip := range track.Clips {
			abs := ResolveSrc(baseDir, clip.Src)
			kind := "video"
			if track.Kind == "audio" {
				kind = "audio"
			} else if IsStill(abs) || strings.HasPrefix(assetMimeOf(clip.Src), "image/") {
				kind = "image"
			}
			item := map[string]any{
				"path":     abs,
				"in":       clip.In,
				"duration": clip.For,
				"start":    clip.At,
				"kind":     kind,
				"track":    trackIndex,
				"hidden":   track.Hidden,
			}
			// `hidden` drops a track's picture only; sound is controlled by muted/solo/volume. A
			// legacy hidden sound track (no hide control is offered for sound tracks) is treated
			// as silent, matching trackAudible in the preview.
			audible := !track.Muted && (!anySolo || track.Solo)
			if track.Kind == "audio" && track.Hidden {
				audible = false
			}
			clipLevel := 1.0
			if clip.Volume != nil {
				clipLevel = clampF(*clip.Volume, 0, 1)
			}
			if effective := clipLevel * trackGain; clip.Volume != nil || effective != 1 {
				item["volume"] = effective
			}
			if clip.Muted || !audible {
				item["muted"] = true
			}
			if clip.Fade != nil {
				if clip.Fade.FadeIn > 0 {
					item["fadeIn"] = clip.Fade.FadeIn
				}
				if clip.Fade.FadeOut > 0 {
					item["fadeOut"] = clip.Fade.FadeOut
				}
			}
			// Sound crossfade ramps and the track's own fades ride as separate factors so they
			// multiply with the clip's fade instead of replacing it.
			crossIn, crossOut := AudioTransitionHalves(track.Clips, clipIndex)
			if crossIn > 0 {
				item["audioFadeIn"] = crossIn
			}
			if crossOut > 0 {
				item["audioFadeOut"] = crossOut
			}
			if track.Fade != nil && hasSpan && (track.Fade.FadeIn > 0 || track.Fade.FadeOut > 0) {
				if track.Fade.FadeIn > 0 {
					item["trackFadeIn"] = track.Fade.FadeIn
				}
				if track.Fade.FadeOut > 0 {
					item["trackFadeOut"] = track.Fade.FadeOut
				}
				item["trackStart"] = spanStart
				item["trackEnd"] = spanEnd
			}
			if len(clip.Automation) > 0 {
				item["automation"] = clip.Automation
			}
			if clip.AudioEffect != nil {
				item["audioEffect"] = clip.AudioEffect
			}
			if clip.Transform != nil {
				item["transform"] = clip.Transform
			}
			if clip.Fit != "" {
				item["fit"] = clip.Fit
			}
			if clip.Opacity != nil {
				item["opacity"] = *clip.Opacity
			}
			if clip.BlendMode != "" {
				item["blendMode"] = clip.BlendMode
			}
			if clip.Crop != nil {
				item["crop"] = clip.Crop
			}
			if clip.Freeze {
				item["freeze"] = true
			}
			if clip.Effect != nil {
				item["effect"] = clip.Effect
			}
			if clip.Transition != nil {
				item["transition"] = clip.Transition
			}
			if clip.Speed > 0 {
				item["speed"] = clip.Speed
			}
			if len(clip.Keyframes) > 0 {
				item["keyframes"] = clip.Keyframes
			}
			if masks := d.MasksForClip(clip.ID); len(masks) > 0 {
				rendered := make([]map[string]any, 0, len(masks))
				for _, m := range masks {
					combine := MaskCombineOf(m)
					entry := map[string]any{
						"id": m.ID, "clipId": m.ClipID, "shape": m.Shape, "x": m.X, "y": m.Y, "width": m.W, "height": m.H,
						"feather": m.Feather, "expansion": m.Expansion, "combine": combine, "inverted": combine == "subtract", "opacity": m.Opacity,
					}
					if len(m.Points) > 0 {
						pts := make([]map[string]any, 0, len(m.Points))
						for _, p := range m.Points {
							pts = append(pts, map[string]any{"x": p.X, "y": p.Y})
						}
						entry["points"] = pts
					}
					if len(m.Keyframes) > 0 {
						entry["keyframes"] = m.Keyframes
					}
					rendered = append(rendered, entry)
				}
				item["masks"] = rendered
			}
			out = append(out, item)
		}
	}
	return out
}

// RenderOverlays projects caption/text/media overlays into the painter's format.
func (d *Document) RenderOverlays(baseDir string) []map[string]any {
	return d.renderOverlays(baseDir, false)
}

// RenderAudioOverlays projects the media overlays on hidden overlay tracks: `hidden` only drops
// their picture, so a sound-carrying picture-in-picture is still mixed (its own muted/volume
// decides).
func (d *Document) RenderAudioOverlays(baseDir string) []map[string]any {
	out := make([]map[string]any, 0)
	for _, item := range d.renderOverlays(baseDir, true) {
		if item["kind"] != "media" {
			continue
		}
		if src, ok := item["src"].(string); !ok || src == "" {
			continue
		}
		out = append(out, item)
	}
	return out
}

// renderOverlays projects the overlays of visible (hidden=false) or hidden (hidden=true) overlay
// tracks into the painter's format; the id fallback counts within that selection.
func (d *Document) renderOverlays(baseDir string, hidden bool) []map[string]any {
	out := make([]map[string]any, 0)
	for _, track := range d.Tracks {
		if track.Kind != "caption" && track.Kind != "text" && track.Kind != "graphics" {
			continue
		}
		if track.Hidden != hidden {
			continue
		}
		for i, ov := range track.Overlays {
			kind := ov.Kind
			if kind == "" {
				if track.Kind == "caption" {
					kind = "caption"
				} else {
					kind = "text"
				}
			}
			id := ov.ID
			if id == "" {
				id = fmt.Sprintf("ov-%d-%d", len(out), i)
			}
			item := map[string]any{
				"id":       id,
				"kind":     kind,
				"start":    ov.At,
				"duration": ov.For,
			}
			if ov.Text != "" {
				item["text"] = ov.Text
			}
			if ov.Src != "" {
				item["src"] = ResolveSrc(baseDir, ov.Src)
				if kind == "media" {
					if IsStill(ov.Src) || strings.HasPrefix(assetMimeOf(ov.Src), "image/") {
						item["srcType"] = "image"
					} else {
						item["srcType"] = "video"
					}
				}
			}
			if ov.In > 0 {
				item["in"] = ov.In
			}
			if ov.Box != nil {
				item["box"] = map[string]any{"x": ov.Box.X, "y": ov.Box.Y, "w": ov.Box.W, "h": ov.Box.H}
			}
			if ov.Preset != "" {
				item["preset"] = ov.Preset
			}
			style := map[string]any{}
			if track.Style != nil {
				for k, v := range track.Style {
					style[k] = v
				}
			}
			for k, v := range ov.Style {
				style[k] = v
			}
			if family, ok := style["fontFamily"].(string); ok && strings.TrimSpace(family) != "" {
				// Draw with the catalog family stack so an injected @font-face or an
				// installed copy of the same commercial-safe font both resolve.
				style["fontFamily"] = cssFontFamilyStack(family)
			}
			if len(style) > 0 {
				item["style"] = style
			}
			if ov.Opacity != nil {
				item["opacity"] = *ov.Opacity
			}
			if ov.BlendMode != "" {
				item["blendMode"] = ov.BlendMode
			}
			if ov.Volume != nil {
				item["volume"] = *ov.Volume
			}
			if ov.Muted != nil {
				item["muted"] = *ov.Muted
			}
			if ov.Animation != nil {
				item["animation"] = ov.Animation
			}
			if len(ov.Keyframes) > 0 {
				item["keyframes"] = ov.Keyframes
			}
			switch kind {
			case "motion":
				if ov.ComponentID != "" {
					item["componentId"] = ov.ComponentID
				}
				if ov.ComponentVersion > 0 {
					item["componentVersion"] = ov.ComponentVersion
				}
				if len(ov.Params) > 0 {
					item["params"] = ov.Params
				}
				if ov.Seed != nil {
					item["seed"] = *ov.Seed
				}
				if ov.Box == nil {
					if manifest, ok := MotionManifestFor(baseDir, ov.ComponentID); ok {
						if box := MotionDefaultBox(manifest); box != nil {
							item["box"] = map[string]any{"x": box.X, "y": box.Y, "w": box.W, "h": box.H}
						}
					}
				}
			case "shape":
				shape := ov.Shape
				if shape == "" {
					shape = "rect"
				}
				item["shape"] = shape
				if ov.Fill != "" {
					item["fill"] = ov.Fill
				}
				if ov.Gradient != nil {
					item["gradient"] = ov.Gradient
				}
				if ov.Stroke != nil {
					item["stroke"] = ov.Stroke
				}
				if ov.Radius != nil {
					item["radius"] = *ov.Radius
				}
				if ov.Rotate != nil {
					item["rotate"] = *ov.Rotate
				}
				if ov.Box == nil {
					item["box"] = map[string]any{"x": 0.1, "y": 0.3, "w": 0.8, "h": 0.4}
				}
			}
			if ov.Frame != nil {
				item["frame"] = ov.Frame
			}
			out = append(out, item)
		}
	}
	return out
}

// assetMimeOf returns the stored MIME type for an asset:<id> source ("" otherwise).
func assetMimeOf(src string) string {
	id, ok := strings.CutPrefix(strings.TrimSpace(src), "asset:")
	if !ok || id == "" {
		return ""
	}
	if a, err := assets.NewStore(config.Home()).Get(id); err == nil {
		return a.Mime
	}
	return ""
}
