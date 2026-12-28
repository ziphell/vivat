package timeline

import (
	"fmt"
	"strconv"
	"strings"
)

// Summary is the JSON view of a timeline document used by the MCP tool and
// the local daemon (state / WebUI): settings, revision and every clip and
// overlay with the id edit ops address.
type Summary struct {
	Width      int              `json:"width"`
	Height     int              `json:"height"`
	FPS        float64          `json:"fps"`
	Revision   int              `json:"revision"`
	Duration   float64          `json:"duration"`
	MasterFade *Fade            `json:"masterFade,omitempty"`
	Tracks     []TrackSummary   `json:"tracks"`
	Clips      []ClipSummary    `json:"clips"`
	Overlays   []OverlaySummary `json:"overlays"`
	// Masks is the document-level mask list (always an array, never null).
	Masks   []Mask   `json:"masks"`
	Markers []Marker `json:"markers,omitempty"`
	// Filter echoes the narrowing applied by SummaryWithOptions (omitted for a
	// plain state); ClipsTotal/OverlaysTotal are the match counts before Limit.
	Filter            *SummaryFilter `json:"filter,omitempty"`
	ClipsTotal        int            `json:"clipsTotal,omitempty"`
	OverlaysTotal     int            `json:"overlaysTotal,omitempty"`
	ClipsTruncated    bool           `json:"clipsTruncated,omitempty"`
	OverlaysTruncated bool           `json:"overlaysTruncated,omitempty"`
}

// SummaryFilter echoes the options a summary was narrowed with.
type SummaryFilter struct {
	Track  string  `json:"track,omitempty"`
	Kind   string  `json:"kind,omitempty"`
	From   float64 `json:"from,omitempty"`
	To     float64 `json:"to,omitempty"`
	Limit  int     `json:"limit,omitempty"`
	NoText bool    `json:"noText,omitempty"`
}

// SummaryOptions narrows the summary for agents working on a long timeline:
// state is already a summary, but an hour-long cut with hundreds of captions
// is still a few hundred KB per call. All fields are optional.
type SummaryOptions struct {
	// Track restricts clip/overlay rows to one track (track id or numeric index).
	Track string
	// Kind restricts clip/overlay rows to tracks of one kind
	// (video|audio|image|caption|text|graphics).
	Kind string
	// From / To keep rows whose [at, at+for) overlaps the window (seconds;
	// 0 = open-ended side).
	From float64
	To   float64
	// Limit caps the number of clip rows and overlay rows returned (0 = all).
	Limit int
	// NoText omits overlay text bodies (captions/titles: use subtitles or srt
	// export / grep to read the text).
	NoText bool
}

func (o SummaryOptions) any() bool {
	return o.Track != "" || o.Kind != "" || o.From > 0 || o.To > 0 || o.Limit > 0 || o.NoText
}

// TrackSummary is one track row.
type TrackSummary struct {
	ID       string   `json:"id,omitempty"`
	Kind     string   `json:"kind"`
	Clips    int      `json:"clips"`
	Overlays int      `json:"overlays"`
	Hidden   bool     `json:"hidden,omitempty"`
	Muted    bool     `json:"muted,omitempty"`
	Solo     bool     `json:"solo,omitempty"`
	Volume   *float64 `json:"volume,omitempty"`
	Fade     *Fade    `json:"fade,omitempty"`
}

