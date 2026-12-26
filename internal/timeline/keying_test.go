package timeline

import (
	"reflect"
	"strings"
	"testing"
)

func TestTLMLChromaKeyRoundTrip(t *testing.T) {
	src := `<timeline width="640" height="360" fps="30">
  <track kind="video">
    <clip id="c1" src="assets/a.mp4" at="0s" for="2s">
      <effect brightness="1.05"><key color="#00C040" similarity="0.3" softness="0.05" spill="0.8"/></effect>
    </clip>
  </track>
</timeline>`
	doc, _, err := ParseTLML(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	effect := doc.Tracks[0].Clips[0].Effect
	if toFloat(effect["brightness"]) != 1.05 {
		t.Fatalf("brightness = %v", effect["brightness"])
	}
	want := map[string]any{"color": "#00c040", "similarity": 0.3, "softness": 0.05, "spill": 0.8}
	if !reflect.DeepEqual(effect["key"], want) {
		t.Fatalf("key = %#v, want %#v", effect["key"], want)
	}

	printed := PrintTLML(doc)
	if !strings.Contains(printed, `<key color="#00c040" similarity="0.3" softness="0.05" spill="0.8"/>`) {
		t.Fatalf("printed TLML missing key:\n%s", printed)
	}
	again, _, err := ParseTLML(printed)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	if PrintTLML(again) != printed {
		t.Fatalf("round trip mismatch:\n--- again ---\n%s\n--- printed ---\n%s", PrintTLML(again), printed)
	}
	if !reflect.DeepEqual(again.Tracks[0].Clips[0].Effect, doc.Tracks[0].Clips[0].Effect) {
		t.Fatalf("effect after reparse = %#v", again.Tracks[0].Clips[0].Effect)
	}
}

func TestTLMLChromaKeyDefaultsAndErrors(t *testing.T) {
	doc, _, err := ParseTLML(`<timeline width="640" height="360"><track kind="video"><clip id="c1" src="a.mp4" for="1s"><effect><key color="#0F0"/></effect></clip></track></timeline>`)
	if err != nil {
		t.Fatalf("parse key defaults: %v", err)
	}
	key, ok := doc.Tracks[0].Clips[0].Effect["key"].(map[string]any)
	if !ok {
		t.Fatalf("key missing: %+v", doc.Tracks[0].Clips[0].Effect)
	}
	if key["color"] != "#00ff00" || key["similarity"] != 0.25 || key["softness"] != 0.1 || key["spill"] != 0.5 {
		t.Fatalf("defaults = %#v", key)
	}

	for _, tc := range []struct {
		src  string
		want string
	}{
		{`<timeline width="640" height="360"><track kind="video"><clip id="c1" src="a.mp4" for="1s"><effect><key similarity="0.3"/></effect></clip></track></timeline>`, "needs color"},
		{`<timeline width="640" height="360"><track kind="video"><clip id="c1" src="a.mp4" for="1s"><effect><key color="green"/></effect></clip></track></timeline>`, "needs color"},
		{`<timeline width="640" height="360"><track kind="video"><clip id="c1" src="a.mp4" for="1s"><effect><key color="#00ff00" similarity="2"/></effect></clip></track></timeline>`, "out of range"},
		{`<timeline width="640" height="360"><track kind="video"><clip id="c1" src="a.mp4" for="1s"><effect><key color="#00ff00" spill="-1"/></effect></clip></track></timeline>`, "out of range"},
		{`<timeline width="640" height="360"><track kind="video"><clip id="c1" src="a.mp4" for="1s"><effect><key color="#00ff00"/><sparkle/></effect></clip></track></timeline>`, "unknown element"},
	} {
		_, _, err := ParseTLML(tc.src)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("expected error containing %q, got %v", tc.want, err)
		}
	}
}

func TestSetEffectChromaKey(t *testing.T) {
	doc := baseDoc(t)

	set := applyOps(t, doc, Op{"op": "set_effect", "id": "hook", "brightness": 1.1, "key": map[string]any{"color": "#00C040", "similarity": 0.3}})
	key, _ := set.Tracks[0].Clips[0].Effect["key"].(map[string]any)
	if key["color"] != "#00c040" || key["similarity"] != 0.3 || key["softness"] != 0.1 || key["spill"] != 0.5 {
		t.Fatalf("key = %#v", key)
	}

	// A grade edit keeps the key; a key edit keeps the grade.
	graded := applyOps(t, set, Op{"op": "set_effect", "id": "hook", "contrast": 1.2})
	effect := graded.Tracks[0].Clips[0].Effect
	if toFloat(effect["contrast"]) != 1.2 || effect["key"] == nil {
		t.Fatalf("effect after grade edit = %#v", effect)
	}
	softened := applyOps(t, graded, Op{"op": "set_effect", "id": "hook", "key": map[string]any{"softness": 0.2}})
	effect = softened.Tracks[0].Clips[0].Effect
	key, _ = effect["key"].(map[string]any)
	if key["color"] != "#00c040" || key["similarity"] != 0.3 || key["softness"] != 0.2 || key["spill"] != 0.5 || toFloat(effect["contrast"]) != 1.2 {
		t.Fatalf("effect after key edit = %#v", effect)
	}

	// clearKey drops only the key.
	cleared := applyOps(t, softened, Op{"op": "set_effect", "id": "hook", "clearKey": true})
	effect = cleared.Tracks[0].Clips[0].Effect
	if effect["key"] != nil || toFloat(effect["contrast"]) != 1.2 {
		t.Fatalf("effect after clearKey = %#v", effect)
	}

	// The key prints to TLML and compiles back.
	printed := PrintTLML(set)
	if !strings.Contains(printed, `<key color="#00c040" similarity="0.3" softness="0.1" spill="0.5"/>`) {
		t.Fatalf("printed TLML missing key:\n%s", printed)
	}
	again, _, err := ParseTLML(printed)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	if !reflect.DeepEqual(again.Tracks[0].Clips[0].Effect["key"], set.Tracks[0].Clips[0].Effect["key"]) {
		t.Fatalf("key after reparse = %#v", again.Tracks[0].Clips[0].Effect["key"])
	}
}

func TestSetEffectChromaKeyErrors(t *testing.T) {
	doc := baseDoc(t)
	for _, tc := range []struct {
		op   Op
		want string
	}{
		{Op{"op": "set_effect", "id": "hook", "key": map[string]any{"similarity": 0.3}}, "set_effect.key.color"},
		{Op{"op": "set_effect", "id": "hook", "key": map[string]any{"color": "green"}}, "set_effect.key.color"},
		{Op{"op": "set_effect", "id": "hook", "key": map[string]any{"color": "#00ff00", "similarity": 2.0}}, "0..1"},
		{Op{"op": "set_effect", "id": "hook", "key": "green"}, "must be an object"},
		{Op{"op": "set_effect", "id": "hook", "key": map[string]any{"color": "#00ff00"}, "clearKey": true}, "either key or clearKey"},
	} {
		if _, _, err := Apply(doc, []Op{tc.op}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("expected error containing %q for %v, got %v", tc.want, tc.op, err)
		}
	}
}
