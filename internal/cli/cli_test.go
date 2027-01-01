package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/materialize"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

func TestVersionJSON(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"version", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	if payload["format"] != "vivat.cli-version@1" {
		t.Fatalf("format = %v", payload["format"])
	}
	if v, _ := payload["version"].(string); v == "" {
		t.Fatal("version is empty")
	}
}

func TestProtocolListJSON(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var out, errb bytes.Buffer
	if code := run([]string{"protocol", "list", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	var payload struct {
		Format    string         `json:"format"`
		Count     int            `json:"count"`
		Providers int            `json:"providers"`
		Failures  int            `json:"failures"`
		Protocols []protocolItem `json:"protocols"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if payload.Format != "vivat.cli-protocol-list@1" {
		t.Fatalf("format = %q", payload.Format)
	}
	if payload.Failures != 0 {
		t.Fatalf("failures = %d", payload.Failures)
	}
	if payload.Count < 100 || payload.Providers < 100 {
		t.Fatalf("count = %d, providers = %d", payload.Count, payload.Providers)
	}
	for _, p := range payload.Protocols {
		if p.Status != "ok" {
			t.Fatalf("protocol %s failed: %s", p.ID, p.Error)
		}
	}
}

func TestProtocolListFilters(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	type payload struct {
		Count           int                    `json:"count"`
		Providers       int                    `json:"providers"`
		Protocols       []protocolItem         `json:"protocols"`
		ProviderDetails []protocolProviderItem `json:"providerDetails"`
	}
	list := func(args ...string) payload {
		t.Helper()
		var out, errb bytes.Buffer
		if code := run(append([]string{"protocol", "list", "--json"}, args...), &out, &errb); code != ExitOK {
			t.Fatalf("protocol list %v exit = %d, stderr = %s", args, code, errb.String())
		}
		var p payload
		if err := json.Unmarshal(out.Bytes(), &p); err != nil {
			t.Fatalf("protocol list %v invalid json: %v", args, err)
		}
		return p
	}
	all := list()
	if all.Count < 100 {
		t.Fatalf("baseline count = %d", all.Count)
	}
	video := list("--capability", "video")
	if video.Count == 0 || video.Count >= all.Count {
		t.Fatalf("video count = %d (all %d)", video.Count, all.Count)
	}
	for _, p := range video.Protocols {
		if !protocolMatchPatterns([]string{"video"}, p.Capabilities...) {
			t.Fatalf("%s lacks video capability: %v", p.ID, p.Capabilities)
		}
	}
	metaso := list("--search", "metaso")
	if metaso.Count == 0 {
		t.Fatal("search metaso returned nothing")
	}
	foundMetaso := false
	for _, p := range metaso.Protocols {
		if p.ID == "metaso-h3" {
			foundMetaso = true
		}
	}
	if !foundMetaso {
		t.Fatalf("search metaso missing metaso-h3: %+v", metaso.Protocols)
	}
	byProvider := list("--search", "metaso", "--capability", "image", "--by-provider")
	if byProvider.Count != 1 || len(byProvider.ProviderDetails) != 1 || byProvider.ProviderDetails[0].ID != "metaso-h3-image" {
		t.Fatalf("metaso image by-provider = %+v", byProvider)
	}
	if byProvider.Providers != 1 || len(byProvider.Protocols) != 1 || len(byProvider.Protocols[0].ProviderDetails) != 1 {
		t.Fatalf("metaso image by-provider counts = %+v", byProvider)
	}
	img := list("--provider", "metaso-h3-image")
	if img.Count != 1 || img.Protocols[0].ID != "metaso-h3" {
		t.Fatalf("provider filter = %+v", img)
	}
	processing := list("--kind", "processing", "--by-provider")
	if processing.Count == 0 {
		t.Fatal("processing filter returned nothing")
	}
	for _, pd := range processing.ProviderDetails {
		if pd.Kind != "processing" {
			t.Fatalf("provider %s kind = %q", pd.ID, pd.Kind)
		}
	}
	publicURL := list("--requires-public-url", "--by-provider")
	if publicURL.Count == 0 {
		t.Fatal("requires-public-url filter returned nothing")
	}
	for _, pd := range publicURL.ProviderDetails {
		if !pd.RequiresPublicURL {
			t.Fatalf("provider %s does not require public URL", pd.ID)
		}
	}
	var out, errb bytes.Buffer
	if code := run([]string{"protocol", "list", "--search", "metaso", "--by-provider"}, &out, &errb); code != ExitOK {
		t.Fatalf("text by-provider exit = %d stderr=%s", code, errb.String())
	}
	if !strings.Contains(out.String(), "metaso-h3-image") || !strings.Contains(out.String(), "metaso-h3") {
		t.Fatalf("metaso by-provider output = %s", out.String())
	}
	errb.Reset()
	if code := run([]string{"protocol", "list", "--capability", "bogus"}, &out, &errb); code != ExitUsage {
		t.Fatalf("bad capability exit = %d, want %d", code, ExitUsage)
	}
}

func TestProtocolShowJSON(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var out, errb bytes.Buffer
	if code := run([]string{"protocol", "show", "wenew-h3-video", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "vivat.cli-protocol-show@1") {
		t.Fatalf("unexpected output: %s", out.String())
	}
	if !strings.Contains(out.String(), "wenew-h3-video") {
		t.Fatalf("provider missing: %s", out.String())
	}
}

func TestProtocolShowUnknown(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"protocol", "show", "no-such-protocol"}, &out, &errb); code != ExitError {
		t.Fatalf("exit = %d, want %d", code, ExitError)
	}
}

func TestDoctorJSON(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("CANVAS_PROVIDER_CATALOG_URL", "")
	var out, errb bytes.Buffer
	if code := run([]string{"doctor", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s\n%s", code, errb.String(), out.String())
	}
	var payload struct {
		Format string        `json:"format"`
		OK     bool          `json:"ok"`
		Checks []doctorCheck `json:"checks"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	if payload.Format != "vivat.cli-doctor@1" || !payload.OK {
		t.Fatalf("payload = %+v", payload)
	}
	seen := map[string]string{}
	for _, c := range payload.Checks {
		seen[c.Name] = c.Status
	}
	for _, name := range []string{"version", "home", "config", "manifests", "catalog"} {
		if seen[name] == "" {
			t.Fatalf("missing check %q; got %v", name, seen)
		}
		if seen[name] == "fail" {
			t.Fatalf("check %q failed: %+v", name, payload.Checks)
		}
	}
}

func TestUnknownCommand(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"nope"}, &out, &errb); code != ExitUsage {
		t.Fatalf("exit = %d, want %d", code, ExitUsage)
	}
}

func TestCLIGenerationFlow(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	png := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}
	png = append(png, []byte("fake-cli-image")...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/generations":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"url":"http://` + r.Host + `/files/out.png"}]}`))
		case "/files/out.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	runCli := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		return code, out.String(), errb.String()
	}

	if code, _, errOut := runCli("provider", "add", "fake", "--protocol", "agnes-image", "--key", "k", "--base-url", srv.URL, "--model", "agnes-image", "--json"); code != ExitOK {
		t.Fatalf("provider add: exit %d: %s", code, errOut)
	}
	if code, out, errOut := runCli("provider", "list", "--json"); code != ExitOK || !strings.Contains(out, "fake") {
		t.Fatalf("provider list: exit %d out=%s err=%s", code, out, errOut)
	}
	if code, out, _ := runCli("models", "list", "--json"); code != ExitOK || !strings.Contains(out, `"fake://agnes-image"`) {
		t.Fatalf("models list: exit %d out=%s", code, out)
	}
	code, out, errOut := runCli("gen", "image", "--provider", "fake", "--model", "agnes-image", "--prompt", "hi", "--json")
	if code != ExitOK {
		t.Fatalf("gen: exit %d: %s\n%s", code, errOut, out)
	}
	var genPayload struct {
		Format string `json:"format"`
		Status string `json:"status"`
		Assets []struct {
			ID        string `json:"id"`
			MediaType string `json:"mediaType"`
			Mime      string `json:"mime"`
		} `json:"assets"`
		Job struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"job"`
	}
	if err := json.Unmarshal([]byte(out), &genPayload); err != nil {
		t.Fatalf("bad gen json: %v\n%s", err, out)
	}
	if genPayload.Format != "vivat.cli-gen@1" || genPayload.Status != "succeeded" || len(genPayload.Assets) != 1 {
		t.Fatalf("gen payload = %+v", genPayload)
	}
	assetID := genPayload.Assets[0].ID
	if genPayload.Assets[0].Mime != "image/png" || genPayload.Job.Status != "succeeded" {
		t.Fatalf("asset/job = %+v %+v", genPayload.Assets[0], genPayload.Job)
	}
	outFile := filepath.Join(t.TempDir(), "out.png")
	if code, _, errOut := runCli("asset", "get", assetID, "--out", outFile, "--json"); code != ExitOK {
		t.Fatalf("asset get: exit %d: %s", code, errOut)
	}
	data, err := os.ReadFile(outFile)
	if err != nil || string(data) != string(png) {
		t.Fatalf("downloaded asset mismatch: %v", err)
	}
	if code, out, _ := runCli("task", "list", "--json"); code != ExitOK || !strings.Contains(out, genPayload.Job.ID) {
		t.Fatalf("task list: exit %d out=%s", code, out)
	}
	if code, out, _ := runCli("asset", "list", "--json"); code != ExitOK || !strings.Contains(out, assetID) {
		t.Fatalf("asset list: exit %d out=%s", code, out)
	}
}

func TestProviderConfigFlow(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("FAKE_KEY_ENV", "secret-from-env")
	runCli := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		return code, out.String(), errb.String()
	}
	code, out, errOut := runCli("provider", "add", "fake", "--protocol", "agnes-image", "--key-env", "FAKE_KEY_ENV", "--model", "agnes-image", "--json")
	if code != ExitOK {
		t.Fatalf("provider add --key-env: exit %d: %s", code, errOut)
	}
	if strings.Contains(out, "secret-from-env") {
		t.Fatalf("api key leaked in output: %s", out)
	}
	// add a model without re-supplying the key
	code, out, errOut = runCli("provider", "add", "fake", "--add-model", "agnes-image-2", "--json")
	if code != ExitOK {
		t.Fatalf("provider add --add-model: exit %d: %s", code, errOut)
	}
	var payload struct {
		Provider struct {
			Models []string `json:"models"`
			APIKey string   `json:"apiKey"`
		} `json:"provider"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("bad add json: %v\n%s", err, out)
	}
	if len(payload.Provider.Models) != 2 || payload.Provider.Models[1] != "agnes-image-2" {
		t.Fatalf("models = %v", payload.Provider.Models)
	}
	if payload.Provider.APIKey != "<redacted>" || strings.Contains(out, "secret-from-env") {
		t.Fatalf("apiKey not redacted: %s", out)
	}
	if code, out, errOut = runCli("provider", "test", "fake", "--json"); code != ExitOK || !strings.Contains(out, `"ok": true`) {
		t.Fatalf("provider test: exit %d out=%s err=%s", code, out, errOut)
	}
	if code, out, _ = runCli("config", "show", "--json"); code != ExitOK || strings.Contains(out, "secret-from-env") || !strings.Contains(out, "<redacted>") {
		t.Fatalf("config show: exit %d out=%s", code, out)
	}
}

