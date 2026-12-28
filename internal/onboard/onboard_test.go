package onboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestProvidersExposeVivatMaasModels(t *testing.T) {
	providers := Providers(time.Now())
	var target *Provider
	for i := range providers {
		if providers[i].ID == "vivat-api" {
			target = &providers[i]
		}
	}
	if target == nil {
		t.Fatalf("vivat-api missing from catalog providers: %+v", providers)
	}
	if target.BaseURL != "https://api.vivat-ai.com" {
		t.Fatalf("baseUrl = %q", target.BaseURL)
	}
	if target.PortalURL != "https://vivat-ai.com" {
		t.Fatalf("portalUrl = %q", target.PortalURL)
	}
	if len(target.Models) != 20 {
		t.Fatalf("models = %d, want 20", len(target.Models))
	}
	protocols := map[string]bool{}
	for _, m := range target.Models {
		if !m.Supported {
			t.Errorf("model %s (%s) unsupported: %s", m.Key, m.Protocol, m.UnsupportedReason)
		}
		protocols[m.Protocol] = true
	}
	for _, want := range []string{"vivat-api-chat", "vivat-api-image", "vivat-api-seedance", "vivat-api-minimax-video", "vivat-api-dashscope-video", "vivat-api-seed-audio-1-5", "vivat-api-ark-tts-3-0"} {
		if !protocols[want] {
			t.Errorf("protocol %s missing from catalog models", want)
		}
	}
}

func TestVerifyKey(t *testing.T) {
	provider, ok := FindProvider("vivat-api", time.Now())
	if !ok {
		t.Fatal("vivat-api provider not found")
	}
	var gotAuth, gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		gotAuth = r.Header.Get("Authorization")
		gotUA = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"dashscope/qwen3.8-flash"},{"id":"volcengine/doubao-seedream-5-0-flash-260915"},{"id":"models/volcengine/doubao-seedance-2-0-mini-260615"}]}`))
	}))
	defer srv.Close()

	res, err := VerifyKey(context.Background(), srv.Client(), srv.URL, "sk-vm-abc", provider)
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer sk-vm-abc" {
		t.Fatalf("authorization = %q", gotAuth)
	}
	if !strings.HasPrefix(gotUA, "vivat/") {
		t.Fatalf("user-agent = %q", gotUA)
	}
	if res.UpstreamModelCount != 3 {
		t.Fatalf("upstream count = %d", res.UpstreamModelCount)
	}
	if strings.Join(res.AvailableModels, ",") != "dashscope/qwen3.8-flash,volcengine/doubao-seedream-5-0-flash-260915,volcengine/doubao-seedance-2-0-mini-260615" {
		t.Fatalf("available = %v", res.AvailableModels)
	}
	if len(res.MissingModels) != 17 {
		t.Fatalf("missing = %d (%v)", len(res.MissingModels), res.MissingModels)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"error":{"message":"Invalid API key","code":"invalid_api_key"}}`))
	}))
	defer bad.Close()
	if _, err := VerifyKey(context.Background(), bad.Client(), bad.URL, "sk-vm-wrong", provider); err == nil || !strings.Contains(err.Error(), "Invalid API key") {
		t.Fatalf("expected auth error, got %v", err)
	}
}

func TestInstallCreatesProvidersAndDefaults(t *testing.T) {
	cfg := &config.Config{}
	res, err := Install(cfg, InstallOptions{ProviderID: "vivat-api", APIKey: "sk-vm-test"})
	if err != nil {
		t.Fatal(err)
	}
	if res.ModelCount != 20 || len(res.Providers) != 7 {
		t.Fatalf("installed %d models across %d providers", res.ModelCount, len(res.Providers))
	}
	chat := cfg.Providers["vivat-api-chat"]
	if chat.Protocol != "vivat-api-chat" || chat.APIKey != "sk-vm-test" || len(chat.Models) != 8 || chat.BaseURL != "" {
		t.Fatalf("chat provider = %+v", chat)
	}
	if _, exists := cfg.Providers["vivat-api-image"]; !exists {
		t.Fatal("image provider missing")
	}
	wantDefaults := map[string]string{
		"text":  "vivat-api-chat/dashscope/qwen3.8-flash",
		"image": "vivat-api-image/volcengine/doubao-seedream-5-0-flash-260915",
		"video": "vivat-api-seedance/volcengine/doubao-seedance-2-0-mini-260615",
		"audio": "vivat-api-seed-audio-1-5/volcengine/doubao-seed-audio-1-5-261128",
	}
	for capKey, want := range wantDefaults {
		if cfg.Models.Defaults[capKey] != want {
			t.Errorf("models.defaults.%s = %q, want %q", capKey, cfg.Models.Defaults[capKey], want)
		}
	}
	if chat.Defaults["text"] != "dashscope/qwen3.8-flash" {
		t.Errorf("chat defaults = %v", chat.Defaults)
	}
}

func TestInstallSubsetAndBaseURLOverride(t *testing.T) {
	cfg := &config.Config{}
	res, err := Install(cfg, InstallOptions{
		ProviderID: "vivat-api",
		APIKey:     "sk-vm-sub",
		ModelKeys:  []string{"dashscope/qwen3.8-flash", "volcengine/doubao-seedance-2-0-mini-260615"},
		BaseURL:    "http://127.0.0.1:8787/",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Providers) != 2 || res.ModelCount != 2 {
		t.Fatalf("providers = %+v, models = %d", cfg.Providers, res.ModelCount)
	}
	if got := cfg.Providers["vivat-api-chat"].BaseURL; got != "http://127.0.0.1:8787" {
		t.Fatalf("chat baseUrl = %q", got)
	}
	if got := cfg.Providers["vivat-api-seedance"].BaseURL; got != "http://127.0.0.1:8787" {
		t.Fatalf("seedance baseUrl = %q", got)
	}
	if cfg.Models.Defaults["text"] != "vivat-api-chat/dashscope/qwen3.8-flash" || cfg.Models.Defaults["video"] != "vivat-api-seedance/volcengine/doubao-seedance-2-0-mini-260615" {
		t.Fatalf("defaults = %v", cfg.Models.Defaults)
	}
	if _, exists := cfg.Models.Defaults["image"]; exists {
		t.Fatalf("unexpected image default: %v", cfg.Models.Defaults)
	}

	if _, err := Install(&config.Config{}, InstallOptions{ProviderID: "vivat-api", APIKey: "k", ModelKeys: []string{"not-a-model"}}); err == nil {
		t.Fatal("expected error for unknown model")
	}
}
