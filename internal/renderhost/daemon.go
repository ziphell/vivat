package renderhost

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/vivat-ai/vivat/internal/asr"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/matting"
	"github.com/vivat-ai/vivat/internal/ocr"
	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
	"github.com/vivat-ai/vivat/internal/version"
)

// renderOps is the set of operations the daemon performs with its warm host.
type renderOps interface {
	snapshot(ctx context.Context, opts timeline.SnapshotOptions) (*timeline.SnapshotResult, error)
	export(ctx context.Context, opts timeline.ExportOptions) (*timeline.ExportResult, error)
	storyboard(ctx context.Context, opts timeline.StoryboardOptions) (*timeline.StoryboardResult, error)
	renderCheck(ctx context.Context, path string, opts timeline.RenderCheckOptions) ([]timeline.CheckIssue, *timeline.CheckRenderInfo, error)
	audioLevels(ctx context.Context, path string, bucketSeconds float64) (*timeline.AudioLevelsResult, error)
	audioLoudness(ctx context.Context, path string) (*timeline.AudioLevelsResult, error)
	recordingFrames(ctx context.Context, ref string, opts recording.FramesOptions) ([]recording.Frame, error)
	recordingSheet(ctx context.Context, ref string, opts recording.SheetOptions) (*recording.SheetResult, error)
	recordingAudio(ctx context.Context, ref string, opts recording.AudioOptions) (*recording.AudioResult, error)
	recordingBeats(ctx context.Context, ref string, bucketSeconds, sensitivity float64) (*recording.BeatsResult, error)
	recordingLoudness(ctx context.Context, ref string, from, to float64) (*recording.LoudnessResult, error)
	recordingAnalyze(ctx context.Context, ref string, opts recording.MotionOptions) (*recording.MotionAnalysis, error)
	recordingRemux(ctx context.Context, ref string, opts recording.RemuxOptions) (*recording.RemuxResult, error)
	timelineAnalyze(ctx context.Context, path string, opts recording.MotionOptions) (*recording.TimelineMotionResult, error)
	shot(ctx context.Context, opts render.ShotOptions) ([]byte, error)
	cutoutLocal(ctx context.Context, req cutoutLocalReq) (*matting.Result, error)
	asrTranscribe(ctx context.Context, req asrTranscribeReq) (*asr.Result, error)
	embed(ctx context.Context, req embedReq) (*embed.Result, error)
	ocrRun(ctx context.Context, req ocrRunReq) (*ocr.Result, error)
}

type timelineOps struct{ host *render.Host }

func (o timelineOps) snapshot(ctx context.Context, opts timeline.SnapshotOptions) (*timeline.SnapshotResult, error) {
	return timeline.Snapshot(ctx, o.host, opts)
}

func (o timelineOps) export(ctx context.Context, opts timeline.ExportOptions) (*timeline.ExportResult, error) {
	return timeline.Export(ctx, o.host, opts)
}

func (o timelineOps) storyboard(ctx context.Context, opts timeline.StoryboardOptions) (*timeline.StoryboardResult, error) {
	return timeline.Storyboard(ctx, o.host, opts)
}

func (o timelineOps) renderCheck(ctx context.Context, path string, opts timeline.RenderCheckOptions) ([]timeline.CheckIssue, *timeline.CheckRenderInfo, error) {
	return timeline.RunRenderCheckWithOptions(ctx, o.host, path, opts)
}

func (o timelineOps) audioLevels(ctx context.Context, path string, bucketSeconds float64) (*timeline.AudioLevelsResult, error) {
	return timeline.AudioLevels(ctx, o.host, path, bucketSeconds)
}

func (o timelineOps) audioLoudness(ctx context.Context, path string) (*timeline.AudioLevelsResult, error) {
	return timeline.AudioLoudness(ctx, o.host, path, timeline.LoudnessOptions{})
}

func (o timelineOps) recordingFrames(ctx context.Context, ref string, opts recording.FramesOptions) ([]recording.Frame, error) {
	return recording.Frames(ctx, o.host, ref, opts)
}

func (o timelineOps) recordingSheet(ctx context.Context, ref string, opts recording.SheetOptions) (*recording.SheetResult, error) {
	return recording.Sheet(ctx, o.host, ref, opts)
}

func (o timelineOps) recordingAudio(ctx context.Context, ref string, opts recording.AudioOptions) (*recording.AudioResult, error) {
	return recording.AudioWithOptions(ctx, o.host, ref, opts)
}

func (o timelineOps) recordingBeats(ctx context.Context, ref string, bucketSeconds, sensitivity float64) (*recording.BeatsResult, error) {
	return recording.Beats(ctx, o.host, ref, bucketSeconds, sensitivity)
}

