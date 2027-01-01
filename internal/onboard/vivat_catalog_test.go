package onboard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pricing"
)

func TestVivatCatalogPricePackMeters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/catalog" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("content-type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"currency": "USD",
			"models": []map[string]any{
				{
					"id": "tts", "apiModelId": "doubao-seed-tts-3.0", "displayName": "TTS",
					"capability": "audio", "supportedProtocols": []string{"ark:tts-v3"},
					"tiers": []map[string]any{{"billingUnit": "ttschar", "unitPriceMicros": 28}},
				},
				{
					"id": "happywan", "apiModelId": "dashscope/happywan", "displayName": "HappyWan",
					"capability": "video", "supportedProtocols": []string{"dashscope:video-synthesis"},
					"tiers": []map[string]any{{"billingUnit": "second", "unitPriceMicros": 50_000}},
				},
				{
					"id": "seedance", "apiModelId": "volcengine/doubao-seedance-2-0-mini-260615", "displayName": "Seedance",
					"capability": "video", "supportedProtocols": []string{"seedance:generations"},
					"tiers": []map[string]any{{"billingUnit": "second", "unitPriceMicros": 20_000}},
				},
				{
					"id": "seedream", "apiModelId": "volcengine/doubao-seedream-5-5-261028", "displayName": "Seedream",
					"capability": "image", "supportedProtocols": []string{"openai:image-generations"},
					"tiers": []map[string]any{{"billingUnit": "image", "unitPriceMicros": 30_000, "inputImagePriceMicros": 50_000, "freeInputImages": 1}},
				},
				{
					"id": "seedance25", "apiModelId": "volcengine/doubao-seedance-2-5-260628", "displayName": "Seedance 2.5",
					"capability": "video", "supportedProtocols": []string{"seedance:generations"},
					"tiers": []map[string]any{
						{"id": "t720", "selector": map[string]any{"resolution": []string{"720p", "720P"}}, "billingUnit": "token", "outputPerMtokMicros": 4_000_000},
						{"id": "t1080", "selector": map[string]any{"resolution": []string{"1080p", "1080P"}}, "billingUnit": "token", "outputPerMtokMicros": 8_000_000},
					},
					"estimateTiers": []map[string]any{
						{"id": "t720", "selector": map[string]any{"resolution": []string{"720p", "720P"}}, "meter": "video_total_seconds", "unit": "per_second", "unitPriceMicros": 500_000},
					},
				},
			},
		})
	}))
	defer server.Close()
	cat, err := FetchVivatCatalog(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatalf("fetch catalog: %v", err)
	}
	home := t.TempDir()
	if _, err := cat.InstallPricePack(home, server.URL+"/api/catalog", time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	ix := pricing.Load(home)
	checkMeter := func(key, wantMeter, wantUnit string, wantPrice float64) {
		t.Helper()
		views := ix.FindEntries(key)
		if len(views) != 1 || len(views[0].Entry.Tiers) == 0 {
			t.Fatalf("%s entry = %+v", key, views)
		}
		tier := views[0].Entry.Tiers[0]
		if tier.Meter != wantMeter || tier.Unit != wantUnit || tier.UnitPrice == nil || *tier.UnitPrice != wantPrice {
			t.Fatalf("%s tier = %+v, want meter=%s unit=%s price=%v", key, tier, wantMeter, wantUnit, wantPrice)
		}
	}
	checkMeter("vivat-api-ark-tts-3-0/doubao-seed-tts-3.0", "tts_chars", "per_item", 0.000028)
	checkMeter("vivat-api-dashscope-happywan-video/dashscope/happywan", "video_total_seconds", "per_second", 0.05)
	checkMeter("vivat-api-seedance/volcengine/doubao-seedance-2-0-mini-260615", "video_total_seconds", "per_second", 0.02)
	imageViews := ix.FindEntries("vivat-api-image/volcengine/doubao-seedream-5-5-261028")
	if len(imageViews) != 1 || len(imageViews[0].Entry.Tiers) == 0 {
		t.Fatalf("image entry = %+v", imageViews)
	}
	tier := imageViews[0].Entry.Tiers[0]
	if tier.Meter != "images" || tier.InputImagePrice == nil || *tier.InputImagePrice != 0.05 || tier.FreeInputImages != 1 {
		t.Fatalf("image tier = %+v", tier)
	}
	seedanceViews := ix.FindEntries("vivat-api-seedance/volcengine/doubao-seedance-2-5-260628")
	if len(seedanceViews) != 1 || len(seedanceViews[0].Entry.Tiers) != 2 || len(seedanceViews[0].Entry.EstimateTiers) != 1 {
		t.Fatalf("seedance entry = %+v", seedanceViews)
	}
	// Only the explicitly configured 720p estimate formula is included; sale
	// tiers are never copied into estimateTiers as a fallback.
	est720 := seedanceViews[0].Entry.EstimateTiers[0]
	if est720.Selector["resolution"] != "720p" || est720.Meter != "video_total_seconds" || est720.Unit != "per_second" || est720.UnitPrice == nil || *est720.UnitPrice != 0.5 {
		t.Fatalf("seedance 720p estimate tier = %+v", est720)
	}
	// 1080p has no estimate formula and its token sale tier is not exact from
	// predicted output tokens: client shows billed-by-usage, not a fake quote.
	q1080 := ix.Quote([]string{"vivat-api-seedance/volcengine/doubao-seedance-2-5-260628"}, pricing.QuoteInput{
		Mode:     "generate",
		Usage:    pricing.Usage{OutputTokens: 243000},
		Basis:    map[string]string{"outputPerMillion": "estimated"},
		Selector: map[string]string{"resolution": "1080p"},
	}, time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC))
	if q1080 == nil || q1080.Status != pricing.QuoteBilledByUsage || q1080.Microcredits != 0 {
		t.Fatalf("seedance 1080p quote = %+v, want billed_by_usage", q1080)
	}
}

