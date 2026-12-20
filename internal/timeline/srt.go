package timeline

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/subtitles"
)

// DefaultCaptionPreset is the overlay preset applied to imported subtitle cues
// (matches the bundled compositor's subtitle styling).
const DefaultCaptionPreset = "subtitle"

// ImportCuesOptions controls how subtitle cues become caption overlays.
type ImportCuesOptions struct {
	OffsetMs int64  // added to every cue time (may be negative; starts clamp to 0)
	Replace  bool   // drop existing caption overlays on caption tracks first
	Preset   string // overlay preset (default DefaultCaptionPreset)
}

// ImportCues appends subtitle cues to the first caption track (creating one
// when the document has none) on a copy of doc, bumps the revision and
// returns the new document. Multi-line cue text is flattened to one line;
// cues with empty text are skipped. The input document is not modified.
func ImportCues(doc *Document, cues []subtitles.Cue, opts ImportCuesOptions) (*Document, []string, error) {
	if len(cues) == 0 {
		return nil, nil, errors.New("no subtitle cues to import")
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, nil, err
	}
	var next Document
	if err := json.Unmarshal(raw, &next); err != nil {
		return nil, nil, err
	}
	notes := make([]string, 0, 4)
	if opts.Replace {
		removed := 0
		for ti := range next.Tracks {
			if next.Tracks[ti].Kind != "caption" {
				continue
			}
			kept := make([]Overlay, 0, len(next.Tracks[ti].Overlays))
			for _, ov := range next.Tracks[ti].Overlays {
				if captionOverlay(ov, next.Tracks[ti].Kind) {
					removed++
					continue
				}
				kept = append(kept, ov)
			}
			next.Tracks[ti].Overlays = kept
		}
		if removed > 0 {
			notes = append(notes, fmt.Sprintf("removed %d existing caption overlay(s)", removed))
		}
	}
	trackIndex := -1
	for ti := range next.Tracks {
		if next.Tracks[ti].Kind == "caption" {
			trackIndex = ti
			break
		}
	}
	if trackIndex < 0 {
		next.Tracks = append(next.Tracks, Track{Kind: "caption"})
		trackIndex = len(next.Tracks) - 1
		notes = append(notes, fmt.Sprintf("created caption track %d", trackIndex))
	}
	used := map[string]bool{}
	for _, track := range next.Tracks {
		for _, ov := range track.Overlays {
			if ov.ID != "" {
				used[ov.ID] = true
			}
		}
	}
	preset := strings.TrimSpace(opts.Preset)
	if preset == "" {
		preset = DefaultCaptionPreset
	}
	added := make([]Overlay, 0, len(cues))
	seq := 0
	for _, cue := range cues {
		text := subtitles.SingleLine(cue.Text)
		if text == "" {
			continue
		}
		start := cue.StartMs + opts.OffsetMs
		if start < 0 {
			start = 0
		}
		end := cue.EndMs + opts.OffsetMs
		if end <= start {
			end = start + 1
		}
		seq++
		id := fmt.Sprintf("cue_%d", seq)
		for used[id] {
			seq++
			id = fmt.Sprintf("cue_%d", seq)
		}
		used[id] = true
		added = append(added, Overlay{
			ID:     id,
			Kind:   "caption",
			Text:   text,
			At:     float64(start) / 1000.0,
			For:    float64(end-start) / 1000.0,
			Preset: preset,
		})
	}
	if len(added) == 0 {
		return nil, nil, errors.New("no subtitle cues with text")
	}
	next.Tracks[trackIndex].Overlays = append(next.Tracks[trackIndex].Overlays, added...)
	if err := next.Validate(); err != nil {
		return nil, nil, fmt.Errorf("result is invalid: %w", err)
	}
	next.Revision++
	notes = append(notes, fmt.Sprintf("imported %d cue(s) into caption track %d", len(added), trackIndex))
	return &next, notes, nil
}

// ExportCues collects the caption overlays of every caption track as
// subtitle cues, sorted by start time (ties by end time).
func ExportCues(doc *Document) []subtitles.Cue {
	cues := make([]subtitles.Cue, 0)
	for _, track := range doc.Tracks {
		if track.Kind != "caption" {
			continue
		}
		for _, ov := range track.Overlays {
			if !captionOverlay(ov, track.Kind) {
				continue
			}
			text := strings.TrimSpace(ov.Text)
			if text == "" {
				continue
			}
			cues = append(cues, subtitles.Cue{
				StartMs: msFromSeconds(ov.At),
				EndMs:   msFromSeconds(ov.At + ov.For),
				Text:    text,
			})
		}
	}
	sort.SliceStable(cues, func(i, j int) bool {
		if cues[i].StartMs != cues[j].StartMs {
			return cues[i].StartMs < cues[j].StartMs
		}
		return cues[i].EndMs < cues[j].EndMs
	})
	for i := range cues {
		cues[i].Index = i + 1
	}
	return cues
}

// captionOverlay reports whether an overlay on a track of kind trackKind is a
// caption (an empty Kind defaults to caption on caption tracks).
func captionOverlay(ov Overlay, trackKind string) bool {
	if ov.Kind != "" {
		return ov.Kind == "caption"
	}
	return trackKind == "caption"
}

func msFromSeconds(seconds float64) int64 {
	if seconds < 0 {
		return 0
	}
	return int64(math.Round(seconds * 1000))
}