func (o timelineOps) recordingLoudness(ctx context.Context, ref string, from, to float64) (*recording.LoudnessResult, error) {
	return recording.Loudness(ctx, o.host, ref, timeline.LoudnessOptions{From: from, To: to})
}

func (o timelineOps) recordingAnalyze(ctx context.Context, ref string, opts recording.MotionOptions) (*recording.MotionAnalysis, error) {
	return recording.Analyze(ctx, o.host, ref, opts)
}

func (o timelineOps) recordingRemux(ctx context.Context, ref string, opts recording.RemuxOptions) (*recording.RemuxResult, error) {
	return recording.Remux(ctx, o.host, ref, opts)
}

func (o timelineOps) timelineAnalyze(ctx context.Context, path string, opts recording.MotionOptions) (*recording.TimelineMotionResult, error) {
	return recording.AnalyzeTimeline(ctx, o.host, path, opts)
}

func (o timelineOps) shot(ctx context.Context, opts render.ShotOptions) ([]byte, error) {
	return o.host.RenderHTML(ctx, opts)
}

func (o timelineOps) cutoutLocal(ctx context.Context, req cutoutLocalReq) (*matting.Result, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	return matting.CutoutLocal(ctx, o.host, cfg, req.Ref, matting.Options{
		Engine: "local", LocalModel: req.LocalModel, Timeout: req.Timeout,
		Contour: req.Contour, ContourColor: req.ContourColor, ContourSize: req.ContourSize,
		CropBackground: req.CropBackground, Save: req.Save, OutPath: req.OutPath,
	})
}

func (o timelineOps) asrTranscribe(ctx context.Context, req asrTranscribeReq) (*asr.Result, error) {
	return asr.TranscribeLocal(ctx, o.host, req.Ref, asr.Options{
		Language: req.Language, NoITN: req.NoITN, Timeout: req.Timeout, Model: req.Model,
	})
}

func (o timelineOps) embed(ctx context.Context, req embedReq) (*embed.Result, error) {
	return embed.RunLocal(ctx, o.host, embed.Job{Texts: req.Texts, Images: req.Images, Dim: req.Dim}, embed.Options{
		Timeout: req.Timeout, Model: req.Model,
	})
}

func (o timelineOps) ocrRun(ctx context.Context, req ocrRunReq) (*ocr.Result, error) {
	return ocr.RunLocal(ctx, o.host, req.Ref, req.Options)
}

type daemon struct {
	token  string
	port   int
	ops    renderOps
	idle   time.Duration
	last   atomic.Int64 // unix nanos of the last activity
	active atomic.Int32 // requests in flight
	// exportSlots bounds concurrent video exports in this daemon (nil means
	// unlimited). Extra exports wait in FIFO order while still counting as
	// active, so the idle timeout never stops the daemon with work queued.
	exportSlots chan struct{}

	stopOnce sync.Once
	stopCh   chan struct{}
}

// exportParallel is how many exports the daemon runs at once: the shared
// timeline.ExportParallelLimit (VIVAT_EXPORT_PARALLEL, legacy
// VIVAT_RENDER_EXPORT_PARALLEL, default 1).
func exportParallel() int {
	return timeline.ExportParallelLimit()
}

func (d *daemon) touch() { d.last.Store(time.Now().UnixNano()) }

func (d *daemon) requestStop() {
	d.stopOnce.Do(func() { close(d.stopCh) })
}

func (d *daemon) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := ""
		if h := r.Header.Get("Authorization"); len(h) > len("Bearer ") && h[:len("Bearer ")] == "Bearer " {
			got = h[len("Bearer "):]
		}
		if subtle.ConstantTimeCompare([]byte(got), []byte(d.token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (d *daemon) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok": true, "protocol": Protocol, "pid": os.Getpid(), "version": version.Version,
	})
}

func (d *daemon) handleShutdown(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
	d.requestStop()
}

// setResult fills the JSON result of a JSON-only op.
func setResult(meta *response, v any, err error) {
	if err != nil {
		meta.Error = err.Error()
		return
	}
	raw, merr := json.Marshal(v)
	if merr != nil {
		meta.Error = "encode result: " + merr.Error()
		return
	}
	meta.OK = true
	meta.Result = raw
}

func (d *daemon) writeError(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/octet-stream")
	_ = writeFrame(w, response{OK: false, Error: msg}, nil)
}

