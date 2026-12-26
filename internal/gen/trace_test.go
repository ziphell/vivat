package gen

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/trace"
)

func TestRunWritesTracePerRequest(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_TRACE", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"task":"t","language":"en","text":"hi","segments":[{"start":0,"end":1,"text":"hi"}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"asr": {Protocol: "openai-transcription", APIKey: "sk-trace-secret", BaseURL: srv.URL, Models: []string{"whisper-1"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), cfg, Request{
		Capability: protocol.CapabilityTranscription, ProviderID: "asr", Model: "whisper-1",
		Audios:  []protocol.MediaReference{{Kind: "audio", MIMEType: "audio/wav", Name: "a.wav", DataURL: EncodeDataURL("audio/wav", []byte("RIFF....WAVEfmt "))}},
		Timeout: 20 * time.Second, Trace: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Job == nil || !res.Job.Trace {
		t.Fatalf("job should record trace=true: %+v", res.Job)
	}
	data, rerr := os.ReadFile(trace.Path(config.Home(), res.Job.ID))
	if rerr != nil || !strings.Contains(string(data), `"kind":"http"`) {
		t.Fatalf("per-request trace file: %v %s", rerr, data)
	}
}

func TestRunWritesTraceWhenEnabled(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_TRACE", "1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"task":"t","language":"en","text":"hi","segments":[{"start":0,"end":1,"text":"hi"}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"asr": {Protocol: "openai-transcription", APIKey: "sk-trace-secret", BaseURL: srv.URL, Models: []string{"whisper-1"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), cfg, Request{
		Capability: protocol.CapabilityTranscription,
		ProviderID: "asr",
		Model:      "whisper-1",
		Audios: []protocol.MediaReference{{
			Kind: "audio", MIMEType: "audio/wav", Name: "a.wav",
			DataURL: EncodeDataURL("audio/wav", []byte("RIFF....WAVEfmt ")),
		}},
		Timeout: 20 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Job == nil || res.Job.ID == "" {
		t.Fatalf("job missing: %+v", res)
	}
	p := trace.Path(config.Home(), res.Job.ID)
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("trace file %s: %v", p, err)
	}
	text := string(data)
	for _, want := range []string{`"kind":"http"`, `"status":200`, `"Authorization":"<redacted>"`, `"requestFiles"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("trace missing %s: %s", want, text)
		}
	}
	if strings.Contains(text, "sk-trace-secret") {
		t.Fatalf("trace leaked API key: %s", text)
	}
}
