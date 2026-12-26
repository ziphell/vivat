package timeline

import (
	"strings"
	"testing"
)

func TestBuildMatchesApply(t *testing.T) {
	ops := []Op{
		{"op": "add_track", "kind": "text", "id": "cards"},
		{"op": "add_track", "kind": "caption", "id": "subs"},
		{"op": "add_overlay", "kind": "text", "id": "o1", "text": "a", "at": 0, "for": 2, "trackId": "cards"},
		{"op": "add_marker", "time": 2, "name": "m2"},
		{"op": "add_marker", "time": 0, "name": "m0"},
		{"op": "add_overlay", "kind": "caption", "id": "c1", "text": "b", "at": 2, "for": 1, "trackId": "subs"},
		{"op": "add_marker", "time": 1, "name": "m1"},
	}
	built := &Document{Width: 1080, Height: 1920, FPS: 30, Tracks: []Track{}}
	if _, err := Build(built, ops); err != nil {
		t.Fatalf("build: %v", err)
	}
	applied := &Document{Width: 1080, Height: 1920, FPS: 30, Tracks: []Track{}}
	for _, op := range ops {
		next, _, err := Apply(applied, []Op{op})
		if err != nil {
			t.Fatalf("apply: %v", err)
		}
		applied = next
	}
	if built.Revision != 1 || applied.Revision != len(ops) {
		t.Fatalf("revisions = %d / %d", built.Revision, applied.Revision)
	}
	built.Revision = applied.Revision
	if PrintTLML(built) != PrintTLML(applied) {
		t.Fatalf("build output differs from apply:\n--- build\n%s\n--- apply\n%s", PrintTLML(built), PrintTLML(applied))
	}
	// Duplicate ids are still refused, and auto ids continue after explicit ones.
	if _, err := Build(&Document{Width: 10, Height: 10, FPS: 30, Tracks: []Track{}}, []Op{
		{"op": "add_overlay", "kind": "text", "id": "dup", "text": "a", "at": 0, "for": 1},
		{"op": "add_overlay", "kind": "text", "id": "dup", "text": "b", "at": 1, "for": 1},
	}); err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("duplicate overlay id: %v", err)
	}
	d := &Document{Width: 10, Height: 10, FPS: 30, Tracks: []Track{}}
	if _, err := Build(d, []Op{
		{"op": "add_marker", "time": 0, "name": "first"},
		{"op": "add_marker", "id": "marker-5", "time": 1, "name": "explicit"},
		{"op": "add_marker", "time": 2, "name": "auto"},
	}); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(d.Markers))
	for _, m := range d.Markers {
		ids = append(ids, m.ID)
	}
	if strings.Join(ids, ",") != "marker-1,marker-5,marker-2" {
		t.Fatalf("marker ids = %v", ids)
	}
	// A non-add op between adds keeps the index correct (lazy rebuild).
	d2 := &Document{Width: 10, Height: 10, FPS: 30, Tracks: []Track{}}
	if _, err := Build(d2, []Op{
		{"op": "add_marker", "id": "mk", "time": 0, "name": "m"},
		{"op": "rename_marker", "id": "mk", "name": "renamed"},
		{"op": "add_marker", "id": "mk2", "time": 1, "name": "m2"},
	}); err != nil {
		t.Fatal(err)
	}
	if d2.Markers[0].Name != "renamed" || len(d2.Markers) != 2 {
		t.Fatalf("markers = %+v", d2.Markers)
	}
}
