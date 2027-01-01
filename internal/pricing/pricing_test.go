package pricing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNormalizeUsageOpenAI(t *testing.T) {
	u := NormalizeUsage(map[string]any{
		"prompt_tokens":     float64(1000),
		"completion_tokens": float64(200),
		"prompt_tokens_details": map[string]any{
			"cached_tokens": float64(300),
		},
	})
	if u.InputTextTokens != 700 || u.CachedTextTokens != 300 || u.OutputTokens != 200 {
		t.Fatalf("usage = %+v", u)
	}
	if u.TotalInputTokens() != 1000 {
		t.Fatalf("total input = %d, want 1000", u.TotalInputTokens())
	}
}

func TestNormalizeUsageAnthropic(t *testing.T) {
	u := NormalizeUsage(map[string]any{
		"input_tokens":                float64(100),
		"output_tokens":               float64(50),
		"cache_read_input_tokens":     float64(400),
		"cache_creation_input_tokens": float64(200),
	})
	if u.InputTextTokens != 100 || u.CachedTextTokens != 400 || u.CacheWriteTokens != 200 || u.OutputTokens != 50 {
		t.Fatalf("usage = %+v", u)
	}
	if u.TotalInputTokens() != 700 {
		t.Fatalf("total input = %d, want 700", u.TotalInputTokens())
	}
}

func TestNormalizeUsageDeepSeekCacheHitMiss(t *testing.T) {
	u := NormalizeUsage(map[string]any{
		"prompt_cache_hit_tokens":  float64(100),
		"prompt_cache_miss_tokens": float64(50),
		"completion_tokens":        float64(10),
	})
	if u.CachedTextTokens != 100 || u.InputTextTokens != 50 || u.OutputTokens != 10 {
		t.Fatalf("usage = %+v", u)
	}
}

func TestNormalizeUsageAudioModalities(t *testing.T) {
	u := NormalizeUsage(map[string]any{
		"prompt_tokens":     float64(1000),
		"completion_tokens": float64(100),
		"prompt_tokens_details": map[string]any{
			"cached_tokens":       float64(300),
			"cached_audio_tokens": float64(100),
			"audio_tokens":        float64(400),
		},
	})
	if u.CachedAudioTokens != 100 || u.CachedTextTokens != 200 ||
		u.InputAudioTokens != 300 || u.InputTextTokens != 400 || u.OutputTokens != 100 {
		t.Fatalf("usage = %+v", u)
	}
	if u.TotalInputTokens() != 1000 {
		t.Fatalf("total input = %d, want 1000", u.TotalInputTokens())
	}
}

func TestNormalizeUsageDurationMs(t *testing.T) {
	u := NormalizeUsage(map[string]any{"duration_ms": float64(90000)})
	if u.AudioOutSeconds != 90 {
		t.Fatalf("audio out = %v, want 90", u.AudioOutSeconds)
	}
}

func TestDeriveTrackSeconds(t *testing.T) {
	u := NormalizeUsage(map[string]any{"duration_ms": float64(60000)})
	u.Derive(3)
	if u.Tracks != 3 || u.TrackSeconds != 180 {
		t.Fatalf("usage = %+v", u)
	}
}

