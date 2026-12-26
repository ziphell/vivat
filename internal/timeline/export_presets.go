package timeline

import (
	"math"
	"strings"
)

// ExportSettings are delivery encoder numbers. Omitted fields follow the document.
type ExportSettings struct {
	Width   int     `json:"width,omitempty"`
	Height  int     `json:"height,omitempty"`
	FPS     float64 `json:"fps,omitempty"`
	Bitrate int     `json:"bitrate,omitempty"` // bits per second; wins over Quality
	Quality string  `json:"quality,omitempty"` // low | medium | high | very-high
	// LoudnessTarget is the integrated loudness target in LUFS for the exported sound (0 = as
	// mixed). When set, the mix is measured as a whole, brought to this loudness and peak-limited
	// at -1 dBFS.
	LoudnessTarget float64 `json:"loudnessTarget,omitempty"`
}

// ExportPreset is one named bundle of delivery settings.
type ExportPreset struct {
	ID       string         `json:"id"`
	Label    string         `json:"label"`
	Hint     string         `json:"hint"`
	Settings ExportSettings `json:"settings"`
}

// ResolvedExportSettings is what the encoder actually receives.
type ResolvedExportSettings struct {
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	FPS            float64 `json:"fps"`
	Bitrate        int     `json:"bitrate,omitempty"`
	Quality        string  `json:"quality,omitempty"`
	LoudnessTarget float64 `json:"loudnessTarget,omitempty"`
}

var exportPresetList = []ExportPreset{
	{ID: "project", Label: "跟随工程", Hint: "用时间线自己的分辨率与帧率，画质高", Settings: ExportSettings{Quality: "high"}},
	{ID: "vertical", Label: "竖屏 1080×1920", Hint: "抖音 / 快手 / 视频号，30fps，6 Mbps", Settings: ExportSettings{Width: 1080, Height: 1920, FPS: 30, Bitrate: 6_000_000}},
	{ID: "vertical-lite", Label: "竖屏 720×1280", Hint: "轻量竖屏，30fps，2.5 Mbps", Settings: ExportSettings{Width: 720, Height: 1280, FPS: 30, Bitrate: 2_500_000}},
	{ID: "square", Label: "方形 1080×1080", Hint: "信息流方图，30fps，4 Mbps", Settings: ExportSettings{Width: 1080, Height: 1080, FPS: 30, Bitrate: 4_000_000}},
	{ID: "landscape", Label: "横屏 1920×1080", Hint: "横屏投放，30fps，6 Mbps", Settings: ExportSettings{Width: 1920, Height: 1080, FPS: 30, Bitrate: 6_000_000}},
	{ID: "sticker", Label: "表情包 512×512", Hint: "透明底动图，聊天表情常用尺寸，15fps", Settings: ExportSettings{Width: 512, Height: 512, FPS: 15, Quality: "medium"}},
	{ID: "sticker-small", Label: "表情包 240×240", Hint: "小尺寸轻量动图，12fps，体积更小", Settings: ExportSettings{Width: 240, Height: 240, FPS: 12, Quality: "low"}},
}

// ExportPresets returns the named delivery presets.
func ExportPresets() []ExportPreset {
	out := make([]ExportPreset, len(exportPresetList))
	copy(out, exportPresetList)
	return out
}

// FindExportPreset looks a preset up by id (case-insensitive).
func FindExportPreset(id string) (ExportPreset, bool) {
	for _, preset := range exportPresetList {
		if strings.EqualFold(preset.ID, id) {
			return preset, true
		}
	}
	return ExportPreset{}, false
}

const (
	exportMaxEdge    = 7680
	exportMinEdge    = 2
	exportMinBitrate = 100_000
	exportMaxBitrate = 100_000_000
	// Loudness targets outside this span (LUFS) are typos, not deliveries.
	exportMinLoudness = -40
	exportMaxLoudness = -5
)

func exportClampEdge(value, fallback int) int {
	chosen := fallback
	if value > 0 {
		chosen = value
	}
	even := int(math.Round(float64(chosen)/2)) * 2
	if even < exportMinEdge {
		even = exportMinEdge
	}
	if even > exportMaxEdge {
		even = exportMaxEdge
	}
	return even
}

func exportClampFPS(value, fallback float64) float64 {
	chosen := fallback
	if value > 0 {
		chosen = value
	}
	chosen = math.Round(chosen*1000) / 1000
	if chosen < 1 {
		chosen = 1
	}
	if chosen > 240 {
		chosen = 240
	}
	return chosen
}

// ResolveExportSettings turns "the document, plus what the caller asked for"
// into encoder numbers; explicit values win over a preset that carried them.
func ResolveExportSettings(doc *Document, settings ExportSettings) ResolvedExportSettings {
	docFPS := doc.FPS
	if docFPS <= 0 {
		docFPS = 30
	}
	out := ResolvedExportSettings{
		Width:  exportClampEdge(settings.Width, doc.Width),
		Height: exportClampEdge(settings.Height, doc.Height),
		FPS:    exportClampFPS(settings.FPS, docFPS),
	}
	if settings.Bitrate > 0 {
		b := int(math.Round(float64(settings.Bitrate)))
		if b < exportMinBitrate {
			b = exportMinBitrate
		}
		if b > exportMaxBitrate {
			b = exportMaxBitrate
		}
		out.Bitrate = b
	}
	if settings.Quality != "" {
		out.Quality = settings.Quality
	}
	if settings.LoudnessTarget != 0 && !math.IsNaN(settings.LoudnessTarget) && !math.IsInf(settings.LoudnessTarget, 0) {
		target := math.Round(settings.LoudnessTarget*10) / 10
		if target < exportMinLoudness {
			target = exportMinLoudness
		}
		if target > exportMaxLoudness {
			target = exportMaxLoudness
		}
		out.LoudnessTarget = target
	}
	return out
}

