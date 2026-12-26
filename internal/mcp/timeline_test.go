package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/timeline"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

func writeTestPNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{R: 0, G: 255, B: 0, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func callTimelineTool(t *testing.T, server *Server, name string, args map[string]any) (map[string]any, []map[string]any, bool) {
	t.Helper()
	var out bytes.Buffer
	server.In = strings.NewReader(rpcLine(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	}))
	server.Out = &out
	if err := server.Serve(context.Background()); err != nil {
		t.Fatal(err)
	}
	msgs := decodeLines(t, out.String())
	if len(msgs) != 1 {
		t.Fatalf("messages = %d", len(msgs))
	}
	if rpcErr, ok := msgs[0]["error"]; ok {
		return nil, nil, false
	} else {
		_ = rpcErr
	}
	result := msgs[0]["result"].(map[string]any)
	raw := result["content"].([]any)
	blocks := make([]map[string]any, 0, len(raw))
	for _, b := range raw {
		blocks = append(blocks, b.(map[string]any))
	}
	isError, _ := result["isError"].(bool)
	return result, blocks, !isError
}

func TestTimelineMCPStateApplySnapshot(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	writeTestPNG(t, filepath.Join(dir, "green.png"))
	doc := &timeline.Document{Width: 32, Height: 32, FPS: 30, Revision: 1, Tracks: []timeline.Track{
		{Kind: "video"},
		{Kind: "caption"},
	}}
	if err := os.WriteFile(filepath.Join(dir, timeline.DefaultSourceFile), []byte(timeline.PrintTLML(doc)), 0o644); err != nil {
		t.Fatal(err)
	}
	tools, err := toolbox.Resolve([]string{"core"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(tools)
	timelineAdvertised := false
	for _, tool := range server.Tools {
		if tool.Name == "vivat_timeline" {
			timelineAdvertised = true
		}
	}
	if !timelineAdvertised {
		t.Fatal("vivat_timeline must be advertised even without a browser (pure actions stay available)")
	}

	// state
	_, blocks, ok := callTimelineTool(t, server, "vivat_timeline", map[string]any{"action": "state", "path": dir})
	if !ok || len(blocks) != 1 {
		t.Fatalf("state failed: %v", blocks)
	}
	if !strings.Contains(blocks[0]["text"].(string), `"revision":1`) {
		t.Fatalf("state text = %s", blocks[0]["text"])
	}

	// apply add_clip + add_overlay
	_, blocks, ok = callTimelineTool(t, server, "vivat_timeline", map[string]any{
		"action": "apply", "path": dir, "expected_revision": 1,
		"ops": []any{
			map[string]any{"op": "add_clip", "id": "c1", "src": "green.png", "at": 0, "for": 2},
			map[string]any{"op": "add_overlay", "text": "Hello vivat", "at": 0, "for": 2, "preset": "subtitle"},
		},
	})
	if !ok {
		t.Fatalf("apply failed: %v", blocks)
	}
	text := blocks[0]["text"].(string)
	if !strings.Contains(text, `"revision":2`) || !strings.Contains(text, `"applied":2`) {
		t.Fatalf("apply text = %s", text)
	}

	// revision conflict
	_, blocks, ok = callTimelineTool(t, server, "vivat_timeline", map[string]any{
		"action": "apply", "path": dir, "expected_revision": 1,
		"ops": []any{map[string]any{"op": "remove_clip", "id": "c1"}},
	})
	if ok || !strings.Contains(blocks[0]["text"].(string), "revision conflict") {
		t.Fatalf("conflict should fail: %v", blocks)
	}

	// dry-run does not write
	_, blocks, ok = callTimelineTool(t, server, "vivat_timeline", map[string]any{
		"action": "apply", "path": dir, "dry_run": true,
		"ops": []any{map[string]any{"op": "remove_clip", "id": "c1"}},
	})
	if !ok || !strings.Contains(blocks[0]["text"].(string), `"dryRun":true`) {
		t.Fatalf("dry-run failed: %v", blocks)
	}
	after, _ := os.ReadFile(filepath.Join(dir, timeline.DefaultSourceFile))
	if !strings.Contains(string(after), `id="c1"`) {
		t.Fatalf("dry-run mutated the file:\n%s", after)
	}

	// snapshot returns text + a file:// resource_link — never image/base64 data
	_, blocks, ok = callTimelineTool(t, server, "vivat_timeline", map[string]any{"action": "snapshot", "path": dir, "at": 0.5})
	assertTextAndLink(t, blocks, "image/jpeg")
	if !strings.Contains(blocks[0]["text"].(string), `"scratch":true`) || !strings.Contains(blocks[0]["text"].(string), `"path"`) || !strings.Contains(blocks[0]["text"].(string), `"saved":false`) {
		t.Fatalf("snapshot text = %s", blocks[0]["text"])
	}
	// the linked file is the rendered JPEG on disk
	var snap struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal([]byte(blocks[0]["text"].(string)), &snap)
	if data, rerr := os.ReadFile(snap.Path); rerr != nil || len(data) < 200 || data[0] != 0xFF || data[1] != 0xD8 {
		t.Fatalf("snapshot path %q is not a JPEG (%v)", snap.Path, rerr)
	}

	// storyboard returns text + resource_link (png)
	_, blocks, ok = callTimelineTool(t, server, "vivat_timeline", map[string]any{"action": "storyboard", "path": dir, "every": 1, "tile_width": 16, "columns": 2})
	assertTextAndLink(t, blocks, "image/png")

	// export returns a video asset as a text block + resource_link
	_, blocks, ok = callTimelineTool(t, server, "vivat_timeline", map[string]any{"action": "export", "path": dir, "container": "mp4", "quality": "low"})
	if !ok || len(blocks) != 2 || !strings.Contains(blocks[0]["text"].(string), `"mime":"video/mp4"`) {
		t.Fatalf("export blocks = %v", blocks)
	}
	link := blocks[1]
	if link["type"] != "resource_link" || link["mimeType"] != "video/mp4" {
		t.Fatalf("export link = %v", link)
	}
	// The link is a file:// path the agent can hand to other tools — no bytes.
	uri, _ := link["uri"].(string)
	if !strings.HasPrefix(uri, "file:///") || !strings.HasSuffix(link["name"].(string), ".mp4") {
		t.Fatalf("export link uri/name = %v", link)
	}
	if !strings.Contains(link["description"].(string), "asset:") {
		t.Fatalf("export link description should name the asset id: %v", link["description"])
	}
	assetText := blocks[0]["text"].(string)
	var payload struct {
		Asset assetsView `json:"asset"`
		Path  string     `json:"path"`
	}
	if err := json.Unmarshal([]byte(assetText), &payload); err != nil {
		t.Fatalf("export text: %v", err)
	}
	disk, rerr := os.ReadFile(payload.Path)
	if rerr != nil || len(disk) < 100 || !bytes.Contains(disk[:16], []byte("ftyp")) {
		t.Fatalf("export path %q is not the exported MP4 (%v, %d bytes)", payload.Path, rerr, len(disk))
	}

	// rendering actions check the browser capability; pure actions do not
	prevAvailable := timelineBrowserAvailable
	timelineBrowserAvailable = func() bool { return false }
	defer func() { timelineBrowserAvailable = prevAvailable }()
	if _, blocks, ok := callTimelineTool(t, server, "vivat_timeline", map[string]any{"action": "state", "path": dir}); !ok {
		t.Fatalf("pure state must work without browser: %v", blocks)
	}
	if _, blocks, ok := callTimelineTool(t, server, "vivat_timeline", map[string]any{"action": "snapshot", "path": dir, "at": 0}); ok || !strings.Contains(blocks[0]["text"].(string), "needs the system Chromium") {
		t.Fatalf("snapshot without browser should fail clearly: %v", blocks)
	}
}

// assertTextAndLink checks the strict result shape: one text block followed by
// one resource_link with a file:// URI — no image/audio/base64 block at all.
func assertTextAndLink(t *testing.T, blocks []map[string]any, mime string) {
	t.Helper()
	if len(blocks) != 2 {
		t.Fatalf("blocks = %d, want text + resource_link: %v", len(blocks), blocks)
	}
	for _, b := range blocks {
		if b["type"] != "text" && b["type"] != "resource_link" {
			t.Fatalf("unexpected content block type %v (vivat sends references, never bytes)", b["type"])
		}
		if _, has := b["data"]; has {
			t.Fatalf("content block carries base64 data: %v", b)
		}
	}
	if blocks[0]["type"] != "text" || blocks[1]["type"] != "resource_link" {
		t.Fatalf("block order = %v, %v", blocks[0]["type"], blocks[1]["type"])
	}
	link := blocks[1]
	if !strings.HasPrefix(link["uri"].(string), "file:///") || link["mimeType"] != mime {
		t.Fatalf("resource_link = %v", link)
	}
}

type assetsView struct {
	ID        string `json:"id"`
	MediaType string `json:"mediaType"`
	Mime      string `json:"mime"`
	Size      int    `json:"size"`
}

func TestTimelineNavTool(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	doc := &timeline.Document{Width: 32, Height: 32, FPS: 30, Revision: 1, Tracks: []timeline.Track{
		{ID: "v1", Kind: "video", Clips: []timeline.Clip{
			{ID: "clip-1", Src: "asset:asset_a1", At: 0, For: 4},
			{ID: "clip-2", Src: "intro.mp4", At: 4, For: 5, Transform: map[string]any{"x": 0.5}},
		}},
		{ID: "c1", Kind: "caption", Overlays: []timeline.Overlay{
			{ID: "cap-1", Kind: "caption", Text: "倒计时开始了", At: 0, For: 2},
		}},
	}}
	if err := os.WriteFile(filepath.Join(dir, timeline.DefaultSourceFile), []byte(timeline.PrintTLML(doc)), 0o644); err != nil {
		t.Fatal(err)
	}
	tools, err := toolbox.Resolve([]string{"core"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(tools)
	call := func(args map[string]any) (string, bool) {
		_, blocks, ok := callTimelineTool(t, server, "vivat_timeline", args)
		if !ok || len(blocks) == 0 {
			return "", false
		}
		text, _ := blocks[0]["text"].(string)
		return text, true
	}

	// state filters: track + limit + no_text
	text, ok := call(map[string]any{"action": "state", "path": dir, "track": "v1", "limit": 1, "no_text": true})
	if !ok || !strings.Contains(text, `"track":"v1"`) || !strings.Contains(text, `"clipsTotal":2`) || !strings.Contains(text, `"clipsTruncated":true`) {
		t.Fatalf("state filters = %s (ok=%v)", text, ok)
	}
	// read: full clip detail + prev
	text, ok = call(map[string]any{"action": "read", "path": dir, "id": "clip-2"})
	if !ok || !strings.Contains(text, `"transform":{"x":0.5}`) || !strings.Contains(text, `"prev":"clip-1"`) || !strings.Contains(text, `"kind":"clip"`) {
		t.Fatalf("read = %s (ok=%v)", text, ok)
	}
	// grep: overlay text
	text, ok = call(map[string]any{"action": "grep", "path": dir, "pattern": "倒计时"})
	if !ok || !strings.Contains(text, `"id":"cap-1"`) || !strings.Contains(text, `"kind":"overlay"`) {
		t.Fatalf("grep = %s (ok=%v)", text, ok)
	}
	// at: what plays at t=1
	text, ok = call(map[string]any{"action": "at", "path": dir, "at": 1})
	if !ok || !strings.Contains(text, `"id":"clip-1"`) || !strings.Contains(text, `"id":"cap-1"`) || !strings.Contains(text, `"remaining":3`) {
		t.Fatalf("at = %s (ok=%v)", text, ok)
	}
	// refs: asset usage
	text, ok = call(map[string]any{"action": "refs", "path": dir, "id": "asset_a1"})
	if !ok || !strings.Contains(text, `"matched":"src"`) || !strings.Contains(text, `"id":"clip-1"`) {
		t.Fatalf("refs = %s (ok=%v)", text, ok)
	}
	// unknown id is an error
	if _, ok := call(map[string]any{"action": "read", "path": dir, "id": "nope"}); ok {
		t.Fatal("read of unknown id should fail")
	}
}
