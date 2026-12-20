package mcp

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

func TestTimelineJianyingMCP(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "cut")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.mp4"), []byte("fake-video"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := `<timeline width="640" height="360" fps="30">` +
		`<track id="v1" kind="video"><clip id="c1" src="a.mp4" at="0s" for="2s"/></track>` +
		`</timeline>`
	if err := os.WriteFile(filepath.Join(dir, "index.tlml.html"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	blocks, isErr := handleTimeline(context.Background(), map[string]any{
		"action": "jianying", "path": dir, "flavor": "jianying", "name": "预告",
	})
	if isErr || len(blocks) != 1 {
		t.Fatalf("jianying blocks = %v", blocks)
	}
	text, _ := blocks[0]["text"].(string)
	for _, want := range []string{`"ok":true`, `"version":360000`, `"draftName":"预告"`, `"destName":"a.mp4"`, `"warnings":`} {
		if !strings.Contains(text, want) {
			t.Fatalf("jianying text missing %q: %s", want, text)
		}
	}
	if _, isErr := handleTimeline(context.Background(), map[string]any{"action": "jianying", "path": dir, "flavor": "bogus"}); !isErr {
		t.Fatal("bad flavor must fail")
	}

	blocks, isErr = handleTimeline(context.Background(), map[string]any{
		"action": "jianying_otio", "path": dir, "name": "预告",
	})
	if isErr || len(blocks) != 2 {
		t.Fatalf("jianying_otio blocks = %v", blocks)
	}
	text, _ = blocks[0]["text"].(string)
	var payload struct {
		OK       bool     `json:"ok"`
		Name     string   `json:"name"`
		Media    []string `json:"media"`
		Warnings []string `json:"warnings"`
		Asset    struct {
			ID string `json:"id"`
		} `json:"asset"`
	}
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatalf("json: %v\n%s", err, text)
	}
	if !payload.OK || payload.Name != "预告" || len(payload.Media) != 1 || payload.Media[0] != "media/a.mp4" || payload.Asset.ID == "" {
		t.Fatalf("payload = %+v", payload)
	}
	link := blocks[1]
	if name, _ := link["name"].(string); link["type"] != "resource_link" || !strings.HasSuffix(name, ".otioz") {
		t.Fatalf("link = %v", link)
	}
	raw, err := assets.NewStore(config.Home()).Read(payload.Asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("asset is not a zip: %v", err)
	}
	found := map[string]bool{}
	for _, f := range zr.File {
		found[f.Name] = true
	}
	if !found["content.otio"] || !found["media/a.mp4"] {
		t.Fatalf("zip entries = %v", found)
	}
}
