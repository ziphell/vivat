package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/timeline"
)

func TestExportFlagValidation(t *testing.T) {
	var out, errb bytes.Buffer
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"timeline", "export", "some-dir", "--preset", "bogus"}, "unknown --preset"},
		{[]string{"timeline", "export", "some-dir", "--preset", "vertical,square", "--out", "x.mp4"}, "--out names one file"},
		{[]string{"timeline", "export", "some-dir", "--preset", "vertical,square", "--audio-only"}, "audio-only render is one file"},
		{[]string{"timeline", "export", "some-dir", "--width", "1"}, "--width must be at least 2"},
		{[]string{"timeline", "export", "some-dir", "--fps", "500"}, "--fps must be between 1 and 240"},
		{[]string{"timeline", "export", "some-dir", "--bitrate", "0"}, "--bitrate is in kbps"},
		{[]string{"timeline", "export", "some-dir", "--quality", "ultra"}, "--quality must be"},
		{[]string{"timeline", "export", "some-dir", "--from", "2", "--to", "1"}, "0 <= --from < --to"},
	}
	for _, tc := range cases {
		out.Reset()
		errb.Reset()
		if code := run(tc.args, &out, &errb); code != ExitUsage || !strings.Contains(errb.String(), tc.want) {
			t.Fatalf("%v: code=%d err=%s (want %q)", tc.args, code, errb.String(), tc.want)
		}
	}
}

func TestTimelineMissingTargetDoesNotPanic(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	subs := []string{
		"state", "apply", "storyboard", "sheet", "analyze", "export", "render", "bake",
		"snapshot", "shot", "poster", "subtitles", "check", "validate", "preview", "fcpxml",
		"jianying", "read", "grep", "at", "refs",
	}
	for _, sub := range subs {
		var out, errb bytes.Buffer
		code := run([]string{"timeline", sub}, &out, &errb)
		if code != ExitUsage {
			t.Fatalf("timeline %s: code=%d out=%s err=%s (want ExitUsage)", sub, code, out.String(), errb.String())
		}
		if !strings.Contains(errb.String(), "usage: vivat timeline") {
			t.Fatalf("timeline %s: missing usage in stderr: %q", sub, errb.String())
		}
	}
}

func TestSnapshotClipEdgeValidation(t *testing.T) {
	dir := writeJianyingTestTimeline(t)
	var out, errb bytes.Buffer
	if code := run([]string{"timeline", "snapshot", dir, "--edge", "last"}, &out, &errb); code != ExitUsage || !strings.Contains(errb.String(), "--edge needs --clip") {
		t.Fatalf("edge without clip: %d %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "snapshot", dir, "--clip", "c1", "--edge", "middle"}, &out, &errb); code != ExitUsage || !strings.Contains(errb.String(), "first or last") {
		t.Fatalf("bad edge: %d %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "snapshot", dir, "--clip", "c1", "--at", "1"}, &out, &errb); code != ExitUsage || !strings.Contains(errb.String(), "not both") {
		t.Fatalf("clip+at: %d %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "poster", dir, "--clip", "nope", "--json"}, &out, &errb); code != ExitError || !strings.Contains(out.String(), "no clip nope") {
		t.Fatalf("poster missing clip: %d %s", code, out.String())
	}
}

func TestApplyQuantizeAndLabel(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var out, errb bytes.Buffer
	if code := run([]string{"timeline", "create", "cut", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("create: %d %s", code, errb.String())
	}
	var created struct {
		Dir string `json:"dir"`
	}
	if err := json.Unmarshal(out.Bytes(), &created); err != nil || created.Dir == "" {
		t.Fatalf("create json = %s (%v)", out.String(), err)
	}
	dir := created.Dir
	out.Reset()
	errb.Reset()
	ops := `[{"op":"add_overlay","kind":"text","text":"hi","at":0.11,"for":0.11}]`
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "apply", dir, "--ops", ops, "--label", "batch-1", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("apply: %d %s", code, errb.String())
	}
	var payload struct {
		OK    bool   `json:"ok"`
		Label string `json:"label"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil || !payload.OK || payload.Label != "batch-1" {
		t.Fatalf("apply payload = %+v (%v)", payload, err)
	}
	doc, _, err := timeline.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var found *timeline.Overlay
	for ti := range doc.Tracks {
		for oi := range doc.Tracks[ti].Overlays {
			if doc.Tracks[ti].Overlays[oi].Text == "hi" {
				found = &doc.Tracks[ti].Overlays[oi]
			}
		}
	}
	if found == nil {
		t.Fatal("overlay not added")
	}
	if math.Abs(found.At-0.1) > 1e-6 || math.Abs(found.For-0.1) > 1e-6 {
		t.Fatalf("quantized overlay = at %v for %v (want 0.1 / 0.1 on the 30fps grid)", found.At, found.For)
	}
}

func TestFontsInstalledStatus(t *testing.T) {
	root := t.TempDir()
	fontsDir := filepath.Join(root, "fonts")
	if err := os.MkdirAll(fontsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fontsDir, "noto-sans-sc.ttf"), []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	cut := filepath.Join(root, "cut")
	if err := os.MkdirAll(cut, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cut, "index.tlml.html"), []byte(`<timeline width="64" height="64"></timeline>`), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"timeline", "fonts", cut, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("fonts: %d %s", code, errb.String())
	}
	var payload struct {
		Default string `json:"default"`
		Fonts   []struct {
			ID        string `json:"id"`
			Installed bool   `json:"installed"`
		} `json:"fonts"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	installed := map[string]bool{}
	for _, f := range payload.Fonts {
		installed[f.ID] = f.Installed
	}
	if !installed["noto-sans-sc"] || installed["alibaba-puhuiti"] {
		t.Fatalf("installed status = %v", installed)
	}
}
