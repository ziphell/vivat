package timeline

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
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
	fonts, _ := collectProjectFonts(dir)
	text := string(data)
	needsWrapper := len(fonts) > 0 || strings.Contains(text, "asset:") || !strings.Contains(text, "timeline-runtime.js")
	if needsWrapper {
		page = filepath.Join(dir, "preview.html")
		wrapped := RenderPreviewHTML(text, dir, func(id string) string {
			return fileURL(ResolveSrc(dir, "asset:"+id)) + PreviewAssetSuffix(id)
		})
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
		"textPresets":      OverlayPresetNames(),
		"textAnimations":   OverlayAnimationNames(),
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
			"auto_edit", "cut_on_beats", "apply_ducking", "detach_audio", "set_clip_animation", "set_overlay_animation", "set_overlay_frame",
		},
		"notPorted": []string{},
	}
}

var assetSrcAttrRe = regexp.MustCompile(`(?i)(src\s*=\s*["'])asset:([^"']+)(["'])`)

// RenderPreviewHTML prepares a preview page for the browser runtime: asset:
// sources are rewritten through assetURL, the bundle's project font files are
// embedded so the runtime's font fetch works under file:// and preview paths,
// and the runtime script tag is ensured.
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
	out = InjectRuntimeScript(out)
	if shim := previewFontShim(baseDir); shim != "" {
		out = injectHeadTag(out, shim)
	}
	return out
}

func fileURL(path string) string {
	abs, err := filepath.Abs(path)
	if err == nil {
		path = abs
	}
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "file://" + p
}

// previewFontShim embeds the project font files as base64 and shims window.fetch
// for /fonts/<file>.ttf|otf requests, so the runtime's own font loading (which
// uses fetch) succeeds on file:// pages and under the preview URL prefix.
func previewFontShim(baseDir string) string {
	fonts, files := collectProjectFonts(baseDir)
	if len(fonts) == 0 {
		return ""
	}
	embedded := map[string]string{}
	for _, f := range fonts {
		data, err := os.ReadFile(files[f.URLName])
		if err != nil {
			continue
		}
		embedded[f.URLName] = base64.StdEncoding.EncodeToString(data)
	}
	if len(embedded) == 0 {
		return ""
	}
	encoded, err := json.Marshal(embedded)
	if err != nil {
		return ""
	}
	return `<script>
window.__vivatFontFiles = ` + string(encoded) + `;
(function () {
  if (typeof window.fetch !== "function") return;
  var original = window.fetch.bind(window);
  window.fetch = function (input, init) {
    try {
      var url = typeof input === "string" ? input : (input && input.url) || "";
      var match = /\/fonts\/([^\/?#]+\.(?:ttf|otf))$/i.exec(url);
      if (match && window.__vivatFontFiles && window.__vivatFontFiles[match[1]]) {
        var bin = atob(window.__vivatFontFiles[match[1]]);
        var bytes = new Uint8Array(bin.length);
        for (var i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
        return Promise.resolve(new Response(bytes, { status: 200 }));
      }
    } catch (error) {}
    return original(input, init);
  };
})();
</script>
`
}

func injectHeadTag(html, tag string) string {
	lower := strings.ToLower(html)
	if idx := strings.Index(lower, "<head"); idx >= 0 {
		if end := strings.Index(lower[idx:], ">"); end >= 0 {
			pos := idx + end + 1
			return html[:pos] + "\n" + tag + html[pos:]
		}
	}
	return tag + html
}

// PreviewAssetSuffix returns a URL fragment carrying a matching file extension
// for an asset id (e.g. "#vivat.png"), so the preview runtime's extension-based
// image/video classification treats extension-less asset blobs correctly. File
// URLs ignore the fragment when loading.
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