func TestLocalProviderModelSwitches(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	runCli := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		return code, out.String(), errb.String()
	}
	if code, _, errOut := runCli("provider", "add", "fake", "--protocol", "agnes-image", "--key", "k", "--model", "model-a", "--model", "model-b", "--json"); code != ExitOK {
		t.Fatalf("provider add: exit %d: %s", code, errOut)
	}
	if code, out, errOut := runCli("models", "disable", "fake://model-a", "--json"); code != ExitOK || !strings.Contains(out, `"disabled": true`) {
		t.Fatalf("models disable: exit %d out=%s err=%s", code, out, errOut)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Providers["fake"].ModelDisabled("model-a") {
		t.Fatalf("disabledModels = %v", cfg.Providers["fake"].DisabledModels)
	}
	code, out, _ := runCli("models", "list", "--json")
	if code != ExitOK || strings.Contains(out, "model-a") || !strings.Contains(out, "model-b") {
		t.Fatalf("models list default: exit %d out=%s", code, out)
	}
	code, out, _ = runCli("models", "list", "--all", "--json")
	if code != ExitOK || !strings.Contains(out, `"id": "fake://model-a"`) || !strings.Contains(out, `"disabled": true`) {
		t.Fatalf("models list --all: exit %d out=%s", code, out)
	}
	code, out, errOut := runCli("gen", "image", "--provider", "fake", "--model", "model-a", "--prompt", "hi", "--dry-run", "--json")
	if code == ExitOK || !strings.Contains(out+errOut, "disabled") {
		t.Fatalf("disabled model gen: exit %d out=%s err=%s", code, out, errOut)
	}
	if code, out, errOut = runCli("provider", "disable", "fake", "--json"); code != ExitOK || !strings.Contains(out, `"disabled": true`) {
		t.Fatalf("provider disable: exit %d out=%s err=%s", code, out, errOut)
	}
	code, out, _ = runCli("models", "list", "--json")
	if code != ExitOK || strings.Contains(out, "fake://") {
		t.Fatalf("models list with disabled provider: exit %d out=%s", code, out)
	}
	code, out, _ = runCli("models", "list", "--all", "--json")
	if code != ExitOK || !strings.Contains(out, `"id": "fake://model-b"`) || !strings.Contains(out, `"disabled": true`) {
		t.Fatalf("models list --all with disabled provider: exit %d out=%s", code, out)
	}
	code, out, errOut = runCli("gen", "image", "--provider", "fake", "--model", "model-b", "--prompt", "hi", "--dry-run", "--json")
	if code == ExitOK || !strings.Contains(out+errOut, "provider \"fake\" is disabled") {
		t.Fatalf("disabled provider gen: exit %d out=%s err=%s", code, out, errOut)
	}
	if code, out, errOut = runCli("provider", "show", "fake"); code != ExitOK || !strings.Contains(out, "disabled:  true") || !strings.Contains(out, "disabledModels: model-a") {
		t.Fatalf("provider show: exit %d out=%s err=%s", code, out, errOut)
	}
	if code, out, errOut = runCli("provider", "enable", "fake", "--json"); code != ExitOK || !strings.Contains(out, `"disabled": false`) {
		t.Fatalf("provider enable: exit %d out=%s err=%s", code, out, errOut)
	}
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Providers["fake"].Disabled || !cfg.Providers["fake"].ModelDisabled("model-a") {
		t.Fatalf("provider enable should keep model switch: %+v", cfg.Providers["fake"])
	}
	if code, out, errOut = runCli("models", "enable", "fake", "model-a", "--json"); code != ExitOK || !strings.Contains(out, `"disabled": false`) {
		t.Fatalf("models enable: exit %d out=%s err=%s", code, out, errOut)
	}
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Providers["fake"].ModelDisabled("model-a") {
		t.Fatalf("model-a still disabled: %+v", cfg.Providers["fake"])
	}
	if code, _, _ := runCli("models", "disable", "fake://nope"); code == ExitOK {
		t.Fatal("disabling unknown model should fail")
	}
}

