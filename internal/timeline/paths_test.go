package timeline

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// msysPath turns "C:\Users\x" into "/c/Users/x" (and "/mnt/c/Users/x" when
// wsl is true), the spellings Git Bash / WSL hand to a Windows program when
// no path conversion happened.
func msysPath(t *testing.T, abs string, wsl bool) string {
	t.Helper()
	abs = filepath.ToSlash(abs)
	if len(abs) < 2 || abs[1] != ':' {
		t.Skipf("not a drive path: %s", abs)
	}
	drive := strings.ToLower(abs[:1])
	tail := abs[2:]
	if wsl {
		return "/mnt/" + drive + tail
	}
	return "/" + drive + tail
}

func writeTLML(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := &Document{Width: 640, Height: 360, FPS: 30, Name: "test"}
	if err := os.WriteFile(filepath.Join(dir, DefaultSourceFile), []byte(PrintTLML(doc)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolveSourceAcceptsShellPaths(t *testing.T) {
	dir := t.TempDir()
	writeTLML(t, dir)
	for _, arg := range []string{dir, filepath.Join(dir, DefaultSourceFile)} {
		if _, gotDir, err := ResolveSource(arg); err != nil || gotDir != dir {
			t.Errorf("ResolveSource(%q) = dir %q, err %v; want %q", arg, gotDir, err, dir)
		}
	}
	// Forward-slash Windows spelling works on every platform.
	fwd := filepath.ToSlash(filepath.Join(dir, DefaultSourceFile))
	if _, _, err := ResolveSource(fwd); err != nil {
		t.Errorf("ResolveSource(%q) failed: %v", fwd, err)
	}
	if runtime.GOOS != "windows" {
		return
	}
	for _, wsl := range []bool{false, true} {
		arg := msysPath(t, dir, wsl)
		_, gotDir, err := ResolveSource(arg)
		if err != nil {
			t.Fatalf("ResolveSource(%q) failed: %v", arg, err)
		}
		if filepath.Clean(gotDir) != filepath.Clean(dir) {
			t.Errorf("ResolveSource(%q) dir = %q, want %q", arg, gotDir, dir)
		}
	}
}

func TestResolveSrcAcceptsShellPaths(t *testing.T) {
	base := t.TempDir()
	mediaDir := filepath.Join(base, "media")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	media := filepath.Join(mediaDir, "clip.mp4")
	if err := os.WriteFile(media, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ResolveSrc(base, "media/clip.mp4"); got != media {
		t.Errorf("relative src = %q, want %q", got, media)
	}
	if runtime.GOOS != "windows" {
		return
	}
	for _, wsl := range []bool{false, true} {
		arg := msysPath(t, media, wsl)
		if got := ResolveSrc(base, arg); !strings.EqualFold(filepath.Clean(got), filepath.Clean(media)) {
			t.Errorf("ResolveSrc(%q) = %q, want %q", arg, got, media)
		}
	}
}

// add_clip with a bash/WSL-style src stores the native spelling so the TLML
// file (and later renders) carry a path the host understands directly.
func TestAddClipNormalizesShellSrc(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("MSYS/WSL path spellings only map drives on windows")
	}
	doc := &Document{Width: 640, Height: 360, FPS: 30}
	src := msysPath(t, `C:\Users\Ryan\media\clip.mp4`, false)
	op := Op{"op": "add_clip", "src": src, "for": 1.0}
	track := Track{Kind: "video", Clips: []Clip{}}
	doc.Tracks = append(doc.Tracks, track)
	notes := []string{}
	if err := opAddClipWithOptions(doc, op, &notes, ApplyOptions{}); err != nil {
		t.Fatal(err)
	}
	got := doc.Tracks[0].Clips[0].Src
	want := filepath.Clean(`C:\Users\Ryan\media\clip.mp4`)
	if !strings.EqualFold(got, want) {
		t.Errorf("stored src = %q, want %q", got, want)
	}
}

func TestAddOverlayNormalizesShellSrc(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("MSYS/WSL path spellings only map drives on windows")
	}
	doc := &Document{Width: 640, Height: 360, FPS: 30}
	src := msysPath(t, `C:\Users\Ryan\media\pip.mp4`, true)
	op := Op{"op": "add_overlay", "kind": "media", "src": src, "at": 0.0, "for": 1.0}
	notes := []string{}
	if err := opAddOverlay(doc, op, &notes); err != nil {
		t.Fatal(err)
	}
	var got string
	for _, tr := range doc.Tracks {
		if len(tr.Overlays) > 0 {
			got = tr.Overlays[0].Src
		}
	}
	want := filepath.Clean(`C:\Users\Ryan\media\pip.mp4`)
	if !strings.EqualFold(got, want) {
		t.Errorf("stored overlay src = %q, want %q", got, want)
	}
}
