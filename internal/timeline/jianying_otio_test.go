package timeline

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"math"
	"sort"
	"strings"
	"testing"
)

func otioBaseDoc() *Document {
	return &Document{
		Name: "预告", Width: 1920, Height: 1080, FPS: 30, Revision: 1,
		Tracks: []Track{
			{ID: "video-1", Kind: "video", Clips: []Clip{{
				ID: "c1", Src: "assets/a.mp4", At: 0, For: 4, In: 0, Volume: f64p(0.8),
				Transform: map[string]any{"x": 0.1, "y": 0.2, "scale": 0.9, "rotation": 15, "flipX": true},
				Crop:      map[string]any{"x": 0.1, "y": 0.2, "w": 0.5, "h": 0.6},
			}}},
			{ID: "caption-1", Kind: "caption", Overlays: []Overlay{{
				ID: "ov1", Kind: "caption", Text: "你好", At: 0.5, For: 1.5, Preset: "subtitle",
				Style: map[string]any{"color": "#f00", "fontSize": 60.0, "bold": true},
			}}},
			{ID: "audio-1", Kind: "audio", Clips: []Clip{{
				ID: "c2", Src: "assets/music.mp3", At: 1, For: 2, Volume: f64p(0.5),
				Fade:       &Fade{FadeIn: 0.5, FadeOut: 0.25},
				Automation: []VolumePoint{{Time: 0, Value: 1}, {Time: 1, Value: 0.5}, {Time: 2, Value: 0.5}},
			}}},
		},
	}
}

