// Package timeline implements vivat's cut documents — a trimmed subset of the
// Craft Agents timeline model — and renders single frames through the Chromium
// render host using Craft's canvas compositor bundle (Apache-2.0, see NOTICE).
package timeline

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

// Document is a timeline source document (index.tlml.html): composition settings + tracks.
type Document struct {
	Version  int     `json:"version,omitempty"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	FPS      float64 `json:"fps,omitempty"`
	Revision int     `json:"revision,omitempty"`
	Tracks   []Track `json:"tracks"`
}

// Track is a lane of clips (media tracks) or overlays (caption/text/graphics).
type Track struct {
	Kind     string    `json:"kind"` // video | audio | image | caption | text | graphics
	Name     string    `json:"name,omitempty"`
	Hidden   bool      `json:"hidden,omitempty"`
	Clips    []Clip    `json:"clips,omitempty"`
	Overlays []Overlay `json:"overlays,omitempty"`
}

// Clip is one piece of media on a track.
type Clip struct {
	ID         string           `json:"id,omitempty"`
	Src        string           `json:"src"` // relative to the timeline file, absolute, or asset:<id>
	At         float64          `json:"at"`  // timeline seconds
	In         float64          `json:"in,omitempty"`
	For        float64          `json:"for"` // duration in seconds
	Speed      float64          `json:"speed,omitempty"`
	Opacity    *float64         `json:"opacity,omitempty"`
	Transform  map[string]any   `json:"transform,omitempty"`
	Freeze     bool             `json:"freeze,omitempty"`
	BlendMode  string           `json:"blendMode,omitempty"`
	Crop       map[string]any   `json:"crop,omitempty"`
	Effect     map[string]any   `json:"effect,omitempty"`
	Transition map[string]any   `json:"transition,omitempty"`
	Keyframes  []map[string]any `json:"keyframes,omitempty"`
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
	ID      string         `json:"id,omitempty"`
	Kind    string         `json:"kind"` // caption | text | media
	Text    string         `json:"text,omitempty"`
	Src     string         `json:"src,omitempty"`
	At      float64        `json:"at"`
	For     float64        `json:"for"`
	In      float64        `json:"in,omitempty"`
	Box     *Box           `json:"box,omitempty"`
	Preset  string         `json:"preset,omitempty"`
	Style   map[string]any `json:"style,omitempty"`
	Opacity *float64       `json:"opacity,omitempty"`
}

// ResolveSource resolves a timeline source argument: a directory holding
// index.tlml.html, or a path to the source file itself.
func ResolveSource(arg string) (file string, dir string, err error) {
	arg = strings.TrimSpace(arg)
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

// Validate checks the basic document contract.
func (d *Document) Validate() error {
	if d.Width <= 0 || d.Height <= 0 {
		return fmt.Errorf("timeline width and height are required")
	}
	for ti, track := range d.Tracks {
		for ci, clip := range track.Clips {
			if strings.TrimSpace(clip.Src) == "" {
				return fmt.Errorf("track %d clip %d: src is required", ti, ci)
			}
			if clip.For <= 0 {
				return fmt.Errorf("track %d clip %d: for (duration) must be > 0", ti, ci)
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

// IsStill reports whether the source looks like a still picture.
func IsStill(src string) bool { return stillPattern.MatchString(src) }

// ResolveSrc turns a clip source (relative path, absolute path, or asset:<id>)
// into an absolute file path.
func ResolveSrc(baseDir, src string) string {
	src = strings.TrimSpace(src)
	if strings.HasPrefix(src, "asset:") {
		id := strings.TrimPrefix(src, "asset:")
		if p, err := assets.NewStore(config.Home()).BlobPath(id); err == nil {
			return p
		}
	}
	if src != "" && !filepath.IsAbs(src) {
		return filepath.Join(baseDir, filepath.FromSlash(src))
	}
	return src
}

// RenderClips projects the document into the painter's clip list.
func (d *Document) RenderClips(baseDir string) []map[string]any {
	out := make([]map[string]any, 0)
	for trackIndex, track := range d.Tracks {
		for _, clip := range track.Clips {
			abs := ResolveSrc(baseDir, clip.Src)
			kind := "video"
			if track.Kind == "audio" {
				kind = "audio"
			} else if IsStill(abs) {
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
			if clip.Transform != nil {
				item["transform"] = clip.Transform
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
			out = append(out, item)
		}
	}
	return out
}

// RenderOverlays projects caption/text/media overlays into the painter's format.
func (d *Document) RenderOverlays(baseDir string) []map[string]any {
	out := make([]map[string]any, 0)
	for _, track := range d.Tracks {
		if track.Kind != "caption" && track.Kind != "text" && track.Kind != "graphics" {
			continue
		}
		if track.Hidden {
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
			if ov.Style != nil {
				item["style"] = ov.Style
			}
			if ov.Opacity != nil {
				item["opacity"] = *ov.Opacity
			}
			out = append(out, item)
		}
	}
	return out
}
