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

func TestVivatCatalogSubTokenRates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"currency": "CNY",
			"models": []map[string]any{{
				"id": "doubao-lite", "apiModelId": "volcengine/doubao-seed-2-1-lite", "displayName": "Doubao Lite",
				"capability": "text", "supportedProtocols": []string{"openai:chat-completions"},
				"tiers": []map[string]any{{
					"id": "t1", "name": "default", "selector": map[string]any{},
					"billingUnit": "token", "inputPerMtokMicros": 800000, "outputPerMtokMicros": 2700000,
					"inputAudioPerMtokMicros": 12000000, "cacheWritePerMtokMicros": 5000000,
				}},
			}},
		})
	}))
	defer server.Close()
	cat, err := FetchVivatCatalog(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatalf("fetch catalog: %v", err)
	}
	home := t.TempDir()
	if _, err := cat.InstallPricePack(home, server.URL+"/api/catalog", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	views := pricing.Load(home).FindEntries("vivat-api-chat/volcengine/doubao-seed-2-1-lite")
	if len(views) == 0 {
		// provider protocol key depends on model mapping; search by model id suffix
		views = pricing.Load(home).FindEntries("doubao-seed-2-1-lite")
	}
	if len(views) == 0 || len(views[0].Entry.Tiers) == 0 {
		t.Fatalf("entry not found")
	}
	tier := views[0].Entry.Tiers[0]
	if tier.InputAudioPerMillion == nil || *tier.InputAudioPerMillion != 12 || tier.CacheWritePerMillion == nil || *tier.CacheWritePerMillion != 5 {
		t.Fatalf("sub-rate tier = %+v", tier)
	}
}