func TestJianyingOtioContent(t *testing.T) {
	pkg := ToJianyingOtio(otioBaseDoc(), JianyingOtioOptions{UUID: jyTestIDs()})
	content := pkg.Content
	if content["OTIO_SCHEMA"] != "Timeline.1" || content["name"] != "预告" {
		t.Fatalf("root = %v %v", content["OTIO_SCHEMA"], content["name"])
	}
	jyMeta := asMap(t, asMap(t, content["metadata"], "metadata")["jianying"], "metadata.jianying")
	canvas := asMap(t, jyMeta["canvas"], "canvas")
	if num(t, canvas, "width") != 1920 || num(t, canvas, "height") != 1080 || canvas["ratio"] != "16:9" {
		t.Fatalf("canvas = %v", canvas)
	}
	stack := asMap(t, content["tracks"], "tracks")
	if stack["OTIO_SCHEMA"] != "Stack.1" {
		t.Fatalf("stack schema = %v", stack["OTIO_SCHEMA"])
	}
	tracks := asList(t, stack["children"], "tracks")
	if len(tracks) != 3 {
		t.Fatalf("tracks = %d", len(tracks))
	}
	kinds := []string{}
	childCounts := []int{}
	for _, raw := range tracks {
		tr := asMap(t, raw, "track")
		kinds = append(kinds, tr["kind"].(string))
		childCounts = append(childCounts, len(asList(t, tr["children"], "children")))
	}
	if strings.Join(kinds, ",") != "Video,Video,Audio" || childCounts[0] != 1 || childCounts[1] != 2 || childCounts[2] != 2 {
		t.Fatalf("tracks kinds=%v counts=%v", kinds, childCounts)
	}
	wantMedia := []JianyingOtioMediaFile{
		{Src: "assets/a.mp4", DestName: "a.mp4", ZipPath: "media/a.mp4"},
		{Src: "assets/music.mp3", DestName: "music.mp3", ZipPath: "media/music.mp3"},
	}
	if len(pkg.Media) != 2 || pkg.Media[0] != wantMedia[0] || pkg.Media[1] != wantMedia[1] {
		t.Fatalf("media = %+v", pkg.Media)
	}

	// video clip
	clip := asMap(t, asList(t, asMap(t, tracks[0], "video")["children"], "children")[0], "clip")
	if clip["OTIO_SCHEMA"] != "Clip.1" {
		t.Fatalf("clip schema = %v", clip["OTIO_SCHEMA"])
	}
	ref := asMap(t, clip["media_reference"], "media_reference")
	if ref["OTIO_SCHEMA"] != "ExternalReference.1" || ref["target_url"] != "media/a.mp4" {
		t.Fatalf("media_reference = %v", ref)
	}
	refJianying := asMap(t, asMap(t, ref["metadata"], "metadata")["jianying"], "metadata.jianying")
	if s, _ := refJianying["material_id"].(string); s == "" {
		t.Fatal("missing material_id")
	}
	sr := asMap(t, clip["source_range"], "source_range")
	if sr["OTIO_SCHEMA"] != "TimeRange.1" || num(t, asMap(t, sr["start_time"], "start"), "value") != 0 || num(t, asMap(t, sr["duration"], "duration"), "value") != 4 {
		t.Fatalf("source_range = %v", sr)
	}
	jy := asMap(t, asMap(t, clip["metadata"], "metadata")["jianying"], "jianying")
	clipBlock := asMap(t, jy["clip"], "clip")
	trBlock := asMap(t, clipBlock["transform"], "transform")
	if math.Abs(num(t, trBlock, "x")-0.2) > 1e-9 || math.Abs(num(t, trBlock, "y")+0.4) > 1e-9 {
		t.Fatalf("transform = %v", trBlock)
	}
	if sc := asMap(t, clipBlock["scale"], "scale"); num(t, sc, "x") != 0.9 || num(t, sc, "y") != 0.9 {
		t.Fatalf("scale = %v", sc)
	}
	if num(t, clipBlock, "rotation") != 15 {
		t.Fatalf("rotation = %v", clipBlock["rotation"])
	}
	if flip := asMap(t, clipBlock["flip"], "flip"); flip["horizontal"] != true || flip["vertical"] != false {
		t.Fatalf("flip = %v", flip)
	}
	crop := asMap(t, jy["crop"], "crop")
	if num(t, crop, "left") != 0.1 || num(t, crop, "top") != 0.2 || math.Abs(num(t, crop, "right")-0.6) > 1e-9 || math.Abs(num(t, crop, "bottom")-0.8) > 1e-9 {
		t.Fatalf("crop = %v", crop)
	}
	if math.Abs(num(t, jy, "volume")-0.8) > 1e-9 {
		t.Fatalf("volume = %v", jy["volume"])
	}
	if _, has := jy["speed"]; has {
		t.Fatalf("speed should be omitted, got %v", jy["speed"])
	}

	// audio track: gap then clip with fade + volume keyframes
	audio := asMap(t, tracks[2], "audio")
	audioChildren := asList(t, audio["children"], "children")
	gap := asMap(t, audioChildren[0], "gap")
	if gap["OTIO_SCHEMA"] != "Gap.1" || num(t, asMap(t, asMap(t, gap["source_range"], "range")["duration"], "duration"), "value") != 1 {
		t.Fatalf("gap = %v", gap)
	}
	aclip := asMap(t, audioChildren[1], "audio clip")
	asr := asMap(t, aclip["source_range"], "source_range")
	if num(t, asMap(t, asr["start_time"], "start"), "value") != 0 || num(t, asMap(t, asr["duration"], "duration"), "value") != 2 {
		t.Fatalf("audio source_range = %v", asr)
	}
	ajy := asMap(t, asMap(t, aclip["metadata"], "metadata")["jianying"], "jianying")
	if math.Abs(num(t, ajy, "volume")-0.5) > 1e-9 || num(t, ajy, "fade_in_us") != 500_000 || num(t, ajy, "fade_out_us") != 250_000 {
		t.Fatalf("audio jianying = %v", ajy)
	}
	vk := asList(t, asMap(t, ajy["keyframes"], "keyframes")["volume"], "volume keyframes")
	if len(vk) != 3 {
		t.Fatalf("volume keyframes = %v", vk)
	}
	wantTimes := []float64{0, 1_000_000, 1_999_999}
	wantVals := []float64{0.5, 0.25, 0.25}
	for i, raw := range vk {
		p := asMap(t, raw, "point")
		if num(t, p, "time_us") != wantTimes[i] || math.Abs(num(t, p, "value")-wantVals[i]) > 1e-9 {
			t.Fatalf("volume point %d = %v", i, p)
		}
	}

	// text becomes a MissingReference with editable text, style and position
	textTrack := asMap(t, tracks[1], "text track")
	textChildren := asList(t, textTrack["children"], "children")
	tclip := asMap(t, textChildren[1], "text clip")
	if num(t, asMap(t, asMap(t, tclip["source_range"], "range")["duration"], "duration"), "value") != 1.5 {
		t.Fatalf("text source_range = %v", tclip["source_range"])
	}
	tref := asMap(t, tclip["media_reference"], "media_reference")
	if tref["OTIO_SCHEMA"] != "MissingReference.1" {
		t.Fatalf("text reference schema = %v", tref["OTIO_SCHEMA"])
	}
	tjy := asMap(t, asMap(t, tref["metadata"], "metadata")["jianying"], "jianying")
	if tjy["text"] != "你好" || math.Abs(num(t, tjy, "font_size")-20) > 1e-9 || tjy["text_color"] != "#FF0000" || tjy["alignment"] != "center" || math.Abs(num(t, tjy, "bold_width")-0.008) > 1e-9 {
		t.Fatalf("text material = %v", tjy)
	}
	if s, _ := tjy["material_id"].(string); s == "" {
		t.Fatal("text material_id missing")
	}
	tclipBlock := asMap(t, asMap(t, asMap(t, tclip["metadata"], "metadata")["jianying"], "jianying")["clip"], "clip")
	if _, ok := tclipBlock["transform"].(map[string]any); !ok {
		t.Fatalf("text clip block = %v", tclipBlock)
	}
	if sc := asMap(t, tclipBlock["scale"], "scale"); num(t, sc, "x") != 1 || num(t, sc, "y") != 1 {
		t.Fatalf("text scale = %v", sc)
	}
}

