package timeline

import (
	"strings"
	"testing"
)

func TestTLMLOverlayAnimationAndKeyframesRoundtrip(t *testing.T) {
	src := `<timeline width="640" height="360" fps="30">` +
		`<track kind="graphics">` +
		`<shape id="s1" at="0s" for="2s" x="0.1" y="0.1" w="0.3" h="0.2" shape="ellipse" fill="#ff0000" animation="slide-up" animation-in="0.5s" animation-out="0.3s" animation-delay="0.2s" animation-distance="0.35" animation-easing="back" animation-loop="pulse" animation-loop-period="1.5s" keyframes='[{"at":0.5,"scale":1.2,"opacity":0.8,"easing":"ease-in-out"},{"at":0,"scale":0.8}]'/>` +
		`<motion id="m1" component="builtin/title-rise" at="0s" for="3s" animation="fade" animation-easing="linear"/>` +
		`</track>` +
		`<track kind="text"><title id="t1" at="0s" for="2s" animation="scale" animation-delay="0.5s">Hi</title></track>` +
		`<track kind="caption"><cue id="c1" at="0s" for="2s" animation="slide-left" animation-loop="float" keyframes='[{"at":0,"x":-0.1},{"at":1,"x":0.1,"easing":"ease-out"}]'>Hello</cue></track>` +
		`</timeline>`
	doc, warnings, err := ParseTLML(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v", warnings)
	}
	if len(doc.Tracks) != 3 || len(doc.Tracks[0].Overlays) != 2 || len(doc.Tracks[1].Overlays) != 1 || len(doc.Tracks[2].Overlays) != 1 {
		t.Fatalf("tracks = %+v", doc.Tracks)
	}
	shape := doc.Tracks[0].Overlays[0]
	if shape.Animation["preset"] != "slide-up" || shape.Animation["delay"] != 0.2 || shape.Animation["distance"] != 0.35 || shape.Animation["easing"] != "back" || shape.Animation["loop"] != "pulse" || shape.Animation["loopPeriod"] != 1.5 {
		t.Fatalf("shape animation = %+v", shape.Animation)
	}
	if len(shape.Keyframes) != 2 || shape.Keyframes[0]["at"] != 0.0 || shape.Keyframes[0]["scale"] != 0.8 || shape.Keyframes[1]["easing"] != "ease-in-out" {
		t.Fatalf("shape keyframes = %+v", shape.Keyframes)
	}
	motion := doc.Tracks[0].Overlays[1]
	if motion.Animation["preset"] != "fade" || motion.Animation["easing"] != "linear" {
		t.Fatalf("motion animation = %+v", motion.Animation)
	}
	title := doc.Tracks[1].Overlays[0]
	if title.Animation["preset"] != "scale" || title.Animation["delay"] != 0.5 {
		t.Fatalf("title animation = %+v", title.Animation)
	}
	cue := doc.Tracks[2].Overlays[0]
	if cue.Animation["loop"] != "float" || len(cue.Keyframes) != 2 || cue.Keyframes[1]["x"] != 0.1 {
		t.Fatalf("cue animation/keyframes = %+v / %+v", cue.Animation, cue.Keyframes)
	}

	printed := PrintTLML(doc)
	for _, want := range []string{
		`animation="slide-up"`, `animation-in="0.5s"`, `animation-out="0.3s"`, `animation-delay="0.2s"`,
		`animation-distance="0.35"`, `animation-easing="back"`, `animation-loop="pulse"`, `animation-loop-period="1.5s"`,
		`keyframes="[{&quot;at&quot;:0,&quot;scale&quot;:0.8},{&quot;at&quot;:0.5,&quot;easing&quot;:&quot;ease-in-out&quot;,&quot;opacity&quot;:0.8,&quot;scale&quot;:1.2}]"`,
	} {
		if !strings.Contains(printed, want) {
			t.Fatalf("printed TLML missing %q:\n%s", want, printed)
		}
	}
	again, _, err := ParseTLML(printed)
	if err != nil {
		t.Fatalf("reparse: %v\n%s", err, printed)
	}
	if PrintTLML(again) != printed {
		t.Fatalf("roundtrip changed:\n%s\n---\n%s", printed, PrintTLML(again))
	}

	// invalid animation values and keyframes are refused with clear messages
	bad := []struct {
		src  string
		want string
	}{
		{`<timeline width="320" height="200"><track kind="text"><title at="0s" for="1s" animation="fade" animation-easing="wobble">x</title></track></timeline>`, "animation-easing"},
		{`<timeline width="320" height="200"><track kind="text"><title at="0s" for="1s" animation="fade" animation-loop="dance">x</title></track></timeline>`, "animation-loop"},
		{`<timeline width="320" height="200"><track kind="text"><title at="0s" for="1s" animation="fade" animation-distance="2">x</title></track></timeline>`, "animation-distance"},
		{`<timeline width="320" height="200"><track kind="text"><title at="0s" for="1s" keyframes="not-json">x</title></track></timeline>`, "keyframes"},
		{`<timeline width="320" height="200"><track kind="text"><title at="0s" for="1s" keyframes='[{"scale":1}]'>x</title></track></timeline>`, "at"},
		{`<timeline width="320" height="200"><track kind="text"><title at="0s" for="1s" keyframes='[{"at":0,"opacity":2}]'>x</title></track></timeline>`, "opacity"},
	}
	for _, tc := range bad {
		if _, _, err := ParseTLML(tc.src); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("ParseTLML(%s) err = %v, want mention of %q", tc.src, err, tc.want)
		}
	}
}

