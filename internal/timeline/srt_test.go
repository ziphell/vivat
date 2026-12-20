package timeline

import (
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/subtitles"
)

func srtTestDoc() *Document {
	return &Document{
		Width: 1080, Height: 1920, FPS: 30, Revision: 2,
		Tracks: []Track{
			{Kind: "video", Name: "main", Clips: []Clip{{ID: "c1", Src: "asset_abc", At: 0, For: 10}}},
			{Kind: "caption"},
		},
	}
}

func TestImportCues(t *testing.T) {
	doc := srtTestDoc()
	cues := []subtitles.Cue{
		{StartMs: 500, EndMs: 2015, Text: "Hello\nworld"},
		{StartMs: 3723004, EndMs: 3725000, Text: "   "}, // empty → skipped
		{StartMs: 4000, EndMs: 5250, Text: "Bye"},
	}
	next, notes, err := ImportCues(doc, cues, ImportCuesOptions{OffsetMs: 250})
	if err != nil {
		t.Fatal(err)
	}
	if next.Revision != 3 {
		t.Fatalf("revision = %d, want 3", next.Revision)
	}
	if doc.Revision != 2 || len(doc.Tracks[1].Overlays) != 0 {
		t.Fatalf("input document was mutated: %+v", doc.Tracks[1])
	}
	ovs := next.Tracks[1].Overlays
	if len(ovs) != 2 {
		t.Fatalf("overlays = %+v", ovs)
	}
	if ovs[0].ID != "cue_1" || ovs[0].Kind != "caption" || ovs[0].Preset != DefaultCaptionPreset || ovs[0].Text != "Hello world" {
		t.Fatalf("overlay 0 = %+v", ovs[0])
	}
	if ovs[0].At != 0.75 || ovs[0].For != 1.515 {
		t.Fatalf("overlay 0 timing = at %v for %v", ovs[0].At, ovs[0].For)
	}
	if ovs[1].ID != "cue_2" || ovs[1].At != 4.25 || ovs[1].For != 1.25 {
		t.Fatalf("overlay 1 = %+v", ovs[1])
	}
	if len(notes) == 0 || !strings.Contains(strings.Join(notes, ";"), "imported 2 cue") {
		t.Fatalf("notes = %v", notes)
	}
}

func TestImportCuesClampsNegativeAndCreatesTrack(t *testing.T) {
	doc := &Document{Width: 720, Height: 1280, Revision: 0, Tracks: []Track{{Kind: "video", Clips: []Clip{{Src: "a.mp4", At: 0, For: 4}}}}}
	next, notes, err := ImportCues(doc, []subtitles.Cue{{StartMs: 100, EndMs: 900, Text: "early"}}, ImportCuesOptions{OffsetMs: -500, Preset: "caption-box"})
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Tracks) != 2 || next.Tracks[1].Kind != "caption" {
		t.Fatalf("tracks = %+v", next.Tracks)
	}
	ov := next.Tracks[1].Overlays[0]
	if ov.At != 0 || ov.For != 0.4 || ov.Preset != "caption-box" {
		t.Fatalf("overlay = %+v", ov)
	}
	if next.Revision != 1 {
		t.Fatalf("revision = %d", next.Revision)
	}
	if !strings.Contains(strings.Join(notes, ";"), "created caption track") {
		t.Fatalf("notes = %v", notes)
	}
}

func TestImportCuesReplaceAndExport(t *testing.T) {
	doc := srtTestDoc()
	// Existing overlay on the caption track (a cue) plus a non-caption overlay that must survive.
	doc.Tracks[1].Overlays = []Overlay{
		{ID: "old1", Kind: "caption", Text: "old", At: 0, For: 1},
		{ID: "keep", Kind: "text", Text: "title", At: 0, For: 2},
	}
	first, _, err := ImportCues(doc, []subtitles.Cue{{StartMs: 1000, EndMs: 2000, Text: "one"}}, ImportCuesOptions{Replace: true})
	if err != nil {
		t.Fatal(err)
	}
	ovs := first.Tracks[1].Overlays
	if len(ovs) != 2 || ovs[0].ID != "keep" || ovs[1].ID != "cue_1" || ovs[1].Text != "one" {
		t.Fatalf("after replace = %+v", ovs)
	}
	// Import without replace keeps existing cues and keeps ids unique.
	second, _, err := ImportCues(first, []subtitles.Cue{{StartMs: 3000, EndMs: 4500, Text: "two"}}, ImportCuesOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(second.Tracks[1].Overlays); got != 3 {
		t.Fatalf("overlays after second import = %d", got)
	}
	// Export returns caption overlays only, sorted by start time.
	cues := ExportCues(second)
	if len(cues) != 2 {
		t.Fatalf("exported cues = %+v", cues)
	}
	if cues[0].Index != 1 || cues[0].StartMs != 1000 || cues[0].EndMs != 2000 || cues[0].Text != "one" {
		t.Fatalf("cue 0 = %+v", cues[0])
	}
	if cues[1].StartMs != 3000 || cues[1].EndMs != 4500 || cues[1].Text != "two" {
		t.Fatalf("cue 1 = %+v", cues[1])
	}
}

func TestSRTTLMLRoundTrip(t *testing.T) {
	doc := srtTestDoc()
	cues := []subtitles.Cue{
		{StartMs: 0, EndMs: 1500, Text: "第一句"},
		{StartMs: 1234, EndMs: 5678, Text: "second line, with comma"},
	}
	next, _, err := ImportCues(doc, cues, ImportCuesOptions{})
	if err != nil {
		t.Fatal(err)
	}
	tlml := PrintTLML(next)
	if !strings.Contains(tlml, "<cue") || !strings.Contains(tlml, "preset=\"subtitle\"") {
		t.Fatalf("TLML missing caption cue:\n%s", tlml)
	}
	back, warnings, err := ParseTLML(tlml)
	if err != nil {
		t.Fatalf("reparse: %v\n%s", err, tlml)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v", warnings)
	}
	if back.Revision != next.Revision {
		t.Fatalf("revision lost: %d vs %d", back.Revision, next.Revision)
	}
	exported := ExportCues(back)
	if len(exported) != 2 {
		t.Fatalf("exported = %+v", exported)
	}
	if exported[0].StartMs != 0 || exported[0].EndMs != 1500 || exported[0].Text != "第一句" {
		t.Fatalf("cue 0 = %+v", exported[0])
	}
	if exported[1].StartMs != 1234 || exported[1].EndMs != 5678 || exported[1].Text != "second line, with comma" {
		t.Fatalf("cue 1 = %+v", exported[1])
	}
}

func TestImportCuesErrors(t *testing.T) {
	doc := srtTestDoc()
	if _, _, err := ImportCues(doc, nil, ImportCuesOptions{}); err == nil {
		t.Fatal("expected error for no cues")
	}
	if _, _, err := ImportCues(doc, []subtitles.Cue{{StartMs: 0, EndMs: 1000, Text: "  "}}, ImportCuesOptions{}); err == nil {
		t.Fatal("expected error for cues without text")
	}
}
