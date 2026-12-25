package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// gcLocal sweeps old vivat-export-*.bin working files from the OS temp dir (left behind by
// hard-killed runs / older builds) while keeping fresh ones and files from other tools.
func TestGCLocalSweepsOSExportTemps(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := os.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	mk := func(name string, mtime time.Time) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mtime, mtime); err != nil {
			_ = os.Remove(p)
			t.Skip("cannot set mtime:", err)
		}
		t.Cleanup(func() { _ = os.Remove(p) })
		return p
	}
	unique := strings.ReplaceAll(t.Name(), "/", "_")
	stale := mk("vivat-export-stale-"+unique+".bin", old)
	fresh := mk("vivat-export-fresh-"+unique+".bin", time.Now())
	foreign := mk("other-tool-"+unique+".bin", old)

	res := gcLocal(time.Now(), false, 24*time.Hour, 24*time.Hour)
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale export temp should be removed: %v", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("fresh export temp should stay: %v", err)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatalf("unrelated temp file should stay: %v", err)
	}
	removed, _ := res["osTempExportsRemoved"].([]string)
	found := false
	for _, p := range removed {
		if p == stale {
			found = true
		}
	}
	if !found {
		t.Fatalf("gcLocal result should list %s, got %v", stale, removed)
	}
}

func TestGCLocalSweepsExpiredFramePreviews(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	prepared := filepath.Join(home, "threads", "prepared")
	staleDir := filepath.Join(prepared, "frame-preview-asset_x-1000-480.d")
	freshDir := filepath.Join(prepared, "frame-preview-asset_y-2000-480.d")
	otherDir := filepath.Join(prepared, "thread-keep.d")
	for _, d := range []string{staleDir, freshDir, otherDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "frame.jpg"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(staleDir, old, old); err != nil {
		t.Skip("cannot set mtime:", err)
	}
	res := gcLocal(time.Now(), false, 24*time.Hour, 24*time.Hour)
	if _, err := os.Stat(staleDir); !os.IsNotExist(err) {
		t.Fatalf("expired frame preview should be removed: %v", err)
	}
	for _, d := range []string{freshDir, otherDir} {
		if _, err := os.Stat(d); err != nil {
			t.Fatalf("%s should stay: %v", d, err)
		}
	}
	removed, _ := res["framePreviewsRemoved"].([]string)
	if len(removed) != 1 || removed[0] != staleDir {
		t.Fatalf("framePreviewsRemoved = %v, want [%s]", removed, staleDir)
	}
}