func TestJianyingOtioLanesSpeedFreezeImages(t *testing.T) {
	// overlapping text overlays → separate Video lanes
	doc := &Document{Name: "预告", Width: 1920, Height: 1080, FPS: 30, Tracks: []Track{{
		Kind: "caption", Overlays: []Overlay{
			{Kind: "text", Text: "第一句", At: 0, For: 2},
			{Kind: "text", Text: "第二句", At: 1, For: 2},
		},
	}}}
	pkg := ToJianyingOtio(doc, JianyingOtioOptions{UUID: jyTestIDs()})
	tracks := asList(t, asMap(t, pkg.Content["tracks"], "tracks")["children"], "children")
	if len(tracks) != 2 {
		t.Fatalf("text lanes = %d", len(tracks))
	}
	for _, raw := range tracks {
		if asMap(t, raw, "track")["kind"] != "Video" {
			t.Fatalf("lane kind = %v", asMap(t, raw, "track")["kind"])
		}
	}

	// speed keeps the source window and scales playback: 2s timeline @2x uses 4s source
	speedDoc := &Document{Name: "预告", Width: 1920, Height: 1080, FPS: 30, Tracks: []Track{{
		Kind: "video", Clips: []Clip{{Src: "assets/a.mp4", At: 0, For: 2, In: 0, Speed: 2}},
	}}}
	sp := ToJianyingOtio(speedDoc, JianyingOtioOptions{UUID: jyTestIDs()})
	spClip := asMap(t, asList(t, asMap(t, asList(t, asMap(t, sp.Content["tracks"], "tracks")["children"], "tracks")[0], "track")["children"], "children")[0], "clip")
	spJy := asMap(t, asMap(t, spClip["metadata"], "metadata")["jianying"], "jianying")
	if num(t, spJy, "speed") != 2 || num(t, asMap(t, asMap(t, spClip["source_range"], "range")["duration"], "duration"), "value") != 4 {
		t.Fatalf("speed clip = %v source=%v", spJy, spClip["source_range"])
	}

	// held frame approximates with the protocol minimum speed
	freezeDoc := &Document{Name: "预告", Width: 1920, Height: 1080, FPS: 30, Tracks: []Track{{
		Kind: "video", Clips: []Clip{
			{Src: "assets/a.mp4", At: 0, For: 2},
			{Src: "assets/a.mp4", At: 2, For: 1.5, In: 2, Freeze: true},
		},
	}}}
	fp := ToJianyingOtio(freezeDoc, JianyingOtioOptions{UUID: jyTestIDs()})
	fclips := asList(t, asMap(t, asList(t, asMap(t, fp.Content["tracks"], "tracks")["children"], "tracks")[0], "track")["children"], "children")
	var freeze map[string]any
	for _, raw := range fclips {
		clip := asMap(t, raw, "clip")
		md, _ := clip["metadata"].(map[string]any)
		jy, _ := md["jianying"].(map[string]any)
		if jy != nil && jy["speed"] == 0.1 {
			freeze = clip
		}
	}
	if freeze == nil {
		t.Fatal("no freeze clip at speed 0.1")
	}
	if got := num(t, asMap(t, asMap(t, freeze["source_range"], "range")["duration"], "duration"), "value"); math.Abs(got-0.15) > 1e-9 {
		t.Fatalf("freeze source duration = %v, want 0.15", got)
	}
	if !strings.Contains(strings.Join(fp.Warnings, "\n"), "定格") {
		t.Fatalf("warnings = %v", fp.Warnings)
	}

	// images are display-time clips with visual edits and no speed/volume
	imgDoc := &Document{Name: "预告", Width: 1920, Height: 1080, FPS: 30, Tracks: []Track{{
		Kind: "video", Clips: []Clip{{Src: "assets/poster.png", At: 0, For: 2, In: 0,
			Crop: map[string]any{"x": 0.0, "y": 0.0, "w": 0.5, "h": 1.0}}},
	}}}
	ip := ToJianyingOtio(imgDoc, JianyingOtioOptions{UUID: jyTestIDs()})
	icl := asMap(t, asList(t, asMap(t, asList(t, asMap(t, ip.Content["tracks"], "tracks")["children"], "tracks")[0], "track")["children"], "children")[0], "clip")
	isr := asMap(t, icl["source_range"], "range")
	if num(t, asMap(t, isr["start_time"], "start"), "value") != 0 || num(t, asMap(t, isr["duration"], "duration"), "value") != 2 {
		t.Fatalf("image source_range = %v", isr)
	}
	ijy := asMap(t, asMap(t, icl["metadata"], "metadata")["jianying"], "jianying")
	if crop := asMap(t, ijy["crop"], "crop"); num(t, crop, "left") != 0 || num(t, crop, "top") != 0 || num(t, crop, "right") != 0.5 || num(t, crop, "bottom") != 1 {
		t.Fatalf("image crop = %v", crop)
	}
	if _, has := ijy["speed"]; has {
		t.Fatalf("image speed should be omitted: %v", ijy["speed"])
	}
	if _, has := ijy["volume"]; has {
		t.Fatalf("image volume should be omitted: %v", ijy["volume"])
	}
}

