package understand

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/timeline"
)

const timelineFixture = `<!doctype html>
<meta charset="utf-8">
<title>cut</title>
<script type="text/tlml">
<timeline width="640" height="360" fps="30">
  <track kind="video">
    <clip id="c1" src="a.png" at="0s" for="4s"/>
  </track>
</timeline>
</script>
`

func TestResolveTimelineInput(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, timeline.DefaultSourceFile)
	if err := os.WriteFile(source, []byte(timelineFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	// Both the folder and the source file itself name the same timeline.
	for _, ref := range []string{dir, source} {
		src, doc, ok, err := resolveTimelineInput(ref, "")
		if err != nil || !ok {
			t.Fatalf("resolve %s: ok=%v err=%v", ref, ok, err)
		}
		if src != source || doc == nil || doc.Width != 640 || doc.Height != 360 || doc.FPS != 30 {
			t.Fatalf("unexpected timeline: %s %+v", src, doc)
		}
		if timelineHasSound(doc) {
			t.Fatalf("an image clip should not count as sound")
		}
	}
	// A directory without index.tlml.html is not a timeline; an ordinary file is not either.
	other := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(other, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, err := resolveTimelineInput(other, ""); ok || err != nil {
		t.Fatalf("plain file: ok=%v err=%v", ok, err)
	}
}

func TestResolveTimelineInputReportsBadSource(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, timeline.DefaultSourceFile)
	if err := os.WriteFile(source, []byte(`<script type="text/tlml"><timeline><track kind="video">`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, ok, err := resolveTimelineInput(dir, "")
	if !ok || err == nil {
		t.Fatalf("expected a source error, got ok=%v err=%v", ok, err)
	}
	if !strings.Contains(err.Error(), "could not read timeline") {
		t.Fatalf("unexpected error: %v", err)
	}
}
