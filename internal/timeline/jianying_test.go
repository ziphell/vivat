package timeline

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const jyTestNow = int64(1_700_000_000_000)

func jyTestIDs() func() string {
	next := 0
	return func() string {
		next++
		s := strings.Repeat("0", 12-len(itoa(next))) + itoa(next)
		return "00000000-0000-4000-8000-" + s
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}

func f64p(v float64) *float64 { return &v }

func jyBaseDoc() *Document {
	return &Document{
		Name: "预告", Width: 1920, Height: 1080, FPS: 30, Revision: 1,
		Tracks: []Track{
			{ID: "video-1", Kind: "video", Clips: []Clip{{
				ID: "c1", Src: "assets/a.mp4", At: 0, For: 4, In: 0,
				Volume: f64p(0.8), Fade: &Fade{FadeIn: 0.5},
				Transform: map[string]any{"x": 0.1, "scale": 0.9},
			}}},
			{ID: "audio-1", Kind: "audio", Clips: []Clip{{ID: "c2", Src: "assets/music.mp3", At: 1, For: 2}}},
			{ID: "caption-1", Kind: "caption", Overlays: []Overlay{{
				ID: "ov1", Kind: "caption", Text: "你好", At: 0.5, For: 1.5, Preset: "subtitle",
			}}},
		},
	}
}

func asMap(t *testing.T, v any, what string) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("%s is not an object: %T", what, v)
	}
	return m
}

func asList(t *testing.T, v any, what string) []any {
	t.Helper()
	l, ok := v.([]any)
	if !ok {
		t.Fatalf("%s is not an array: %T", what, v)
	}
	return l
}

func num(t *testing.T, m map[string]any, key string) float64 {
	t.Helper()
	v, ok := m[key]
	if !ok {
		t.Fatalf("missing key %q in %v", key, m)
	}
	f, ok := toNumber(v)
	if !ok {
		t.Fatalf("%s is not a number: %T (%v)", key, v, v)
	}
	return f
}

