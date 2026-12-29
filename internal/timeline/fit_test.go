package timeline

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTLMLFitParsePrintRoundTrip(t *testing.T) {
	src := `<timeline width="1080" height="1920" fps="30">
  <track kind="video">
    <clip id="c1" src="a.mp4" at="0s" for="2s" fit="contain"/>
    <clip id="c2" src="b.mp4" at="2s" for="2s" fit="fill"/>
    <clip id="c3" src="c.mp4" at="4s" for="2s" fit="cover"/>
  </track>
</timeline>`
	doc, _, err := ParseTLML(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	clips := doc.Tracks[0].Clips
	if clips[0].Fit != "contain" || clips[1].Fit != "fill" || clips[2].Fit != "" {
		t.Fatalf("fit = %q / %q / %q, want contain / fill / empty (cover is the default)", clips[0].Fit, clips[1].Fit, clips[2].Fit)
	}
	printed := PrintTLML(doc)
	if !strings.Contains(printed, `fit="contain"`) || !strings.Contains(printed, `fit="fill"`) {
		t.Fatalf("printed TLML missing fit:\n%s", printed)
	}
	if strings.Contains(printed, `fit="cover"`) {
		t.Fatalf("default cover should not be printed:\n%s", printed)
	}
	again, _, err := ParseTLML(printed)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	if PrintTLML(again) != printed {
		t.Fatalf("round trip mismatch:\n--- again ---\n%s\n--- printed ---\n%s", PrintTLML(again), printed)
	}
}

func TestTLMLFitRejectsUnknownValue(t *testing.T) {
	_, _, err := ParseTLML(`<timeline width="640" height="360"><track kind="video"><clip id="c1" src="a.mp4" for="1s" fit="stretch"/></track></timeline>`)
	if err == nil || !strings.Contains(err.Error(), "cover, contain or fill") {
		t.Fatalf("err = %v, want fit validation error", err)
	}
}

func TestFitOpsAndRenderClips(t *testing.T) {
	doc := baseDoc(t)
	next, _, err := Apply(doc, []Op{{"op": "add_clip", "src": "other.png", "for": 1.5, "fit": "contain"}})
	if err != nil {
		t.Fatal(err)
	}
	clips := next.Tracks[0].Clips
	added := clips[len(clips)-1]
	if added.Fit != "contain" {
		t.Fatalf("add_clip fit = %q", added.Fit)
	}
	rendered := next.RenderClips("")
	if rendered[len(rendered)-1]["fit"] != "contain" {
		t.Fatalf("RenderClips fit = %v", rendered[len(rendered)-1]["fit"])
	}
	// Clips with the default fit carry no fit field.
	if _, has := rendered[0]["fit"]; has {
		t.Fatalf("default clip unexpectedly carries fit: %v", rendered[0]["fit"])
	}

	// set_transform fit=... sets or clears fit without creating an empty transform map.
	next, _, err = Apply(next, []Op{{"op": "set_transform", "id": added.ID, "fit": "fill"}})
	if err != nil {
		t.Fatal(err)
	}
	if c := next.Tracks[0].Clips[len(clips)-1]; c.Fit != "fill" || c.Transform != nil {
		t.Fatalf("after set_transform fit=fill: %+v", c)
	}
	next, _, err = Apply(next, []Op{{"op": "set_transform", "id": added.ID, "fit": "cover"}})
	if err != nil {
		t.Fatal(err)
	}
	if c := next.Tracks[0].Clips[len(clips)-1]; c.Fit != "" {
		t.Fatalf("cover should clear fit, got %q", c.Fit)
	}

	if _, _, err := Apply(doc, []Op{{"op": "set_transform", "id": "hook", "fit": "stretch"}}); err == nil || !strings.Contains(err.Error(), "cover, contain or fill") {
		t.Fatalf("set_transform invalid fit err = %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "add_clip", "src": "other.png", "for": 1, "fit": "stretch"}}); err == nil || !strings.Contains(err.Error(), "cover, contain or fill") {
		t.Fatalf("add_clip invalid fit err = %v", err)
	}
}

// fit=contain on a source whose aspect ratio differs from the canvas is warned about; the
// default (cover) fills the frame and stays silent.
func TestCheckClipLetterbox(t *testing.T) {
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "tall.png")
	img := image.NewRGBA(image.Rect(0, 0, 768, 1344))
	f, err := os.Create(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	file := filepath.Join(dir, DefaultSourceFile)

	doc := &Document{
		Width: 1080, Height: 1920, FPS: 30, Revision: 1,
		Tracks: []Track{{ID: "video-1", Kind: "video", Clips: []Clip{{ID: "c1", Src: "tall.png", At: 0, For: 2, Fit: "contain"}}}},
	}
	if err := os.WriteFile(file, []byte(PrintTLML(doc)), 0o644); err != nil {
		t.Fatal(err)
	}
	report := CheckFile(file)
	found := false
	for _, issue := range report.Issues {
		if issue.Code == "clip-letterbox" {
			found = true
			if !strings.Contains(issue.Message, "15px") || !strings.Contains(issue.Message, "top/bottom") || !strings.Contains(issue.Message, "768x1344") {
				t.Fatalf("letterbox message = %s", issue.Message)
			}
		}
	}
	if !found {
		t.Fatalf("no clip-letterbox warning in %+v", report.Issues)
	}

	cover := &Document{
		Width: 1080, Height: 1920, FPS: 30, Revision: 1,
		Tracks: []Track{{ID: "video-1", Kind: "video", Clips: []Clip{{ID: "c1", Src: "tall.png", At: 0, For: 2}}}},
	}
	if err := os.WriteFile(file, []byte(PrintTLML(cover)), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, issue := range CheckFile(file).Issues {
		if issue.Code == "clip-letterbox" {
			t.Fatalf("default cover should not warn clip-letterbox: %s", issue.Message)
		}
	}
}