func TestOverlayAnimationAndKeyframesOps(t *testing.T) {
	doc, _, err := ParseTLML(`<timeline width="640" height="360" fps="30"><track kind="video"></track><track kind="graphics"></track></timeline>`)
	if err != nil {
		t.Fatal(err)
	}
	next, _, err := Apply(doc, []Op{
		{"op": "add_overlay", "kind": "shape", "shape": "ellipse", "at": 0.0, "for": 3.0, "fill": "#ff8800", "animation": map[string]any{
			"preset": "slide-up", "inDuration": 0.5, "delay": 0.2, "easing": "back", "distance": 0.4, "loop": "sway", "loopPeriod": 1.5,
		}, "keyframes": []any{
			map[string]any{"at": 1.0, "scale": 1.2, "opacity": 0.7, "easing": "ease-in-out"},
			map[string]any{"at": 0.0, "scale": 0.8},
		}},
		{"op": "add_overlay", "kind": "motion", "component": "builtin/title-rise", "at": 0.0, "for": 2.0, "animation": map[string]any{"preset": "fade", "loop": "float"}},
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	var shape, motion Overlay
	for _, track := range next.Tracks {
		for _, ov := range track.Overlays {
			switch ov.ID {
			case "ov-1":
				shape = ov
			case "ov-2":
				motion = ov
			}
		}
	}
	if shape.Animation["easing"] != "back" || shape.Animation["loop"] != "sway" || shape.Animation["loopPeriod"] != 1.5 {
		t.Fatalf("shape animation = %+v", shape.Animation)
	}
	if len(shape.Keyframes) != 2 || shape.Keyframes[0]["at"] != 0.0 || shape.Keyframes[1]["easing"] != "ease-in-out" {
		t.Fatalf("shape keyframes = %+v (want sorted by at)", shape.Keyframes)
	}
	if motion.Animation["preset"] != "fade" || motion.Animation["loop"] != "float" {
		t.Fatalf("motion animation = %+v", motion.Animation)
	}

	// render payload carries animation + keyframes for the compositor
	payload := next.RenderOverlays("")
	if len(payload) != 2 {
		t.Fatalf("payload = %+v", payload)
	}
	if _, ok := payload[0]["keyframes"]; !ok {
		t.Fatalf("payload missing keyframes: %+v", payload[0])
	}
	if _, ok := payload[1]["animation"]; !ok {
		t.Fatalf("motion payload missing animation: %+v", payload[1])
	}

	// set_overlay_keyframes replaces / clears; update_overlay can also set them
	next2, _, err := Apply(next, []Op{
		{"op": "set_overlay_keyframes", "id": "ov-1", "keyframes": []any{map[string]any{"at": 0, "rotate": -10}, map[string]any{"at": 2, "rotate": 10, "easing": "ease-out"}}},
	})
	if err != nil {
		t.Fatalf("set_overlay_keyframes: %v", err)
	}
	if kfs := next2.Tracks[1].Overlays[0].Keyframes; len(kfs) != 2 || kfs[1]["rotate"] != 10.0 {
		t.Fatalf("keyframes after set = %+v", kfs)
	}
	next3, _, err := Apply(next2, []Op{{"op": "set_overlay_keyframes", "id": "ov-1", "clear": true}})
	if err != nil {
		t.Fatalf("clear keyframes: %v", err)
	}
	if len(next3.Tracks[1].Overlays[0].Keyframes) != 0 {
		t.Fatalf("keyframes after clear = %+v", next3.Tracks[1].Overlays[0].Keyframes)
	}

	// bad values are refused at apply time
	for _, op := range []Op{
		{"op": "add_overlay", "kind": "shape", "at": 0.0, "for": 1.0, "animation": map[string]any{"preset": "fade", "easing": "wobble"}},
		{"op": "add_overlay", "kind": "shape", "at": 0.0, "for": 1.0, "animation": map[string]any{"preset": "fade", "bogus": 1}},
		{"op": "add_overlay", "kind": "shape", "at": 0.0, "for": 1.0, "keyframes": []any{map[string]any{"scale": 1}}},
		{"op": "add_overlay", "kind": "shape", "at": 0.0, "for": 1.0, "keyframes": []any{map[string]any{"at": 0, "scale": 99}}},
	} {
		if _, _, err := Apply(doc, []Op{op}); err == nil {
			t.Fatalf("Apply(%v) should fail", op)
		}
	}
}