func TestJianyingDraftJSON(t *testing.T) {
	draft := ToJianyingDraft(jyBaseDoc(), JianyingOptions{NowMillis: jyTestNow, UUID: jyTestIDs()})
	content := draft.Content
	if num(t, content, "version") != 360000 || content["new_version"] != "110.0.0" {
		t.Fatalf("version fields = %v %v", content["version"], content["new_version"])
	}
	canvas := asMap(t, content["canvas_config"], "canvas_config")
	if num(t, canvas, "width") != 1920 || num(t, canvas, "height") != 1080 || canvas["ratio"] != "16:9" {
		t.Fatalf("canvas_config = %v", canvas)
	}
	if num(t, content, "fps") != 30 || num(t, content, "duration") != 4_000_000 {
		t.Fatalf("fps/duration = %v %v", content["fps"], content["duration"])
	}
	if osName := asMap(t, content["platform"], "platform")["os"]; osName != "windows" {
		t.Fatalf("platform.os = %v", osName)
	}
	if num(t, draft.Meta, "tm_duration") != 4_000_000 || num(t, draft.Meta, "tm_draft_create") != 1_700_000_000_000_000 {
		t.Fatalf("meta duration/create = %v %v", draft.Meta["tm_duration"], draft.Meta["tm_draft_create"])
	}

	materials := asMap(t, content["materials"], "materials")
	videos := asList(t, materials["videos"], "videos")
	audios := asList(t, materials["audios"], "audios")
	if len(videos) != 1 || len(audios) != 1 {
		t.Fatalf("materials videos=%d audios=%d", len(videos), len(audios))
	}
	video := asMap(t, videos[0], "video material")
	if video["path"] != "a.mp4" || video["material_name"] != "a.mp4" || num(t, video, "duration") != 4_000_000 {
		t.Fatalf("video material = %v", video)
	}
	if asMap(t, audios[0], "audio material")["type"] != "extract_music" {
		t.Fatalf("audio material = %v", audios[0])
	}
	metaMaterials := asList(t, draft.Meta["draft_materials"], "draft_materials")
	entries := asList(t, asMap(t, metaMaterials[0], "draft_materials[0]")["value"], "value")
	paths := []string{}
	for _, raw := range entries {
		paths = append(paths, asMap(t, raw, "entry")["file_Path"].(string))
	}
	if strings.Join(paths, ",") != "a.mp4,music.mp3" {
		t.Fatalf("draft_materials paths = %v", paths)
	}
	if len(draft.Media) != 2 || draft.Media[0] != (JianyingMediaFile{Src: "assets/a.mp4", DestName: "a.mp4"}) || draft.Media[1] != (JianyingMediaFile{Src: "assets/music.mp3", DestName: "music.mp3"}) {
		t.Fatalf("media = %+v", draft.Media)
	}

	tracks := asList(t, content["tracks"], "tracks")
	types := []string{}
	for _, raw := range tracks {
		types = append(types, asMap(t, raw, "track")["type"].(string))
	}
	if strings.Join(types, ",") != "video,audio,text" {
		t.Fatalf("track types = %v", types)
	}
	videoTrack := asMap(t, tracks[0], "video track")
	seg := asMap(t, asList(t, videoTrack["segments"], "segments")[0], "segment")
	srcRange := asMap(t, seg["source_timerange"], "source_timerange")
	tgtRange := asMap(t, seg["target_timerange"], "target_timerange")
	if num(t, srcRange, "start") != 0 || num(t, srcRange, "duration") != 4_000_000 || num(t, tgtRange, "duration") != 4_000_000 {
		t.Fatalf("video ranges = %v %v", srcRange, tgtRange)
	}
	if math.Abs(num(t, seg, "volume")-0.8) > 1e-9 || math.Abs(num(t, seg, "last_nonzero_volume")-0.8) > 1e-9 {
		t.Fatalf("video volume = %v", seg["volume"])
	}
	clipBlock := asMap(t, seg["clip"], "clip")
	transform := asMap(t, clipBlock["transform"], "transform")
	if math.Abs(num(t, transform, "x")-0.2) > 1e-9 {
		t.Fatalf("clip.transform.x = %v", transform["x"])
	}
	if math.Abs(num(t, asMap(t, clipBlock["scale"], "scale"), "x")-0.9) > 1e-9 {
		t.Fatalf("clip.scale.x = %v", clipBlock["scale"])
	}
	if refs := asList(t, seg["extra_material_refs"], "extra refs"); len(refs) != 4 {
		t.Fatalf("extra_material_refs = %v", refs)
	}
	if len(asList(t, materials["audio_fades"], "audio_fades")) != 1 || num(t, asMap(t, asList(t, materials["audio_fades"], "audio_fades")[0], "fade"), "fade_in_duration") != 500_000 {
		t.Fatalf("audio_fades = %v", materials["audio_fades"])
	}
	if len(asList(t, materials["canvases"], "canvases")) != 1 || len(asList(t, materials["speeds"], "speeds")) != 2 {
		t.Fatalf("canvases/speeds counts wrong")
	}

	// text material + segment
	texts := asList(t, materials["texts"], "texts")
	if len(texts) != 1 {
		t.Fatalf("texts = %d", len(texts))
	}
	textMat := asMap(t, texts[0], "text material")
	if math.Abs(num(t, textMat, "text_size")-46.0/3) > 1e-9 || num(t, textMat, "alignment") != 1 {
		t.Fatalf("text material size/alignment = %v %v", textMat["text_size"], textMat["alignment"])
	}
	var rich struct {
		Text   string `json:"text"`
		Styles []struct {
			Size float64 `json:"size"`
		} `json:"styles"`
	}
	if err := json.Unmarshal([]byte(textMat["content"].(string)), &rich); err != nil || rich.Text != "你好" || math.Abs(rich.Styles[0].Size-46.0/3) > 1e-9 {
		t.Fatalf("rich text = %+v (%v)", rich, err)
	}
	textTrack := asMap(t, tracks[2], "text track")
	textSeg := asMap(t, asList(t, textTrack["segments"], "segments")[0], "text segment")
	tt := asMap(t, textSeg["target_timerange"], "target")
	if num(t, tt, "start") != 500_000 || num(t, tt, "duration") != 1_500_000 || num(t, textSeg, "render_index") != 14000 {
		t.Fatalf("text segment = %v render=%v", tt, textSeg["render_index"])
	}

	// muted audio track → volume 0
	muted := jyBaseDoc()
	muted.Tracks[1].Clips[0].Muted = true
	md := ToJianyingDraft(muted, JianyingOptions{NowMillis: jyTestNow, UUID: jyTestIDs()})
	mtracks := asList(t, md.Content["tracks"], "tracks")
	audioSeg := asMap(t, asList(t, asMap(t, mtracks[1], "audio")["segments"], "segments")[0], "seg")
	if num(t, audioSeg, "volume") != 0 {
		t.Fatalf("muted audio volume = %v", audioSeg["volume"])
	}
}