func (d *daemon) handleRender(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	op := r.URL.Path[len("/render/"):]
	d.active.Add(1)
	defer d.active.Add(-1)
	d.touch()
	defer d.touch()

	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		d.writeError(w, "read request: "+err.Error())
		return
	}
	ctx := r.Context()
	if op == "export" && d.exportSlots != nil {
		if err := ctx.Err(); err != nil {
			d.writeError(w, "export wait: "+err.Error())
			return
		}
		select {
		case d.exportSlots <- struct{}{}:
			if err := ctx.Err(); err != nil {
				<-d.exportSlots
				d.writeError(w, "export wait: "+err.Error())
				return
			}
			defer func() { <-d.exportSlots }()
		case <-ctx.Done():
			d.writeError(w, "export wait: "+ctx.Err().Error())
			return
		}
	}
	var meta response
	var payload []byte
	switch op {
	case "snapshot":
		var opts timeline.SnapshotOptions
		if err := json.Unmarshal(body, &opts); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.snapshot(ctx, opts)
		if res != nil {
			meta.Snapshot = &SnapshotMeta{Mime: res.Mime, Width: res.Width, Height: res.Height, At: res.At, Warnings: res.Warnings}
			payload = res.Image
		}
		if rerr != nil {
			meta.Error = rerr.Error()
		} else {
			meta.OK = true
		}
	case "export":
		var opts timeline.ExportOptions
		if err := json.Unmarshal(body, &opts); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.export(ctx, opts)
		if rerr != nil {
			meta.Error = rerr.Error()
		} else if res != nil {
			meta.OK = true
			meta.Export = &ExportMeta{
				Mime: res.Mime, Container: res.Container, Bytes: res.Bytes, Chunks: res.Chunks,
				Duration: res.Duration, Warnings: res.Warnings, Width: res.Width, Height: res.Height,
				FPS: res.FPS, Bitrate: res.Bitrate, Quality: res.Quality, Loudness: res.Loudness,
			}
			payload = res.Data
		} else {
			meta.OK = true
		}
	case "storyboard":
		var opts timeline.StoryboardOptions
		if err := json.Unmarshal(body, &opts); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.storyboard(ctx, opts)
		if rerr != nil {
			meta.Error = rerr.Error()
		} else if res != nil {
			meta.OK = true
			meta.Storyboard = &StoryboardMeta{
				Mime: res.Mime, Width: res.Width, Height: res.Height, Columns: res.Columns,
				Times: res.Times, Warnings: res.Warnings,
			}
			payload = res.Image
		} else {
			meta.OK = true
		}
	case "check_render":
		var req checkRenderReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		issues, info, rerr := d.ops.renderCheck(ctx, req.Path, req.Options)
		setResult(&meta, RenderCheckResult{Issues: issues, Info: info}, rerr)
	case "audio_levels":
		var req audioLevelsReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.audioLevels(ctx, req.Path, req.BucketSeconds)
		setResult(&meta, res, rerr)
	case "audio_loudness":
		var req audioLoudnessReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.audioLoudness(ctx, req.Path)
		setResult(&meta, res, rerr)
	case "recording_frames":
		var req recordingFramesReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		frames, rerr := d.ops.recordingFrames(ctx, req.Ref, req.Options)
		setResult(&meta, frames, rerr)
	case "recording_sheet":
		var req recordingSheetReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.recordingSheet(ctx, req.Ref, req.Options)
		if rerr != nil {
			meta.Error = rerr.Error()
		} else if res != nil {
			meta.OK = true
			meta.Sheet = res
			payload = res.Image
		} else {
			meta.OK = true
		}
	case "recording_audio":
		var req recordingAudioReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.recordingAudio(ctx, req.Ref, req.Options)
		setResult(&meta, res, rerr)
	case "recording_beats":
		var req recordingBeatsReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.recordingBeats(ctx, req.Ref, req.BucketSeconds, req.Sensitivity)
		setResult(&meta, res, rerr)
	case "recording_loudness":
		var req recordingLoudnessReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.recordingLoudness(ctx, req.Ref, req.From, req.To)
		setResult(&meta, res, rerr)
	case "recording_analyze":
		var req recordingAnalyzeReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.recordingAnalyze(ctx, req.Ref, req.Options)
		setResult(&meta, res, rerr)
	case "recording_remux":
		var req recordingRemuxReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.recordingRemux(ctx, req.Ref, req.Options)
		setResult(&meta, res, rerr)
	case "recording_mute":
		var req recordingMuteReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.recordingRemux(ctx, req.Ref, recording.RemuxOptions{
			Container: req.Options.Container, DiscardAudio: true, Timeout: req.Options.Timeout, Save: req.Options.Save,
		})
		setResult(&meta, res, rerr)
	case "timeline_analyze":
		var req timelineAnalyzeReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.timelineAnalyze(ctx, req.Path, req.Options)
		setResult(&meta, res, rerr)
	case "shot":
		var req shotReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		data, rerr := d.ops.shot(ctx, req.toOptions())
		if rerr != nil {
			meta.Error = rerr.Error()
		} else {
			meta.OK = true
			meta.Shot = &ShotMeta{Mime: shotMime(req.Format)}
			payload = data
		}
	case "cutout_local":
		var req cutoutLocalReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.cutoutLocal(ctx, req)
		setResult(&meta, res, rerr)
	case "asr_transcribe":
		var req asrTranscribeReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.asrTranscribe(ctx, req)
		setResult(&meta, res, rerr)
	case "embed":
		var req embedReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.embed(ctx, req)
		setResult(&meta, res, rerr)
	case "ocr_run":
		var req ocrRunReq
		if err := json.Unmarshal(body, &req); err != nil {
			d.writeError(w, "decode options: "+err.Error())
			return
		}
		res, rerr := d.ops.ocrRun(ctx, req)
		setResult(&meta, res, rerr)
	default:
		d.writeError(w, "unknown render op "+op)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_ = writeFrame(w, meta, payload)
}

