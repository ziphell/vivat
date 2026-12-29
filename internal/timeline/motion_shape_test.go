package timeline

import (
	"bytes"
	"context"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
)

func TestTLMLMotionAndShapeRoundtrip(t *testing.T) {
	src := `<timeline width="1080" height="1920" fps="30">` +
		`<track id="g1" kind="graphics">` +
		`<shape id="s1" at="0s" for="3s" x="0.1" y="0.3" w="0.8" h="0.4" shape="ellipse" fill="#ff0000" gradient="linear-gradient(90deg, #ff0000 0%, #0000ff 50%)" stroke="6px #ffffff" radius="0.2" rotate="-15deg" opacity="0.8" blend="multiply"/>` +
		`<motion id="m1" component="builtin/title-rise" at="1s" for="4s" x="0.08" y="0.2" w="0.84" h="0.5" seed="42" opacity="0.9">` +
		`<param name="headline" value="你好"/><param name="rise" value="48"/></motion>` +
		`<motion id="m2" component="builtin/glass-card-three" at="5s" for="5s" version="1" blend="screen"/>` +
		`</track></timeline>`
	doc, _, err := ParseTLML(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(doc.Tracks) != 1 || len(doc.Tracks[0].Overlays) != 3 {
		t.Fatalf("overlays = %+v", doc.Tracks)
	}
	shape := doc.Tracks[0].Overlays[0]
	if shape.Kind != "shape" || shape.Shape != "ellipse" || shape.Fill != "#ff0000" || shape.Gradient == nil || shape.Stroke == nil || shape.Radius == nil || *shape.Radius != 0.2 || shape.Rotate == nil || *shape.Rotate != -15 || shape.BlendMode != "multiply" {
		t.Fatalf("shape = %+v", shape)
	}
	colors, _ := shape.Gradient["colors"].([]string)
	if len(colors) != 2 || shape.Gradient["angle"] != 90.0 || shape.Stroke["width"] != 6.0 || shape.Stroke["color"] != "#ffffff" {
		t.Fatalf("shape gradient/stroke = %+v %+v", shape.Gradient, shape.Stroke)
	}
	motion := doc.Tracks[0].Overlays[1]
	if motion.Kind != "motion" || motion.ComponentID != "builtin/title-rise" || motion.Params["headline"] != "你好" || motion.Params["rise"] != "48" || motion.Seed == nil || *motion.Seed != 42 || motion.At != 1 || motion.For != 4 {
		t.Fatalf("motion = %+v", motion)
	}
	if motion.Box == nil || motion.Box.W != 0.84 || motion.Box.H != 0.5 {
		t.Fatalf("motion box = %+v", motion.Box)
	}
	second := doc.Tracks[0].Overlays[2]
	if second.Box != nil || second.ComponentVersion != 1 || second.BlendMode != "screen" {
		t.Fatalf("second motion = %+v", second)
	}

	printed := PrintTLML(doc)
	for _, want := range []string{
		`<shape id="s1" at="0s" for="3s" x="0.1" y="0.3" w="0.8" h="0.4" shape="ellipse" fill="#ff0000" gradient="linear-gradient(90deg, #ff0000 0%, #0000ff 50%)" stroke="6px #ffffff" radius="0.2" rotate="-15deg" opacity="0.8" blend="multiply"/>`,
		`<motion id="m1" component="builtin/title-rise" at="1s" for="4s" x="0.08" y="0.2" w="0.84" h="0.5" opacity="0.9" seed="42">`,
		`  <param name="headline" value="你好"/>`,
		`  <param name="rise" value="48"/>`,
		`<motion id="m2" component="builtin/glass-card-three" version="1" at="5s" for="5s" blend="screen"/>`,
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

	// wrong track / bad attrs are rejected by the parser
	if _, _, err := ParseTLML(`<timeline width="320" height="200"><track kind="video"><shape at="0s" for="1s"/></track></timeline>`); err == nil || !strings.Contains(err.Error(), "graphics") {
		t.Fatalf("shape on video track err = %v", err)
	}
	if _, _, err := ParseTLML(`<timeline width="320" height="200"><track kind="graphics"><shape at="0s" for="1s" shape="triangle"/></track></timeline>`); err == nil || !strings.Contains(err.Error(), "must be rect, ellipse, line or arrow") {
		t.Fatalf("bad shape err = %v", err)
	}
	if _, _, err := ParseTLML(`<timeline width="320" height="200"><track kind="graphics"><motion component="x" at="0s" for="1s"><param name="a" value="1"/><param name="a" value="2"/></motion></track></timeline>`); err == nil || !strings.Contains(err.Error(), "more than once") {
		t.Fatalf("duplicate param err = %v", err)
	}
	if _, _, err := ParseTLML(`<timeline width="320" height="200"><track kind="graphics"><shape at="0s" for="1s" gradient="radial-gradient(#fff, #000)"/></track></timeline>`); err == nil || !strings.Contains(err.Error(), "not a linear gradient") {
		t.Fatalf("bad gradient err = %v", err)
	}
}

func TestMotionShapeOpsAndRenderPayload(t *testing.T) {
	doc := baseDoc(t)
	next, _, err := Apply(doc, []Op{
		{"op": "add_overlay", "kind": "shape", "at": 0, "for": 2, "shape": "arrow", "fill": "#00ff00", "box": map[string]any{"x": 0.2, "y": 0.2, "w": 0.5, "h": 0.2}, "rotate": 5},
		{"op": "add_overlay", "kind": "motion", "component": "builtin/title-rise", "at": 1, "for": 4, "params": map[string]any{"headline": "Hi", "rise": 48}, "seed": 7},
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	var shape, motion *Overlay
	for ti := range next.Tracks {
		for oi := range next.Tracks[ti].Overlays {
			ov := &next.Tracks[ti].Overlays[oi]
			switch ov.Kind {
			case "shape":
				shape = ov
			case "motion":
				motion = ov
			}
		}
	}
	if shape == nil || shape.Shape != "arrow" || shape.Fill != "#00ff00" || shape.Rotate == nil || *shape.Rotate != 5 {
		t.Fatalf("shape overlay = %+v", shape)
	}
	if motion == nil || motion.ComponentID != "builtin/title-rise" || motion.Params["headline"] != "Hi" || motion.Params["rise"] != 48.0 || motion.Seed == nil || *motion.Seed != 7 {
		t.Fatalf("motion overlay = %+v", motion)
	}
	if motion.Box == nil || motion.Box.X != 0.08 || motion.Box.Y != 0.2 || motion.Box.W != 0.84 || motion.Box.H != 0.5 {
		t.Fatalf("motion default box = %+v", motion.Box)
	}
	// the render payload carries the fields the Canvas compositor reads
	payload := next.RenderOverlays("")
	kinds := map[string]map[string]any{}
	for _, item := range payload {
		kinds[item["kind"].(string)] = item
	}
	sh := kinds["shape"]
	blend, _ := sh["blendMode"].(string)
	if sh["shape"] != "arrow" || sh["fill"] != "#00ff00" || sh["rotate"] != 5.0 || blend != "" {
		t.Fatalf("shape payload = %v", sh)
	}
	box, _ := sh["box"].(map[string]any)
	if box["w"] != 0.5 {
		t.Fatalf("shape payload box = %v", box)
	}
	mo := kinds["motion"]
	params, _ := mo["params"].(map[string]any)
	mbox, _ := mo["box"].(map[string]any)
	if mo["componentId"] != "builtin/title-rise" || params["headline"] != "Hi" || mo["seed"] != 7.0 || mbox["w"] != 0.84 {
		t.Fatalf("motion payload = %v", mo)
	}

	// errors
	if _, _, err := Apply(doc, []Op{{"op": "add_overlay", "kind": "motion", "at": 0, "for": 1}}); err == nil || !strings.Contains(err.Error(), "component") {
		t.Fatalf("motion without component err = %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "add_overlay", "kind": "shape", "at": 0, "for": 1, "shape": "star"}}); err == nil || !strings.Contains(err.Error(), "rect|ellipse|line|arrow") {
		t.Fatalf("bad shape op err = %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "add_overlay", "kind": "shape", "at": 0, "for": 1, "stroke": "oops"}}); err == nil || !strings.Contains(err.Error(), "width") {
		t.Fatalf("bad stroke op err = %v", err)
	}
	// update_overlay can retune a shape/motion in place
	updated, _, err := Apply(next, []Op{
		{"op": "update_overlay", "id": shape.ID, "shape": "ellipse", "gradient": "linear-gradient(#fff, #000)", "stroke": "2px #333"},
		{"op": "update_overlay", "id": motion.ID, "params": map[string]any{"headline": "Bye"}},
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	found := false
	for ti := range updated.Tracks {
		for _, ov := range updated.Tracks[ti].Overlays {
			if ov.ID == shape.ID {
				found = true
				if ov.Shape != "ellipse" || ov.Gradient == nil || ov.Stroke == nil {
					t.Fatalf("updated shape = %+v", ov)
				}
			}
			if ov.ID == motion.ID && ov.Params["headline"] != "Bye" {
				t.Fatalf("updated motion = %+v", ov)
			}
		}
	}
	if !found {
		t.Fatal("shape overlay disappeared")
	}
}

func TestMotionSourcesAndCatalog(t *testing.T) {
	dir := t.TempDir()
	custom := filepath.Join(dir, "templates", "brand", "lower-card")
	if err := os.MkdirAll(custom, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(custom, "component.json"), []byte(`{"version":1,"three":false,"contentParams":[{"key":"title","type":"string","default":"Hello"}],"params":[{"key":"level","type":"number","min":0,"max":10,"default":1}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(custom, "component.js"), []byte("window.TimelineMotion.define({mount(){},renderFrame(){},dispose(){}})\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sources := MotionSourcesFor(dir)
	if sources["builtin/title-rise"] == nil || sources["builtin/glass-card-three"] == nil || sources["brand/lower-card"] == nil {
		t.Fatalf("sources = %v", sources)
	}
	glass := sources["builtin/glass-card-three"].(map[string]any)
	if glass["threeCode"] == nil || glass["threeCode"] == "" {
		t.Fatal("three component missing threeCode")
	}
	customSrc := sources["brand/lower-card"].(map[string]any)
	manifest, _ := customSrc["manifest"].(map[string]any)
	if customSrc["code"] == "" || manifest["version"] != 1.0 || customSrc["threeCode"] != nil {
		t.Fatalf("custom source = %v", customSrc)
	}
	ids := strings.Join(MotionComponentIDs(dir), ",")
	if !strings.Contains(ids, "builtin/title-rise") || !strings.Contains(ids, "brand/lower-card") {
		t.Fatalf("ids = %s", ids)
	}
	if manifest, ok := MotionManifestFor(dir, "brand/lower-card"); !ok || manifest["version"] != 1.0 {
		t.Fatalf("manifest lookup = %v %v", manifest, ok)
	}
}

func TestCheckMotionAndShape(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) string {
		d := filepath.Join(dir, name)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, DefaultSourceFile), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return d
	}
	okDir := write("ok", `<timeline width="640" height="360"><track kind="graphics">`+
		`<shape at="0s" for="1s" shape="ellipse" fill="#fff"/>`+
		`<motion component="builtin/title-rise" at="1s" for="2s"><param name="headline" value="hi"/><param name="rise" value="40"/></motion>`+
		`</track></timeline>`)
	if report := CheckFile(okDir); !report.OK {
		t.Fatalf("ok report = %+v", report.Issues)
	}
	badDir := write("bad", `<timeline width="640" height="360"><track kind="graphics">`+
		`<motion component="nope/missing" at="0s" for="2s"/>`+
		`<motion component="builtin/title-rise" at="0s" for="2s"><param name="headline" value="hi"/><param name="unknown" value="x"/><param name="rise" value="999"/></motion>`+
		`</track></timeline>`)
	report := CheckFile(badDir)
	codes := map[string]int{}
	for _, issue := range report.Issues {
		codes[issue.Code]++
	}
	if report.OK || codes["unknown-motion-component"] != 1 || codes["unknown-motion-param"] != 1 || codes["bad-motion-param"] != 1 {
		t.Fatalf("bad report = %+v", report.Issues)
	}
}

func TestMotionAndShapeSnapshot(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	// shape: a full-frame red rect
	shapeDoc := &Document{
		Width: 160, Height: 90, FPS: 30, Revision: 1,
		Tracks: []Track{{Kind: "graphics", Overlays: []Overlay{
			{ID: "s1", Kind: "shape", Shape: "rect", At: 0, For: 2, Fill: "#ff0000", Box: &Box{X: 0, Y: 0, W: 1, H: 1}},
		}}},
	}
	res, err := Snapshot(ctx, host, SnapshotOptions{Doc: shapeDoc, At: 1, Timeout: 60 * time.Second})
	if err != nil {
		t.Fatalf("shape snapshot: %v", err)
	}
	img, err := jpeg.Decode(bytes.NewReader(res.Image))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(80, 45).RGBA()
	if r>>8 < 0xc0 || g>>8 > 0x30 || b>>8 > 0x30 {
		t.Fatalf("shape pixel = %02x%02x%02x, want red", r>>8, g>>8, b>>8)
	}

	// motion: builtin/title-rise mounts through the motion host (needs host.fontFamily)
	motionDoc := &Document{
		Width: 320, Height: 180, FPS: 30, Revision: 1,
		Tracks: []Track{{Kind: "graphics", Overlays: []Overlay{
			{ID: "m1", Kind: "motion", ComponentID: "builtin/title-rise", At: 0, For: 4,
				Params: map[string]any{"headline": "HELLO", "accent": "#00ff00"}},
		}}},
	}
	res, err = Snapshot(ctx, host, SnapshotOptions{Doc: motionDoc, At: 1.5, Timeout: 60 * time.Second})
	if err != nil {
		t.Fatalf("motion snapshot: %v", err)
	}
	for _, warning := range res.Warnings {
		if strings.HasPrefix(warning, "motion ") {
			t.Fatalf("motion render warning: %s", warning)
		}
	}
	img, err = jpeg.Decode(bytes.NewReader(res.Image))
	if err != nil {
		t.Fatal(err)
	}
	nonBlack := 0
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y += 2 {
		for x := bounds.Min.X; x < bounds.Max.X; x += 2 {
			r, g, b, _ := img.At(x, y).RGBA()
			if r>>8 > 0x20 || g>>8 > 0x20 || b>>8 > 0x20 {
				nonBlack++
			}
		}
	}
	if nonBlack < 50 {
		t.Fatalf("motion frame looks blank (non-black samples: %d)", nonBlack)
	}
}

func TestProjectRootMotionTemplates(t *testing.T) {
	root := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "vivat.project.json"), []byte(`{"kind":"vivat.project","schemaVersion":1,"name":"P","defaultTimeline":"proj","timelines":[{"id":"proj","title":"P","path":"proj/index.tlml.html"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	writeComp := func(dir, version string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "component.json"), []byte(`{"version":`+version+`,"contentParams":[],"params":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "component.js"), []byte("// version "+version), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeComp(filepath.Join(root, "templates", "brand", "lower-card"), "1")
	cut := filepath.Join(root, "proj")
	if err := os.MkdirAll(cut, 0o755); err != nil {
		t.Fatal(err)
	}
	sources := MotionSourcesFor(cut)
	custom, ok := sources["brand/lower-card"].(map[string]any)
	if !ok || !strings.Contains(custom["code"].(string), "version 1") {
		t.Fatalf("project template missing from sources: %v", sources["brand/lower-card"])
	}
	manifest, ok := MotionManifestFor(cut, "brand/lower-card")
	if !ok || manifest["version"] != 1.0 {
		t.Fatalf("project manifest = %v %v", manifest, ok)
	}
	// A timeline-local template wins over the project-shared copy.
	writeComp(filepath.Join(cut, "templates", "brand", "lower-card"), "2")
	manifest, ok = MotionManifestFor(cut, "brand/lower-card")
	if !ok || manifest["version"] != 2.0 {
		t.Fatalf("local manifest should win: %v %v", manifest, ok)
	}
}
