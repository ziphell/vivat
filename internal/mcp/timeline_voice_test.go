package mcp

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func mcpSilentWAV(seconds float64, sampleRate int) []byte {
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

func TestTimelineVoiceAndSubtitlesAutoMCP(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	wav := mcpSilentWAV(0.5, 8000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/contents/generations":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"content":{"audios":[{"url":"http://` + r.Host + `/files/out.wav"}],"subtitles":[{"format":"srt","url":"http://` + r.Host + `/files/subs.srt"}]},"usage":{"duration_ms":500}}`))
		case r.URL.Path == "/files/out.wav":
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write(wav)
		case r.URL.Path == "/files/subs.srt":
			w.Header().Set("Content-Type", "application/x-subrip")
			_, _ = w.Write([]byte("1\n00:00:00,000 --> 00:00:00,400\nHello mcp\n\n"))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/audio/transcriptions":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"text":"one two","segments":[{"start":0.0,"end":1.0,"text":"one"},{"start":1.0,"end":2.0,"text":"two"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"voicer": {Protocol: "volcengine-ark-audio", APIKey: "k", BaseURL: srv.URL, Models: []string{"doubao-seed-audio-1-5-261128"}},
		"asr":    {Protocol: "openai-transcription", APIKey: "k", BaseURL: srv.URL, Models: []string{"whisper-1"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "cut")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "clip.wav"), mcpSilentWAV(5, 8000), 0o644); err != nil {
		t.Fatal(err)
	}
	src := `<timeline width="640" height="360" fps="30">` +
		`<track id="v1" kind="video"><clip id="c1" src="clip.wav" at="1s" for="2s" in="0s"/></track>` +
		`<track id="cap1" kind="caption"/>` +
		`</timeline>`
	if err := os.WriteFile(filepath.Join(dir, timeline.DefaultSourceFile), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	blocks, isErr := handleTimeline(context.Background(), map[string]any{
		"action": "voice", "path": dir, "text": "Hello there", "voice": "zh_female_vv_uranus_bigtts",
		"provider": "voicer", "model": "doubao-seed-audio-1-5-261128",
		"subtitles": true, "replace": true,
	})
	if isErr || len(blocks) != 1 {
		t.Fatalf("voice blocks = %v", blocks)
	}
	text, _ := blocks[0]["text"].(string)
	if !strings.Contains(text, `"ok":true`) || !strings.Contains(text, `"duration":0.5`) || !strings.Contains(text, `"text":"Hello mcp"`) || !strings.Contains(text, `"subtitleTrackId":"cap1"`) {
		t.Fatalf("voice text = %s", text)
	}
	// voice clip lands on a new audio track; subtitles on cap1
	doc, _, err := timeline.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	audioTrack, capTrack := (*timeline.Track)(nil), (*timeline.Track)(nil)
	for ti := range doc.Tracks {
		switch doc.Tracks[ti].Kind {
		case "audio":
			audioTrack = &doc.Tracks[ti]
		case "caption":
			capTrack = &doc.Tracks[ti]
		}
	}
	if audioTrack == nil || len(audioTrack.Clips) != 1 || audioTrack.Clips[0].At != 0 {
		t.Fatalf("audio track = %+v", audioTrack)
	}
	if capTrack == nil || len(capTrack.Overlays) != 1 || capTrack.Overlays[0].Text != "Hello mcp" || capTrack.ID != "cap1" {
		t.Fatalf("caption track = %+v", capTrack)
	}

	// subtitles_auto on the clip: at=1, in=0, for=2, speed=1 → cues 1..2 and 2..3
	blocks, isErr = handleTimeline(context.Background(), map[string]any{
		"action": "subtitles_auto", "path": dir, "clip": "c1", "track": "cap1",
		"provider": "asr", "model": "whisper-1", "replace": true,
	})
	if isErr || len(blocks) != 1 {
		t.Fatalf("subtitles_auto blocks = %v", blocks)
	}
	text, _ = blocks[0]["text"].(string)
	var payload struct {
		OK      bool   `json:"ok"`
		Cues    int    `json:"cues"`
		TrackID string `json:"trackId"`
		Clip    string `json:"clip"`
		CueList []struct {
			Start float64 `json:"start"`
			End   float64 `json:"end"`
			Text  string  `json:"text"`
		} `json:"cueList"`
	}
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatalf("json: %v\n%s", err, text)
	}
	if !payload.OK || payload.Cues != 2 || payload.TrackID != "cap1" || payload.Clip != "c1" ||
		payload.CueList[0].Text != "one" || payload.CueList[0].Start != 1 || payload.CueList[0].End != 2 ||
		payload.CueList[1].Start != 2 || payload.CueList[1].End != 3 {
		t.Fatalf("subtitles_auto payload = %+v", payload)
	}
	doc, _, err = timeline.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for ti := range doc.Tracks {
		if doc.Tracks[ti].ID == "cap1" && len(doc.Tracks[ti].Overlays) != 2 {
			t.Fatalf("caption overlays after replace = %d", len(doc.Tracks[ti].Overlays))
		}
	}
}
