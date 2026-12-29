package timeline

import (
	_ "embed"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

// The timeline browser preview runtime bundle (the embedded timeline runtime).
//
//go:embed pages/timeline-runtime.js
var timelineRuntimeJS []byte

//go:embed pages/timeline-three.js
var timelineThreeJS []byte

// RuntimeJS returns the embedded browser runtime script.
func RuntimeJS() []byte { return timelineRuntimeJS }

// WriteRuntimeFile copies the embedded browser runtime beside a timeline
// (timeline create does this so the generated index.tlml.html can be opened
// directly from disk, not only through the preview server).
func WriteRuntimeFile(dir string) (string, error) {
	path := filepath.Join(dir, RuntimeFile)
	if err := os.WriteFile(path, timelineRuntimeJS, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// ThreeRuntimeJS returns the optional Three.js runtime script.
func ThreeRuntimeJS() []byte { return timelineThreeJS }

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
		"audioTransitions": sortedKeys(audioTransitionKinds),
		"blendModes":       sortedKeys(blendModes),
		"pictureFits":      append([]string(nil), pictureFits...),
		"effectPresets":    sortedKeys(effectPresets),
		"keyframeEasings":  sortedKeys(easingNames),
		"textPresets":      OverlayPresetNames(),
		"textAnimations":   OverlayAnimationNames(),
		"animationEasings": overlayAnimationEasingNames,
		"animationLoops":   overlayAnimationLoopNames,
		"clipMarkerColors": sortedKeys(clipMarkerColors),
		"duckingPresets":   []string{"subtle", "moderate", "aggressive", "podcast"},
		"commandCatalog":   CommandCatalog(),
		// reference is the prose reference: timing, transitions, chroma key,
		// masks, keyframes, overlays, state/check/export behaviour.
		"reference": ReferenceMarkdown(),
		"ops": []string{
			"add_track", "remove_track", "move_track", "set_track", "set_track_audio",
			"add_clip", "move_clip", "trim_clip", "split_clip", "remove_clip", "duplicate_clip", "cut_at",
			"ripple_delete", "close_gap", "remove_gaps", "freeze_frame", "set_speed",
			"set_transform", "set_opacity", "set_crop", "set_blend_mode", "set_effect",
			"set_keyframes", "clear_keyframes", "set_mask", "clear_mask",
			"set_audio", "set_fade", "set_automation", "clear_ducking", "set_audio_effect",
			"set_transition", "clear_transition", "set_audio_transition", "clear_audio_transition", "set_master_fade",
			"add_clip_take", "set_clip_take", "remove_clip_take", "set_generation",
			"add_clip_marker", "update_clip_marker", "remove_clip_marker",
			"add_overlay", "update_overlay", "remove_overlay", "move_overlay",
			"add_subtitles", "clear_subtitles", "shift_subtitles", "replace_subtitle_text", "dedupe_subtitles", "style_subtitles",
			"add_marker", "rename_marker", "remove_marker", "rename", "set_settings",
			"auto_edit", "cut_on_beats", "apply_ducking", "detach_audio", "set_clip_animation", "set_overlay_animation", "set_overlay_keyframes", "set_overlay_frame",
		},
		"notPorted": []string{},
	}
}

var assetSrcAttrRe = regexp.MustCompile(`(?i)(src\s*=\s*["'])asset:([^"']+)(["'])`)

// RenderPreviewHTML prepares a preview page for the browser runtime: asset:
// sources are rewritten through assetURL and the runtime script tag is ensured.
// Project fonts are served over HTTP by the preview handler (/fonts/), never
// embedded into the page.
func RenderPreviewHTML(html string, baseDir string, assetURL func(id string) string) string {
	out := html
	if assetURL != nil {
		out = assetSrcAttrRe.ReplaceAllStringFunc(out, func(match string) string {
			sub := assetSrcAttrRe.FindStringSubmatch(match)
			if len(sub) != 4 {
				return match
			}
			return sub[1] + assetURL(strings.TrimSpace(sub[2])) + sub[3]
		})
	}
	return InjectRuntimeScript(out)
}

// PreviewAssetSuffix returns a URL fragment carrying a matching file extension
// for an asset id (e.g. "#vivat.png"), so the preview runtime's extension-based
// image/video classification treats extension-less asset blobs correctly. File
// HTTP URLs ignore the fragment when loading.
func PreviewAssetSuffix(id string) string {
	store := assets.NewStore(config.Home())
	asset, err := store.Get(id)
	if err != nil {
		return ""
	}
	mime := strings.ToLower(strings.TrimSpace(strings.Split(asset.Mime, ";")[0]))
	if strings.HasPrefix(mime, "image/") {
		ext := assets.ExtForMime(mime)
		if ext == "" {
			ext = ".png"
		}
		return "#vivat" + ext
	}
	if strings.HasPrefix(mime, "video/") {
		ext := assets.ExtForMime(mime)
		if ext == "" {
			ext = ".mp4"
		}
		return "#vivat" + ext
	}
	if strings.HasPrefix(mime, "audio/") {
		ext := assets.ExtForMime(mime)
		if ext == "" {
			ext = ".mp3"
		}
		return "#vivat" + ext
	}
	return ""
}