func TestJianyingDraftLanesFreezeNames(t *testing.T) {
	// overlapping overlays → two text lanes
	doc := jyBaseDoc()
	doc.Tracks[2].Overlays = append(doc.Tracks[2].Overlays,
		Overlay{ID: "ov2", Kind: "text", Text: "第二句", At: 1, For: 1},
		Overlay{ID: "ov3", Kind: "text", Text: "第三句", At: 3, For: 1},
	)
	draft := ToJianyingDraft(doc, JianyingOptions{NowMillis: jyTestNow, UUID: jyTestIDs()})
	textTracks := 0
	for _, raw := range asList(t, draft.Content["tracks"], "tracks") {
		if asMap(t, raw, "track")["type"] == "text" {
			textTracks++
		}
	}
	if textTracks != 2 {
		t.Fatalf("text tracks = %d, want 2", textTracks)
	}

	// held frame → near-zero speed segment
	freeze := &Document{Name: "预告", Width: 1920, Height: 1080, FPS: 30, Tracks: []Track{{
		Kind: "video", Clips: []Clip{
			{ID: "a", Src: "assets/a.mp4", At: 0, For: 2},
			{ID: "b", Src: "assets/a.mp4", At: 2, For: 1.5, In: 2, Freeze: true},
		},
	}}}
	fd := ToJianyingDraft(freeze, JianyingOptions{NowMillis: jyTestNow, UUID: jyTestIDs()})
	ftracks := asList(t, fd.Content["tracks"], "tracks")
	fsegs := asList(t, asMap(t, ftracks[0], "track")["segments"], "segments")
	var freezeSeg map[string]any
	for _, raw := range fsegs {
		if s := asMap(t, raw, "seg"); num(t, s, "speed") == 0.01 {
			freezeSeg = s
		}
	}
	if freezeSeg == nil {
		t.Fatal("no freeze segment at speed 0.01")
	}
	if num(t, asMap(t, freezeSeg["target_timerange"], "target"), "start") != 2_000_000 || num(t, asMap(t, freezeSeg["target_timerange"], "target"), "duration") != 1_500_000 {
		t.Fatalf("freeze target = %v", freezeSeg["target_timerange"])
	}
	if got := num(t, asMap(t, freezeSeg["source_timerange"], "source"), "duration"); got != 15_000 {
		t.Fatalf("freeze source duration = %v, want 15000", got)
	}

	// same-named sources get unique names + unsupported layers reported
	doc = jyBaseDoc()
	doc.Tracks[0].Clips = append(doc.Tracks[0].Clips, Clip{ID: "c9", Src: "other/a.mp4", At: 6, For: 1})
	doc.Tracks = append(doc.Tracks, Track{Kind: "graphics", Overlays: []Overlay{{
		ID: "m1", Kind: "media", Src: "assets/face.mp4", At: 0, For: 1, Box: &Box{X: 0.6, Y: 0.1, W: 0.2, H: 0.2},
	}}})
	nd := ToJianyingDraft(doc, JianyingOptions{NowMillis: jyTestNow, UUID: jyTestIDs()})
	names := []string{}
	for _, f := range nd.Media {
		names = append(names, f.DestName)
	}
	if strings.Join(names, ",") != "a.mp4,a_2.mp4,music.mp3" {
		t.Fatalf("destNames = %v", names)
	}
	if !strings.Contains(strings.Join(nd.Warnings, "\n"), "画中画") {
		t.Fatalf("warnings = %v", nd.Warnings)
	}
}