// ClipSummary is one clip row (id is what ops address). Fields that are
// unset stay omitted; transition, effect, masks, keyframes and the other
// picture/sound settings are echoed so state is a complete view (no need to
// read the TLML source to confirm an op landed).
type ClipSummary struct {
	ID              string           `json:"id"`
	Src             string           `json:"src"`
	At              float64          `json:"at"`
	In              float64          `json:"in,omitempty"`
	For             float64          `json:"for"`
	Track           int              `json:"track"`
	Volume          *float64         `json:"volume,omitempty"`
	Fade            *Fade            `json:"fade,omitempty"`
	Muted           bool             `json:"muted,omitempty"`
	Speed           float64          `json:"speed,omitempty"`
	Freeze          bool             `json:"freeze,omitempty"`
	Opacity         *float64         `json:"opacity,omitempty"`
	BlendMode       string           `json:"blendMode,omitempty"`
	Transform       map[string]any   `json:"transform,omitempty"`
	Crop            map[string]any   `json:"crop,omitempty"`
	Effect          map[string]any   `json:"effect,omitempty"`
	AudioEffect     map[string]any   `json:"audioEffect,omitempty"`
	Transition      map[string]any   `json:"transition,omitempty"`
	AudioTransition map[string]any   `json:"audioTransition,omitempty"`
	Keyframes       []map[string]any `json:"keyframes,omitempty"`
	Masks           []Mask           `json:"masks,omitempty"`
}

// OverlaySummary is one overlay row.
type OverlaySummary struct {
	ID          string           `json:"id"`
	Kind        string           `json:"kind"`
	Text        string           `json:"text,omitempty"`
	Src         string           `json:"src,omitempty"`
	Preset      string           `json:"preset,omitempty"`
	At          float64          `json:"at"`
	For         float64          `json:"for"`
	Track       int              `json:"track"`
	Box         *Box             `json:"box,omitempty"`
	Style       map[string]any   `json:"style,omitempty"`
	Opacity     *float64         `json:"opacity,omitempty"`
	BlendMode   string           `json:"blendMode,omitempty"`
	Animation   map[string]any   `json:"animation,omitempty"`
	Keyframes   []map[string]any `json:"keyframes,omitempty"`
	Frame       map[string]any   `json:"frame,omitempty"`
	ComponentID string           `json:"componentId,omitempty"`
	Params      map[string]any   `json:"params,omitempty"`
	Shape       string           `json:"shape,omitempty"`
	Fill        string           `json:"fill,omitempty"`
	Stroke      map[string]any   `json:"stroke,omitempty"`
	Gradient    map[string]any   `json:"gradient,omitempty"`
	Radius      *float64         `json:"radius,omitempty"`
	Rotate      *float64         `json:"rotate,omitempty"`
}

// Summary projects the document for state answers.
func (d *Document) Summary() Summary {
	s, _ := d.SummaryWithOptions(SummaryOptions{})
	return s
}

// resolveTrackFilter returns the track index selected by a track id or numeric
// index, or -1 when no track filter is set.
func resolveTrackFilter(d *Document, track string) (int, error) {
	track = strings.TrimSpace(track)
	if track == "" {
		return -1, nil
	}
	for ti := range d.Tracks {
		if d.Tracks[ti].ID != "" && d.Tracks[ti].ID == track {
			return ti, nil
		}
	}
	if idx, err := strconv.Atoi(track); err == nil {
		if idx >= 0 && idx < len(d.Tracks) {
			return idx, nil
		}
		return -1, fmt.Errorf("track %q: index out of range (0..%d)", track, len(d.Tracks)-1)
	}
	return -1, fmt.Errorf("track %q not found (use a track id or index)", track)
}

func validTrackKind(kind string) bool {
	switch kind {
	case "video", "audio", "image", "caption", "text", "graphics":
		return true
	}
	return false
}

