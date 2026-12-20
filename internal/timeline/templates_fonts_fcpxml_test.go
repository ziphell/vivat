package timeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTemplateAndFontCatalogs(t *testing.T) {
	templates := Templates()
	if len(templates) != 46 {
		t.Fatalf("templates = %d, want 46", len(templates))
	}
	if cats := TemplateCategories(); len(cats) != 5 {
		t.Fatalf("categories = %v", cats)
	}
	neon, ok := TemplateByID("neon")
	if !ok || neon.Label == "" || neon.Sample == "" || neon.Preset != "neon" || neon.Style["fontSize"] != 84.0 || neon.Box.W != 0.8 {
		t.Fatalf("neon template = %+v", neon)
	}
	if _, ok := TemplateByID("nope"); ok {
		t.Fatal("unknown template must not resolve")
	}

	fonts := SafeFonts()
	if len(fonts) != 14 || DefaultFontID() != "noto-sans-sc" {
		t.Fatalf("fonts = %d default=%q", len(fonts), DefaultFontID())
	}
	if id := ProjectFontIDOf("Noto Sans SC"); id != "noto-sans-sc" {
		t.Fatalf("ProjectFontIDOf family = %q", id)
	}
	if id := ProjectFontIDOf("思源黑体"); id != "noto-sans-sc" {
		t.Fatalf("ProjectFontIDOf alias = %q", id)
	}
	if id := ProjectFontIDOf("alibaba puhuiti 3.0"); id != "alibaba-puhuiti" {
		t.Fatalf("ProjectFontIDOf alias2 = %q", id)
	}
	if !IsRestrictedFontFamily("Microsoft YaHei") || !IsRestrictedFontFamily("微软雅黑") || !IsRestrictedFontFamily("FZHei-B01") {
		t.Fatal("restricted families must be detected")
	}
	if IsRestrictedFontFamily("Noto Sans SC") {
		t.Fatal("safe font flagged as restricted")
	}
	style := map[string]any{"fontFamily": "Noto Sans SC"}
	if err := ValidateTextStyle(style, "test"); err != nil || style["fontFamily"] != "noto-sans-sc" {
		t.Fatalf("ValidateTextStyle canonicalise: %v %v", err, style)
	}
	bad := map[string]any{"fontFamily": "微软雅黑"}
	if err := ValidateTextStyle(bad, "test"); err == nil || !strings.Contains(err.Error(), "restricted proprietary font") {
		t.Fatalf("restricted err = %v", err)
	}
	unknown := map[string]any{"fontFamily": "Comic Sans MS"}
	if err := ValidateTextStyle(unknown, "test"); err == nil || !strings.Contains(err.Error(), "not a project font id") {
		t.Fatalf("unknown font err = %v", err)
	}
	if names := OverlayPresetNames(); strings.Join(names, ",") != "label,neon,subtitle,title" {
		t.Fatalf("preset names = %v", names)
	}
	if anims := OverlayAnimationNames(); len(anims) != 7 {
		t.Fatalf("animations = %v", anims)
	}
}