func TestVivatCatalogFetchesModelsAndBuildsUSDPack(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/catalog" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("content-type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"currency": "USD",
			"models": []map[string]any{
				{
					"id": "qwen", "apiModelId": "dashscope/qwen3.8-flash", "displayName": "Qwen",
					"capability": "text", "supportedProtocols": []string{"openai:chat-completions"},
					"priceInPerMtokMicros": 2_000_000, "priceOutPerMtokMicros": 8_000_000,
				},
				{
					"id": "seedream", "apiModelId": "volcengine/doubao-seedream-5-0-flash-260915", "displayName": "Seedream",
					"capability": "image", "supportedProtocols": []string{"openai:image-generations"},
					"priceFixedMicros": 30_000,
				},
				{
					"id": "seedance", "apiModelId": "volcengine/doubao-seedance-2-0-mini-260615", "displayName": "Seedance",
					"capability": "video", "supportedProtocols": []string{"seedance:generations"},
					"tiers": []map[string]any{
						{"billingUnit": "second", "selector": map[string]any{"resolution": []string{"480p", "480P"}}, "unitPriceMicros": 20_000},
						{"billingUnit": "second", "unitPriceMicros": 40_000},
					},
				},
			},
		})
	}))
	defer server.Close()

	cat, err := FetchVivatCatalog(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatalf("fetch catalog: %v", err)
	}
	base := Provider{ID: "vivat-api", BaseURL: "https://api.vivat-ai.com", PortalURL: server.URL}
	provider := cat.Provider(base)
	if len(provider.Models) != 3 {
		t.Fatalf("models = %d, want 3", len(provider.Models))
	}
	wantProtocols := map[string]string{
		"dashscope/qwen3.8-flash":                     "vivat-api-chat",
		"volcengine/doubao-seedream-5-0-flash-260915": "vivat-api-image",
		"volcengine/doubao-seedance-2-0-mini-260615":  "vivat-api-seedance",
	}
	for _, m := range provider.Models {
		if want := wantProtocols[m.Key]; m.Protocol != want || !m.Supported {
			t.Fatalf("model %s protocol=%q supported=%v reason=%q", m.Key, m.Protocol, m.Supported, m.UnsupportedReason)
		}
	}

	home := t.TempDir()
	path, err := cat.InstallPricePack(home, server.URL+"/api/catalog", time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("install pack: %v", err)
	}
	if path == "" {
		t.Fatal("empty pack path")
	}
	ix := pricing.Load(home)
	textViews := ix.FindEntries("vivat-api-chat/dashscope/qwen3.8-flash")
	if len(textViews) != 1 || len(textViews[0].Entry.Tiers) != 1 {
		t.Fatalf("text entry = %+v", textViews)
	}
	tier := textViews[0].Entry.Tiers[0]
	if tier.InputPerMillion == nil || *tier.InputPerMillion != 2 || tier.OutputPerMillion == nil || *tier.OutputPerMillion != 8 {
		t.Fatalf("text tier = %+v", tier)
	}
	// vivat-maas falls back cache hits to the input rate when no cached price is set.
	if tier.CachedPerMillion == nil || *tier.CachedPerMillion != 2 {
		t.Fatalf("cached tier = %+v", tier)
	}
	imageViews := ix.FindEntries("vivat-api-image/volcengine/doubao-seedream-5-0-flash-260915")
	if len(imageViews) != 1 || imageViews[0].Entry.Tiers[0].PerRequest == nil || *imageViews[0].Entry.Tiers[0].PerRequest != 0.03 {
		t.Fatalf("image entry = %+v", imageViews)
	}
	videoViews := ix.FindEntries("vivat-api-seedance/volcengine/doubao-seedance-2-0-mini-260615")
	if len(videoViews) != 1 || len(videoViews[0].Entry.Tiers) != 2 {
		t.Fatalf("video entry = %+v", videoViews)
	}
	first := videoViews[0].Entry.Tiers[0]
	if first.Selector["resolution"] != "480p" || first.UnitPrice == nil || *first.UnitPrice != 0.02 {
		t.Fatalf("video selector tier = %+v", first)
	}
	if videoViews[0].Entry.Tiers[1].UnitPrice == nil || *videoViews[0].Entry.Tiers[1].UnitPrice != 0.04 {
		t.Fatalf("video default tier = %+v", videoViews[0].Entry.Tiers[1])
	}
}

