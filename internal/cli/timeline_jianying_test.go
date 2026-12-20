package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeJianyingTestTimeline(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "cut")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.mp4"), []byte("fake-video-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := `<timeline width="640" height="360" fps="30">` +
		`<track id="v1" kind="video"><clip id="c1" src="a.mp4" at="0s" for="2s"/></track>` +
		`<track id="cap1" kind="caption"><cue id="q1" at="0s" for="1s" preset="subtitle">你好</cue></track>` +
		`</timeline>`
	if err := os.WriteFile(filepath.Join(dir, "index.tlml.html"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestTimelineJianyingCLI(t *testing.T) {
	dir := writeJianyingTestTimeline(t)
	var out, errb bytes.Buffer

	// draft JSON without writing
	if code := run([]string{"timeline", "jianying", dir, "--name", "预告", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("jianying json: %d %s", code, errb.String())
	}
	var payload struct {
		Format    string `json:"format"`
		OK        bool   `json:"ok"`
		Flavor    string `json:"flavor"`
		DraftName string `json:"draftName"`
		Content   struct {
			Version int `json:"version"`
			Tracks  []struct {
				Type string `json:"type"`
			} `json:"tracks"`
			Platform struct {
				AppID int `json:"app_id"`
			} `json:"platform"`
		} `json:"content"`
		Meta struct {
			DraftName string `json:"draft_name"`
			Duration  int64  `json:"tm_duration"`
		} `json:"meta"`
		Media []struct {
			Src      string `json:"src"`
			DestName string `json:"destName"`
		} `json:"media"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if payload.Format != "vivat.cli-timeline-jianying@1" || !payload.OK || payload.Flavor != "jianying" || payload.DraftName != "预告" {
		t.Fatalf("payload = %+v", payload)
	}
	if payload.Content.Version != 360000 || payload.Meta.DraftName != "预告" || payload.Meta.Duration != 2_000_000 || payload.Content.Platform.AppID != 3704 {
		t.Fatalf("draft fields = %+v meta=%+v", payload.Content, payload.Meta)
	}
	if len(payload.Content.Tracks) != 2 || payload.Content.Tracks[0].Type != "video" || payload.Content.Tracks[1].Type != "text" {
		t.Fatalf("tracks = %+v", payload.Content.Tracks)
	}
	if len(payload.Media) != 1 || payload.Media[0].Src != "a.mp4" || payload.Media[0].DestName != "a.mp4" {
		t.Fatalf("media = %+v", payload.Media)
	}

	// flavor capcut
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "jianying", dir, "--flavor", "capcut", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("capcut: %d %s", code, errb.String())
	}
	if !strings.Contains(out.String(), `"app_id": 359289`) || !strings.Contains(out.String(), `"app_source": "cc"`) {
		t.Fatalf("capcut platform = %s", out.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "jianying", dir, "--flavor", "premiere", "--json"}, &out, &errb); code != ExitUsage {
		t.Fatalf("bad flavor: %d %s", code, errb.String())
	}

	// write a draft folder
	outDir := filepath.Join(t.TempDir(), "draft-out")
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "jianying", dir, "--name", "预告", "--out", outDir, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("jianying --out: %d %s", code, errb.String())
	}
	var wrote struct {
		OK   bool   `json:"ok"`
		Path string `json:"path"`
	}
	if err := json.Unmarshal(out.Bytes(), &wrote); err != nil || !wrote.OK || wrote.Path != outDir {
		t.Fatalf("wrote = %+v (%v)", wrote, err)
	}
	for _, name := range []string{"draft_info.json", "draft_content.json", "draft_meta_info.json", "draft_settings", "timeline_layout.json"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("missing %s", name)
		}
	}
	copied, err := os.ReadFile(filepath.Join(outDir, "Resources", "a.mp4"))
	if err != nil || string(copied) != "fake-video-bytes" {
		t.Fatalf("Resources/a.mp4 = %q (%v)", string(copied), err)
	}
	// writing again into the same non-empty directory fails
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "jianying", dir, "--out", outDir}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "not empty") {
		t.Fatalf("second --out: %d %s", code, errb.String())
	}

	// jianying-otio package
	otioz := filepath.Join(t.TempDir(), "cut.otioz")
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "jianying-otio", dir, "--name", "预告", "--out", otioz, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("jianying-otio: %d %s", code, errb.String())
	}
	var otioPayload struct {
		Format   string   `json:"format"`
		OK       bool     `json:"ok"`
		Path     string   `json:"path"`
		Name     string   `json:"name"`
		Media    []string `json:"media"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(out.Bytes(), &otioPayload); err != nil || !otioPayload.OK || otioPayload.Name != "预告" || otioPayload.Path != otioz {
		t.Fatalf("otio payload = %+v (%v)", otioPayload, err)
	}
	if strings.Join(otioPayload.Media, ",") != "media/a.mp4" {
		t.Fatalf("otio media = %v", otioPayload.Media)
	}
	raw, err := os.ReadFile(otioz)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	foundContent, foundMedia := false, false
	for _, f := range zr.File {
		switch f.Name {
		case "content.otio":
			foundContent = true
			rc, _ := f.Open()
			buf := new(bytes.Buffer)
			_, _ = buf.ReadFrom(rc)
			_ = rc.Close()
			if !strings.Contains(buf.String(), `"OTIO_SCHEMA": "Timeline.1"`) || !strings.Contains(buf.String(), `"missing_reference"`) && !strings.Contains(buf.String(), `"MissingReference.1"`) {
				t.Fatalf("content.otio = %s", buf.String())
			}
		case "media/a.mp4":
			foundMedia = true
		}
	}
	if !foundContent || !foundMedia {
		t.Fatalf("zip entries missing: content=%v media=%v", foundContent, foundMedia)
	}

	// cover option adds media/cover.png
	cover := filepath.Join(t.TempDir(), "cover.png")
	if err := os.WriteFile(cover, []byte("fake-png"), 0o644); err != nil {
		t.Fatal(err)
	}
	coverOut := filepath.Join(t.TempDir(), "cover.otioz")
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "jianying-otio", dir, "--cover", cover, "--out", coverOut, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("jianying-otio --cover: %d %s", code, errb.String())
	}
	if !strings.Contains(out.String(), `media/cover.png`) {
		t.Fatalf("cover payload = %s", out.String())
	}

	// missing media → error
	if err := os.Remove(filepath.Join(dir, "a.mp4")); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "jianying-otio", dir, "--out", filepath.Join(t.TempDir(), "x.otioz")}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "could not read media") {
		t.Fatalf("missing media: %d %s", code, errb.String())
	}
}

func TestTimelineJianyingEmptyTimeline(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "empty")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.tlml.html"), []byte(`<timeline width="640" height="360"><track kind="video"/></timeline>`), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"timeline", "jianying", dir}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "no clips") {
		t.Fatalf("empty jianying: %d %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "jianying-otio", dir}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "no clips or text") {
		t.Fatalf("empty otio: %d %s", code, errb.String())
	}
}
