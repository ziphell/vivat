package timeline

import (
	"math"
	"strings"
	"testing"
)

func syntheticBeats(seconds float64) []float64 {
	const step = 0.01
	levels := make([]float64, int(seconds/step))
	for i := range levels {
		tm := float64(i) * step
		phase := math.Mod(tm, 0.5)
		switch {
		case phase < 0.05:
			levels[i] = 0.9
		case phase < 0.12:
			levels[i] = 0.05
		default:
			levels[i] = 0.002
		}
	}
	return levels
}

func duckingTestDoc(t *testing.T) *Document {
	t.Helper()
	doc, _, err := ParseTLML(`<timeline width="640" height="360" fps="30" revision="1">
  <track kind="video" id="v1"><clip id="pic" src="a.mp4" at="0s" for="6s" volume="0.5"/></track>
  <track kind="audio" id="music"><clip id="bgm" src="music.mp3" at="0s" for="6s" volume="0.8"/></track>
  <track kind="audio" id="dialogue"><clip id="vo" src="voice.mp3" at="1s" for="2s"/></track>
</timeline>`)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestApplyDuckingAndCutOnBeatsWithFakeAudio(t *testing.T) {
	levels := syntheticBeats(6.0)
	fakeAudio := func(path string, bucket float64) (*AudioLevelsResult, error) {
		// voice is loud through its whole 2s window, music/other source quiet
		if strings.Contains(path, "voice") {
			rms := make([]float64, len(levels))
			for i := range rms {
				rms[i] = 0.5
			}
			return &AudioLevelsResult{OK: true, Duration: 6, BucketSeconds: 0.01, RMS: rms}, nil
		}
		return &AudioLevelsResult{OK: true, Duration: 6, BucketSeconds: 0.01, RMS: levels}, nil
	}
	doc := duckingTestDoc(t)
	next, notes, err := ApplyWithOptions(doc, []Op{
		{"op": "apply_ducking", "id": "bgm", "sourceTrackId": "dialogue", "preset": "moderate"},
	}, ApplyOptions{AudioLevels: fakeAudio})
	if err != nil {
		t.Fatalf("apply_ducking: %v", err)
	}
	var bgm *Clip
	for ti := range next.Tracks {
		for ci := range next.Tracks[ti].Clips {
			if next.Tracks[ti].Clips[ci].ID == "bgm" {
				bgm = &next.Tracks[ti].Clips[ci]
			}
		}
	}
	if bgm == nil || bgm.Ducking == nil || bgm.Ducking.SourceTrackID != "dialogue" || bgm.Ducking.Threshold != -30 || bgm.Ducking.Reduction != 0.6 {
		t.Fatalf("ducking = %+v", bgm)
	}
	if len(bgm.Automation) < 4 {
		t.Fatalf("automation points = %+v", bgm.Automation)
	}
	lowest := 1.0
	for _, p := range bgm.Automation {
		if p.Value < lowest {
			lowest = p.Value
		}
	}
	if lowest > 0.6 {
		t.Fatalf("ducking did not lower the music: %+v", bgm.Automation)
	}
	if len(notes) != 0 {
		t.Logf("notes: %v", notes)
	}
	// errors: missing decoder, self-duck, unknown preset
	if _, _, err := Apply(doc, []Op{{"op": "apply_ducking", "id": "bgm", "sourceTrackId": "dialogue"}}); err == nil {
		t.Fatal("apply_ducking without an audio decoder must fail")
	}
	if _, _, err := ApplyWithOptions(doc, []Op{{"op": "apply_ducking", "id": "bgm", "sourceTrackId": "music"}}, ApplyOptions{AudioLevels: fakeAudio}); err == nil || !strings.Contains(err.Error(), "cannot duck itself") {
		t.Fatalf("self duck err = %v", err)
	}
	cleared, _, err := Apply(next, []Op{{"op": "clear_ducking", "id": "bgm"}})
	if err != nil {
		t.Fatal(err)
	}
	for ti := range cleared.Tracks {
		for _, c := range cleared.Tracks[ti].Clips {
			if c.ID == "bgm" && (c.Ducking != nil || c.Automation != nil) {
				t.Fatalf("clear_ducking left state: %+v", c)
			}
		}
	}

	// cut_on_beats on the 6s video clip: splits at detected beats
	cut, _, err := ApplyWithOptions(doc, []Op{{"op": "cut_on_beats", "clipId": "pic", "mode": "beats"}}, ApplyOptions{AudioLevels: fakeAudio})
	if err != nil {
		t.Fatalf("cut_on_beats: %v", err)
	}
	clips := cut.Tracks[0].Clips
	if len(clips) < 6 {
		t.Fatalf("clips after cut_on_beats = %d", len(clips))
	}
	total := 0.0
	last := 0.0
	for i, c := range clips {
		if math.Abs(c.At-last) > 1e-3 {
			t.Fatalf("clip %d starts at %v, want %v", i, c.At, last)
		}
		total += c.For
		last = c.At + c.For
	}
	if math.Abs(total-6) > 1e-3 {
		t.Fatalf("total duration = %v", total)
	}
	if _, _, err := Apply(doc, []Op{{"op": "cut_on_beats", "clipId": "pic"}}); err == nil {
		t.Fatal("cut_on_beats without an audio decoder must fail")
	}
	if _, _, err := ApplyWithOptions(doc, []Op{{"op": "cut_on_beats", "clipId": "pic", "mode": "nope"}}, ApplyOptions{AudioLevels: fakeAudio}); err == nil {
		t.Fatal("cut_on_beats with a bad mode must fail")
	}
}

func TestAutoEditOp(t *testing.T) {
	doc := baseDoc(t)
	next, notes, err := ApplyWithOptions(doc, []Op{{
		"op": "auto_edit", "trackId": "video-1", "mode": "beats",
		"beats":   []any{0.0, 1.0, 2.0, 3.0, 4.0},
		"sources": []any{map[string]any{"src": "s1.mp4", "duration": 10.0}, map[string]any{"src": "s2.mp4", "duration": 10.0}},
		"start":   0.0,
	}}, ApplyOptions{})
	if err != nil {
		t.Fatalf("auto_edit: %v", err)
	}
	clips := next.Tracks[0].Clips
	if len(clips) != 4 {
		t.Fatalf("clips = %d (%+v)", len(clips), clips)
	}
	for i, c := range clips {
		if c.At != float64(i) || c.For != 1 {
			t.Fatalf("clip %d = %+v", i, c)
		}
		wantSrc := "s1.mp4"
		if i%2 == 1 {
			wantSrc = "s2.mp4"
		}
		if !strings.HasSuffix(c.Src, wantSrc) {
			t.Fatalf("clip %d src = %q, want %s", i, c.Src, wantSrc)
		}
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "auto_edit placed 4 clip(s)") {
		t.Fatalf("notes = %v", notes)
	}

	// string sources use the probe; downbeats mode uses downbeats[]
	probed := func(path string) SourceInfo {
		return SourceInfo{Path: path, Duration: durPtr(10)}
	}
	next2, _, err := ApplyWithOptions(doc, []Op{{
		"op": "auto_edit", "trackId": "video-1", "mode": "downbeats",
		"beats":     []any{0.0, 1.0, 2.0, 3.0},
		"downbeats": []any{0.0, 2.0, 4.0},
		"sources":   []any{"a.mp4"},
	}}, ApplyOptions{BaseDir: t.TempDir(), Probe: probed})
	if err != nil {
		t.Fatalf("auto_edit downbeats: %v", err)
	}
	if len(next2.Tracks[0].Clips) != 2 {
		t.Fatalf("downbeat clips = %+v", next2.Tracks[0].Clips)
	}
	// missing probe for a string source is an error
	if _, _, err := ApplyWithOptions(doc, []Op{{
		"op": "auto_edit", "trackId": "video-1", "beats": []any{0.0, 1.0}, "sources": []any{"a.mp4"},
	}}, ApplyOptions{}); err == nil || !strings.Contains(err.Error(), "could not read how long") {
		t.Fatalf("missing probe err = %v", err)
	}
	// unknown track / non-video track / too few beats
	if _, _, err := ApplyWithOptions(doc, []Op{{"op": "auto_edit", "trackId": "nope", "beats": []any{0.0, 1.0}, "sources": []any{"a.mp4"}}}, ApplyOptions{}); err == nil {
		t.Fatal("unknown track must fail")
	}
	if _, _, err := ApplyWithOptions(doc, []Op{{"op": "auto_edit", "trackId": "caption-1", "beats": []any{0.0, 1.0}, "sources": []any{"a.mp4"}}}, ApplyOptions{}); err == nil {
		t.Fatal("caption track must fail")
	}
	if _, _, err := ApplyWithOptions(doc, []Op{{"op": "auto_edit", "trackId": "video-1", "beats": []any{0.0}, "sources": []any{"a.mp4"}}}, ApplyOptions{}); err == nil {
		t.Fatal("one beat must fail")
	}
}

func TestDetachAudioOp(t *testing.T) {
	doc := duckingTestDoc(t)
	next, notes, err := Apply(doc, []Op{{"op": "detach_audio", "id": "pic"}})
	if err != nil {
		t.Fatalf("detach_audio: %v", err)
	}
	var detached *Clip
	for _, c := range next.Tracks[1].Clips { // "music" is the first audio track
		_ = c
	}
	// the existing audio track is "music"; detached clip is appended there
	music := next.Tracks[1]
	if len(music.Clips) != 2 {
		t.Fatalf("music track clips = %+v", music.Clips)
	}
	detached = &music.Clips[1]
	if detached.Src != "a.mp4" || detached.At != 0 || detached.In != 0 || detached.For != 6 || detached.Volume == nil || *detached.Volume != 0.5 {
		t.Fatalf("detached = %+v", detached)
	}
	pic := next.Tracks[0].Clips[0]
	if !pic.Muted {
		t.Fatalf("picture clip should be muted after detach: %+v", pic)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "detached") {
		t.Fatalf("notes = %v", notes)
	}
	// detaching twice is refused
	if _, _, err := Apply(next, []Op{{"op": "detach_audio", "id": "pic"}}); err == nil || !strings.Contains(err.Error(), "already detached") {
		t.Fatalf("second detach err = %v", err)
	}
	// an audio clip cannot be detached
	if _, _, err := Apply(next, []Op{{"op": "detach_audio", "id": "bgm"}}); err == nil || !strings.Contains(err.Error(), "already a sound clip") {
		t.Fatalf("audio clip detach err = %v", err)
	}
	// no audio track at all → one is created
	onlyVideo, _, _ := ParseTLML(`<timeline width="320" height="200"><track kind="video"><clip id="v" src="a.mp4" for="3s"/></track></timeline>`)
	created, _, err := Apply(onlyVideo, []Op{{"op": "detach_audio", "id": "v"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(created.Tracks) != 2 || created.Tracks[1].Kind != "audio" || len(created.Tracks[1].Clips) != 1 {
		t.Fatalf("tracks = %+v", created.Tracks)
	}
}

func TestSetClipAnimationOp(t *testing.T) {
	doc := baseDoc(t) // hook: 0..2s, no opacity (1)
	next, _, err := Apply(doc, []Op{
		{"op": "set_clip_animation", "id": "hook", "preset": "fade-in"},
	})
	if err != nil {
		t.Fatalf("set_clip_animation: %v", err)
	}
	h := next.Tracks[0].Clips[0]
	if len(h.Keyframes) != 2 {
		t.Fatalf("fade-in keyframes = %+v", h.Keyframes)
	}
	if h.Keyframes[0]["opacity"] != 0.0 || h.Keyframes[1]["opacity"] != 1.0 || h.Keyframes[1]["easing"] != "ease-out" {
		t.Fatalf("fade-in frames = %+v", h.Keyframes)
	}
	if tr, _ := h.Keyframes[0]["transform"].(map[string]any); tr["scale"] != 1.0 || tr["x"] != 0.0 {
		t.Fatalf("frame transform = %v", h.Keyframes[0]["transform"])
	}
	slide, _, err := Apply(doc, []Op{{"op": "set_clip_animation", "id": "hook", "preset": "slide-left", "inDuration": 0.5, "distance": 0.2}})
	if err != nil {
		t.Fatal(err)
	}
	h2 := slide.Tracks[0].Clips[0]
	tr0, _ := h2.Keyframes[0]["transform"].(map[string]any)
	if len(h2.Keyframes) != 2 || tr0["x"] != 0.2 || h2.Keyframes[1]["time"] != 0.5 {
		t.Fatalf("slide-left frames = %+v", h2.Keyframes)
	}
	zoom, _, err := Apply(doc, []Op{{"op": "set_clip_animation", "id": "hook", "preset": "slow-zoom"}})
	if err != nil {
		t.Fatal(err)
	}
	hz := zoom.Tracks[0].Clips[0]
	tr1, _ := hz.Keyframes[1]["transform"].(map[string]any)
	if len(hz.Keyframes) != 2 || math.Abs(tr1["scale"].(float64)-1.08) > 1e-9 {
		t.Fatalf("slow-zoom frames = %+v", hz.Keyframes)
	}
	cleared, _, err := Apply(zoom, []Op{{"op": "set_clip_animation", "id": "hook", "preset": "none"}})
	if err != nil || cleared.Tracks[0].Clips[0].Keyframes != nil {
		t.Fatalf("clear animation: %v %+v", err, cleared.Tracks[0].Clips[0].Keyframes)
	}
	if _, _, err := Apply(doc, []Op{{"op": "set_clip_animation", "id": "hook", "preset": "wobble"}}); err == nil {
		t.Fatal("unknown preset must fail")
	}
	if _, _, err := Apply(doc, []Op{{"op": "set_clip_animation", "id": "hook", "preset": "fade", "easing": "bouncy"}}); err == nil {
		t.Fatal("unknown easing must fail")
	}
}

func TestSetOverlayFrameOpAndTLML(t *testing.T) {
	doc := baseDoc(t)
	next, _, err := Apply(doc, []Op{
		{"op": "add_overlay", "kind": "media", "src": "pip.png", "at": 0, "for": 2},
		{"op": "set_overlay_frame", "id": "ov-2", "width": 4, "color": "#111111", "radius": 2},
	})
	if err != nil {
		t.Fatalf("set_overlay_frame: %v", err)
	}
	var media *Overlay
	for ti := range next.Tracks {
		for oi := range next.Tracks[ti].Overlays {
			if next.Tracks[ti].Overlays[oi].ID == "ov-2" {
				media = &next.Tracks[ti].Overlays[oi]
			}
		}
	}
	if media == nil || media.Frame == nil || media.Frame["width"] != 4.0 || media.Frame["color"] != "#111111" || media.Frame["radius"] != 2.0 {
		t.Fatalf("frame = %+v", media)
	}
	printed := PrintTLML(next)
	if !strings.Contains(printed, `frame-width="4"`) || !strings.Contains(printed, `frame-color="#111111"`) || !strings.Contains(printed, `frame-radius="2"`) {
		t.Fatalf("printed TLML missing frame attrs:\n%s", printed)
	}
	again, _, err := ParseTLML(printed)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	found := false
	for ti := range again.Tracks {
		for _, o := range again.Tracks[ti].Overlays {
			if o.ID == "ov-2" {
				found = true
				if o.Frame == nil || o.Frame["width"] != 4.0 || o.Frame["color"] != "#111111" || o.Frame["radius"] != 2.0 {
					t.Fatalf("reparsed frame = %+v", o.Frame)
				}
			}
		}
	}
	if !found {
		t.Fatal("media overlay lost in round trip")
	}
	cleared, _, err := Apply(next, []Op{{"op": "set_overlay_frame", "id": "ov-2", "clear": true}})
	if err != nil {
		t.Fatal(err)
	}
	for ti := range cleared.Tracks {
		for _, o := range cleared.Tracks[ti].Overlays {
			if o.ID == "ov-2" && o.Frame != nil {
				t.Fatalf("frame not cleared: %+v", o.Frame)
			}
		}
	}
	// a text overlay ignores the frame
	textDoc, _, err := Apply(doc, []Op{
		{"op": "add_overlay", "kind": "text", "text": "Title", "at": 0, "for": 2},
		{"op": "set_overlay_frame", "id": "ov-2", "width": 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	for ti := range textDoc.Tracks {
		for _, o := range textDoc.Tracks[ti].Overlays {
			if o.ID == "ov-2" && o.Frame != nil {
				t.Fatalf("text overlay got a frame: %+v", o.Frame)
			}
		}
	}
}
