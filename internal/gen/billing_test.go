package gen

import (
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/protocol"
)

const seedAudioPricePack = `{
  "schemaVersion": 1,
  "name": "volcengine-ark-seed-audio",
  "currency": "CNY",
  "updatedAt": "2026-12-21",
  "entries": {
    "volcengine-ark-audio/doubao-seed-audio-1-5-261128": {
      "tiers": [
        {"match": {"mode": ["t2a", "ta2a", "ti2a"]}, "meter": "audio_out_seconds", "unit": "per_minute", "unitPrice": 1.0},
        {"match": {"mode": "video_ref"}, "meter": "audio_out_seconds", "unit": "per_minute", "unitPrice": 6.0}
      ]
    },
    "volcengine-ark-audio-separate/doubao-seed-audio-1-5-261128": {
      "tiers": [
        {"match": {"mode": "separate"}, "meter": "track_seconds", "unit": "per_minute", "unitPrice": 0.35}
      ]
    },
    "volcengine-ark-video-dubbing/doubao-seed-audio-1-5-261128": {
      "tiers": [
        {"match": {"mode": "dubbing"}, "meter": "audio_out_seconds", "unit": "per_minute", "unitPrice": 4.0}
      ]
    }
  }
}`

func TestComputeBillingSeedAudioModes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	if _, _, err := pricing.Install(home, []byte(seedAudioPricePack)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	adapter, err := LoadAdapter("volcengine-ark-audio", protocol.CapabilityAudio)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	job := &jobs.Job{ID: "job_1", CreatedAt: time.Now()}
	usage := map[string]any{"duration_ms": float64(90000)} // 90s = 1.5 min
	stored := []assets.Asset{{ID: "asset_a", MediaType: "audio"}}

	req := Request{Capability: protocol.CapabilityAudio, ProviderID: "ark-main", Model: "doubao-seed-audio-1-5-261128", Prompt: "hello"}
	b := computeBilling(req, adapter, job, usage, stored)
	if b == nil || b.Status != pricing.StatusComputed {
		t.Fatalf("billing = %+v", b)
	}
	if b.Mode != "t2a" || b.PriceKey != "volcengine-ark-audio/doubao-seed-audio-1-5-261128" {
		t.Fatalf("billing = %+v", b)
	}
	if b.CostMicros != 1500000 || b.Cost != "1.5" {
		t.Fatalf("cost = %d (%s), want 1500000 (1.5)", b.CostMicros, b.Cost)
	}

	// A request carrying a reference video resolves to the video_ref mode tier (6 元/分钟).
	reqVideo := req
	reqVideo.Videos = []protocol.MediaReference{{URL: "https://example.com/v.mp4", Kind: "video"}}
	bVideo := computeBilling(reqVideo, adapter, job, usage, stored)
	if bVideo == nil || bVideo.Mode != "video_ref" || bVideo.CostMicros != 9000000 {
		t.Fatalf("video_ref billing = %+v", bVideo)
	}
}

func TestComputeBillingSeparateTracks(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	if _, _, err := pricing.Install(home, []byte(seedAudioPricePack)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	adapter, err := LoadAdapter("volcengine-ark-audio-separate", protocol.CapabilityAudio)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	job := &jobs.Job{ID: "job_2", CreatedAt: time.Now()}
	usage := map[string]any{"duration_ms": float64(60000)} // 60s per track
	stored := []assets.Asset{{MediaType: "audio"}, {MediaType: "audio"}, {MediaType: "audio"}}
	req := Request{Capability: protocol.CapabilityAudio, ProviderID: "ark-main", Model: "doubao-seed-audio-1-5-261128", Prompt: "split"}
	b := computeBilling(req, adapter, job, usage, stored)
	if b == nil || b.Status != pricing.StatusComputed {
		t.Fatalf("billing = %+v", b)
	}
	if b.Mode != "separate" {
		t.Fatalf("mode = %q, want separate", b.Mode)
	}
	// 3 tracks × 60s = 3 min × 0.35 = 1.05 元
	if b.CostMicros != 1050000 {
		t.Fatalf("cost = %d, want 1050000", b.CostMicros)
	}
	if b.Usage == nil || b.Usage.Tracks != 3 || b.Usage.TrackSeconds != 180 {
		t.Fatalf("usage = %+v", b.Usage)
	}
}

func TestComputeBillingNoPack(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	adapter, err := LoadAdapter("volcengine-ark-audio", protocol.CapabilityAudio)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	req := Request{Capability: protocol.CapabilityAudio, ProviderID: "ark-main", Model: "m"}
	if b := computeBilling(req, adapter, &jobs.Job{}, map[string]any{"duration_ms": float64(1000)}, nil); b != nil {
		t.Fatalf("billing = %+v, want nil without packs", b)
	}
}
