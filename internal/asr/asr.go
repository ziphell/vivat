package asr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/mediaref"
	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
)

// DaemonRunner, when set, runs a transcription on the warm render daemon.
// The CLI package registers renderhost.TryASRTranscribe here at init so gen
// can prefer the daemon without importing renderhost (import cycle).
// handled=false means the daemon is disabled/unreachable: fall back to an
// in-process render host + TranscribeLocal.
var DaemonRunner func(ctx context.Context, ref string, opts Options) (*Result, bool, error)

// Options selects how local ASR runs.
type Options struct {
	// Language is auto | zh | en | ja | ko | yue ("" = auto).
	Language string
	// NoITN disables inverse text normalization (numbers -> as spoken).
	NoITN bool
	// Timeout bounds one transcription run (default 5m).
	Timeout time.Duration
	// Model names an installed local ASR model (default sensevoice-small).
	Model string
}

// Segment is one timed text segment (seconds, relative to the audio start).
type Segment struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// Span is one VAD speech chunk actually sent to the recognizer.
type Span struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// Timings reports where the local page spent its time (milliseconds).
type Timings struct {
	FetchMs int `json:"fetchMs,omitempty"`
	LoadMs  int `json:"loadMs,omitempty"`
	VadMs   int `json:"vadMs,omitempty"`
	InferMs int `json:"inferMs,omitempty"`
	TotalMs int `json:"totalMs,omitempty"`
}

// Result is one finished local transcription.
type Result struct {
	Engine   string    `json:"engine"` // local
	Model    string    `json:"model"`
	Text     string    `json:"text"`
	Language string    `json:"language,omitempty"`
	Emotion  string    `json:"emotion,omitempty"` // SenseVoice rich-text tag (HAPPY, NEUTRAL, EMO_UNKNOWN, ...)
	Event    string    `json:"event,omitempty"`   // SenseVoice event tag (Speech, BGM, Applause, Laughter, Cry, ...)
	Duration float64   `json:"duration,omitempty"`
	Segments []Segment `json:"segments"`
	Chunks   []Span    `json:"chunks,omitempty"`
	Timings  Timings   `json:"timings"`
	QueuedMs int       `json:"queuedMs,omitempty"`
}

var validLanguages = map[string]bool{"auto": true, "zh": true, "en": true, "ja": true, "ko": true, "yue": true}

// NormalizeLanguage validates a language hint; "" and "auto" mean auto.
func NormalizeLanguage(lang string) (string, error) {
	l := strings.ToLower(strings.TrimSpace(lang))
	if l == "" {
		l = "auto"
	}
	if !validLanguages[l] {
		return "", fmt.Errorf("unsupported ASR language %q (use auto|zh|en|ja|ko|yue)", lang)
	}
	return l, nil
}

// HasLocalModel reports whether the default local ASR model is installed.
func HasLocalModel(home string) bool {
	return ModelInstalled(home, DefaultModel)
}

// ResolveAudio returns the bytes to hand to the page: audio files are read
// directly, video/other refs have their soundtrack extracted (MP3) first.
func resolveAudio(ctx context.Context, host *render.Host, ref string) (data []byte, mime, source string, err error) {
	local, rerr := mediaref.Resolve(ref)
	if rerr != nil {
		return nil, "", "", rerr
	}
	mime = strings.ToLower(strings.TrimSpace(local.Mime))
	if mime == "" {
		mime = mimeFromExt(strings.ToLower(filepath.Ext(local.Path)))
	}
	if strings.HasPrefix(mime, "audio/") || mime == "application/ogg" || mime == "video/ogg;codecs=opus" {
		b, rerr := os.ReadFile(local.Path)
		if rerr != nil {
			return nil, "", "", rerr
		}
		if len(b) == 0 {
			return nil, "", "", fmt.Errorf("input audio %s is empty", local.Path)
		}
		return b, mime, local.Path, nil
	}
	// Video (or unknown container): extract the soundtrack to MP3 with the
	// existing recording pipeline, then decode that in the page.
	res, aerr := recording.AudioWithOptions(ctx, host, ref, recording.AudioOptions{})
	if aerr != nil {
		return nil, "", "", fmt.Errorf("extract audio from %s: %w", ref, aerr)
	}
	b, rerr := os.ReadFile(res.Path)
	if rerr != nil {
		return nil, "", "", rerr
	}
	if len(b) == 0 {
		return nil, "", "", fmt.Errorf("extracted audio for %s is empty", ref)
	}
	return b, "audio/mpeg", res.Path, nil
}

func mimeFromExt(ext string) string {
	switch ext {
	case ".wav":
		return "audio/wav"
	case ".mp3":
		return "audio/mpeg"
	case ".m4a", ".aac":
		return "audio/mp4"
	case ".ogg", ".opus":
		return "audio/ogg"
	case ".flac":
		return "audio/flac"
	case ".mp4", ".mov", ".mkv", ".webm", ".avi":
		return "video/mp4"
	}
	return "application/octet-stream"
}

type pagePayload struct {
	OK       bool      `json:"ok"`
	Text     string    `json:"text"`
	Language string    `json:"language"`
	Emotion  string    `json:"emotion"`
	Event    string    `json:"event"`
	Duration float64   `json:"duration"`
	Chunks   []Span    `json:"chunks"`
	Segments []Segment `json:"segments"`
	Timings  Timings   `json:"timings"`
}

