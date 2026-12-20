package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func silentWAV(seconds float64, sampleRate int) []byte {
	samples := int(seconds * float64(sampleRate))
	data := make([]byte, samples*2)
	buf := &bytes.Buffer{}
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+len(data)))
	buf.WriteString("WAVEfmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate*2))
	_ = binary.Write(buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(len(data)))
	buf.Write(data)
	return buf.Bytes()
}

func TestTimelineVoiceCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	wav := silentWAV(0.5, 8000)
	srt := "1\n00:00:00,000 --> 00:00:00,400\nHello voice\n\n"
	var mu sync.Mutex
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/contents/generations":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			bodies = append(bodies, body)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"content":{"audios":[{"url":"http://` + r.Host + `/files/out.wav"}],"subtitles":[{"format":"srt","url":"http://` + r.Host + `/files/subs.srt"}]},"usage":{"duration_ms":500}}`))
		case r.URL.Path == "/files/out.wav":
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write(wav)
		case r.URL.Path == "/files/subs.srt":
			w.Header().Set("Content-Type", "application/x-subrip")
			_, _ = w.Write([]byte(srt))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"voicer": {Protocol: "volcengine-ark-audio", APIKey: "k", BaseURL: srv.URL, Models: []string{"doubao-seed-audio-1-5-261128"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "cut")
	var out, errb bytes.Buffer
	if code := run([]string{"timeline", "create", dir}, &out, &errb); code != ExitOK {
		t.Fatalf("create: %d %s", code, errb.String())
	}
	before, _, err := timeline.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	srtOut := filepath.Join(t.TempDir(), "voice.srt")
	out.Reset()
	errb.Reset()
	code := run([]string{
		"timeline", "voice", dir,
		"--text", "Hello there", "--voice", "zh_female_vv_uranus_bigtts", "--speed", "1.1",
		"--provider", "voicer", "--model", "doubao-seed-audio-1-5-261128",
		"--subtitles", "--replace", "--srt", srtOut, "--json",
	}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("voice: %d %s", code, errb.String())
	}
	var payload struct {
		Format        string  `json:"format"`
		OK            bool    `json:"ok"`
		Revision      int     `json:"revision"`
		Audio         string  `json:"audio"`
		TrackID       string  `json:"trackId"`
		ClipID        string  `json:"clipId"`
		Start         float64 `json:"start"`
		Duration      float64 `json:"duration"`
		End           float64 `json:"end"`
		SubtitleTrack string  `json:"subtitleTrackId"`
		Srt           string  `json:"srt"`
		Cues          []struct {
			Start float64 `json:"start"`
			End   float64 `json:"end"`
			Text  string  `json:"text"`
		} `json:"cues"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if payload.Format != "vivat.cli-timeline-voice@1" || !payload.OK || payload.Revision != before.Revision+1 {
		t.Fatalf("payload = %+v (before rev %d)", payload, before.Revision)
	}
	if payload.Audio == "" || payload.Start != 0 || payload.Duration < 0.45 || payload.Duration > 0.55 || payload.End != payload.Start+payload.Duration {
		t.Fatalf("placement = %+v", payload)
	}
	if len(payload.Cues) != 1 || payload.Cues[0].Text != "Hello voice" || payload.SubtitleTrack == "" || payload.Srt != srtOut {
		t.Fatalf("cues = %+v subtitleTrack=%q srt=%q", payload.Cues, payload.SubtitleTrack, payload.Srt)
	}
	if data, err := os.ReadFile(srtOut); err != nil || !strings.Contains(string(data), "Hello voice") {
		t.Fatalf("srt file = %q (%v)", string(data), err)
	}
	mu.Lock()
	if len(bodies) != 1 {
		t.Fatalf("api calls = %d", len(bodies))
	}
	content, _ := bodies[0]["content"].([]any)
	if len(content) < 2 {
		t.Fatalf("request content = %v", bodies[0]["content"])
	}
	if first, _ := content[0].(map[string]any); first["text"] != "Hello there" {
		t.Fatalf("prompt = %v", content[0])
	}
	second, _ := content[1].(map[string]any)
	audioURL, _ := second["audio_url"].(map[string]any)
	if second["type"] != "audio_url" || audioURL["url"] != "speaker://zh_female_vv_uranus_bigtts" {
		t.Fatalf("voice mapping = %v", second)
	}
	mu.Unlock()

	after, _, err := timeline.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	foundClip := false
	for _, tr := range after.Tracks {
		if tr.ID == payload.TrackID {
			if tr.Kind != "audio" {
				t.Fatalf("voice track kind = %s", tr.Kind)
			}
			for _, c := range tr.Clips {
				if c.ID == payload.ClipID && c.Src == "asset:"+payload.Audio && c.At == payload.Start && c.For == payload.Duration {
					foundClip = true
				}
			}
		}
		if tr.ID == payload.SubtitleTrack {
			if tr.Kind != "caption" || len(tr.Overlays) != 1 || tr.Overlays[0].Text != "Hello voice" {
				t.Fatalf("caption track = %+v", tr)
			}
		}
	}
	if !foundClip {
		t.Fatalf("voice clip not on track %s:\n%s", payload.TrackID, timeline.PrintTLML(after))
	}

	// second take lands after the first on the same audio track
	out.Reset()
	errb.Reset()
	code = run([]string{
		"timeline", "voice", dir, "--text", "Second line",
		"--provider", "voicer", "--model", "doubao-seed-audio-1-5-261128", "--json",
	}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("second voice: %d %s", code, errb.String())
	}
	var second2 struct {
		Start    float64 `json:"start"`
		TrackID  string  `json:"trackId"`
		Revision int     `json:"revision"`
		ClipID   string  `json:"clipId"`
	}
	if err := json.Unmarshal(out.Bytes(), &second2); err != nil {
		t.Fatalf("json2: %v\n%s", err, out.String())
	}
	if second2.TrackID != payload.TrackID || strings.TrimSpace(second2.ClipID) == "" || second2.Revision != payload.Revision+1 || second2.Start < 0.45 || second2.Start > 0.55 {
		t.Fatalf("second take = %+v", second2)
	}

	// bare --srt auto-names the file beside the timeline (<clipId>.srt)
	out.Reset()
	errb.Reset()
	code = run([]string{
		"timeline", "voice", dir, "--text", "Third line",
		"--provider", "voicer", "--model", "doubao-seed-audio-1-5-261128",
		"--subtitles", "--srt", "--json",
	}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("third voice: %d %s", code, errb.String())
	}
	var third struct {
		Srt    string `json:"srt"`
		ClipID string `json:"clipId"`
	}
	if err := json.Unmarshal(out.Bytes(), &third); err != nil {
		t.Fatalf("json3: %v\n%s", err, out.String())
	}
	if third.ClipID != "voice-3" || third.Srt != filepath.Join(dir, "voice-3.srt") {
		t.Fatalf("third take = %+v", third)
	}
	if data, err := os.ReadFile(third.Srt); err != nil || !strings.Contains(string(data), "Hello voice") {
		t.Fatalf("auto srt file = %q (%v)", string(data), err)
	}

	// flag validation fails fast
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "voice", dir, "--text", "x", "--provider", "voicer", "--model", "doubao-seed-audio-1-5-261128", "--speed", "3"}, &out, &errb); code != ExitUsage || !strings.Contains(errb.String(), "--speed") {
		t.Fatalf("bad speed: %d %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "voice", dir, "--text", "x", "--provider", "voicer", "--model", "doubao-seed-audio-1-5-261128", "--track", "nope"}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "no track nope") {
		t.Fatalf("bad track: %d %s", code, errb.String())
	}
}

func TestTimelineSubtitlesAutoCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var mu sync.Mutex
	var lang, contentType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/audio/transcriptions" {
			http.NotFound(w, r)
			return
		}
		_ = r.ParseMultipartForm(32 << 20)
		mu.Lock()
		lang = r.FormValue("language")
		contentType = r.Header.Get("Content-Type")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"task":"transcribe","language":"en","text":"early one two","segments":[` +
			`{"id":0,"start":0.5,"end":1.5,"text":"early"},` +
			`{"id":1,"start":1.0,"end":2.0,"text":"one"},` +
			`{"id":2,"start":2.0,"end":3.0,"text":"two"}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"asr": {Protocol: "openai-transcription", APIKey: "k", BaseURL: srv.URL, Models: []string{"whisper-1"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "cut")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "clip.wav"), silentWAV(10, 8000), 0o644); err != nil {
		t.Fatal(err)
	}
	src := `<timeline width="640" height="360" fps="30">` +
		`<track id="v1" kind="video"><clip id="c1" src="clip.wav" at="0s" for="4s" in="1s" speed="2"/></track>` +
		`<track id="cap1" kind="caption"/>` +
		`</timeline>`
	if err := os.WriteFile(filepath.Join(dir, "index.tlml.html"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	before, _, err := timeline.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code := run([]string{
		"timeline", "subtitles", dir, "--auto", "--clip", "c1",
		"--provider", "asr", "--model", "whisper-1", "--language", "zh", "--json",
	}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("subtitles --auto: %d %s", code, errb.String())
	}
	var payload struct {
		Format   string `json:"format"`
		OK       bool   `json:"ok"`
		Revision int    `json:"revision"`
		Cues     int    `json:"cues"`
		TrackID  string `json:"trackId"`
		Clip     string `json:"clip"`
		CueList  []struct {
			Start float64 `json:"start"`
			End   float64 `json:"end"`
			Text  string  `json:"text"`
		} `json:"cueList"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if payload.Format != "vivat.cli-timeline-subtitles@1" || !payload.OK || payload.Revision != before.Revision+1 || payload.Cues != 3 || payload.TrackID != "cap1" || payload.Clip != "c1" {
		t.Fatalf("payload = %+v", payload)
	}
	// clip in=1s speed=2 at=0: early 0.5-1.5 → 0-0.25, one 1-2 → 0-0.5, two 2-3 → 0.5-1.0
	if payload.CueList[0].Text != "early" || payload.CueList[0].Start != 0 || payload.CueList[0].End != 0.25 ||
		payload.CueList[1].Text != "one" || payload.CueList[1].Start != 0 || payload.CueList[1].End != 0.5 ||
		payload.CueList[2].Text != "two" || payload.CueList[2].Start != 0.5 || payload.CueList[2].End != 1 {
		t.Fatalf("mapped cues = %+v", payload.CueList)
	}
	mu.Lock()
	if strings.ToLower(lang) != "zh" || !strings.HasPrefix(contentType, "multipart/form-data") {
		t.Fatalf("request lang=%q content-type=%q", lang, contentType)
	}
	mu.Unlock()
	after, _, err := timeline.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(after.Tracks[1].Overlays); got != 3 {
		t.Fatalf("caption overlays = %d", got)
	}

	// --replace clears the track instead of stacking
	out.Reset()
	errb.Reset()
	if code := run([]string{
		"timeline", "subtitles", dir, "--auto", "--src", filepath.Join(dir, "clip.wav"),
		"--provider", "asr", "--model", "whisper-1", "--track", "cap1", "--replace", "--json",
	}, &out, &errb); code != ExitOK {
		t.Fatalf("subtitles --auto --replace: %d %s", code, errb.String())
	}
	after, _, err = timeline.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(after.Tracks[1].Overlays); got != 3 {
		t.Fatalf("caption overlays after replace = %d (want 3, not 6)", got)
	}

	// unknown preset / bad track
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "subtitles", dir, "--auto", "--src", filepath.Join(dir, "clip.wav"), "--provider", "asr", "--model", "whisper-1", "--preset", "caption"}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "unknown subtitle preset") {
		t.Fatalf("bad preset: %d %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "subtitles", dir, "--auto", "--src", filepath.Join(dir, "clip.wav"), "--provider", "asr", "--model", "whisper-1", "--track", "v1"}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "caption tracks") {
		t.Fatalf("bad track: %d %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "subtitles", dir, "--auto", "--clip", "nope"}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "no clip nope") {
		t.Fatalf("bad clip: %d %s", code, errb.String())
	}
}