func TestVivatProtocolForH3Image(t *testing.T) {
	if got := vivatProtocolForModel("image", []string{"minimax:image-generations", "minimax:image-edits"}, "minimax/MiniMax-H3-Image"); got != "vivat-api-minimax-image" {
		t.Fatalf("official H3-Image protocol = %q", got)
	}
	if got := vivatProtocolForModel("image", []string{"minimax:h3-image-v2"}, "minimax/MiniMax-H3-Image"); got != "vivat-api-minimax-image-v2" {
		t.Fatalf("H3-Image v2 protocol = %q", got)
	}
	if got := vivatProtocolForModel("image", []string{"openai:image-generations"}, "volcengine/doubao-seedream-5-0-flash-260915"); got != "vivat-api-image" {
		t.Fatalf("generic image protocol = %q", got)
	}
	if got := vivatProtocolForModel("image", []string{"future-vendor:image-magic"}, "future/model"); got != "" {
		t.Fatalf("unknown protocol should not fall back to a legacy provider: %q", got)
	}
	if got := vivatProtocolForModel("video", []string{"future-vendor:video"}, "future/video"); got != "" {
		t.Fatalf("unknown video protocol should not fall back: %q", got)
	}
}

func TestVivatCatalogH3ImageInstallsOfficialProvider(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/catalog" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("content-type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"currency": "USD",
			"models": []map[string]any{
				{
					"id": "h3img", "apiModelId": "minimax/MiniMax-H3-Image", "displayName": "MiniMax H3-Image",
					"capability": "image", "supportedProtocols": []string{"minimax:image-generations", "minimax:image-edits"},
					"tiers": []map[string]any{{"billingUnit": "image", "unitPriceMicros": 30_000}},
				},
			},
		})
	}))
	defer server.Close()
	cat, err := FetchVivatCatalog(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatalf("fetch catalog: %v", err)
	}
	base := Provider{ID: "vivat-api", BaseURL: "https://api.vivat-ai.com", PortalURL: server.URL}
	provider := cat.Provider(base)
	if len(provider.Models) != 1 || provider.Models[0].Protocol != "vivat-api-minimax-image" || !provider.Models[0].Supported {
		t.Fatalf("provider models = %+v", provider.Models)
	}
	if len(provider.Models[0].Companions) != 0 {
		t.Fatalf("H3-Image should not expose companions, got %+v", provider.Models[0].Companions)
	}
	cfg := &config.Config{}
	res, err := Install(cfg, InstallOptions{
		ProviderID: "vivat-api", APIKey: "sk-vm-test",
		ModelKeys: []string{"minimax/MiniMax-H3-Image"}, Models: provider.Models,
	})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	found := false
	for _, p := range res.Providers {
		if p.ID == "vivat-api-minimax-image" && len(p.Models) == 1 && p.Models[0] == "minimax/MiniMax-H3-Image" {
			found = true
		}
	}
	if !found {
		t.Fatalf("installed providers = %+v", res.Providers)
	}
	if _, ok := cfg.Providers["vivat-api-minimax-image"]; !ok {
		t.Fatalf("config providers = %+v", cfg.Providers)
	}
	if _, ok := cfg.Providers["vivat-api-minimax-image-context-ir"]; ok {
		t.Fatalf("removed context-ir provider should not be installed: %+v", cfg.Providers)
	}
	if res.ModelCount != 1 {
		t.Fatalf("model count = %d, want 1", res.ModelCount)
	}
}

