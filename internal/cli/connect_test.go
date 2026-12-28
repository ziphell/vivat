package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pricing"
)

type mockGateway struct {
	server            *httptest.Server
	secret            string
	deviceFinal       string
	mu                sync.Mutex
	calls             []string
	lastAuth          string
	devicePolls       int
	clientName        string
	catalogInputPrice int64
}

func newMockGateway(t *testing.T, models []string, secret string) *mockGateway {
	t.Helper()
	g := &mockGateway{secret: secret, deviceFinal: "approved"}
	g.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		g.calls = append(g.calls, r.Method+" "+r.URL.Path)
		g.mu.Unlock()
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/device/code":
			var body map[string]any
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &body)
			g.mu.Lock()
			g.clientName, _ = body["clientName"].(string)
			g.mu.Unlock()
			w.Header().Set("content-type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"deviceCode":      "dev-1",
				"userCode":        "ABCD-EFGH",
				"verificationUri": g.server.URL + "/device?code=ABCD-EFGH",
				"interval":        1,
				"expiresIn":       60,
			})
		case r.Method == "POST" && r.URL.Path == "/api/device/token":
			var body map[string]any
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &body)
			if body["deviceCode"] != "dev-1" {
				w.WriteHeader(404)
				_, _ = w.Write([]byte(`{"error":{"message":"设备授权码不存在","code":"device_code_not_found"}}`))
				return
			}
			g.mu.Lock()
			g.devicePolls++
			polls := g.devicePolls
			final := g.deviceFinal
			g.mu.Unlock()
			w.Header().Set("content-type", "application/json")
			if final == "denied" {
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "denied"})
				return
			}
			if polls == 1 {
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "pending"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "approved",
				"secret": secret,
				"prefix": secret[:8],
				"account": map[string]any{
					"id": "usr_1", "email": "new@test.com", "role": "user", "creditsMicros": 2500000, "reservedMicros": 0,
				},
			})
		case r.Method == "GET" && r.URL.Path == "/api/catalog":
			g.mu.Lock()
			inputPrice := g.catalogInputPrice
			g.mu.Unlock()
			if inputPrice == 0 {
				inputPrice = 2_000_000
			}
			catModels := make([]map[string]any, 0, len(models))
			for _, id := range models {
				m := map[string]any{"id": id, "apiModelId": id, "displayName": id}
				switch {
				case strings.Contains(id, "seedream"):
					m["capability"] = "image"
					m["supportedProtocols"] = []string{"openai:image-generations"}
					m["priceFixedMicros"] = 30_000
				case strings.Contains(id, "seedance"):
					m["capability"] = "video"
					m["supportedProtocols"] = []string{"seedance:generations"}
					m["priceFixedMicros"] = 40_000
					m["tiers"] = []map[string]any{
						{"billingUnit": "second", "selector": map[string]any{"resolution": []string{"480p", "480P"}}, "unitPriceMicros": 20_000},
						{"billingUnit": "second", "unitPriceMicros": 40_000},
					}
				default:
					m["capability"] = "text"
					m["supportedProtocols"] = []string{"openai:chat-completions"}
					m["priceInPerMtokMicros"] = inputPrice
					m["priceCachedPerMtokMicros"] = 500_000
					m["priceOutPerMtokMicros"] = 8_000_000
				}
				catModels = append(catModels, m)
			}
			w.Header().Set("content-type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"currency": "USD", "models": catModels})
		case r.Method == "GET" && r.URL.Path == "/v1/models":
			g.mu.Lock()
			g.lastAuth = r.Header.Get("Authorization")
			g.mu.Unlock()
			if r.Header.Get("Authorization") != "Bearer "+secret {
				w.WriteHeader(401)
				_, _ = w.Write([]byte(`{"error":{"message":"Invalid API key","code":"invalid_api_key"}}`))
				return
			}
			data := make([]map[string]any, 0, len(models))
			for _, id := range models {
				data = append(data, map[string]any{"id": id, "object": "model"})
			}
			w.Header().Set("content-type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": data})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(g.server.Close)
	return g
}

func (g *mockGateway) sawCall(method, path string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, c := range g.calls {
		if c == method+" "+path {
			return true
		}
	}
	return false
}