// SliceDocument returns the part of the cut inside [from, to], placed from 0.
// Clips crossing the range move their source window; masks, keyframes and
// volume automation stay anchored to the picture; a transition only survives
// when its clip's own head is inside the range.
func SliceDocument(doc *Document, from, to float64) *Document {
	start := math.Max(0, math.Min(from, to))
	end := math.Max(0, math.Max(from, to))
	length := end - start
	out := *doc
	out.Tracks = make([]Track, 0, len(doc.Tracks))
	if !(length > 0) {
		for _, track := range doc.Tracks {
			t := track
			t.Clips = []Clip{}
			t.Overlays = []Overlay{}
			out.Tracks = append(out.Tracks, t)
		}
		out.Markers = nil
		return &out
	}
	maskShifts := map[string][2]float64{}
	for _, track := range doc.Tracks {
		t := track
		t.Clips = make([]Clip, 0, len(track.Clips))
		for _, clip := range track.Clips {
			clipEnd := clip.At + clip.For
			overlapStart := math.Max(clip.At, start)
			overlapEnd := math.Min(clipEnd, end)
			duration := overlapEnd - overlapStart
			if duration < minClip-1e-9 {
				continue
			}
			head := overlapStart - clip.At
			tail := clipEnd - overlapEnd
			speed := ClipSpeed(&clip)
			if head > 1e-9 || duration < clip.For-1e-9 {
				maskShifts[clip.ID] = [2]float64{head, duration}
			}
			next := clip
			if len(clip.Keyframes) > 0 {
				kfs := make([]map[string]any, 0, len(clip.Keyframes))
				for _, kf := range clip.Keyframes {
					time := toFloat(kf["time"]) - head
					if time < -1e-9 || time > duration+1e-9 {
						continue
					}
					time = math.Min(duration, math.Max(0, time))
					cp := make(map[string]any, len(kf))
					for k, v := range kf {
						cp[k] = v
					}
					cp["time"] = time
					kfs = append(kfs, cp)
				}
				if len(kfs) > 0 {
					next.Keyframes = kfs
				} else {
					next.Keyframes = nil
				}
			}
			if len(clip.Automation) > 0 {
				pts := make([]VolumePoint, 0, len(clip.Automation))
				for _, p := range clip.Automation {
					time := p.Time - head
					if time < -1e-9 || time > duration+1e-9 {
						continue
					}
					time = math.Min(duration, math.Max(0, time))
					pts = append(pts, VolumePoint{Time: time, Value: p.Value})
				}
				if len(pts) > 0 {
					next.Automation = pts
				} else {
					next.Automation = nil
				}
			}
			if clip.Fade != nil {
				fadeIn := math.Max(0, clip.Fade.FadeIn-head)
				fadeOut := math.Max(0, clip.Fade.FadeOut-tail)
				if fadeIn > 0 || fadeOut > 0 {
					next.Fade = &Fade{FadeIn: fadeIn, FadeOut: fadeOut}
				} else {
					next.Fade = nil
				}
			}
			next.At = overlapStart - start
			if clip.Freeze {
				next.In = clip.In
			} else {
				next.In = clip.In + head*speed
			}
			next.For = duration
			if head > 1e-9 {
				next.Transition = nil
				next.AudioTransition = nil
			}
			t.Clips = append(t.Clips, next)
		}
		t.Overlays = make([]Overlay, 0, len(track.Overlays))
		for _, item := range track.Overlays {
			itemEnd := item.At + item.For
			overlapStart := math.Max(item.At, start)
			overlapEnd := math.Min(itemEnd, end)
			duration := overlapEnd - overlapStart
			if duration < minClip-1e-9 {
				continue
			}
			next := item
			next.At = overlapStart - start
			next.For = duration
			t.Overlays = append(t.Overlays, next)
		}
		out.Tracks = append(out.Tracks, t)
	}
	if doc.Markers != nil {
		markers := make([]Marker, 0)
		for _, marker := range doc.Markers {
			if marker.At < start-1e-9 || marker.At > end+1e-9 {
				continue
			}
			m := marker
			m.At = math.Max(0, marker.At-start)
			markers = append(markers, m)
		}
		out.Markers = markers
	}
	if doc.Masks != nil {
		masks := make([]Mask, 0, len(doc.Masks))
		for _, mask := range doc.Masks {
			move, ok := maskShifts[mask.ClipID]
			if !ok {
				masks = append(masks, mask)
				continue
			}
			shift, duration := move[0], move[1]
			if len(mask.Keyframes) == 0 {
				masks = append(masks, mask)
				continue
			}
			kfs := make([]map[string]any, 0, len(mask.Keyframes))
			for _, kf := range mask.Keyframes {
				time := toFloat(kf["time"]) - shift
				if time < -1e-9 || time > duration+1e-9 {
					continue
				}
				time = math.Min(duration, math.Max(0, time))
				cp := make(map[string]any, len(kf))
				for k, v := range kf {
					cp[k] = v
				}
				cp["time"] = time
				kfs = append(kfs, cp)
			}
			m := mask
			m.Keyframes = kfs
			masks = append(masks, m)
		}
		out.Masks = masks
	}
	pruneMasks(&out)
	return &out
}
