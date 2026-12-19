package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

func TestProtocolShowJSON(t *testing.T) {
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
	if code, out, _ := runCli("models", "list", "--json"); code != ExitOK || !strings.Contains(out, `"fake/agnes-image"`) {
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
	if payload.Format != "vivat.cli-tools@1" || payload.Enabled != 4 {
		t.Fatalf("mcp default should expose core (4): %+v", payload)
	}
	if code, out, _ := runCli("tools", "ls", "--platform", "cli", "--json"); code != ExitOK || !strings.Contains(out, `"enabled": 6`) {
		t.Fatalf("cli platform should expose all 6: %s", out)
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