func TestTemplateOpsAndFontChecks(t *testing.T) {
	doc := baseDoc(t)
	// add_overlay with a template: text comes from the sample, look from the template, stated fields win
	next, _, err := Apply(doc, []Op{
		{"op": "add_overlay", "template": "neon", "at": 0, "for": 2, "style": map[string]any{"color": "#ff0000"}},
	})
	if err != nil {
		t.Fatalf("add_overlay template: %v", err)
	}
	var ov *Overlay
	for ti := range next.Tracks {
		for oi := range next.Tracks[ti].Overlays {
			if next.Tracks[ti].Overlays[oi].Preset == "neon" {
				ov = &next.Tracks[ti].Overlays[oi]
			}
		}
	}
	if ov == nil || ov.Kind != "text" || ov.Text != "霓虹花字" || ov.Style["color"] != "#ff0000" || ov.Style["fontSize"] != 84.0 || ov.Style["bold"] != true {
		t.Fatalf("template overlay = %+v", ov)
	}
	if ov.Animation == nil || ov.Animation["preset"] != "fade" {
		t.Fatalf("template animation = %+v", ov.Animation)
	}
	if !strings.Contains(PrintTLML(next), `animation="fade"`) {
		t.Fatalf("printed TLML missing animation:\n%s", PrintTLML(next))
	}

	// add_subtitles with a template supplies preset/style/box/animation by default
	sub, _, err := Apply(doc, []Op{
		{"op": "add_subtitles", "srt": "1\n00:00:01,000 --> 00:00:02,000\nHi\n\n", "template": "neon"},
	})
	if err != nil {
		t.Fatalf("add_subtitles template: %v", err)
	}
	cue := sub.Tracks[1].Overlays[len(sub.Tracks[1].Overlays)-1]
	if cue.Preset != "neon" || cue.Style["fontSize"] != 84.0 || cue.Box == nil || cue.Box.W != 0.8 || cue.Animation == nil {
		t.Fatalf("subtitle template cue = %+v", cue)
	}
	if _, _, err := Apply(doc, []Op{{"op": "add_subtitles", "srt": "1\n00:00:01,000 --> 00:00:02,000\nHi\n\n", "template": "nope"}}); err == nil || !strings.Contains(err.Error(), "unknown text template") {
		t.Fatalf("unknown template err = %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "add_overlay", "template": "nope", "at": 0, "for": 1}}); err == nil || !strings.Contains(err.Error(), "unknown text template") {
		t.Fatalf("unknown overlay template err = %v", err)
	}

	// font policy on writes
	if _, _, err := Apply(doc, []Op{{"op": "add_overlay", "kind": "text", "text": "x", "at": 0, "for": 1, "style": map[string]any{"fontFamily": "微软雅黑"}}}); err == nil || !strings.Contains(err.Error(), "restricted proprietary font") {
		t.Fatalf("restricted style err = %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "style_subtitles", "style": map[string]any{"fontFamily": "Comic Sans MS"}}}); err == nil || !strings.Contains(err.Error(), "not a project font id") {
		t.Fatalf("bad font err = %v", err)
	}
	okDoc, _, err := Apply(doc, []Op{{"op": "style_subtitles", "style": map[string]any{"fontFamily": "思源黑体"}}})
	if err != nil {
		t.Fatalf("alias font: %v", err)
	}
	if got := okDoc.Tracks[1].Overlays[0].Style["fontFamily"]; got != "noto-sans-sc" {
		t.Fatalf("canonical font = %v", got)
	}

	// check reports font problems in hand-written TLML
	badDir := t.TempDir()
	badSrc := `<timeline width="320" height="200"><track kind="caption"><cue id="q1" at="0s" for="1s" font-family="微软雅黑">hi</cue></track><track kind="text"><title id="t1" at="0s" for="1s" font-family="Comic Sans MS">yo</title></track></timeline>`
	if err := os.WriteFile(filepath.Join(badDir, DefaultSourceFile), []byte(badSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	report := CheckFile(badDir)
	codes := map[string]bool{}
	for _, issue := range report.Issues {
		codes[issue.Code] = true
	}
	if report.OK || !codes["restricted-font"] || !codes["bad-font-family"] {
		t.Fatalf("font check report = %+v", report)
	}
}

func TestToFcpxml(t *testing.T) {
	doc := &Document{
		Name: "Demo Cut", Width: 1920, Height: 1080, FPS: 30, Revision: 1,
		Tracks: []Track{
			{ID: "video-1", Kind: "video", Clips: []Clip{
				{ID: "c1", Src: "assets/a.mp4", At: 0, In: 1, For: 2, Speed: 2}, // spine, speeded
				{ID: "c2", Src: "assets/still.png", At: 5, In: 0, For: 2},       // gap 2..5, then still
			}},
			{ID: "video-2", Kind: "video", Clips: []Clip{
				{ID: "c3", Src: "assets/overlay.mp4", At: 1, In: 0, For: 1}, // connected, lane 1
			}},
			{ID: "audio-1", Kind: "audio", Clips: []Clip{
				{ID: "c4", Src: "assets/music.mp3", At: 0, For: 6, Volume: fptr(0.4)}, // lane -1
			}},
		},
	}
	xml := ToFcpxml(doc, FcpxmlOptions{})
	for _, want := range []string{
		`<?xml version="1.0" encoding="UTF-8"?>`,
		`<fcpxml version="1.9">`,
		`<format id="r1" name="FFVideoFormat1080p30" frameDuration="1/30s" width="1920" height="1080"/>`,
		`<asset id="r2" name="a.mp4" start="0s" duration="3s" hasVideo="1" hasAudio="1" format="r1">`,
		`<media-rep kind="original-media" src="file:///assets/a.mp4"/>`,
		`<event name="Demo Cut">`,
		`<sequence format="r1" duration="7s" tcStart="0s" tcFormat="NDF" audioLayout="stereo" audioRate="48k">`,
		`<asset-clip ref="r2" offset="0s" start="1s" duration="2s" name="a.mp4">`,
		`<timept time="2s" value="4s" interp="linear"/>`, // 2s @ 2x walks 4s of source
		`<gap offset="2s" start="0s" duration="3s"/>`,
		`<asset-clip ref="r3" offset="5s" start="0s" duration="2s" name="still.png"/>`,
		`lane="1"`,
		`ref="r4"`,
		`lane="-1"`,
		`audioRole="dialogue"`,
	} {
		if !strings.Contains(xml, want) {
			t.Fatalf("FCPXML missing %q:\n%s", want, xml)
		}
	}
	// the still asset carries no audio; music is audio-only with no format attr
	if !strings.Contains(xml, `<asset id="r3" name="still.png" start="0s" duration="2s" hasVideo="1" hasAudio="0" format="r1">`) {
		t.Fatalf("still asset attrs wrong:\n%s", xml)
	}
	if !strings.Contains(xml, `<asset id="r5" name="music.mp3" start="0s" duration="6s" hasVideo="0" hasAudio="1">`) {
		t.Fatalf("music asset attrs wrong:\n%s", xml)
	}
	// connected video clip sits inside the spine asset-clip's children with a relative offset
	if !strings.Contains(xml, `<asset-clip ref="r2" offset="0s" start="1s" duration="2s" name="a.mp4">`) || !strings.Contains(xml, `<asset-clip ref="r4" lane="1" offset="1s" start="0s" duration="1s" name="overlay.mp4"/>`) {
		t.Fatalf("connected video clip placement wrong:\n%s", xml)
	}
	if !strings.HasSuffix(xml, "</fcpxml>\n") {
		t.Fatalf("FCPXML tail wrong: %q", xml[len(xml)-30:])
	}
}
