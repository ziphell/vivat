package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMotionCLIScaffoldValidateInstallListRemove(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	var out, errb bytes.Buffer
	src := filepath.Join(t.TempDir(), "acme-card")

	code := run([]string{"motion", "scaffold", "acme/card", "--out", src, "--json"}, &out, &errb)
	if code != ExitOK || !strings.Contains(out.String(), `"ok": true`) || !strings.Contains(out.String(), `"acme/card"`) {
		t.Fatalf("scaffold code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	for _, file := range []string{"component.json", "component.js"} {
		if _, err := os.Stat(filepath.Join(src, file)); err != nil {
			t.Fatalf("scaffold missing %s: %v", file, err)
		}
	}

	out.Reset()
	errb.Reset()
	code = run([]string{"motion", "validate", src, "--json"}, &out, &errb)
	if code != ExitOK || !strings.Contains(out.String(), `"ok": true`) {
		t.Fatalf("validate code=%d out=%s err=%s", code, out.String(), errb.String())
	}

	// forbidden API is rejected with a clear issue
	codePath := filepath.Join(src, "component.js")
	orig, _ := os.ReadFile(codePath)
	if err := os.WriteFile(codePath, append(orig, []byte("\nconst bad = Math.random()\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	code = run([]string{"motion", "validate", src, "--json"}, &out, &errb)
	if code != ExitError || !strings.Contains(out.String(), "forbidden-api") {
		t.Fatalf("validate bad code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	if err := os.WriteFile(codePath, orig, 0o644); err != nil {
		t.Fatal(err)
	}

	// install → list → show
	out.Reset()
	errb.Reset()
	code = run([]string{"motion", "install", src, "--json"}, &out, &errb)
	if code != ExitOK || !strings.Contains(out.String(), `"id": "acme/card"`) {
		t.Fatalf("install code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	out.Reset()
	errb.Reset()
	code = run([]string{"motion", "list", "--json"}, &out, &errb)
	if code != ExitOK || !strings.Contains(out.String(), `"id": "acme/card"`) || !strings.Contains(out.String(), `"source": "global"`) || !strings.Contains(out.String(), `builtin/title-rise`) {
		t.Fatalf("list code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	out.Reset()
	errb.Reset()
	code = run([]string{"motion", "show", "acme/card", "--json"}, &out, &errb)
	if code != ExitOK || !strings.Contains(out.String(), `"source": "global"`) {
		t.Fatalf("show code=%d out=%s err=%s", code, out.String(), errb.String())
	}

	// pack + validate zip
	zipPath := filepath.Join(t.TempDir(), "card.zip")
	out.Reset()
	errb.Reset()
	code = run([]string{"motion", "pack", src, "--out", zipPath, "--json"}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("pack code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	out.Reset()
	errb.Reset()
	code = run([]string{"motion", "validate", zipPath, "--json"}, &out, &errb)
	if code != ExitOK || !strings.Contains(out.String(), `"acme/card"`) {
		t.Fatalf("validate zip code=%d out=%s err=%s", code, out.String(), errb.String())
	}

	// remove
	out.Reset()
	errb.Reset()
	code = run([]string{"motion", "remove", "acme/card", "--json"}, &out, &errb)
	if code != ExitOK || !strings.Contains(out.String(), `"ok": true`) {
		t.Fatalf("remove code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	out.Reset()
	errb.Reset()
	code = run([]string{"motion", "dir"}, &out, &errb)
	if code != ExitOK || strings.TrimSpace(out.String()) != filepath.Join(home, "motion") {
		t.Fatalf("motion dir code=%d out=%q err=%s", code, out.String(), errb.String())
	}

	// authoring guide + builtin source are available to agents
	out.Reset()
	errb.Reset()
	code = run([]string{"motion", "guide"}, &out, &errb)
	if code != ExitOK || !strings.Contains(out.String(), "window.TimelineMotion.define") || !strings.Contains(out.String(), "Forbidden") || !strings.Contains(out.String(), "host.canvas") {
		t.Fatalf("motion guide code=%d len=%d err=%s", code, out.Len(), errb.String())
	}
	out.Reset()
	errb.Reset()
	code = run([]string{"motion", "show", "builtin/bar-chart", "--source", "--json"}, &out, &errb)
	if code != ExitOK || !strings.Contains(out.String(), `"code"`) || !strings.Contains(out.String(), "TimelineMotion.define") {
		t.Fatalf("motion show --source code=%d out=%s err=%s", code, out.String(), errb.String())
	}
}
