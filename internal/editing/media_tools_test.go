package editing

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/project"
)

func testWAVBytes(seconds float64) []byte {
	const rate = 16000
	n := int(seconds * rate)
	var data bytes.Buffer
	for i := 0; i < n; i++ {
		var sample [2]byte
		binary.LittleEndian.PutUint16(sample[:], uint16(int16(1000)))
		data.Write(sample[:])
	}
	var b bytes.Buffer
	pcm := data.Bytes()
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+len(pcm)))
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, binary.LittleEndian, uint32(16))
	_ = binary.Write(&b, binary.LittleEndian, uint16(1))
	_ = binary.Write(&b, binary.LittleEndian, uint16(1))
	_ = binary.Write(&b, binary.LittleEndian, uint32(rate))
	_ = binary.Write(&b, binary.LittleEndian, uint32(rate*2))
	_ = binary.Write(&b, binary.LittleEndian, uint16(2))
	_ = binary.Write(&b, binary.LittleEndian, uint16(16))
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(pcm)))
	b.Write(pcm)
	return b.Bytes()
}

func testPNGPath(t *testing.T, dir string) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, color.RGBA{R: 220, G: 20, B: 20, A: 255})
		}
	}
	path := filepath.Join(dir, "red.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	return path
}

func TestMediaToolsRecordingProbeAndGuard(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	wav := filepath.Join(home, "tone.wav")
	if err := os.WriteFile(wav, testWAVBytes(0.5), 0o644); err != nil {
		t.Fatal(err)
	}
	st := &loopState{ctx: context.Background(), target: ""}
	out := st.toolRecording(map[string]any{"action": "probe", "media": wav})
	if !out.ok || !strings.Contains(mustJSON(out.result), "duration") {
		t.Fatalf("probe outcome = %+v (%s)", out, mustJSON(out.result))
	}
	// Media tools are allowed before a timeline exists (project-only mode).
	res, err := st.execTool("recording", map[string]any{"action": "probe", "media": wav})
	if err != nil || !res.ok {
		t.Fatalf("exec recording without target = %+v err=%v", res, err)
	}
}

func TestMediaToolsUnderstandTranscribeTTS(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	dir := t.TempDir()
	pngPath := testPNGPath(t, dir)
	wavPath := filepath.Join(dir, "voice.wav")
	if err := os.WriteFile(wavPath, testWAVBytes(0.6), 0o644); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	chatCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "t2a"):
			// minimax-tts sync: hex audio bytes
			_, _ = w.Write([]byte(`{"base_resp":{"status_code":0,"status_msg":"success"},"data":{"audio":"48656c6c6f"},"extra_info":{"audio_length":500,"usage_characters":5}}`))
		case strings.Contains(r.URL.Path, "speech_to_text"):
			_, _ = w.Write([]byte(`{"segments":[{"start":0,"end":1.2,"text":"hello world"}],"text":"hello world","duration":1.2,"base_resp":{"status_code":0,"status_msg":"success"}}`))
		default:
			mu.Lock()
			chatCalls++
			mu.Unlock()
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"a red square"}}],"usage":{"total_tokens":5}}`))
		}
	}))
	defer srv.Close()
	cfg := &config.Config{
		Models: config.Models{Defaults: map[string]string{"text": "ds/deepseek-chat"}},
		Providers: map[string]config.Provider{
			"ds":     {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
			"mm-tts": {Protocol: "minimax-tts", APIKey: "k", BaseURL: srv.URL, Models: []string{"speech-2.8-hd"}},
			"mm-asr": {Protocol: "minimax-transcription", APIKey: "k", BaseURL: srv.URL, Models: []string{"asr-1.0"}},
		},
	}
	st := &loopState{ctx: context.Background(), cfg: cfg, timeout: 30 * 1e9}

	// understand: image -> frames route -> fake vision answer
	u := st.toolUnderstand(map[string]any{"media": pngPath, "prompt": "what is in the image?"})
	if !u.ok || !strings.Contains(mustJSON(u.result), "a red square") || !strings.Contains(mustJSON(u.result), "frames") {
		t.Fatalf("understand outcome = %+v (%s)", u, mustJSON(u.result))
	}

	// transcribe: fake minimax-transcription provider -> timed cues + SRT
	tr := st.toolTranscribe(map[string]any{"media": wavPath, "language": "en"})
	if !tr.ok {
		t.Fatalf("transcribe outcome = %+v (%s)", tr, mustJSON(tr.result))
	}
	raw := mustJSON(tr.result)
	if !strings.Contains(raw, "hello world") || !strings.Contains(raw, `"cues"`) || !strings.Contains(raw, `"srt"`) {
		t.Fatalf("transcribe payload = %s", raw)
	}

	// tts: fake minimax-tts provider -> stored audio asset id
	tts := st.toolTTS(map[string]any{"text": "Hello", "voice": "v1"})
	if !tts.ok {
		t.Fatalf("tts outcome = %+v (%s)", tts, mustJSON(tts.result))
	}
	raw = mustJSON(tts.result)
	if !strings.Contains(raw, `"assetIds"`) || !strings.Contains(raw, `"asset_`) {
		t.Fatalf("tts payload = %s", raw)
	}
	mu.Lock()
	calls := chatCalls
	mu.Unlock()
	if calls == 0 {
		t.Fatal("understand should have called the configured text/vision model")
	}
}

func TestEditingLoopUsesMediaToolsBeforeCreatingTimeline(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	p, err := project.CreateNamed("MediaLoop", project.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	wav := filepath.Join(home, "voice.wav")
	if err := os.WriteFile(wav, testWAVBytes(0.5), 0o644); err != nil {
		t.Fatal(err)
	}
	replies := []string{
		`{"tool":"recording","args":{"action":"probe","media":"` + strings.ReplaceAll(wav, `\`, `\\`) + `"}}`,
		`{"tool":"timeline_create","args":{"name":"配音剪辑","width":1080,"height":1920,"fps":30}}`,
		`{"final":{"summary":"Created after inspecting media."}}`,
	}
	idx := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply := replies[idx]
		if idx < len(replies)-1 {
			idx++
		}
		w.Header().Set("Content-Type", "application/json")
		// Echo JSON so escaped Windows paths in the scripted reply stay valid.
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]any{"content": reply}}}})
	}))
	defer srv.Close()
	cfg := testConfig(srv.URL)
	res, err := Run(context.Background(), cfg, Options{Prompt: "看一下素材再建时间线", Project: p.Manifest.Name, Media: []string{wav}})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !res.OK || !res.Created || res.Timeline != "配音剪辑" {
		t.Fatalf("result = %+v", res)
	}
	if len(res.Steps) != 3 || res.Steps[0].Tool != "recording" || !res.Steps[0].OK || res.Steps[1].Tool != "timeline_create" || !res.Steps[1].OK {
		t.Fatalf("steps = %+v", res.Steps)
	}
}
