package timeline

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/imageops"
)

// CheckIssue is one problem found by CheckFile.
type CheckIssue struct {
	Severity string `json:"severity"` // error | warning
	Code     string `json:"code"`
	Message  string `json:"message"`
}

// CheckReport is the answer of `vivat timeline check`.
type CheckReport struct {
	OK       bool             `json:"ok"`
	Path     string           `json:"path"`
	Name     string           `json:"name,omitempty"`
	Revision int              `json:"revision"`
	Width    int              `json:"width"`
	Height   int              `json:"height"`
	FPS      float64          `json:"fps"`
	Duration float64          `json:"duration"`
	Tracks   int              `json:"tracks"`
	Clips    int              `json:"clips"`
	Items    int              `json:"items"`
	Markers  int              `json:"markers"`
	Masks    int              `json:"masks"`
	Issues   []CheckIssue     `json:"issues"`
	Render   *CheckRenderInfo `json:"render,omitempty"`
}

// CheckFile validates a timeline source file: TLML parse issues, warnings for
// overlapping items or clips on one track, and masks that point at a missing clip.
func CheckFile(arg string) *CheckReport {
	file, dir, err := ResolveSource(arg)
	if err != nil {
		return &CheckReport{OK: false, Path: arg, Issues: []CheckIssue{{Severity: "error", Code: "path", Message: err.Error()}}}
	}
	report := &CheckReport{Path: file, OK: true, Issues: []CheckIssue{}}
	addIssue := func(severity, code, message string) {
		report.Issues = append(report.Issues, CheckIssue{Severity: severity, Code: code, Message: message})
		if severity == "error" {
			report.OK = false
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		addIssue("error", "read", err.Error())
		return report
	}
	doc, warnings, err := ParseTLML(string(data))
	if err != nil {
		addIssue("error", "parse", err.Error())
		return report
	}
	for _, w := range warnings {
		addIssue("warning", "parse-warning", w)
	}
	report.Name = doc.Name
	report.Revision = doc.Revision
	report.Width = doc.Width
	report.Height = doc.Height
	report.FPS = doc.FPS
	report.Duration = doc.Duration()
	report.Tracks = len(doc.Tracks)
	report.Markers = len(doc.Markers)
	report.Masks = len(doc.Masks)
	// Network URLs are not valid timeline sources (rendering/probing read
	// local files): report them as errors instead of a confusing missing file.
	for _, track := range doc.Tracks {
		for _, c := range track.Clips {
			if IsNetworkSrc(c.Src) {
				addIssue("error", "network-src", fmt.Sprintf("clip %s: %s", c.ID, NetworkSrcError(c.Src).Error()))
			}
		}
		for _, ov := range track.Overlays {
			if IsNetworkSrc(ov.Src) {
				addIssue("error", "network-src", fmt.Sprintf("overlay %s: %s", ov.ID, NetworkSrcError(ov.Src).Error()))
			}
		}
	}
	clipIDs := map[string]bool{}
	for ti, track := range doc.Tracks {
		report.Clips += len(track.Clips)
		report.Items += len(track.Overlays)
		for _, c := range track.Clips {
			clipIDs[c.ID] = true
		}
		// clips on one track must not overlap
		clips := append([]Clip(nil), track.Clips...)
		sort.SliceStable(clips, func(i, j int) bool { return clips[i].At < clips[j].At })
		for i := 1; i < len(clips); i++ {
			if overlap := clips[i-1].At + clips[i-1].For - clips[i].At; overlap > 1e-6 {
				frames := 1
				if doc.FPS > 0 {
					if f := int(math.Round(overlap * doc.FPS)); f > 1 {
						frames = f
					}
				}
				unit := "frames"
				if frames == 1 {
					unit = "frame"
				}
				addIssue("warning", "clip-overlap", fmt.Sprintf("track %d (%s): clip %s overlaps %s by %d %s (%.3fs; %s ends %.4fs, %s starts %.4fs)",
					ti, track.ID, clips[i].ID, clips[i-1].ID, frames, unit, overlap,
					clips[i-1].ID, clips[i-1].At+clips[i-1].For, clips[i].ID, clips[i].At))
			}
		}
		for i, clip := range clips {
			if doc.Width > 0 && doc.Height > 0 && track.Kind != "audio" {
				checkClipResolution(addIssue, dir, ti, track.ID, clip, doc.Width, doc.Height, doc.FPS)
			}
			if clip.AudioTransition == nil {
				continue
			}
			kind, _ := clip.AudioTransition["kind"].(string)
			if !audioTransitionKinds[kind] {
				addIssue("error", "audio-transition-kind", fmt.Sprintf("track %d (%s): clip %s has unknown audio transition kind %q", ti, track.ID, clip.ID, kind))
			}
			if toFloat(clip.AudioTransition["duration"]) <= 0 {
				addIssue("error", "audio-transition-duration", fmt.Sprintf("track %d (%s): clip %s audio transition duration must be > 0", ti, track.ID, clip.ID))
			}
			if i == 0 || clips[i].At-clips[i-1].At-clips[i-1].For > 1e-3 {
				addIssue("warning", "audio-transition-no-predecessor", fmt.Sprintf("clip %s has an audio transition but no clip on the same track ending where it starts", clip.ID))
			} else if toFloat(clip.AudioTransition["duration"]) > 2*math.Min(clips[i-1].For, clip.For)+1e-3 {
				addIssue("warning", "audio-transition-long", fmt.Sprintf("clip %s audio transition %.2fs is longer than twice the shorter neighbour; the ramp is clamped", clip.ID, toFloat(clip.AudioTransition["duration"])))
			}
		}
		// items on one item track must not overlap
		if itemTrackKind(track.Kind) == "caption" || track.Kind == "caption" || track.Kind == "text" || track.Kind == "graphics" {
			items := append([]Overlay(nil), track.Overlays...)
			sort.SliceStable(items, func(i, j int) bool { return items[i].At < items[j].At })
			for i := 1; i < len(items); i++ {
				if items[i].At < items[i-1].At+items[i-1].For-1e-6 {
					addIssue("warning", "item-overlap", fmt.Sprintf("%s already has %s at %.2f–%.2fs; items on one track cannot overlap (this one: %s at %.2f–%.2fs)",
						track.ID, items[i-1].ID, items[i-1].At, items[i-1].At+items[i-1].For, items[i].ID, items[i].At, items[i].At+items[i].For))
				}
			}
		}
	}
	// style gradients must be valid linear-gradient(...) values (they are
	// parsed into {angle, colors} objects during TLML parsing).
	for ti, track := range doc.Tracks {
		if err := styleGradientProblem(track.Style); err != nil {
			addIssue("error", "bad-gradient", fmt.Sprintf("track %d (%s): %v", ti, track.ID, err))
		}
		for _, ov := range track.Overlays {
			if err := styleGradientProblem(ov.Style); err != nil {
				addIssue("error", "bad-gradient", fmt.Sprintf("overlay %s: %v", ov.ID, err))
			}
		}
	}
	for _, m := range doc.Masks {
		if !clipIDs[m.ClipID] {
			addIssue("error", "mask-clip-missing", fmt.Sprintf("mask %s points at clip %s, which does not exist", m.ID, m.ClipID))
		}
	}
	for ti, track := range doc.Tracks {
		_ = ti
		for _, ov := range track.Overlays {
			if problem := overlayAnimationProblem(ov.Animation); problem != "" {
				addIssue("error", "bad-animation", fmt.Sprintf("overlay %s: %s", ov.ID, problem))
			}
			if problem := overlayKeyframesProblem(ov.Keyframes); problem != "" {
				addIssue("error", "bad-overlay-keyframe", fmt.Sprintf("overlay %s: %s", ov.ID, problem))
			}
			switch ov.Kind {
			case "motion":
				if track.Kind != "graphics" {
					addIssue("error", "motion-on-wrong-track", fmt.Sprintf("overlay %s: <motion> belongs on a graphics track", ov.ID))
				}
				if strings.TrimSpace(ov.ComponentID) == "" {
					addIssue("error", "motion-component-required", fmt.Sprintf("overlay %s: <motion> needs component=\"…\" (the template id)", ov.ID))
					continue
				}
				manifest, ok := MotionManifestFor(dir, ov.ComponentID)
				if !ok {
					addIssue("error", "unknown-motion-component", fmt.Sprintf("overlay %s: unknown motion component %q (available: %s; install plugins with `vivat motion install <dir|zip>` into %s)", ov.ID, ov.ComponentID, strings.Join(MotionComponentIDs(dir), ", "), GlobalMotionRoot()))
					continue
				}
				defs := motionParamDefs(manifest)
				for name, value := range ov.Params {
					def, exists := defs[name]
					if !exists {
						addIssue("error", "unknown-motion-param", fmt.Sprintf("overlay %s: component %q has no parameter %q", ov.ID, ov.ComponentID, name))
						continue
					}
					if perr := validateMotionParam(def, value); perr != "" {
						addIssue("error", "bad-motion-param", fmt.Sprintf("overlay %s: %s: %s", ov.ID, name, perr))
					}
					if typ, _ := def["type"].(string); typ == "asset" {
						ref, _ := value.(string)
						if ref = strings.TrimSpace(ref); ref != "" {
							low := strings.ToLower(ref)
							if strings.HasPrefix(low, "asset:") || strings.HasPrefix(low, "data:") || strings.Contains(ref, "://") {
								continue
							}
							base := dir
							if !strings.HasPrefix(ov.ComponentID, "builtin/") {
								base = ""
								for _, root := range motionTemplateRoots(dir) {
									candidate := filepath.Join(root, filepath.FromSlash(ov.ComponentID))
									if st, serr := os.Stat(candidate); serr == nil && st.IsDir() {
										base = candidate
										break
									}
								}
								if base == "" {
									continue
								}
							}
							if filepath.IsAbs(ref) {
								if _, serr := os.Stat(ref); serr != nil {
									addIssue("error", "motion-asset-missing", fmt.Sprintf("overlay %s: motion asset not found: %s", ov.ID, ref))
								}
								continue
							}
							relClean := filepath.Clean(filepath.FromSlash(ref))
							if relClean == "." || strings.HasPrefix(relClean, "..") || filepath.IsAbs(relClean) {
								addIssue("error", "motion-asset-outside", fmt.Sprintf("overlay %s: asset %q leaves the %s", ov.ID, ref, map[bool]string{true: "timeline bundle", false: "component folder"}[strings.HasPrefix(ov.ComponentID, "builtin/")]))
								continue
							}
							target := filepath.Join(base, relClean)
							rc, rerr := filepath.Rel(base, target)
							if rerr != nil || strings.HasPrefix(rc, "..") || filepath.IsAbs(rc) {
								addIssue("error", "motion-asset-outside", fmt.Sprintf("overlay %s: asset %q leaves its base folder", ov.ID, ref))
								continue
							}
							if _, serr := os.Stat(target); serr != nil {
								if strings.HasPrefix(ov.ComponentID, "builtin/") {
									addIssue("error", "motion-asset-missing", fmt.Sprintf("overlay %s: motion asset not found in the timeline bundle: %s", ov.ID, ref))
								} else {
									addIssue("error", "motion-asset-missing", fmt.Sprintf("overlay %s: motion asset not found: %s/%s", ov.ID, ov.ComponentID, ref))
								}
							}
						}
					}
				}
			case "shape":
				if track.Kind != "graphics" {
					addIssue("error", "shape-on-wrong-track", fmt.Sprintf("overlay %s: <shape> belongs on a graphics track", ov.ID))
				}
				if ov.Shape != "" && ov.Shape != "rect" && ov.Shape != "ellipse" && ov.Shape != "line" && ov.Shape != "arrow" {
					addIssue("error", "bad-shape", fmt.Sprintf("overlay %s: shape %q must be rect, ellipse, line or arrow", ov.ID, ov.Shape))
				}
			}
		}
	}
	for _, issue := range ProjectFontIssues(doc, dir) {
		addIssue(issue.Severity, issue.Code, issue.Message)
	}
	return report
}

func hasIssueCode(report *CheckReport, code, prefix string) bool {
	for _, issue := range report.Issues {
		if issue.Code == code && strings.HasPrefix(issue.Message, prefix) {
			return true
		}
	}
	return false
}

// motionParamDefs maps a component manifest's parameter keys to their definitions.
func motionParamDefs(manifest map[string]any) map[string]map[string]any {
	defs := map[string]map[string]any{}
	for _, group := range []string{"contentParams", "params"} {
		items, _ := manifest[group].([]any)
		for _, raw := range items {
			def, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			key, _ := def["key"].(string)
			if key = strings.TrimSpace(key); key != "" {
				defs[key] = def
			}
		}
	}
	return defs
}

// validateMotionParam checks a parameter value against its manifest definition
// the way motion-component.ts parseMotionParamValue does; "" means valid.
func validateMotionParam(def map[string]any, raw any) string {
	typ, _ := def["type"].(string)
	if typ == "list" {
		switch v := raw.(type) {
		case string:
			var list []string
			if err := json.Unmarshal([]byte(v), &list); err != nil {
				return "expects a JSON string array"
			}
			return ""
		case []string:
			return ""
		case []any:
			for _, entry := range v {
				if _, ok := entry.(string); !ok {
					return "list entries must be strings"
				}
			}
			return ""
		default:
			return "expects a JSON string array"
		}
	}
	if typ == "number" {
		var n float64
		switch v := raw.(type) {
		case float64:
			n = v
		case int:
			n = float64(v)
		case string:
			parsed, err := parseNumberValue(v)
			if err != nil {
				return "expects a number"
			}
			n = parsed
		default:
			return "expects a number"
		}
		if min, ok := toNumber(def["min"]); ok && n < min {
			return fmt.Sprintf("must be at least %s", trimFloat(min))
		}
		if max, ok := toNumber(def["max"]); ok && n > max {
			return fmt.Sprintf("must be at most %s", trimFloat(max))
		}
		return ""
	}
	if typ == "boolean" {
		switch v := raw.(type) {
		case bool:
			return ""
		case string:
			switch strings.ToLower(strings.TrimSpace(v)) {
			case "true", "1", "false", "0":
				return ""
			}
		}
		return "expects true or false"
	}
	str, ok := raw.(string)
	if !ok {
		return "expects a string"
	}
	if typ == "enum" {
		options, _ := def["options"].([]any)
		for _, opt := range options {
			if fmt.Sprint(opt) == str {
				return ""
			}
		}
		names := make([]string, 0, len(options))
		for _, opt := range options {
			names = append(names, fmt.Sprint(opt))
		}
		return "must be one of: " + strings.Join(names, ", ")
	}
	return ""
}

// checkClipResolution warns when a picture clip's source is smaller than the
// composition (it will be upscaled and look softer than a native render) or
// when a video source runs at a lower frame rate than the timeline.
func checkClipResolution(addIssue func(severity, code, message string), dir string, ti int, trackID string, clip Clip, canvasW, canvasH int, canvasFPS float64) {
	src := strings.TrimSpace(clip.Src)
	if src == "" {
		return
	}
	path := ResolveSrc(dir, src)
	sw, sh := 0, 0
	fps := 0.0
	isImage := IsStill(path) || strings.HasPrefix(assetMimeOf(clip.Src), "image/")
	if isImage {
		if info, err := imageops.Inspect(path); err == nil {
			sw, sh = info.Width, info.Height
		}
	} else {
		probe := ProbeFile(path)
		if probe.Width > 0 && probe.Height > 0 {
			sw, sh, fps = probe.Width, probe.Height, probe.FPS
		}
	}
	if sw > 0 && sh > 0 && (sw < canvasW || sh < canvasH) {
		scale := math.Max(float64(canvasW)/float64(sw), float64(canvasH)/float64(sh))
		addIssue("warning", "clip-upscale", fmt.Sprintf(
			"track %d (%s): clip %s source %dx%d is below the canvas %dx%d (upscaled ×%.2f — the picture will be softer than a native render)",
			ti, trackID, clip.ID, sw, sh, canvasW, canvasH, scale))
	}
	if fps > 0 && canvasFPS > 0 && fps < canvasFPS-0.5 {
		addIssue("warning", "clip-low-fps", fmt.Sprintf(
			"track %d (%s): clip %s source is %.2ffps on a %.0ffps timeline (frames will be repeated or dropped)",
			ti, trackID, clip.ID, fps, canvasFPS))
	}
	// fit=contain (the default) letterboxes a picture whose aspect ratio differs from the canvas;
	// cover and fill avoid bars, so only the letterboxing fits raise clip-letterbox.
	if clip.Fit != "cover" && clip.Fit != "fill" && sw > 0 && sh > 0 {
		scale := math.Min(float64(canvasW)/float64(sw), float64(canvasH)/float64(sh))
		barX := (float64(canvasW) - float64(sw)*scale) / 2
		barY := (float64(canvasH) - float64(sh)*scale) / 2
		if barX >= 1 || barY >= 1 {
			side, bar := "left/right", barX
			if barY > barX {
				side, bar = "top/bottom", barY
			}
			addIssue("warning", "clip-letterbox", fmt.Sprintf(
				"track %d (%s): clip %s fit=contain leaves %.0fpx bars %s (source %dx%d on a %dx%d canvas) — use fit=\"cover\" to fill the frame",
				ti, trackID, clip.ID, math.Round(bar), side, sw, sh, canvasW, canvasH))
		}
	}
}
