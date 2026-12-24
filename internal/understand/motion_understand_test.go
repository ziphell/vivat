package understand

import (
	"context"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// writeCutVideo exports a 2s video: red for the first second, blue for the second —
// one hard cut at ~1.0s, enough for the local analysis to measure a cut.
func writeCutVideo(t *testing.T, host *render.Host) string {
	t.Helper()
	dir := t.TempDir()
	red := filepath.Join(dir, "red.png")
	blue := filepath.Join(dir, "blue.png")
	writePNG(t, red, 64, 64, color.RGBA{R: 220, G: 30, B: 30, A: 255})
	writePNG(t, blue, 64, 64, color.RGBA{R: 30, G: 60, B: 220, A: 255})
	doc := &timeline.Document{
		Width: 64, Height: 64, FPS: 15, Revision: 1,
		Tracks: []timeline.Track{{
			ID: "v", Kind: "video",
			Clips: []timeline.Clip{
				{ID: "red", Src: red, At: 0, For: 1},
				{ID: "blue", Src: blue, At: 1, For: 1},
			},
		}},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	exp, err := timeline.Export(ctx, host, timeline.ExportOptions{
		Doc: doc, DocumentPath: filepath.Join(dir, "index.tlml.html"),
		Container: "mp4", Quality: "low", Timeout: 90 * time.Second,
	})
	if err != nil {
		t.Fatalf("prepare cut video: %v", err)
	}
	mp4 := filepath.Join(dir, "cut.mp4")
	if err := os.WriteFile(mp4, exp.Data, 0o644); err != nil {
		t.Fatal(err)
	}
	return mp4
}

func TestUnderstandFramesRouteUsesMeasuredCuts(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	t.Setenv("VIVAT_HOME", t.TempDir())
	mp4 := writeCutVideo(t, host)

	var mu sync.Mutex
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		mu.Lock()
		body = string(data)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"one cut"}}]}`))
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
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	res, err := Run(ctx, cfg, Options{Ref: mp4, Mode: ModeFrames, Frames: 4, FramesSet: true})
	if err != nil {
		t.Fatalf("understand frames: %v", err)
	}
	if res.Motion == nil || len(res.Motion.Cuts) != 1 {
		t.Fatalf("motion = %+v", res.Motion)
	}
	if !strings.Contains(res.Facts, "picture change measured locally") || !strings.Contains(res.Facts, "cut at") {
		t.Fatalf("facts = %q", res.Facts)
	}
	mu.Lock()
	gotBody := body
	mu.Unlock()
	if !strings.Contains(gotBody, "Picture-change measurements") || !strings.Contains(gotBody, "Measured cuts:") {
		t.Fatalf("request body missing measured facts: %s", gotBody)
	}
	// Evidence frames land before and after the measured cut.
	cutMs := res.Motion.Cuts[0].TMs
	nearBefore, nearAfter := false, false
	for _, frame := range res.Frames {
		atMs := frame.At * 1000
		if atMs >= float64(cutMs-400) && atMs <= float64(cutMs-200) {
			nearBefore = true
		}
		if atMs >= float64(cutMs+200) && atMs <= float64(cutMs+400) {
			nearAfter = true
		}
	}
	if !nearBefore || !nearAfter {
		t.Fatalf("frames not evidence-first around cut %dms: %+v", cutMs, res.Frames)
	}
}

func TestUnderstandNativeVideoGetsMeasuredFacts(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	t.Setenv("VIVAT_HOME", t.TempDir())
	mp4 := writeCutVideo(t, host)

	var mu sync.Mutex
	var respBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/files":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"file-video-1","purpose":"user_data","status":"processing","filename":"cut.mp4"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/responses":
			data, _ := io.ReadAll(r.Body)
			respBody = string(data)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"native video answer"}]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	cfg := &config.Config{
		Models: config.Models{
			Defaults: map[string]string{"text": "ark/video-model"},
			Capabilities: map[string]config.ModelCapabilities{
				"ark/video-model": {Inputs: []string{"text", "image", "audio", "video"}},
			},
		},
		Providers: map[string]config.Provider{
			"ark": {Protocol: "volcengine-ark-responses", APIKey: "ark-key", BaseURL: srv.URL, Models: []string{"video-model"}},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	res, err := Run(ctx, cfg, Options{Ref: mp4, Prompt: "what happens?", Mode: ModeVideo})
	if err != nil {
		t.Fatalf("native video understand: %v", err)
	}
	if res.Route != ModeVideo {
		t.Fatalf("route = %s", res.Route)
	}
	if res.Motion == nil || len(res.Motion.Cuts) != 1 {
		t.Fatalf("motion = %+v", res.Motion)
	}
	if !strings.Contains(res.Facts, "picture change measured locally") {
		t.Fatalf("facts = %q", res.Facts)
	}
	mu.Lock()
	gotBody := respBody
	mu.Unlock()
	if !strings.Contains(gotBody, "Picture-change measurements") || !strings.Contains(gotBody, "Measured cuts:") {
		t.Fatalf("native video request body missing measured facts: %s", gotBody)
	}
}
