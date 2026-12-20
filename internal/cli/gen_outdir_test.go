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

	"github.com/vivat-ai/vivat/internal/config"
)

func TestGenOutDirCLI(t *testing.T) {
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
	outDir := filepath.Join(t.TempDir(), "generated", "asr") // created by --out-dir
	var out, errb bytes.Buffer
	code := run([]string{"gen", "transcription", "--provider", "asr", "--model", "whisper-1", "--audio-ref", wav, "--out-dir", outDir, "--json", "--timeout", "20s"}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("gen transcription --out-dir: %d %s", code, errb.String())
	}
	var payload struct {
		OutDir string `json:"outDir"`
		Files  []struct {
			Asset string `json:"asset"`
			Path  string `json:"path"`
			Bytes int    `json:"bytes"`
			Mime  string `json:"mime"`
		} `json:"files"`
		Assets []struct {
			ID string `json:"id"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if payload.OutDir != outDir || len(payload.Files) != 2 || len(payload.Assets) != 2 {
		t.Fatalf("payload = %+v", payload)
	}
	txt, srt := payload.Files[0], payload.Files[1]
	if txt.Mime != "text/plain; charset=utf-8" || !strings.HasSuffix(txt.Path, ".txt") || srt.Mime != "application/x-subrip" || !strings.HasSuffix(srt.Path, ".srt") {
		t.Fatalf("files = %+v", payload.Files)
	}
	if filepath.Dir(txt.Path) != outDir || filepath.Base(txt.Path) != payload.Assets[0].ID+".txt" || filepath.Base(srt.Path) != payload.Assets[1].ID+".srt" {
		t.Fatalf("file paths = %+v (assets %+v)", payload.Files, payload.Assets)
	}
	if data, err := os.ReadFile(txt.Path); err != nil || string(data) != "第一句\n第二句" {
		t.Fatalf("txt = %q, %v", data, err)
	}
	wantSRT := "1\n00:00:00,000 --> 00:00:01,500\n第一句\n\n2\n00:00:02,000 --> 00:00:03,250\n第二句\n\n"
	if data, err := os.ReadFile(srt.Path); err != nil || string(data) != wantSRT {
		t.Fatalf("srt = %q, %v", data, err)
	}

	// text mode prints the exported paths
	out.Reset()
	errb.Reset()
	outDir2 := filepath.Join(t.TempDir(), "out2")
	if code := run([]string{"gen", "transcription", "--provider", "asr", "--model", "whisper-1", "--audio-ref", wav, "--out-dir", outDir2, "--format", "srt"}, &out, &errb); code != ExitOK {
		t.Fatalf("text mode: %d %s", code, errb.String())
	}
	if text := out.String(); !strings.Contains(text, "out: "+filepath.Join(outDir2, "")) || !strings.Contains(text, ".srt") {
		t.Fatalf("text output = %s", text)
	}
	entries, err := os.ReadDir(outDir2)
	if err != nil || len(entries) != 1 || !strings.HasSuffix(entries[0].Name(), ".srt") {
		t.Fatalf("outDir2 entries = %v, %v", entries, err)
	}
}
