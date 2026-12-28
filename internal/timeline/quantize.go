package timeline

import (
	"math"
	"sort"
	"strconv"
)

// SnapToFrame rounds a moment to the given frame grid. The epsilon keeps a
// value mathematically on a half-frame boundary from falling to the lower
// frame because of float error.
func SnapToFrame(seconds, fps float64) float64 {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || math.IsNaN(fps) || fps <= 0 {
		return seconds
	}
	return math.Round(seconds*fps+1e-9) / fps
}

// QuantizeDocument puts every timeline time on the frame grid: clip edges,
// cue windows, keyframes, volume points, transitions, markers and mask
// keyframes; a duration never becomes zero frames. Running it again is a no-op.
func QuantizeDocument(doc *Document) *Document {
	fps := doc.FPS
	if fps < 1 {
		fps = 1
	}
	frame := 1 / fps
	snap := func(value float64) float64 { return SnapToFrame(value, fps) }
	snapDuration := func(value float64) float64 {
		if snapped := snap(value); snapped > frame {
			return snapped
		}
		return frame
	}
	out := *doc
	out.Tracks = make([]Track, len(doc.Tracks))
	for ti := range doc.Tracks {
		track := doc.Tracks[ti]
		clips := make([]Clip, len(track.Clips))
		for ci := range track.Clips {
			clip := track.Clips[ci]
			if len(clip.Keyframes) > 0 {
				byTime := map[string]map[string]any{}
				for _, kf := range clip.Keyframes {
					time := snap(toFloat(kf["time"]))
					cp := make(map[string]any, len(kf))
					for k, v := range kf {
						cp[k] = v
					}
					cp["time"] = time
					byTime[strconv.FormatFloat(time, 'f', 6, 64)] = cp
				}
				keys := make([]float64, 0, len(byTime))
				for k := range byTime {
					if f, err := strconv.ParseFloat(k, 64); err == nil {
						keys = append(keys, f)
					}
				}
				sort.Float64s(keys)
				kfs := make([]map[string]any, 0, len(keys))
				for _, k := range keys {
					kfs = append(kfs, byTime[strconv.FormatFloat(k, 'f', 6, 64)])
				}
				clip.Keyframes = kfs
			}
			if len(clip.Automation) > 0 {
				pts := make([]VolumePoint, len(clip.Automation))
				for i, p := range clip.Automation {
					pts[i] = VolumePoint{Time: snap(p.Time), Value: p.Value}
				}
				clip.Automation = pts
			}
			clip.At = math.Max(0, snap(clip.At))
			clip.For = snapDuration(clip.For)
			if clip.Transition != nil {
				tr := make(map[string]any, len(clip.Transition))
				for k, v := range clip.Transition {
					tr[k] = v
				}
				tr["duration"] = snapDuration(toFloat(clip.Transition["duration"]))
				clip.Transition = tr
			}
			if clip.AudioTransition != nil {
				at := make(map[string]any, len(clip.AudioTransition))
				for k, v := range clip.AudioTransition {
					at[k] = v
				}
				at["duration"] = snapDuration(toFloat(clip.AudioTransition["duration"]))
				clip.AudioTransition = at
			}
			clips[ci] = clip
		}
		track.Clips = clips
		// Touching clips are one cut: after snapping each edge on its own, the
		// shared cut can drift by a frame (an overlap or a sub-frame gap). Snap
		// the shared edge so adjacent clips stay butt-joined and check stays clean.
		if len(clips) > 1 {
			type span struct {
				idx     int
				at, end float64
			}
			spans := make([]span, len(clips))
			for ci := range track.Clips {
				spans[ci] = span{idx: ci, at: track.Clips[ci].At, end: track.Clips[ci].At + track.Clips[ci].For}
			}
			sort.SliceStable(spans, func(i, j int) bool { return spans[i].at < spans[j].at })
			for k := 1; k < len(spans); k++ {
				prev, cur := spans[k-1], spans[k]
				if math.Abs(prev.end-cur.at) > 1e-4 {
					continue
				}
				p := &track.Clips[prev.idx]
				c := &track.Clips[cur.idx]
				if want := c.At - p.At; want >= frame && math.Abs(want-p.For) > 1e-9 {
					p.For = want
				}
				// later spans compare against the adjusted end
				spans[k-1].end = p.At + p.For
			}
		}
		if track.Fade != nil {
			f := *track.Fade
			f.FadeIn = math.Max(0, snap(f.FadeIn))
			f.FadeOut = math.Max(0, snap(f.FadeOut))
			track.Fade = &f
		}
		overlays := make([]Overlay, len(track.Overlays))
		for oi := range track.Overlays {
			ov := track.Overlays[oi]
			ov.At = math.Max(0, snap(ov.At))
			ov.For = snapDuration(ov.For)
			overlays[oi] = ov
		}
		track.Overlays = overlays
		out.Tracks[ti] = track
	}
	if doc.MasterFade != nil {
		f := *doc.MasterFade
		f.FadeIn = math.Max(0, snap(f.FadeIn))
		f.FadeOut = math.Max(0, snap(f.FadeOut))
		out.MasterFade = &f
	}
	if doc.Markers != nil {
		markers := make([]Marker, len(doc.Markers))
		for i, marker := range doc.Markers {
			marker.At = math.Max(0, snap(marker.At))
			markers[i] = marker
		}
		out.Markers = markers
	}
	if doc.Masks != nil {
		masks := make([]Mask, len(doc.Masks))
		for i, mask := range doc.Masks {
			if len(mask.Keyframes) > 0 {
				byTime := map[string]map[string]any{}
				for _, kf := range mask.Keyframes {
					time := math.Max(0, snap(toFloat(kf["time"])))
					cp := make(map[string]any, len(kf))
					for k, v := range kf {
						cp[k] = v
					}
					cp["time"] = time
					byTime[strconv.FormatFloat(time, 'f', 6, 64)] = cp
				}
				keys := make([]float64, 0, len(byTime))
				for k := range byTime {
					if f, err := strconv.ParseFloat(k, 64); err == nil {
						keys = append(keys, f)
					}
				}
				sort.Float64s(keys)
				kfs := make([]map[string]any, 0, len(keys))
				for _, k := range keys {
					kfs = append(kfs, byTime[strconv.FormatFloat(k, 'f', 6, 64)])
				}
				mask.Keyframes = kfs
			}
			masks[i] = mask
		}
		out.Masks = masks
	}
	return &out
}
