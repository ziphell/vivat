package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/timeline"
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

func TestServeRefusesSecondDaemon(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	t.Setenv("VIVAT_CONTAINER", "")
	// Pretend another daemon is healthy on a local httptest server.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" {
			_, _ = w.Write([]byte(`{"ok":true}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer ts.Close()
	u, _ := url.Parse(ts.URL)
	port, _ := strconv.Atoi(u.Port())
	if err := timeline.WriteServeInfo(home, timeline.ServeInfo{Addr: u.Host, Host: "127.0.0.1", Port: port, PID: 424242}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, timeline.ServeTokenFile), []byte("tok-0123456789abcdef\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// A second foreground `vivat serve` is refused.
	var out, errb bytes.Buffer
	if code := run([]string{"serve", "--addr", "127.0.0.1:0"}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "already running") {
		t.Fatalf("second serve: code=%d err=%s", code, errb.String())
	}
	// --background reports the existing daemon instead of starting another.
	out.Reset()
	errb.Reset()
	if code := run([]string{"serve", "--background", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("background with daemon running: %d %s", code, errb.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("background json: %v\n%s", err, out.String())
	}
	if payload["alreadyRunning"] != true || int(payload["pid"].(float64)) != 424242 {
		t.Fatalf("background payload = %+v", payload)
	}
}
