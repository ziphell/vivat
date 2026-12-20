package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTimelineCatalogFcpxmlSubtitlesCLI(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cut")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := `<timeline width="640" height="360" fps="30">` +
		`<track id="v1" kind="video"><clip src="a.mp4" at="0s" for="4s"/></track>` +
		`<track id="cap1" kind="caption"><cue id="q1" at="0s" for="1s">One</cue></track>` +
		`<track id="cap2" kind="caption"><cue id="q2" at="2s" for="1s">Two</cue></track>` +
		`</timeline>`
	if err := os.WriteFile(filepath.Join(dir, "index.tlml.html"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errb bytes.Buffer
	// templates
	if code := run([]string{"timeline", "templates", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("templates: %d %s", code, errb.String())
	}
	var tl struct {
		Format    string `json:"format"`
		Count     int    `json:"count"`
		Templates []struct {
			ID string `json:"id"`
		} `json:"templates"`
	}
	if err := json.Unmarshal(out.Bytes(), &tl); err != nil || tl.Format != "vivat.cli-timeline-templates@1" || tl.Count != 46 || len(tl.Templates) != 46 {
		t.Fatalf("templates json = %s (%v)", out.String(), err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "templates", "--category", "title"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), "neon") {
		t.Fatalf("templates text: %d %s", code, out.String())
	}

	// fonts
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "fonts", "--json"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), `"default": "noto-sans-sc"`) || !strings.Contains(out.String(), `"alibaba-puhuiti"`) {
		t.Fatalf("fonts json: %d %s", code, out.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "fonts"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), "noto-sans-sc") {
		t.Fatalf("fonts text: %d %s", code, out.String())
	}

	// subtitles --track picks one caption track
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "subtitles", dir, "--track", "cap2"}, &out, &errb); code != ExitOK {
		t.Fatalf("subtitles --track: %d %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "Two") || strings.Contains(out.String(), "One") || !strings.Contains(out.String(), "00:00:02,000 --> 00:00:03,000") {
		t.Fatalf("subtitles --track out = %q", out.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "subtitles", dir, "--track", "v1"}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "caption track") {
		t.Fatalf("subtitles non-caption track: %d %s", code, errb.String())
	}

	// fcpxml to file + json stdout
	outPath := filepath.Join(t.TempDir(), "cut.fcpxml")
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "fcpxml", dir, "--out", outPath, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("fcpxml --out: %d %s", code, errb.String())
	}
	written, err := os.ReadFile(outPath)
	if err != nil || !strings.Contains(string(written), `<fcpxml version="1.9">`) || !strings.Contains(string(written), `name="a.mp4"`) {
		t.Fatalf("fcpxml file = %q (%v)", string(written), err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "fcpxml", dir, "--json"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), `"format": "vivat.cli-timeline-fcpxml@1"`) || !strings.Contains(out.String(), `"fcpxml": "<?xml`) {
		t.Fatalf("fcpxml json: %d %s", code, out.String())
	}

	// components catalog
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "components", "--json"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), `"id": "builtin/title-rise"`) || !strings.Contains(out.String(), `"builtin": true`) {
		t.Fatalf("components json: %d %s", code, out.String())
	}

	// font policy surfaces in check
	badDir := filepath.Join(t.TempDir(), "bad")
	if err := os.MkdirAll(badDir, 0o755); err != nil {
		t.Fatal(err)
	}
	badSrc := `<timeline width="640" height="360"><track kind="caption"><cue id="q1" at="0s" for="1s" font-family="微软雅黑">hi</cue></track></timeline>`
	if err := os.WriteFile(filepath.Join(badDir, "index.tlml.html"), []byte(badSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "check", badDir}, &out, &errb); code != ExitError || !strings.Contains(out.String(), "restricted-font") {
		t.Fatalf("check restricted font: %d %s", code, out.String())
	}
}
