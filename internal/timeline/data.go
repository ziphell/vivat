package timeline

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

//go:embed data/*.json data/*.md
var timelineDataFS embed.FS

// TextTemplate is a declared text look (preset/style/box/animation + sample line).
type TextTemplate struct {
	ID          string         `json:"id"`
	Label       string         `json:"label"`
	Sample      string         `json:"sample"`
	Box         Box            `json:"box"`
	Preset      string         `json:"preset,omitempty"`
	Style       map[string]any `json:"style"`
	Animation   map[string]any `json:"animation,omitempty"`
	Category    string         `json:"category,omitempty"`
	Tags        []string       `json:"tags,omitempty"`
	When        string         `json:"when,omitempty"`
	Description string         `json:"-"`
}

// SafeFont is one commercial-safe project font.
type SafeFont struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Family   string   `json:"family"`
	Aliases  []string `json:"aliases"`
	License  string   `json:"license"`
	Category string   `json:"category"`
}

// BuiltinMotion is one built-in motion component (manifest + classic-script source).
type BuiltinMotion struct {
	ID       string         `json:"id"`
	Manifest map[string]any `json:"manifest"`
	Source   map[string]any `json:"source"`
}

var (
	tlDataOnce  sync.Once
	tlTemplates struct {
		Categories []string       `json:"categories"`
		Templates  []TextTemplate `json:"templates"`
	}
	tlFonts struct {
		DefaultFontID string     `json:"defaultFontId"`
		Fonts         []SafeFont `json:"fonts"`
	}
	tlRestricted struct {
		Exact    []string `json:"exact"`
		Contains []string `json:"contains"`
		Prefixes []string `json:"prefixes"`
	}
	tlOverlayVocab struct {
		Animations map[string]any `json:"animations"`
		Presets    map[string]any `json:"presets"`
	}
	tlMotionBuiltin []BuiltinMotion
	tlCommands      []map[string]any
)

func loadTimelineData() {
	tlDataOnce.Do(func() {
		read := func(name string, dest any) {
			raw, err := timelineDataFS.ReadFile("data/" + name)
			if err != nil {
				panic("timeline data " + name + ": " + err.Error())
			}
			if err := json.Unmarshal(raw, dest); err != nil {
				panic("timeline data " + name + ": " + err.Error())
			}
		}
		read("text-templates.json", &tlTemplates)
		read("fonts.json", &tlFonts)
		read("restricted-fonts.json", &tlRestricted)
		read("overlay-vocab.json", &tlOverlayVocab)
		read("motion-builtin.json", &tlMotionBuiltin)
		read("commands.json", &tlCommands)
	})
}

// CommandCatalog returns the field-level schema of every apply op.
func CommandCatalog() []map[string]any {
	loadTimelineData()
	out := make([]map[string]any, len(tlCommands))
	copy(out, tlCommands)
	return out
}

// ReferenceMarkdown returns the TLML reference: file format, timing, and the
// semantics of transitions, chroma key, masks, keyframes and overlays.
func ReferenceMarkdown() string {
	loadTimelineData()
	raw, err := timelineDataFS.ReadFile("data/tlml-reference.md")
	if err != nil {
		return ""
	}
	return string(raw)
}

// Templates returns the embedded text template catalog.
func Templates() []TextTemplate {
	loadTimelineData()
	out := make([]TextTemplate, len(tlTemplates.Templates))
	copy(out, tlTemplates.Templates)
	return out
}

// TemplateCategories lists the template gallery categories.
func TemplateCategories() []string {
	loadTimelineData()
	return append([]string(nil), tlTemplates.Categories...)
}

// TemplateByID looks up one template.
func TemplateByID(id string) (TextTemplate, bool) {
	loadTimelineData()
	for _, t := range tlTemplates.Templates {
		if t.ID == id {
			return t, true
		}
	}
	return TextTemplate{}, false
}

// SafeFonts returns the commercial-safe font catalog.
func SafeFonts() []SafeFont {
	loadTimelineData()
	out := make([]SafeFont, len(tlFonts.Fonts))
	copy(out, tlFonts.Fonts)
	return out
}

// DefaultFontID is the project font id used when a style names none.
func DefaultFontID() string {
	loadTimelineData()
	return tlFonts.DefaultFontID
}

