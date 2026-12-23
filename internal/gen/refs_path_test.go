package gen

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A reference path written in Git Bash / WSL style points at the same file as
// its native Windows spelling.
func TestResolveMediaRefAcceptsShellPaths(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("MSYS/WSL path spellings only map drives on windows")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "ref.png")
	if err := os.WriteFile(file, []byte("\x89PNG\r\n\x1a\nfake"), 0o644); err != nil {
		t.Fatal(err)
	}
	abs := filepath.ToSlash(file)
	if len(abs) < 2 || abs[1] != ':' {
		t.Skipf("not a drive path: %s", abs)
	}
	drive := strings.ToLower(abs[:1])
	tail := abs[2:]
	for _, ref := range []string{"/" + drive + tail, "/mnt/" + drive + tail} {
		got, err := ResolveMediaRef(ref, "image")
		if err != nil {
			t.Fatalf("ResolveMediaRef(%q): %v", ref, err)
		}
		if !strings.HasPrefix(got.DataURL, "data:image/png;base64,") {
			t.Errorf("ResolveMediaRef(%q) data URL = %q", ref, got.DataURL[:min(len(got.DataURL), 40)])
		}
		if got.Name != "ref.png" {
			t.Errorf("ResolveMediaRef(%q) name = %q, want ref.png", ref, got.Name)
		}
	}
}
