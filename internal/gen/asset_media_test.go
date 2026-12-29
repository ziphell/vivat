package gen

import (
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestAssetMediaDurationUsedByQuoteWithoutReprobe(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	store := assets.NewStore(home)
	asset, err := store.PutBytes(writeQuoteWAVBytes(6), "audio/wav", assets.Source{Kind: "upload"})
	if err != nil {
		t.Fatalf("put asset: %v", err)
	}
	if asset.Media == nil || asset.Media.DurationSeconds == nil {
		t.Fatalf("asset media missing: %+v", asset.Media)
	}

	ref, err := ResolveMediaRef("asset:"+asset.ID, "audio")
	if err != nil {
		t.Fatalf("resolve ref: %v", err)
	}
	if got, _ := ref.Metadata[protocol.MediaDurationSecondsKey].(float64); got < 5.99 || got > 6.01 {
		t.Fatalf("ref metadata duration = %v, want ~6", ref.Metadata[protocol.MediaDurationSecondsKey])
	}

	const pack = `{
  "schemaVersion": 1,
  "name": "asset-audio-seconds",
  "currency": "CNY",
  "entries": {
    "volcengine-ark-audio/doubao-seed-audio-1-5-261128": {
      "tiers": [{"meter": "audio_in_seconds", "unit": "per_minute", "unitPrice": 1.0}]
    }
  }
}`
	if _, _, err := pricing.Install(home, []byte(pack)); err != nil {
		t.Fatal(err)
	}
	adapter, err := LoadAdapter("volcengine-ark-audio", protocol.CapabilityAudio)
	if err != nil {
		t.Fatal(err)
	}
	req := Request{
		Capability: protocol.CapabilityAudio,
		ProviderID: "ark-main",
		Model:      "doubao-seed-audio-1-5-261128",
		Prompt:     "hello",
		Audios:     []protocol.MediaReference{ref},
	}
	quote := computeQuote(req, adapter, time.Now())
	if quote == nil || quote.Status != pricing.QuoteExact || quote.Microcredits != 100000 {
		t.Fatalf("quote = %+v, want exact 100000 from asset media duration", quote)
	}
	_ = config.Home()
}
