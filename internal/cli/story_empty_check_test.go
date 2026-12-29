package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmptyStoryCheckCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	root := t.TempDir()
	dir := filepath.Join(root, "ep01")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "empty", "--json"); code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	code, out, errOut := runCLI(t, "story", "check", dir, "--json")
	if code != ExitError {
		t.Fatalf("empty story check exit = %d, want %d (out=%s stderr=%s)", code, ExitError, out, errOut)
	}
	var report struct {
		OK     bool `json:"ok"`
		Errors int  `json:"errors"`
		Scenes int  `json:"scenes"`
		Issues []struct {
			Severity string `json:"severity"`
			Code     string `json:"code"`
			Message  string `json:"message"`
		} `json:"issues"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("check json: %v\n%s", err, out)
	}
	if report.OK || report.Errors == 0 || report.Scenes != 0 || len(report.Issues) != 1 {
		t.Fatalf("empty story check report = %+v", report)
	}
	issue := report.Issues[0]
	if issue.Severity != "error" || issue.Code != "story_empty" || !strings.Contains(issue.Message, "add_scene") {
		t.Fatalf("empty story issue = %+v", issue)
	}
	// Text mode: FAIL + the issue line, non-zero exit.
	code, out, errOut = runCLI(t, "story", "check", dir)
	if code != ExitError || !strings.Contains(out, "FAIL") || !strings.Contains(out, "story_empty") {
		t.Fatalf("empty story check text = (%d) %s %s", code, out, errOut)
	}

	// Kernel and series check on empty documents fail the same way.
	kdir := filepath.Join(root, "ip")
	if code, _, errOut := runCLI(t, "story", "kernel", "create", kdir, "--name", "empty", "--json"); code != ExitOK {
		t.Fatalf("kernel create exit = %d stderr = %s", code, errOut)
	}
	code, out, _ = runCLI(t, "story", "kernel", "check", kdir, "--json")
	if code != ExitError || !strings.Contains(out, `"ok": false`) || !strings.Contains(out, "kernel_empty") {
		t.Fatalf("empty kernel check = (%d) %s", code, out)
	}
	sdir := filepath.Join(root, "series")
	if code, _, errOut := runCLI(t, "story", "series", "create", sdir, "--name", "empty", "--json"); code != ExitOK {
		t.Fatalf("series create exit = %d stderr = %s", code, errOut)
	}
	code, out, _ = runCLI(t, "story", "series", "check", sdir, "--json")
	if code != ExitError || !strings.Contains(out, `"ok": false`) || !strings.Contains(out, "series_empty") {
		t.Fatalf("empty series check = (%d) %s", code, out)
	}
}
