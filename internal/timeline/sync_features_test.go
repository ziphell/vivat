package timeline

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
)

func TestMaskCombineModeParsingOpsAndPayload(t *testing.T) {
	src := `<timeline width="320" height="180" fps="30">
  <track kind="video"><clip id="c1" src="a.mp4" at="0s" for="4s"/></track>
  <mask id="m1" clip="c1" shape="ellipse" w="0.5" h="0.5" combine="intersect" opacity="0.8"/>
  <mask id="m2" clip="c1" shape="rectangle" w="0.4" h="0.4" inverted="true"/>
</timeline>`
	doc, _, err := ParseTLML(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Masks) != 2 {
		t.Fatalf("masks = %+v", doc.Masks)
	}
	if doc.Masks[0].Combine != "intersect" || doc.Masks[0].Inverted || doc.Masks[1].Combine != "subtract" || !doc.Masks[1].Inverted {
		t.Fatalf("combine parse = %+v", doc.Masks)
	}
	printed := PrintTLML(doc)
	if !strings.Contains(printed, `combine="intersect"`) || !strings.Contains(printed, `combine="subtract"`) || strings.Contains(printed, `inverted="true"`) {
		t.Fatalf("printed masks:\n%s", printed)
	}
	again, _, err := ParseTLML(printed)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again.Masks, doc.Masks) {
		t.Fatalf("mask combine round trip mismatch:\n%#v\n%#v", again.Masks, doc.Masks)
	}
	if _, _, err := ParseTLML(`<timeline width="10" height="10"><track kind="video"><clip id="c" src="a.mp4" at="0s" for="1s"/></track><mask clip="c" combine="xor"/></timeline>`); err == nil {
		t.Fatal("unknown combine must fail")
	}

	next := applyOps(t, doc, Op{"op": "set_mask", "clip": "c1", "shape": "ellipse", "combine": "subtract"})
	if m := next.MasksForClip("c1")[0]; MaskCombineOf(m) != "subtract" || !m.Inverted || m.Combine != "subtract" {
		t.Fatalf("set_mask combine = %+v", m)
	}
	legacy := applyOps(t, next, Op{"op": "set_mask", "clip": "c1", "inverted": false})
	if m := legacy.MasksForClip("c1")[0]; MaskCombineOf(m) != "add" || m.Inverted || m.Combine != "add" {
		t.Fatalf("legacy inverted=false = %+v", m)
	}
	if _, _, err := Apply(doc, []Op{{"op": "set_mask", "clip": "c1", "combine": "xor"}}); err == nil {
		t.Fatal("bad set_mask.combine must fail")
	}

	clips := doc.RenderClips("")
	var masks []map[string]any
	for _, clip := range clips {
		if clip["path"] == "a.mp4" {
			masks, _ = clip["masks"].([]map[string]any)
		}
	}
	if len(masks) != 2 || masks[0]["combine"] != "intersect" || masks[1]["combine"] != "subtract" || masks[1]["inverted"] != true {
		t.Fatalf("render payload masks = %+v", masks)
	}
}

