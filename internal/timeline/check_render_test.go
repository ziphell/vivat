package timeline

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
)

func TestRunRenderCheck(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	root := t.TempDir()

	good := filepath.Join(root, "good")
	if err := os.MkdirAll(good, 0o755); err != nil {
		t.Fatal(err)
	}
	goodSrc := `<timeline width="320" height="180" fps="30">` +
		`<track kind="graphics"><motion id="m1" component="builtin/title-rise" at="0s" for="3s"><param name="headline" value="HELLO"/></motion></track>` +
		`</timeline>`
	if err := os.WriteFile(filepath.Join(good, DefaultSourceFile), []byte(goodSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	issues, info, err := RunRenderCheck(ctx, host, good)
	if err != nil {
		t.Fatalf("good render check: %v", err)
	}
	if info == nil || !info.Deterministic || len(info.Frames) < 6 || len(info.Times) != len(info.Frames) {
		t.Fatalf("good info = %+v", info)
	}
	if info.Times[len(info.Times)-1] < 2.0 {
		t.Fatalf("default sampling should cover the end of the clip, got %v", info.Times)
	}
	for _, frame := range info.Frames {
		if !frame.Identical || frame.Bytes < 500 {
			t.Fatalf("good frame = %+v", frame)
		}
	}
	for _, issue := range issues {
		if issue.Severity == "error" {
			t.Fatalf("good render issues = %+v", issues)
		}
	}

	bad := filepath.Join(root, "bad")
	badDir := filepath.Join(bad, "templates", "bad")
	if err := os.MkdirAll(badDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, "component.json"), []byte(`{"version":1,"contentParams":[],"params":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	componentJS := "window.TimelineMotion.define({ mount(){}, renderFrame(){ throw new Error('boom') }, dispose(){} })"
	if err := os.WriteFile(filepath.Join(badDir, "component.js"), []byte(componentJS), 0o644); err != nil {
		t.Fatal(err)
	}
	badSrc := `<timeline width="320" height="180" fps="30">` +
		`<track kind="graphics"><motion id="m1" component="bad" at="0s" for="3s"/></track>` +
		`</timeline>`
	if err := os.WriteFile(filepath.Join(bad, DefaultSourceFile), []byte(badSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	issues, info, err = RunRenderCheck(ctx, host, bad)
	if err != nil {
		t.Fatalf("bad render check: %v", err)
	}
	found := false
	for _, issue := range issues {
		if issue.Code == "render-component-failed" && strings.Contains(strings.ToLower(issue.Message), "boom") {
			found = true
		}
	}
	if !found {
		t.Fatalf("bad render issues = %+v (info %+v)", issues, info)
	}
}

func TestRenderCheckTimesCoversWholeTimeline(t *testing.T) {
	doc := &Document{Width: 320, Height: 180, FPS: 30, Tracks: []Track{{Kind: "video", Clips: []Clip{{Src: "a.png", At: 0, For: 28}}}}}
	times, err := RenderCheckTimes(doc, RenderCheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(times) != DefaultRenderCheckSamples {
		t.Fatalf("default times = %v", times)
	}
	if times[0] <= 0 || times[0] > 5 || times[len(times)-1] < 23 || times[len(times)-1] >= 28 {
		t.Fatalf("default times do not span the 28s timeline: %v", times)
	}

	times, err = RenderCheckTimes(doc, RenderCheckOptions{Start: 10, End: 20, Every: 5})
	if err != nil || len(times) != 2 || times[0] != 10 || times[1] != 15 {
		t.Fatalf("every times = %v err=%v", times, err)
	}
	times, err = RenderCheckTimes(doc, RenderCheckOptions{Start: 10, End: 20, Samples: 2})
	if err != nil || len(times) != 2 || times[0] <= 10 || times[1] >= 20 {
		t.Fatalf("range samples = %v err=%v", times, err)
	}
	times, err = RenderCheckTimes(doc, RenderCheckOptions{At: []float64{1.2, 0.2, 1.2, 27.999}})
	if err != nil || len(times) != 3 || times[0] != 0.2 || times[1] != 1.2 {
		t.Fatalf("at times = %v err=%v", times, err)
	}
	if _, err := RenderCheckTimes(doc, RenderCheckOptions{At: []float64{30}}); err == nil {
		t.Fatal("expected out-of-range --at error")
	}
	if _, err := RenderCheckTimes(doc, RenderCheckOptions{Every: 0.1}); err == nil {
		t.Fatal("expected too-many-frames error")
	}
}
