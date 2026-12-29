package gen

import (
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/protocol"
)

const ttsWeightedPricePack = `{
  "schemaVersion": 1,
  "name": "tts-weighted-chars",
  "currency": "CNY",
  "entries": {
    "vivat-api-ark-tts-3-0/doubao-seed-tts-3.0": {
      "tiers": [
        {"meter": "tts_chars", "unit": "per_item", "unitPrice": 0.0001}
      ]
    }
  }
}`

func TestQuoteTTSCharsWeightedFromPrompt(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	if _, _, err := pricing.Install(home, []byte(ttsWeightedPricePack)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	adapter, err := LoadAdapter("vivat-api-ark-tts-3-0", protocol.CapabilityAudio)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	req := Request{
		Capability: protocol.CapabilityAudio,
		ProviderID: "tts3",
		Model:      "doubao-seed-tts-3.0",
		Prompt:     "你好",
	}
	quote := computeQuote(req, adapter, time.Now())
	if quote == nil || quote.Status != pricing.QuoteExact {
		t.Fatalf("quote = %+v", quote)
	}
	if quote.Microcredits != 400 {
		t.Fatalf("quote cost = %d, want 400 (4 weighted chars × 0.0001)", quote.Microcredits)
	}
	found := false
	for _, comp := range quote.Components {
		if comp.Meter == "tts_chars" {
			found = true
			if comp.Qty != 4 || comp.Basis != "input" {
				t.Fatalf("tts_chars component = %+v", comp)
			}
		}
	}
	if !found {
		t.Fatalf("quote components = %+v, want tts_chars", quote.Components)
	}
}

func TestComputeBillingTTSCharsFallbackAndExplicit(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	if _, _, err := pricing.Install(home, []byte(ttsWeightedPricePack)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	adapter, err := LoadAdapter("vivat-api-ark-tts-3-0", protocol.CapabilityAudio)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	req := Request{
		Capability: protocol.CapabilityAudio,
		ProviderID: "tts3",
		Model:      "doubao-seed-tts-3.0",
		Prompt:     "你好",
	}
	job := &jobs.Job{ID: "job_tts", CreatedAt: time.Now()}

	// Streaming TTS 3.0 usage carries the plain count; weighted tts_chars is
	// derived from the submitted prompt (你好 = 4 weighted chars).
	b := computeBilling(req, adapter, job, map[string]any{"characters": float64(2)}, nil)
	if b == nil || b.Status != pricing.StatusComputed || b.CostMicros != 400 {
		t.Fatalf("billing = %+v", b)
	}
	if b.Usage == nil || b.Usage.TTSChars != 4 || b.Usage.Chars != 2 {
		t.Fatalf("billing usage = %+v", b.Usage)
	}

	// Input-derived meters are authoritative: a different upstream count does
	// not reprice the request.
	b2 := computeBilling(req, adapter, job, map[string]any{"characters": float64(2), "tts_characters": float64(6)}, nil)
	if b2 == nil || b2.CostMicros != 400 || b2.Usage.TTSChars != 4 {
		t.Fatalf("input-locked weighted billing = %+v usage=%+v", b2, b2.Usage)
	}

	// Input-priced jobs do not need a provider usage response at all.
	b3 := computeBilling(req, adapter, job, nil, nil)
	if b3 == nil || b3.Status != pricing.StatusComputed || b3.CostMicros != 400 || b3.Usage.TTSChars != 4 {
		t.Fatalf("billing without provider usage = %+v", b3)
	}

	// With an exact submission quote, the quoted cost is locked outright and
	// even a conflicting provider usage cannot change it.
	quote := computeQuote(req, adapter, time.Now())
	if quote == nil || quote.Status != pricing.QuoteExact || quote.Microcredits != 400 {
		t.Fatalf("quote = %+v", quote)
	}
	lockedJob := &jobs.Job{ID: "job_tts_locked", CreatedAt: time.Now(), Quote: quote}
	b4 := computeBilling(req, adapter, lockedJob, map[string]any{"tts_characters": float64(999), "duration_ms": float64(60000)}, nil)
	if b4 == nil || !b4.Locked || b4.CostMicros != 400 || b4.Status != pricing.StatusComputed {
		t.Fatalf("locked billing = %+v", b4)
	}
}

func TestQuoteAndBillingProbeInputMediaDurationWithoutUsage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	const pack = `{
  "schemaVersion": 1,
  "name": "audio-input-seconds",
  "currency": "CNY",
  "entries": {
    "volcengine-ark-audio/doubao-seed-audio-1-5-261128": {
      "tiers": [
        {"meter": "audio_in_seconds", "unit": "per_minute", "unitPrice": 1.0}
      ]
    }
  }
}`
	if _, _, err := pricing.Install(home, []byte(pack)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	adapter, err := LoadAdapter("volcengine-ark-audio", protocol.CapabilityAudio)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	wav := encodeQuoteDataURL("audio/wav", writeQuoteWAVBytes(6))
	req := Request{
		Capability: protocol.CapabilityAudio,
		ProviderID: "ark-main",
		Model:      "doubao-seed-audio-1-5-261128",
		Prompt:     "hello",
		Audios:     []protocol.MediaReference{{DataURL: wav, Kind: "audio", MIMEType: "audio/wav"}},
	}
	quote := computeQuote(req, adapter, time.Now())
	if quote == nil || quote.Status != pricing.QuoteExact || quote.Microcredits != 100000 {
		t.Fatalf("quote = %+v, want exact 100000 (6s / 60 × 1.0 元)", quote)
	}
	b := computeBilling(req, adapter, &jobs.Job{ID: "job_probe", CreatedAt: time.Now()}, nil, nil)
	if b == nil || b.Status != pricing.StatusComputed || b.CostMicros != 100000 {
		t.Fatalf("billing without usage = %+v, want 100000 from probed 6s input", b)
	}
	if b.Usage == nil || b.Usage.AudioInSeconds != 6 {
		t.Fatalf("billing usage = %+v", b.Usage)
	}
}

func TestQuotePerRequestIsExactAndLocked(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	const pack = `{
  "schemaVersion": 1,
  "name": "audio-per-request",
  "currency": "CNY",
  "entries": {
    "vivat-api-ark-tts-3-0/doubao-seed-tts-3.0": {
      "tiers": [{"perRequest": 0.5}]
    }
  }
}`
	if _, _, err := pricing.Install(home, []byte(pack)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	adapter, err := LoadAdapter("vivat-api-ark-tts-3-0", protocol.CapabilityAudio)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	req := Request{Capability: protocol.CapabilityAudio, ProviderID: "tts3", Model: "doubao-seed-tts-3.0", Prompt: "你好"}
	quote := computeQuote(req, adapter, time.Now())
	if quote == nil || quote.Status != pricing.QuoteExact || quote.Microcredits != 500000 {
		t.Fatalf("quote = %+v, want exact 500000", quote)
	}
	job := &jobs.Job{ID: "job_per_request", CreatedAt: time.Now(), Quote: quote}
	b := computeBilling(req, adapter, job, nil, nil)
	if b == nil || !b.Locked || b.CostMicros != 500000 {
		t.Fatalf("billing = %+v, want locked 500000 without provider usage", b)
	}
}
