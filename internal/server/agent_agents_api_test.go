package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestAgentAgentsAndCapabilitiesAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"fake": {Protocol: "deepseek-chat", APIKey: "k", Models: []string{"m1"}},
			"ark":  {Protocol: "volcengine-ark-audio", APIKey: "k", Models: []string{"doubao-seed-audio-1-5-261128"}},
		},
		Models: config.Models{Defaults: map[string]string{"text": "fake/m1"}},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	api := New()

	code, payload := doSurfaceJSON(t, api, http.MethodGet, "/api/agent/agents", nil)
	if code != http.StatusOK || payload["count"] != float64(3) {
		t.Fatalf("agents list = %d %v", code, payload)
	}
	code, payload = doSurfaceJSON(t, api, http.MethodGet, "/api/agent/agents/editor", nil)
	if code != http.StatusOK {
		t.Fatalf("agent explain = %d %v", code, payload)
	}
	comp := payload["composition"].(map[string]any)
	if comp["spec"] != "editor" || comp["policy"].(map[string]any)["spend"] != "deny" {
		t.Fatalf("editor composition = %v", comp)
	}
	code, payload = doSurfaceJSON(t, api, http.MethodGet, "/api/agent/agents/nope", nil)
	if code != http.StatusBadRequest {
		t.Fatalf("unknown agent = %d %v", code, payload)
	}

	code, payload = doSurfaceJSON(t, api, http.MethodGet, "/api/capabilities?kind=skill&for=ark/doubao-seed-audio-1-5-261128", nil)
	if code != http.StatusOK {
		t.Fatalf("capabilities for = %d %v", code, payload)
	}
	found := false
	for _, raw := range payload["capabilities"].([]any) {
		if raw.(map[string]any)["name"] == "seed-audio-1-5" {
			found = true
		}
	}
	if !found {
		t.Fatalf("capabilities --for missing seed-audio-1-5: %v", payload)
	}
	code, payload = doSurfaceJSON(t, api, http.MethodGet, "/api/capabilities?kind=model", nil)
	if code != http.StatusOK || payload["count"] != float64(2) {
		t.Fatalf("capabilities models = %d %v", code, payload)
	}
	if facts := payload["facts"].(map[string]any); facts["publicUrl"].(map[string]any)["ready"] != false {
		t.Fatalf("facts = %v", facts)
	}
	code, payload = doSurfaceJSON(t, api, http.MethodGet, "/api/capabilities?kind=bogus", nil)
	if code != http.StatusBadRequest || !strings.Contains(payload["error"].(string), "unknown kind") {
		t.Fatalf("bad kind = %d %v", code, payload)
	}
}
