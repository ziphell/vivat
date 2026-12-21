package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestPluginInitValidatePackAddAndUse(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	work := t.TempDir()
	src := filepath.Join(work, "demo-plugin")

	code, out, errOut := runCLI(t, "plugin", "init", "demo-plugin", "--dir", src, "--name", "Demo Plugin", "--json")
	if code != ExitOK {
		t.Fatalf("init exit = %d, stderr = %s", code, errOut)
	}
	var initPayload map[string]any
	if err := json.Unmarshal([]byte(out), &initPayload); err != nil || initPayload["format"] != "vivat.cli-plugin-init@1" {
		t.Fatalf("init payload = %s (%v)", out, err)
	}

	code, out, errOut = runCLI(t, "plugin", "validate", src, "--json")
	if code != ExitOK {
		t.Fatalf("validate exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, `"ok": true`) || !strings.Contains(out, "demo-plugin") {
		t.Fatalf("validate payload = %s", out)
	}

	pkgPath := filepath.Join(work, "demo-plugin.yingce-plugin")
	code, out, errOut = runCLI(t, "plugin", "pack", src, "--out", pkgPath, "--json")
	if code != ExitOK {
		t.Fatalf("pack exit = %d, stderr = %s", code, errOut)
	}
	if _, err := os.Stat(pkgPath); err != nil {
		t.Fatalf("package missing: %v", err)
	}

	code, out, errOut = runCLI(t, "plugin", "add", pkgPath, "--json")
	if code != ExitOK {
		t.Fatalf("add exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, `"id": "demo-plugin"`) {
		t.Fatalf("add payload = %s", out)
	}

	code, out, errOut = runCLI(t, "plugin", "list", "--json")
	if code != ExitOK || !strings.Contains(out, "demo-plugin") {
		t.Fatalf("list exit = %d out = %s stderr = %s", code, out, errOut)
	}

	code, out, errOut = runCLI(t, "protocol", "list", "--json")
	if code != ExitOK {
		t.Fatalf("protocol list exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, `"id": "demo-plugin"`) || !strings.Contains(out, `"source": "plugin"`) {
		t.Fatalf("protocol list missing runtime plugin: %s", out)
	}

	code, out, errOut = runCLI(t, "protocol", "show", "demo-plugin", "--json")
	if code != ExitOK || !strings.Contains(out, `"source": "plugin"`) {
		t.Fatalf("protocol show exit = %d out = %s stderr = %s", code, out, errOut)
	}

	code, out, errOut = runCLI(t, "provider", "add", "demo", "--protocol", "demo-plugin", "--key", "sk-test", "--model", "volcengine/demo-model", "--json")
	if code != ExitOK {
		t.Fatalf("provider add exit = %d out = %s stderr = %s", code, out, errOut)
	}

	code, out, errOut = runCLI(t, "gen", "text", "--provider", "demo", "--model", "volcengine/demo-model", "--prompt", "hi", "--dry-run", "--json")
	if code != ExitOK {
		t.Fatalf("gen dry-run exit = %d out = %s stderr = %s", code, out, errOut)
	}
	if !strings.Contains(out, "https://api.example.com/v1/chat/completions") || !strings.Contains(out, "volcengine/demo-model") {
		t.Fatalf("gen plan = %s", out)
	}

	code, _, errOut = runCLI(t, "plugin", "remove", "demo-plugin", "--json")
	if code != ExitOK {
		t.Fatalf("remove exit = %d, stderr = %s", code, errOut)
	}
	code, out, errOut = runCLI(t, "protocol", "list", "--json")
	if code != ExitOK {
		t.Fatalf("protocol list after remove exit = %d, stderr = %s", code, errOut)
	}
	if strings.Contains(out, `"id": "demo-plugin"`) {
		t.Fatalf("demo-plugin still listed after remove: %s", out)
	}
}

func TestPluginValidateRejectsInvalidManifest(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte(`{"apiVersion":"yingce.plugin/v2","id":"bad","name":"Bad","version":"1.0.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runCLI(t, "plugin", "validate", path, "--json")
	if code == ExitOK {
		t.Fatalf("expected failure, output = %s", out)
	}
	if !strings.Contains(out, `"ok": false`) {
		t.Fatalf("validate error payload = %s", out)
	}
}
