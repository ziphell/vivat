package timeline

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClipOverlapIsWarningNotError(t *testing.T) {
	dir := t.TempDir()
	src := `<timeline width="320" height="180" fps="30"><track id="video-1" kind="video">` +
		`<clip id="c1" src="a.png" at="0s" for="2s"/><clip id="c2" src="b.png" at="1s" for="2s"/>` +
		`</track></timeline>`
	if err := os.WriteFile(filepath.Join(dir, DefaultSourceFile), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	report := CheckFile(dir)
	if !report.OK {
		t.Fatalf("clip overlap must not fail check: %+v", report)
	}
	found := false
	for _, issue := range report.Issues {
		if issue.Code == "clip-overlap" {
			found = true
			if issue.Severity != "warning" {
				t.Fatalf("clip-overlap severity = %q, want warning", issue.Severity)
			}
		}
	}
	if !found {
		t.Fatalf("missing clip-overlap warning: %+v", report.Issues)
	}
	// The document still loads/validates for preview and export.
	if _, _, err := Load(dir); err != nil {
		t.Fatalf("load overlapping clips: %v", err)
	}
}