func TestConnectWithKeyImportsAvailableModels(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	gw := newMockGateway(t, []string{"dashscope/qwen3.8-flash", "volcengine/doubao-seedream-5-0-flash-260915"}, "sk-vm-gatewaykey000000000000000000000001")

	code, out, errOut := runCLI(t, "connect", "vivat-api", "--key", "sk-vm-gatewaykey000000000000000000000001", "--base-url", gw.server.URL, "--all", "--json")
	if code != ExitOK {
		t.Fatalf("connect exit=%d out=%s err=%s", code, out, errOut)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("json output: %v (%s)", err, out)
	}
	if payload["format"] != "vivat.cli-connect@1" || payload["provider"] != "vivat-api" {
		t.Fatalf("payload = %v", payload)
	}
	verify, _ := payload["verify"].(map[string]any)
	if verify == nil || verify["upstreamModelCount"].(float64) != 2 {
		t.Fatalf("verify = %v", verify)
	}
	installed, _ := payload["installed"].(map[string]any)
	if installed == nil || installed["modelCount"].(float64) != 2 {
		t.Fatalf("installed = %v", installed)
	}
	if gw.sawCall("POST", "/api/device/code") {
		t.Fatalf("--key should not start a device authorization (calls=%v)", gw.calls)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Providers) != 2 {
		t.Fatalf("providers = %+v", cfg.Providers)
	}
	chat := cfg.Providers["vivat-api-chat"]
	if chat.Protocol != "vivat-api-chat" || chat.APIKey != "sk-vm-gatewaykey000000000000000000000001" || chat.BaseURL != gw.server.URL {
		t.Fatalf("chat provider = %+v", chat)
	}
	if strings.Join(chat.Models, ",") != "dashscope/qwen3.8-flash" {
		t.Fatalf("chat models = %v", chat.Models)
	}
	image := cfg.Providers["vivat-api-image"]
	if strings.Join(image.Models, ",") != "volcengine/doubao-seedream-5-0-flash-260915" {
		t.Fatalf("image models = %v", image.Models)
	}
	if cfg.Models.Defaults["text"] != "vivat-api-chat/dashscope/qwen3.8-flash" || cfg.Models.Defaults["image"] != "vivat-api-image/volcengine/doubao-seedream-5-0-flash-260915" {
		t.Fatalf("defaults = %v", cfg.Models.Defaults)
	}
	if _, exists := cfg.Models.Defaults["video"]; exists {
		t.Fatalf("unexpected video default: %v", cfg.Models.Defaults)
	}
}

