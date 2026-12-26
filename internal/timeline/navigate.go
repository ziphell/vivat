package timeline

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// The navigation layer for agents working on a timeline: state is a summary
// already, so there is no outline to add — what was missing is go-to-definition
// for a single entity (state omits styling fields), a text search, a "what
// plays at time t" query and an asset/source reference lookup.

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

// TrackDetail is the full description of one track (the fields TrackSummary
// omits: language, style, locked).
type TrackDetail struct {
	ID       string         `json:"id,omitempty"`
	Kind     string         `json:"kind"`
	Language string         `json:"language,omitempty"`
	Style    map[string]any `json:"style,omitempty"`
	Muted    bool           `json:"muted,omitempty"`
	Solo     bool           `json:"solo,omitempty"`
	Locked   bool           `json:"locked,omitempty"`
	Hidden   bool           `json:"hidden,omitempty"`
	Volume   *float64       `json:"volume,omitempty"`
	Fade     *Fade          `json:"fade,omitempty"`
	Clips    int            `json:"clips"`
	Overlays int            `json:"overlays"`
}

// EntityView is the full definition of one timeline entity (clip, overlay,
// track or marker) with the place it sits in. Prev/Next are the neighbouring
// clip or overlay ids in the same track.
type EntityView struct {
	Kind      string       `json:"kind"` // clip | overlay | track | marker
	ID        string       `json:"id"`
	Track     int          `json:"track"` // clip / overlay: track index
	TrackID   string       `json:"trackId,omitempty"`
	TrackKind string       `json:"trackKind,omitempty"`
	Clip      *Clip        `json:"clip,omitempty"`
	Overlay   *Overlay     `json:"overlay,omitempty"`
	TrackInfo *TrackDetail `json:"trackInfo,omitempty"`
	Marker    *Marker      `json:"marker,omitempty"`
	Prev      string       `json:"prev,omitempty"`
	Next      string       `json:"next,omitempty"`
}

// ReadEntity resolves one timeline id to its full definition: a clip (every
// field summary leaves out — transform, crop, opacity, effect, keyframes,
// speed, transition, markers, generation, …), an overlay (text, src, box,
// preset, style, opacity, animation, keyframes, component, shape, …), a track
// (id, language, style, locked, …) or a marker.
func ReadEntity(doc *Document, id string) (*EntityView, error) {
	if doc == nil {
		return nil, fmt.Errorf("nil document")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, fmt.Errorf("id is required")
	}
	for ti := range doc.Tracks {
		t := &doc.Tracks[ti]
		for ci := range t.Clips {
			c := &t.Clips[ci]
			if c.ID != id {
				continue
			}
			cp := *c
			v := &EntityView{Kind: "clip", ID: id, Track: ti, TrackID: t.ID, TrackKind: t.Kind, Clip: &cp}
			if ci > 0 {
				v.Prev = t.Clips[ci-1].ID
			}
			if ci+1 < len(t.Clips) {
				v.Next = t.Clips[ci+1].ID
			}
			return v, nil
		}
		for oi := range t.Overlays {
			o := &t.Overlays[oi]
			if o.ID != id {
				continue
			}
			cp := *o
			v := &EntityView{Kind: "overlay", ID: id, Track: ti, TrackID: t.ID, TrackKind: t.Kind, Overlay: &cp}
			if oi > 0 {
				v.Prev = t.Overlays[oi-1].ID
			}
			if oi+1 < len(t.Overlays) {
				v.Next = t.Overlays[oi+1].ID
			}
			return v, nil
		}
	}
	for ti := range doc.Tracks {
		t := &doc.Tracks[ti]
		if t.ID != "" && t.ID == id {
			return &EntityView{Kind: "track", ID: id, Track: ti, TrackID: t.ID, TrackKind: t.Kind, TrackInfo: trackDetail(t, ti)}, nil
		}
	}
	// A numeric id selects a track by index when no other entity matched.
	if idx, err := strconv.Atoi(id); err == nil && idx >= 0 && idx < len(doc.Tracks) {
		t := &doc.Tracks[idx]
		return &EntityView{Kind: "track", ID: id, Track: idx, TrackID: t.ID, TrackKind: t.Kind, TrackInfo: trackDetail(t, idx)}, nil
	}
	for i := range doc.Markers {
		if doc.Markers[i].ID == id {
			cp := doc.Markers[i]
			return &EntityView{Kind: "marker", ID: id, Marker: &cp}, nil
		}
	}
	return nil, fmt.Errorf("id %q not found in clips, overlays, tracks or markers (state lists the ids)", id)
}

