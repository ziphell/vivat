package recording

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/mediaref"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/render"
)

//go:embed pages/mediabunny.min.mjs
var mediaBunnyBundle []byte

//go:embed pages/mute-page.js
var mutePageJS []byte

const maxMuteBytes = 8 << 30

// MuteOptions controls the lossless audio-track removal.
type MuteOptions struct {
	// Container is mp4 or webm; empty keeps the source container family
	// (webm for WebM sources, mp4 otherwise).
	Container string
	Timeout   time.Duration
	// Save stores the muted video in the asset library (default: scratch file).
	Save bool
}

// RemuxOptions controls a lossless MediaBunny remux: optional trim window and
// optional audio-track removal (video/audio packets are copied, not re-encoded).
type RemuxOptions struct {
	Container    string
	TrimStart    float64 // seconds (0 = start)
	TrimEnd      float64 // seconds (0 = to the end)
	DiscardAudio bool
	Timeout      time.Duration
	// Save stores the result in the asset library. Default writes a scratch
	// file into OutDir (or a fresh directory under $VIVAT_HOME/tmp).
	Save   bool
	OutDir string
}

// RemuxResult is the finished video stored as an asset.
type RemuxResult struct {
	Asset     assets.Asset `json:"asset"`
	Path      string       `json:"path"`
	Mime      string       `json:"mime"`
	Container string       `json:"container"`
	Bytes     int          `json:"bytes"`
	Width     int          `json:"width,omitempty"`
	Height    int          `json:"height,omitempty"`
	Duration  float64      `json:"duration,omitempty"`
}

// MarshalJSON omits the asset object for scratch remux files.
func (r RemuxResult) MarshalJSON() ([]byte, error) {
	type remuxJSON struct {
		Asset     *assets.Asset `json:"asset,omitempty"`
		Path      string        `json:"path"`
		Mime      string        `json:"mime"`
		Container string        `json:"container"`
		Bytes     int           `json:"bytes"`
		Width     int           `json:"width,omitempty"`
		Height    int           `json:"height,omitempty"`
		Duration  float64       `json:"duration,omitempty"`
	}
	out := remuxJSON{Path: r.Path, Mime: r.Mime, Container: r.Container, Bytes: r.Bytes, Width: r.Width, Height: r.Height, Duration: r.Duration}
	if r.Asset.ID != "" {
		asset := r.Asset
		out.Asset = &asset
	}
	return json.Marshal(out)
}

// MuteResult is kept as an alias for callers of the original Mute API.
type MuteResult = RemuxResult

type muteBridgeState struct {
	mu       sync.Mutex
	file     *os.File
	chunks   int
	end      int64
	writeErr error
	finished chan struct{}
	once     sync.Once
	msg      string
	progress float64
}

func (s *muteBridgeState) finish(msg string) {
	s.once.Do(func() {
		s.mu.Lock()
		s.msg = msg
		s.mu.Unlock()
		close(s.finished)
	})
}

func (s *muteBridgeState) message() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.msg
}

func mutePageHTML() string {
	return `<!doctype html>
<html><head><meta charset="utf-8"><title>vivat mute</title></head>
<body><script type="module" src="/mute-page.js"></script></body></html>`
}

// Mute removes every audio track from a video without re-encoding: MediaBunny
// remuxes the encoded video packets into a new MP4/WebM container inside the
// hidden Chromium page, so the picture stream is copied bit-for-bit and the
// output file has no audio track at all. The result is stored as a video asset.
func Mute(ctx context.Context, host *render.Host, ref string, opts MuteOptions) (*MuteResult, error) {
	return Remux(ctx, host, ref, RemuxOptions{Container: opts.Container, DiscardAudio: true, Timeout: opts.Timeout, Save: opts.Save})
}

