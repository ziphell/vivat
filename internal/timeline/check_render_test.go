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
	if info == nil || !info.Deterministic || len(info.Frames) != 2 || len(info.Times) != 2 {
		t.Fatalf("good info = %+v", info)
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
	componentJS := "window.CraftMotion.define({ mount(){}, renderFrame(){ throw new Error('boom') }, dispose(){} })"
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
