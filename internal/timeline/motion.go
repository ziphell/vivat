package timeline

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// MotionSourcesFor returns the motion component sources a render page needs
// (job.motionComponents): the built-in components plus any bundle templates
// under <baseDir>/templates/<id>/component.js (+ component.json). Components
// whose manifest sets "three": true also get the shared Three.js source.
func motionTemplateRoots(baseDir string) []string {
	var roots []string
	if strings.TrimSpace(baseDir) != "" {
		roots = append(roots, filepath.Join(baseDir, "templates"))
		parent := filepath.Dir(filepath.Clean(baseDir))
		if parent != "" && parent != filepath.Clean(baseDir) {
			if _, err := os.Stat(filepath.Join(parent, "vivat.project.json")); err == nil {
				roots = append(roots, filepath.Join(parent, "templates"))
			}
		}
	}
	// User-level motion plugins ($VIVAT_HOME/motion/<id>) are shared across
	// timelines and come last so timeline/project templates can override them.
	roots = append(roots, GlobalMotionRoot())
	return roots
}

func MotionSourcesFor(baseDir string) map[string]any {
	loadTimelineData()
	out := map[string]any{}
	for _, m := range tlMotionBuiltin {
		source := map[string]any{"manifest": motionRenderManifest(m.Manifest)}
		if code, ok := m.Source["code"].(string); ok && code != "" {
			source["code"] = code
		}
		if three, _ := m.Manifest["three"].(bool); three {
			source["threeCode"] = string(timelineThreeJS)
		}
		out[m.ID] = source
	}
	for _, root := range motionTemplateRoots(baseDir) {
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || entry.Name() != "component.js" {
				return nil
			}
			dir := filepath.Dir(path)
			rel, rerr := filepath.Rel(root, dir)
			if rerr != nil {
				return nil
			}
			id := filepath.ToSlash(rel)
			if id == "." || id == "" {
				return nil
			}
			if _, exists := out[id]; exists {
				return nil
			}
			code, cerr := os.ReadFile(path)
			if cerr != nil {
				return nil
			}
			source := map[string]any{"code": string(code)}
			manifest := map[string]any{}
			if raw, merr := os.ReadFile(filepath.Join(dir, "component.json")); merr == nil {
				_ = json.Unmarshal(raw, &manifest)
			}
			source["manifest"] = motionRenderManifest(manifest)
			if three, _ := manifest["three"].(bool); three {
				source["threeCode"] = string(timelineThreeJS)
			}
			out[id] = source
			return nil
		})
	}
	return out
}

// MotionSourcesForDocument returns only the motion component sources actually
// referenced by visible overlays of doc. Snapshot/export/storyboard jobs use it
// instead of MotionSourcesFor so a timeline without motion overlays carries no
// component code (and the ~750KB Three.js runtime is only attached when a
// referenced component declares "three": true).
func MotionSourcesForDocument(doc *Document, baseDir string) map[string]any {
	out := map[string]any{}
	if doc == nil {
		return out
	}
	used := map[string]bool{}
	for _, track := range doc.Tracks {
		if track.Hidden {
			continue
		}
		for _, ov := range track.Overlays {
			if ov.Kind == "motion" && strings.TrimSpace(ov.ComponentID) != "" {
				used[strings.TrimSpace(ov.ComponentID)] = true
			}
		}
	}
	if len(used) == 0 {
		return out
	}
	all := MotionSourcesFor(baseDir)
	for id := range used {
		if source, ok := all[id]; ok {
			out[id] = source
		}
	}
	return out
}

// motionRenderManifest returns a shallow copy of a motion manifest prepared for
// the snapshot/export pages: fontFamily is normalized to the catalog font id
// (defaulting to Noto Sans SC), and fontFamilyStack carries the catalog CSS
// family list so the page draws with a project font file or an installed copy
// of the same commercial-safe font instead of a hard-coded fallback stack.
func motionRenderManifest(manifest map[string]any) map[string]any {
	out := make(map[string]any, len(manifest)+2)
	for k, v := range manifest {
		out[k] = v
	}
	raw, _ := out["fontFamily"].(string)
	raw = strings.TrimSpace(raw)
	id := ProjectFontIDOf(raw)
	if id == "" && raw == "" {
		id = DefaultFontID()
	}
	if id != "" {
		out["fontFamily"] = id
		out["fontFamilyStack"] = cssFontFamilyStack(id)
	}
	return out
}

// MotionManifestFor resolves a motion component's manifest: a built-in first,
// then <baseDir>/templates/<id>/component.json.
func MotionManifestFor(baseDir, id string) (map[string]any, bool) {
	loadTimelineData()
	id = strings.TrimSpace(id)
	for _, m := range tlMotionBuiltin {
		if m.ID == id {
			return copyMap(m.Manifest), true
		}
	}
	if id == "" {
		return nil, false
	}
	for _, root := range motionTemplateRoots(baseDir) {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(id), "component.json"))
		if err != nil {
			continue
		}
		manifest := map[string]any{}
		if err := json.Unmarshal(raw, &manifest); err != nil {
			continue
		}
		return manifest, true
	}
	return nil, false
}

// MotionComponentIDs lists the component ids available for a bundle, sorted.
func MotionComponentIDs(baseDir string) []string {
	loadTimelineData()
	seen := map[string]bool{}
	for _, m := range tlMotionBuiltin {
		seen[m.ID] = true
	}
	for id := range MotionSourcesFor(baseDir) {
		seen[id] = true
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// MotionDefaultBox returns the manifest's defaultBox as a Box when present.
func MotionDefaultBox(manifest map[string]any) *Box {
	raw, ok := manifest["defaultBox"].(map[string]any)
	if !ok {
		return nil
	}
	b := &Box{X: toFloat(raw["x"]), Y: toFloat(raw["y"]), W: toFloat(raw["w"]), H: toFloat(raw["h"])}
	if b.W <= 0 {
		b.W = 1
	}
	if b.H <= 0 {
		b.H = 1
	}
	return b
}