func TestVivatCatalogSeedAudioCompanionSeparateProvider(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"currency": "USD",
			"models": []map[string]any{{
				"id": "seed-audio", "apiModelId": "volcengine/doubao-seed-audio-1-5-261128", "displayName": "Seed Audio 1.5",
				"capability": "audio", "supportedProtocols": []string{"ark:audio-generations"},
				"tiers": []map[string]any{{"billingUnit": "second", "unitPriceMicros": 16000}},
			}},
		})
	}))
	defer server.Close()
	cat, err := FetchVivatCatalog(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	base := Provider{ID: "vivat-api", BaseURL: "https://api.vivat-ai.com", PortalURL: server.URL}
	provider := cat.Provider(base)
	if len(provider.Models) != 1 || len(provider.Models[0].Companions) != 1 || provider.Models[0].Companions[0].Protocol != "vivat-api-seed-audio-separate" {
		t.Fatalf("seed audio models = %+v", provider.Models)
	}
	cfg := &config.Config{}
	if _, err := Install(cfg, InstallOptions{
		ProviderID: "vivat-api", APIKey: "sk-vm-test",
		ModelKeys: []string{"volcengine/doubao-seed-audio-1-5-261128"}, Models: provider.Models,
	}); err != nil {
		t.Fatal(err)
	}
	for _, pid := range []string{"vivat-api-seed-audio-1-5", "vivat-api-seed-audio-separate"} {
		p, ok := cfg.Providers[pid]
		if !ok || len(p.Models) != 1 || p.Models[0] != "volcengine/doubao-seed-audio-1-5-261128" {
			t.Fatalf("provider %s = %+v (providers=%+v)", pid, p, cfg.Providers)
		}
	}
}

func TestVivatProtocolForVolcengineASR(t *testing.T) {
	if got := vivatProtocolForModel("transcription", []string{"volcengine:asr-tasks", "volcengine:asr-query"}, "volcengine/volcengine-asr"); got != "vivat-api-volcengine-asr" {
		t.Fatalf("volcengine asr protocol = %q", got)
	}
	if got := vivatProtocolForModel("transcription", []string{"openai:transcription"}, "whisper-large-v3"); got != "" {
		t.Fatalf("unrelated transcription protocol = %q", got)
	}
}

func TestVivatCatalogVolcengineASRProviderAndMeter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"currency": "USD",
			"models": []map[string]any{{
				"id": "volcengine-asr", "apiModelId": "volcengine/volcengine-asr", "displayName": "Volcengine ASR",
				"capability": "transcription", "supportedProtocols": []string{"volcengine:asr-tasks", "volcengine:asr-query"},
				"tiers": []map[string]any{{"billingUnit": "second", "unitPriceMicros": 100}},
			}},
		})
	}))
	defer server.Close()
	cat, err := FetchVivatCatalog(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatalf("fetch catalog: %v", err)
	}
	base := Provider{ID: "vivat-api", BaseURL: "https://api.vivat-ai.com", PortalURL: server.URL}
	provider := cat.Provider(base)
	if len(provider.Models) != 1 || provider.Models[0].Protocol != "vivat-api-volcengine-asr" || !provider.Models[0].Supported {
		t.Fatalf("provider models = %+v", provider.Models)
	}
	home := t.TempDir()
	if _, err := cat.InstallPricePack(home, server.URL+"/api/catalog", time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	ix := pricing.Load(home)
	views := ix.FindEntries("vivat-api-volcengine-asr/volcengine/volcengine-asr")
	if len(views) != 1 || len(views[0].Entry.Tiers) == 0 {
		t.Fatalf("asr entry = %+v", views)
	}
	tier := views[0].Entry.Tiers[0]
	if tier.Meter != "audio_in_seconds" || tier.Unit != "per_second" || tier.UnitPrice == nil || *tier.UnitPrice != 0.0001 {
		t.Fatalf("asr tier = %+v", tier)
	}
}

