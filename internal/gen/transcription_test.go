package gen

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestTranscriptionStoresSRTAsset(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var formModel, filename string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" {
			http.NotFound(w, r)
			return
		}
		if err := r.ParseMultipartForm(8 << 20); err == nil {
			formModel = r.FormValue("model")
			if f, h, err := r.FormFile("file"); err == nil {
				filename = h.Filename
				_, _ = io.Copy(io.Discard, f)
				_ = f.Close()
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"task":"transcribe","language":"zh","text":"大家好欢迎","segments":[{"id":0,"start":0.0,"end":2.015,"text":"大家好"},{"id":1,"start":2.5,"end":4.25,"text":"欢迎"}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"asr": {Protocol: "openai-transcription", APIKey: "k", BaseURL: srv.URL, Models: []string{"whisper-1"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), cfg, Request{
		Capability: protocol.CapabilityTranscription,
		ProviderID: "asr",
		Model:      "whisper-1",
		Audios: []protocol.MediaReference{{
			Kind: "audio", MIMEType: "audio/wav", Name: "hello.wav",
			DataURL: EncodeDataURL("audio/wav", []byte("RIFF....WAVEfmt ")),
		}},
		Timeout: 20 * time.Second,
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded {
		t.Fatalf("status = %s", res.Status)
	}
	if formModel != "whisper-1" || filename == "" {
		t.Fatalf("multipart: model=%q file=%q", formModel, filename)
	}
	if res.Transcription == nil || res.Transcription.Language != "zh" || len(res.Transcription.Segments) != 2 {
		t.Fatalf("transcription = %+v", res.Transcription)
	}
	if seg := res.Transcription.Segments[0]; seg.StartMs != 0 || seg.EndMs != 2015 || seg.Text != "大家好" {
		t.Fatalf("segment 0 = %+v", seg)
	}
	if seg := res.Transcription.Segments[1]; seg.StartMs != 2500 || seg.EndMs != 4250 || seg.Text != "欢迎" {
		t.Fatalf("segment 1 = %+v", seg)
	}
	if res.Text != "大家好\n欢迎" {
		t.Fatalf("text = %q", res.Text)
	}
	if len(res.Assets) != 2 {
		t.Fatalf("assets = %+v", res.Assets)
	}
	// default transcript_format=both: plain text asset first, then the SRT asset
	textAsset, srtAsset := res.Assets[0], res.Assets[1]
	if textAsset.Mime != "text/plain; charset=utf-8" || textAsset.MediaType != "text" {
		t.Fatalf("text asset = %+v", textAsset)
	}
	if plain, err := assets.NewStore(config.Home()).Read(textAsset.ID); err != nil || string(plain) != "大家好\n欢迎" {
		t.Fatalf("text asset content = %q, %v", plain, err)
	}
	if srtAsset.Mime != assets.MimeSRT || srtAsset.MediaType != "text" {
		t.Fatalf("srt asset = %+v", srtAsset)
	}
	data, err := assets.NewStore(config.Home()).Read(srtAsset.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := "1\n00:00:00,000 --> 00:00:02,015\n大家好\n\n2\n00:00:02,500 --> 00:00:04,250\n欢迎\n\n"
	if string(data) != want {
		t.Fatalf("srt asset =\n%q\nwant\n%q", data, want)
	}
	if res.Job == nil || len(res.Job.Assets) != 2 || res.Job.Assets[0] != textAsset.ID || res.Job.Assets[1] != srtAsset.ID {
		t.Fatalf("job = %+v", res.Job)
	}
	// The SRT asset is readable directly as an asset (kind text, .srt extension).
	store := assets.NewStore(config.Home())
	if path, err := store.BlobPath(srtAsset.ID); err != nil || path == "" || !strings.Contains(path, "assets") {
		t.Fatalf("blob path = %q, %v", path, err)
	}
	if ext := assets.ExtForMime(assets.MimeSRT); ext != ".srt" {
		t.Fatalf("ExtForMime(srt) = %q", ext)
	}
}

func TestTranscriptionMultipartLabelsMp3(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var filename, contentType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(8 << 20); err == nil {
			if f, h, err := r.FormFile("file"); err == nil {
				filename = h.Filename
				contentType = h.Header.Get("Content-Type")
				_, _ = io.Copy(io.Discard, f)
				_ = f.Close()
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"language":"en","text":"hi","segments":[{"start":0,"end":1,"text":"hi"}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"asr": {Protocol: "openai-transcription", APIKey: "k", BaseURL: srv.URL, Models: []string{"whisper-1"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	refs, err := ResolveMediaRefs([]string{"https://example.test/clip.mp3"}, "audio")
	if err != nil {
		t.Fatal(err)
	}
	if refs[0].MIMEType != "audio/mpeg" || refs[0].Name != "clip.mp3" {
		t.Fatalf("url ref inference = %+v", refs[0])
	}
	if _, err := Run(context.Background(), cfg, Request{
		Capability: protocol.CapabilityTranscription,
		ProviderID: "asr",
		Model:      "whisper-1",
		Audios: []protocol.MediaReference{{
			Kind: "audio", MIMEType: "audio/mpeg", Name: "clip.mp3",
			DataURL: EncodeDataURL("audio/mpeg", []byte("ID3fake-mp3")),
		}},
		Timeout: 20 * time.Second,
	}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if filename != "clip.mp3" || contentType != "audio/mpeg" {
		t.Fatalf("multipart file = %q (%q), want clip.mp3 (audio/mpeg)", filename, contentType)
	}
}
