package cli

import (
	"bytes"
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
)

func writeCreativePNG(t *testing.T, path string, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 30, B: 30, A: 255})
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

func TestCreativeToolsCLI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"replication analysis text"}}],"usage":{"total_tokens":9}}`))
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
	data := writeCreativePNG(t, imgPath, 40, 20)
	store := assets.NewStore(home)
	asset, err := store.PutBytes(data, "image/png", assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}

	// image info
	var out, errb bytes.Buffer
	if code := run([]string{"image", "info", imgPath, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("image info: %d %s %s", code, out.String(), errb.String())
	}
	var info struct {
		Info struct {
			Format string `json:"format"`
			Width  int    `json:"width"`
			Height int    `json:"height"`
		} `json:"info"`
	}
	if err := json.Unmarshal(out.Bytes(), &info); err != nil || info.Info.Width != 40 || info.Info.Height != 20 || info.Info.Format != "png" {
		t.Fatalf("image info = %s (%v)", out.String(), err)
	}
	// image resize -> stored asset
	out.Reset()
	errb.Reset()
	if code := run([]string{"image", "resize", imgPath, "--width", "20", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("image resize: %d %s %s", code, out.String(), errb.String())
	}
	var resized struct {
		OK     bool   `json:"ok"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
		Path   string `json:"path"`
	}
	if err := json.Unmarshal(out.Bytes(), &resized); err != nil || !resized.OK || resized.Width != 20 || resized.Height != 10 || resized.Path == "" {
		t.Fatalf("image resize = %s (%v)", out.String(), err)
	}

	// models list exposes resolved input capabilities
	out.Reset()
	errb.Reset()
	if code := run([]string{"models", "list", "--json"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), `"inputCaps"`) {
		t.Fatalf("models list: %d %s %s", code, out.String(), errb.String())
	}
	// multi-image understand via --image flags
	img2 := filepath.Join(dir, "second.png")
	writeCreativePNG(t, img2, 10, 10)
	out.Reset()
	errb.Reset()
	if code := run([]string{"understand", "--image", "asset:" + asset.ID, "--image", img2, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("multi-image understand: %d %s %s", code, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), `looked at 2 images`) || !strings.Contains(out.String(), `"refs"`) {
		t.Fatalf("multi-image understand = %s", out.String())
	}

	// recording probe returns metadata only (independent of understand routing)
	out.Reset()
	errb.Reset()
	if code := run([]string{"recording", "probe", "asset:" + asset.ID, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("recording probe: %d %s %s", code, out.String(), errb.String())
	}
	var probe struct {
		OK        bool   `json:"ok"`
		MediaType string `json:"mediaType"`
	}
	if err := json.Unmarshal(out.Bytes(), &probe); err != nil || !probe.OK || probe.MediaType != "image" {
		t.Fatalf("recording probe = %s (%v)", out.String(), err)
	}
	if strings.Contains(out.String(), `"routes"`) {
		t.Fatalf("recording probe must not depend on understand routes: %s", out.String())
	}
	// recording frames on an image works without Chromium
	out.Reset()
	errb.Reset()
	if code := run([]string{"recording", "frames", imgPath, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("recording frames: %d %s %s", code, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), `"count": 1`) {
		t.Fatalf("recording frames = %s", out.String())
	}

	// ask: text file attachment + thread follow-up
	notePath := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(notePath, []byte("alpha\nbeta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"ask", "summarize notes", "--file", notePath, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("ask: %d %s %s", code, out.String(), errb.String())
	}
	var askRes struct {
		OK     bool   `json:"ok"`
		Text   string `json:"text"`
		Facts  string `json:"facts"`
		Thread string `json:"thread"`
	}
	if err := json.Unmarshal(out.Bytes(), &askRes); err != nil || !askRes.OK || askRes.Text == "" || !strings.Contains(askRes.Facts, "read 1 file") || askRes.Thread == "" {
		t.Fatalf("ask = %s (%v)", out.String(), err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"ask", "--thread", askRes.Thread, "more details", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("ask follow-up: %d %s %s", code, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), `"parentThread":"`+askRes.Thread+`"`) && !strings.Contains(out.String(), `"parentThread": "`+askRes.Thread+`"`) {
		t.Fatalf("ask follow-up = %s", out.String())
	}

	// understand image -> route frames, facts, thread; then thread follow-up
	out.Reset()
	errb.Reset()
	if code := run([]string{"understand", "asset:" + asset.ID, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("understand: %d %s %s", code, out.String(), errb.String())
	}
	var und struct {
		OK     bool   `json:"ok"`
		Text   string `json:"text"`
		Route  string `json:"route"`
		Facts  string `json:"facts"`
		Thread string `json:"thread"`
		Cached bool   `json:"cached"`
	}
	if err := json.Unmarshal(out.Bytes(), &und); err != nil || !und.OK || und.Text != "replication analysis text" || und.Route != "frames" || !strings.Contains(und.Facts, "via frames") || und.Thread == "" {
		t.Fatalf("understand = %s (%v)", out.String(), err)
	}
	// cached second call
	out.Reset()
	errb.Reset()
	if code := run([]string{"understand", "asset:" + asset.ID, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("understand cached: %d %s %s", code, out.String(), errb.String())
	}
	var und2 struct {
		Cached bool `json:"cached"`
	}
	if err := json.Unmarshal(out.Bytes(), &und2); err != nil || !und2.Cached {
		t.Fatalf("second understand should be cached: %s", out.String())
	}
	// follow-up via thread handle
	out.Reset()
	errb.Reset()
	if code := run([]string{"understand", "--thread", und.Thread, "what color?", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("understand thread: %d %s %s", code, out.String(), errb.String())
	}
	var follow struct {
		OK           bool   `json:"ok"`
		Thread       string `json:"thread"`
		ParentThread string `json:"parentThread"`
	}
	if err := json.Unmarshal(out.Bytes(), &follow); err != nil || !follow.OK || follow.ParentThread != und.Thread || follow.Thread == und.Thread {
		t.Fatalf("follow = %s (%v)", out.String(), err)
	}
	// thread + media reads new media into the same thread (positional media with --prompt)
	out.Reset()
	errb.Reset()
	if code := run([]string{"understand", "--thread", und.Thread, "asset:" + asset.ID, "--prompt", "again", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("understand thread append: %d %s %s", code, out.String(), errb.String())
	}
	if err := json.Unmarshal(out.Bytes(), &follow); err != nil || !follow.OK || follow.ParentThread != und.Thread || follow.Thread == "" || follow.Thread == und.Thread {
		t.Fatalf("append = %s (%v)", out.String(), err)
	}
	// explicit mode that cannot fit is refused (image + audio)
	out.Reset()
	errb.Reset()
	if code := run([]string{"understand", "asset:" + asset.ID, "--mode", "audio", "--json"}, &out, &errb); code != ExitError || !strings.Contains(out.String(), "images only support frames") {
		t.Fatalf("incompatible mode = %d %s", code, out.String())
	}
}
