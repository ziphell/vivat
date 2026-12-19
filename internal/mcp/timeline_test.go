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
		{Kind: "video", Name: "main"},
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
	if !toolbox.DetectCapabilities().Browser && timelineAdvertised {
		t.Fatal("vivat_timeline advertised without a browser")
	}
	if !timelineAdvertised {
		t.Skip("no Chromium on this machine — vivat_timeline is gated out")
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

	// snapshot returns text + image block (for vision models) + a file:// resource_link
	_, blocks, ok = callTimelineTool(t, server, "vivat_timeline", map[string]any{"action": "snapshot", "path": dir, "at": 0.5})
	if !ok || len(blocks) != 3 {
		t.Fatalf("snapshot blocks = %v", blocks)
	}
	if blocks[1]["type"] != "image" || blocks[1]["mimeType"] != "image/jpeg" || blocks[1]["data"] == "" {
		t.Fatalf("snapshot image block = %v", blocks[1])
	}
	if !strings.Contains(blocks[0]["text"].(string), `"asset"`) || !strings.Contains(blocks[0]["text"].(string), `"path"`) {
		t.Fatalf("snapshot text = %s", blocks[0]["text"])
	}
	if link := blocks[2]; link["type"] != "resource_link" || !strings.HasPrefix(link["uri"].(string), "file:///") || link["mimeType"] != "image/jpeg" {
		t.Fatalf("snapshot resource_link = %v", link)
	}

	// storyboard returns text + png image block + resource_link
	_, blocks, ok = callTimelineTool(t, server, "vivat_timeline", map[string]any{"action": "storyboard", "path": dir, "every": 1, "tile_width": 16, "columns": 2})
	if !ok || len(blocks) != 3 || blocks[1]["mimeType"] != "image/png" || blocks[2]["type"] != "resource_link" {
		t.Fatalf("storyboard blocks = %v", blocks)
	}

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

	// resources/read on vivat://assets/<id> returns metadata + path, not base64 bytes
	var rres bytes.Buffer
	server.In = strings.NewReader(rpcLine(map[string]any{"jsonrpc": "2.0", "id": 9, "method": "resources/read", "params": map[string]any{"uri": AssetResourcePrefix + payload.Asset.ID}}))
	server.Out = &rres
	if err := server.Serve(context.Background()); err != nil {
		t.Fatal(err)
	}
	rmsgs := decodeLines(t, rres.String())
	contents, _ := rmsgs[0]["result"].(map[string]any)["contents"].([]any)
	if len(contents) != 1 {
		t.Fatalf("resources/read = %v", rmsgs[0])
	}
	item := contents[0].(map[string]any)
	if _, hasBlob := item["blob"]; hasBlob {
		t.Fatal("resources/read must not hand the agent base64 file bytes")
	}
	var meta struct {
		Asset assetsView `json:"asset"`
		Path  string     `json:"path"`
		Usage string     `json:"usage"`
	}
	if err := json.Unmarshal([]byte(item["text"].(string)), &meta); err != nil {
		t.Fatalf("resources/read text is not JSON: %v", err)
	}
	if meta.Path != payload.Path || meta.Asset.ID != payload.Asset.ID || !strings.Contains(meta.Usage, "asset:"+payload.Asset.ID) {
		t.Fatalf("resources/read metadata = %+v (want path %q)", meta, payload.Path)
	}
	// an unknown resource URI is an error
	rres.Reset()
	server.In = strings.NewReader(rpcLine(map[string]any{"jsonrpc": "2.0", "id": 10, "method": "resources/read", "params": map[string]any{"uri": "vivat://nope"}}))
	server.Out = &rres
	_ = server.Serve(context.Background())
	if !strings.Contains(rres.String(), `"error"`) {
		t.Fatalf("unknown resource should error: %s", rres.String())
	}

	// gated server refuses the call
	gated := NewServer(tools)
	gated.Tools = toolbox.Gate(gated.Tools, toolbox.Capabilities{Browser: false})
	if _, _, ok := callTimelineTool(t, gated, "vivat_timeline", map[string]any{"action": "state", "path": dir}); ok {
		t.Fatal("gated server must not run vivat_timeline")
	}
}

type assetsView struct {
	ID        string `json:"id"`
	MediaType string `json:"mediaType"`
	Mime      string `json:"mime"`
	Size      int    `json:"size"`
}