func otioFirstClip(t *testing.T, doc *Document, opts JianyingOtioOptions) (map[string]any, *JianyingOtioPackage) {
	t.Helper()
	pkg := ToJianyingOtio(doc, opts)
	tracks := asList(t, asMap(t, pkg.Content["tracks"], "tracks")["children"], "children")
	children := asList(t, asMap(t, tracks[0], "track")["children"], "children")
	return asMap(t, children[0], "clip"), pkg
}

func TestJianyingOtioKeyframesWarningsCoverNames(t *testing.T) {
	// transform keyframes → linear X/Y/scale/rotation points + lost-curve warnings
	kfDoc := &Document{Name: "预告", Width: 1920, Height: 1080, FPS: 30, Tracks: []Track{{
		Kind: "video", Clips: []Clip{{Src: "assets/a.mp4", At: 0, For: 4, In: 0, Keyframes: []map[string]any{
			{"time": 0.0, "transform": map[string]any{"x": 0.0, "y": 0.0, "scale": 1.0, "rotation": 0.0, "radius": 0.0}},
			{"time": 3.5, "transform": map[string]any{"x": 0.5, "y": 0.1, "scale": 1.2, "rotation": 15.0, "radius": 0.0}, "opacity": 0.5, "easing": "ease-in-out"},
		}}},
	}}}
	clip, pkg := otioFirstClip(t, kfDoc, JianyingOtioOptions{UUID: jyTestIDs()})
	kf := asMap(t, asMap(t, asMap(t, clip["metadata"], "metadata")["jianying"], "jianying")["keyframes"], "keyframes")
	tx := asList(t, asMap(t, kf["transform"], "transform")["x"], "transform.x")
	ty := asList(t, asMap(t, kf["transform"], "transform")["y"], "transform.y")
	if len(tx) != 2 || num(t, asMap(t, tx[0], "x0"), "value") != 0 || num(t, asMap(t, tx[1], "x1"), "value") != 1 || num(t, asMap(t, tx[1], "x1"), "time_us") != 3_500_000 {
		t.Fatalf("transform.x = %v", tx)
	}
	if len(ty) != 2 || num(t, asMap(t, ty[0], "y0"), "value") != 0 || math.Abs(num(t, asMap(t, ty[1], "y1"), "value")+0.2) > 1e-9 {
		t.Fatalf("transform.y = %v", ty)
	}
	sx := asList(t, asMap(t, kf["scale"], "scale")["x"], "scale.x")
	if math.Abs(num(t, asMap(t, sx[len(sx)-1], "last"), "value")-1.2) > 1e-9 {
		t.Fatalf("scale.x last = %v", sx[len(sx)-1])
	}
	rot := asList(t, kf["rotation"], "rotation")
	if math.Abs(num(t, asMap(t, rot[len(rot)-1], "last"), "value")-15) > 1e-9 {
		t.Fatalf("rotation last = %v", rot[len(rot)-1])
	}
	warnText := strings.Join(pkg.Warnings, "\n")
	if !strings.Contains(warnText, "关键帧缓动") || !strings.Contains(warnText, "透明度动画") {
		t.Fatalf("warnings = %v", pkg.Warnings)
	}

	// things that need resource IDs / have no protocol field are reported
	warnDoc := &Document{
		Name: "预告", Width: 1920, Height: 1080, FPS: 30,
		Markers: []Marker{{ID: "mk1", At: 1, Name: "标记"}},
		Masks:   []Mask{{ID: "mask1", ClipID: "c1", Shape: "ellipse", X: 0.2, Y: 0.2, W: 0.5, H: 0.5, Opacity: 1}},
		Tracks: []Track{
			{Kind: "video", Clips: []Clip{
				{ID: "c1", Src: "assets/a.mp4", At: 0, For: 4, Effect: map[string]any{"preset": "cinema"}},
				{ID: "c2", Src: "assets/b.mp4", At: 4, For: 2, Transition: map[string]any{"kind": "crossfade", "duration": 0.4}},
			}},
			{Kind: "graphics", Overlays: []Overlay{
				{Kind: "media", Src: "assets/face.mp4", At: 0, For: 1},
				{Kind: "text", Text: "动画", At: 0, For: 1, Animation: map[string]any{"preset": "fade"}},
			}},
		},
	}
	wp := ToJianyingOtio(warnDoc, JianyingOtioOptions{UUID: jyTestIDs()})
	w := strings.Join(wp.Warnings, "\n")
	for _, want := range []string{"转场", "调色与滤镜", "蒙版", "时间线标记", "画中画", "文字动画"} {
		if !strings.Contains(w, want) {
			t.Fatalf("warnings missing %q: %v", want, wp.Warnings)
		}
	}

	// media names are unique and safe inside the package
	nameDoc := &Document{Name: "预告", Width: 1920, Height: 1080, FPS: 30, Tracks: []Track{{
		Kind: "video", Clips: []Clip{
			{Src: "assets/a.mp4", At: 0, For: 1},
			{Src: "other/a.mp4", At: 2, For: 1},
		},
	}}}
	np := ToJianyingOtio(nameDoc, JianyingOtioOptions{UUID: jyTestIDs()})
	if len(np.Media) != 2 || np.Media[0].DestName != "a.mp4" || np.Media[1].DestName != "a_2.mp4" {
		t.Fatalf("media names = %+v", np.Media)
	}
	clips := asList(t, asMap(t, asList(t, asMap(t, np.Content["tracks"], "tracks")["children"], "tracks")[0], "track")["children"], "children")
	urls := []string{}
	for _, raw := range clips {
		c := asMap(t, raw, "child")
		if c["OTIO_SCHEMA"] == "Clip.1" {
			urls = append(urls, asMap(t, c["media_reference"], "ref")["target_url"].(string))
		}
	}
	if strings.Join(urls, ",") != "media/a.mp4,media/a_2.mp4" {
		t.Fatalf("target urls = %v", urls)
	}

	// cover declared as extra image reference named by material id
	cp := ToJianyingOtio(otioBaseDoc(), JianyingOtioOptions{UUID: jyTestIDs(), Cover: "cover.jpg"})
	cjy := asMap(t, asMap(t, cp.Content["metadata"], "metadata")["jianying"], "jianying")
	coverID, _ := cjy["cover"].(string)
	refs := asList(t, cjy["media_references"], "media_references")
	if coverID == "" || len(refs) != 1 {
		t.Fatalf("cover metadata = %v", cjy)
	}
	ref0 := asMap(t, refs[0], "ref")
	if ref0["OTIO_SCHEMA"] != "ExternalReference.1" || ref0["target_url"] != "media/cover.jpg" || asMap(t, asMap(t, ref0["metadata"], "metadata")["jianying"], "jianying")["material_id"] != coverID {
		t.Fatalf("cover ref = %v", ref0)
	}
	found := false
	for _, f := range cp.Media {
		if f == (JianyingOtioMediaFile{Src: "cover.jpg", DestName: "cover.jpg", ZipPath: "media/cover.jpg"}) {
			found = true
		}
	}
	if !found {
		t.Fatalf("cover media missing: %+v", cp.Media)
	}
}