func TestAudioEffectLowpassAndCompressorParams(t *testing.T) {
	src := `<timeline width="320" height="180" fps="30">
  <track kind="audio"><clip id="a1" src="a.mp3" at="0s" for="4s">
    <audio-effect highpass="120" lowpass="8000" bass="2" compress="true" threshold="-18" ratio="6" attack="0.01" release="0.4"/>
  </clip></track>
</timeline>`
	doc, _, err := ParseTLML(src)
	if err != nil {
		t.Fatal(err)
	}
	effect := doc.Tracks[0].Clips[0].AudioEffect
	for key, want := range map[string]float64{
		"highpass": 120, "lowpass": 8000, "bass": 2, "threshold": -18, "ratio": 6, "attack": 0.01, "release": 0.4,
	} {
		if effect[key] != want {
			t.Fatalf("audio effect %s = %v, want %v (%+v)", key, effect[key], want, effect)
		}
	}
	printed := PrintTLML(doc)
	if !strings.Contains(printed, `<audio-effect highpass="120" lowpass="8000" bass="2" compress="true" threshold="-18" ratio="6" attack="0.01" release="0.4"/>`) {
		t.Fatalf("printed audio effect:\n%s", printed)
	}

	next := applyOps(t, doc,
		Op{"op": "set_audio_effect", "id": "a1", "threshold": -18, "ratio": 6, "attack": 0.01, "release": 0.4},
		Op{"op": "set_audio_effect", "id": "a1", "lowpass": 12000},
	)
	merged := next.Tracks[0].Clips[0].AudioEffect
	if merged["lowpass"] != 12000.0 || merged["threshold"] != -18.0 || merged["ratio"] != 6.0 || merged["attack"] != 0.01 || merged["release"] != 0.4 || merged["compress"] != true {
		t.Fatalf("merged audio effect = %+v", merged)
	}
	// A low cut / high cut of 0 switches the filter off instead of failing the range check.
	unfiltered := applyOps(t, doc, Op{"op": "set_audio_effect", "id": "a1", "highpass": 0, "lowpass": 0})
	if af := unfiltered.Tracks[0].Clips[0].AudioEffect; af["highpass"] != nil || af["lowpass"] != nil {
		t.Fatalf("zero highpass/lowpass should turn the filters off: %+v", af)
	}
	for _, bad := range []Op{
		{"op": "set_audio_effect", "id": "a1", "lowpass": 100},
		{"op": "set_audio_effect", "id": "a1", "threshold": 5},
		{"op": "set_audio_effect", "id": "a1", "ratio": 0},
		{"op": "set_audio_effect", "id": "a1", "release": 5},
	} {
		if _, _, err := Apply(doc, []Op{bad}); err == nil {
			t.Fatalf("out-of-range op must fail: %+v", bad)
		}
	}
	if _, _, err := ParseTLML(`<timeline width="10" height="10"><track kind="audio"><clip src="a.mp3" at="0s" for="1s"><audio-effect lowpass="100"/></clip></track></timeline>`); err == nil {
		t.Fatal("out-of-range TLML lowpass must fail")
	}
	// Default-valued compressor parameters are dropped; explicit false keeps params off.
	plain := applyOps(t, baseDoc(t), Op{"op": "set_audio_effect", "id": "hook", "lowpass": 8000, "threshold": -24, "ratio": 4})
	if af := plain.Tracks[0].Clips[0].AudioEffect; len(af) != 1 || af["lowpass"] != 8000.0 {
		t.Fatalf("neutral compressor params should drop: %+v", af)
	}
	off := applyOps(t, baseDoc(t), Op{"op": "set_audio_effect", "id": "hook", "compress": false, "ratio": 6})
	if af := off.Tracks[0].Clips[0].AudioEffect; af["compress"] != false || af["ratio"] != 6.0 {
		t.Fatalf("explicit compress=false with params = %+v", af)
	}
}

func TestClipAnimationLayersOntoExistingKeyframes(t *testing.T) {
	doc := baseDoc(t) // hook 0..2s
	manual := applyOps(t, doc, Op{"op": "set_keyframes", "id": "hook", "keyframes": []any{
		map[string]any{"time": 0.0, "transform": map[string]any{"x": 0.1, "scale": 1.2}, "opacity": 0.8},
		map[string]any{"time": 2.0, "transform": map[string]any{"x": 0.2, "scale": 1.4}, "opacity": 1.0},
	}})
	layered := applyOps(t, manual, Op{"op": "set_clip_animation", "id": "hook", "preset": "fade-in", "inDuration": 0.5})
	frames := layered.Tracks[0].Clips[0].Keyframes
	if len(frames) != 3 {
		t.Fatalf("layered frames = %+v", frames)
	}
	// t=0 keeps the hand-made move and composes the fade's opacity 0.
	tr0 := frameTransformOf(frames[0])
	if toFloat(frames[0]["time"]) != 0 || toFloat(tr0["x"]) != 0.1 || toFloat(tr0["scale"]) != 1.2 || toFloat(frames[0]["opacity"]) != 0 {
		t.Fatalf("frame 0 = %+v", frames[0])
	}
	// t=0.5: the preset is at full opacity while the existing move interpolates halfway.
	tr1 := frameTransformOf(frames[1])
	if toFloat(frames[1]["time"]) != 0.5 || toFloat(tr1["x"]) < 0.124 || toFloat(tr1["x"]) > 0.126 || toFloat(frames[1]["opacity"]) < 0.849 || toFloat(frames[1]["opacity"]) > 0.851 {
		t.Fatalf("frame 1 = %+v", frames[1])
	}
	// t=2 holds the original end pose.
	tr2 := frameTransformOf(frames[2])
	if toFloat(frames[2]["time"]) != 2 || toFloat(tr2["x"]) != 0.2 || toFloat(tr2["scale"]) != 1.4 || toFloat(frames[2]["opacity"]) != 1 {
		t.Fatalf("frame 2 = %+v", frames[2])
	}

	replaced := applyOps(t, manual, Op{"op": "set_clip_animation", "id": "hook", "preset": "fade-in", "replaceExisting": true})
	if n := len(replaced.Tracks[0].Clips[0].Keyframes); n != 2 {
		t.Fatalf("replaceExisting frames = %d (%+v)", n, replaced.Tracks[0].Clips[0].Keyframes)
	}
	cleared := applyOps(t, layered, Op{"op": "set_clip_animation", "id": "hook", "preset": "none"})
	if cleared.Tracks[0].Clips[0].Keyframes != nil {
		t.Fatalf("none must clear keyframes: %+v", cleared.Tracks[0].Clips[0].Keyframes)
	}
}

