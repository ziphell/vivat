package mcp

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

func writeMCPCreativePNG(t *testing.T, path string, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 10, G: 180, B: 60, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	data, _ := os.ReadFile(path)
	return data
}

func TestCreativeToolsMCP(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"mcp analysis"}}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{
		Models: config.Models{Defaults: map[string]string{"text": "ds/deepseek-chat"}},
		Providers: map[string]config.Provider{
			"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "in.png")
	data := writeMCPCreativePNG(t, imgPath, 30, 20)
	store := assets.NewStore(home)
	asset, err := store.PutBytes(data, "image/png", assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	ref := "asset:" + asset.ID
	ctx := context.Background()

	// vivat_image info + resize
	text, isErr := handleImage(ctx, map[string]any{"action": "info", "ref": ref})
	if isErr || !strings.Contains(text, `"width":30`) || !strings.Contains(text, `"height":20`) {
		t.Fatalf("image info = %s", text)
	}
	text, isErr = handleImage(ctx, map[string]any{"action": "thumbnail", "ref": ref, "max_edge": 15})
	if isErr || !strings.Contains(text, `"width":15`) || !strings.Contains(text, `"asset"`) {
		t.Fatalf("image thumbnail = %s", text)
	}

	// vivat_asset add imports local files (dedup by content)
	text, isErr = handleAsset(ctx, map[string]any{"action": "add", "path": imgPath})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, asset.ID) {
		t.Fatalf("asset add = %s", text)
	}
	// models list exposes resolved input capabilities for text models
	text, isErr = handleModels(ctx, map[string]any{})
	if isErr || !strings.Contains(text, `"inputCaps"`) || !strings.Contains(text, `"image"`) {
		t.Fatalf("models inputCaps = %s", text)
	}

	// vivat_recording probe (metadata only) + frames image
	text, isErr = handleRecording(ctx, map[string]any{"action": "probe", "media": ref})
	if isErr || !strings.Contains(text, `"mediaType":"image"`) {
		t.Fatalf("recording probe = %s", text)
	}
	if strings.Contains(text, `"routes"`) {
		t.Fatalf("recording probe must stay independent of understand routes: %s", text)
	}
	text, isErr = handleRecording(ctx, map[string]any{"action": "frames", "media": imgPath})
	if isErr || !strings.Contains(text, `"count":1`) {
		t.Fatalf("recording frames = %s", text)
	}

	// vivat_understand image -> route frames + thread + thread follow-up
	text, isErr = handleUnderstand(ctx, map[string]any{"media": ref})
	if isErr || !strings.Contains(text, `"text":"mcp analysis"`) || !strings.Contains(text, `"route":"frames"`) || !strings.Contains(text, `"thread":"uth-`) {
		t.Fatalf("understand = %s", text)
	}
	var first struct {
		Thread string `json:"thread"`
	}
	if err := json.Unmarshal([]byte(text), &first); err != nil || first.Thread == "" {
		t.Fatalf("understand json: %v", err)
	}
	text, isErr = handleUnderstand(ctx, map[string]any{"thread": first.Thread, "prompt": "follow up"})
	if isErr || !strings.Contains(text, `"parentThread":"`+first.Thread) || !strings.Contains(text, `"facts"`) {
		t.Fatalf("understand follow = %s", text)
	}
	// media required without thread; prompt required with thread
	if _, isErr := handleUnderstand(ctx, map[string]any{}); !isErr {
		t.Fatal("missing media should error")
	}
	if _, isErr := handleUnderstand(ctx, map[string]any{"thread": first.Thread}); !isErr {
		t.Fatal("thread without prompt should error")
	}
	// incompatible explicit mode
	if text, isErr := handleUnderstand(ctx, map[string]any{"media": ref, "mode": "audio"}); !isErr || !strings.Contains(text, "images only support frames") {
		t.Fatalf("incompatible mode = %s", text)
	}

	// vivat_ask: text file attachment + thread follow-up
	notePath := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(notePath, []byte("alpha\nbeta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	text, isErr = handleAsk(ctx, map[string]any{
		"prompt": "summarize",
		"files":  []any{map[string]any{"path": notePath, "start_line": 1, "end_line": 1}},
	})
	if isErr || !strings.Contains(text, `"text":"mcp analysis"`) || !strings.Contains(text, `"thread":"llm-`) || !strings.Contains(text, "read 1 file") {
		t.Fatalf("ask = %s", text)
	}
	var askFirst struct {
		Thread string `json:"thread"`
	}
	if err := json.Unmarshal([]byte(text), &askFirst); err != nil || askFirst.Thread == "" {
		t.Fatalf("ask json: %v", err)
	}
	text, isErr = handleAsk(ctx, map[string]any{"thread": askFirst.Thread, "prompt": "follow up"})
	if isErr || !strings.Contains(text, `"parentThread":"`+askFirst.Thread+`"`) {
		t.Fatalf("ask follow-up = %s", text)
	}

	// multi-image understand via media array
	img2Path := filepath.Join(dir, "second.png")
	_, err = store.PutBytes(writeMCPCreativePNG(t, img2Path, 12, 12), "image/png", assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	text, isErr = handleUnderstand(ctx, map[string]any{"media": []any{ref, img2Path}})
	if isErr || !strings.Contains(text, `"route":"frames"`) || !strings.Contains(text, `"refs"`) || !strings.Contains(text, `looked at 2 images`) {
		t.Fatalf("multi-image understand = %s", text)
	}

	// timeline create action
	tools, terr := toolbox.Resolve([]string{"all"}, nil)
	if terr != nil {
		t.Fatal(terr)
	}
	tlSrv := NewServer(tools)
	tlDir := filepath.Join(dir, "cut")
	_, blocks, ok := callTimelineTool(t, tlSrv, "vivat_timeline", map[string]any{"action": "create", "path": tlDir, "width": 640, "height": 360, "fps": 24})
	if !ok || len(blocks) == 0 || !strings.Contains(blocks[0]["text"].(string), `"ok":true`) || !strings.Contains(blocks[0]["text"].(string), `"fps":24`) {
		t.Fatalf("timeline create = %v", blocks)
	}
	if _, err := os.Stat(filepath.Join(tlDir, "index.tlml.html")); err != nil {
		t.Fatalf("timeline file: %v", err)
	}
	_, blocks, ok = callTimelineTool(t, tlSrv, "vivat_timeline", map[string]any{"action": "create", "path": tlDir})
	if ok || len(blocks) == 0 || !strings.Contains(blocks[0]["text"].(string), "already exists") {
		t.Fatalf("duplicate create = %v", blocks)
	}
	_, blocks, ok = callTimelineTool(t, tlSrv, "vivat_timeline", map[string]any{"action": "create", "path": tlDir, "force": true})
	if !ok {
		t.Fatalf("force create = %v", blocks)
	}
}