const doubaoLitePack = `{
  "schemaVersion": 1,
  "name": "volcengine-ark",
  "currency": "CNY",
  "updatedAt": "2026-12-21",
  "entries": {
    "ark-main/doubao-seed-2.0-lite": {
      "tiers": [
        {
          "when": {
            "inputTokens": {
              "lte": 32000
            }
          },
          "inputPerMillion": 0.6,
          "inputAudioPerMillion": 9.0,
          "cachedPerMillion": 0.12,
          "cachedAudioPerMillion": 1.8,
          "outputPerMillion": 3.6
        },
        {
          "when": {
            "inputTokens": {
              "gt": 32000,
              "lte": 128000
            }
          },
          "inputPerMillion": 0.9,
          "inputAudioPerMillion": 13.5,
          "cachedPerMillion": 0.18,
          "cachedAudioPerMillion": 2.7,
          "outputPerMillion": 5.4
        },
        {
          "when": {
            "inputTokens": {
              "gt": 128000,
              "lte": 256000
            }
          },
          "inputPerMillion": 1.8,
          "inputAudioPerMillion": 27.0,
          "cachedPerMillion": 0.36,
          "cachedAudioPerMillion": 5.4,
          "outputPerMillion": 10.8
        }
      ],
      "estimateTiers": [
        {
          "when": {
            "inputTokens": {
              "lte": 32000
            }
          },
          "inputPerMillion": 0.6,
          "inputAudioPerMillion": 9.0,
          "cachedPerMillion": 0.12,
          "cachedAudioPerMillion": 1.8,
          "outputPerMillion": 3.6
        },
        {
          "when": {
            "inputTokens": {
              "gt": 32000,
              "lte": 128000
            }
          },
          "inputPerMillion": 0.9,
          "inputAudioPerMillion": 13.5,
          "cachedPerMillion": 0.18,
          "cachedAudioPerMillion": 2.7,
          "outputPerMillion": 5.4
        },
        {
          "when": {
            "inputTokens": {
              "gt": 128000,
              "lte": 256000
            }
          },
          "inputPerMillion": 1.8,
          "inputAudioPerMillion": 27.0,
          "cachedPerMillion": 0.36,
          "cachedAudioPerMillion": 5.4,
          "outputPerMillion": 10.8
        }
      ]
    },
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

func mustIndex(t *testing.T, packJSON string) *Index {
	t.Helper()
	home := t.TempDir()
	if _, _, err := Install(home, []byte(packJSON)); err != nil {
		t.Fatalf("install: %v", err)
	}
	return Load(home)
}

func TestEvaluateLengthTier(t *testing.T) {
	ix := mustIndex(t, doubaoLitePack)
	u := Usage{InputTextTokens: 200000, OutputTokens: 10000}
	res := ix.Evaluate([]string{"ark-main/doubao-seed-2.0-lite"}, "", time.Now(), u)
	if res == nil || res.Status != StatusComputed {
		t.Fatalf("result = %+v", res)
	}
	if res.Tier != 3 {
		t.Fatalf("tier = %d, want 3", res.Tier)
	}
	// 200000 * 1.8 / 1e6 = 0.36; 10000 * 10.8 / 1e6 = 0.108 → 0.468 元
	if res.Microcredits != 468000 {
		t.Fatalf("microcredits = %d, want 468000", res.Microcredits)
	}
}

func TestEvaluateCacheAndAudioRates(t *testing.T) {
	ix := mustIndex(t, doubaoLitePack)
	u := NormalizeUsage(map[string]any{
		"prompt_tokens":     float64(1000),
		"completion_tokens": float64(100),
		"prompt_tokens_details": map[string]any{
			"cached_tokens":       float64(300),
			"cached_audio_tokens": float64(100),
			"audio_tokens":        float64(400),
		},
	})
	res := ix.Evaluate([]string{"missing", "ark-main/doubao-seed-2.0-lite"}, "", time.Now(), u)
	if res == nil || res.Status != StatusComputed {
		t.Fatalf("result = %+v", res)
	}
	// inputText 400 * 0.6/M = 0.00024
	// inputAudio 300 * 9/M = 0.0027
	// cachedText 200 * 0.12/M = 0.000024
	// cachedAudio 100 * 1.8/M = 0.00018
	// output 100 * 3.6/M = 0.00036
	// total 0.003504 元 = 3504 microcredits
	if res.Microcredits != 3504 {
		t.Fatalf("microcredits = %d, want 3504 (%s)", res.Microcredits, FormatYuan(res.Microcredits))
	}
}

func TestEvaluateModeTiers(t *testing.T) {
	ix := mustIndex(t, doubaoLitePack)
	u := Usage{AudioOutSeconds: 90}
	key := "volcengine-ark-audio/doubao-seed-audio-1-5-261128"

	res := ix.Evaluate([]string{key}, "ta2a", time.Now(), u)
	if res == nil || res.Status != StatusComputed || res.Microcredits != 1500000 {
		t.Fatalf("ta2a result = %+v", res)
	}
	res = ix.Evaluate([]string{key}, "video_ref", time.Now(), u)
	if res == nil || res.Status != StatusComputed || res.Microcredits != 9000000 {
		t.Fatalf("video_ref result = %+v", res)
	}
	res = ix.Evaluate([]string{key}, "unknown_mode", time.Now(), u)
	if res == nil || res.Status != StatusUnpriced || res.Tier != 0 {
		t.Fatalf("unknown mode result = %+v", res)
	}
	dub := ix.Evaluate([]string{"volcengine-ark-video-dubbing/doubao-seed-audio-1-5-261128"}, "dubbing", time.Now(), u)
	if dub == nil || dub.Status != StatusComputed || dub.Microcredits != 6000000 {
		t.Fatalf("dubbing result = %+v", dub)
	}
}

func TestEvaluateTrackSeconds(t *testing.T) {
	ix := mustIndex(t, doubaoLitePack)
	u := Usage{AudioOutSeconds: 60}
	u.Derive(3)
	res := ix.Evaluate([]string{"volcengine-ark-audio-separate/doubao-seed-audio-1-5-261128"}, "separate", time.Now(), u)
	if res == nil || res.Status != StatusComputed {
		t.Fatalf("result = %+v", res)
	}
	// 3 tracks × 60s = 3 min × 0.35 = 1.05 元 = 1050000 microcredits
	if res.Microcredits != 1050000 {
		t.Fatalf("microcredits = %d, want 1050000", res.Microcredits)
	}
}

func TestEvaluateTimeWindows(t *testing.T) {
	pack := `{"schemaVersion":1,"name":"deepseek-times","entries":{"ark-main/deepseek-v4-flash":{"tiers":[
	  {"when":{"time":{"start":"00:30","end":"08:30","tz":"+08:00"}},"inputPerMillion":1.0,"outputPerMillion":4.0},
	  {"inputPerMillion":2.0,"outputPerMillion":8.0}
	]}}}`
	ix := mustIndex(t, pack)
	shanghai := time.FixedZone("CST", 8*3600)
	u := Usage{InputTextTokens: 1000000, OutputTokens: 0}
	offPeak := ix.Evaluate([]string{"ark-main/deepseek-v4-flash"}, "", time.Date(2026, 12, 21, 1, 0, 0, 0, shanghai), u)
	if offPeak == nil || offPeak.Microcredits != 1000000 {
		t.Fatalf("off-peak = %+v", offPeak)
	}
	peak := ix.Evaluate([]string{"ark-main/deepseek-v4-flash"}, "", time.Date(2026, 12, 21, 12, 0, 0, 0, shanghai), u)
	if peak == nil || peak.Microcredits != 2000000 {
		t.Fatalf("peak = %+v", peak)
	}
}

func TestEvaluateMissingRateIsPartial(t *testing.T) {
	pack := `{"schemaVersion":1,"name":"partial","entries":{"p/m":{"tiers":[{"inputPerMillion":1.0}]}}}`
	ix := mustIndex(t, pack)
	res := ix.Evaluate([]string{"p/m"}, "", time.Now(), Usage{InputTextTokens: 1000, OutputTokens: 100})
	if res == nil || res.Status != StatusPartial {
		t.Fatalf("result = %+v", res)
	}
	if len(res.Missing) != 1 || res.Missing[0] != "outputPerMillion" {
		t.Fatalf("missing = %v", res.Missing)
	}
}

func TestEvaluateNoEntryReturnsNil(t *testing.T) {
	ix := mustIndex(t, doubaoLitePack)
	if res := ix.Evaluate([]string{"nobody/nothing"}, "", time.Now(), Usage{InputTextTokens: 10}); res != nil {
		t.Fatalf("result = %+v, want nil", res)
	}
}

func TestParseAndValidateErrors(t *testing.T) {
	cases := []struct {
		name string
		pack string
		want string
	}{
		{"unknown field", `{"schemaVersion":1,"name":"x","entries":{"a/b":{"tiers":[{"inputPerMilion":1}]}}}`, "unknown field"},
		{"no price", `{"schemaVersion":1,"name":"x","entries":{"a/b":{"tiers":[{}]}}}`, "no price"},
		{"bad meter", `{"schemaVersion":1,"name":"x","entries":{"a/b":{"tiers":[{"meter":"bogus","unit":"per_minute","unitPrice":1}]}}}`, "unitPrice requires meter"},
		{"bad unit", `{"schemaVersion":1,"name":"x","entries":{"a/b":{"tiers":[{"meter":"audio_out_seconds","unit":"per_hour","unitPrice":1}]}}}`, "requires unit"},
		{"bad range", `{"schemaVersion":1,"name":"x","entries":{"a/b":{"tiers":[{"when":{"inputTokens":{"gt":100,"lte":50}},"inputPerMillion":1}]}}}`, "range is empty"},
		{"bad time", `{"schemaVersion":1,"name":"x","entries":{"a/b":{"tiers":[{"when":{"time":{"start":"25:00","end":"08:00"}},"inputPerMillion":1}]}}}`, "invalid hour"},
		{"bad schema", `{"schemaVersion":2,"name":"x","entries":{}}`, "unsupported schemaVersion"},
	}
	for _, tc := range cases {
		_, err := ParseAndValidate([]byte(tc.pack))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: err = %v, want contains %q", tc.name, err, tc.want)
		}
	}
}

func TestStoreInstallListRemove(t *testing.T) {
	home := t.TempDir()
	pack, path, err := Install(home, []byte(doubaoLitePack))
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if pack.Name != "volcengine-ark" || filepath.Base(path) != "volcengine-ark.json" {
		t.Fatalf("pack=%v path=%s", pack, path)
	}
	list := List(home)
	if len(list) != 1 || list[0].Error != "" || list[0].Entries != 4 {
		t.Fatalf("list = %+v", list)
	}
	if _, err := Remove(home, "volcengine-ark"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if list := List(home); len(list) != 0 {
		t.Fatalf("list after remove = %+v", list)
	}
}

func TestStoreBrokenPackIsReportedNotFatal(t *testing.T) {
	home := t.TempDir()
	dir := Dir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte(`{not json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Install(home, []byte(doubaoLitePack)); err != nil {
		t.Fatalf("install: %v", err)
	}
	list := List(home)
	if len(list) != 2 {
		t.Fatalf("list = %+v", list)
	}
	var errors, valid int
	for _, pf := range list {
		if pf.Error != "" {
			errors++
		} else {
			valid++
		}
	}
	if errors != 1 || valid != 1 {
		t.Fatalf("errors=%d valid=%d", errors, valid)
	}
	ix := Load(home)
	if len(ix.Packs()) != 1 || len(ix.Errors()) != 1 {
		t.Fatalf("index packs=%d errors=%d", len(ix.Packs()), len(ix.Errors()))
	}
}

