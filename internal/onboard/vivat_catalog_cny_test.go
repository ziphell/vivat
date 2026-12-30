package onboard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/pricing"
)

func TestVivatCatalogAcceptsCNYAndPresets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/catalog" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("content-type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"currency": "CNY",
			"models": []map[string]any{{
				"id": "qwen", "apiModelId": "dashscope/qwen3.8-flash", "displayName": "Qwen",
				"capability": "text", "supportedProtocols": []string{"openai:chat-completions"},
				"priceInPerMtokMicros": 1_000_000, "priceOutPerMtokMicros": 4_000_000,
			}},
		})
	}))
	defer srv.Close()

	cat, err := FetchVivatCatalog(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatalf("fetch CNY catalog: %v", err)
	}
	if cat.Currency != "CNY" {
		t.Fatalf("currency = %q, want CNY", cat.Currency)
	}
	home := t.TempDir()
	path, err := cat.InstallPricePack(home, srv.URL+"/api/catalog", time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("install pack: %v", err)
	}
	if path == "" {
		t.Fatal("empty pack path")
	}
	ix := pricing.Load(home)
	views := ix.FindEntries("vivat-api-chat/dashscope/qwen3.8-flash")
	if len(views) != 1 {
		t.Fatalf("views = %+v", views)
	}
	packs := ix.Packs()
	if len(packs) != 1 || packs[0].Currency != "CNY" {
		t.Fatalf("pack currency = %+v", packs)
	}
	if !strings.Contains(packs[0].Description, "CNY") {
		t.Fatalf("pack description = %q", packs[0].Description)
	}
	tier := views[0].Entry.Tiers[0]
	if tier.InputPerMillion == nil || *tier.InputPerMillion != 1 || tier.OutputPerMillion == nil || *tier.OutputPerMillion != 4 {
		t.Fatalf("CNY tier = %+v", tier)
	}
}

func TestBuiltinProviderSameOriginAndSitePreset(t *testing.T) {
	p, ok := FindProvider("vivat-api", time.Now())
	if !ok {
		t.Fatal("vivat-api provider not found")
	}
	if p.BaseURL != "https://vivat-ai.com" || p.PortalURL != "https://vivat-ai.com" {
		t.Fatalf("default gateway = api %q portal %q (want same-origin vivat-ai.com)", p.BaseURL, p.PortalURL)
	}
	if strings.Contains(p.KeyGuide.Promo, "美元") == false {
		t.Fatalf("default promo should mention 美元: %q", p.KeyGuide.Promo)
	}

	oldSite, oldPortal, oldAPI, oldCur := DefaultSiteID, DefaultPortalURL, DefaultAPIBaseURL, pricing.DefaultCurrency
	defer func() {
		DefaultSiteID, DefaultPortalURL, DefaultAPIBaseURL, pricing.DefaultCurrency = oldSite, oldPortal, oldAPI, oldCur
	}()
	DefaultSiteID, DefaultPortalURL, DefaultAPIBaseURL, pricing.DefaultCurrency = "cn", "https://vivat-ai.cn", "https://vivat-ai.cn", "CNY"
	cn, ok := FindProvider("vivat-api", time.Now())
	if !ok {
		t.Fatal("cn vivat-api provider not found")
	}
	if cn.BaseURL != "https://vivat-ai.cn" || cn.PortalURL != "https://vivat-ai.cn" || cn.KeyGuide.URL != "https://vivat-ai.cn" {
		t.Fatalf("cn gateway = %+v", cn)
	}
	if !strings.Contains(cn.KeyGuide.Promo, "人民币") || !strings.Contains(cn.KeyGuide.Promo, "¥") {
		t.Fatalf("cn promo = %q", cn.KeyGuide.Promo)
	}
}
