package timeline

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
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

// CheckFile validates a timeline source file: TLML parse issues, overlapping
// items or clips on one track, and masks that point at a missing clip.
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
			if clips[i].At < clips[i-1].At+clips[i-1].For-1e-6 {
				addIssue("error", "clip-overlap", fmt.Sprintf("track %d (%s): clip %s overlaps %s", ti, track.ID, clips[i].ID, clips[i-1].ID))
			}
		}
		// items on one item track must not overlap
		if itemTrackKind(track.Kind) == "caption" || track.Kind == "caption" || track.Kind == "text" || track.Kind == "graphics" {
			items := append([]Overlay(nil), track.Overlays...)
			sort.SliceStable(items, func(i, j int) bool { return items[i].At < items[j].At })
			for i := 1; i < len(items); i++ {
				if items[i].At < items[i-1].At+items[i-1].For-1e-6 {
					addIssue("error", "item-overlap", fmt.Sprintf("%s already has %s at %.2f–%.2fs; items on one track cannot overlap (this one: %s at %.2f–%.2fs)",
						track.ID, items[i-1].ID, items[i-1].At, items[i-1].At+items[i-1].For, items[i].ID, items[i].At, items[i].At+items[i].For))
				}
			}
		}
	}
	for _, m := range doc.Masks {
		if !clipIDs[m.ClipID] {
			addIssue("error", "mask-clip-missing", fmt.Sprintf("mask %s points at clip %s, which does not exist", m.ID, m.ClipID))
		}
	}
	checkFont := func(where string, style map[string]any) {
		raw, _ := style["fontFamily"].(string)
		if strings.TrimSpace(raw) == "" {
			return
		}
		if IsRestrictedFontFamily(raw) {
			addIssue("error", "restricted-font", where+": "+RestrictedFontError(raw))
			return
		}
		if ProjectFontIDOf(raw) == "" {
			addIssue("error", "bad-font-family", where+": "+ProjectFontError(raw))
		}
	}
	type fontCheck struct{ fontID, text, where string }
	fontChecks := make([]fontCheck, 0)
	for ti, track := range doc.Tracks {
		where := fmt.Sprintf("track %d (%s)", ti, track.ID)
		checkFont(where, track.Style)
		for _, ov := range track.Overlays {
			ovWhere := fmt.Sprintf("overlay %s", ov.ID)
			checkFont(ovWhere, ov.Style)
			if !track.Hidden && (ov.Kind == "text" || ov.Kind == "caption") && strings.TrimSpace(ov.Text) != "" {
				merged := map[string]any{}
				for k, v := range track.Style {
					merged[k] = v
				}
				for k, v := range ov.Style {
					merged[k] = v
				}
				rawFamily := strings.TrimSpace(jyString(merged, "fontFamily"))
				if IsRestrictedFontFamily(rawFamily) {
					// already reported as restricted-font
				} else {
					fontID := DefaultFontID()
					if rawFamily != "" {
						fontID = ProjectFontIDOf(rawFamily)
					}
					if fontID != "" {
						fontChecks = append(fontChecks, fontCheck{fontID: fontID, text: ov.Text, where: ovWhere + ".style.fontFamily"})
					}
				}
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
					addIssue("error", "unknown-motion-component", fmt.Sprintf("overlay %s: unknown motion component %q (available: %s)", ov.ID, ov.ComponentID, strings.Join(MotionComponentIDs(dir), ", ")))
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
	// Static font validation: every rendered text overlay needs its project font
	// file and a glyph for every visible character.
	if len(fontChecks) > 0 {
		fontDir := filepath.Join(filepath.Dir(dir), "fonts")
		localFontDir := filepath.Join(dir, "fonts")
		fontsEnabled := false
		for _, d := range []string{fontDir, localFontDir} {
			if st, serr := os.Stat(d); serr == nil && st.IsDir() {
				fontsEnabled = true
			}
		}
		if !fontsEnabled {
			// No project fonts directory: this deployment draws with the fallback
			// font stack, so font files / glyph coverage are not enforced.
			fontChecks = nil
		}
	}
	if len(fontChecks) > 0 {
		fontDir := filepath.Join(filepath.Dir(dir), "fonts")
		localFontDir := filepath.Join(dir, "fonts")
		type fontGroup struct {
			id      string
			entries []fontCheck
		}
		groups := make([]*fontGroup, 0)
		groupByID := map[string]*fontGroup{}
		for _, entry := range fontChecks {
			g := groupByID[entry.fontID]
			if g == nil {
				g = &fontGroup{id: entry.fontID}
				groupByID[entry.fontID] = g
				groups = append(groups, g)
			}
			g.entries = append(g.entries, entry)
		}
		for _, group := range groups {
			var data []byte
			fontPath := ""
			for _, d := range []string{fontDir, localFontDir} {
				for _, ext := range []string{".ttf", ".otf"} {
					candidate := filepath.Join(d, group.id+ext)
					raw, rerr := os.ReadFile(candidate)
					if rerr != nil {
						if os.IsNotExist(rerr) {
							continue
						}
						addIssue("error", "bad-font", fmt.Sprintf("fonts/%s: Project font %q at %s could not be read: %v", group.id, group.id, candidate, rerr))
						continue
					}
					data = raw
					fontPath = candidate
					break
				}
				if data != nil {
					break
				}
			}
			if data == nil {
				if !hasIssueCode(report, "bad-font", "fonts/"+group.id) {
					addIssue("error", "missing-font", fmt.Sprintf("fonts/%s: Project font %q is missing: expected %s (or .otf)", group.id, group.id, filepath.Join(fontDir, group.id+".ttf")))
				}
				continue
			}
			coverage, cerr := ReadFontCoverage(data)
			if cerr != nil {
				addIssue("error", "bad-font", fmt.Sprintf("fonts/%s: Project font %q at %s could not be read: %v", group.id, group.id, fontPath, cerr))
				continue
			}
			for _, entry := range group.entries {
				missing := MissingTextCodePoints(coverage, entry.text)
				if len(missing) == 0 {
					continue
				}
				preview := entry.text
				if runes := []rune(preview); len(runes) > 24 {
					preview = string(runes[:24]) + "…"
				}
				addIssue("error", "missing-glyph", fmt.Sprintf("%s: Project font %q has no glyph for %s in %q", entry.where, group.id, DescribeMissingGlyphs(missing), preview))
			}
		}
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
