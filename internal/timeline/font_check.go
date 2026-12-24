package timeline

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// projectFontDirs returns the project font directories for a bundle and whether
// any of them exists (font enforcement is active only when one does).
func projectFontDirs(baseDir string) (fontDir, localFontDir string, enabled bool) {
	fontDir = ProjectFontDir(baseDir)
	if strings.TrimSpace(baseDir) != "" {
		localFontDir = filepath.Join(baseDir, "fonts")
	}
	for _, d := range []string{fontDir, localFontDir} {
		if d == "" {
			continue
		}
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			enabled = true
		}
	}
	return fontDir, localFontDir, enabled
}

// FontPolicyEnforced reports whether project fonts are enforced for baseDir
// (a fonts/ directory exists beside or inside the timeline directory).
func FontPolicyEnforced(baseDir string) bool {
	_, _, enabled := projectFontDirs(baseDir)
	return enabled
}

// ProjectFontIssues validates a document's font use: restricted / unknown
// font-family values always, and — when a fonts/ directory exists — every
// rendered text overlay's commercial-safe font must be available: its project
// font file exists, parses and covers the visible characters, or the same
// catalog font is installed on this machine (motion components' declared fonts
// and content strings are checked the same way). A missing glyph in a project
// font file is still an error; an installed system copy has no file to read a
// coverage table from. Without a fonts/ directory the fallback deployment
// stays allowed (font fallback drawing, restricted families still refused).
func ProjectFontIssues(doc *Document, baseDir string) []CheckIssue {
	issues := make([]CheckIssue, 0)
	add := func(severity, code, message string) {
		issues = append(issues, CheckIssue{Severity: severity, Code: code, Message: message})
	}
	checkFamily := func(where string, style map[string]any) {
		raw, _ := style["fontFamily"].(string)
		if strings.TrimSpace(raw) == "" {
			return
		}
		if IsRestrictedFontFamily(raw) {
			add("error", "restricted-font", where+": "+RestrictedFontError(raw))
			return
		}
		if ProjectFontIDOf(raw) == "" {
			add("error", "bad-font-family", where+": "+ProjectFontError(raw))
		}
	}
	type fontCheck struct{ fontID, text, where string }
	fontChecks := make([]fontCheck, 0)
	fontDir, localFontDir, enabled := projectFontDirs(baseDir)
	for ti := range doc.Tracks {
		track := &doc.Tracks[ti]
		// A hidden track renders and sounds nothing, so its fonts never reach the film (the
		// same visible-only rule the preview and export use for overlays).
		if track.Hidden {
			continue
		}
		where := fmt.Sprintf("track %d (%s)", ti, track.ID)
		checkFamily(where, track.Style)
		for oi := range track.Overlays {
			ov := &track.Overlays[oi]
			ovWhere := fmt.Sprintf("overlay %s", ov.ID)
			checkFamily(ovWhere, ov.Style)
			if ov.Kind == "motion" {
				if raw, ok := ov.Params["fontFamily"].(string); ok && strings.TrimSpace(raw) != "" {
					checkFamily(ovWhere+".params", map[string]any{"fontFamily": raw})
				}
			}
			if !enabled {
				continue
			}
			if (ov.Kind == "text" || ov.Kind == "caption") && strings.TrimSpace(ov.Text) != "" {
				merged := map[string]any{}
				for k, v := range track.Style {
					merged[k] = v
				}
				for k, v := range ov.Style {
					merged[k] = v
				}
				rawFamily := strings.TrimSpace(jyString(merged, "fontFamily"))
				if IsRestrictedFontFamily(rawFamily) {
					continue // already reported as restricted-font
				}
				fontID := DefaultFontID()
				if rawFamily != "" {
					fontID = ProjectFontIDOf(rawFamily)
				}
				if fontID != "" {
					fontChecks = append(fontChecks, fontCheck{fontID: fontID, text: ov.Text, where: ovWhere + ".style.fontFamily"})
				}
			}
			if ov.Kind == "motion" && strings.TrimSpace(ov.ComponentID) != "" {
				if manifest, ok := MotionManifestFor(baseDir, ov.ComponentID); ok {
					fontID := DefaultFontID()
					raw, _ := manifest["fontFamily"].(string)
					// A component may expose a project-font parameter (e.g. particle-text's fontFamily).
					if paramFamily, ok := ov.Params["fontFamily"].(string); ok && strings.TrimSpace(paramFamily) != "" {
						raw = paramFamily
					}
					if strings.TrimSpace(raw) != "" {
						if IsRestrictedFontFamily(raw) {
							add("error", "restricted-font", fmt.Sprintf("%s: motion component %q: %s", ovWhere, ov.ComponentID, RestrictedFontError(raw)))
							continue
						}
						if id := ProjectFontIDOf(raw); id != "" {
							fontID = id
						} else {
							add("error", "bad-font-family", fmt.Sprintf("%s: motion component %q: %s", ovWhere, ov.ComponentID, ProjectFontError(raw)))
							continue
						}
					}
					texts := motionCoverageTexts(manifest, ov.Params)
					if len(texts) > 0 {
						fontChecks = append(fontChecks, fontCheck{fontID: fontID, text: strings.Join(texts, "\n"), where: fmt.Sprintf("overlay %s (motion %s)", ov.ID, ov.ComponentID)})
					}
				}
			}
		}
	}
	if !enabled || len(fontChecks) == 0 {
		return issues
	}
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
	hasCode := func(code, prefix string) bool {
		for _, issue := range issues {
			if issue.Code == code && strings.HasPrefix(issue.Message, prefix) {
				return true
			}
		}
		return false
	}
	// The OS font list is only consulted when a project font file is missing.
	var installed []string
	installedLoaded := false
	systemInstalledFamily := func(fontID string) string {
		font := SafeFontOf(fontID)
		if font == nil {
			return ""
		}
		if !installedLoaded {
			installed = installedFontProbe()
			installedLoaded = true
		}
		return installedFamilyOf(*font, installed)
	}
	for _, group := range groups {
		var data []byte
		fontPath := ""
		for _, d := range []string{fontDir, localFontDir} {
			if d == "" {
				continue
			}
			for _, ext := range []string{".ttf", ".otf"} {
				candidate := filepath.Join(d, group.id+ext)
				raw, rerr := os.ReadFile(candidate)
				if rerr != nil {
					if os.IsNotExist(rerr) {
						continue
					}
					add("error", "bad-font", fmt.Sprintf("fonts/%s: Project font %q at %s could not be read: %v", group.id, group.id, candidate, rerr))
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
			if !hasCode("bad-font", "fonts/"+group.id) {
				if family := systemInstalledFamily(group.id); family != "" {
					continue // the same commercial-safe font is installed on this machine
				}
				expected := filepath.Join(fontDir, group.id+".ttf")
				if fontDir == "" {
					expected = group.id + ".ttf"
				}
				family := group.id
				if font := SafeFontOf(group.id); font != nil {
					family = font.Family
				}
				add("error", "missing-font", fmt.Sprintf("fonts/%s: Project font %q is missing: expected %s (or .otf), or install %q on this machine", group.id, group.id, expected, family))
			}
			continue
		}
		coverage, cerr := ReadFontCoverage(data)
		if cerr != nil {
			add("error", "bad-font", fmt.Sprintf("fonts/%s: Project font %q at %s could not be read: %v", group.id, group.id, fontPath, cerr))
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
			add("error", "missing-glyph", fmt.Sprintf("%s: Project font %q has no glyph for %s in %q", entry.where, group.id, DescribeMissingGlyphs(missing), preview))
		}
	}
	return issues
}

// motionCoverageTexts collects the string parameters a motion component draws:
// manifest contentParams defaults overridden by the overlay's explicit params.
func motionCoverageTexts(manifest map[string]any, params map[string]any) []string {
	texts := make([]string, 0)
	seen := map[string]bool{}
	appendValue := func(v any) {
		switch t := v.(type) {
		case string:
			if strings.TrimSpace(t) != "" && !seen[t] {
				seen[t] = true
				texts = append(texts, t)
			}
		case []any:
			for _, entry := range t {
				if s, ok := entry.(string); ok && strings.TrimSpace(s) != "" && !seen[s] {
					seen[s] = true
					texts = append(texts, s)
				}
			}
		case []string:
			for _, s := range t {
				if strings.TrimSpace(s) != "" && !seen[s] {
					seen[s] = true
					texts = append(texts, s)
				}
			}
		}
	}
	defs, _ := manifest["contentParams"].([]any)
	declared := map[string]bool{}
	for _, raw := range defs {
		def, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		key, _ := def["key"].(string)
		if key == "" {
			continue
		}
		declared[key] = true
		if value, has := params[key]; has {
			appendValue(value)
		} else if defType, _ := def["type"].(string); defType == "string" || defType == "multiline" || defType == "list" {
			appendValue(def["default"])
		}
	}
	for key, value := range params {
		if !declared[key] && key != "fontFamily" {
			appendValue(value)
		}
	}
	return texts
}

// FontPolicyError turns fatal font issues into an error. With allowFallback,
// missing file / bad file / missing glyph issues are dropped, while restricted
// or unknown font families still fail.
func FontPolicyError(doc *Document, baseDir string, allowFallback bool) error {
	issues := ProjectFontIssues(doc, baseDir)
	messages := make([]string, 0)
	for _, issue := range issues {
		if issue.Severity != "error" {
			continue
		}
		if allowFallback && (issue.Code == "missing-font" || issue.Code == "bad-font" || issue.Code == "missing-glyph") {
			continue
		}
		messages = append(messages, issue.Message)
	}
	if len(messages) == 0 {
		return nil
	}
	hint := "put the font file in <timeline parent>/fonts or <timeline>/fonts, install the font on this machine, or pass --allow-font-fallback"
	if allowFallback {
		hint = "change the font family (restricted and unknown families are always refused)"
	}
	return fmt.Errorf("project fonts: %s — %s", strings.Join(messages, "; "), hint)
}
