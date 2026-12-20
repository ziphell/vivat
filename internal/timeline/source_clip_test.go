package timeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sourceClipDoc() *Document {
	return &Document{
		Width: 640, Height: 360, FPS: 30, Revision: 1,
		Tracks: []Track{
			{ID: "video-1", Kind: "video", Clips: []Clip{{
				ID: "c1", Src: "a.mp4", At: 5, In: 1, For: 4, Speed: 2,
			}}},
			{ID: "caption-1", Kind: "caption"},
		},
	}
}

func captionTexts(doc *Document) []string {
	out := []string{}
	for _, tr := range doc.Tracks {
		if tr.Kind != "caption" {
			continue
		}
		for _, ov := range tr.Overlays {
			out = append(out, ov.Text)
		}
	}
	return out
}

func TestAddSubtitlesSourceClipMapping(t *testing.T) {
	doc := sourceClipDoc()
	srt := "1\n00:00:00,500 --> 00:00:01,500\nearly\n\n" +
		"2\n00:00:01,000 --> 00:00:02,000\none\n\n" +
		"3\n00:00:02,000 --> 00:00:03,000\ntwo\n\n" +
		"4\n00:00:10,000 --> 00:00:11,000\noutside\n\n"
	next, _, err := Apply(doc, []Op{{"op": "add_subtitles", "srt": srt, "sourceClipId": "c1", "trackId": "caption-1"}})
	if err != nil {
		t.Fatalf("add_subtitles: %v", err)
	}
	ovs := next.Tracks[1].Overlays
	if len(ovs) != 3 {
		t.Fatalf("overlays = %d %+v", len(ovs), ovs)
	}
	// clip at=5 in=1 speed=2 uses source 1..9:
	// early 0.5-1.5 → 1..1.5 → 5..5.25; one 1-2 → 5..5.5; two 2-3 → 5.5..6
	want := []struct {
		text       string
		start, end float64
	}{
		{"early", 5, 5.25},
		{"one", 5, 5.5},
		{"two", 5.5, 6},
	}
	for i, w := range want {
		if ovs[i].Text != w.text || ovs[i].At != w.start || ovs[i].For != w.end-w.start {
			t.Fatalf("cue %d = %+v, want %+v", i, ovs[i], w)
		}
	}

	// cues[] and path inputs map the same way
	next, _, err = Apply(doc, []Op{{"op": "add_subtitles", "cues": []any{
		map[string]any{"start": 1.0, "end": 2.0, "text": "one"},
		map[string]any{"start": 4.0, "end": 4.5, "text": "late"},
	}, "sourceClipId": "c1"}})
	if err != nil {
		t.Fatalf("cues: %v", err)
	}
	ovs = next.Tracks[1].Overlays
	if len(ovs) != 2 || ovs[0].At != 5 || ovs[0].For != 0.5 || ovs[1].At != 6.5 || ovs[1].For != 0.25 {
		t.Fatalf("cues mapped = %+v", ovs)
	}
	srtPath := filepath.Join(t.TempDir(), "subs.srt")
	if err := os.WriteFile(srtPath, []byte("1\n00:00:02,000 --> 00:00:03,000\ntwo\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	next, _, err = Apply(doc, []Op{{"op": "add_subtitles", "path": srtPath, "sourceClipId": "c1"}})
	if err != nil {
		t.Fatalf("path: %v", err)
	}
	ovs = next.Tracks[1].Overlays
	if len(ovs) != 1 || ovs[0].Text != "two" || ovs[0].At != 5.5 || ovs[0].For != 0.5 {
		t.Fatalf("path mapped = %+v", ovs)
	}
	if got := strings.Join(captionTexts(next), ","); got != "two" {
		t.Fatalf("caption texts = %s", got)
	}

	// unknown clip → error naming the field
	if _, _, err := Apply(doc, []Op{{"op": "add_subtitles", "srt": srt, "sourceClipId": "missing"}}); err == nil || !strings.Contains(err.Error(), "add_subtitles.sourceClipId: no clip missing in this timeline") {
		t.Fatalf("unknown clip err = %v", err)
	}
	// no cue inside the clip's source window → error
	late := "1\n00:00:20,000 --> 00:00:21,000\nlate\n\n"
	if _, _, err := Apply(doc, []Op{{"op": "add_subtitles", "srt": late, "sourceClipId": "c1"}}); err == nil || !strings.Contains(err.Error(), "no cue falls inside clip c1's source window") {
		t.Fatalf("outside window err = %v", err)
	}
}
