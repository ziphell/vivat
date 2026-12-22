package gen

import (
	"context"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestVolcengineTranscriptionFormatFromMime(t *testing.T) {
	cfg := &config.Config{Providers: map[string]config.Provider{
		"v": {Protocol: "volcengine-transcription", APIKey: "k", BaseURL: "https://api.example.test", Models: []string{"volc.seedasr.auc"}},
	}}
	cases := map[string]string{
		"https://example.test/a.mp3": "mp3",
		"https://example.test/a.wav": "wav",
		"https://example.test/a.ogg": "ogg",
	}
	for rawURL, want := range cases {
		refs, err := ResolveMediaRefs([]string{rawURL}, "audio")
		if err != nil {
			t.Fatal(err)
		}
		res, err := Run(context.Background(), cfg, Request{
			Capability: protocol.CapabilityTranscription,
			ProviderID: "v",
			Model:      "volc.seedasr.auc",
			Audios:     refs,
			DryRun:     true,
			Timeout:    time.Second,
		})
		if err != nil {
			t.Fatalf("dry run %s: %v", rawURL, err)
		}
		body, ok := res.Plan.Body.(map[string]any)
		if !ok {
			t.Fatalf("plan body = %#v", res.Plan.Body)
		}
		audio, ok := body["audio"].(map[string]any)
		if !ok {
			t.Fatalf("plan audio = %#v", body["audio"])
		}
		if audio["format"] != want {
			t.Errorf("%s: audio.format = %v, want %s", rawURL, audio["format"], want)
		}
	}
}
