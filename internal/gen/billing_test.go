package gen

import (
	"strings"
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
        {
          "match": {
            "mode": [
              "t2a",
              "ta2a",
              "ti2a"
            ]
          },
          "meter": "audio_out_seconds",
          "unit": "per_minute",
          "unitPrice": 1.0
        },
        {
          "match": {
            "mode": "video_ref"
          },
          "meter": "audio_out_seconds",
          "unit": "per_minute",
          "unitPrice": 6.0
        }
      ],
      "estimateTiers": [
        {
          "match": {
            "mode": [
              "t2a",
              "ta2a",
              "ti2a"
            ]
          },
          "meter": "audio_out_seconds",
          "unit": "per_minute",
          "unitPrice": 1.0
        },
        {
          "match": {
            "mode": "video_ref"
          },
          "meter": "audio_out_seconds",
          "unit": "per_minute",
          "unitPrice": 6.0
        }
      ]
    },
    "volcengine-ark-audio-separate/doubao-seed-audio-1-5-261128": {
      "tiers": [
        {
          "match": {
            "mode": "separate"
          },
          "meter": "track_seconds",
          "unit": "per_minute",
          "unitPrice": 0.35
        }
      ],
      "estimateTiers": [
        {
          "match": {
            "mode": "separate"
          },
          "meter": "track_seconds",
          "unit": "per_minute",
          "unitPrice": 0.35
        }
      ]
    },
    "volcengine-ark-video-dubbing/doubao-seed-audio-1-5-261128": {
      "tiers": [
        {
          "match": {
            "mode": "dubbing"
          },
          "meter": "audio_out_seconds",
          "unit": "per_minute",
          "unitPrice": 4.0
        }
      ],
      "estimateTiers": [
        {
          "match": {
            "mode": "dubbing"
          },
          "meter": "audio_out_seconds",
          "unit": "per_minute",
          "unitPrice": 4.0
        }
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

func TestComputeBillingVideoDubbingUsesProviderUsageNotInputDuration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	if _, _, err := pricing.Install(home, []byte(seedAudioPricePack)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	adapter, err := LoadAdapter("volcengine-ark-video-dubbing", protocol.CapabilityVideo)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	req := Request{
		Capability: protocol.CapabilityVideo,
		ProviderID: "dub",
		Model:      "doubao-seed-audio-1-5-261128",
		Videos: []protocol.MediaReference{{
			Kind:     "video",
			Metadata: map[string]any{protocol.MediaDurationSecondsKey: float64(10)},
		}},
	}
	quote := computeQuote(req, adapter, time.Now())
	if quote == nil || quote.Status != pricing.QuoteEstimated || quote.Microcredits != 666667 {
		t.Fatalf("quote = %+v, want estimated 666667 from 10s input", quote)
	}

	job := &jobs.Job{ID: "job_dub", CreatedAt: time.Now(), Quote: quote}
	// Provider reports 12s output; input was 10s. Settlement must use 12s and
	// must not lock the estimated quote.
	b := computeBilling(req, adapter, job, map[string]any{"duration_ms": float64(12000)}, nil)
	if b == nil || b.Locked || b.CostMicros != 800000 {
		t.Fatalf("billing = %+v, want unlocked 800000 from provider usage", b)
	}
	if b.Usage == nil || b.Usage.AudioOutSeconds != 12 || b.Usage.VideoInSeconds != 10 {
		t.Fatalf("billing usage = %+v", b.Usage)
	}

	// No provider usage: fall back to the probed stored output audio duration,
	// never to the input video duration.
	storedDuration := float64(8)
	stored := []assets.Asset{{
		ID: "asset_dub", MediaType: "audio",
		Media: &assets.MediaInfo{DurationSeconds: &storedDuration},
	}}
	b2 := computeBilling(req, adapter, job, nil, stored)
	if b2 == nil || b2.Locked || b2.CostMicros != 533334 {
		t.Fatalf("billing without usage = %+v, want 533334 from 8s output probe", b2)
	}
	if b2.Usage == nil || b2.Usage.AudioOutSeconds != 8 {
		t.Fatalf("billing usage without usage = %+v", b2.Usage)
	}
}

func TestComputeBillingImageOutputsUseActualNotRequestedMax(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	const pack = `{
  "schemaVersion": 1,
  "name": "image-usage",
  "currency": "CNY",
  "entries": {
    "vivat-api-image/volcengine/doubao-seedream-5-5-261028": {
      "tiers": [
        {"meter": "images", "unit": "per_item", "unitPrice": 0.13, "inputImagePrice": 0.05, "freeInputImages": 1}
      ],
      "estimateTiers": [
        {"meter": "images", "unit": "per_item", "unitPrice": 0.13, "inputImagePrice": 0.05, "freeInputImages": 1}
      ]
    }
  }
}`
	if _, _, err := pricing.Install(home, []byte(pack)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	adapter, err := LoadAdapter("vivat-api-image", protocol.CapabilityImage)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	req := Request{
		Capability: protocol.CapabilityImage,
		ProviderID: "vivat",
		Model:      "volcengine/doubao-seedream-5-5-261028",
		Prompt:     "storyboard",
		Images: []protocol.MediaReference{
			{Kind: "image", URL: "https://example.test/1.png"},
			{Kind: "image", URL: "https://example.test/2.png"},
		},
		ImageParameters: map[string]any{"sequential": true, "maxImages": 4},
	}
	// Quote predicts maxImages=4 outputs + 1 billable input image (2-1 free).
	quote := computeQuote(req, adapter, time.Now())
	if quote == nil || quote.Status != pricing.QuoteEstimated || quote.Microcredits != 570000 {
		t.Fatalf("quote = %+v, want estimated 570000", quote)
	}
	job := &jobs.Job{ID: "job_img", CreatedAt: time.Now(), Quote: quote}

	// Provider reports 3 successful outputs: settle 3×0.13 + 1×0.05 = 0.44.
	b := computeBilling(req, adapter, job, map[string]any{"generated_images": float64(3), "input_images": float64(2)}, nil)
	if b == nil || b.Locked || b.CostMicros != 440000 {
		t.Fatalf("billing = %+v, want unlocked 440000 from 3 outputs", b)
	}
	if b.Usage == nil || b.Usage.Images != 3 || b.Usage.InputImages != 2 {
		t.Fatalf("billing usage = %+v", b.Usage)
	}

	// No provider usage: count stored output image assets instead of locking maxImages.
	stored := []assets.Asset{{MediaType: "image"}, {MediaType: "image"}}
	b2 := computeBilling(req, adapter, job, nil, stored)
	if b2 == nil || b2.Locked || b2.CostMicros != 310000 {
		t.Fatalf("billing from stored assets = %+v, want 310000", b2)
	}
	if b2.Usage == nil || b2.Usage.Images != 2 {
		t.Fatalf("billing usage from stored assets = %+v", b2.Usage)
	}
}

func TestComputeBillingHappyWanUsesUsageTotalSeconds(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	const pack = `{
  "schemaVersion": 1,
  "name": "dashscope-video",
  "currency": "CNY",
  "entries": {
    "vivat-api-dashscope-happywan-video/dashscope/happywan": {
      "tiers": [{"meter": "video_total_seconds", "unit": "per_second", "unitPrice": 0.5}],
      "estimateTiers": [{"meter": "video_total_seconds", "unit": "per_second", "unitPrice": 0.5}]
    }
  }
}`
	if _, _, err := pricing.Install(home, []byte(pack)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	adapter, err := LoadAdapter("vivat-api-dashscope-happywan-video", protocol.CapabilityVideo)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	req := Request{
		Capability: protocol.CapabilityVideo,
		ProviderID: "vivat",
		Model:      "dashscope/happywan",
		Prompt:     "x",
		Duration:   5,
		Videos: []protocol.MediaReference{{
			Kind:     "video",
			Metadata: map[string]any{protocol.MediaDurationSecondsKey: float64(7.5)},
		}},
	}
	quote := computeQuote(req, adapter, time.Now())
	if quote == nil || quote.Status != pricing.QuoteEstimated || quote.Microcredits != 6250000 {
		t.Fatalf("quote = %+v, want estimated 6250000 (12.5s × 0.5)", quote)
	}
	job := &jobs.Job{ID: "job_hw", CreatedAt: time.Now(), Quote: quote}
	// Provider reports total 15s (input 7.5 + output 7.5); must override the
	// input-derived 12.5s estimate and not double-count input.
	usage := map[string]any{"duration": float64(15), "video_count": float64(1), "input_video_duration": float64(7.5), "output_video_duration": float64(7.5)}
	b := computeBilling(req, adapter, job, usage, nil)
	if b == nil || b.Locked || b.CostMicros != 7500000 {
		t.Fatalf("billing = %+v, want unlocked 7500000 (15s × 0.5)", b)
	}
	if b.Usage == nil || b.Usage.VideoTotalSeconds != 15 {
		t.Fatalf("billing usage = %+v", b.Usage)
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

func TestComputeBillingUsesSubmissionPriceSnapshot(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	if _, _, err := pricing.Install(home, []byte(seedAudioPricePack)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	adapter, err := LoadAdapter("volcengine-ark-audio", protocol.CapabilityAudio)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	req := Request{
		Capability: protocol.CapabilityAudio,
		ProviderID: "ark-main",
		Model:      "doubao-seed-audio-1-5-261128",
		Prompt:     "hello",
		Videos: []protocol.MediaReference{{
			Kind:     "video",
			Metadata: map[string]any{protocol.MediaDurationSecondsKey: float64(10)},
		}},
	}
	quote, snapshot := computeQuoteWithSnapshot(req, adapter, time.Now())
	if quote == nil || snapshot == nil {
		t.Fatalf("quote/snapshot = %+v / %+v", quote, snapshot)
	}
	// Refresh the installed pack to double the price while the job is in flight.
	updated := strings.ReplaceAll(seedAudioPricePack, `"unitPrice": 6.0`, `"unitPrice": 12.0`)
	if _, _, err := pricing.Install(home, []byte(updated)); err != nil {
		t.Fatalf("reinstall pack: %v", err)
	}
	usage := map[string]any{"duration_ms": float64(90000)} // 1.5 min
	job := &jobs.Job{ID: "job_locked", CreatedAt: time.Now(), Quote: quote, PriceSnapshot: snapshot}
	b := computeBilling(req, adapter, job, usage, nil)
	if b == nil || b.Status != pricing.StatusComputed {
		t.Fatalf("locked billing = %+v", b)
	}
	// Locked pack: video_ref = 6 元/min × 1.5 = 9 元; refreshed pack would be 18 元.
	if b.CostMicros != 9000000 {
		t.Fatalf("locked billing cost = %d, want 9000000", b.CostMicros)
	}
	// A new job without a snapshot sees the refreshed 12 元/min price.
	newJob := &jobs.Job{ID: "job_new", CreatedAt: time.Now()}
	bNew := computeBilling(req, adapter, newJob, usage, nil)
	if bNew == nil || bNew.CostMicros != 18000000 {
		t.Fatalf("new billing = %+v, want 18000000", bNew)
	}
}
