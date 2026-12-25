package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func TestTimelineSRTCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var out, errb bytes.Buffer
	if code := run([]string{"timeline", "create", "cut", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("create: %d %s", code, errb.String())
	}
	var created struct {
		Dir string `json:"dir"`
	}
	if err := json.Unmarshal(out.Bytes(), &created); err != nil || created.Dir == "" {
		t.Fatalf("create json = %s (%v)", out.String(), err)
	}
	dir := created.Dir
	out.Reset()
	errb.Reset()
	srtFile := filepath.Join(t.TempDir(), "subs.srt")
	srtText := "1\n00:00:00,500 --> 00:00:02,000\nHello\n\n2\n00:00:03,000 --> 00:00:04,250\nWorld\n"
	if err := os.WriteFile(srtFile, []byte(srtText), 0o644); err != nil {
		t.Fatal(err)
	}

	// import with offset, JSON result
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "srt", "import", dir, srtFile, "--offset", "0.5", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("import: %d %s", code, errb.String())
	}
	var res struct {
		Format           string   `json:"format"`
		OK               bool     `json:"ok"`
		Action           string   `json:"action"`
		Cues             int      `json:"cues"`
		Revision         int      `json:"revision"`
		PreviousRevision int      `json:"previousRevision"`
		Written          bool     `json:"written"`
		Changed          bool     `json:"changed"`
		Notes            []string `json:"notes"`
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if res.Format != "vivat.cli-timeline-srt@1" || !res.OK || res.Action != "import" || res.Cues != 2 || res.Revision != 2 || res.PreviousRevision != 1 || !res.Written || !res.Changed {
		t.Fatalf("import payload = %+v", res)
	}

	doc, _, err := timeline.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Tracks) < 2 || doc.Tracks[1].Kind != "caption" || len(doc.Tracks[1].Overlays) != 2 {
		t.Fatalf("tracks = %+v", doc.Tracks)
	}
	if ov := doc.Tracks[1].Overlays[0]; ov.At != 1.0 || ov.For != 1.5 || ov.Text != "Hello" || ov.Preset != "subtitle" || !strings.HasPrefix(ov.ID, "cue_") {
		t.Fatalf("overlay 0 = %+v", ov)
	}
	if ov := doc.Tracks[1].Overlays[1]; ov.At != 3.5 || ov.For != 1.25 || ov.Text != "World" {
		t.Fatalf("overlay 1 = %+v", ov)
	}

	// export to stdout (JSON carries the SRT text + cues)
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "srt", "export", dir, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("export json: %d %s", code, errb.String())
	}
	var exp struct {
		OK    bool `json:"ok"`
		Count int  `json:"count"`
		Cues  []struct {
			StartMs int64  `json:"startMs"`
			EndMs   int64  `json:"endMs"`
			Text    string `json:"text"`
		} `json:"cues"`
		SRT     string `json:"srt"`
		Written bool   `json:"written"`
	}
	if err := json.Unmarshal(out.Bytes(), &exp); err != nil {
		t.Fatalf("export json: %v\n%s", err, out.String())
	}
	if !exp.OK || exp.Count != 2 || exp.Written || exp.Cues[0].StartMs != 1000 || exp.Cues[1].EndMs != 4750 {
		t.Fatalf("export payload = %+v", exp)
	}
	wantSRT := "1\n00:00:01,000 --> 00:00:02,500\nHello\n\n2\n00:00:03,500 --> 00:00:04,750\nWorld\n\n"
	if exp.SRT != wantSRT {
		t.Fatalf("export srt = %q\nwant %q", exp.SRT, wantSRT)
	}

	// export to a file
	outFile := filepath.Join(t.TempDir(), "out.srt")
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "srt", "export", dir, "--out", outFile}, &out, &errb); code != ExitOK {
		t.Fatalf("export out: %d %s", code, errb.String())
	}
	data, err := os.ReadFile(outFile)
	if err != nil || string(data) != wantSRT {
		t.Fatalf("exported file = %q, %v", data, err)
	}

	// revision guard
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "srt", "import", dir, srtFile, "--expected-revision", "1"}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "revision conflict") {
		t.Fatalf("conflict: code=%d err=%s", code, errb.String())
	}

	// import from an SRT asset with --replace: old cues replaced, revision bumps once
	store := assets.NewStore(config.Home())
	asset, err := store.PutBytes([]byte("1\n00:00:10,000 --> 00:00:12,000\nFrom asset\n"), assets.MimeSRT, assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "srt", "import", dir, "asset:" + asset.ID, "--replace", "--dry-run"}, &out, &errb); code != ExitOK {
		t.Fatalf("asset import dry-run: %d %s", code, errb.String())
	}
	doc, _, _ = timeline.Load(dir)
	if len(doc.Tracks[1].Overlays) != 2 || doc.Revision != 2 {
		t.Fatalf("dry-run must not modify the file: %+v rev=%d", doc.Tracks[1].Overlays, doc.Revision)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "srt", "import", dir, "asset:" + asset.ID, "--replace"}, &out, &errb); code != ExitOK {
		t.Fatalf("asset import: %d %s", code, errb.String())
	}
	doc, _, _ = timeline.Load(dir)
	if len(doc.Tracks[1].Overlays) != 1 || doc.Tracks[1].Overlays[0].Text != "From asset" || doc.Revision != 3 {
		t.Fatalf("after replace = %+v rev=%d", doc.Tracks[1].Overlays, doc.Revision)
	}
}

