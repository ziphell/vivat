package timeline

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestPreviewServerServesRuntimeTemplatesAndFonts(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	root := t.TempDir()
	cut := filepath.Join(root, "cut")
	if err := os.MkdirAll(filepath.Join(cut, "templates", "custom-card"), 0o755); err != nil {
		t.Fatal(err)
	}
	src := `<!doctype html><meta charset="utf-8"><script type="text/tlml" id="timeline-source"><timeline width="320" height="180"><track kind="video"><clip src="a.png" for="1s"/></track></timeline></script>`
	if err := os.WriteFile(filepath.Join(cut, DefaultSourceFile), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cut, "templates", "custom-card", "component.json"), []byte(`{"id":"custom-card"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cut, "templates", "custom-card", "component.js"), []byte(`// custom component`), 0o644); err != nil {
		t.Fatal(err)
	}
	fontsDir := filepath.Join(root, "fonts")
	if err := os.MkdirAll(fontsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fontsDir, "demo-font.ttf"), []byte("font-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv, err := StartPreviewServer(cut)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	base := "http://127.0.0.1:" + strconv.Itoa(srv.Port)
	for _, tc := range []struct {
		path string
		want string
	}{
		{"/", "timeline-runtime.js"},
		{"/timeline-runtime.js", "timeline"},
		{"/timeline-three.js", ""},
		{"/templates/custom-card/component.json", `{"id":"custom-card"}`},
		{"/templates/custom-card/component.js", "// custom component"},
		{"/fonts/demo-font.ttf", "font-bytes"},
	} {
		resp, err := http.Get(base + tc.path)
		if err != nil {
			t.Fatalf("GET %s: %v", tc.path, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("GET %s = %d", tc.path, resp.StatusCode)
		}
		if tc.want != "" && !strings.Contains(string(body), tc.want) {
			t.Fatalf("GET %s body missing %q (%d bytes)", tc.path, tc.want, len(body))
		}
		if path := tc.path; path == "/" || strings.HasSuffix(path, ".js") {
			if !strings.Contains(resp.Header.Get("Content-Type"), "javascript") && strings.HasSuffix(path, ".js") {
				t.Fatalf("GET %s content-type = %q", tc.path, resp.Header.Get("Content-Type"))
			}
		}
	}
	// path traversal is refused
	resp, err := http.Get(base + "/../secret.txt")
	if err == nil {
		resp.Body.Close()
		if resp.StatusCode == 200 {
			t.Fatalf("traversal request returned 200")
		}
	}
}

func TestPreviewServerServesProjectSharedResources(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	root := filepath.Join(t.TempDir(), "series")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "vivat.project.json"), []byte(`{"kind":"vivat.project","schemaVersion":1,"name":"P","defaultTimeline":"series","timelines":[{"id":"series","title":"Series","path":"series/index.tlml.html"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "media"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "media", "frame.png"), []byte("png-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "templates", "project-card"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "templates", "project-card", "component.json"), []byte(`{"version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "templates", "project-card", "component.js"), []byte("// project template"), 0o644); err != nil {
		t.Fatal(err)
	}
	cut := filepath.Join(root, "series")
	if err := os.MkdirAll(cut, 0o755); err != nil {
		t.Fatal(err)
	}
	src := `<!doctype html><meta charset="utf-8"><script type="text/tlml" id="timeline-source"><timeline width="320" height="180"><track kind="video"><clip src="../media/frame.png" for="1s"/></track></timeline></script>`
	if err := os.WriteFile(filepath.Join(cut, DefaultSourceFile), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	srv, err := StartPreviewServer(cut)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	base := "http://127.0.0.1:" + strconv.Itoa(srv.Port)
	for _, tc := range []struct{ path, want string }{
		// ../media/frame.png in index.tlml.html resolves to /media/frame.png
		{"/media/frame.png", "png-bytes"},
		{"/templates/project-card/component.js", "// project template"},
	} {
		resp, err := http.Get(base + tc.path)
		if err != nil {
			t.Fatalf("GET %s: %v", tc.path, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || string(body) != tc.want {
			t.Fatalf("GET %s = %d %q", tc.path, resp.StatusCode, body)
		}
	}
	// a timeline-local media file still wins over project-root media
	if err := os.MkdirAll(filepath.Join(cut, "media"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cut, "media", "frame.png"), []byte("local-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(base + "/media/frame.png")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "local-bytes" {
		t.Fatalf("local media should win, got %q", body)
	}
	// outside-project media is refused
	resp, err = http.Get(base + "/media/../../outside.txt")
	if err == nil {
		resp.Body.Close()
		if resp.StatusCode == 200 {
			t.Fatal("traversal media returned 200")
		}
	}
}