func TestSnapshotMaskCombine(t *testing.T) {
	host, err := render.New()
	if err != nil {
		t.Skip("no Chromium available:", err)
	}
	defer host.Close()
	snapPixels := func(t *testing.T, masks string) (image.Image, color.RGBA) {
		t.Helper()
		dir := t.TempDir()
		writePNG(t, filepath.Join(dir, "red.png"), 64, 64, color.RGBA{R: 255, A: 255})
		src := `<!doctype html><meta charset="utf-8">
<script type="text/tlml" id="timeline-source">
<timeline width="64" height="64" fps="30" revision="1">
  <track kind="video" id="video-1"><clip id="c1" src="red.png" at="0s" for="2s"/></track>
  ` + masks + `
</timeline>
</script>`
		if err := os.WriteFile(filepath.Join(dir, DefaultSourceFile), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		res, err := Snapshot(ctx, host, SnapshotOptions{DocumentPath: dir, At: 0.5})
		if err != nil {
			t.Fatal(err)
		}
		img, err := jpeg.Decode(bytes.NewReader(res.Image))
		if err != nil {
			t.Fatalf("decode jpeg: %v", err)
		}
		r, g, b, _ := img.At(8, 8).RGBA()
		return img, color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8)}
	}
	isRed := func(c color.RGBA) bool { return c.R > 0xB0 && c.G < 0x50 && c.B < 0x50 }
	isBlack := func(c color.RGBA) bool { return c.R < 0x40 && c.G < 0x40 && c.B < 0x40 }

	// add full frame + intersect a top-left quarter: only that quarter stays red.
	img, topLeft := snapPixels(t, `
  <mask id="m1" clip="c1" shape="rectangle" x="0" y="0" w="1" h="1" combine="add" opacity="1"/>
  <mask id="m2" clip="c1" shape="rectangle" x="0" y="0" w="0.5" h="0.5" combine="intersect" opacity="1"/>`)
	r2, g2, b2, _ := img.At(48, 8).RGBA()
	if !isRed(topLeft) || !isBlack(color.RGBA{R: uint8(r2 >> 8), G: uint8(g2 >> 8), B: uint8(b2 >> 8)}) {
		t.Fatalf("intersect pixels: top-left=%+v top-right=(%d,%d,%d)", topLeft, r2>>8, g2>>8, b2>>8)
	}
	// add full frame + subtract the left half (legacy inverted form): right half stays red.
	img, left := snapPixels(t, `
  <mask id="m1" clip="c1" shape="rectangle" x="0" y="0" w="1" h="1" combine="add" opacity="1"/>
  <mask id="m2" clip="c1" shape="rectangle" x="0" y="0" w="0.5" h="1" inverted="true" opacity="1"/>`)
	r3, g3, b3, _ := img.At(48, 32).RGBA()
	if !isBlack(left) || !isRed(color.RGBA{R: uint8(r3 >> 8), G: uint8(g3 >> 8), B: uint8(b3 >> 8)}) {
		t.Fatalf("subtract pixels: left=%+v right=(%d,%d,%d)", left, r3>>8, g3>>8, b3>>8)
	}
}

