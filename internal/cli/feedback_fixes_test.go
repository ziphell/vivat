package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/browser"
)

func TestTimelineHelpAndCapabilities(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"timeline", "--help"}, &out, &errb); code != ExitOK {
		t.Fatalf("timeline --help code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	if strings.Contains(errb.String(), "unknown timeline subcommand") || !strings.Contains(out.String(), "usage: vivat timeline") {
		t.Fatalf("timeline --help out=%q err=%q", out.String(), errb.String())
	}
	joined := strings.Join(timelineCapabilities(), ",")
	for _, op := range []string{"ops:add_track", "set_keyframes", "set_mask", "set_effect", "set_fade", "add_subtitles", "detach_audio", "auto_edit", "apply_ducking"} {
		if !strings.Contains(joined, op) {
			t.Errorf("timeline capabilities missing %s", op)
		}
	}
}

func TestStatusReportsResolvedBrowser(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var out, errb bytes.Buffer
	if code := run([]string{"status", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("status code=%d err=%s", code, errb.String())
	}
	var payload struct {
		Browser string `json:"browser"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode status: %v\n%s", err, out.String())
	}
	info := browser.Resolve()
	want := "not-installed"
	if info.Found {
		want = info.Path
	}
	if payload.Browser != want {
		t.Fatalf("status browser = %q, want %q", payload.Browser, want)
	}
}