func TestVivatProtocolForCloudMediaTools(t *testing.T) {
	cases := []struct{ cap, proto, model, want string }{
		{"image", "vivat-api:toolkit-image-enhance", "vivat/toolkit-image-enhance", "vivat-api-toolkit-image-enhance"},
		{"image", "vivat-api:toolkit-cutout", "vivat/toolkit-cutout", "vivat-api-toolkit-cutout"},
		{"video", "vivat-api:toolkit-video-enhance", "vivat/toolkit-video-enhance", "vivat-api-toolkit-video-enhance"},
		{"video", "vivat-api:toolkit-video-matte", "vivat/toolkit-video-matte-portrait", "vivat-api-toolkit-video-matte"},
		{"video", "vivat-api:toolkit-video-depth", "vivat/toolkit-video-depth", "vivat-api-toolkit-video-depth"},
		{"audio", "vivat-api:toolkit-voice-separate", "vivat/toolkit-voice-separate", "vivat-api-toolkit-separate-voice"},
	}
	for _, c := range cases {
		if got := vivatProtocolForModel(c.cap, []string{c.proto}, c.model); got != c.want {
			t.Fatalf("%s/%s protocol = %q, want %q", c.cap, c.proto, got, c.want)
		}
	}
}

func TestVivatCatalogCloudImageToolsProviderAndPricing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"currency": "USD",
			"models": []map[string]any{
				{
					"id": "toolkit-image-enhance", "apiModelId": "vivat/toolkit-image-enhance", "displayName": "Toolkit Image Enhance",
					"capability": "image", "supportedProtocols": []string{"vivat-api:toolkit-image-enhance"}, "kind": "tool",
					"tiers": []map[string]any{{"billingUnit": "request", "unitPriceMicros": 2000, "selector": map[string]any{}}},
				},
				{
					"id": "toolkit-cutout", "apiModelId": "vivat/toolkit-cutout", "displayName": "Toolkit Cutout",
					"capability": "image", "supportedProtocols": []string{"vivat-api:toolkit-cutout"}, "kind": "tool",
					"tiers": []map[string]any{{"billingUnit": "request", "unitPriceMicros": 500, "selector": map[string]any{}}},
				},
			},
		})
	}))
	defer server.Close()
	cat, err := FetchVivatCatalog(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatalf("fetch catalog: %v", err)
	}
	base := Provider{ID: "vivat-api", BaseURL: "https://api.vivat-ai.com", PortalURL: server.URL}
	provider := cat.Provider(base)
	if len(provider.Models) != 2 {
		t.Fatalf("provider models = %+v", provider.Models)
	}
	want := map[string]string{
		"vivat/toolkit-image-enhance": "vivat-api-toolkit-image-enhance",
		"vivat/toolkit-cutout":        "vivat-api-toolkit-cutout",
	}
	for _, m := range provider.Models {
		if !m.Supported || m.Capability != "image" || m.Protocol != want[m.Key] {
			t.Fatalf("tool model = %+v, want protocol %q", m, want[m.Key])
		}
	}
	home := t.TempDir()
	if _, err := cat.InstallPricePack(home, server.URL+"/api/catalog", time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	ix := pricing.Load(home)
	for key, wantPrice := range map[string]float64{
		"vivat-api-toolkit-image-enhance/vivat/toolkit-image-enhance": 0.002,
		"vivat-api-toolkit-cutout/vivat/toolkit-cutout":               0.0005,
	} {
		views := ix.FindEntries(key)
		if len(views) != 1 || len(views[0].Entry.Tiers) == 0 {
			t.Fatalf("%s entry = %+v", key, views)
		}
		tier := views[0].Entry.Tiers[0]
		if tier.PerRequest == nil || *tier.PerRequest != wantPrice {
			t.Fatalf("%s tier = %+v, want per request %v", key, tier, wantPrice)
		}
	}
}
