package manifests

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestManifestsList(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != Count() || len(list) < 100 {
		t.Fatalf("list = %d, count = %d", len(list), Count())
	}
	for i := 1; i < len(list); i++ {
		if list[i-1].ID >= list[i].ID {
			t.Fatalf("not sorted: %q >= %q", list[i-1].ID, list[i].ID)
		}
	}
}

func TestEveryManifestLoads(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range list {
		if !bytes.Contains(m.Data, []byte(`"contributions"`)) && !bytes.Contains(m.Data, []byte(`"contributes"`)) {
			t.Fatalf("%s: manifest has no contributes block", m.ID)
		}
		if _, err := protocol.LoadInstalledProviders(m.Data, nil); err != nil {
			t.Fatalf("%s: %v", m.ID, err)
		}
	}
}

func TestRuntimePluginDirectoryAndPackage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	pluginsDir := filepath.Join(home, "plugins")
	if err := os.MkdirAll(filepath.Join(pluginsDir, "dir-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginsDir, "dir-plugin", "manifest.json"), []byte(`{"id":"dir-plugin"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`{"id":"zip-plugin"}`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginsDir, "dropped.yingce-plugin"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Manifest{}
	for _, m := range list {
		byID[m.ID] = m
	}
	for _, id := range []string{"dir-plugin", "zip-plugin"} {
		m, ok := byID[id]
		if !ok || m.Source != "plugin" {
			t.Fatalf("runtime plugin %s = %+v (ok=%v)", id, m, ok)
		}
	}
	if byID["dir-plugin"].Path == "" || byID["zip-plugin"].Path == "" {
		t.Fatal("runtime plugin path is empty")
	}
	removed, err := RemoveInstalled("zip-plugin")
	if err != nil || removed != 1 {
		t.Fatalf("removed = %d, err = %v", removed, err)
	}
	if _, err := os.Stat(filepath.Join(pluginsDir, "dropped.yingce-plugin")); !os.IsNotExist(err) {
		t.Fatalf("dropped plugin still exists: %v", err)
	}
}

func TestBundledPluginWinsUnlessExplicitOverride(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	pluginsDir := filepath.Join(home, "plugins")
	if err := os.MkdirAll(filepath.Join(pluginsDir, "vivat-api"), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"apiVersion":"yingce.plugin/v2","id":"vivat-api","version":"0.0.1","contributes":{"providers":[]}}`)
	if err := os.WriteFile(filepath.Join(pluginsDir, "vivat-api", "manifest.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	// Without an explicit override marker the bundled manifest stays active.
	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	foundBundled := false
	for _, m := range list {
		if m.ID == "vivat-api" {
			foundBundled = m.Source == "bundled"
		}
	}
	if !foundBundled {
		t.Fatal("bundled vivat-api should win over runtime plugin without override marker")
	}
	shadowed, err := Shadowed()
	if err != nil || len(shadowed) != 1 || shadowed[0].ID != "vivat-api" {
		t.Fatalf("shadowed = %+v err=%v", shadowed, err)
	}
	// Explicit override marker activates the runtime plugin instead.
	if err := os.WriteFile(filepath.Join(pluginsDir, "vivat-api", OverrideBundledMarker), []byte("1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	list, err = List()
	if err != nil {
		t.Fatal(err)
	}
	foundRuntime := false
	for _, m := range list {
		if m.ID == "vivat-api" {
			foundRuntime = m.Source == "plugin" && m.OverrideBundled && m.Version == "0.0.1"
		}
	}
	if !foundRuntime {
		t.Fatal("explicit override marker should activate runtime plugin")
	}
	if shadowed, _ := Shadowed(); len(shadowed) != 0 {
		t.Fatalf("shadowed after override = %+v", shadowed)
	}
}