// TranscribeLocal runs the installed local SenseVoice model inside the render
// host browser (onnxruntime-web WASM) and returns the transcription.
func TranscribeLocal(ctx context.Context, host *render.Host, ref string, opts Options) (*Result, error) {
	if host == nil {
		return nil, errors.New("local ASR needs the system Chromium render host (run `vivat browser install` or set VIVAT_BROWSER_BIN)")
	}
	lang, err := NormalizeLanguage(opts.Language)
	if err != nil {
		return nil, err
	}
	home := config.Home()
	modelID := strings.TrimSpace(opts.Model)
	if modelID == "" {
		modelID = DefaultModel
	}
	spec, ok := LookupModel(modelID)
	if !ok {
		return nil, fmt.Errorf("unknown local ASR model %q (available: %s)", modelID, ModelIDs())
	}
	if !ModelInstalled(home, spec.ID) {
		return nil, fmt.Errorf("local ASR model %q is not installed (missing: %s) — run `vivat asr install`", spec.ID, strings.Join(MissingFiles(home, spec.ID), ", "))
	}
	if !RuntimeInstalled(home) {
		return nil, fmt.Errorf("local ASR runtime (onnxruntime-web %s) is missing — run `vivat asr install`", RuntimeVersion)
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	audioBytes, audioMime, _, err := resolveAudio(rctx, host, ref)
	if err != nil {
		return nil, err
	}

	release, queued, qerr := acquireLocal(rctx, home)
	if qerr != nil {
		if errors.Is(rctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("local ASR timed out after %s while waiting in the ASR queue (model %s)", timeout, spec.ID)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("local ASR queue: %w", qerr)
	}
	defer release()

	dir := ModelDir(home, spec.ID)
	rtDir := RuntimeDir(home)
	allowedRuntime := make(map[string]bool, len(RuntimeFiles))
	for _, rf := range RuntimeFiles {
		allowedRuntime[rf.Name] = true
	}
	results := make(chan pagePayload, 1)
	pageErrs := make(chan string, 1)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Cache-Control", "no-store")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(indexHTML)
		case r.Method == http.MethodGet && r.URL.Path == "/app.js":
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			_, _ = w.Write(appJS)
		case r.Method == http.MethodGet && r.URL.Path == "/meta":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(metaJSON)
		case r.Method == http.MethodGet && r.URL.Path == "/tokens":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			http.ServeFile(w, r, filepath.Join(dir, "tokens.txt"))
		case r.Method == http.MethodGet && r.URL.Path == "/model":
			w.Header().Set("Content-Type", "application/octet-stream")
			http.ServeFile(w, r, filepath.Join(dir, "model.int8.onnx"))
		case r.Method == http.MethodGet && r.URL.Path == "/vad":
			w.Header().Set("Content-Type", "application/octet-stream")
			http.ServeFile(w, r, filepath.Join(dir, "silero_vad.onnx"))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/ort/"):
			name := strings.TrimPrefix(r.URL.Path, "/ort/")
			if !allowedRuntime[name] {
				http.NotFound(w, r)
				return
			}
			http.ServeFile(w, r, filepath.Join(rtDir, name))
		case r.Method == http.MethodGet && r.URL.Path == "/audio":
			ct := audioMime
			if ct == "" {
				ct = "application/octet-stream"
			}
			w.Header().Set("Content-Type", ct)
			_, _ = w.Write(audioBytes)
		case r.Method == http.MethodPost && r.URL.Path == "/result":
			body, rerr := io.ReadAll(io.LimitReader(r.Body, 256<<20))
			if rerr != nil {
				http.Error(w, rerr.Error(), http.StatusBadRequest)
				return
			}
			var p pagePayload
			if jerr := json.Unmarshal(body, &p); jerr != nil {
				http.Error(w, jerr.Error(), http.StatusBadRequest)
				return
			}
			select {
			case results <- p:
			default:
			}
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/error":
			body, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
			select {
			case pageErrs <- strings.TrimSpace(string(body)):
			default:
			}
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	srv := &http.Server{Handler: handler}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	sess, err := host.Session(rctx)
	if err != nil {
		return nil, err
	}
	page, err := sess.NewPage(rctx)
	if err != nil {
		return nil, err
	}
	defer page.Close()
	q := url.Values{}
	q.Set("lang", lang)
	if opts.NoITN {
		q.Set("itn", "0")
	} else {
		q.Set("itn", "1")
	}
	pageURL := "http://" + ln.Addr().String() + "/?" + q.Encode()
	if err := page.Navigate(rctx, pageURL); err != nil {
		return nil, err
	}
	if err := page.WaitReady(rctx); err != nil {
		return nil, err
	}

	var pl pagePayload
	select {
	case pl = <-results:
	case msg := <-pageErrs:
		return nil, fmt.Errorf("local ASR page failed: %s", msg)
	case <-rctx.Done():
		if errors.Is(rctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("local ASR timed out after %s (model %s)", timeout, spec.ID)
		}
		return nil, rctx.Err()
	}
	if !pl.OK {
		return nil, errors.New("local ASR page returned an invalid result")
	}
	segs := pl.Segments
	if segs == nil {
		segs = []Segment{}
	}
	return &Result{
		Engine:   "local",
		Model:    spec.ID,
		Text:     pl.Text,
		Language: pl.Language,
		Emotion:  pl.Emotion,
		Event:    pl.Event,
		Duration: pl.Duration,
		Segments: segs,
		Chunks:   pl.Chunks,
		Timings:  pl.Timings,
		QueuedMs: int(queued / time.Millisecond),
	}, nil
}