func trackDetail(t *Track, ti int) *TrackDetail {
	return &TrackDetail{
		ID: t.ID, Kind: t.Kind, Language: t.Language, Style: t.Style,
		Muted: t.Muted, Solo: t.Solo, Locked: t.Locked, Hidden: t.Hidden,
		Volume: t.Volume, Fade: t.Fade, Clips: len(t.Clips), Overlays: len(t.Overlays),
	}
}

// ---------------------------------------------------------------------------

// TimelineGrepOptions configures a literal text search over a timeline.
type TimelineGrepOptions struct {
	Pattern       string
	Kind          string // clip | overlay | marker | track ("" = all)
	CaseSensitive bool
	Limit         int // default 50, max 500
}

// TimelineGrepMatch is one match with its locator.
type TimelineGrepMatch struct {
	Kind      string  `json:"kind"` // clip | overlay | marker | track
	ID        string  `json:"id"`
	Track     int     `json:"track,omitempty"`
	TrackKind string  `json:"trackKind,omitempty"`
	Field     string  `json:"field,omitempty"`
	At        float64 `json:"at,omitempty"`
	For       float64 `json:"for,omitempty"`
	Snippet   string  `json:"snippet,omitempty"`
}

// TimelineGrepResult is the answer of a timeline text search.
type TimelineGrepResult struct {
	Pattern   string              `json:"pattern"`
	Total     int                 `json:"total"`
	Returned  int                 `json:"returned"`
	Truncated bool                `json:"truncated,omitempty"`
	Matches   []TimelineGrepMatch `json:"matches"`
}

const timelineGrepSnippetRadius = 28

func timelineGrepSnippet(text string, byteIdx, byteLen int) string {
	r := []rune(text)
	if byteIdx < 0 {
		byteIdx = 0
	}
	if byteIdx+byteLen > len(text) {
		byteLen = len(text) - byteIdx
	}
	before := len([]rune(text[:byteIdx]))
	matchRunes := len([]rune(text[byteIdx : byteIdx+byteLen]))
	lo := before - timelineGrepSnippetRadius
	if lo < 0 {
		lo = 0
	}
	hi := before + matchRunes + timelineGrepSnippetRadius
	if hi > len(r) {
		hi = len(r)
	}
	out := string(r[lo:hi])
	out = strings.ReplaceAll(out, "\n", " ")
	out = strings.ReplaceAll(out, "\r", " ")
	if lo > 0 {
		out = "…" + out
	}
	if hi < len(r) {
		out += "…"
	}
	return out
}