func TestFormatYuan(t *testing.T) {
	cases := map[int64]string{12345: "0.012345", 1000000: "1", 1500: "0.0015", 0: "0"}
	for micro, want := range cases {
		if got := FormatYuan(micro); got != want {
			t.Fatalf("FormatYuan(%d) = %q, want %q", micro, got, want)
		}
	}
}

func TestQuoteExactFromInput(t *testing.T) {
	ix := mustIndex(t, doubaoLitePack)
	key := "volcengine-ark-audio/doubao-seed-audio-1-5-261128"
	res := ix.Quote([]string{key}, QuoteInput{
		Mode:  "video_ref",
		Usage: Usage{AudioOutSeconds: 60},
		Basis: map[string]string{"audio_out_seconds": "input"},
	}, time.Now())
	if res == nil || res.Status != QuoteExact {
		t.Fatalf("quote = %+v", res)
	}
	// 6 元/分钟 × 1 分钟 = 6 元
	if res.Microcredits != 6000000 || res.LowMicrocredits != 6000000 || res.HighMicrocredits != 6000000 {
		t.Fatalf("quote = %+v", res)
	}
	if len(res.Components) != 1 || res.Components[0].Basis != "input" || res.Components[0].Unit != "per_minute" {
		t.Fatalf("components = %+v", res.Components)
	}
}