func TestToolsAndMCPConfig(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	runCli := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		return code, out.String(), errb.String()
	}
	code, out, errOut := runCli("tools", "ls", "--json")
	if code != ExitOK {
		t.Fatalf("tools ls: exit %d: %s", code, errOut)
	}
	var payload struct {
		Format  string   `json:"format"`
		Packs   []string `json:"packs"`
		Enabled int      `json:"enabled"`
		Tools   []struct {
			Name    string `json:"name"`
			Enabled bool   `json:"enabled"`
		} `json:"tools"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("bad tools json: %v\n%s", err, out)
	}
	wantCore, wantAll := 14, 16 // + vivat_project/vivat_video/vivat_ocr/vivat_story/vivat_editing; + config/doctor in all
	if toolbox.DetectCapabilities().Browser {
		wantCore, wantAll = 15, 17 // vivat_timeline joins core and all when a browser is present
	}
	if payload.Format != "vivat.cli-tools@1" || payload.Enabled != wantCore {
		t.Fatalf("mcp default should expose core (%d): %+v", wantCore, payload)
	}
	if code, out, _ := runCli("tools", "ls", "--platform", "cli", "--json"); code != ExitOK || !strings.Contains(out, fmt.Sprintf(`"enabled": %d`, wantAll)) {
		t.Fatalf("cli platform should expose all %d: %s", wantAll, out)
	}
	if code, out, _ := runCli("tools", "packs", "--json"); code != ExitOK || !strings.Contains(out, "image-studio") || !strings.Contains(out, "vivat_generate") {
		t.Fatalf("tools packs: %s", out)
	}
	if code, out, _ := runCli("tools", "size", "--json"); code != ExitOK || !strings.Contains(out, `"allBytes"`) {
		t.Fatalf("tools size: %s", out)
	}
	if code, out, _ := runCli("mcp", "--list-tools"); code != ExitOK || !strings.Contains(out, "vivat_generate") || strings.Contains(out, "vivat_doctor") {
		t.Fatalf("mcp --list-tools (core): %q", out)
	}
	if code, out, _ := runCli("mcp", "--pack", "all", "--list-tools"); code != ExitOK || !strings.Contains(out, "vivat_doctor") {
		t.Fatalf("mcp --pack all --list-tools: %q", out)
	}
	code, out, errOut = runCli("mcp", "--print-config", "claude")
	if code != ExitOK || !strings.Contains(out, "mcpServers") || !strings.Contains(out, "vivat") {
		t.Fatalf("mcp --print-config claude: exit %d out=%s err=%s", code, out, errOut)
	}
	if code, out, _ := runCli("mcp", "--print-config", "codex"); code != ExitOK || !strings.Contains(out, "[mcp_servers.vivat]") {
		t.Fatalf("mcp --print-config codex: %s", out)
	}
}

func TestConfigGetSetPathAndStatus(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	runCli := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		return code, out.String(), errb.String()
	}
	if code, out, _ := runCli("config", "path"); code != ExitOK || !strings.Contains(out, "config.json") {
		t.Fatalf("config path: %d %q", code, out)
	}
	if code, _, errOut := runCli("config", "set", "tools.allowConfig", "true"); code != ExitOK {
		t.Fatalf("config set allowConfig: %d %s", code, errOut)
	}
	if code, out, _ := runCli("config", "get", "tools.allowConfig", "--json"); code != ExitOK || !strings.Contains(out, `"value": true`) {
		t.Fatalf("config get allowConfig: %d %q", code, out)
	}
	if code, _, errOut := runCli("config", "set", "models.defaults.image", "fake://agnes-image"); code != ExitOK {
		t.Fatalf("config set nested: %d %s", code, errOut)
	}
	if code, out, _ := runCli("config", "get", "models.defaults.image"); code != ExitOK || !strings.Contains(out, "fake://agnes-image") {
		t.Fatalf("config get nested: %d %q", code, out)
	}
	if code, _, _ := runCli("config", "set", "tools.noSuchField", "1"); code != ExitUsage {
		t.Fatalf("unknown config key should be rejected, got %d", code)
	}
	if code, _, errOut := runCli("config", "set", "providers.fake.protocol", "agnes-image"); code != ExitOK {
		t.Fatalf("config set provider: %d %s", code, errOut)
	}
	if code, out, _ := runCli("config", "get", "providers.fake.protocol"); code != ExitOK || !strings.Contains(out, "agnes-image") {
		t.Fatalf("config get provider: %d %q", code, out)
	}
	code, out, _ := runCli("status", "--json")
	if code != ExitOK {
		t.Fatalf("status: %d", code)
	}
	var payload struct {
		Format    string `json:"format"`
		Providers int    `json:"providers"`
		Models    int    `json:"models"`
		MTools    int    `json:"mcpTools"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("bad status json: %v %s", err, out)
	}
	wantMTools := 14
	if toolbox.DetectCapabilities().Browser {
		wantMTools = 15
	}
	if payload.Format != "vivat.cli-status@1" || payload.Providers != 1 || payload.MTools != wantMTools {
		t.Fatalf("status payload = %+v (want %d MCP tools)", payload, wantMTools)
	}
}

