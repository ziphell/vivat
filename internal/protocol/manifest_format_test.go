package protocol

import (
	"context"
	"strings"
	"testing"
)

func TestManifestTextMediaFormatAudioAliases(t *testing.T) {
	cases := map[string]string{
		"audio/mpeg":      "mp3",
		"audio/mp3":       "mp3",
		"audio/x-mp3":     "mp3",
		"audio/wav":       "wav",
		"audio/x-wav":     "wav",
		"audio/ogg":       "ogg",
		"audio/opus":      "ogg",
		"audio/x-opus":    "ogg",
		"application/ogg": "ogg",
		"audio/flac":      "flac",
		"audio/pcm":       "pcm",
		"audio/L16":       "pcm",
		"audio/mp4":       "mp4",
		"audio/x-m4a":     "mp4",
		"audio/aac":       "aac",
		"video/quicktime": "mov",
	}
	for mimeType, want := range cases {
		if got := manifestTextMediaFormat(mimeType); got != want {
			t.Errorf("manifestTextMediaFormat(%q) = %q, want %q", mimeType, got, want)
		}
	}
}

func TestManifestTextInputAudioFormats(t *testing.T) {
	cases := []struct{ format, mime, wantFormat string }{
		{"mp3", "audio/mpeg", "mp3"},
		{"wav", "audio/wav", "wav"},
		{"ogg", "audio/ogg", "ogg"},
		{"opus", "audio/ogg", "ogg"},
		{"ogg_opus", "audio/ogg", "ogg"},
		{"flac", "audio/flac", "flac"},
		{"m4a", "audio/mp4", "mp4"},
		{"aac", "audio/aac", "aac"},
		{"pcm", "audio/pcm", "pcm"},
		{"webm", "audio/webm", "webm"},
	}
	for _, tc := range cases {
		values := manifestRequestValues(GenerationRequest{
			Capability: CapabilityText,
			Messages: []Message{{Role: "user", Content: []any{
				map[string]any{"type": "input_audio", "input_audio": map[string]any{"data": "AAAA", "format": tc.format}},
			}}},
		})
		parts := values["textMessages"].([]any)[0].(map[string]any)["parts"].([]any)
		part := parts[0].(map[string]any)
		if part["valid"] != true || part["mimeType"] != tc.mime || part["format"] != tc.wantFormat {
			t.Errorf("input_audio format %q -> %#v, want valid %s/%s", tc.format, part, tc.mime, tc.wantFormat)
		}
	}
}

func TestManifestInlineMediaMIMEHints(t *testing.T) {
	cases := []struct{ hint, want string }{
		{"ogg_opus", "audio/ogg"},
		{"opus", "audio/ogg"},
		{"pcm", "audio/pcm"},
		{"l16", "audio/pcm"},
		{"flac", "audio/flac"},
		{"m4a", "audio/mp4"},
		{"aac", "audio/aac"},
		{"mp3", "audio/mpeg"},
		{"audio/mp3", "audio/mpeg"},
		{"wav", "audio/wav"},
		{"", "audio/mpeg"},
	}
	for _, tc := range cases {
		if got := manifestInlineMediaMIME("audio", tc.hint); got != tc.want {
			t.Errorf("manifestInlineMediaMIME(audio, %q) = %q, want %q", tc.hint, got, tc.want)
		}
	}
}

func TestManifestGenerateAudioTriState(t *testing.T) {
	manifest := []byte(`{
		"apiVersion":"yingce.plugin/v1","id":"tristate-audio","version":"1.0.0","name":"Tristate Audio","author":"Test","documentation":"# T",
		"contributes":{"providers":[{
			"id":"tristate-audio","label":"Tristate","capabilities":["video"],"scopes":["canvas"],
			"create":{"method":"POST","path":"/videos","contentType":"application/json","body":{"model":{"$ref":"request.model"},"generate_audio":{"$ref":"request.generateAudio"},"coalesced":{"$coalesce":[{"$ref":"request.generateAudio"},"default-on"]}}},
			"response":{"status":"succeeded"}
		}]}
	}`)
	adapter, err := LoadManifest(manifest)
	if err != nil {
		t.Fatal(err)
	}
	falseVal := false
	trueVal := true
	cases := []struct {
		name string
		val  *bool
		want bool // whether generate_audio is present
	}{
		{"omitted", nil, false},
		{"explicit false", &falseVal, true},
		{"explicit true", &trueVal, true},
	}
	for _, tc := range cases {
		spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Capability: CapabilityVideo, Model: "m", GenerateAudio: tc.val}})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		body := spec.Body.(map[string]any)
		v, exists := body["generate_audio"]
		if exists != tc.want {
			t.Fatalf("%s: generate_audio exists=%v (%v), want exists=%v", tc.name, exists, v, tc.want)
		}
		if exists && v != *tc.val {
			t.Fatalf("%s: generate_audio = %v, want %v", tc.name, v, *tc.val)
		}
		coalesced := body["coalesced"]
		switch {
		case tc.val == nil:
			if coalesced != "default-on" {
				t.Fatalf("omitted coalesce = %v, want default-on", coalesced)
			}
		case *tc.val == false:
			if coalesced != false {
				t.Fatalf("explicit false coalesce = %v, want false", coalesced)
			}
		case *tc.val == true:
			if coalesced != true {
				t.Fatalf("explicit true coalesce = %v, want true", coalesced)
			}
		}
	}
}

func TestManifestPathRejectsEmptySegment(t *testing.T) {
	manifest := []byte(`{
		"apiVersion":"yingce.plugin/v1","id":"path-test","version":"1.0.0","name":"Path Test","author":"Test","documentation":"# T",
		"contributes":{"providers":[{
			"id":"path-test","label":"Path Test","capabilities":["audio"],"scopes":["user.custom-channel"],
			"create":{"method":"POST","path":"/v1/things/{{voice}}/streaming","pathTemplate":{"$concat":["/v1/things/",{"$ref":"request.extra.voice"},"/streaming"]},"contentType":"application/json","body":{}},
			"response":{"status":"succeeded"}
		}]}
	}`)
	adapter, err := LoadManifest(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Capability: CapabilityAudio}}); err == nil || !strings.Contains(err.Error(), "empty path segment") {
		t.Fatalf("missing path param err = %v", err)
	}
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Capability: CapabilityAudio, Extra: map[string]any{"voice": "v-1"}}})
	if err != nil || spec.Path != "/v1/things/v-1/streaming" {
		t.Fatalf("with path param = %q, %v", spec.Path, err)
	}
}
