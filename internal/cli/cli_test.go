package cli

import (
	"bytes"
	"encoding/json"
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