func TestInitNonInteractive(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	runCli := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		return code, out.String(), errb.String()
	}
	code, out, errOut := runCli("init", "--non-interactive", "--provider-id", "fake", "--protocol", "agnes-image", "--key", "k", "--model", "agnes-image", "--json")
	if code != ExitOK {
		t.Fatalf("init: exit %d: %s %s", code, out, errOut)
	}
	code, out, _ = runCli("models", "list", "--json")
	if code != ExitOK || !strings.Contains(out, "fake://agnes-image") {
		t.Fatalf("models after init: %d %s", code, out)
	}
	// bare init with no flags creates config and succeeds
	t.Setenv("VIVAT_HOME", t.TempDir())
	if code, _, errOut := runCli("init", "--non-interactive", "--json"); code != ExitOK {
		t.Fatalf("bare init: %d %s", code, errOut)
	}
}

func TestSkillPrintAndInstall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("VIVAT_HOME", t.TempDir())
	runCli := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		return code, out.String(), errb.String()
	}
	code, out, _ := runCli("skill", "print")
	if code != ExitOK || !strings.Contains(out, "name: vivat") || !strings.Contains(out, "vivat gen image") {
		t.Fatalf("skill print: %d %q", code, out)
	}
	if code, _, errOut := runCli("skill", "install", "--agent", "claude", "--json"); code != ExitOK {
		t.Fatalf("skill install: %d %s", code, errOut)
	}
	path := filepath.Join(home, ".claude", "skills", "vivat", "SKILL.md")
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "name: vivat") {
		t.Fatalf("skill file missing: %v", err)
	}
}

