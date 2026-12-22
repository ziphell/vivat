package protocol

import (
	"reflect"
	"testing"
)

func TestManifestRequestValuesSynthesizesAudioSlots(t *testing.T) {
	values := manifestRequestValues(GenerationRequest{
		Capability:    CapabilityAudio,
		InterfaceType: "maas-seed-audio-1-5",
		Audios: []MediaReference{
			{Kind: "audio", URL: "https://example.test/ref.mp3"},
			{Kind: "audio", DataURL: "data:audio/mpeg;base64,AAAA"},
		},
		Extra: map[string]any{"audioVoice": "zh_female_x"},
	})
	extra, ok := values["extra"].(map[string]any)
	if !ok {
		t.Fatalf("extra = %#v", values["extra"])
	}
	slots, ok := extra["audioSlots"].([]any)
	if !ok || len(slots) != 3 {
		t.Fatalf("audioSlots = %#v", extra["audioSlots"])
	}
	first := slots[0].(map[string]any)
	second := slots[1].(map[string]any)
	voice := slots[2].(map[string]any)
	if first["kind"] != "audio" || first["uri"] != "https://example.test/ref.mp3" {
		t.Fatalf("audio slot 0 = %#v", first)
	}
	if second["kind"] != "audio" || second["uri"] != "data:audio/mp3;base64,AAAA" {
		t.Fatalf("audio slot 1 = %#v", second)
	}
	if voice["kind"] != "voice" || voice["uri"] != "speaker://zh_female_x" {
		t.Fatalf("voice slot = %#v", voice)
	}
	if extra["audioVoice"] != "zh_female_x" {
		t.Fatalf("audioVoice lost: %#v", extra)
	}

	// An explicit audioSlots list always wins and is not merged.
	explicit := []any{map[string]any{"kind": "voice", "uri": "speaker://v"}}
	values = manifestRequestValues(GenerationRequest{
		Capability: CapabilityAudio,
		Audios:     []MediaReference{{Kind: "audio", URL: "https://example.test/ref.mp3"}},
		Extra:      map[string]any{"audioSlots": explicit},
	})
	if got := values["extra"].(map[string]any)["audioSlots"]; !reflect.DeepEqual(got, explicit) {
		t.Fatalf("explicit audioSlots changed: %#v", got)
	}

	// An already-prefixed speaker URI is not prefixed twice.
	values = manifestRequestValues(GenerationRequest{
		Capability: CapabilityAudio,
		Extra:      map[string]any{"audioVoice": "speaker://v2"},
	})
	slots = values["extra"].(map[string]any)["audioSlots"].([]any)
	if len(slots) != 1 || slots[0].(map[string]any)["uri"] != "speaker://v2" {
		t.Fatalf("speaker voice slot = %#v", slots)
	}

	// Without audio refs or a voice nothing is added.
	values = manifestRequestValues(GenerationRequest{
		Capability: CapabilityAudio,
		Extra:      map[string]any{"other": 1},
	})
	if _, exists := values["extra"].(map[string]any)["audioSlots"]; exists {
		t.Fatalf("unexpected audioSlots: %#v", values["extra"])
	}

	// Other protocols keep the standard audio/mpeg data URI header.
	values = manifestRequestValues(GenerationRequest{
		Capability:    CapabilityAudio,
		InterfaceType: "acme-audio",
		Audios:        []MediaReference{{Kind: "audio", DataURL: "data:audio/mpeg;base64,AAAA"}},
	})
	slots = values["extra"].(map[string]any)["audioSlots"].([]any)
	if slots[0].(map[string]any)["uri"] != "data:audio/mpeg;base64,AAAA" {
		t.Fatalf("non-seed protocol audioSlots rewritten: %#v", slots)
	}
	if audios := values["audios"].([]any); audios[0].(map[string]any)["value"] != "data:audio/mpeg;base64,AAAA" {
		t.Fatalf("non-seed protocol media value rewritten: %#v", audios)
	}
}

func TestManifestMediaValuesUsesAudioMp3DataURLHeader(t *testing.T) {
	values := manifestMediaValues([]MediaReference{
		{Kind: "audio", MIMEType: "audio/mpeg", DataURL: "data:audio/mpeg;base64,AAAA", Order: 0},
		{Kind: "audio", MIMEType: "audio/mpeg", URL: "https://example.test/a.mp3", Order: 1},
		{Kind: "audio", MIMEType: "audio/wav", DataURL: "data:audio/wav;base64,AAAA", Order: 2},
	}, true)
	first := values[0].(map[string]any)
	if first["value"] != "data:audio/mp3;base64,AAAA" || first["dataUrl"] != "data:audio/mp3;base64,AAAA" {
		t.Fatalf("mp3 data URL not rewritten: %#v", first)
	}
	if first["url"] != "" || first["mimeType"] != "audio/mpeg" {
		t.Fatalf("mp3 fields = %#v", first)
	}
	source := first["source"].(map[string]any)
	if source["value"] != "data:audio/mp3;base64,AAAA" {
		t.Fatalf("mp3 source = %#v", source)
	}
	second := values[1].(map[string]any)
	if second["value"] != "https://example.test/a.mp3" {
		t.Fatalf("url ref changed: %#v", second)
	}
	third := values[2].(map[string]any)
	if third["value"] != "data:audio/wav;base64,AAAA" {
		t.Fatalf("wav ref changed: %#v", third)
	}
	// Without the SeedAudio alias, the standard audio/mpeg header is kept.
	plain := manifestMediaValues([]MediaReference{{Kind: "audio", MIMEType: "audio/mpeg", DataURL: "data:audio/mpeg;base64,AAAA"}}, false)
	if got := plain[0].(map[string]any)["value"]; got != "data:audio/mpeg;base64,AAAA" {
		t.Fatalf("non-seed audio data URL rewritten: %#v", got)
	}
}
