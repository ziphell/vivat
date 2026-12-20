package timeline

import (
	_ "embed"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Craft Agents' browser preview runtime (Apache-2.0, Copyright Craft Docs Ltd.; see NOTICE).
//
//go:embed pages/timeline-runtime.js
var timelineRuntimeJS []byte

//go:embed pages/timeline-three.js
var timelineThreeJS []byte

// RuntimeJS returns the embedded browser runtime script.
func RuntimeJS() []byte { return timelineRuntimeJS }

// ThreeRuntimeJS returns the optional Three.js runtime script.
func ThreeRuntimeJS() []byte { return timelineThreeJS }

// PreviewInfo is the answer of PreparePreview.
type PreviewInfo struct {
	Source  string `json:"source"`
	Runtime string `json:"runtime"`
	Three   string `json:"three,omitempty"`
	URL     string `json:"url"`
	Page    string `json:"page,omitempty"` // wrapper page when the source has no runtime script tag
}

// PreparePreview validates a timeline source and places the browser runtime
// beside it, so opening the source file plays the timeline. When the source
// HTML has no <script src="timeline-runtime.js"> tag yet (older vivat code or
// a hand-written file), a small preview.html wrapper beside it loads the
// runtime and embeds the same source block; that wrapper is the returned URL.
func PreparePreview(arg string) (*PreviewInfo, error) {
	file, dir, err := ResolveSource(arg)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	if _, _, err := ParseTLML(string(data)); err != nil {
		return nil, err
	}
	runtimePath := filepath.Join(dir, RuntimeFile)
	if err := os.WriteFile(runtimePath, timelineRuntimeJS, 0o644); err != nil {
		return nil, err
	}
	threePath := filepath.Join(dir, "timeline-three.js")
	if err := os.WriteFile(threePath, timelineThreeJS, 0o644); err != nil {
		return nil, err
	}
	info := &PreviewInfo{Source: file, Runtime: runtimePath, Three: threePath}
	page := file
	if !strings.Contains(string(data), "timeline-runtime.js") {
		page = filepath.Join(dir, "preview.html")
		wrapped := InjectRuntimeScript(string(data))
		if err := os.WriteFile(page, []byte(wrapped), 0o644); err != nil {
			return nil, err
		}
		info.Page = page
	}
	if abs, aerr := filepath.Abs(page); aerr == nil {
		page = abs
	}
	info.URL = "file:///" + strings.TrimPrefix(filepath.ToSlash(page), "/")
	return info, nil
}

// InjectRuntimeScript makes sure the HTML loads timeline-runtime.js.
func InjectRuntimeScript(html string) string {
	if strings.Contains(html, "timeline-runtime.js") {
		return html
	}
	tag := "<script src=\"" + RuntimeFile + "\"></script>\n"
	if idx := strings.Index(strings.ToLower(html), "<script type=\"text/tlml\""); idx >= 0 {
		return html[:idx] + tag + html[idx:]
	}
	return tag + html
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Vocabulary lists the names the TLML format and the op surface use.
func Vocabulary() map[string]any {
	return map[string]any{
		"format": map[string]any{
			"schemaVersion": 3,
			"source":        DefaultSourceFile,
			"runtime":       RuntimeFile,
			"timeUnits":     "seconds (float); TLML also accepts 4s, 120f and 25%",
		},
		"trackKinds":       []string{"video", "audio", "caption", "text", "graphics"},
		"transitions":      sortedKeys(transitionKinds),
		"blendModes":       sortedKeys(blendModes),
		"effectPresets":    sortedKeys(effectPresets),
		"keyframeEasings":  sortedKeys(easingNames),
		"textPresets":      sortedKeys(textPresets),
		"textAnimations":   sortedKeys(textAnimations),
		"clipMarkerColors": sortedKeys(clipMarkerColors),
		"duckingPresets":   []string{"subtle", "moderate", "aggressive", "podcast"},
		"ops": []string{
			"add_track", "remove_track", "move_track", "set_track", "set_track_audio",
			"add_clip", "move_clip", "trim_clip", "split_clip", "remove_clip", "duplicate_clip", "cut_at",
			"ripple_delete", "close_gap", "remove_gaps", "freeze_frame", "set_speed",
			"set_transform", "set_opacity", "set_crop", "set_blend_mode", "set_effect",
			"set_keyframes", "clear_keyframes", "set_mask", "clear_mask",
			"set_audio", "set_fade", "set_automation", "clear_ducking", "set_audio_effect",
			"set_transition", "clear_transition",
			"add_clip_take", "set_clip_take", "remove_clip_take", "set_generation",
			"add_clip_marker", "update_clip_marker", "remove_clip_marker",
			"add_overlay", "update_overlay", "remove_overlay", "move_overlay",
			"add_subtitles", "clear_subtitles", "shift_subtitles", "replace_subtitle_text", "dedupe_subtitles", "style_subtitles",
			"add_marker", "rename_marker", "remove_marker", "rename", "set_settings",
			"auto_edit", "cut_on_beats", "apply_ducking", "detach_audio", "set_clip_animation", "set_overlay_frame",
		},
		"notPorted": []string{"<motion>/<shape> items", "text templates", "fonts catalog", "voice", "subtitles --auto", "fcpxml", "jianying / jianying-otio", "motion components"},
	}
}