func TestMCPInstall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("VIVAT_HOME", t.TempDir())
	runCli := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		return code, out.String(), errb.String()
	}
	code, out, errOut := runCli("mcp", "--install", "claude,cursor,codex", "--json")
	if code != ExitOK || !strings.Contains(out, `"format": "vivat.cli-mcp-install@1"`) {
		t.Fatalf("mcp install: %d %s %s", code, out, errOut)
	}
	claudeCfg := filepath.Join(home, ".claude.json")
	data, err := os.ReadFile(claudeCfg)
	if err != nil || !strings.Contains(string(data), `"vivat"`) || !strings.Contains(string(data), `"mcpServers"`) {
		t.Fatalf("claude config: %v %s", err, string(data))
	}
	if _, err := os.Stat(filepath.Join(home, ".cursor", "mcp.json")); err != nil {
		t.Fatalf("cursor config missing: %v", err)
	}
	codexPath := filepath.Join(home, ".codex", "config.toml")
	toml, err := os.ReadFile(codexPath)
	if err != nil || !strings.Contains(string(toml), "[mcp_servers.vivat]") {
		t.Fatalf("codex config: %v %s", err, string(toml))
	}
	// idempotent: a second install keeps exactly one section
	if code, _, _ := runCli("mcp", "--install", "codex"); code != ExitOK {
		t.Fatalf("second codex install failed")
	}
	toml2, _ := os.ReadFile(codexPath)
	if strings.Count(string(toml2), "[mcp_servers.vivat]") != 1 {
		t.Fatalf("codex section duplicated: %s", string(toml2))
	}
}