// Serve runs the render daemon until it is told to stop, its browser host
// fails to start, or it has been idle for VIVAT_RENDER_DAEMON_IDLE. It is the
// hidden `vivat __render-host` entry point; returns the process exit code.
func Serve() int {
	return serveWith(timelineOpsFor, os.Stderr)
}

func timelineOpsFor() (renderOps, func(), error) {
	host, err := render.Shared()
	if err != nil {
		return nil, nil, err
	}
	return timelineOps{host: host}, render.CloseShared, nil
}

func serveWith(openOps func() (renderOps, func(), error), logw io.Writer) int {
	prepareDaemonProcess()
	ops, closeOps, err := openOps()
	if err != nil {
		fmt.Fprintln(logw, "render host:", err)
		return 1
	}
	if closeOps != nil {
		defer closeOps()
	}
	token, err := randomToken()
	if err != nil {
		fmt.Fprintln(logw, "render host:", err)
		return 1
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(logw, "render host:", err)
		return 1
	}
	port := ln.Addr().(*net.TCPAddr).Port
	var exportSlots chan struct{}
	if n := exportParallel(); n > 0 {
		exportSlots = make(chan struct{}, n)
	}
	d := &daemon{token: token, port: port, ops: ops, idle: idleTimeout(), stopCh: make(chan struct{}), exportSlots: exportSlots}
	d.touch()

	mux := http.NewServeMux()
	mux.HandleFunc("/health", d.auth(d.handleHealth))
	mux.HandleFunc("/shutdown", d.auth(d.handleShutdown))
	mux.HandleFunc("/render/", d.auth(d.handleRender))
	srv := &http.Server{Handler: mux}

	ident, ierr := currentIdentity()
	if ierr != nil {
		fmt.Fprintln(logw, "render host:", ierr)
		return 1
	}
	sc := ident
	sc.Port = port
	sc.Token = token
	sc.PID = os.Getpid()
	sc.StartedAt = time.Now().UTC().Format(time.RFC3339)
	if err := writeSidecar(sc); err != nil {
		fmt.Fprintln(logw, "render host:", err)
		return 1
	}
	defer removeSidecarIfOwner(token)

	// Two CLIs may race to spawn a daemon; whoever wrote the sidecar last
	// owns it, the other exits as soon as it notices.
	if !sidecarOwnedBy(token) {
		return 0
	}

	sigCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	// Also the cadence of the sidecar-ownership check (1s: one small file read).
	idleCheck := time.Second
	if d.idle > 0 && d.idle/4 < idleCheck {
		idleCheck = d.idle / 4
	}
	if idleCheck < 100*time.Millisecond {
		idleCheck = 100 * time.Millisecond
	}
	ticker := time.NewTicker(idleCheck)
	defer ticker.Stop()

	shutdown := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			_ = srv.Close()
		}
	}
	for {
		select {
		case <-d.stopCh:
			shutdown()
			return 0
		case <-sigCtx.Done():
			shutdown()
			return 0
		case err := <-serveErr:
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				fmt.Fprintln(logw, "render host:", err)
				return 1
			}
			return 0
		case now := <-ticker.C:
			if !sidecarOwnedBy(token) {
				// Someone replaced or cleaned the sidecar (rebuild, another daemon).
				shutdown()
				return 0
			}
			if d.idle > 0 && d.active.Load() == 0 {
				last := time.Unix(0, d.last.Load())
				if now.Sub(last) >= d.idle {
					shutdown()
					return 0
				}
			}
		}
	}
}
