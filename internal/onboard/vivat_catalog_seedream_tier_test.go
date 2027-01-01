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

func TestVivatCatalogSeedream55PixelTiers(t *testing.T) {
	if got := vivatProtocolForModel("image", []string{"ark:image-generations"}, "volcengine/doubao-seedream-5-5-261028"); got != "vivat-api-ark-image" {
		t.Fatalf("ark image protocol = %q", got)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"currency": "CNY",
			"models": []map[string]any{{
				"id": "seedream-5.5", "apiModelId": "volcengine/doubao-seedream-5-5-261028", "displayName": "Seedream 5.5",
				"capability": "image", "supportedProtocols": []string{"ark:image-generations"},
				"priceFixedMicros": 230000, "inputImagePriceMicros": 50000, "freeInputImages": 1,
				"tiers": []map[string]any{
					{"id": "low", "name": "≤236 万像素", "selector": map[string]any{"image_pixels": map[string]any{"lte": 2360000}}, "billingUnit": "image", "unitPriceMicros": 130000, "inputImagePriceMicros": 50000, "freeInputImages": 1},
					{"id": "def", "name": ">236 万像素", "selector": map[string]any{}, "billingUnit": "image", "unitPriceMicros": 230000, "inputImagePriceMicros": 50000, "freeInputImages": 1},
				},
			}},
		})
	}))
	defer server.Close()
	cat, err := FetchVivatCatalog(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatalf("fetch catalog: %v", err)
	}
	provider := cat.Provider(Provider{ID: "vivat-api", BaseURL: "https://api.vivat-ai.com", PortalURL: server.URL})
	if len(provider.Models) != 1 || provider.Models[0].Protocol != "vivat-api-ark-image" || !provider.Models[0].Supported {
		t.Fatalf("provider models = %+v", provider.Models)
	}
	home := t.TempDir()
	if _, err := cat.InstallPricePack(home, server.URL+"/api/catalog", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	ix := pricing.Load(home)
	views := ix.FindEntries("vivat-api-ark-image/volcengine/doubao-seedream-5-5-261028")
	if len(views) != 1 || len(views[0].Entry.Tiers) < 2 {
		t.Fatalf("seedream entry = %+v", views)
	}
	lowTier := views[0].Entry.Tiers[0]
	rng, ok := lowTier.SelectorRange["image_pixels"]
	if !ok || rng.Lte == nil || *rng.Lte != 2360000 || lowTier.UnitPrice == nil || *lowTier.UnitPrice != 0.13 ||
		lowTier.InputImagePrice == nil || *lowTier.InputImagePrice != 0.05 || lowTier.FreeInputImages != 1 {
		t.Fatalf("low tier = %+v", lowTier)
	}
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	qLow := ix.Quote([]string{"vivat-api-ark-image/volcengine/doubao-seedream-5-5-261028"}, pricing.QuoteInput{
		Usage:    pricing.Usage{Images: 1, InputImages: 1},
		Basis:    map[string]string{"images": "input", "inputImages": "input"},
		Selector: map[string]string{"image_pixels": "2359296"},
	}, at)
	if qLow == nil || qLow.Microcredits != 130000 || qLow.Tier != 1 {
		t.Fatalf("low quote = %+v", qLow)
	}
	qHigh := ix.Quote([]string{"vivat-api-ark-image/volcengine/doubao-seedream-5-5-261028"}, pricing.QuoteInput{
		Usage:    pricing.Usage{Images: 1, InputImages: 2},
		Basis:    map[string]string{"images": "input", "inputImages": "input"},
		Selector: map[string]string{"image_pixels": "2408448"},
	}, at)
	if qHigh == nil || qHigh.Microcredits != 280000 || qHigh.Tier != 2 {
		t.Fatalf("high quote = %+v", qHigh)
	}
}
