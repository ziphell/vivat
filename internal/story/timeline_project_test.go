package story

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func projectionDoc(t *testing.T) *Document {
	t.Helper()
	doc := New("雨夜", FormScript)
	return mustApply(t, doc,
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "setup", "summary": "林发现盯梢"},
		Op{"op": "add_block", "beat": "b1", "id": "s1", "kind": "shot", "framing": "特写", "movement": "缓推", "durationSec": 1.5, "text": "门缝滑进纸条"},
		Op{"op": "add_block", "beat": "b1", "id": "l1", "kind": "dialogue", "character": "lin", "text": "谁？"},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "林倚窗。"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "turn", "summary": "纸条揭示盯梢者"},
		Op{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "雨巷", "timeOfDay": "DAWN", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc2", "id": "b3", "role": "reveal", "summary": "天亮"},
		Op{"op": "add_block", "beat": "b3", "id": "a2", "kind": "action", "text": "雨停了。"},
	)
}

func TestProjectToTimeline(t *testing.T) {
	doc := projectionDoc(t)
	out := filepath.Join(t.TempDir(), "cut")
	res, err := ProjectToTimeline(doc, out, ToTimelineOptions{})
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	// Timeline: s1 1.5 + l1 1.2 + b2 card 2.0 + a2 card 1.5 = 6.2s.
	if res.Duration != 6.2 || res.Cards != 3 || res.Captions != 1 || res.Markers != 5 || res.Shots != 1 || res.Scenes != 2 || res.Beats != 3 {
		t.Fatalf("result = %+v", res)
	}
	if res.Width != 1080 || res.Height != 1920 || res.FPS != 30 {
		t.Fatalf("defaults = %+v", res)
	}

	// A single action block without shots becomes a proxy card; a beat without
	// any blocks falls back to its summary — both exist in the TLML file.
	tl, warnings, err := timeline.Load(out)
	if err != nil {
		t.Fatalf("load timeline: %v (warnings: %v)", err, warnings)
	}
	if tl.Duration() != 6.2 || len(tl.Tracks) != 2 {
		t.Fatalf("timeline duration=%v tracks=%d", tl.Duration(), len(tl.Tracks))
	}
	if len(tl.Markers) != 5 {
		t.Fatalf("markers = %+v", tl.Markers)
	}
	var textTrack, captionTrack *timeline.Track
	for i := range tl.Tracks {
		switch tl.Tracks[i].ID {
		case storyCardsTrackID:
			textTrack = &tl.Tracks[i]
		case storySubsTrackID:
			captionTrack = &tl.Tracks[i]
		}
	}
	if textTrack == nil || textTrack.Kind != "text" || captionTrack == nil || captionTrack.Kind != "caption" {
		t.Fatalf("tracks = %+v", tl.Tracks)
	}
	if len(textTrack.Overlays) != 3 || len(captionTrack.Overlays) != 1 {
		t.Fatalf("overlays text=%d caption=%d", len(textTrack.Overlays), len(captionTrack.Overlays))
	}
	card := textTrack.Overlays[0]
	if card.ID != "s1" || card.At != 0 || card.For != 1.5 || !strings.Contains(card.Text, "特写 · 缓推") || !strings.Contains(card.Text, "门缝滑进纸条") {
		t.Fatalf("shot card = %+v", card)
	}
	cap := captionTrack.Overlays[0]
	if cap.ID != "l1" || cap.At != 1.5 || cap.For != 1.2 || cap.Text != "lin：谁？" || cap.Preset != "subtitle" {
		t.Fatalf("caption = %+v", cap)
	}
	beatCard := textTrack.Overlays[1]
	if beatCard.ID != "b2" || beatCard.At != 2.7 || beatCard.For != 2 || beatCard.Text != "纸条揭示盯梢者" {
		t.Fatalf("beat card = %+v", beatCard)
	}
	proxyCard := textTrack.Overlays[2]
	if proxyCard.ID != "a2" || proxyCard.At != 4.7 || proxyCard.For != 1.5 || proxyCard.Text != "雨停了。" {
		t.Fatalf("proxy card = %+v", proxyCard)
	}
	// Markers: scene/beat anchors in order with readable names.
	if tl.Markers[0].At != 0 || !strings.HasPrefix(tl.Markers[0].Name, "sc1") || tl.Markers[1].At != 0 || !strings.Contains(tl.Markers[1].Name, "b1 [setup] 林发现盯梢") {
		t.Fatalf("markers = %+v", tl.Markers)
	}
	if tl.Markers[3].At != 4.7 || !strings.HasPrefix(tl.Markers[3].Name, "sc2") || !strings.Contains(tl.Markers[4].Name, "b3 [reveal]") {
		t.Fatalf("scene2 markers = %+v", tl.Markers)
	}
	// The projected timeline passes the timeline checks.
	if report := timeline.CheckFile(out); !report.OK {
		t.Fatalf("timeline check issues = %+v", report.Issues)
	}
	// Runtime file exists beside index.tlml.html.
	if _, err := os.Stat(filepath.Join(out, timeline.RuntimeFile)); err != nil {
		t.Fatalf("runtime file missing: %v", err)
	}

	// Overwrite protection.
	if _, err := ProjectToTimeline(doc, out, ToTimelineOptions{}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected overwrite refusal, got %v", err)
	}
	res2, err := ProjectToTimeline(doc, out, ToTimelineOptions{Force: true, Width: 1920, Height: 1080, FPS: 25, DefaultShotSeconds: 3})
	if err != nil {
		t.Fatalf("force project: %v", err)
	}
	if res.Width != 1080 || res.Height != 1920 || res.FPS != 30 || res.Revision != 1 {
		t.Fatalf("default result = %+v", res)
	}
	if res2.Width != 1920 || res2.Height != 1080 || res2.FPS != 25 || res2.Duration != 7.2 {
		t.Fatalf("force result = %+v", res2)
	}
}

