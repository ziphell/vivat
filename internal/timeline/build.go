package timeline

import (
	"fmt"
	"sort"
)

// buildIndex tracks the ids handed out during a Build so add_overlay /
// add_clip / add_marker stay O(1) instead of rescanning the whole document per
// op. Any other op may add, remove or rename ids, so the index is rebuilt
// lazily after one of those runs.
type buildIndex struct {
	doc      *Document
	dirty    bool
	overlay  map[string]bool
	clip     map[string]bool
	marker   map[string]bool
	overlayN int
	clipN    int
	markerN  int
}

func newBuildIndex(doc *Document) *buildIndex {
	ix := &buildIndex{doc: doc}
	ix.rebuild()
	return ix
}

func (ix *buildIndex) rebuild() {
	ix.overlay = map[string]bool{}
	ix.clip = map[string]bool{}
	ix.marker = map[string]bool{}
	for ti := range ix.doc.Tracks {
		t := &ix.doc.Tracks[ti]
		for ci := range t.Clips {
			if id := t.Clips[ci].ID; id != "" {
				ix.clip[id] = true
			}
		}
		for oi := range t.Overlays {
			if id := t.Overlays[oi].ID; id != "" {
				ix.overlay[id] = true
			}
		}
	}
	for i := range ix.doc.Markers {
		if id := ix.doc.Markers[i].ID; id != "" {
			ix.marker[id] = true
		}
	}
	ix.overlayN, ix.clipN, ix.markerN = 0, 0, 0
	ix.dirty = false
}

func (ix *buildIndex) ensure() {
	if ix.dirty {
		ix.rebuild()
	}
}

// next returns the next free "<prefix>-N" id (the same shape as nextID) and
// records it in used. The counter keeps it amortized O(1).
func (ix *buildIndex) next(used map[string]bool, n *int, prefix string) string {
	for {
		*n++
		id := fmt.Sprintf("%s-%d", prefix, *n)
		if !used[id] {
			used[id] = true
			return id
		}
	}
}

func (ix *buildIndex) pick(op Op, used map[string]bool, n *int, prefix, what string) (string, error) {
	ix.ensure()
	if id, ok := opString(op, "id"); ok {
		if used[id] {
			return "", fmt.Errorf("%s id %q is already in use", what, id)
		}
		used[id] = true
		return id, nil
	}
	return ix.next(used, n, prefix), nil
}

func (ix *buildIndex) overlayID(op Op) (string, error) {
	return ix.pick(op, ix.overlay, &ix.overlayN, "ov", "overlay")
}

func (ix *buildIndex) clipID(op Op) (string, error) {
	return ix.pick(op, ix.clip, &ix.clipN, "clip", "clip")
}

func (ix *buildIndex) markerID(op Op) (string, error) {
	return ix.pick(op, ix.marker, &ix.markerN, "marker", "marker")
}

// Build applies ops to doc in place and validates the result once at the end.
// It is the builder counterpart of Apply for callers that own doc exclusively
// and build it from scratch (e.g. the story → timeline projection): it does
// not clone the document, does not enforce MaxOpsPerApply, and the id checks
// of add_overlay / add_clip / add_marker are incremental, so a large build
// stays linear. On error doc may be left partially modified. Revision is
// bumped once.
func Build(doc *Document, ops []Op) ([]string, error) {
	return BuildWithOptions(doc, ops, ApplyOptions{})
}

// BuildWithOptions is Build with host services available to the ops.
func BuildWithOptions(doc *Document, ops []Op, opts ApplyOptions) ([]string, error) {
	if doc == nil {
		return nil, fmt.Errorf("nil document")
	}
	idx := newBuildIndex(doc)
	opts.index = idx
	markersTouched := false
	notes := make([]string, 0, len(ops))
	for i, op := range ops {
		name := opName(op)
		if name == "" {
			return nil, fmt.Errorf("operation %d: missing op name", i+1)
		}
		if err := applyOne(doc, name, op, &notes, opts); err != nil {
			return nil, fmt.Errorf("operation %d (%s): %w", i+1, name, err)
		}
		switch name {
		case "add_overlay", "add_clip", "add_track":
			// ids are tracked incrementally by the index
		case "add_marker":
			markersTouched = true
		default:
			// any other op may add, remove or rename ids: rebuild lazily
			idx.dirty = true
		}
	}
	if markersTouched {
		sort.SliceStable(doc.Markers, func(i, j int) bool { return doc.Markers[i].At < doc.Markers[j].At })
	}
	if err := doc.Validate(); err != nil {
		return nil, fmt.Errorf("result is invalid: %w", err)
	}
	doc.Revision++
	return notes, nil
}
