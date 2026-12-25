package ask

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

func TestAskAttachmentsAndThreads(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var mu sync.Mutex
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(data))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ask answer"}}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{
		Models: config.Models{Defaults: map[string]string{"text": "ds/deepseek-chat"}},
		Providers: map[string]config.Provider{
			"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat", "deepseek-chat-alt"}},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "pic.png")
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	f, _ := os.Create(imgPath)
	_ = png.Encode(f, img)
	f.Close()
	doc := filepath.Join(dir, "notes.txt")
	_ = os.WriteFile(doc, []byte("line1\nline2\nline3\n"), 0o644)

	res, err := Run(context.Background(), cfg, Options{
		Prompt: "extract facts", System: "be terse",
		Images: []string{imgPath},
		Files:  []FileSpec{{Path: doc, StartLine: 2, EndLine: 3}},
	})
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if res.Text != "ask answer" || res.Thread == "" || res.ParentThread != "" || !strings.Contains(res.Facts, "looked at 1 image") || !strings.Contains(res.Facts, "read 1 file") {
		t.Fatalf("result = %+v", res)
	}
	// Asking about a local image references it by path: nothing enters the asset library.
	if list, lerr := assets.NewStore(config.Home()).List(); lerr != nil || len(list) != 0 {
		t.Fatalf("ask must not import attachments or answers into the asset library: %+v (%v)", list, lerr)
	}
	mu.Lock()
	body := bodies[0]
	mu.Unlock()
	if !strings.Contains(body, "line2") || strings.Contains(body, "line1") || !strings.Contains(body, "be terse") {
		t.Fatalf("first ask body = %s", body)
	}
	// follow-up: system fixed, model fixed, history + attachments replayed
	if _, err := Run(context.Background(), cfg, Options{Thread: res.Thread, Prompt: "more", System: "different"}); err == nil || !strings.Contains(err.Error(), "system prompt is fixed") {
		t.Fatalf("system change err = %v", err)
	}
	if _, err := Run(context.Background(), cfg, Options{Thread: res.Thread, Prompt: "more", Provider: "ds", Model: "deepseek-chat-alt"}); err == nil || !strings.Contains(err.Error(), "model is fixed") {
		t.Fatalf("model change err = %v", err)
	}
	follow, err := Run(context.Background(), cfg, Options{Thread: res.Thread, Prompt: "summarize"})
	if err != nil {
		t.Fatalf("follow-up: %v", err)
	}
	if follow.ParentThread != res.Thread || follow.Thread == "" || follow.Thread == res.Thread {
		t.Fatalf("follow = %+v", follow)
	}
	mu.Lock()
	last := bodies[len(bodies)-1]
	mu.Unlock()
	if !strings.Contains(last, "Earlier in this thread") || !strings.Contains(last, "extract facts") || !strings.Contains(last, "line2") || !strings.Contains(last, "summarize") {
		t.Fatalf("thread body missing history/attachments: %s", last)
	}
	// branch from the original handle creates another new node
	branch, err := Run(context.Background(), cfg, Options{Thread: res.Thread, Prompt: "branch"})
	if err != nil || branch.Thread == follow.Thread || branch.ParentThread != res.Thread {
		t.Fatalf("branch = %+v (%v)", branch, err)
	}
	// missing handle
	if _, err := Run(context.Background(), cfg, Options{Thread: "llm-nope", Prompt: "x"}); err == nil || !strings.Contains(err.Error(), "no longer available") {
		t.Fatalf("missing thread err = %v", err)
	}
	// prompt required
	if _, err := Run(context.Background(), cfg, Options{}); err == nil {
		t.Fatal("empty prompt should fail")
	}
}