func TestBakeToClipAndTargets(t *testing.T) {
	doc := &Document{
		Name: "预告", Width: 1080, Height: 1920, FPS: 30,
		Markers: []Marker{{ID: "m1", At: 1.5, Name: "高潮"}, {ID: "m2", At: 5, Name: "end"}},
		Masks:   []Mask{{ID: "mask-1", ClipID: "c1", Shape: "ellipse", W: 0.5, H: 0.5, Opacity: 1}},
		Tracks: []Track{
			{ID: "video-1", Kind: "video", Clips: []Clip{
				{ID: "c1", Src: "a.mp4", At: 0, For: 4, BlendMode: "screen", Effect: map[string]any{"preset": "cinema"}, Keyframes: []map[string]any{{"time": 0.0}, {"time": 4.0}}},
				{ID: "c2", Src: "b.mp4", At: 4, For: 2},
			}},
			{ID: "audio-1", Kind: "audio", Clips: []Clip{{ID: "a1", Src: "m.mp3", At: 0, For: 6}}},
			{ID: "text-1", Kind: "text", Overlays: []Overlay{{ID: "t1", Kind: "text", Text: "标题", At: 1, For: 2}}},
		},
	}
	targets := BakeTargets(doc)
	if len(targets) != 1 || targets[0].ClipID != "c1" || strings.Join(targets[0].Features, ",") != "keyframes,effect,mask,blend" {
		t.Fatalf("bake targets = %+v", targets)
	}
	report := TimelineFidelity(doc)
	if !reflect.DeepEqual(report.Bake, targets) || !strings.Contains(FormatFidelity(report), "bake-to-clip:") {
		t.Fatalf("fidelity bake = %+v\n%s", report.Bake, FormatFidelity(report))
	}

	baked, err := BakeToClip(doc, BakeOptions{Src: "exports/baked.mp4"})
	if err != nil {
		t.Fatal(err)
	}
	if baked.Name != "预告 (baked)" || len(baked.Tracks) != 1 || baked.Tracks[0].Kind != "video" || len(baked.Tracks[0].Clips) != 1 {
		t.Fatalf("baked doc = %+v", baked)
	}
	clip := baked.Tracks[0].Clips[0]
	if clip.ID != "clip-baked" || clip.Src != "exports/baked.mp4" || clip.At != 0 || clip.In != 0 || clip.For != 6 || clip.Effect != nil || len(clip.Keyframes) != 0 || clip.BlendMode != "" {
		t.Fatalf("baked clip = %+v", clip)
	}
	if len(clip.Markers) != 2 || clip.Markers[0].Time != 1.5 || clip.Markers[0].Name != "高潮" || clip.Markers[1].Time != 5 {
		t.Fatalf("baked markers = %+v", clip.Markers)
	}
	if baked.Masks != nil || baked.Markers != nil || baked.MasterFade != nil {
		t.Fatalf("baked doc kept masks/markers/fade: %+v", baked)
	}

	// A range keeps only its span and shifts markers inside it.
	ranged, err := BakeToClip(doc, BakeOptions{Src: "/abs/range.mp4", Start: 1, End: 3.5, HasRange: true, Name: "高潮片段", ClipID: "clip-highlight"})
	if err != nil {
		t.Fatal(err)
	}
	rclip := ranged.Tracks[0].Clips[0]
	if ranged.Name != "高潮片段" || rclip.ID != "clip-highlight" || rclip.For != 2.5 || len(rclip.Markers) != 1 || rclip.Markers[0].Time != 0.5 {
		t.Fatalf("ranged bake = %+v / %+v", ranged, rclip)
	}
	for _, bad := range []BakeOptions{
		{Src: "  "},
		{Src: "x.mp4", Start: 2, End: 2, HasRange: true},
		{Src: "x.mp4", Start: -1, End: 2, HasRange: true},
		{Src: "x.mp4", Start: 20, End: 30, HasRange: true},
	} {
		if _, err := BakeToClip(doc, bad); err == nil {
			t.Fatalf("bad bake options must fail: %+v", bad)
		}
	}
}

func TestAddTrackIndexAndEmptyLastVideoTrackRemoval(t *testing.T) {
	doc, _, err := ParseTLML(`<timeline width="320" height="180"><track id="video-1" kind="video"/><track id="graphics-1" kind="graphics"/></timeline>`)
	if err != nil {
		t.Fatal(err)
	}
	next, _, err := Apply(doc, []Op{{"op": "add_track", "kind": "graphics", "index": 1}})
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, tr := range next.Tracks {
		ids = append(ids, tr.ID)
	}
	if strings.Join(ids, ",") != "video-1,graphics-2,graphics-1" {
		t.Fatalf("tracks = %v", ids)
	}
	removed, _, err := Apply(next, []Op{{"op": "remove_track", "trackId": "video-1"}})
	if err != nil {
		t.Fatalf("empty last video track should be removable: %v", err)
	}
	for _, tr := range removed.Tracks {
		if tr.Kind == "video" {
			t.Fatalf("video track still present: %+v", removed.Tracks)
		}
	}
	// add_clip without a video track creates one instead of failing.
	added, _, err := Apply(removed, []Op{{"op": "add_clip", "src": "a.mp4", "for": 1}})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tr := range added.Tracks {
		if tr.Kind == "video" && len(tr.Clips) == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("add_clip did not create a video lane: %+v", added.Tracks)
	}
	// The last video track that still holds clips is still protected.
	withClip, _, err := ParseTLML(`<timeline width="320" height="180"><track id="video-1" kind="video"><clip id="c1" src="a.mp4" at="0s" for="2s"/></track></timeline>`)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Apply(withClip, []Op{{"op": "remove_track", "trackId": "video-1"}}); err == nil {
		t.Fatal("non-empty last video track must not be removable")
	}
}

