package timeline

import (
	"errors"
	"math"
	"sort"
	"strings"
)

// BakeOptions describes collapsing a cut (or a range of it) into one clip that
// points at the rendered media. Every grade, mask and keyframe is already in
// the rendered pixels and sound, so the new document carries a plain clip.
type BakeOptions struct {
	Src      string
	Start    float64
	End      float64
	HasRange bool
	Name     string
	ClipID   string
}

// BakeToClip turns a document plus the baked media path into a one-clip
// timeline: timeline markers become clip markers, masks and grades are dropped,
// and the composition keeps the document's own settings.
func BakeToClip(doc *Document, opts BakeOptions) (*Document, error) {
	if doc == nil {
		return nil, errors.New("bake needs a timeline document")
	}
	src := strings.TrimSpace(opts.Src)
	if src == "" {
		return nil, errors.New("bake needs the rendered media path")
	}
	total := doc.Duration()
	from, to := 0.0, total
	if opts.HasRange {
		from, to = opts.Start, opts.End
	}
	if math.IsNaN(from) || math.IsNaN(to) || math.IsInf(from, 0) || math.IsInf(to, 0) || from < 0 || !(to > from) {
		return nil, errors.New("bake range needs 0 <= start < end")
	}
	sliced := doc
	if from > 0 || to < total {
		sliced = SliceDocument(doc, from, to)
	}
	duration := sliced.Duration()
	if !(duration > 0) {
		return nil, errors.New("the baked range has no clips or items")
	}
	markers := make([]ClipMarker, 0, len(doc.Markers))
	for _, marker := range doc.Markers {
		if marker.At < from-1e-6 || marker.At > from+duration+1e-6 {
			continue
		}
		at := math.Min(duration, math.Max(0, marker.At-from))
		markers = append(markers, ClipMarker{ID: marker.ID, Time: at, Name: marker.Name})
	}
	sort.SliceStable(markers, func(i, j int) bool { return markers[i].Time < markers[j].Time })
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = strings.TrimSpace(doc.Name + " (baked)")
	}
	clipID := strings.TrimSpace(opts.ClipID)
	if clipID == "" {
		clipID = "clip-baked"
	}
	clip := Clip{ID: clipID, Src: src, At: 0, In: 0, For: duration}
	if len(markers) > 0 {
		clip.Markers = markers
	}
	return &Document{
		Name:     name,
		Width:    doc.Width,
		Height:   doc.Height,
		FPS:      doc.FPS,
		Revision: 1,
		Tracks: []Track{{
			ID:    "video-1",
			Kind:  "video",
			Clips: []Clip{clip},
		}},
	}, nil
}

// BakeTarget is one clip whose look a plain NLE cannot carry without baking.
type BakeTarget struct {
	ClipID   string   `json:"clipId"`
	Start    float64  `json:"start"`
	Duration float64  `json:"duration"`
	Features []string `json:"features"`
}

// BakeTargets lists the clips that carry keyframes, grades, masks or blend
// modes. Handing these to another NLE needs a bake; plain clips can travel as
// references.
func BakeTargets(doc *Document) []BakeTarget {
	if doc == nil {
		return []BakeTarget{}
	}
	masked := map[string]bool{}
	for _, mask := range doc.Masks {
		masked[mask.ClipID] = true
	}
	targets := make([]BakeTarget, 0)
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		for ci := range track.Clips {
			clip := &track.Clips[ci]
			features := make([]string, 0, 4)
			if len(clip.Keyframes) > 0 {
				features = append(features, "keyframes")
			}
			if clip.Effect != nil {
				features = append(features, "effect")
			}
			if masked[clip.ID] {
				features = append(features, "mask")
			}
			if clip.BlendMode != "" && clip.BlendMode != "normal" {
				features = append(features, "blend")
			}
			if len(features) > 0 {
				targets = append(targets, BakeTarget{ClipID: clip.ID, Start: clip.At, Duration: clip.For, Features: features})
			}
		}
	}
	return targets
}