func TestBrowserStatusWithEnvOverride(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	fake := filepath.Join(t.TempDir(), "fake-browser")
	if err := os.WriteFile(fake, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VIVAT_BROWSER_BIN", fake)
	var out, errb bytes.Buffer
	if code := run([]string{"browser", "status", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("browser status: %d %s", code, errb.String())
	}
	var payload struct {
		Format string `json:"format"`
		Found  bool   `json:"found"`
		Source string `json:"source"`
		Path   string `json:"path"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("bad json: %v", err)
	}
	if payload.Format != "vivat.cli-browser@1" || !payload.Found || payload.Source != "env" || payload.Path != fake {
		t.Fatalf("payload = %+v", payload)
	}
	out.Reset()
	if code := run([]string{"browser", "path"}, &out, &errb); code != ExitOK || strings.TrimSpace(out.String()) != fake {
		t.Fatalf("browser path: %d %q", code, out.String())
	}
}

func TestTimelineCreateApplyAndState(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)

	var out, errb bytes.Buffer
	if code := run([]string{"timeline", "create", "tl", "--width", "64", "--height", "64", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("create exit = %d, stderr = %s", code, errb.String())
	}
	var created struct {
		Dir            string `json:"dir"`
		Path           string `json:"path"`
		ID             string `json:"id"`
		Name           string `json:"name"`
		CreatedProject bool   `json:"createdProject"`
	}
	if err := json.Unmarshal(out.Bytes(), &created); err != nil || created.Dir == "" || created.Path == "" || !created.CreatedProject || created.Name != "tl" {
		t.Fatalf("create payload = %s (%v)", out.String(), err)
	}
	dir := created.Dir
	src, err := os.ReadFile(created.Path)
	if err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if !strings.Contains(string(src), `<script type="text/tlml" id="timeline-source">`) {
		t.Fatalf("created source unexpected:\n%s", src)
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "apply", dir, "--ops", `[{"op":"add_clip","id":"c1","src":"shot.png","at":0,"for":2}]`, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("apply exit = %d, stderr = %s", code, errb.String())
	}
	var applied struct {
		OK       bool     `json:"ok"`
		Revision int      `json:"revision"`
		Applied  int      `json:"applied"`
		Notes    []string `json:"notes"`
	}
	if err := json.Unmarshal(out.Bytes(), &applied); err != nil {
		t.Fatalf("apply json: %v\n%s", err, out.String())
	}
	if !applied.OK || applied.Revision != 2 || applied.Applied != 1 || len(applied.Notes) != 1 {
		t.Fatalf("apply result = %+v", applied)
	}

	// revision conflict is rejected without touching the file
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "apply", dir, "--ops", `[{"op":"remove_clip","id":"c1"}]`, "--expected-revision", "1"}, &out, &errb); code != ExitError {
		t.Fatalf("conflict exit = %d, stderr = %s", code, errb.String())
	}
	if !strings.Contains(errb.String(), "revision conflict") {
		t.Fatalf("stderr = %s", errb.String())
	}

	// dry-run does not write
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "apply", dir, "--ops", `[{"op":"remove_clip","id":"c1"}]`, "--dry-run"}, &out, &errb); code != ExitOK {
		t.Fatalf("dry-run exit = %d, stderr = %s", code, errb.String())
	}
	after, _ := os.ReadFile(filepath.Join(dir, "index.tlml.html"))
	if !strings.Contains(string(after), `id="c1"`) || !strings.Contains(string(after), `revision="2"`) {
		t.Fatalf("dry-run changed the file:\n%s", after)
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "state", dir, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("state exit = %d, stderr = %s", code, errb.String())
	}
	var state struct {
		Revision int `json:"revision"`
		Clips    []struct {
			ID string `json:"id"`
		} `json:"clips"`
	}
	if err := json.Unmarshal(out.Bytes(), &state); err != nil {
		t.Fatalf("state json: %v\n%s", err, out.String())
	}
	if state.Revision != 2 || len(state.Clips) != 1 || state.Clips[0].ID != "c1" {
		t.Fatalf("state = %+v", state)
	}
}

func TestAssetAddImportsLocalFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	dir := t.TempDir()
	file := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(file, []byte("hello vivat asset"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"asset", "add", file, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("asset add exit = %d, stderr = %s", code, errb.String())
	}
	var payload struct {
		OK    bool `json:"ok"`
		Asset struct {
			ID        string `json:"id"`
			MediaType string `json:"mediaType"`
			Mime      string `json:"mime"`
			Size      int64  `json:"size"`
			Source    struct {
				Kind string `json:"kind"`
				Name string `json:"name"`
			} `json:"source"`
		} `json:"asset"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if !payload.OK || payload.Asset.MediaType != "text" || payload.Asset.Mime != "text/plain" || payload.Asset.Size != 17 {
		t.Fatalf("payload = %+v", payload)
	}
	if payload.Asset.Source.Kind != "file" || payload.Asset.Source.Name != "note.txt" {
		t.Fatalf("source = %+v", payload.Asset.Source)
	}
	// importing again dedupes to the same asset id
	out.Reset()
	errb.Reset()
	if code := run([]string{"asset", "add", file, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("second add exit = %d", code)
	}
	if !strings.Contains(out.String(), payload.Asset.ID) {
		t.Fatalf("second add id mismatch: %s", out.String())
	}
	// the file is listed
	out.Reset()
	errb.Reset()
	if code := run([]string{"asset", "list", "--json"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), payload.Asset.ID) {
		t.Fatalf("list: %d %s", code, out.String())
	}
	// a missing file is an error
	if code := run([]string{"asset", "add", filepath.Join(dir, "nope.txt")}, &out, &errb); code != ExitError {
		t.Fatalf("missing file exit = %d", code)
	}
}

func TestStorageStatusAndGCDryRun(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var out, errb bytes.Buffer
	if code := run([]string{"storage", "status", "--json"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), `"configured": false`) {
		t.Fatalf("unconfigured status: %d %s %s", code, out.String(), errb.String())
	}
	for _, kv := range [][2]string{
		{"storage.backend", "oss"},
		{"storage.oss.provider", "aliyun"},
		{"storage.oss.bucket", "b"},
		{"storage.oss.endpoint", "https://oss-cn-hangzhou.aliyuncs.com"},
		{"storage.oss.accessKeyId", "ak"},
		{"storage.oss.accessKeySecret", "sk"},
		{"storage.oss.objectTtl", "1h"},
	} {
		out.Reset()
		errb.Reset()
		if code := run([]string{"config", "set", kv[0], kv[1]}, &out, &errb); code != ExitOK {
			t.Fatalf("config set %s: %d %s %s", kv[0], code, out.String(), errb.String())
		}
	}
	// seed the materialized-object index: one expired, one fresh
	oldSha := strings.Repeat("a", 64)
	newSha := strings.Repeat("b", 64)
	cfg, cerr := config.Load()
	if cerr != nil {
		t.Fatal(cerr)
	}
	up, uerr := materialize.New(cfg)
	if uerr != nil {
		t.Fatal(uerr)
	}
	profile := up.Profile()
	index := map[string]any{"version": 2, "entries": map[string]any{
		profile + "|" + oldSha: map[string]any{"key": "vivat/viv/aa/" + oldSha + ".png", "uploadedAt": time.Now().UTC().Add(-2 * time.Hour).Format(time.RFC3339)},
		profile + "|" + newSha: map[string]any{"key": "vivat/viv/bb/" + newSha + ".png", "uploadedAt": time.Now().UTC().Add(-5 * time.Minute).Format(time.RFC3339)},
	}}
	raw, _ := json.Marshal(index)
	idxPath := filepath.Join(config.Home(), "storage", "materialized.json")
	if err := os.MkdirAll(filepath.Dir(idxPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(idxPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"storage", "status", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("status exit = %d, stderr = %s", code, errb.String())
	}
	var status struct {
		Configured bool   `json:"configured"`
		ObjectTTL  string `json:"objectTtl"`
		Objects    int    `json:"objects"`
		Expired    int    `json:"expired"`
	}
	if err := json.Unmarshal(out.Bytes(), &status); err != nil {
		t.Fatalf("status json: %v\n%s", err, out.String())
	}
	if !status.Configured || status.ObjectTTL != "1h0m0s" || status.Objects != 2 || status.Expired != 1 {
		t.Fatalf("status = %+v", status)
	}
	if strings.Contains(out.String(), `"sk"`) || strings.Contains(out.String(), "accessKeySecret") {
		t.Fatal("status leaked storage credentials")
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"storage", "gc", "--dry-run", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("gc dry-run exit = %d, stderr = %s", code, errb.String())
	}
	var gc struct {
		OK      bool     `json:"ok"`
		DryRun  bool     `json:"dryRun"`
		Expired int      `json:"expired"`
		Deleted int      `json:"deleted"`
		Removed int      `json:"removed"`
		Keys    []string `json:"keys"`
	}
	if err := json.Unmarshal(out.Bytes(), &gc); err != nil {
		t.Fatalf("gc json: %v\n%s", err, out.String())
	}
	if !gc.OK || !gc.DryRun || gc.Expired != 1 || gc.Deleted != 0 || gc.Removed != 0 || len(gc.Keys) != 1 || !strings.HasSuffix(gc.Keys[0], oldSha+".png") {
		t.Fatalf("gc dry-run = %+v", gc)
	}
	after, _ := os.ReadFile(idxPath)
	if !strings.Contains(string(after), oldSha) {
		t.Fatal("dry-run gc must not modify the index")
	}
}

func TestGenTextCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var mu sync.Mutex
	var bodies []map[string]any
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		bodies = append(bodies, body)
		auth = r.Header.Get("Authorization")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hello text","reasoning_content":"because"}}],"usage":{"total_tokens":7}}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ds": {Protocol: "deepseek-chat", APIKey: "dk", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}

	// --json: text + reasoning + stored text asset
	var out, errb bytes.Buffer
	if code := run([]string{"gen", "text", "--provider", "ds", "--model", "deepseek-chat", "--prompt", "hi", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("gen text exit = %d, stderr = %s", code, errb.String())
	}
	var payload struct {
		Format    string `json:"format"`
		Status    string `json:"status"`
		Text      string `json:"text"`
		Reasoning string `json:"reasoning"`
		Assets    []struct {
			ID        string `json:"id"`
			MediaType string `json:"mediaType"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if payload.Format != "vivat.cli-gen@1" || payload.Status != "succeeded" || payload.Text != "hello text" || payload.Reasoning != "because" {
		t.Fatalf("payload = %+v", payload)
	}
	if len(payload.Assets) != 1 || payload.Assets[0].MediaType != "text" {
		t.Fatalf("assets = %+v", payload.Assets)
	}
	mu.Lock()
	first := bodies[0]
	firstAuth := auth
	mu.Unlock()
	if firstAuth != "Bearer dk" {
		t.Fatalf("auth = %q", firstAuth)
	}
	if first["model"] != "deepseek-chat" {
		t.Fatalf("model = %v", first["model"])
	}
	msgs, _ := first["messages"].([]any)
	if len(msgs) != 1 {
		t.Fatalf("messages = %v", first["messages"])
	}
	m0, _ := msgs[0].(map[string]any)
	if m0["role"] != "user" || m0["content"] != "hi" {
		t.Fatalf("message[0] = %v", m0)
	}

	// text mode prints the answer; --system becomes a system message
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "text", "--provider", "ds", "--model", "deepseek-chat", "--prompt", "hi", "--system", "be brief"}, &out, &errb); code != ExitOK {
		t.Fatalf("gen text text-mode exit = %d, stderr = %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "hello text") || !strings.Contains(out.String(), payload.Assets[0].ID) {
		t.Fatalf("text-mode output = %q", out.String())
	}
	mu.Lock()
	second := bodies[len(bodies)-1]
	mu.Unlock()
	msgs, _ = second["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages with system = %v", second["messages"])
	}
	sys, _ := msgs[0].(map[string]any)
	if sys["role"] != "system" || sys["content"] != "be brief" {
		t.Fatalf("system message = %v", sys)
	}

	// dry-run plan works for text capability
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "text", "--provider", "ds", "--model", "deepseek-chat", "--prompt", "hi", "--dry-run", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("dry-run exit = %d, stderr = %s", code, errb.String())
	}
	if !strings.Contains(out.String(), `vivat.cli-gen-plan@1`) || !strings.Contains(out.String(), `"capability": "text"`) {
		t.Fatalf("dry-run output = %s", out.String())
	}
}
