package timeline

// CreatedIDs lists the ids a batch added, by entity kind. Ids are compared
// before/after, so an op that renamed or updated something is not counted.
type CreatedIDs struct {
	Tracks      []string `json:"tracks"`
	Clips       []string `json:"clips"`
	Overlays    []string `json:"overlays"`
	Markers     []string `json:"markers"`
	Masks       []string `json:"masks"`
	ClipMarkers []string `json:"clipMarkers"`
}

func emptyCreatedIDs() CreatedIDs {
	return CreatedIDs{
		Tracks:      []string{},
		Clips:       []string{},
		Overlays:    []string{},
		Markers:     []string{},
		Masks:       []string{},
		ClipMarkers: []string{},
	}
}

func (ids CreatedIDs) HasAny() bool {
	return len(ids.Tracks)+len(ids.Clips)+len(ids.Overlays)+len(ids.Markers)+len(ids.Masks)+len(ids.ClipMarkers) > 0
}

// CreatedIDsBetween diffs the ids present before and after one apply batch.
func CreatedIDsBetween(before, after *Document) CreatedIDs {
	out := emptyCreatedIDs()
	if after == nil {
		return out
	}
	tracks := map[string]bool{}
	clips := map[string]bool{}
	overlays := map[string]bool{}
	markers := map[string]bool{}
	masks := map[string]bool{}
	clipMarkers := map[string]bool{}
	if before != nil {
		for ti := range before.Tracks {
			track := &before.Tracks[ti]
			tracks[track.ID] = true
			for ci := range track.Clips {
				clip := &track.Clips[ci]
				clips[clip.ID] = true
				for mi := range clip.Markers {
					clipMarkers[clip.Markers[mi].ID] = true
				}
			}
			for oi := range track.Overlays {
				overlays[track.Overlays[oi].ID] = true
			}
		}
		for _, marker := range before.Markers {
			markers[marker.ID] = true
		}
		for _, mask := range before.Masks {
			masks[mask.ID] = true
		}
	}
	seen := func(set map[string]bool, id string) bool {
		if id == "" || set[id] {
			return true
		}
		set[id] = true
		return false
	}
	for ti := range after.Tracks {
		track := &after.Tracks[ti]
		if !seen(tracks, track.ID) {
			out.Tracks = append(out.Tracks, track.ID)
		}
		for ci := range track.Clips {
			clip := &track.Clips[ci]
			if !seen(clips, clip.ID) {
				out.Clips = append(out.Clips, clip.ID)
			}
			for mi := range clip.Markers {
				marker := clip.Markers[mi]
				if !seen(clipMarkers, marker.ID) {
					out.ClipMarkers = append(out.ClipMarkers, marker.ID)
				}
			}
		}
		for oi := range track.Overlays {
			overlay := track.Overlays[oi]
			if !seen(overlays, overlay.ID) {
				out.Overlays = append(out.Overlays, overlay.ID)
			}
		}
	}
	for _, marker := range after.Markers {
		if !seen(markers, marker.ID) {
			out.Markers = append(out.Markers, marker.ID)
		}
	}
	for _, mask := range after.Masks {
		if !seen(masks, mask.ID) {
			out.Masks = append(out.Masks, mask.ID)
		}
	}
	return out
}