func TestProjectToTimelineDurations(t *testing.T) {
	doc := New("t", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "DAY"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn"},
		Op{"op": "add_block", "beat": "b1", "id": "l1", "kind": "dialogue", "character": "a", "text": "这是一句比较长的台词用来测试时长估算"},
		Op{"op": "add_block", "beat": "b1", "id": "l2", "kind": "dialogue", "character": "b", "text": "嗯", "parenthetical": "低声"},
	)
	out := filepath.Join(t.TempDir(), "cut")
	res, err := ProjectToTimeline(doc, out, ToTimelineOptions{DefaultShotSeconds: 1})
	if err != nil {
		t.Fatal(err)
	}
	// 18 runes / 5 = 3.6s; then "嗯" 1 rune → min 1.2s.
	if res.Duration != 4.8 || res.Captions != 2 || res.Cards != 0 {
		t.Fatalf("result = %+v", res)
	}
	tl, _, err := timeline.Load(out)
	if err != nil {
		t.Fatal(err)
	}
	var caps []timeline.Overlay
	for i := range tl.Tracks {
		if tl.Tracks[i].Kind == "caption" {
			caps = tl.Tracks[i].Overlays
		}
	}
	if len(caps) != 2 {
		t.Fatalf("captions = %+v", caps)
	}
	if caps[0].For != 3.6 || caps[1].At != 3.6 || caps[1].For != 1.2 || caps[1].Text != "b（低声）：嗯" {
		t.Fatalf("captions = %+v", caps)
	}
}

