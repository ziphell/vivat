package draft

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDraftInitSaveLoadAndItems(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "no draft.json") {
		t.Fatalf("load before init err = %v", err)
	}
	d, path, err := Init(dir, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if d.Format != Format || d.Name != filepath.Base(dir) || path != filepath.Join(dir, FileName) {
		t.Fatalf("init = %+v path=%s", d, path)
	}
	if _, _, err := Init(dir, "x", false); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("double init err = %v", err)
	}
	if _, _, err := Init(dir, "x", true); err != nil {
		t.Fatalf("force init: %v", err)
	}
	d, _, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := d.AddItem(Item{Kind: "asset", Asset: "asset_aaa"})
	b := d.AddItem(Item{Kind: "job", Job: "job_1", Role: "input", Note: "take 1"})
	c := d.AddItem(Item{Kind: "timeline", Path: "cut"})
	if a.ID != "d1" || b.ID != "d2" || c.ID != "d3" || a.Role != "ref" || b.Role != "input" {
		t.Fatalf("items = %+v %+v %+v", a, b, c)
	}
	d.Selected = b.ID
	if err := Save(dir, d); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Selected != "d2" || len(loaded.Items) != 3 || loaded.Items[1].Note != "take 1" {
		t.Fatalf("loaded = %+v", loaded)
	}
	// Find by item id, asset id (with or without asset: prefix), job id, path
	for _, ref := range []string{"d1", "asset_aaa", "asset:asset_aaa"} {
		if idx, ferr := loaded.Find(ref); ferr != nil || idx != 0 {
			t.Fatalf("Find(%q) = %d, %v", ref, idx, ferr)
		}
	}
	if idx, ferr := loaded.Find("job_1"); ferr != nil || idx != 1 {
		t.Fatalf("Find(job) = %d, %v", idx, ferr)
	}
	if idx, ferr := loaded.Find("cut"); ferr != nil || idx != 2 {
		t.Fatalf("Find(path) = %d, %v", idx, ferr)
	}
	if _, ferr := loaded.Find("nope"); ferr == nil {
		t.Fatal("unknown ref must fail")
	}
	removed := loaded.Remove(1)
	if removed.ID != "d2" || loaded.Selected != "" || len(loaded.Items) != 2 {
		t.Fatalf("remove = %+v selected=%q items=%d", removed, loaded.Selected, len(loaded.Items))
	}
	// new item reuses the freed d2 id
	if again := loaded.AddItem(Item{Kind: "asset", Asset: "asset_bbb"}); again.ID != "d2" {
		t.Fatalf("next id = %s, want d2", again.ID)
	}
	if _, err := os.Stat(filepath.Join(dir, FileName)); err != nil {
		t.Fatal(err)
	}
}