func TestConnectCapabilityFilter(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	gw := newMockGateway(t, []string{"dashscope/qwen3.8-flash", "volcengine/doubao-seedream-5-0-flash-260915", "volcengine/doubao-seedance-2-0-mini-260615"}, "sk-vm-capfilterkey0000000000000000000001")

	code, out, errOut := runCLI(t, "connect", "vivat-api", "--key", "sk-vm-capfilterkey0000000000000000000001", "--base-url", gw.server.URL, "--capability", "text,video", "--json")
	if code != ExitOK {
		t.Fatalf("connect exit=%d out=%s err=%s", code, out, errOut)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := cfg.Providers["vivat-api-chat"]; !exists {
		t.Fatalf("chat provider missing: %+v", cfg.Providers)
	}
	if _, exists := cfg.Providers["vivat-api-seedance"]; !exists {
		t.Fatalf("seedance provider missing: %+v", cfg.Providers)
	}
	if _, exists := cfg.Providers["vivat-api-image"]; exists {
		t.Fatalf("image provider should be filtered out: %+v", cfg.Providers)
	}
	if cfg.Models.Defaults["text"] != "vivat-api-chat/dashscope/qwen3.8-flash" || cfg.Models.Defaults["video"] != "vivat-api-seedance/volcengine/doubao-seedance-2-0-mini-260615" {
		t.Fatalf("defaults = %v", cfg.Models.Defaults)
	}
	if _, exists := cfg.Models.Defaults["image"]; exists {
		t.Fatalf("unexpected image default: %v", cfg.Models.Defaults)
	}
}

func TestConnectBrowserApprovalCreatesKeyAndImportsModels(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	secret := "sk-vm-created0000000000000000000000000001"
	gw := newMockGateway(t, []string{"dashscope/qwen3.8-flash", "volcengine/doubao-seedream-5-0-flash-260915"}, secret)

	code, out, errOut := runCLI(t, "connect", "vivat-api", "--no-browser", "--base-url", gw.server.URL, "--all", "--json")
	if code != ExitOK {
		t.Fatalf("connect exit=%d out=%s err=%s", code, out, errOut)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("json output: %v (%s)", err, out)
	}
	account, _ := payload["account"].(map[string]any)
	if account == nil || account["email"] != "new@test.com" || account["creditsMicros"].(float64) != 2500000 {
		t.Fatalf("account = %v", account)
	}
	for _, want := range [][2]string{{"POST", "/api/device/code"}, {"POST", "/api/device/token"}, {"GET", "/v1/models"}} {
		if !gw.sawCall(want[0], want[1]) {
			t.Fatalf("gateway did not receive %s %s (calls=%v)", want[0], want[1], gw.calls)
		}
	}
	if gw.devicePolls < 2 {
		t.Fatalf("expected pending then approved polls, got %d", gw.devicePolls)
	}
	if gw.clientName != "vivat-cli" {
		t.Fatalf("device clientName = %q", gw.clientName)
	}
	if gw.lastAuth != "Bearer "+secret {
		t.Fatalf("verify used authorization %q", gw.lastAuth)
	}
	if !strings.Contains(errOut, gw.server.URL+"/device?code=ABCD-EFGH") || !strings.Contains(errOut, "ABCD-EFGH") {
		t.Fatalf("progress does not show the approval link/code: %s", errOut)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Providers["vivat-api-chat"].APIKey != secret {
		t.Fatalf("chat key = %q", cfg.Providers["vivat-api-chat"].APIKey)
	}
	if len(cfg.Providers) != 2 {
		t.Fatalf("providers = %+v", cfg.Providers)
	}
}

func TestConnectBrowserApprovalDenied(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	gw := newMockGateway(t, []string{"dashscope/qwen3.8-flash"}, "sk-vm-created0000000000000000000000000002")
	gw.deviceFinal = "denied"

	code, _, errOut := runCLI(t, "connect", "vivat-api", "--no-browser", "--base-url", gw.server.URL, "--all", "--json")
	if code == ExitOK {
		t.Fatal("expected failure when approval is denied")
	}
	if !strings.Contains(errOut, "denied") {
		t.Fatalf("stderr = %s", errOut)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Providers) != 0 {
		t.Fatalf("config should stay empty: %+v", cfg.Providers)
	}
}

func TestConnectRejectsBadKey(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	gw := newMockGateway(t, []string{"dashscope/qwen3.8-flash"}, "sk-vm-otherkey0000000000000000000000001")

	code, _, errOut := runCLI(t, "connect", "vivat-api", "--key", "sk-vm-wrong", "--base-url", gw.server.URL, "--all")
	if code == ExitOK {
		t.Fatalf("expected failure for bad key")
	}
	if !strings.Contains(errOut, "Invalid API key") {
		t.Fatalf("stderr = %s", errOut)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Providers) != 0 {
		t.Fatalf("config should stay empty: %+v", cfg.Providers)
	}
}

func TestConnectSnapshotsOnlinePricesAndRefresh(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	gw := newMockGateway(t, []string{"dashscope/qwen3.8-flash"}, "sk-vm-snapshotkey0000000000000000000001")
	gw.catalogInputPrice = 2_000_000

	code, _, errOut := runCLI(t, "connect", "vivat-api", "--key", "sk-vm-snapshotkey0000000000000000000001", "--base-url", gw.server.URL, "--all", "--json")
	if code != ExitOK {
		t.Fatalf("connect exit=%d err=%s", code, errOut)
	}
	inputPrice := func() float64 {
		ix := pricing.Load(config.Home())
		views := ix.FindEntries("vivat-api-chat/dashscope/qwen3.8-flash")
		if len(views) != 1 || len(views[0].Entry.Tiers) == 0 || views[0].Entry.Tiers[0].InputPerMillion == nil {
			t.Fatalf("vivat-api price entry missing: %+v", views)
		}
		return *views[0].Entry.Tiers[0].InputPerMillion
	}
	if got := inputPrice(); got != 2 {
		t.Fatalf("snapshot input price = %v, want 2 USD/1M", got)
	}

	// Changing the online catalog must not alter the local snapshot until refresh.
	gw.mu.Lock()
	gw.catalogInputPrice = 4_000_000
	gw.mu.Unlock()
	if got := inputPrice(); got != 2 {
		t.Fatalf("online change altered snapshot: %v", got)
	}
	code, out, errOut := runCLI(t, "price", "refresh", "vivat-api", "--base-url", gw.server.URL, "--json")
	if code != ExitOK {
		t.Fatalf("refresh exit=%d out=%s err=%s", code, out, errOut)
	}
	if got := inputPrice(); got != 4 {
		t.Fatalf("refreshed input price = %v, want 4 USD/1M", got)
	}
}