func TestProjectToTimelineRefs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	docDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(docDir, "media"), 0o755); err != nil {
		t.Fatal(err)
	}
	clipFile := filepath.Join(docDir, "media", "shot.mp4")
	if err := os.WriteFile(clipFile, []byte("not-a-real-video"), 0o644); err != nil {
		t.Fatal(err)
	}
	imgFile := filepath.Join(docDir, "media", "frame.png")
	if err := os.WriteFile(imgFile, []byte("fake-png"), 0o644); err != nil {
		t.Fatal(err)
	}
	asset, err := assets.NewStore(home).PutBytes([]byte("fake-video"), "video/mp4", assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if asset.MediaType != "video" {
		t.Fatalf("asset media type = %q", asset.MediaType)
	}

	doc := New("雨夜", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "镜头混排"},
		Op{"op": "add_block", "beat": "b1", "id": "s1", "kind": "shot", "ref": "media/shot.mp4", "durationSec": 1.5, "text": "相对路径镜头"},
		Op{"op": "add_block", "beat": "b1", "id": "l1", "kind": "dialogue", "character": "lin", "text": "谁？"},
		Op{"op": "add_block", "beat": "b1", "id": "s2", "kind": "shot", "ref": "asset:" + asset.ID, "durationSec": 1.0, "text": "资产镜头"},
		Op{"op": "add_block", "beat": "b1", "id": "s3", "kind": "shot", "ref": "media/frame.png", "durationSec": 0.8, "text": "图片镜头"},
		Op{"op": "add_block", "beat": "b1", "id": "s4", "kind": "shot", "ref": "media/missing.mp4", "durationSec": 2.0, "text": "缺失素材退回文字卡"},
		Op{"op": "add_block", "beat": "b1", "id": "s5", "kind": "shot", "ref": "media/shot.mp4", "text": "无时长探测失败用默认"},
	)
	out := filepath.Join(t.TempDir(), "cut")
	res, err := ProjectToTimeline(doc, out, ToTimelineOptions{BaseDir: docDir})
	if err != nil {
		t.Fatalf("project refs: %v", err)
	}
	// s1 1.5 + l1 1.2 + s2 1.0 + s3 0.8 + s4 card 2.0 + s5 clip 2.0 (probe fails → default) = 8.5
	if res.Clips != 4 || res.Cards != 1 || res.Captions != 1 || res.Shots != 5 || res.Duration != 8.5 {
		t.Fatalf("result = %+v", res)
	}
	tl, _, err := timeline.Load(out)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var videoClips []timeline.Clip
	var cardIDs []string
	for i := range tl.Tracks {
		switch tl.Tracks[i].Kind {
		case "video":
			videoClips = append(videoClips, tl.Tracks[i].Clips...)
		case "text":
			for _, ov := range tl.Tracks[i].Overlays {
				cardIDs = append(cardIDs, ov.ID)
			}
		}
	}
	if len(videoClips) != 4 {
		t.Fatalf("video clips = %+v", videoClips)
	}
	wantSrc := []string{clipFile, "asset:" + asset.ID, imgFile, clipFile}
	wantAt := []float64{0, 2.7, 3.7, 6.5}
	wantFor := []float64{1.5, 1.0, 0.8, 2.0}
	wantID := []string{"s1", "s2", "s3", "s5"}
	for i, clip := range videoClips {
		if clip.ID != wantID[i] || clip.At != wantAt[i] || clip.For != wantFor[i] {
			t.Fatalf("clip %d = %+v", i, clip)
		}
		if wantSrc[i] == clipFile {
			if !filepath.IsAbs(clip.Src) || !strings.EqualFold(filepath.Clean(clip.Src), filepath.Clean(clipFile)) {
				t.Fatalf("clip %d src = %q, want %q", i, clip.Src, clipFile)
			}
		} else if clip.Src != wantSrc[i] {
			t.Fatalf("clip %d src = %q, want %q", i, clip.Src, wantSrc[i])
		}
	}
	if strings.Join(cardIDs, ",") != "s4" {
		t.Fatalf("text cards = %v", cardIDs)
	}
	if report := timeline.CheckFile(out); !report.OK {
		t.Fatalf("timeline check issues = %+v", report.Issues)
	}

	// refs=off turns every shot back into a text card.
	outOff := filepath.Join(t.TempDir(), "cut-off")
	resOff, err := ProjectToTimeline(doc, outOff, ToTimelineOptions{BaseDir: docDir, Refs: "off"})
	if err != nil {
		t.Fatal(err)
	}
	if resOff.Clips != 0 || resOff.Cards != 5 || resOff.Captions != 1 || resOff.Duration != 8.5 {
		t.Fatalf("refs off result = %+v", resOff)
	}
	if _, err := ProjectToTimeline(doc, filepath.Join(t.TempDir(), "bad"), ToTimelineOptions{Refs: "wat"}); err == nil || !strings.Contains(err.Error(), "refs must be auto|off") {
		t.Fatalf("bad refs mode error = %v", err)
	}
}
