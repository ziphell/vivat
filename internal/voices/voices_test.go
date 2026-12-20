package voices

import (
	"strings"
	"testing"
)

func TestEmbeddedFamilies(t *testing.T) {
	families, err := All()
	if err != nil {
		t.Fatal(err)
	}
	if len(families) != 2 || families[0].ID != "tts-2.0" || families[1].ID != "tts-3.0" {
		t.Fatalf("families = %+v", families)
	}
	counts := map[string]int{"tts-2.0": 466, "tts-3.0": 69}
	for _, fam := range families {
		if fam.Count != counts[fam.ID] || len(fam.Voices) != counts[fam.ID] {
			t.Fatalf("%s count = %d/%d, want %d", fam.ID, fam.Count, len(fam.Voices), counts[fam.ID])
		}
		if fam.Source == "" || fam.Label == "" {
			t.Fatalf("%s missing metadata: %+v", fam.ID, fam)
		}
		seen := map[string]bool{}
		for _, v := range fam.Voices {
			if v.ID == "" || v.Name == "" {
				t.Fatalf("%s has empty voice field: %+v", fam.ID, v)
			}
			if seen[v.ID] {
				t.Fatalf("%s duplicate voice id %s", fam.ID, v.ID)
			}
			seen[v.ID] = true
			if !strings.Contains(v.ID, "uranus") {
				t.Fatalf("%s voice id %q is not a 2.0/3.0 uranus-era id", fam.ID, v.ID)
			}
			if fam.ID == "tts-3.0" && (!strings.HasPrefix(v.ID, "multi_") || !strings.HasSuffix(v.ID, "_v3_uranus_bigtts")) {
				t.Fatalf("tts-3.0 voice id %q should be multi_*_v3_uranus_bigtts", v.ID)
			}
		}
	}
}

func TestFilterByFamilyAliasAndSearch(t *testing.T) {
	cases := []struct {
		family, query string
		wantFamily    string
		wantID        string
	}{
		{"tts-3.0", "团子", "tts-3.0", "multi_female_tuanzi_v3_uranus_bigtts"},
		{"3.0", "tuanzi", "tts-3.0", "multi_female_tuanzi_v3_uranus_bigtts"},
		{"tts-2.0", "zh_female_vv_uranus_bigtts", "tts-2.0", "zh_female_vv_uranus_bigtts"},
		{"seed-audio-1.5", "vivi", "tts-2.0", "zh_female_vv_uranus_bigtts"},
		{"seed-tts-2.0", "zh_female_vv_uranus_bigtts", "tts-2.0", "zh_female_vv_uranus_bigtts"},
		{"", "multi_female_peiqi_v3_uranus_bigtts", "tts-3.0", "multi_female_peiqi_v3_uranus_bigtts"},
	}
	for _, tc := range cases {
		families, err := Filter(tc.family, tc.query)
		if err != nil {
			t.Fatalf("Filter(%q,%q): %v", tc.family, tc.query, err)
		}
		if len(families) != 1 || families[0].ID != tc.wantFamily {
			t.Fatalf("Filter(%q,%q) families = %+v", tc.family, tc.query, families)
		}
		found := false
		for _, v := range families[0].Voices {
			if v.ID == tc.wantID {
				found = true
			}
		}
		if !found {
			t.Fatalf("Filter(%q,%q) missing %s: %+v", tc.family, tc.query, tc.wantID, families[0].Voices)
		}
	}
}

func TestFilterTagsSceneAndErrors(t *testing.T) {
	// 3.0 tags (抖音同款 etc.) are searchable
	families, err := Filter("tts-3.0", "抖音同款")
	if err != nil || len(families) != 1 || families[0].Count == 0 {
		t.Fatalf("tag search: families=%+v err=%v", families, err)
	}
	// 2.0 hints carry scene · language
	families, err = Filter("tts-2.0", "美式英语")
	if err != nil || len(families) != 1 || families[0].Count == 0 {
		t.Fatalf("hint search: families=%+v err=%v", families, err)
	}
	if _, err := Filter("nope", ""); err == nil || !strings.Contains(err.Error(), "unknown voice family") {
		t.Fatalf("unknown family err = %v", err)
	}
	// Filter returns copies: mutating results must not affect later calls.
	families, _ = Filter("tts-3.0", "")
	families[0].Voices[0].Name = "mutated"
	again, _ := Get("tts-3.0")
	if again.Voices[0].Name == "mutated" {
		t.Fatal("Filter leaked internal slice state")
	}
	if got, err := Get("4.0"); err == nil {
		t.Fatalf("Get(4.0) = %+v, want error", got)
	}
}