func TestQuoteEstimatedAndHighBound(t *testing.T) {
	ix := mustIndex(t, doubaoLitePack)
	key := "volcengine-ark-audio-separate/doubao-seed-audio-1-5-261128"
	central := Usage{AudioOutSeconds: 60, Tracks: 1, TrackSeconds: 60}
	high := Usage{AudioOutSeconds: 60, Tracks: 6, TrackSeconds: 360}
	res := ix.Quote([]string{key}, QuoteInput{
		Mode:  "separate",
		Usage: central,
		Basis: map[string]string{"track_seconds": "estimated"},
		High:  &high,
	}, time.Now())
	if res == nil || res.Status != QuoteEstimated {
		t.Fatalf("quote = %+v", res)
	}
	if res.Microcredits != 350000 || res.LowMicrocredits != 350000 || res.HighMicrocredits != 2100000 {
		t.Fatalf("quote bounds = %+v", res)
	}
}

func TestQuotePartialAndUnknown(t *testing.T) {
	pack := `{"schemaVersion":1,"name":"quote-cases","entries":{
	  "p/m":{"tiers":[{"inputPerMillion":1.0,"outputPerMillion":2.0}],"estimateTiers":[{"inputPerMillion":1.0,"outputPerMillion":2.0}]},
	  "p/unpriced":{"tiers":[{"match":{"mode":"special"},"inputPerMillion":1.0}]}
	}}`
	ix := mustIndex(t, pack)
	partial := ix.Quote([]string{"p/m"}, QuoteInput{
		Usage:   Usage{InputTextTokens: 1000},
		Basis:   map[string]string{"inputPerMillion": "estimated"},
		Unknown: []string{"outputPerMillion"},
	}, time.Now())
	if partial == nil || partial.Status != QuotePartial {
		t.Fatalf("partial = %+v", partial)
	}
	if len(partial.Missing) != 1 || partial.Missing[0] != "outputPerMillion" {
		t.Fatalf("missing = %v", partial.Missing)
	}
	if partial.Microcredits != 1000 { // 1000 tokens × 1 元/M = 0.001 元 = 1000 microcredits
		t.Fatalf("partial cost = %d", partial.Microcredits)
	}

	unknown := ix.Quote([]string{"p/unpriced"}, QuoteInput{Mode: "other", Usage: Usage{InputTextTokens: 10}}, time.Now())
	if unknown == nil || unknown.Status != QuoteUnknown || unknown.Tier != 0 {
		t.Fatalf("unknown = %+v", unknown)
	}
	if nilQuote := ix.Quote([]string{"nobody/none"}, QuoteInput{}, time.Now()); nilQuote != nil {
		t.Fatalf("nil quote = %+v", nilQuote)
	}
}

