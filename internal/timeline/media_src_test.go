package timeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNetworkSrcRejectedInOps(t *testing.T) {
	doc := baseDoc(t)
	if _, _, err := Apply(doc, []Op{{"op": "add_clip", "src": "https://example.test/a.mp4", "for": 2}}); err == nil || !strings.Contains(err.Error(), "network URL") {
		t.Fatalf("add_clip with URL err = %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "add_overlay", "kind": "media", "src": "http://example.test/logo.png", "at": 0, "for": 1}}); err == nil || !strings.Contains(err.Error(), "network URL") {
		t.Fatalf("add_overlay with URL err = %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "add_clip_take", "id": "hook", "src": "https://example.test/b.mp4"}}); err == nil || !strings.Contains(err.Error(), "network URL") {
		t.Fatalf("add_clip_take with URL err = %v", err)
	}
	// Local paths, asset: handles and relative paths stay allowed.
	if _, _, err := Apply(doc, []Op{{"op": "add_clip", "src": "asset:asset_0123456789abcdef", "for": 1}}); err != nil {
		t.Fatalf("add_clip asset: err = %v", err)
	}
}

func TestReplaceSrcOpRewritesClipsAndTakes(t *testing.T) {
	doc := baseDoc(t)
	// give the first clip a take so the replacement reaches takes too.
	withTake, _, err := Apply(doc, []Op{{"op": "add_clip_take", "id": "hook", "src": "take-a.png"}})
	if err != nil {
		t.Fatal(err)
	}
	next, notes, err := Apply(withTake, []Op{{"op": "replace_src", "from": "green.png", "to": "asset:asset_aaaaaaaaaaaaaaaa"}})
	if err != nil {
		t.Fatal(err)
	}
	_ = notes
	if next.Revision != withTake.Revision+1 {
		t.Fatalf("revision = %d, want %d", next.Revision, withTake.Revision+1)
	}
	for _, c := range next.Tracks[0].Clips {
		if c.Src != "asset:asset_aaaaaaaaaaaaaaaa" {
			t.Fatalf("clip src = %q, want replaced asset ref", c.Src)
		}
	}
	if _, _, err := Apply(withTake, []Op{{"op": "replace_src", "from": "nope.png", "to": "asset:x"}}); err == nil || !strings.Contains(err.Error(), "no clip or overlay") {
		t.Fatalf("missing source err = %v", err)
	}
	if _, _, err := Apply(withTake, []Op{{"op": "replace_src", "from": "green.png", "to": "https://example.test/x.png"}}); err == nil || !strings.Contains(err.Error(), "network URL") {
		t.Fatalf("replace to URL err = %v", err)
	}
}

func TestCheckFlagsNetworkSrc(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, DefaultSourceFile)
	src := `<!doctype html>
<meta charset="utf-8">
<title>net</title>
<script type="text/tlml" id="timeline-source">
<timeline width="320" height="200" fps="30" revision="1">
  <track kind="video" name="main">
    <clip id="c1" src="https://example.test/a.mp4" at="0s" for="2s"/>
  </track>
</timeline>
</script>
`
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	rep := CheckFile(file)
	if rep.OK {
		t.Fatalf("check should fail on network src: %+v", rep.Issues)
	}
	found := false
	for _, is := range rep.Issues {
		if is.Code == "network-src" && is.Severity == "error" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing network-src issue: %+v", rep.Issues)
	}
}
