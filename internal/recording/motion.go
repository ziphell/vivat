package recording

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/mediaref"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// motionPageBundle is the page script that decodes a recording in Chromium and
// reports per-pair picture-change metrics. It never classifies: the Go side
// does, so the semantics are testable without a browser.
//
//go:embed pages/motion-page.js
var motionPageBundle []byte

// MotionOptions selects the window and resolution of a local picture-change
// measurement (no model, no network).
type MotionOptions struct {
	FPS        float64 // samples per second (0.1..10; default 5 = 0.2s per sample)
	Start      float64 // window start in seconds
	End        float64 // window end in seconds (0 = to the end)
	MaxEdge    int     // longest edge of each analysed frame (default 256)
	Threshold  float64 // minimum event score to report (0,1] (default 0.3)
	MaxSamples int     // ceiling on analysed samples (default 600)
	Timeout    time.Duration
}

// Analyze measures picture change locally and classifies cuts vs fast camera
// moves. It uses the same Chromium render host as frame extraction, opening one
// page that loads the video once and samples the window at the asked rate.
func Analyze(ctx context.Context, host *render.Host, ref string, opts MotionOptions) (*MotionAnalysis, error) {
	local, err := mediaref.Resolve(ref)
	if err != nil {
		return nil, err
	}
	if host == nil {
		return nil, errors.New("motion analysis needs the system Chromium render host")
	}
	probe, err := ProbeMedia(ref)
	if err != nil {
		return nil, err
	}
	if probe.MediaType == "image" {
		return nil, fmt.Errorf("%s is an image; motion analysis needs a video", local.Path)
	}
	if probe.MediaType == "audio" || (probe.Width == 0 && probe.Height == 0) {
		return nil, fmt.Errorf("%s has no picture; motion analysis needs a video", local.Path)
	}
	duration := 0.0
	if probe.Duration != nil {
		duration = *probe.Duration
	}
	if duration <= 0 {
		return nil, fmt.Errorf("cannot determine duration of %s (probe: %s)", local.Path, probe.Message)
	}
	start := opts.Start
	if start < 0 {
		start = 0
	}
	end := opts.End
	if end <= 0 || end > duration {
		end = duration
	}
	if start >= end {
		return nil, fmt.Errorf("empty window: start %.3fs >= end %.3fs", start, end)
	}
	fps := opts.FPS
	if fps <= 0 {
		fps = MotionDefaultFPS
	}
	fps = math.Min(10, math.Max(0.1, fps))
	maxEdge := opts.MaxEdge
	if maxEdge <= 0 {
		maxEdge = MotionDefaultMaxEdge
	}
	maxEdge = int(math.Min(1024, math.Max(64, float64(maxEdge))))
	threshold := opts.Threshold
	if threshold <= 0 {
		threshold = MotionDefaultThreshold
	}
	threshold = math.Min(1, math.Max(0.01, threshold))
	maxSamples := opts.MaxSamples
	if maxSamples <= 0 {
		maxSamples = MotionDefaultMaxSamples
	}
	maxSamples = int(math.Min(1000, math.Max(10, float64(maxSamples))))

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("start motion page server: %w", err)
	}
	base := "http://" + ln.Addr().String()
	mux := http.NewServeMux()
	mux.HandleFunc("/page.html", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><meta charset="utf-8"><body><script src="/motion-page.js"></script></body>`))
	})
	mux.HandleFunc("/motion-page.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		_, _ = w.Write(motionPageBundle)
	})
	mux.HandleFunc("/media", func(w http.ResponseWriter, r *http.Request) {
		file, ferr := os.Open(local.Path)
		if ferr != nil {
			http.Error(w, ferr.Error(), http.StatusNotFound)
			return
		}
		defer file.Close()
		info, serr := file.Stat()
		if serr != nil {
			http.Error(w, serr.Error(), http.StatusInternalServerError)
			return
		}
		contentType := probe.Mime
		if contentType == "" {
			contentType = mime.TypeByExtension(strings.ToLower(filepath.Ext(local.Path)))
		}
		if contentType == "" {
			contentType = "video/mp4"
		}
		w.Header().Set("Content-Type", contentType)
		http.ServeContent(w, r, filepath.Base(local.Path), info.ModTime(), file)
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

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
	if err := page.WaitFor(ctx, `window.__motionReady === true`); err != nil {
		return nil, err
	}
	cfg := map[string]any{
		"mediaUrl":   base + "/media",
		"fps":        fps,
		"fromMs":     int64(math.Round(start * 1000)),
		"toMs":       int64(math.Round(end * 1000)),
		"maxEdge":    maxEdge,
		"threshold":  threshold,
		"maxSamples": maxSamples,
	}
	cfgJSON, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	raw, err := page.Eval(ctx, "window.__analyze("+string(cfgJSON)+")")
	if err != nil {
		return nil, err
	}
	var answer struct {
		OK       bool               `json:"ok"`
		Error    string             `json:"error"`
		Duration int64              `json:"durationMs"`
		Width    int                `json:"width"`
		Height   int                `json:"height"`
		Motion   *RawMotionAnalysis `json:"motion"`
	}
	if err := json.Unmarshal([]byte(raw), &answer); err != nil {
		return nil, fmt.Errorf("decode motion analysis: %w (%s)", err, raw)
	}
	if !answer.OK {
		return nil, fmt.Errorf("motion analysis failed: %s", answer.Error)
	}
	if answer.Motion == nil {
		return nil, errors.New("motion analysis returned no measurements")
	}
	analysis := ClassifyMotion(*answer.Motion)
	if probe.HasAudio {
		fromMs := int64(math.Round(start * 1000))
		toMs := int64(math.Round(end * 1000))
		analysis.AudioEnergyTimeline = audioEnergyTimeline(ctx, host, local.Path, fromMs, toMs)
	}
	return &analysis, nil
}

// audioTimelineMaxPoints matches the Craft side: at most this many RMS points on the envelope.
const audioTimelineMaxPoints = 120

// audioEnergyTimeline returns the audio RMS envelope over [fromMs, toMs), aligned to the
// recording clock, best-effort: an unreadable or silent track leaves the slice empty. Decoding
// uses the same Chromium WebAudio path beats uses; no external tool is involved.
func audioEnergyTimeline(ctx context.Context, host *render.Host, path string, fromMs, toMs int64) []MotionAudioPoint {
	windowSec := float64(toMs-fromMs) / 1000
	if windowSec <= 0 {
		return []MotionAudioPoint{}
	}
	bucket := windowSec / audioTimelineMaxPoints
	if bucket < 0.1 {
		bucket = 0.1
	}
	levels, err := timeline.AudioLevels(ctx, host, path, bucket)
	if err != nil || levels == nil || !levels.OK || len(levels.RMS) == 0 {
		return []MotionAudioPoint{}
	}
	bucketSeconds := levels.BucketSeconds
	if bucketSeconds <= 0 {
		bucketSeconds = bucket
	}
	stepMs := bucketSeconds * 1000
	out := make([]MotionAudioPoint, 0, audioTimelineMaxPoints)
	for i, rms := range levels.RMS {
		t := int64(math.Round(float64(i) * stepMs))
		if t < fromMs {
			continue
		}
		if t >= toMs || len(out) >= audioTimelineMaxPoints {
			break
		}
		rms = math.Min(1, math.Max(0, rms))
		out = append(out, MotionAudioPoint{TMs: t, RMS: roundTo(rms, 4)})
	}
	return out
}