func TestEstimateTiersSeparateFromCostTiers(t *testing.T) {
	pack := `{"schemaVersion":1,"name":"two-formulas","entries":{"p/video":{
		"tiers":[{"outputPerMillion":4.0}],
		"estimateTiers":[{"meter":"video_total_seconds","unit":"per_second","unitPrice":0.5}]
	}}}`
	ix := mustIndex(t, pack)
	// Estimate uses estimateTiers: (input 7.5s + output 5s) × 0.5 元/s = 6.25 元.
	quote := ix.Quote([]string{"p/video"}, QuoteInput{
		Usage: Usage{VideoInSeconds: 7.5, VideoOutSeconds: 5},
		Basis: map[string]string{"video_total_seconds": "input"},
	}, time.Now())
	if quote == nil || quote.EstimateRule != true || quote.Microcredits != 6_250_000 {
		t.Fatalf("quote = %+v", quote)
	}
	if quote.Status != QuoteEstimated {
		t.Fatalf("estimate-rule quote status = %s, want estimated (never locked as exact cost)", quote.Status)
	}
	// Actual cost settles with tiers against provider usage: 200000 tokens × 4 元/M = 0.8 元.
	cost := ix.Evaluate([]string{"p/video"}, "", time.Now(), Usage{OutputTokens: 200_000})
	if cost == nil || cost.Microcredits != 800_000 || cost.Status != StatusComputed {
		t.Fatalf("cost = %+v", cost)
	}
}

func TestEstimateAndCostCanUseDifferentCurrencies(t *testing.T) {
	pack := `{"schemaVersion":1,"name":"two-currencies","currency":"USD","entries":{"p/video":{
		"tiers":[{"currency":"USD","perRequest":1.0}],
		"estimateTiers":[{"currency":"CNY","perRequest":7.25}]
	}}}`
	ix := mustIndex(t, pack)
	quote := ix.Quote([]string{"p/video"}, QuoteInput{Usage: Usage{}}, time.Now())
	if quote == nil || quote.Currency != "CNY" || quote.Microcredits != 7_250_000 {
		t.Fatalf("quote = %+v, want CNY 7250000", quote)
	}
	cost := ix.Evaluate([]string{"p/video"}, "", time.Now(), Usage{})
	if cost == nil || cost.Currency != "USD" || cost.Microcredits != 1_000_000 {
		t.Fatalf("cost = %+v, want USD 1000000", cost)
	}
	// Tiers without an explicit currency inherit the pack currency.
	plain := mustIndex(t, `{"schemaVersion":1,"name":"inherit","currency":"CNY","entries":{"p/m":{"tiers":[{"perRequest":1.0}]}}}`)
	res := plain.Evaluate([]string{"p/m"}, "", time.Now(), Usage{})
	if res == nil || res.Currency != "CNY" {
		t.Fatalf("inherited currency result = %+v", res)
	}
}

