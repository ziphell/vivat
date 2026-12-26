package timeline

import (
	"reflect"
	"strings"
	"testing"
)

func TestTLMLOutlineRoundTrip(t *testing.T) {
	src := `<timeline width="640" height="360" fps="30">
  <track kind="video">
    <clip id="c1" src="assets/a.png" at="0s" for="2s">
      <effect><key color="#00ff00"/><outline color="#FFFFFF" width="8"/></effect>
    </clip>
  </track>
</timeline>`
	doc, _, err := ParseTLML(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	effect := doc.Tracks[0].Clips[0].Effect
	want := map[string]any{"color": "#ffffff", "width": 8.0}
	if !reflect.DeepEqual(effect["outline"], want) {
		t.Fatalf("outline = %#v, want %#v", effect["outline"], want)
	}

	printed := PrintTLML(doc)
	if !strings.Contains(printed, `<outline color="#ffffff" width="8"/>`) {
		t.Fatalf("printed TLML missing outline:\n%s", printed)
	}
	again, _, err := ParseTLML(printed)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	if PrintTLML(again) != printed {
		t.Fatalf("round trip mismatch:\n--- again ---\n%s\n--- printed ---\n%s", PrintTLML(again), printed)
	}
	if !reflect.DeepEqual(again.Tracks[0].Clips[0].Effect, effect) {
		t.Fatalf("effect after reparse = %#v", again.Tracks[0].Clips[0].Effect)
	}
}

func TestTLMLOutlineDefaultsAndErrors(t *testing.T) {
	doc, _, err := ParseTLML(`<timeline width="640" height="360"><track kind="video"><clip id="c1" src="a.png" for="1s"><effect><outline/></effect></clip></track></timeline>`)
	if err != nil {
		t.Fatalf("parse outline defaults: %v", err)
	}
	outline, ok := doc.Tracks[0].Clips[0].Effect["outline"].(map[string]any)
	if !ok {
		t.Fatalf("outline missing: %+v", doc.Tracks[0].Clips[0].Effect)
	}
	if outline["color"] != "#ffffff" || outline["width"] != 4.0 {
		t.Fatalf("defaults = %#v", outline)
	}

	for _, tc := range []struct {
		src  string
		want string
	}{
		{`<timeline width="640" height="360"><track kind="video"><clip id="c1" src="a.png" for="1s"><effect><outline color="white"/></effect></clip></track></timeline>`, "not a colour"},
		{`<timeline width="640" height="360"><track kind="video"><clip id="c1" src="a.png" for="1s"><effect><outline width="500"/></effect></clip></track></timeline>`, "out of range"},
		{`<timeline width="640" height="360"><track kind="video"><clip id="c1" src="a.png" for="1s"><effect><outline/><sparkle/></effect></clip></track></timeline>`, "unknown element"},
	} {
		_, _, err := ParseTLML(tc.src)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("expected error containing %q, got %v", tc.want, err)
		}
	}
}

func TestSetEffectOutline(t *testing.T) {
	doc := baseDoc(t)

	set := applyOps(t, doc, Op{"op": "set_effect", "id": "hook", "key": map[string]any{"color": "#00ff00"}, "outline": map[string]any{"width": 10.0}})
	outline, _ := set.Tracks[0].Clips[0].Effect["outline"].(map[string]any)
	if outline["color"] != "#ffffff" || outline["width"] != 10.0 {
		t.Fatalf("outline = %#v", outline)
	}
	if set.Tracks[0].Clips[0].Effect["key"] == nil {
		t.Fatalf("key dropped when adding outline: %#v", set.Tracks[0].Clips[0].Effect)
	}

	// Updating only the colour keeps the width; a key edit keeps the outline.
	recoloured := applyOps(t, set, Op{"op": "set_effect", "id": "hook", "outline": map[string]any{"color": "#000"}})
	keyEdit := applyOps(t, recoloured, Op{"op": "set_effect", "id": "hook", "key": map[string]any{"softness": 0.2}})
	effect := keyEdit.Tracks[0].Clips[0].Effect
	outline, _ = effect["outline"].(map[string]any)
	if outline["color"] != "#000000" || outline["width"] != 10.0 {
		t.Fatalf("outline after edits = %#v", outline)
	}
	key, _ := effect["key"].(map[string]any)
	if key["softness"] != 0.2 {
		t.Fatalf("key after edits = %#v", key)
	}

	// clearOutline drops only the outline.
	cleared := applyOps(t, keyEdit, Op{"op": "set_effect", "id": "hook", "clearOutline": true})
	effect = cleared.Tracks[0].Clips[0].Effect
	if effect["outline"] != nil || effect["key"] == nil {
		t.Fatalf("effect after clearOutline = %#v", effect)
	}

	printed := PrintTLML(keyEdit)
	if !strings.Contains(printed, `<outline color="#000000" width="10"/>`) {
		t.Fatalf("printed TLML missing outline:\n%s", printed)
	}
	again, _, err := ParseTLML(printed)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	if !reflect.DeepEqual(again.Tracks[0].Clips[0].Effect["outline"], keyEdit.Tracks[0].Clips[0].Effect["outline"]) {
		t.Fatalf("outline after reparse = %#v", again.Tracks[0].Clips[0].Effect["outline"])
	}
}

func TestSetEffectOutlineErrors(t *testing.T) {
	doc := baseDoc(t)
	for _, tc := range []struct {
		op   Op
		want string
	}{
		{Op{"op": "set_effect", "id": "hook", "outline": map[string]any{"color": "white"}}, "outline.color"},
		{Op{"op": "set_effect", "id": "hook", "outline": map[string]any{"width": 500.0}}, "outline.width"},
		{Op{"op": "set_effect", "id": "hook", "outline": map[string]any{"width": 4.0}, "clearOutline": true}, "not both"},
		{Op{"op": "set_effect", "id": "hook", "outline": "white"}, "outline must be an object"},
	} {
		if _, _, err := Apply(doc, []Op{tc.op}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("expected error containing %q, got %v", tc.want, err)
		}
	}
}