func TestRenderCheckTimesCoversEveryMotionOverlay(t *testing.T) {
	src := `<timeline width="1920" height="1080" fps="30">` +
		`<track kind="video"><clip id="c1" src="a.mp4" at="0s" for="12s"/></track>` +
		`<track kind="graphics">` +
		`<motion id="m1" component="builtin/kinetic-title" at="1s" for="2s"/>` +
		`<motion id="m2" component="builtin/kinetic-title" at="7.2s" for="2.4s"/>` +
		`<motion id="m3" component="builtin/kinetic-title" at="9.6s" for="2.4s"/>` +
		`</track></timeline>`
	doc, _, err := ParseTLML(src)
	if err != nil {
		t.Fatal(err)
	}
	times, err := RenderCheckTimes(doc, RenderCheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, window := range [][2]float64{{1, 3}, {7.2, 9.6}, {9.6, 12}} {
		hit := false
		for _, at := range times {
			if at >= window[0] && at <= window[1] {
				hit = true
			}
		}
		if !hit {
			t.Fatalf("no render sample in motion window %v: %v", window, times)
		}
	}
}

func TestBuiltinMotionAssetsResolveFromTimelineBundle(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "photo.png"), []byte("PNGDATA"), 0o644); err != nil {
		t.Fatal(err)
	}
	handler := withRenderAssets(http.NotFoundHandler(), dir)
	token := base64.RawURLEncoding.EncodeToString([]byte("builtin/photo-card-3d"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/motion-files/"+token+"/assets/photo.png", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "PNGDATA" {
		t.Fatalf("builtin asset = %d %q", rec.Code, rec.Body.String())
	}
	missing := httptest.NewRecorder()
	handler.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/motion-files/"+token+"/assets/nope.png", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing builtin asset = %d", missing.Code)
	}

	// check validates builtin asset params against the timeline bundle.
	src := `<timeline width="1920" height="1080" fps="30"><track kind="graphics">` +
		`<motion id="m1" component="builtin/photo-card-3d" at="0s" for="2s">` +
		`<param name="image" value="assets/photo.png"/></motion></track></timeline>`
	doc, _, err := ParseTLML(src)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, DefaultSourceFile)
	if err := os.WriteFile(path, []byte(PrintTLML(doc)), 0o644); err != nil {
		t.Fatal(err)
	}
	if report := CheckFile(path); hasIssueCode(report, "motion-asset-missing", "") {
		t.Fatalf("existing builtin asset flagged missing: %+v", report.Issues)
	}
	if err := os.Remove(filepath.Join(dir, "assets", "photo.png")); err != nil {
		t.Fatal(err)
	}
	if report := CheckFile(path); !hasIssueCode(report, "motion-asset-missing", "") {
		t.Fatalf("missing builtin asset not flagged: %+v", report.Issues)
	}
}

func TestParticleTextFontFamilyParamValidated(t *testing.T) {
	dir := t.TempDir()
	src := `<timeline width="1920" height="1080" fps="30"><track kind="graphics">` +
		`<motion id="m1" component="builtin/particle-text" at="0s" for="4s">` +
		`<param name="text" value="HELLO"/><param name="fontFamily" value="Comic Sans MS"/></motion></track></timeline>`
	doc, _, err := ParseTLML(src)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, DefaultSourceFile)
	if err := os.WriteFile(path, []byte(PrintTLML(doc)), 0o644); err != nil {
		t.Fatal(err)
	}
	report := CheckFile(path)
	if !hasIssueCode(report, "restricted-font", "") && !hasIssueCode(report, "bad-font-family", "") {
		t.Fatalf("invalid motion fontFamily not flagged: %+v", report.Issues)
	}
}
