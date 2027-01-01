package gen

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/protocol"
)

var pngBytes = []byte("\x89PNG\r\n\x1a\nfake-image-bytes")

func newImageServer(t *testing.T) (*httptest.Server, *int32) {
	t.Helper()
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		switch r.URL.Path {
		case "/v1/images/generations":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"url":"http://` + r.Host + `/files/out.png"}]}`))
		case "/files/out.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	return srv, &hits
}

func TestRunImageEndToEnd(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv, _ := newImageServer(t)
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"fake": {Protocol: "agnes-image", APIKey: "k", BaseURL: srv.URL, Models: []string{"agnes-image"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), cfg, Request{
		Capability: protocol.CapabilityImage,
		ProviderID: "fake",
		Model:      "agnes-image",
		Prompt:     "a cat",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != protocol.StatusSucceeded || res.Job == nil || res.Job.Status != jobs.StatusSucceeded {
		t.Fatalf("result = %+v", res)
	}
	if len(res.Assets) != 1 {
		t.Fatalf("assets = %d", len(res.Assets))
	}
	asset := res.Assets[0]
	if asset.MediaType != "image" || asset.Mime != "image/png" {
		t.Fatalf("asset = %+v", asset)
	}
	store := assets.NewStore(config.Home())
	data, err := store.Read(asset.ID)
	if err != nil || string(data) != string(pngBytes) {
		t.Fatalf("stored bytes mismatch: %v (%d bytes)", err, len(data))
	}
	if asset.Source.Kind != "generate" || asset.Source.Provider != "fake" || asset.Source.Model != "agnes-image" || asset.Source.JobID != res.Job.ID {
		t.Fatalf("source = %+v", asset.Source)
	}
	saved, err := jobs.NewStore(config.Home()).Load(res.Job.ID)
	if err != nil || saved.Status != jobs.StatusSucceeded || len(saved.Assets) != 1 {
		t.Fatalf("saved job = %+v (%v)", saved, err)
	}
}

func TestRunDryRunDoesNotSend(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv, hits := newImageServer(t)
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"fake": {Protocol: "agnes-image", APIKey: "k", BaseURL: srv.URL, Models: []string{"agnes-image"}},
	}}
	longDataURL := "data:image/png;base64," + strings.Repeat("A", 500)
	res, err := Run(context.Background(), cfg, Request{
		Capability: protocol.CapabilityImage,
		ProviderID: "fake",
		Model:      "agnes-image",
		Prompt:     "a cat",
		Images:     []protocol.MediaReference{{Kind: "image", DataURL: longDataURL}},
		DryRun:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(hits) != 0 {
		t.Fatalf("dry-run sent %d requests", *hits)
	}
	if res.Plan == nil || res.Plan.Method != "POST" || !strings.Contains(res.Plan.URL, "/v1/images/generations") {
		t.Fatalf("plan = %+v", res.Plan)
	}
	body, _ := json.Marshal(res.Plan.Body)
	if len(body) > 4096 {
		t.Fatalf("plan body too large (%d bytes) — data URL not summarized", len(body))
	}
	if !strings.Contains(string(body), "base64 chars)") {
		t.Fatalf("body = %s", string(body))
	}
}

func TestResolveTarget(t *testing.T) {
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"ark-main":    {Protocol: "volcengine-ark-video", Models: []string{"seedream-5-lite", "seedance-2.5"}, Defaults: map[string]string{"image": "seedream-5-lite"}},
			"alt-video":   {Protocol: "volcengine-ark-video", Models: []string{"seedance-2.5"}},
			"gateway-any": {Protocol: "volcengine-ark-image"}, // empty models list = any model id accepted
			"maas":        {Protocol: "maas-api-chat", Models: []string{"volcengine/doubao-seed-1-6"}},
		},
		Models: config.Models{Aliases: map[string]string{"fast-image": "ark-main/seedream-5-lite"}},
	}
	cases := []struct {
		name       string
		provider   string
		model      string
		capability protocol.Capability
		wantP      string
		wantM      string
		wantErr    string
	}{
		{"provider+model", "ark-main", "seedance-2.5", protocol.CapabilityVideo, "ark-main", "seedance-2.5", ""},
		{"qualified", "", "ark-main/seedream-5-lite", protocol.CapabilityImage, "ark-main", "seedream-5-lite", ""},
		{"alias", "", "fast-image", protocol.CapabilityImage, "ark-main", "seedream-5-lite", ""},
		{"unique bare", "", "seedream-5-lite", protocol.CapabilityImage, "ark-main", "seedream-5-lite", ""},
		{"ambiguous", "", "seedance-2.5", protocol.CapabilityVideo, "", "", "ambiguous model"},
		{"default", "ark-main", "", protocol.CapabilityImage, "ark-main", "seedream-5-lite", ""},
		{"unknown provider", "nope", "m", protocol.CapabilityImage, "", "", "not configured"},
		{"missing model", "ark-main", "", protocol.CapabilityVideo, "", "", "model is required"},
		{"provider explicit slash model", "alt-video", "ark-main/seedream-5-lite", protocol.CapabilityImage, "", "", "not in provider \"alt-video\"'s model list"},
		{"empty allowlist accepts any model", "gateway-any", "ark-main/seedream-5-lite", protocol.CapabilityImage, "gateway-any", "ark-main/seedream-5-lite", ""},
		{"provider explicit namespaced model", "maas", "volcengine/doubao-seed-1-6", protocol.CapabilityText, "maas", "volcengine/doubao-seed-1-6", ""},
		{"unnamespaced model id", "", "volcengine/doubao-seed-1-6", protocol.CapabilityText, "maas", "volcengine/doubao-seed-1-6", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, m, err := ResolveTarget(cfg, tc.capability, tc.provider, tc.model)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if p != tc.wantP || m != tc.wantM {
				t.Fatalf("got %s/%s, want %s/%s", p, m, tc.wantP, tc.wantM)
			}
		})
	}
}

func TestResolveTargetRespectsDisabledSwitches(t *testing.T) {
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"off":   {Protocol: "volcengine-ark-video", Models: []string{"m-off"}, Disabled: true},
			"muted": {Protocol: "volcengine-ark-video", Models: []string{"m-disabled", "m-live"}, DisabledModels: []string{"m-disabled"}},
		},
	}
	if _, _, err := ResolveTarget(cfg, protocol.CapabilityVideo, "off", "m-off"); err == nil || !strings.Contains(err.Error(), `provider "off" is disabled`) {
		t.Fatalf("disabled provider err = %v", err)
	}
	if _, _, err := ResolveTarget(cfg, protocol.CapabilityVideo, "muted", "m-disabled"); err == nil || !strings.Contains(err.Error(), `model "m-disabled" is disabled on provider "muted"`) {
		t.Fatalf("disabled model err = %v", err)
	}
	if p, m, err := ResolveTarget(cfg, protocol.CapabilityVideo, "muted", "m-live"); err != nil || p != "muted" || m != "m-live" {
		t.Fatalf("live model = %q/%q err=%v", p, m, err)
	}
	if _, _, err := ResolveTarget(cfg, protocol.CapabilityVideo, "", "m-disabled"); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("bare disabled model err = %v", err)
	}
	if _, _, err := ResolveTarget(cfg, protocol.CapabilityVideo, "", ""); err == nil {
		t.Fatal("auto selection should skip disabled providers/models")
	}
	if _, err := Run(context.Background(), cfg, Request{Capability: protocol.CapabilityVideo, ProviderID: "off", Model: "m-off", Prompt: "x", DryRun: true}); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("Run disabled provider err = %v", err)
	}
}

func TestLoadAdapterRejectsCapabilityMismatch(t *testing.T) {
	if _, err := LoadAdapter("agnes-image", protocol.CapabilityVideo); err == nil {
		t.Fatal("expected capability mismatch error")
	}
}