func normalizeFont(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.Trim(value, `"'`)
	var b strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r >= 0x3400 && r <= 0x9fff:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// SafeFontOf matches a font id, family name, label or alias.
func SafeFontOf(value string) *SafeFont {
	loadTimelineData()
	if strings.TrimSpace(value) == "" {
		return nil
	}
	first := strings.Split(value, ",")[0]
	wanted := normalizeFont(first)
	if wanted == "" {
		return nil
	}
	for i := range tlFonts.Fonts {
		f := &tlFonts.Fonts[i]
		names := append([]string{strings.ReplaceAll(f.ID, "-", ""), f.ID, f.Family, f.Label}, f.Aliases...)
		for _, n := range names {
			if normalizeFont(n) == wanted {
				return f
			}
		}
	}
	return nil
}

// ProjectFontIDOf returns the canonical project font id for an id/family/alias.
func ProjectFontIDOf(value string) string {
	if f := SafeFontOf(value); f != nil {
		return f.ID
	}
	return ""
}

// IsRestrictedFontFamily reports whether one CSS family stack names a proprietary font.
func IsRestrictedFontFamily(value string) bool {
	loadTimelineData()
	if strings.TrimSpace(value) == "" {
		return false
	}
	for _, layer := range strings.Split(value, ",") {
		name := normalizeFont(layer)
		if name == "" {
			continue
		}
		for _, exact := range tlRestricted.Exact {
			if normalizeFont(exact) == name {
				return true
			}
		}
		for _, token := range tlRestricted.Contains {
			t := normalizeFont(token)
			if t != "" && strings.Contains(name, t) {
				return true
			}
		}
		for _, prefix := range tlRestricted.Prefixes {
			if strings.HasPrefix(name, prefix) {
				return true
			}
		}
	}
	return false
}

// RestrictedFontError is the refusal text for a proprietary font.
func RestrictedFontError(family string) string {
	return fmt.Sprintf("fontFamily %q is a restricted proprietary font; choose a commercial-safe font (default Noto Sans SC / Source Han Sans SC; also Alibaba PuHuiTi, Smiley Sans, LXGW WenKai).", family)
}

// ProjectFontError is the refusal text for a value that is not a project font id.
func ProjectFontError(value string) string {
	loadTimelineData()
	ids := make([]string, 0, len(tlFonts.Fonts))
	for _, f := range tlFonts.Fonts {
		ids = append(ids, f.ID)
	}
	return fmt.Sprintf("fontFamily %q is not a project font id. Use one of: %s. System fonts, CSS family stacks and generic families are refused — a fallback could pick a commercial system font.", value, strings.Join(ids, ", "))
}

// ValidateTextStyle enforces the font policy on a text style, like the editor's checkTextStyle.
// It also canonicalises a recognised font id/alias into its project font id.
func ValidateTextStyle(style map[string]any, where string) error {
	if style == nil {
		return nil
	}
	if err := normalizeStyleGradients(style); err != nil {
		return fmt.Errorf("%s: %w", where, err)
	}
	raw, ok := style["fontFamily"]
	if !ok || raw == nil {
		return nil
	}
	family, ok := raw.(string)
	if !ok || strings.TrimSpace(family) == "" {
		return nil
	}
	if IsRestrictedFontFamily(family) {
		return fmt.Errorf("%s: %s", where, RestrictedFontError(family))
	}
	if id := ProjectFontIDOf(family); id != "" {
		style["fontFamily"] = id
		return nil
	}
	return fmt.Errorf("%s: %s", where, ProjectFontError(family))
}

// OverlayAnimationNames lists the built-in text animation presets.
func OverlayAnimationNames() []string {
	loadTimelineData()
	out := make([]string, 0, len(tlOverlayVocab.Animations))
	for k := range tlOverlayVocab.Animations {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// OverlayPresetNames lists the text presets (subtitle, title, neon, label).
func OverlayPresetNames() []string {
	loadTimelineData()
	out := make([]string, 0, len(tlOverlayVocab.Presets))
	for k := range tlOverlayVocab.Presets {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// OverlayPresetDefinition returns the preset's default style/box from the catalog.
func OverlayPresetDefinition(name string) (map[string]any, bool) {
	loadTimelineData()
	raw, ok := tlOverlayVocab.Presets[name].(map[string]any)
	if !ok {
		return nil, false
	}
	return raw, true
}

// BuiltinMotions returns the built-in motion components.
func BuiltinMotions() []BuiltinMotion {
	loadTimelineData()
	out := make([]BuiltinMotion, len(tlMotionBuiltin))
	copy(out, tlMotionBuiltin)
	return out
}

// BuiltinMotionSource returns one built-in motion component by id.
func BuiltinMotionSource(id string) (BuiltinMotion, bool) {
	loadTimelineData()
	for _, m := range tlMotionBuiltin {
		if m.ID == id {
			return m, true
		}
	}
	return BuiltinMotion{}, false
}
