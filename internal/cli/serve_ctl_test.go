package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestServeStatusNotRunningJSON(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_CONTAINER", "")
	var out, errb bytes.Buffer
	if code := run([]string{"serve", "--status", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("serve --status = %d %s", code, errb.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("status json: %v\n%s", err, out.String())
	}
	if payload["ok"] != true || payload["running"] != false {
		t.Fatalf("status payload = %+v", payload)
	}
}

func TestServeBackgroundAndStopRefusedInContainer(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_CONTAINER", "1")
	for _, args := range [][]string{{"serve", "--background"}, {"serve", "--stop"}} {
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		if code == ExitOK || !strings.Contains(errb.String(), "disabled inside a container") {
			t.Fatalf("%v in container: code=%d err=%s", args, code, errb.String())
		}
	}
	// --status stays allowed in a container (read-only).
	var out, errb bytes.Buffer
	if code := run([]string{"serve", "--status", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("status in container = %d %s", code, errb.String())
	}
}
