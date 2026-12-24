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