// Remux copies the source's video (and audio unless DiscardAudio) packets into
// a new MP4/WebM container, optionally trimming to [TrimStart, TrimEnd]. No
// decode/re-encode happens; cuts snap to packet boundaries.
func Remux(ctx context.Context, host *render.Host, ref string, opts RemuxOptions) (*RemuxResult, error) {
	if host == nil {
		return nil, errors.New("video remux needs the system Chromium render host")
	}
	local, err := mediaref.Resolve(ref)
	if err != nil {
		return nil, err
	}
	probe, err := ProbeMedia(ref)
	if err != nil {
		return nil, err
	}
	if probe.MediaType != "video" {
		return nil, fmt.Errorf("%s is %s, not a video", local.Path, probe.MediaType)
	}
	if opts.DiscardAudio && !probe.HasAudio {
		return nil, fmt.Errorf("%s has no audio track — the video is already silent", local.Path)
	}
	duration := 0.0
	if probe.Duration != nil {
		duration = *probe.Duration
	}
	if opts.TrimStart < 0 || opts.TrimEnd < 0 {
		return nil, errors.New("trim times must be >= 0")
	}
	trimStart, trimEnd := opts.TrimStart, opts.TrimEnd
	hasTrim := trimStart > 0 || trimEnd > 0
	if hasTrim {
		if duration > 0 && trimStart >= duration {
			return nil, fmt.Errorf("trim start %.3fs is past the end of the video (%.3fs)", trimStart, duration)
		}
		if trimEnd <= 0 && duration > 0 {
			trimEnd = duration
		}
		if duration > 0 && trimEnd > duration {
			trimEnd = duration
		}
		if trimEnd <= trimStart {
			return nil, fmt.Errorf("empty trim window: start %.3fs >= end %.3fs", trimStart, trimEnd)
		}
	}
	container := strings.ToLower(strings.TrimSpace(opts.Container))
	if container == "" {
		if strings.Contains(strings.ToLower(local.Mime), "webm") {
			container = "webm"
		} else {
			container = "mp4"
		}
	}
	var mime string
	switch container {
	case "mp4":
		mime = "video/mp4"
	case "webm":
		mime = "video/webm"
	default:
		return nil, fmt.Errorf("unknown container %q (mp4|webm)", container)
	}
	inputPath, err := pathx.Abs(local.Path)
	if err != nil {
		return nil, err
	}
	job := map[string]any{"path": inputPath, "container": container, "discardAudio": opts.DiscardAudio}
	if hasTrim {
		job["trimStart"], job["trimEnd"] = trimStart, trimEnd
	}
	jobJSON, err := json.Marshal(job)
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp("", "vivat-remux-*.bin")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()
	state := &muteBridgeState{file: tmp, finished: make(chan struct{})}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("start remux bridge: %w", err)
	}
	srv := &http.Server{Handler: muteHandler(jobJSON, state, inputPath)}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()
	base := "http://" + ln.Addr().String()

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	sess, err := host.Session(ctx)
	if err != nil {
		return nil, err
	}
	page, err := sess.NewPage(ctx)
	if err != nil {
		return nil, err
	}
	defer page.Close()
	if err := page.Navigate(ctx, base+"/page.html"); err != nil {
		return nil, err
	}
	if err := page.WaitReady(ctx); err != nil {
		return nil, err
	}
	if err := page.WaitFor(ctx, `typeof window.__mute === "function"`); err != nil {
		return nil, err
	}
	muteErr := make(chan error, 1)
	go func() {
		_, err := page.Eval(ctx, "window.__mute()")
		muteErr <- err
	}()
	select {
	case <-state.finished:
	case rerr := <-muteErr:
		select {
		case <-state.finished:
		case <-time.After(5 * time.Second):
			if rerr != nil {
				return nil, fmt.Errorf("remux page: %w", rerr)
			}
			return nil, errors.New("remux page returned without finishing")
		case <-ctx.Done():
			return nil, fmt.Errorf("remux timed out: %w", ctx.Err())
		}
	case <-ctx.Done():
		return nil, fmt.Errorf("remux timed out after %s: %w", timeout, ctx.Err())
	}
	if msg := state.message(); msg != "" {
		return nil, fmt.Errorf("remux failed: %s", msg)
	}
	state.mu.Lock()
	werr := state.writeErr
	end := state.end
	state.mu.Unlock()
	if werr != nil {
		return nil, werr
	}
	if end <= 0 {
		return nil, errors.New("remux produced no output")
	}
	data := make([]byte, end)
	if _, rerr := tmp.ReadAt(data, 0); rerr != nil && !errors.Is(rerr, io.EOF) {
		return nil, rerr
	}
	var asset assets.Asset
	blob := ""
	if opts.Save {
		store := assets.NewStore(config.Home())
		a, perr := store.PutBytes(data, mime, assets.Source{Kind: "recording", Name: filepath.Base(local.Path)})
		if perr != nil {
			return nil, perr
		}
		asset = a
		blob, _ = store.BlobPath(asset.ID)
		if abs, aerr := pathx.Abs(blob); aerr == nil {
			blob = abs
		}
	} else {
		outDir, derr := config.ScratchDir(opts.OutDir, "remux")
		if derr != nil {
			return nil, derr
		}
		ext := ".mp4"
		if container == "webm" {
			ext = ".webm"
		}
		blob = filepath.Join(outDir, "video"+ext)
		if werr := os.WriteFile(blob, data, 0o644); werr != nil {
			return nil, werr
		}
	}
	if hasTrim {
		duration = trimEnd - trimStart
	}
	return &RemuxResult{
		Asset: asset, Path: blob, Mime: mime, Container: container,
		Bytes: len(data), Width: probe.Width, Height: probe.Height, Duration: duration,
	}, nil
}

func muteHandler(jobJSON []byte, state *muteBridgeState, sourcePath string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/page.html", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(mutePageHTML()))
	})
	mux.HandleFunc("/mute-page.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(mutePageJS)
	})
	mux.HandleFunc("/mediabunny.mjs", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(mediaBunnyBundle)
	})
	mux.HandleFunc("/bridge/job", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jobJSON)
	})
	// The source file is served with Range support so MediaBunny's UrlSource
	// can read only the byte ranges it needs (moov / packet tables / packets).
	mux.HandleFunc("/source", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("path") != sourcePath {
			http.NotFound(w, r)
			return
		}
		f, err := os.Open(sourcePath)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, info.Name(), info.ModTime(), f)
	})
	mux.HandleFunc("/bridge/chunk", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		pos, err := strconv.ParseInt(r.URL.Query().Get("pos"), 10, 64)
		if err != nil || pos < 0 {
			http.Error(w, "invalid pos", http.StatusBadRequest)
			return
		}
		data, err := io.ReadAll(io.LimitReader(r.Body, maxMuteBytes))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if pos+int64(len(data)) > maxMuteBytes {
			http.Error(w, "output is too large", http.StatusRequestEntityTooLarge)
			return
		}
		state.mu.Lock()
		if state.writeErr == nil && len(data) > 0 {
			if _, werr := state.file.WriteAt(data, pos); werr != nil {
				state.writeErr = fmt.Errorf("write mute chunk: %w", werr)
			} else if end := pos + int64(len(data)); end > state.end {
				state.end = end
			}
		}
		state.chunks++
		state.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/bridge/progress", func(w http.ResponseWriter, r *http.Request) {
		if ratio, err := strconv.ParseFloat(r.URL.Query().Get("ratio"), 64); err == nil {
			state.mu.Lock()
			state.progress = ratio
			state.mu.Unlock()
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/bridge/finish", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		state.finish(strings.TrimSpace(string(body)))
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}
