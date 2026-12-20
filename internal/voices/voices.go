// Package voices holds the embedded preset voice catalogs for Doubao speech
// synthesis: TTS 2.0 (seed-tts-2.0, also the preset speakers Seed Audio 1.5
// accepts through speaker://<id>) and TTS 3.0 (doubao-seed-tts-3.0).
//
// The catalogs are static reference data synced from the official voice list
// pages; they are never validated against at request time, because cloned and
// custom voices (ICL / Files API) use ids that are not in these tables.
package voices

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

//go:embed data/*.json
var dataFS embed.FS

// Voice is one preset speaker.
type Voice struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Hint         string   `json:"hint,omitempty"`
	Scene        string   `json:"scene,omitempty"`
	Language     string   `json:"language,omitempty"`
	Capabilities string   `json:"capabilities,omitempty"`
	Tags         []string `json:"tags,omitempty"`
}

// Family is one generation's voice catalog.
type Family struct {
	ID      string  `json:"id"`
	Label   string  `json:"label"`
	Source  string  `json:"source"`
	Updated string  `json:"updated"`
	Notes   string  `json:"notes,omitempty"`
	Count   int     `json:"count"`
	Voices  []Voice `json:"voices"`
}

// FamilyIDs lists the embedded families in display order.
var FamilyIDs = []string{"tts-2.0", "tts-3.0"}

var familyAliases = map[string]string{
	"2":               "tts-2.0",
	"2.0":             "tts-2.0",
	"tts2":            "tts-2.0",
	"tts-2":           "tts-2.0",
	"doubao-tts-2.0":  "tts-2.0",
	"seed-tts-2.0":    "tts-2.0",
	"seed-audio-1.5":  "tts-2.0",
	"seed-audio-1-5":  "tts-2.0",
	"3":               "tts-3.0",
	"3.0":             "tts-3.0",
	"tts3":            "tts-3.0",
	"tts-3":           "tts-3.0",
	"doubao-tts-3.0":  "tts-3.0",
	"seed-tts-3.0":    "tts-3.0",
	"doubao-seed-tts": "tts-3.0",
}

// ResolveFamily maps a family id or alias to its canonical id.
func ResolveFamily(id string) string {
	key := strings.ToLower(strings.TrimSpace(id))
	if canonical, ok := familyAliases[key]; ok {
		return canonical
	}
	return key
}

var (
	loadOnce sync.Once
	loaded   []Family
	loadErr  error
)

func load() ([]Family, error) {
	loadOnce.Do(func() {
		families := make([]Family, 0, len(FamilyIDs))
		for _, id := range FamilyIDs {
			raw, err := dataFS.ReadFile("data/" + id + ".json")
			if err != nil {
				loadErr = fmt.Errorf("voices: read %s: %w", id, err)
				return
			}
			var family Family
			if err := json.Unmarshal(raw, &family); err != nil {
				loadErr = fmt.Errorf("voices: parse %s: %w", id, err)
				return
			}
			family.ID = id
			family.Count = len(family.Voices)
			families = append(families, family)
		}
		loaded = families
	})
	return loaded, loadErr
}

func cloneFamily(f Family, keep func(Voice) bool) Family {
	out := f
	out.Voices = make([]Voice, 0, len(f.Voices))
	for _, v := range f.Voices {
		if keep == nil || keep(v) {
			out.Voices = append(out.Voices, v)
		}
	}
	out.Count = len(out.Voices)
	return out
}

// All returns every embedded family with its full voice list.
func All() ([]Family, error) {
	families, err := load()
	if err != nil {
		return nil, err
	}
	out := make([]Family, len(families))
	for i, f := range families {
		out[i] = cloneFamily(f, nil)
	}
	return out, nil
}

// Get returns one family by id or alias.
func Get(id string) (*Family, error) {
	families, err := load()
	if err != nil {
		return nil, err
	}
	want := ResolveFamily(id)
	for _, f := range families {
		if f.ID == want {
			out := cloneFamily(f, nil)
			return &out, nil
		}
	}
	return nil, fmt.Errorf("unknown voice family %q (available: %s)", id, strings.Join(FamilyIDs, ", "))
}

// Filter returns the families (optionally narrowed to one family id or alias)
// with voices matching query (case-insensitive substring over id, name, hint,
// scene, language, capabilities and tags). An empty query keeps every voice;
// with a query, families left with no match are omitted.
func Filter(familyID, query string) ([]Family, error) {
	families, err := load()
	if err != nil {
		return nil, err
	}
	want := ""
	if strings.TrimSpace(familyID) != "" {
		want = ResolveFamily(familyID)
	}
	known := false
	for _, f := range families {
		if f.ID == want {
			known = true
		}
	}
	if want != "" && !known {
		return nil, fmt.Errorf("unknown voice family %q (available: %s)", familyID, strings.Join(FamilyIDs, ", "))
	}
	q := strings.ToLower(strings.TrimSpace(query))
	var keep func(Voice) bool
	if q != "" {
		keep = func(v Voice) bool { return matches(v, q) }
	}
	out := make([]Family, 0, len(families))
	for _, f := range families {
		if want != "" && f.ID != want {
			continue
		}
		filtered := cloneFamily(f, keep)
		if keep != nil && len(filtered.Voices) == 0 {
			continue
		}
		out = append(out, filtered)
	}
	return out, nil
}

func matches(v Voice, q string) bool {
	fields := []string{v.ID, v.Name, v.Hint, v.Scene, v.Language, v.Capabilities, strings.Join(v.Tags, " ")}
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), q) {
			return true
		}
	}
	return false
}

// Families returns the ids of the families carrying at least one voice.
func Families(list []Family) []string {
	out := make([]string, 0, len(list))
	for _, f := range list {
		out = append(out, f.ID)
	}
	sort.Strings(out)
	return out
}