func TestBuildOtioz(t *testing.T) {
	pkg := ToJianyingOtio(otioBaseDoc(), JianyingOtioOptions{UUID: jyTestIDs()})
	data, err := BuildOtioz(pkg.Content, []OtiozMediaEntry{
		{ZipPath: "media/a.mp4", Data: []byte{1, 2, 3}},
		{ZipPath: "media/music.mp3", Data: []byte{4, 5}},
	})
	if err != nil {
		t.Fatalf("BuildOtioz: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "content.otio,media/a.mp4,media/music.mp3" {
		t.Fatalf("zip entries = %v", names)
	}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(rc)
		_ = rc.Close()
		switch f.Name {
		case "content.otio":
			var parsed map[string]any
			if err := json.Unmarshal(raw, &parsed); err != nil || parsed["OTIO_SCHEMA"] != "Timeline.1" {
				t.Fatalf("content.otio = %s (%v)", string(raw), err)
			}
			if !bytes.Contains(raw, []byte("\n  \"OTIO_SCHEMA\"")) {
				t.Fatalf("content.otio is not pretty-printed: %s", string(raw[:80]))
			}
		case "media/a.mp4":
			if string(raw) != string([]byte{1, 2, 3}) || f.Method != zip.Store {
				t.Fatalf("media/a.mp4 = %v method=%d", raw, f.Method)
			}
		case "media/music.mp3":
			if string(raw) != string([]byte{4, 5}) {
				t.Fatalf("media/music.mp3 = %v", raw)
			}
		}
	}
}
