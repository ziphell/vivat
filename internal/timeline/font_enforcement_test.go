package timeline

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/render"
)

func TestFontPolicyEnforcement(t *testing.T) {
	root := t.TempDir()
	cut := filepath.Join(root, "cut")
	if err := os.MkdirAll(cut, 0o755); err != nil {
		t.Fatal(err)
	}
	// no fonts dir yet → fallback deployment: no fatal font policy error
	plainSrc := `<timeline width="320" height="180"><track kind="caption"><cue id="q1" at="0s" for="1s">你好</cue></track></timeline>`
	if err := os.WriteFile(filepath.Join(cut, DefaultSourceFile), []byte(plainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := &Document{Width: 320, Height: 180, FPS: 30, Tracks: []Track{{Kind: "caption", Overlays: []Overlay{{ID: "q1", Kind: "caption", Text: "你好", At: 0, For: 1}}}}}
	if err := FontPolicyError(doc, cut, false); err != nil {
		t.Fatalf("without fonts dir should not fail: %v", err)
	}
	// restricted / unknown families are always refused
	badDoc := &Document{Width: 320, Height: 180, FPS: 30, Tracks: []Track{{Kind: "text", Overlays: []Overlay{{ID: "t1", Kind: "text", Text: "x", At: 0, For: 1, Style: map[string]any{"fontFamily": "微软雅黑"}}}}}}
	if err := FontPolicyError(badDoc, cut, false); err == nil || !strings.Contains(err.Error(), "restricted") {
		t.Fatalf("restricted family err = %v", err)
	}
	if err := FontPolicyError(badDoc, cut, true); err == nil {
		t.Fatal("allowFallback must not bypass restricted families")
	}

	// with a fonts dir, missing font / missing glyph fail export-side validation
	fontsDir := filepath.Join(root, "fonts")
	if err := os.MkdirAll(fontsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fontPath := filepath.Join(fontsDir, "noto-sans-sc.ttf")
	if err := os.WriteFile(fontPath, buildTestFont(t, []rune{'A', '你'}), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cut, DefaultSourceFile), []byte(plainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := FontPolicyError(doc, cut, false); err == nil || !strings.Contains(err.Error(), "no glyph") || !strings.Contains(err.Error(), "好") {
		t.Fatalf("missing glyph err = %v", err)
	}
	if err := FontPolicyError(doc, cut, true); err != nil {
		t.Fatalf("allowFallback should skip missing glyph: %v", err)
	}
	// Snapshot refuses before touching the browser when fonts are missing
	if _, err := Snapshot(context.Background(), &render.Host{}, SnapshotOptions{DocumentPath: cut, At: 0}); err == nil || !strings.Contains(err.Error(), "no glyph") {
		t.Fatalf("snapshot font refusal err = %v", err)
	}
	// unsupported font Family in a fonts-enabled project is refused even with fallback allowed
	if err := FontPolicyError(badDoc, cut, true); err == nil {
		t.Fatal("restricted family must fail with fonts dir too")
	}

	// font file missing entirely → missing-font, unless the same catalog font is
	// installed on this machine.
	if err := os.Remove(fontPath); err != nil {
		t.Fatal(err)
	}
	if err := FontPolicyError(doc, cut, false); err == nil || !strings.Contains(err.Error(), "is missing") {
		t.Fatalf("missing font err = %v", err)
	}
	stubInstalledFonts(t, []string{"Noto Sans SC"})
	if err := FontPolicyError(doc, cut, false); err != nil {
		t.Fatalf("installed catalog font should stand in for the missing file: %v", err)
	}
}

func TestFontPolicyMotionCoverage(t *testing.T) {
	root := t.TempDir()
	cut := filepath.Join(root, "cut")
	compDir := filepath.Join(cut, "templates", "brand")
	if err := os.MkdirAll(compDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"version":1,"fontFamily":"noto-sans-sc","contentParams":[{"key":"title","type":"string","default":"你好"}],"params":[]}`
	if err := os.WriteFile(filepath.Join(compDir, "component.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(compDir, "component.js"), []byte("window.TimelineMotion.define({mount(){},renderFrame(){},dispose(){}})\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fontsDir := filepath.Join(root, "fonts")
	if err := os.MkdirAll(fontsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fontsDir, "noto-sans-sc.ttf"), buildTestFont(t, []rune{'你'}), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := &Document{Width: 320, Height: 180, FPS: 30, Tracks: []Track{{Kind: "graphics", Overlays: []Overlay{
		{ID: "m1", Kind: "motion", ComponentID: "brand", At: 0, For: 2},
	}}}}
	if err := FontPolicyError(doc, cut, false); err == nil || !strings.Contains(err.Error(), "missing glyph") && !strings.Contains(err.Error(), "no glyph") || !strings.Contains(err.Error(), "好") {
		t.Fatalf("motion default text missing glyph err = %v", err)
	}
	// explicit param overriding the default to a covered string passes
	doc.Tracks[0].Overlays[0].Params = map[string]any{"title": "你"}
	if err := FontPolicyError(doc, cut, false); err != nil {
		t.Fatalf("motion covered param err = %v", err)
	}
}

func TestRenderPreviewHTMLAssetsAndFonts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	store := assets.NewStore(home)
	video := []byte("fake-video-bytes")
	asset, err := store.PutBytes(video, "video/mp4", assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cut := filepath.Join(root, "cut")
	if err := os.MkdirAll(cut, 0o755); err != nil {
		t.Fatal(err)
	}
	src := `<!doctype html><meta charset="utf-8">
<script type="text/tlml" id="timeline-source"><timeline width="320" height="180"><track kind="video"><clip id="c1" src="asset:` + asset.ID + `" at="0s" for="1s"/></track></timeline></script>
<script src="timeline-runtime.js"></script>`
	if err := os.WriteFile(filepath.Join(cut, DefaultSourceFile), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	fontsDir := filepath.Join(root, "fonts")
	if err := os.MkdirAll(fontsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fontsDir, "noto-sans-sc.ttf"), []byte("fake-font"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv, err := StartPreviewServer(cut)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	if !strings.HasPrefix(srv.URL, "http://127.0.0.1:") || !strings.HasSuffix(srv.URL, "/index.tlml.html") {
		t.Fatalf("preview info = %+v", srv.PreviewInfo)
	}
	if _, err := os.Stat(filepath.Join(cut, RuntimeFile)); !os.IsNotExist(err) {
		t.Fatalf("preview must not write the runtime beside the timeline: %v", err)
	}
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("preview page status = %d: %s", resp.StatusCode, data)
	}
	page := string(data)
	if strings.Contains(page, "asset:") {
		t.Fatalf("asset: reference not rewritten:\n%s", page)
	}
	if !strings.Contains(page, `src="vivat-asset/`+asset.ID+`#vivat.mp4"`) {
		t.Fatalf("rewritten asset URL missing (want vivat-asset/<id>#vivat.mp4):\n%s", page)
	}
	if strings.Contains(page, "__vivatFontFiles") {
		t.Fatalf("HTTP preview should load fonts from /fonts/, not embed them:\n%s", page)
	}
	fontResp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(srv.Port) + "/fonts/noto-sans-sc.ttf")
	if err != nil {
		t.Fatal(err)
	}
	fontData, _ := io.ReadAll(fontResp.Body)
	fontResp.Body.Close()
	if fontResp.StatusCode != 200 || string(fontData) != "fake-font" {
		t.Fatalf("font endpoint = %d %q", fontResp.StatusCode, fontData)
	}
	assetResp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(srv.Port) + "/vivat-asset/" + asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	assetData, _ := io.ReadAll(assetResp.Body)
	assetResp.Body.Close()
	if assetResp.StatusCode != 200 || !bytes.Equal(assetData, video) {
		t.Fatalf("asset endpoint = %d (%d bytes)", assetResp.StatusCode, len(assetData))
	}
	// WebUI style rewrite: relative vivat-asset path
	webPage := RenderPreviewHTML(src, cut, func(id string) string { return "vivat-asset/" + id })
	if !strings.Contains(webPage, `src="vivat-asset/`+asset.ID+`"`) {
		t.Fatalf("web preview rewrite missing:\n%s", webPage)
	}
	// no fonts/assets: legacy source without runtime tag is wrapped by the server
	plainDir := t.TempDir()
	plain := `<!doctype html><meta charset="utf-8"><script type="text/tlml" id="timeline-source"><timeline width="320" height="180"><track kind="video"><clip src="a.png" for="1s"/></track></timeline></script>`
	if err := os.WriteFile(filepath.Join(plainDir, DefaultSourceFile), []byte(plain), 0o644); err != nil {
		t.Fatal(err)
	}
	plainSrv, err := StartPreviewServer(plainDir)
	if err != nil {
		t.Fatal(err)
	}
	defer plainSrv.Close()
	if !strings.HasSuffix(plainSrv.URL, "/index.tlml.html") {
		t.Fatalf("plain preview info = %+v", plainSrv.PreviewInfo)
	}
	plainResp, err := http.Get(plainSrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	plainBody, _ := io.ReadAll(plainResp.Body)
	plainResp.Body.Close()
	if plainResp.StatusCode != 200 || !strings.Contains(string(plainBody), `<script src="timeline-runtime.js"></script>`) {
		t.Fatalf("legacy preview page = %d %s", plainResp.StatusCode, plainBody)
	}
}

func TestPreviewFileWithAssetPlays(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "red.png")
	writePNG(t, pngPath, 32, 32, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	pngBytes, _ := os.ReadFile(pngPath)
	store := assets.NewStore(home)
	asset, err := store.PutBytes(pngBytes, "image/png", assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	cut := filepath.Join(dir, "cut")
	if err := os.MkdirAll(cut, 0o755); err != nil {
		t.Fatal(err)
	}
	src := `<!doctype html><meta charset="utf-8"><script type="text/tlml" id="timeline-source">
<timeline width="32" height="32" fps="30"><track kind="video"><clip id="c1" src="asset:` + asset.ID + `" at="0s" for="1s"/></track></timeline>
</script><script src="timeline-runtime.js"></script>`
	if err := os.WriteFile(filepath.Join(cut, DefaultSourceFile), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	srv, err := StartPreviewServer(cut)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	info := srv.PreviewInfo
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	sess, err := host.Session(ctx)
	if err != nil {
		t.Fatal(err)
	}
	page, err := sess.NewPage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	if err := page.Navigate(ctx, info.URL); err != nil {
		t.Fatalf("navigate %s: %v", info.URL, err)
	}
	if err := page.WaitFor(ctx, "document.documentElement.getAttribute('data-timeline-ready') === '1' && !!window.__timeline"); err != nil {
		t.Fatalf("preview runtime did not become ready: %v", err)
	}
	// give the first frame a moment, then screenshot and sample the canvas centre
	// (screenshot sampling checks the rendered canvas pixels)
	time.Sleep(300 * time.Millisecond)
	rectRaw, err := page.Eval(ctx, "(() => { const c = document.querySelector('canvas'); if (!c) return ''; const r = c.getBoundingClientRect(); return JSON.stringify({ x: r.x, y: r.y, w: r.width, h: r.height }); })()")
	if err != nil || strings.Trim(rectRaw, `"`) == "" {
		t.Fatalf("canvas rect = %s (%v)", rectRaw, err)
	}
	var rect struct{ X, Y, W, H float64 }
	if err := json.Unmarshal([]byte(strings.Trim(rectRaw, `"`)), &rect); err != nil || rect.W < 1 || rect.H < 1 {
		t.Fatalf("canvas rect json = %s (%v)", rectRaw, err)
	}
	shot, err := page.Screenshot(ctx, "png")
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(shot))
	if err != nil {
		t.Fatal(err)
	}
	// account for device pixel ratio: image size vs viewport
	scaleX := 1.0
	scaleY := 1.0
	if w, werr := page.Eval(ctx, "String(window.innerWidth)"); werr == nil {
		var vw float64
		if _, serr := fmt.Sscanf(strings.Trim(w, `"`), "%f", &vw); serr == nil && vw > 0 {
			scaleX = float64(img.Bounds().Dx()) / vw
		}
	}
	if h, herr := page.Eval(ctx, "String(window.innerHeight)"); herr == nil {
		var vh float64
		if _, serr := fmt.Sscanf(strings.Trim(h, `"`), "%f", &vh); serr == nil && vh > 0 {
			scaleY = float64(img.Bounds().Dy()) / vh
		}
	}
	px := int((rect.X + rect.W/2) * scaleX)
	py := int((rect.Y + rect.H/2) * scaleY)
	r, g, b, _ := img.At(px, py).RGBA()
	if r>>8 < 0xC0 || g>>8 > 0x40 || b>>8 > 0x40 {
		t.Fatalf("canvas centre (%d,%d) = %02x%02x%02x, want the red asset drawn from the HTTP preview", px, py, r>>8, g>>8, b>>8)
	}
}

func TestSnapshotWithAssetImageAndMediaOverlay(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "red.png")
	writePNG(t, pngPath, 32, 32, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	pngBytes, _ := os.ReadFile(pngPath)
	store := assets.NewStore(home)
	asset, err := store.PutBytes(pngBytes, "image/png", assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	doc := &Document{Width: 32, Height: 32, FPS: 30, Tracks: []Track{
		{Kind: "video", Clips: []Clip{{ID: "c1", Src: "asset:" + asset.ID, At: 0, For: 2}}},
		{Kind: "graphics", Overlays: []Overlay{{ID: "m1", Kind: "media", Src: "asset:" + asset.ID, At: 0, For: 2, Box: &Box{X: 0, Y: 0, W: 1, H: 1}}}},
	}}
	clips := doc.RenderClips(dir)
	if clips[0]["kind"] != "image" {
		t.Fatalf("asset clip kind = %v, want image (asset MIME based)", clips[0]["kind"])
	}
	ovs := doc.RenderOverlays(dir)
	if ovs[0]["srcType"] != "image" {
		t.Fatalf("media overlay srcType = %v, want image", ovs[0]["srcType"])
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	res, err := Snapshot(ctx, host, SnapshotOptions{Doc: doc, DocumentPath: filepath.Join(dir, "cut"), At: 0.5, Timeout: 50 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(res.Image))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(16, 16).RGBA()
	if r>>8 < 0xC0 || g>>8 > 0x40 || b>>8 > 0x40 {
		t.Fatalf("snapshot pixel = %02x%02x%02x, want red from asset image", r>>8, g>>8, b>>8)
	}
}