// SummaryWithOptions is Summary narrowed by SummaryOptions: the Tracks index
// stays complete (counts per track), while the Clips / Overlays rows are
// filtered by track / kind / time window and capped by Limit. A non-default
// option echoes into Filter and the match counts.
func (d *Document) SummaryWithOptions(opts SummaryOptions) (Summary, error) {
	if opts.From < 0 || opts.To < 0 {
		return Summary{}, fmt.Errorf("from/to must be >= 0")
	}
	if opts.From > 0 && opts.To > 0 && opts.To <= opts.From {
		return Summary{}, fmt.Errorf("to must be greater than from")
	}
	trackIdx, err := resolveTrackFilter(d, opts.Track)
	if err != nil {
		return Summary{}, err
	}
	kind := strings.ToLower(strings.TrimSpace(opts.Kind))
	if kind != "" && !validTrackKind(kind) {
		return Summary{}, fmt.Errorf("kind must be video|audio|image|caption|text|graphics (got %q)", opts.Kind)
	}
	if opts.Limit < 0 {
		return Summary{}, fmt.Errorf("limit must be >= 0")
	}
	s := Summary{
		Width:      d.Width,
		Height:     d.Height,
		FPS:        d.FPS,
		Revision:   d.Revision,
		Duration:   d.Duration(),
		MasterFade: d.MasterFade,
		Tracks:     make([]TrackSummary, 0, len(d.Tracks)),
		Clips:      make([]ClipSummary, 0),
		Overlays:   make([]OverlaySummary, 0),
		Masks:      append([]Mask{}, d.Masks...),
		Markers:    d.Markers,
	}
	for ti, t := range d.Tracks {
		s.Tracks = append(s.Tracks, TrackSummary{
			ID: t.ID, Kind: t.Kind, Clips: len(t.Clips), Overlays: len(t.Overlays), Hidden: t.Hidden,
			Muted: t.Muted, Solo: t.Solo, Volume: t.Volume, Fade: t.Fade,
		})
		if trackIdx >= 0 && ti != trackIdx {
			continue
		}
		if kind != "" && t.Kind != kind {
			continue
		}
		for _, c := range t.Clips {
			if !overlapsWindow(c.At, c.For, opts.From, opts.To) {
				continue
			}
			s.Clips = append(s.Clips, ClipSummary{
				ID: c.ID, Src: c.Src, At: c.At, In: c.In, For: c.For, Track: ti,
				Volume: c.Volume, Fade: c.Fade, Muted: c.Muted, Speed: c.Speed, Freeze: c.Freeze,
				Opacity: c.Opacity, BlendMode: c.BlendMode, Transform: c.Transform, Crop: c.Crop,
				Effect: c.Effect, AudioEffect: c.AudioEffect, Transition: c.Transition,
				AudioTransition: c.AudioTransition, Keyframes: c.Keyframes,
				Masks: d.MasksForClip(c.ID),
			})
		}
		for _, o := range t.Overlays {
			if !overlapsWindow(o.At, o.For, opts.From, opts.To) {
				continue
			}
			row := OverlaySummary{
				ID: o.ID, Kind: o.Kind, At: o.At, For: o.For, Track: ti,
				Src: o.Src, Preset: o.Preset, Box: o.Box, Style: o.Style, Opacity: o.Opacity,
				BlendMode: o.BlendMode, Animation: o.Animation, Keyframes: o.Keyframes, Frame: o.Frame,
				ComponentID: o.ComponentID, Params: o.Params, Shape: o.Shape, Fill: o.Fill,
				Stroke: o.Stroke, Gradient: o.Gradient, Radius: o.Radius, Rotate: o.Rotate,
			}
			if !opts.NoText {
				row.Text = o.Text
			}
			s.Overlays = append(s.Overlays, row)
		}
	}
	if opts.any() {
		s.Filter = &SummaryFilter{Track: opts.Track, Kind: kind, From: opts.From, To: opts.To, Limit: opts.Limit, NoText: opts.NoText}
		s.ClipsTotal = len(s.Clips)
		s.OverlaysTotal = len(s.Overlays)
		if opts.Limit > 0 {
			if len(s.Clips) > opts.Limit {
				s.Clips = s.Clips[:opts.Limit]
				s.ClipsTruncated = true
			}
			if len(s.Overlays) > opts.Limit {
				s.Overlays = s.Overlays[:opts.Limit]
				s.OverlaysTruncated = true
			}
		}
	}
	return s, nil
}

// overlapsWindow reports whether [at, at+for) intersects the [from, to) window
// (0 = open-ended side).
func overlapsWindow(at, dur, from, to float64) bool {
	if from > 0 && at+dur <= from {
		return false
	}
	if to > 0 && at >= to {
		return false
	}
	return true
}
