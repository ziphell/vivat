package cli

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeCLIPNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	img.Set(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
}

func TestVideoCommandUsageAndProbe(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var out, errb bytes.Buffer
	if code := run([]string{"video"}, &out, &errb); code != ExitUsage || !strings.Contains(errb.String(), "vivat video") {
		t.Fatalf("no args: code=%d err=%s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"video", "bogus", "x"}, &out, &errb); code != ExitUsage || !strings.Contains(errb.String(), "unknown video action") {
		t.Fatalf("unknown action: code=%d err=%s", code, errb.String())
	}
	pngPath := filepath.Join(t.TempDir(), "in.png")
	writeCLIPNG(t, pngPath)
	out.Reset()
	errb.Reset()
	if code := run([]string{"video", "probe", pngPath, "--json"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), `"format": "vivat.cli-video@1"`) || !strings.Contains(out.String(), `"action": "probe"`) {
		t.Fatalf("probe: code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"video", "compress", pngPath, "--width", "10"}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "not a video") {
		t.Fatalf("compress non-video: code=%d err=%s", code, errb.String())
	}
}
