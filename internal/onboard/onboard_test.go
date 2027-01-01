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

func onboardFixtureModels(t *testing.T) []Model {
	t.Helper()
	infos := protocolInfos()
	raw := []Model{
		{Key: "dashscope/qwen3.8-flash", Capability: "text", Protocol: "vivat-api-chat"},
		{Key: "dashscope/qwen3.8-max", Capability: "text", Protocol: "vivat-api-chat"},
		{Key: "volcengine/doubao-seedream-5-0-flash-260915", Capability: "image", Protocol: "vivat-api-image"},
		{Key: "volcengine/doubao-seedream-5-5-261028", Capability: "image", Protocol: "vivat-api-image"},
		{Key: "volcengine/doubao-seedance-2-0-mini-260615", Capability: "video", Protocol: "vivat-api-seedance"},
		{Key: "volcengine/doubao-seedance-2-5-260628", Capability: "video", Protocol: "vivat-api-seedance"},
		{Key: "minimax/MiniMax-H3", Capability: "video", Protocol: "vivat-api-minimax-video-v2"},
		{Key: "dashscope/wan3.0", Capability: "video", Protocol: "vivat-api-dashscope-wan3-video"},
		{Key: "dashscope/happywan", Capability: "video", Protocol: "vivat-api-dashscope-happywan-video"},
		{Key: "volcengine/doubao-seed-audio-1-5-261128", Capability: "audio", Protocol: "vivat-api-seed-audio-1-5"},
		{Key: "volcengine/doubao-seed-tts-3.0", Capability: "audio", Protocol: "vivat-api-ark-tts-3-0"},
	}
	for i := range raw {
		raw[i].ProviderModelKey = raw[i].Key
		raw[i].DisplayName = raw[i].Key
		raw[i].Supported, raw[i].UnsupportedReason = modelSupport(raw[i].Protocol, raw[i].Capability, infos)
		if !raw[i].Supported {
			t.Fatalf("fixture model %s unsupported: %s", raw[i].Key, raw[i].UnsupportedReason)
		}
	}
	return raw
}

func TestProvidersExposeVivatAPITemplate(t *testing.T) {
	providers := Providers(time.Now())
	var target *Provider
	for i := range providers {
		if providers[i].ID == "vivat-api" {
			target = &providers[i]
		}
	}
	if target == nil {
		t.Fatalf("vivat-api missing from provider templates: %+v", providers)
	}
	if target.BaseURL != "https://vivat-ai.com" || target.PortalURL != "https://vivat-ai.com" {
		t.Fatalf("provider template = %+v", target)
	}
	if len(target.Models) != 0 {
		t.Fatalf("embedded model snapshot must stay empty, got %d models", len(target.Models))
	}
	infos := protocolInfos()
	for _, want := range []string{"vivat-api-chat", "vivat-api-image", "vivat-api-seedance", "vivat-api-minimax-video", "vivat-api-minimax-video-v2", "vivat-api-dashscope-wan3-video", "vivat-api-dashscope-happywan-video", "vivat-api-seed-audio-1-5", "vivat-api-ark-tts-3-0"} {
		if _, ok := infos[want]; !ok {
			t.Errorf("protocol %s missing from bundled manifests", want)
		}
	}
}
func TestVerifyKey(t *testing.T) {
	provider, ok := FindProvider("vivat-api", time.Now())
	if !ok {
		t.Fatal("vivat-api provider not found")
	}
	provider.Models = []Model{
		{Key: "dashscope/qwen3.8-flash", Supported: true},
		{Key: "volcengine/doubao-seedream-5-0-flash-260915", Supported: true},
		{Key: "volcengine/doubao-seedance-2-0-mini-260615", Supported: true},
		{Key: "volcengine/doubao-seedance-2-5-260628", Supported: true},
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
	if len(res.MissingModels) != 1 || res.MissingModels[0] != "volcengine/doubao-seedance-2-5-260628" {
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
	fixture := onboardFixtureModels(t)
	res, err := Install(cfg, InstallOptions{ProviderID: "vivat-api", APIKey: "sk-vm-test", Models: fixture})
	if err != nil {
		t.Fatal(err)
	}
	if res.ModelCount != len(fixture) || len(res.Providers) != 8 {
		t.Fatalf("installed %d models across %d providers", res.ModelCount, len(res.Providers))
	}
	chat := cfg.Providers["vivat-api-chat"]
	if chat.Protocol != "vivat-api-chat" || chat.APIKey != "sk-vm-test" || len(chat.Models) != 2 || chat.BaseURL != "" {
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
		Models:     onboardFixtureModels(t),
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

	if _, err := Install(&config.Config{}, InstallOptions{ProviderID: "vivat-api", APIKey: "k", ModelKeys: []string{"not-a-model"}, Models: onboardFixtureModels(t)}); err == nil {
		t.Fatal("expected error for unknown model")
	}
	if _, err := Install(&config.Config{}, InstallOptions{ProviderID: "vivat-api", APIKey: "k"}); err == nil {
		t.Fatal("expected error when no online catalog models are supplied")
	}
}

func TestVivatH3OnboardUsesV2ProviderFor30s(t *testing.T) {
	if got := vivatProtocolForModel("video", []string{"minimax:video-generation"}, "minimax/MiniMax-H3"); got != "vivat-api-minimax-video-v2" {
		t.Fatalf("H3 onboard protocol = %q, want vivat-api-minimax-video-v2", got)
	}
}
