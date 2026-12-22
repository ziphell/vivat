package cli

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseExtraDottedPaths(t *testing.T) {
	got, err := parseExtra([]string{
		"audioOperation=separate",
		"dubbing.targetLanguage=en",
		"dubbing.subtitleSrt=https://example.test/s.srt",
		"dubbing.glossaries=[{\"source\":\"a\",\"target\":\"b\"}]",
		"audioSlots=[{\"kind\":\"voice\",\"uri\":\"speaker://v1\"}]",
		"maxTokens=1000",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"audioOperation": "separate",
		"maxTokens":      float64(1000),
		"dubbing": map[string]any{
			"targetLanguage": "en",
			"subtitleSrt":    "https://example.test/s.srt",
			"glossaries":     []any{map[string]any{"source": "a", "target": "b"}},
		},
		"audioSlots": []any{map[string]any{"kind": "voice", "uri": "speaker://v1"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseExtra = %#v, want %#v", got, want)
	}
	// A JSON object value and dotted siblings merge into the same nested map.
	merged, err := parseExtra([]string{`dubbing={"targetLanguage":"ja"}`, "dubbing.dialogueEnhancement=low"})
	if err != nil {
		t.Fatal(err)
	}
	dub := merged["dubbing"].(map[string]any)
	if dub["targetLanguage"] != "ja" || dub["dialogueEnhancement"] != "low" {
		t.Fatalf("merged dubbing = %#v", dub)
	}
}

func TestParseExtraDottedPathErrors(t *testing.T) {
	for _, values := range [][]string{
		{"dubbing..targetLanguage=en"},
		{".dubbing.targetLanguage=en"},
		{"dubbing.targetLanguage.=en"},
		{"dubbing=en", "dubbing.targetLanguage=en"},
	} {
		if _, err := parseExtra(values); err == nil {
			t.Errorf("parseExtra(%v) succeeded, want error", values)
		} else if !strings.Contains(err.Error(), "extra") {
			t.Errorf("parseExtra(%v) error = %v", values, err)
		}
	}
}
