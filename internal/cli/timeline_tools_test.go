package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTimelineToolsCLI(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cut")
	var out, errb bytes.Buffer
	if code := run([]string{"timeline", "create", dir}, &out, &errb); code != ExitOK {
		t.Fatalf("create: %d %s", code, errb.String())
	}
	// created source references the preview runtime now
	src, err := os.ReadFile(filepath.Join(dir, "index.tlml.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `src="timeline-runtime.js"`) {
		t.Fatalf("created timeline lacks runtime script tag:\n%s", src)
	}

	// check
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "check", dir, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("check: %d %s", code, errb.String())
	}
	var report struct {
		Format string `json:"format"`
		OK     bool   `json:"ok"`
		Tracks int    `json:"tracks"`
		Clips  int    `json:"clips"`
		Issues []struct {
			Code string `json:"code"`
		} `json:"issues"`
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("check json: %v\n%s", err, out.String())
	}
	if report.Format != "vivat.cli-timeline-check@1" || !report.OK || report.Tracks < 2 || report.Issues == nil {
		t.Fatalf("report = %+v", report)
	}
	// add an overlapping caption overlay through apply and re-check: item-overlap error
	out.Reset()
	errb.Reset()
	ops := `[{"op":"add_overlay","kind":"caption","text":"a","at":0,"for":3},{"op":"add_overlay","kind":"caption","text":"b","at":1,"for":2}]`
	if code := run([]string{"timeline", "apply", dir, "--ops", ops}, &out, &errb); code != ExitOK {
		t.Fatalf("apply overlap: %d %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "check", dir}, &out, &errb); code != ExitError || !strings.Contains(out.String(), "item-overlap") {
		t.Fatalf("check overlap: code=%d out=%s", code, out.String())
	}

	// vocabulary
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "vocabulary", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("vocabulary: %d %s", code, errb.String())
	}
	if !strings.Contains(out.String(), `"vivat.cli-timeline-vocabulary@1"`) || !strings.Contains(out.String(), "set_mask") || !strings.Contains(out.String(), "add_subtitles") {
		t.Fatalf("vocabulary = %s", out.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "vocabulary"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), "ops:") {
		t.Fatalf("vocabulary text: %d %s", code, out.String())
	}

	// preview
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "preview", dir, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("preview: %d %s", code, errb.String())
	}
	var prev struct {
		Format  string `json:"format"`
		OK      bool   `json:"ok"`
		URL     string `json:"url"`
		Runtime string `json:"runtime"`
	}
	if err := json.Unmarshal(out.Bytes(), &prev); err != nil {
		t.Fatalf("preview json: %v\n%s", err, out.String())
	}
	if prev.Format != "vivat.cli-timeline-preview@1" || !prev.OK || !strings.HasSuffix(prev.URL, "/index.tlml.html") {
		t.Fatalf("preview = %+v", prev)
	}
	if st, err := os.Stat(prev.Runtime); err != nil || st.Size() < 1000 {
		t.Fatalf("runtime file: %v", err)
	}
	if st, err := os.Stat(filepath.Join(dir, "timeline-three.js")); err != nil || st.Size() < 1000 {
		t.Fatalf("three runtime file: %v", err)
	}
}