func TestImageInputFeeAndFreeAllowance(t *testing.T) {
	pack := `{"schemaVersion":1,"name":"image-input","entries":{"img/edit":{
		"tiers":[{"meter":"images","unit":"per_item","unitPrice":0.13,"inputImagePrice":0.05,"freeInputImages":1}],
		"estimateTiers":[{"meter":"images","unit":"per_item","unitPrice":0.13,"inputImagePrice":0.05,"freeInputImages":1}]
	}}}`
	ix := mustIndex(t, pack)
	// 3 input images minus 1 free = 2×0.05; 2 output images ×0.13 => 0.36 元.
	q := ix.Quote([]string{"img/edit"}, QuoteInput{
		Usage: Usage{Images: 2, InputImages: 3},
		Basis: map[string]string{"images": "reported", "inputImages": "input"},
	}, time.Now())
	if q == nil || q.Microcredits != 360_000 || q.Status != QuoteEstimated {
		t.Fatalf("quote = %+v", q)
	}
}

func TestQuotePerRequestTierIsExact(t *testing.T) {
	pack := `{"schemaVersion":1,"name":"per-request","entries":{"p/img":{"tiers":[{"perRequest":0.5}]}}}`
	ix := mustIndex(t, pack)
	res := ix.Quote([]string{"p/img"}, QuoteInput{
		Usage: Usage{Images: 2},
		Basis: map[string]string{"perRequest": "input"},
	}, time.Now())
	if res == nil || res.Status != QuoteExact || res.Microcredits != 500000 {
		t.Fatalf("quote = %+v", res)
	}
	if len(res.Components) != 1 || res.Components[0].Unit != "per_request" || res.Components[0].Basis != "input" {
		t.Fatalf("components = %+v", res.Components)
	}
}

func TestQuoteWithoutEstimateConfigIsBilledByUsage(t *testing.T) {
	pack := `{"schemaVersion":1,"name":"per-request2","entries":{"p/img":{"tiers":[{"perRequest":0.5}]}}}`
	ix := mustIndex(t, pack)
	res := ix.Quote([]string{"p/img"}, QuoteInput{Usage: Usage{Images: 2}}, time.Now())
	if res.Status != QuoteBilledByUsage || res.Microcredits != 0 || res.Cost != "" {
		t.Fatalf("quote = %+v, want billed_by_usage with no amount", res)
	}
	// Exact from the sale tier still displays a numeric exact quote.
	res = ix.Quote([]string{"p/img"}, QuoteInput{
		Usage: Usage{Images: 2}, Basis: map[string]string{"perRequest": "input"},
	}, time.Now())
	if res.Status != QuoteExact || res.Microcredits != 500000 {
		t.Fatalf("exact quote = %+v", res)
	}
}

