package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogBundledAndUserOverride(t *testing.T) {
	home := t.TempDir()
	list := List(home)
	names := map[string]Summary{}
	for _, s := range list {
		names[s.Name] = s
	}
	if _, ok := names["vivat-workflow"]; !ok {
		t.Fatalf("bundled vivat-workflow missing: %+v", list)
	}
	if names["vivat-workflow"].Source != "bundled" || names["vivat-workflow"].Description == "" {
		t.Fatalf("bundled summary = %+v", names["vivat-workflow"])
	}
	sk, err := Load(home, "vivat-workflow")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sk.Body, "Assets are the currency") {
		t.Fatalf("bundled body = %q", sk.Body)
	}

	// A user skill overrides the bundled one and appears in the catalog.
	dir := filepath.Join(UserDir(home), "vivat-workflow")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: vivat-workflow\ndescription: my override\n---\n\nMy own workflow body\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	sk, err = Load(home, "vivat-workflow")
	if err != nil {
		t.Fatal(err)
	}
	if sk.Source != "user" || sk.Description != "my override" || !strings.Contains(sk.Body, "My own workflow") {
		t.Fatalf("user override = %+v", sk)
	}
	if _, err := Load(home, "no-such-skill"); err == nil {
		t.Fatal("missing skill should error")
	}
	if _, err := Load(home, "../evil"); err == nil {
		t.Fatal("bad skill name should error")
	}

	// Scaffold creates a new user skill.
	path, err := Scaffold(home, "my-skill", "when to use it")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if _, err := Scaffold(home, "my-skill", "again"); err == nil {
		t.Fatal("scaffold should refuse to overwrite")
	}
	sk, err = Load(home, "my-skill")
	if err != nil || sk.Description != "when to use it" {
		t.Fatalf("scaffolded skill = %+v, %v", sk, err)
	}
}
