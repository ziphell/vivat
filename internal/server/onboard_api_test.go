package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestProviderCatalogAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()

	// Mock gateway: serves the live catalog and /v1/models for the key.
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		switch r.URL.Path {
		case "/api/catalog":
			_, _ = w.Write([]byte(`{"currency":"USD","models":[{"id":"qwen","apiModelId":"dashscope/qwen3.8-flash","displayName":"Qwen","capability":"text","supportedProtocols":["openai:chat-completions"]},{"id":"seedream","apiModelId":"volcengine/doubao-seedream-5-0-flash-260915","displayName":"Seedream","capability":"image","supportedProtocols":["openai:image-generations"]}]}`))
		case "/v1/models":
			if r.Header.Get("Authorization") != "Bearer sk-vm-test" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":{"message":"Invalid API key","code":"invalid_api_key"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"dashscope/qwen3.8-flash"},{"id":"volcengine/doubao-seedream-5-0-flash-260915"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer gw.Close()
	catalogURL := "/api/provider-catalog?baseUrl=" + url.QueryEscape(gw.URL)

	// Catalog view: live gateway catalog (2 models), nothing installed yet.
	rec := doJSON(t, srv, http.MethodGet, catalogURL, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("catalog = %d %s", rec.Code, rec.Body.String())
	}
	var catalog struct {
		Count     int `json:"count"`
		Providers []struct {
			ID                 string   `json:"id"`
			Installed          bool     `json:"installed"`
			InstalledProviders []string `json:"installedProviders"`
			BaseURL            string   `json:"baseUrl"`
			Models             []struct {
				ModelKey  string `json:"modelKey"`
				Protocol  string `json:"protocol"`
				Supported bool   `json:"supported"`
			} `json:"models"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	if catalog.Count != 1 || catalog.Providers[0].ID != "vivat-api" || catalog.Providers[0].Installed {
		t.Fatalf("catalog = %+v", catalog)
	}
	var maas = catalog.Providers[0]
	if len(maas.Models) != 2 || maas.BaseURL != "https://api.vivat-ai.com" {
		t.Fatalf("provider = %+v", maas)
	}
	for _, m := range maas.Models {
		if !m.Supported {
			t.Errorf("model %s unsupported", m.ModelKey)
		}
	}

	// Verify against the mock gateway.
	rec = doJSON(t, srv, http.MethodPost, "/api/provider-catalog/vivat-api/verify", map[string]any{"apiKey": "sk-vm-test", "baseUrl": gw.URL})
	if rec.Code != http.StatusOK {
		t.Fatalf("verify = %d %s", rec.Code, rec.Body.String())
	}
	var verified struct {
		OK     bool `json:"ok"`
		Verify struct {
			UpstreamModelCount int      `json:"upstreamModelCount"`
			AvailableModels    []string `json:"availableModels"`
			MissingModels      []string `json:"missingModels"`
		} `json:"verify"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &verified); err != nil {
		t.Fatal(err)
	}
	if !verified.OK || verified.Verify.UpstreamModelCount != 2 || len(verified.Verify.AvailableModels) != 2 || len(verified.Verify.MissingModels) != 0 {
		t.Fatalf("verified = %+v", verified)
	}

	// Bad key is rejected.
	rec = doJSON(t, srv, http.MethodPost, "/api/provider-catalog/vivat-api/verify", map[string]any{"apiKey": "sk-vm-wrong", "baseUrl": gw.URL})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Invalid API key") {
		t.Fatalf("bad verify = %d %s", rec.Code, rec.Body.String())
	}

	// Install a subset.
	rec = doJSON(t, srv, http.MethodPost, "/api/provider-catalog/vivat-api/install", map[string]any{
		"apiKey": "sk-vm-test", "models": []string{"dashscope/qwen3.8-flash", "volcengine/doubao-seedream-5-0-flash-260915"}, "baseUrl": gw.URL,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("install = %d %s", rec.Code, rec.Body.String())
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Providers) != 2 || cfg.Providers["vivat-api-chat"].APIKey != "sk-vm-test" || cfg.Providers["vivat-api-chat"].BaseURL != gw.URL {
		t.Fatalf("providers = %+v", cfg.Providers)
	}
	if cfg.Models.Defaults["text"] != "vivat-api-chat/dashscope/qwen3.8-flash" || cfg.Models.Defaults["image"] != "vivat-api-image/volcengine/doubao-seedream-5-0-flash-260915" {
		t.Fatalf("defaults = %v", cfg.Models.Defaults)
	}

	// Catalog now reports the provider as installed for the protocols present.
	rec = doJSON(t, srv, http.MethodGet, catalogURL, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	if !catalog.Providers[0].Installed || len(catalog.Providers[0].InstalledProviders) != 2 {
		t.Fatalf("installed state = %+v", catalog.Providers[0])
	}

	// Unknown provider and missing key fail cleanly.
	rec = doJSON(t, srv, http.MethodPost, "/api/provider-catalog/nope/install", map[string]any{"apiKey": "k"})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown provider = %d", rec.Code)
	}
	rec = doJSON(t, srv, http.MethodPost, "/api/provider-catalog/vivat-api/install", map[string]any{"apiKey": ""})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty key = %d %s", rec.Code, rec.Body.String())
	}
}