func TestCountTTSCharsWeightsHanTwice(t *testing.T) {
	cases := map[string]int{
		"":       0,
		"hello":  5,
		"你好":     4,
		"你a!":    4,
		"你好，abc": 8, // 2 Han ×2 + ，1 + abc 3 = 8
		"𠀀":      2, // CJK Extension B counts as Han
	}
	for text, want := range cases {
		if got := CountTTSChars(text); got != want {
			t.Errorf("CountTTSChars(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestNormalizeUsageWeightedTTSChars(t *testing.T) {
	u := NormalizeUsage(map[string]any{"tts_characters": float64(4)})
	if u.TTSChars != 4 || u.Chars != 0 {
		t.Fatalf("tts_characters usage = %+v", u)
	}
	u = NormalizeUsage(map[string]any{"characters": float64(6)})
	if u.Chars != 6 || u.TTSChars != 0 {
		t.Fatalf("plain characters usage = %+v", u)
	}
	u = NormalizeUsage(map[string]any{"weighted_chars": float64(7)})
	if u.TTSChars != 7 {
		t.Fatalf("weighted_chars usage = %+v", u)
	}
	if v, ok := (Usage{TTSChars: 4}).MeterValue("tts_chars"); !ok || v != 4 {
		t.Fatalf("MeterValue(tts_chars) = %v %v", v, ok)
	}
}

func TestEvaluateTTSCharsMeter(t *testing.T) {
	const pack = `{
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
	ix := mustIndex(t, pack)
	res := ix.Evaluate([]string{"vivat-api-ark-tts-3-0/doubao-seed-tts-3.0"}, "", time.Now(), Usage{TTSChars: 4})
	if res == nil || res.Status != StatusComputed {
		t.Fatalf("result = %+v", res)
	}
	// 4 weighted chars × 0.0001 元 = 0.0004 元 = 400 microcredits
	if res.Microcredits != 400 {
		t.Fatalf("microcredits = %d, want 400", res.Microcredits)
	}
}

func TestNormalizeUsageVideoImageAndOutputTokens(t *testing.T) {
	// DashScope HappyWan: duration = input + output.
	u := NormalizeUsage(map[string]any{
		"duration": float64(12.5), "video_count": float64(1),
		"input_video_duration": float64(7.5), "output_video_duration": float64(5),
	})
	if u.VideoTotalSeconds != 12.5 || u.VideoInSeconds != 7.5 || u.VideoOutSeconds != 5 {
		t.Fatalf("happywan usage = %+v", u)
	}
	if v, ok := u.MeterValue("video_total_seconds"); !ok || v != 12.5 {
		t.Fatalf("video_total_seconds = %v %v", v, ok)
	}
	// DashScope response exposing only usage.duration still maps to total seconds.
	u = NormalizeUsage(map[string]any{"duration": float64(8), "video_count": float64(1)})
	if u.VideoTotalSeconds != 8 || u.VideoOutSeconds != 8 {
		t.Fatalf("duration-only video usage = %+v", u)
	}
	// Image output count and token-only video usage.
	u = NormalizeUsage(map[string]any{"generated_images": float64(3), "input_images": float64(2)})
	if u.Images != 3 || u.InputImages != 2 {
		t.Fatalf("image usage = %+v", u)
	}
	// METASO video usage reports input_image_count for billable input images.
	u = NormalizeUsage(map[string]any{"input_image_count": float64(4), "input_seconds": float64(2), "output_seconds": float64(5)})
	if u.InputImages != 4 || u.VideoInSeconds != 2 || u.VideoOutSeconds != 5 || u.VideoTotalSeconds != 7 {
		t.Fatalf("metaso usage = %+v", u)
	}
	u = NormalizeUsage(map[string]any{"completion_tokens": float64(200000), "total_tokens": float64(200000)})
	if u.OutputTokens != 200000 {
		t.Fatalf("completion-only usage = %+v", u)
	}
	u = NormalizeUsage(map[string]any{"total_tokens": float64(100000)})
	if u.OutputTokens != 100000 {
		t.Fatalf("total-only usage = %+v", u)
	}
}

func TestQuotePrefersExactThenConfiguredEstimateThenBilledByUsage(t *testing.T) {
	pack := `{"schemaVersion":1,"name":"display","entries":{
	  "p/m":{"tiers":[{"perRequest":1.0}],"estimateTiers":[{"perRequest":2.0}]},
	  "p/noest":{"tiers":[{"perRequest":1.0}]}
	}}`
	ix := mustIndex(t, pack)
	// Exact from sale tiers wins even when estimateTiers is configured.
	exact := ix.Quote([]string{"p/m"}, QuoteInput{Usage: Usage{}, Basis: map[string]string{"perRequest": "input"}}, time.Now())
	if exact == nil || exact.Status != QuoteExact || exact.Microcredits != 1_000_000 || exact.EstimateRule {
		t.Fatalf("exact quote = %+v, want sale exact 1.0", exact)
	}
	// Exact unavailable: use estimateTiers and label estimated.
	est := ix.Quote([]string{"p/m"}, QuoteInput{Usage: Usage{}}, time.Now())
	if est == nil || est.Status != QuoteEstimated || !est.EstimateRule || est.Microcredits != 2_000_000 {
		t.Fatalf("estimate quote = %+v, want estimated 2.0 from estimateTiers", est)
	}
	// No estimate formula configured: no numeric amount; billed by actual usage.
	usageOnly := ix.Quote([]string{"p/noest"}, QuoteInput{Usage: Usage{}}, time.Now())
	if usageOnly == nil || usageOnly.Status != QuoteBilledByUsage || usageOnly.Microcredits != 0 || usageOnly.Cost != "" {
		t.Fatalf("billed-by-usage quote = %+v, want no amount", usageOnly)
	}
}