// GrepTimeline is a literal text search (case-insensitive by default) over
// the timeline's text: overlay text (captions, titles, …), overlay and clip
// sources, clip generation payloads and marker names (clip markers and
// timeline markers), plus entity ids and track ids. With Kind set only that
// entity kind is searched (clip | overlay | marker | track).
func GrepTimeline(doc *Document, opts TimelineGrepOptions) (*TimelineGrepResult, error) {
	if doc == nil {
		return nil, fmt.Errorf("nil document")
	}
	pattern := opts.Pattern
	if strings.TrimSpace(pattern) == "" {
		return nil, fmt.Errorf("pattern is required")
	}
	kind := strings.ToLower(strings.TrimSpace(opts.Kind))
	if kind != "" && kind != "clip" && kind != "overlay" && kind != "marker" && kind != "track" {
		return nil, fmt.Errorf("kind must be clip|overlay|marker|track (got %q)", opts.Kind)
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	needle := pattern
	if !opts.CaseSensitive {
		needle = strings.ToLower(pattern)
	}
	res := &TimelineGrepResult{Pattern: pattern, Matches: []TimelineGrepMatch{}}
	add := func(m TimelineGrepMatch) {
		if len(res.Matches) < limit {
			res.Matches = append(res.Matches, m)
		}
		res.Total++
	}
	check := func(kind, field, text, id string, track int, trackKind string, at, dur float64) {
		if text == "" {
			return
		}
		hay := text
		if !opts.CaseSensitive {
			hay = strings.ToLower(text)
		}
		idx := strings.Index(hay, needle)
		if idx < 0 {
			return
		}
		add(TimelineGrepMatch{
			Kind: kind, ID: id, Track: track, TrackKind: trackKind, Field: field,
			At: at, For: dur, Snippet: timelineGrepSnippet(text, idx, len(pattern)),
		})
	}
	want := func(k string) bool { return kind == "" || kind == k }
	for ti := range doc.Tracks {
		t := &doc.Tracks[ti]
		if want("track") {
			check("track", "id", t.ID, t.ID, ti, t.Kind, 0, 0)
		}
		if want("clip") {
			for ci := range t.Clips {
				c := &t.Clips[ci]
				check("clip", "id", c.ID, c.ID, ti, t.Kind, c.At, c.For)
				check("clip", "src", c.Src, c.ID, ti, t.Kind, c.At, c.For)
				for _, take := range c.Takes {
					check("clip", "takes", take, c.ID, ti, t.Kind, c.At, c.For)
				}
				if len(c.Generation) > 0 {
					if raw, err := json.Marshal(c.Generation); err == nil {
						check("clip", "generation", string(raw), c.ID, ti, t.Kind, c.At, c.For)
					}
				}
				for _, mk := range c.Markers {
					check("clip", "marker", mk.Name, c.ID, ti, t.Kind, c.At, c.For)
					check("clip", "marker", mk.Comment, c.ID, ti, t.Kind, c.At, c.For)
				}
			}
		}
		if want("overlay") {
			for oi := range t.Overlays {
				o := &t.Overlays[oi]
				check("overlay", "id", o.ID, o.ID, ti, t.Kind, o.At, o.For)
				check("overlay", "text", o.Text, o.ID, ti, t.Kind, o.At, o.For)
				check("overlay", "src", o.Src, o.ID, ti, t.Kind, o.At, o.For)
				check("overlay", "componentId", o.ComponentID, o.ID, ti, t.Kind, o.At, o.For)
			}
		}
	}
	if want("marker") {
		for i := range doc.Markers {
			m := &doc.Markers[i]
			check("marker", "id", m.ID, m.ID, 0, "", m.At, 0)
			check("marker", "name", m.Name, m.ID, 0, "", m.At, 0)
		}
	}
	res.Returned = len(res.Matches)
	res.Truncated = res.Total > res.Returned
	return res, nil
}

// ---------------------------------------------------------------------------

// AtItem is one clip or overlay playing at a given time.
type AtItem struct {
	Track     int     `json:"track"`
	TrackID   string  `json:"trackId,omitempty"`
	TrackKind string  `json:"trackKind"`
	Kind      string  `json:"kind"` // clip | overlay
	ID        string  `json:"id"`
	At        float64 `json:"at"`
	For       float64 `json:"for"`
	Offset    float64 `json:"offset"`    // seconds into the item
	Remaining float64 `json:"remaining"` // seconds until its end
	// SourceAt is the position inside the clip's own source media at this
	// moment (clips only: In + offset × speed).
	SourceAt float64 `json:"sourceAt"`
	Src      string  `json:"src,omitempty"`
	Text     string  `json:"text,omitempty"` // overlay text
}

// AtResult is the answer of "what plays at time t": every clip and overlay
// whose [at, at+for) interval contains t, per track.
type AtResult struct {
	Time  float64  `json:"time"`
	Items []AtItem `json:"items"`
}

// ItemsAt lists what is playing at timeline time t (seconds): clips and
// overlays with At <= t < At+For, ordered by track then start time, with the
// offset into the item, the remaining time and — for clips — the source
// position (in + offset × speed).
func ItemsAt(doc *Document, t float64) (*AtResult, error) {
	if doc == nil {
		return nil, fmt.Errorf("nil document")
	}
	if math.IsNaN(t) || t < 0 {
		return nil, fmt.Errorf("time must be >= 0 seconds")
	}
	res := &AtResult{Time: round3(t), Items: []AtItem{}}
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		for ci := range track.Clips {
			c := &track.Clips[ci]
			if c.At <= t && t < c.At+c.For {
				speed := c.Speed
				if speed <= 0 {
					speed = 1
				}
				offset := t - c.At
				res.Items = append(res.Items, AtItem{
					Track: ti, TrackID: track.ID, TrackKind: track.Kind, Kind: "clip", ID: c.ID,
					At: c.At, For: c.For, Offset: round3(offset), Remaining: round3(c.At + c.For - t),
					SourceAt: round3(c.In + offset*speed), Src: c.Src,
				})
			}
		}
		for oi := range track.Overlays {
			o := &track.Overlays[oi]
			if o.At <= t && t < o.At+o.For {
				res.Items = append(res.Items, AtItem{
					Track: ti, TrackID: track.ID, TrackKind: track.Kind, Kind: "overlay", ID: o.ID,
					At: o.At, For: o.For, Offset: round3(t - o.At), Remaining: round3(o.At + o.For - t),
					Src: o.Src, Text: o.Text,
				})
			}
		}
	}
	return res, nil
}