func TestGenTranscriptionSRTFlag(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"language":"zh","segments":[{"start":0.0,"end":1.5,"text":"第一句"},{"start":2.0,"end":3.25,"text":"第二句"}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"asr": {Protocol: "openai-transcription", APIKey: "k", BaseURL: srv.URL, Models: []string{"whisper-1"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	wav := filepath.Join(t.TempDir(), "a.wav")
	if err := os.WriteFile(wav, []byte("RIFF....WAVEfmt "), 0o644); err != nil {
		t.Fatal(err)
	}
	srtPath := filepath.Join(t.TempDir(), "out.srt")
	var out, errb bytes.Buffer
	code := run([]string{"gen", "transcription", "--provider", "asr", "--model", "whisper-1", "--audio-ref", wav, "--srt", srtPath, "--json", "--timeout", "20s"}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("gen transcription: %d %s", code, errb.String())
	}
	var payload struct {
		Format        string `json:"format"`
		Status        string `json:"status"`
		Text          string `json:"text"`
		SRT           string `json:"srt"`
		Transcription *struct {
			Language string `json:"language"`
			Segments []struct {
				StartMs int64  `json:"startMs"`
				EndMs   int64  `json:"endMs"`
				Text    string `json:"text"`
			} `json:"segments"`
		} `json:"transcription"`
		Assets []struct {
			MediaType string `json:"mediaType"`
			Mime      string `json:"mime"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if payload.Format != "vivat.cli-gen@1" || payload.Status != "succeeded" || payload.Text != "第一句\n第二句" || payload.SRT != srtPath {
		t.Fatalf("payload = %+v", payload)
	}
	if payload.Transcription == nil || payload.Transcription.Language != "zh" || len(payload.Transcription.Segments) != 2 || payload.Transcription.Segments[1].EndMs != 3250 {
		t.Fatalf("transcription = %+v", payload.Transcription)
	}
	if len(payload.Assets) != 2 || payload.Assets[0].Mime != "text/plain; charset=utf-8" || payload.Assets[1].Mime != assets.MimeSRT || payload.Assets[1].MediaType != "text" {
		t.Fatalf("assets = %+v", payload.Assets)
	}
	data, err := os.ReadFile(srtPath)
	if err != nil {
		t.Fatal(err)
	}
	want := "1\n00:00:00,000 --> 00:00:01,500\n第一句\n\n2\n00:00:02,000 --> 00:00:03,250\n第二句\n\n"
	if string(data) != want {
		t.Fatalf("srt file = %q\nwant %q", data, want)
	}

	// Text mode prints the transcript and the srt path.
	out.Reset()
	errb.Reset()
	srtPath2 := filepath.Join(t.TempDir(), "out2.srt")
	if code := run([]string{"gen", "transcription", "--provider", "asr", "--model", "whisper-1", "--audio-ref", wav, "--srt", srtPath2}, &out, &errb); code != ExitOK {
		t.Fatalf("gen transcription text: %d %s", code, errb.String())
	}
	if text := out.String(); !strings.Contains(text, "第一句") || !strings.Contains(text, "srt: "+srtPath2) || !strings.Contains(text, assets.MimeSRT) {
		t.Fatalf("text output = %s", text)
	}

	// --format text: only the plain text asset; --format srt: only the SRT asset.
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "transcription", "--provider", "asr", "--model", "whisper-1", "--audio-ref", wav, "--format", "text", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("format text: %d %s", code, errb.String())
	}
	var textOnly struct {
		Assets []struct {
			Mime string `json:"mime"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(out.Bytes(), &textOnly); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if len(textOnly.Assets) != 1 || textOnly.Assets[0].Mime != "text/plain; charset=utf-8" {
		t.Fatalf("format text assets = %+v", textOnly.Assets)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "transcription", "--provider", "asr", "--model", "whisper-1", "--audio-ref", wav, "--format", "srt", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("format srt: %d %s", code, errb.String())
	}
	var srtOnly struct {
		Assets []struct {
			Mime string `json:"mime"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(out.Bytes(), &srtOnly); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if len(srtOnly.Assets) != 1 || srtOnly.Assets[0].Mime != assets.MimeSRT {
		t.Fatalf("format srt assets = %+v", srtOnly.Assets)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "transcription", "--provider", "asr", "--model", "whisper-1", "--audio-ref", wav, "--format", "bogus"}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "unsupported transcript format") {
		t.Fatalf("bad format: code=%d err=%s", code, errb.String())
	}
}
