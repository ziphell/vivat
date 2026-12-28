package onboard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/pricing"
)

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