// ---------------------------------------------------------------------------

// TimelineRefItem is one clip/overlay that references a source (or the entity
// itself when the target names an entity id).
type TimelineRefItem struct {
	Kind      string  `json:"kind"` // clip | overlay | track | marker
	ID        string  `json:"id"`
	Track     int     `json:"track"`
	TrackKind string  `json:"trackKind,omitempty"`
	At        float64 `json:"at,omitempty"`
	For       float64 `json:"for,omitempty"`
	Src       string  `json:"src,omitempty"`
}

// TimelineRefsResult is the answer of a source/entity reference lookup.
type TimelineRefsResult struct {
	Target  string            `json:"target"`
	Matched string            `json:"matched"` // entity | src
	Refs    []TimelineRefItem `json:"refs"`
}

// BuildTimelineRefs finds where an id, asset or source is used: an entity id
// (clip / overlay / track / marker) resolves to that entity's place; any other
// target is matched as a case-insensitive substring of clip and overlay Src
// values (e.g. "asset:asset_ab12" or "intro.mp4").
func BuildTimelineRefs(doc *Document, target string) (*TimelineRefsResult, error) {
	if doc == nil {
		return nil, fmt.Errorf("nil document")
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return nil, fmt.Errorf("target is required (an entity id, asset:<id> or a source path fragment)")
	}
	// entity ids first (read's id space)
	if view, err := ReadEntity(doc, target); err == nil {
		item := TimelineRefItem{Kind: view.Kind, ID: view.ID, Track: view.Track, TrackKind: view.TrackKind}
		switch view.Kind {
		case "clip":
			item.At, item.For, item.Src = view.Clip.At, view.Clip.For, view.Clip.Src
		case "overlay":
			item.At, item.For, item.Src = view.Overlay.At, view.Overlay.For, view.Overlay.Src
		case "marker":
			item.At = view.Marker.At
		}
		return &TimelineRefsResult{Target: target, Matched: "entity", Refs: []TimelineRefItem{item}}, nil
	}
	res := &TimelineRefsResult{Target: target, Matched: "src", Refs: []TimelineRefItem{}}
	needle := strings.ToLower(target)
	for ti := range doc.Tracks {
		t := &doc.Tracks[ti]
		for ci := range t.Clips {
			c := &t.Clips[ci]
			if strings.Contains(strings.ToLower(c.Src), needle) {
				res.Refs = append(res.Refs, TimelineRefItem{Kind: "clip", ID: c.ID, Track: ti, TrackKind: t.Kind, At: c.At, For: c.For, Src: c.Src})
			}
		}
		for oi := range t.Overlays {
			o := &t.Overlays[oi]
			if strings.Contains(strings.ToLower(o.Src), needle) {
				res.Refs = append(res.Refs, TimelineRefItem{Kind: "overlay", ID: o.ID, Track: ti, TrackKind: t.Kind, At: o.At, For: o.For, Src: o.Src})
			}
		}
	}
	return res, nil
}
