package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func TestTimelineSRTMCP(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "cut")
	doc := &timeline.Document{
		Width: 1080, Height: 1920, FPS: 30, Revision: 1,
		Tracks: []timeline.Track{
			{Kind: "video", Name: "main", Clips: []timeline.Clip{{ID: "c1", Src: "asset_abc", At: 0, For: 5}}},
			{Kind: "caption"},
		},
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, timeline.DefaultSourceFile), []byte(timeline.PrintTLML(doc)), 0o644); err != nil {
		t.Fatal(err)
	}

	blocks, isErr := handleTimeline(context.Background(), map[string]any{
		"action":            "srt_import",
		"path":              dir,
		"srt":               "1\n00:00:00,500 --> 00:00:01,500\n你好\n",
		"offset":            0.5,
		"expected_revision": float64(1),
	})
	if isErr || len(blocks) != 1 {
		t.Fatalf("srt_import: %v", blocks)
	}
	text, _ := blocks[0]["text"].(string)
	if !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"cues":1`) || !strings.Contains(text, `"revision":2`) || !strings.Contains(text, `"changed":true`) {
		t.Fatalf("import text = %s", text)
	}
	after, _, err := timeline.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != 2 || len(after.Tracks[1].Overlays) != 1 || after.Tracks[1].Overlays[0].At != 1.0 || after.Tracks[1].Overlays[0].Text != "你好" {
		t.Fatalf("after import = %+v rev=%d", after.Tracks[1].Overlays, after.Revision)
	}

	// srt_import from an SRT asset id (as produced by transcription / srt_export)
	store := assets.NewStore(config.Home())
	srcAsset, err := store.PutBytes([]byte("1\n00:00:02,000 --> 00:00:03,000\n第二句\n"), assets.MimeSRT, assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	blocks, isErr = handleTimeline(context.Background(), map[string]any{
		"action": "srt_import", "path": dir, "asset": srcAsset.ID, "replace": true,
	})
	if isErr {
		t.Fatalf("asset srt_import: %v", blocks)
	}

	blocks, isErr = handleTimeline(context.Background(), map[string]any{"action": "srt_export", "path": dir})
	if isErr || len(blocks) != 2 {
		t.Fatalf("srt_export: %v", blocks)
	}
	if blocks[1]["type"] != "resource_link" || blocks[1]["mimeType"] != assets.MimeSRT {
		t.Fatalf("export link block = %v", blocks[1])
	}
	text, _ = blocks[0]["text"].(string)
	var payload struct {
		OK    bool `json:"ok"`
		Count int  `json:"count"`
		Asset struct {
			ID   string `json:"id"`
			Mime string `json:"mime"`
		} `json:"asset"`
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatalf("export json: %v\n%s", err, text)
	}
	if !payload.OK || payload.Count != 1 || payload.Asset.Mime != assets.MimeSRT || payload.Path == "" {
		t.Fatalf("export payload = %+v", payload)
	}
	data, err := os.ReadFile(payload.Path)
	if err != nil {
		t.Fatalf("read exported srt: %v", err)
	}
	if want := "1\n00:00:02,000 --> 00:00:03,000\n第二句\n\n"; string(data) != want {
		t.Fatalf("exported srt = %q, want %q", data, want)
	}

	// revision conflict is reported without writing
	blocks, isErr = handleTimeline(context.Background(), map[string]any{
		"action": "srt_import", "path": dir, "srt": "1\n00:00:00,000 --> 00:00:01,000\nx\n", "expected_revision": float64(1),
	})
	if !isErr || !strings.Contains(blocks[0]["text"].(string), "revision conflict") {
		t.Fatalf("conflict: %v", blocks)
	}
}
