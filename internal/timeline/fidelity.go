package timeline

import (
	"fmt"
	"strings"
)

// FidelityFeature is one item of what an NLE interchange can carry.
type FidelityFeature struct {
	Feature string `json:"feature"`
	Count   int    `json:"count"`
	How     string `json:"how"` // native | approximable | opaque
	Note    string `json:"note,omitempty"`
}

// FidelityReport classifies what the document carries into an NLE exchange.
type FidelityReport struct {
	Total        int               `json:"total"`
	Native       int               `json:"native"`
	Approximable int               `json:"approximable"`
	Opaque       int               `json:"opaque"`
	Features     []FidelityFeature `json:"features"`
	Bake         []BakeTarget      `json:"bake"`
}

// TimelineFidelity classifies a cut for plain-editor interchange (fcpxml,
// jianying, jianying-otio): native fields, approximable metadata, and what an
// NLE would have to have baked into media.
func TimelineFidelity(doc *Document) FidelityReport {
	clips := make([]*Clip, 0)
	items := make([]*Overlay, 0)
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		for ci := range track.Clips {
			clips = append(clips, &track.Clips[ci])
		}
		for oi := range track.Overlays {
			items = append(items, &track.Overlays[oi])
		}
	}
	features := make([]FidelityFeature, 0)
	push := func(feature string, count int, how, note string) {
		if count > 0 {
			features = append(features, FidelityFeature{Feature: feature, Count: count, How: how, Note: note})
		}
	}
	mutedAudioTracks := 0
	for _, track := range doc.Tracks {
		if track.Kind == "audio" && track.Muted {
			mutedAudioTracks++
		}
	}
	clipMarkers := 0
	clipsWithTakes, clipsWithBlend, itemsWithBlend := 0, 0, 0
	clipsWithGen, itemsVertical := 0, 0
	clipsWithVisual, clipsWithTransition, clipsWithCrop := 0, 0, 0
	clipsWithAudio, clipsWithKeyframes, clipsWithEffect := 0, 0, 0
	for _, clip := range clips {
		clipMarkers += len(clip.Markers)
		if len(clip.Takes) > 0 {
			clipsWithTakes++
		}
		if clip.BlendMode != "" {
			clipsWithBlend++
		}
		if clip.Generation != nil {
			clipsWithGen++
		}
		if clip.Transform != nil || clip.Opacity != nil {
			clipsWithVisual++
		}
		if clip.Transition != nil {
			clipsWithTransition++
		}
		if clip.Crop != nil {
			clipsWithCrop++
		}
		if clip.Volume != nil || clip.Muted || clip.Fade != nil || len(clip.Automation) > 0 || clip.Ducking != nil || clip.AudioEffect != nil {
			clipsWithAudio++
		}
		if len(clip.Keyframes) > 0 {
			clipsWithKeyframes++
		}
		if clip.Effect != nil {
			clipsWithEffect++
		}
	}
	for _, item := range items {
		if item.BlendMode != "" {
			itemsWithBlend++
		}
		if jyString(item.Style, "typesetting") == "vertical" {
			itemsVertical++
		}
	}
	push("track/clip timing (start, in, duration, speed windows)", len(clips), "native", "clip + gap on a track")
	push("clip sources", len(clips), "native", "external media reference")
	push("markers", len(doc.Markers), "approximable", "named points; depends on the NLE keeping them")
	push("clip markers", clipMarkers, "approximable", "source-time notes; OTIO exports them as Marker.2")
	push("clip takes", clipsWithTakes, "approximable", "alternate media references; depends on the NLE")
	push("blend modes", clipsWithBlend+itemsWithBlend, "opaque", "host must bake blend modes into media")
	push("generation provenance", clipsWithGen, "approximable", "prompt/model/params metadata only")
	push("vertical typesetting", itemsVertical, "opaque", "host must reflow vertical text")
	push("clip transforms & opacity", clipsWithVisual, "approximable", "metadata only — no standard field")
	push("transitions", clipsWithTransition, "approximable", "metadata only")
	push("crops", clipsWithCrop, "approximable", "metadata only")
	push("audio level / mute / fades / automation / ducking / tone", clipsWithAudio, "approximable", "metadata only")
	push("keyframe animation", clipsWithKeyframes, "opaque", "cannot interpolate placement; metadata only, host should bake for other NLEs")
	push("effects / grades", clipsWithEffect, "opaque", "host must bake these into media for a plain NLE")
	push("masks", len(doc.Masks), "opaque", "host must bake these into media for a plain NLE")
	push("caption / text / media overlays", len(items), "opaque", "carried as metadata on an item track; not part of the NLE core")
	push("standalone typed audio markers", mutedAudioTracks, "approximable", "track mute flag travels in metadata")

	sum := func(how string) int {
		total := 0
		for _, f := range features {
			if f.How == how {
				total += f.Count
			}
		}
		return total
	}
	total := 0
	for _, f := range features {
		total += f.Count
	}
	return FidelityReport{
		Total: total, Native: sum("native"), Approximable: sum("approximable"), Opaque: sum("opaque"),
		Features: features, Bake: BakeTargets(doc),
	}
}

// FormatFidelity renders the report as the compact human summary appended to
// interchange exports.
func FormatFidelity(report FidelityReport) string {
	lines := []string{fmt.Sprintf("Fidelity — %d native, %d approximable, %d opaque", report.Native, report.Approximable, report.Opaque)}
	for _, f := range report.Features {
		line := fmt.Sprintf("  [%s] %s ×%d", f.How, f.Feature, f.Count)
		if f.Note != "" {
			line += " — " + f.Note
		}
		lines = append(lines, line)
	}
	if len(report.Bake) > 0 {
		parts := make([]string, 0, len(report.Bake))
		for _, target := range report.Bake {
			parts = append(parts, fmt.Sprintf("%s %.2fs–%.2fs (%s)", target.ClipID, target.Start, target.Start+target.Duration, strings.Join(target.Features, ", ")))
		}
		lines = append(lines, "  bake-to-clip: "+strings.Join(parts, "; ")+" — run `vivat timeline bake` to render the cut as one clip")
	}
	return strings.Join(lines, "\n")
}