func TestJianyingDraftInstall(t *testing.T) {
	srcDir := t.TempDir()
	mediaPath := filepath.Join(srcDir, "a.mp4")
	if err := os.WriteFile(mediaPath, []byte("fake-mp4-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	coverPath := filepath.Join(srcDir, "cover.png")
	{
		f, err := os.Create(coverPath)
		if err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rect(0, 0, 4, 4))
		img.Set(0, 0, color.RGBA{R: 255, A: 255})
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
	}
	doc := &Document{Name: "预告", Width: 1920, Height: 1080, FPS: 30, Tracks: []Track{{
		Kind: "video", Clips: []Clip{{ID: "c1", Src: "assets/a.mp4", At: 0, For: 4}},
	}}}
	draft := ToJianyingDraft(doc, JianyingOptions{NowMillis: jyTestNow, UUID: jyTestIDs()})
	root := t.TempDir()
	outDir := filepath.Join(root, "预告")
	got, err := WriteJianyingDraft(draft, JianyingInstallOptions{
		Dir: outDir, Root: root, Register: true, CoverSrc: coverPath, NowMillis: jyTestNow,
		Resolve: func(src string) string {
			if src == "assets/a.mp4" {
				return mediaPath
			}
			return src
		},
	})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if got != outDir {
		t.Fatalf("dir = %s, want %s", got, outDir)
	}
	for _, name := range []string{
		"draft_info.json", "draft_content.json", "draft_meta_info.json",
		"draft_agency_config.json", "draft_biz_config.json", "draft_settings",
		"performance_opt_info.json", "timeline_layout.json", "draft_cover.jpg",
	} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}
	for _, sub := range []string{"Resources", "adjust_mask", "matting", "qr_upload", "smart_crop", "subdraft", "common_attachment"} {
		if info, err := os.Stat(filepath.Join(outDir, sub)); err != nil || !info.IsDir() {
			t.Fatalf("missing dir %s", sub)
		}
	}
	copiedPath := filepath.Join(outDir, "Resources", "a.mp4")
	data, err := os.ReadFile(copiedPath)
	if err != nil || string(data) != "fake-mp4-bytes" {
		t.Fatalf("Resources/a.mp4 = %q (%v)", string(data), err)
	}
	absCopied, _ := filepath.Abs(copiedPath)
	var content struct {
		Materials struct {
			Videos []struct {
				Path string `json:"path"`
			} `json:"videos"`
		} `json:"materials"`
		ID       string `json:"id"`
		Duration int64  `json:"duration"`
	}
	rawContent, err := os.ReadFile(filepath.Join(outDir, "draft_info.json"))
	if err != nil || json.Unmarshal(rawContent, &content) != nil {
		t.Fatalf("draft_info.json: %v", err)
	}
	if content.Materials.Videos[0].Path != absCopied {
		t.Fatalf("rewritten video path = %q, want %q", content.Materials.Videos[0].Path, absCopied)
	}
	var meta struct {
		DraftFoldPath  string `json:"draft_fold_path"`
		DraftRootPath  string `json:"draft_root_path"`
		DraftCover     string `json:"draft_cover"`
		MaterialsSize  int64  `json:"draft_timeline_materials_size_"`
		DraftMaterials []struct {
			Value []struct {
				FilePath  string `json:"file_Path"`
				ExtraInfo string `json:"extra_info"`
			} `json:"value"`
		} `json:"draft_materials"`
	}
	rawMeta, _ := os.ReadFile(filepath.Join(outDir, "draft_meta_info.json"))
	if err := json.Unmarshal(rawMeta, &meta); err != nil {
		t.Fatal(err)
	}
	if meta.DraftFoldPath != outDir || meta.DraftRootPath != root || meta.DraftCover != "draft_cover.jpg" || meta.MaterialsSize != int64(len("fake-mp4-bytes")) {
		t.Fatalf("meta = %+v", meta)
	}
	if meta.DraftMaterials[0].Value[0].FilePath != absCopied || meta.DraftMaterials[0].Value[0].ExtraInfo != absCopied {
		t.Fatalf("meta material paths = %+v", meta.DraftMaterials[0].Value[0])
	}
	settings, _ := os.ReadFile(filepath.Join(outDir, "draft_settings"))
	if !strings.Contains(string(settings), "real_edit_seconds=4") || !strings.Contains(string(settings), "[General]") {
		t.Fatalf("draft_settings = %q", string(settings))
	}
	var layout map[string]any
	rawLayout, _ := os.ReadFile(filepath.Join(outDir, "timeline_layout.json"))
	_ = json.Unmarshal(rawLayout, &layout)
	if layout["activeTimeline"] != content.ID {
		t.Fatalf("layout activeTimeline = %v, want %s", layout["activeTimeline"], content.ID)
	}
	var rootMeta struct {
		AllDraftStore []struct {
			DraftFoldPath string `json:"draft_fold_path"`
			DraftName     string `json:"draft_name"`
			DraftJSONFile string `json:"draft_json_file"`
			Duration      int64  `json:"tm_duration"`
		} `json:"all_draft_store"`
		DraftIDs int `json:"draft_ids"`
	}
	rawRoot, err := os.ReadFile(filepath.Join(root, "root_meta_info.json"))
	if err != nil || json.Unmarshal(rawRoot, &rootMeta) != nil {
		t.Fatalf("root_meta_info.json: %v", err)
	}
	if len(rootMeta.AllDraftStore) != 1 || rootMeta.AllDraftStore[0].DraftFoldPath != outDir || rootMeta.AllDraftStore[0].DraftName != "预告" ||
		rootMeta.AllDraftStore[0].DraftJSONFile != filepath.Join(outDir, "draft_info.json") || rootMeta.AllDraftStore[0].Duration != 4_000_000 || rootMeta.DraftIDs != 2 {
		t.Fatalf("root meta = %+v", rootMeta)
	}
	// a non-empty target directory is refused
	if _, err := WriteJianyingDraft(ToJianyingDraft(doc, JianyingOptions{NowMillis: jyTestNow}), JianyingInstallOptions{Dir: outDir}); err == nil {
		t.Fatal("writing into a non-empty directory must fail")
	}
}
