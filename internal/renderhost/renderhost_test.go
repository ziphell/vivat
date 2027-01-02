package renderhost

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/asr"
	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/matting"
	"github.com/vivat-ai/vivat/internal/ocr"
	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

type fakeOps struct {
	mu    sync.Mutex
	extra fakeExtra

	snapOpts timeline.SnapshotOptions
	snapOut  *timeline.SnapshotResult
	snapErr  error

	exportOpts timeline.ExportOptions
	exportOut  *timeline.ExportResult
	exportErr  error

	storyboardOpts timeline.StoryboardOptions
	storyboardOut  *timeline.StoryboardResult
	storyboardErr  error

	cutoutOpts cutoutLocalReq
	cutoutOut  *matting.Result
	cutoutErr  error

	asrOpts asrTranscribeReq
	asrOut  *asr.Result
	asrErr  error

	embedOpts embedReq
	embedOut  *embed.Result
	embedErr  error

	calls int

	// exportHook, when set, runs at the start of an export call (used by
	// concurrency tests to block and observe overlapping exports).
	exportHook func()
}

func (f *fakeOps) snapshot(_ context.Context, opts timeline.SnapshotOptions) (*timeline.SnapshotResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.snapOpts = opts
	return f.snapOut, f.snapErr
}

func (f *fakeOps) export(_ context.Context, opts timeline.ExportOptions) (*timeline.ExportResult, error) {
	f.mu.Lock()
	hook := f.exportHook
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.exportOpts = opts
	return f.exportOut, f.exportErr
}

func (f *fakeOps) storyboard(_ context.Context, opts timeline.StoryboardOptions) (*timeline.StoryboardResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.storyboardOpts = opts
	return f.storyboardOut, f.storyboardErr
}

type fakeExtra struct {
	check            *RenderCheckResult
	checkErr         error
	levels           *timeline.AudioLevelsResult
	levelsErr        error
	frames           []recording.Frame
	framesErr        error
	sheet            *recording.SheetResult
	sheetErr         error
	audio            *recording.AudioResult
	beats            *recording.BeatsResult
	loudness         *recording.LoudnessResult
	analysis         *recording.MotionAnalysis
	mute             *recording.MuteResult
	timelineAnalysis *recording.TimelineMotionResult
	shotData         []byte
	lastShotOpts     render.ShotOptions
	lastRemux        recording.RemuxOptions
	lastOpRef        string
	lastOpPath       string
	lastBucket       float64
}

func (f *fakeOps) renderCheck(_ context.Context, path string, _ timeline.RenderCheckOptions) ([]timeline.CheckIssue, *timeline.CheckRenderInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.extra.lastOpPath = path
	if f.extra.checkErr != nil {
		return nil, nil, f.extra.checkErr
	}
	if f.extra.check != nil {
		return f.extra.check.Issues, f.extra.check.Info, nil
	}
	return nil, nil, nil
}

func (f *fakeOps) audioLevels(_ context.Context, path string, bucketSeconds float64) (*timeline.AudioLevelsResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.extra.lastOpPath = path
	f.extra.lastBucket = bucketSeconds
	return f.extra.levels, f.extra.levelsErr
}

func (f *fakeOps) audioLoudness(_ context.Context, path string) (*timeline.AudioLevelsResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.extra.lastOpPath = path
	return f.extra.levels, f.extra.levelsErr
}

func (f *fakeOps) recordingFrames(_ context.Context, ref string, _ recording.FramesOptions) ([]recording.Frame, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.extra.lastOpRef = ref
	return f.extra.frames, f.extra.framesErr
}

func (f *fakeOps) recordingSheet(_ context.Context, ref string, _ recording.SheetOptions) (*recording.SheetResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.extra.lastOpRef = ref
	return f.extra.sheet, f.extra.sheetErr
}

func (f *fakeOps) recordingAudio(_ context.Context, ref string, _ recording.AudioOptions) (*recording.AudioResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.extra.lastOpRef = ref
	return f.extra.audio, nil
}

func (f *fakeOps) recordingBeats(_ context.Context, ref string, bucketSeconds, _ float64) (*recording.BeatsResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.extra.lastOpRef = ref
	f.extra.lastBucket = bucketSeconds
	return f.extra.beats, nil
}

func (f *fakeOps) recordingLoudness(_ context.Context, ref string, _, _ float64) (*recording.LoudnessResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.extra.lastOpRef = ref
	return f.extra.loudness, nil
}

func (f *fakeOps) recordingAnalyze(_ context.Context, ref string, _ recording.MotionOptions) (*recording.MotionAnalysis, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.extra.lastOpRef = ref
	return f.extra.analysis, nil
}

func (f *fakeOps) timelineAnalyze(_ context.Context, path string, _ recording.MotionOptions) (*recording.TimelineMotionResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.extra.lastOpPath = path
	return f.extra.timelineAnalysis, nil
}

func (f *fakeOps) shot(_ context.Context, opts render.ShotOptions) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.extra.lastShotOpts = opts
	return f.extra.shotData, nil
}

func (f *fakeOps) recordingRemux(_ context.Context, ref string, opts recording.RemuxOptions) (*recording.RemuxResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.extra.lastOpRef = ref
	f.extra.lastRemux = opts
	return f.extra.mute, nil
}

func (f *fakeOps) cutoutLocal(_ context.Context, req cutoutLocalReq) (*matting.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.cutoutOpts = req
	return f.cutoutOut, f.cutoutErr
}

func (f *fakeOps) asrTranscribe(_ context.Context, req asrTranscribeReq) (*asr.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.asrOpts = req
	return f.asrOut, f.asrErr
}

func (f *fakeOps) embed(_ context.Context, req embedReq) (*embed.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.embedOpts = req
	return f.embedOut, f.embedErr
}

func (f *fakeOps) ocrRun(_ context.Context, _ ocrRunReq) (*ocr.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return &ocr.Result{}, nil
}

func (f *fakeOps) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// startFakeDaemon serves the daemon handlers with fake ops and writes the
// sidecar for the current (test) binary identity, so Try* connects to it
// without spawning anything.
func startFakeDaemon(t *testing.T, ops renderOps, token string) *daemon {
	t.Helper()
	return startFakeDaemonSlots(t, ops, token, nil)
}

func startFakeDaemonSlots(t *testing.T, ops renderOps, token string, exportSlots chan struct{}) *daemon {
	t.Helper()
	d := &daemon{token: token, ops: ops, stopCh: make(chan struct{}), exportSlots: exportSlots}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", d.auth(d.handleHealth))
	mux.HandleFunc("/shutdown", d.auth(d.handleShutdown))
	mux.HandleFunc("/render/", d.auth(d.handleRender))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	d.port = ln.Addr().(*net.TCPAddr).Port
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	ident, err := currentIdentity()
	if err != nil {
		t.Fatal(err)
	}
	sc := ident
	sc.Port = d.port
	sc.Token = token
	sc.PID = os.Getpid()
	if err := writeSidecar(sc); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = srv.Close()
		removeSidecarIfOwner(token)
	})
	return d
}

func TestTrySnapshotUsesWarmDaemon(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	ops := &fakeOps{snapOut: &timeline.SnapshotResult{
		Image: []byte("JPEGDATA"), Mime: "image/jpeg", Width: 640, Height: 360, At: 1.5, Warnings: []string{"w1"},
	}}
	startFakeDaemon(t, ops, "tok-1")

	res, handled, err := TrySnapshot(context.Background(), timeline.SnapshotOptions{DocumentPath: "relative/dir", At: 1.5})
	if err != nil || !handled {
		t.Fatalf("TrySnapshot handled=%v err=%v", handled, err)
	}
	if !bytes.Equal(res.Image, []byte("JPEGDATA")) || res.Mime != "image/jpeg" || res.Width != 640 || res.Height != 360 || res.At != 1.5 {
		t.Fatalf("result = %+v", res)
	}
	if len(res.Warnings) != 1 || res.Warnings[0] != "w1" {
		t.Fatalf("warnings = %v", res.Warnings)
	}
	if !filepath.IsAbs(ops.snapOpts.DocumentPath) || ops.snapOpts.At != 1.5 {
		t.Fatalf("daemon received options = %+v", ops.snapOpts)
	}
}

func TestTryExportAndStoryboardRoundTripPayloads(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	media := bytes.Repeat([]byte{0xAB, 0xCD}, 300000) // 600 KB
	ops := &fakeOps{
		exportOut: &timeline.ExportResult{
			Data: media, Mime: "video/mp4", Container: "mp4", Bytes: len(media), Chunks: 3,
			Duration: 5, Width: 1080, Height: 1920, FPS: 30, Bitrate: 6000000, Quality: "high",
		},
		storyboardOut: &timeline.StoryboardResult{
			Image: []byte("PNGSHEET"), Mime: "image/png", Width: 1280, Height: 640, Columns: 4,
			Times: []float64{0, 1, 2},
		},
	}
	startFakeDaemon(t, ops, "tok-2")

	res, handled, err := TryExport(context.Background(), timeline.ExportOptions{DocumentPath: "dir", Container: "mp4"})
	if err != nil || !handled {
		t.Fatalf("TryExport handled=%v err=%v", handled, err)
	}
	if !bytes.Equal(res.Data, media) || res.Container != "mp4" || res.Chunks != 3 || res.Width != 1080 || res.FPS != 30 || res.Quality != "high" {
		t.Fatalf("export result = %+v (data %d bytes)", res, len(res.Data))
	}
	if ops.exportOpts.DocumentPath != mustAbs(t, "dir") || ops.exportOpts.Doc != nil {
		t.Fatalf("daemon export options = %+v", ops.exportOpts)
	}

	sb, handled, err := TryStoryboard(context.Background(), timeline.StoryboardOptions{DocumentPath: "dir", Every: 1})
	if err != nil || !handled {
		t.Fatalf("TryStoryboard handled=%v err=%v", handled, err)
	}
	if !bytes.Equal(sb.Image, []byte("PNGSHEET")) || sb.Columns != 4 || len(sb.Times) != 3 || sb.Width != 1280 {
		t.Fatalf("storyboard result = %+v", sb)
	}
}

func TestTryCutoutLocalUsesDaemon(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	out := &matting.Result{
		Engine: "local", Model: "birefnet-lite", Path: `C:/tmp/cutout.png`,
		Width: 640, Height: 480, Bytes: 1234, QueuedMs: 1500, TotalMs: 6000,
	}
	ops := &fakeOps{cutoutOut: out}
	startFakeDaemon(t, ops, "tok-cutout")

	res, handled, err := TryCutoutLocal(context.Background(), "relative/in.jpg", matting.Options{
		Engine: "local", LocalModel: "birefnet-lite", Timeout: 90 * time.Second,
		Contour: true, ContourColor: "#ffffff", ContourSize: 8, CropBackground: true,
	})
	if err != nil || !handled || res == nil {
		t.Fatalf("TryCutoutLocal handled=%v err=%v res=%v", handled, err, res)
	}
	if res.Model != "birefnet-lite" || res.QueuedMs != 1500 || res.Path != out.Path {
		t.Fatalf("cutout result = %+v", res)
	}
	if !filepath.IsAbs(ops.cutoutOpts.Ref) || !strings.HasSuffix(filepath.ToSlash(ops.cutoutOpts.Ref), "relative/in.jpg") {
		t.Fatalf("daemon got ref %q, want absolute relative/in.jpg", ops.cutoutOpts.Ref)
	}
	if ops.cutoutOpts.LocalModel != "birefnet-lite" || ops.cutoutOpts.Timeout != 90*time.Second {
		t.Fatalf("daemon got req %+v", ops.cutoutOpts)
	}
	if !ops.cutoutOpts.Contour || ops.cutoutOpts.ContourColor != "#ffffff" || ops.cutoutOpts.ContourSize != 8 || !ops.cutoutOpts.CropBackground {
		t.Fatalf("daemon got effect options %+v", ops.cutoutOpts)
	}

	ops.cutoutOut = nil
	ops.cutoutErr = errors.New("local cutout model \"birefnet-lite\" is not installed")
	if _, handled, err := TryCutoutLocal(context.Background(), "in.jpg", matting.Options{Engine: "local"}); !handled || err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("daemon error: handled=%v err=%v", handled, err)
	}
}

func TestTryASRTranscribeUsesDaemon(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	out := &asr.Result{
		Engine: "local", Model: "sensevoice-small", Text: "你好世界", Language: "zh",
		Segments: []asr.Segment{{Start: 0, End: 1.2, Text: "你好世界"}},
		Timings:  asr.Timings{LoadMs: 1200, InferMs: 300, TotalMs: 2500},
	}
	ops := &fakeOps{asrOut: out}
	startFakeDaemon(t, ops, "tok-asr")

	res, handled, err := TryASRTranscribe(context.Background(), "relative/a.wav", asr.Options{
		Language: "zh", NoITN: true, Timeout: 90 * time.Second, Model: "sensevoice-small",
	})
	if err != nil || !handled || res == nil {
		t.Fatalf("TryASRTranscribe handled=%v err=%v res=%v", handled, err, res)
	}
	if res.Text != "你好世界" || res.Language != "zh" || len(res.Segments) != 1 {
		t.Fatalf("asr result = %+v", res)
	}
	if !filepath.IsAbs(ops.asrOpts.Ref) || !strings.HasSuffix(filepath.ToSlash(ops.asrOpts.Ref), "relative/a.wav") {
		t.Fatalf("daemon got ref %q, want absolute relative/a.wav", ops.asrOpts.Ref)
	}
	if ops.asrOpts.Language != "zh" || !ops.asrOpts.NoITN || ops.asrOpts.Timeout != 90*time.Second || ops.asrOpts.Model != "sensevoice-small" {
		t.Fatalf("daemon got req %+v", ops.asrOpts)
	}

	ops.asrOut = nil
	ops.asrErr = errors.New("local ASR model \"sensevoice-small\" is not installed")
	if _, handled, err := TryASRTranscribe(context.Background(), "a.wav", asr.Options{}); !handled || err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("daemon error: handled=%v err=%v", handled, err)
	}
}

func TestTryEmbedUsesDaemon(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	out := &embed.Result{
		Engine: "local", Model: "embeddinggemma-2-q4", Dim: 256,
		Vectors: [][]float32{make([]float32, 256)},
		Timings: embed.Timings{LoadMs: 3500, InferMs: 20, TotalMs: 3600},
	}
	ops := &fakeOps{embedOut: out}
	startFakeDaemon(t, ops, "tok-embed")

	res, handled, err := TryEmbed(context.Background(), embed.Job{Texts: []string{"task: search result | query: hi"}, Images: []string{"relative/a.png"}}, embed.Options{Dim: 256, Timeout: 90 * time.Second})
	if err != nil || !handled || res == nil {
		t.Fatalf("TryEmbed handled=%v err=%v res=%v", handled, err, res)
	}
	if res.Dim != 256 || len(res.Vectors) != 1 || len(res.Vectors[0]) != 256 || res.Model != "embeddinggemma-2-q4" {
		t.Fatalf("embed result = %+v", res)
	}
	if len(ops.embedOpts.Texts) != 1 || ops.embedOpts.Texts[0] != "task: search result | query: hi" || ops.embedOpts.Dim != 256 || ops.embedOpts.Timeout != 90*time.Second {
		t.Fatalf("daemon got embed req %+v", ops.embedOpts)
	}
	if len(ops.embedOpts.Images) != 1 || !filepath.IsAbs(ops.embedOpts.Images[0]) || !strings.HasSuffix(filepath.ToSlash(ops.embedOpts.Images[0]), "relative/a.png") {
		t.Fatalf("daemon got image refs %v, want absolute relative/a.png", ops.embedOpts.Images)
	}

	ops.embedOut = nil
	ops.embedErr = errors.New("local embedding model \"embeddinggemma-2-q4\" is not installed")
	if _, handled, err := TryEmbed(context.Background(), embed.Job{Texts: []string{"x"}}, embed.Options{}); !handled || err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("daemon error: handled=%v err=%v", handled, err)
	}
}

func TestDaemonRenderErrorIsHandledNotFallback(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	ops := &fakeOps{
		snapOut: &timeline.SnapshotResult{Warnings: []string{"font missing"}},
		snapErr: errors.New("snapshot failed: font missing"),
	}
	startFakeDaemon(t, ops, "tok-3")

	res, handled, err := TrySnapshot(context.Background(), timeline.SnapshotOptions{DocumentPath: "dir"})
	if !handled {
		t.Fatal("a daemon-reported render error must be handled, not retried locally")
	}
	if err == nil || err.Error() != "snapshot failed: font missing" {
		t.Fatalf("err = %v", err)
	}
	if res == nil || len(res.Warnings) != 1 {
		t.Fatalf("partial result = %+v", res)
	}
}

func TestTryDisabledByEnv(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_RENDER_DAEMON", "0")
	ops := &fakeOps{}
	startFakeDaemon(t, ops, "tok-4")

	_, handled, err := TrySnapshot(context.Background(), timeline.SnapshotOptions{DocumentPath: "dir"})
	if handled || err != nil {
		t.Fatalf("disabled daemon must return (handled=false, nil); got %v %v", handled, err)
	}
	if ops.callCount() != 0 {
		t.Fatal("disabled daemon must not be called")
	}
}

func TestTryFallsBackWhenDaemonIsGone(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	// A sidecar matching this binary that points at a port nobody listens on.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	ident, err := currentIdentity()
	if err != nil {
		t.Fatal(err)
	}
	ident.Port = deadPort
	ident.Token = "stale-token"
	if err := writeSidecar(ident); err != nil {
		t.Fatal(err)
	}

	_, handled, err := TrySnapshot(context.Background(), timeline.SnapshotOptions{DocumentPath: "dir"})
	if handled || err != nil {
		t.Fatalf("unreachable daemon must fall back to local render; got handled=%v err=%v", handled, err)
	}
	if _, ok := readSidecar(); ok {
		t.Fatal("stale sidecar should be removed after the daemon proved unreachable")
	}
}

func TestIdleDaemonExitsAndRemovesSidecar(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_RENDER_DAEMON_IDLE", "300ms")
	done := make(chan int, 1)
	go func() {
		done <- serveWith(func() (renderOps, func(), error) {
			return &fakeOps{}, func() {}, nil
		}, io.Discard)
	}()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if sc, ok := readSidecar(); ok && sc.Port > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("daemon did not write its sidecar")
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("idle daemon exit code = %d", code)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("daemon did not exit after the idle timeout")
	}
	if _, ok := readSidecar(); ok {
		t.Fatal("idle exit must remove its sidecar")
	}
}

func TestDaemonExitsWhenSidecarTakenOver(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_RENDER_DAEMON_IDLE", "0")
	done := make(chan int, 1)
	go func() {
		done <- serveWith(func() (renderOps, func(), error) {
			return &fakeOps{}, func() {}, nil
		}, io.Discard)
	}()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if sc, ok := readSidecar(); ok && sc.Token != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("daemon did not write its sidecar")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Another daemon (e.g. from a newer binary) takes over the sidecar.
	other := Sidecar{Protocol: Protocol, Port: 65000, Token: "other-token"}
	if err := writeSidecar(other); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("daemon did not exit after its sidecar was replaced")
	}
	if sc, ok := readSidecar(); !ok || sc.Token != "other-token" {
		t.Fatal("exiting daemon must not remove a sidecar owned by another token")
	}
}

func mustAbs(t *testing.T, p string) string {
	t.Helper()
	abs, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func TestExtraOpsRoundTrip(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	ops := &fakeOps{}
	ops.extra = fakeExtra{
		check: &RenderCheckResult{
			Issues: []timeline.CheckIssue{{Severity: "warning", Code: "render-blank", Message: "suspiciously small"}},
			Info:   &timeline.CheckRenderInfo{Times: []float64{0}, Deterministic: true, Frames: []timeline.CheckRenderFrame{{Time: 0, Bytes: 1200, Identical: true}}},
		},
		levels:   &timeline.AudioLevelsResult{OK: true, Duration: 2, BucketSeconds: 0.01, RMS: []float64{0.1, 0.2, 0.3}, Loudness: &timeline.LoudnessReport{Duration: 2, SampleRate: 48000, Channels: 2}},
		loudness: &recording.LoudnessResult{Ref: "C:/x/a.wav", Duration: 2, HasAudio: true, Loudness: &timeline.LoudnessReport{Duration: 2, SampleRate: 48000, Channels: 2}},
		frames:   []recording.Frame{{At: 1.5, Asset: assets.Asset{ID: "asset_frame1"}, Path: "C:/x/f1.jpg", Width: 640, Height: 360, Mime: "image/jpeg"}},
		sheet:    &recording.SheetResult{Asset: assets.Asset{ID: "asset_sheet1"}, Path: "C:/x/sheet.png", Mime: "image/png", Width: 640, Height: 320, Columns: 4, Times: []float64{0, 1}, Image: []byte("PNGDATA")},
		audio:    &recording.AudioResult{Asset: assets.Asset{ID: "asset_audio1"}, Path: "C:/x/a.mp3", Mime: "audio/mpeg", Bytes: 1234, Format: "mp3", Duration: 2},
		beats:    &recording.BeatsResult{Ref: "C:/x/a.wav", Duration: 2, HasAudio: true, Analysis: timeline.BeatAnalysis{BPM: 120}},
		analysis: &recording.MotionAnalysis{
			DurationMs: 2000, SampleFPS: 6, Samples: 12, Threshold: 0.3, Note: recording.MotionCandidateNote,
			HintCuts: []recording.MotionEvent{{TMs: 1000, PeakMs: 1000, HeuristicType: recording.MotionHardCut, HintOnly: true, NeedsVerification: true}},
		},
		mute: &recording.MuteResult{Asset: assets.Asset{ID: "asset_mute1"}, Path: "C:/x/m.mp4", Mime: "video/mp4", Container: "mp4", Bytes: 2048, Width: 640, Height: 360, Duration: 2},
		timelineAnalysis: &recording.TimelineMotionResult{
			MotionAnalysis: recording.MotionAnalysis{DurationMs: 2000, SampleFPS: 4, Samples: 8},
			Name:           "cut",
		},
		shotData: []byte("SHOTPNG"),
	}
	startFakeDaemon(t, ops, "tok-extra")

	check, handled, err := TryRenderCheck(context.Background(), "timeline-dir")
	if err != nil || !handled || check == nil {
		t.Fatalf("TryRenderCheck handled=%v err=%v res=%+v", handled, err, check)
	}
	if len(check.Issues) != 1 || check.Issues[0].Code != "render-blank" || check.Info == nil || len(check.Info.Frames) != 1 {
		t.Fatalf("check result = %+v", check)
	}
	if ops.extra.lastOpPath != mustAbs(t, "timeline-dir") {
		t.Fatalf("check path = %q", ops.extra.lastOpPath)
	}

	levels, handled, err := TryAudioLevels(context.Background(), "song.wav", 0.01)
	if err != nil || !handled || levels == nil || len(levels.RMS) != 3 || ops.extra.lastBucket != 0.01 {
		t.Fatalf("TryAudioLevels handled=%v err=%v res=%+v bucket=%v", handled, err, levels, ops.extra.lastBucket)
	}
	loud, handled, err := TryAudioLoudness(context.Background(), "song.wav")
	if err != nil || !handled || loud == nil || loud.Loudness == nil || ops.extra.lastOpPath != mustAbs(t, "song.wav") {
		t.Fatalf("TryAudioLoudness handled=%v err=%v res=%+v path=%q", handled, err, loud, ops.extra.lastOpPath)
	}

	frames, handled, err := TryRecordingFrames(context.Background(), "video.mp4", recording.FramesOptions{Count: 2})
	if err != nil || !handled || len(frames) != 1 || frames[0].Asset.ID != "asset_frame1" || ops.extra.lastOpRef != mustAbs(t, "video.mp4") {
		t.Fatalf("TryRecordingFrames handled=%v err=%v frames=%+v ref=%q", handled, err, frames, ops.extra.lastOpRef)
	}

	sheet, handled, err := TryRecordingSheet(context.Background(), "asset:asset_video", recording.SheetOptions{Every: 1})
	if err != nil || !handled || sheet == nil || !bytes.Equal(sheet.Image, []byte("PNGDATA")) || sheet.Asset.ID != "asset_sheet1" || sheet.Columns != 4 {
		t.Fatalf("TryRecordingSheet handled=%v err=%v sheet=%+v", handled, err, sheet)
	}
	if ops.extra.lastOpRef != "asset:asset_video" {
		t.Fatalf("asset ref must pass through unchanged, got %q", ops.extra.lastOpRef)
	}

	audio, handled, err := TryRecordingAudio(context.Background(), "video.mp4", recording.AudioOptions{To: 2})
	if err != nil || !handled || audio == nil || audio.Bytes != 1234 {
		t.Fatalf("TryRecordingAudio handled=%v err=%v audio=%+v", handled, err, audio)
	}
	beats, handled, err := TryRecordingBeats(context.Background(), "a.wav", 0.02, 0.5)
	if err != nil || !handled || beats == nil || beats.Analysis.BPM != 120 {
		t.Fatalf("TryRecordingBeats handled=%v err=%v beats=%+v", handled, err, beats)
	}
	recLoud, handled, err := TryRecordingLoudness(context.Background(), "a.wav", 0, 0)
	if err != nil || !handled || recLoud == nil || recLoud.Loudness == nil || ops.extra.lastOpRef != mustAbs(t, "a.wav") {
		t.Fatalf("TryRecordingLoudness handled=%v err=%v res=%+v ref=%q", handled, err, recLoud, ops.extra.lastOpRef)
	}
	analysis, handled, err := TryRecordingAnalyze(context.Background(), "video.mp4", recording.MotionOptions{FPS: 6})
	if err != nil || !handled || analysis == nil || len(analysis.HintCuts) != 1 || analysis.HintCuts[0].HeuristicType != recording.MotionHardCut {
		t.Fatalf("TryRecordingAnalyze handled=%v err=%v analysis=%+v", handled, err, analysis)
	}
	if ops.extra.lastOpRef != mustAbs(t, "video.mp4") {
		t.Fatalf("analyze ref = %q", ops.extra.lastOpRef)
	}
	tlAnalysis, handled, err := TryTimelineAnalyze(context.Background(), "timeline-dir", recording.MotionOptions{FPS: 4})
	if err != nil || !handled || tlAnalysis == nil || tlAnalysis.DurationMs != 2000 || tlAnalysis.Name != "cut" {
		t.Fatalf("TryTimelineAnalyze handled=%v err=%v res=%+v", handled, err, tlAnalysis)
	}
	if ops.extra.lastOpPath != mustAbs(t, "timeline-dir") {
		t.Fatalf("timeline analyze path = %q", ops.extra.lastOpPath)
	}
	shot, handled, err := TryShot(context.Background(), render.ShotOptions{HTMLPath: "page.html", Width: 640, Height: 360, Format: "png"})
	if err != nil || !handled || !bytes.Equal(shot, []byte("SHOTPNG")) {
		t.Fatalf("TryShot handled=%v err=%v shot=%q", handled, err, shot)
	}
	if ops.extra.lastShotOpts.HTMLPath != mustAbs(t, "page.html") || ops.extra.lastShotOpts.Width != 640 || ops.extra.lastShotOpts.Format != "png" {
		t.Fatalf("shot opts = %+v", ops.extra.lastShotOpts)
	}
	mute, handled, err := TryRecordingMute(context.Background(), "video.mp4", recording.MuteOptions{Container: "mp4"})
	if err != nil || !handled || mute == nil || mute.Bytes != 2048 || mute.Container != "mp4" {
		t.Fatalf("TryRecordingMute handled=%v err=%v mute=%+v", handled, err, mute)
	}
	if !ops.extra.lastRemux.DiscardAudio {
		t.Fatalf("mute must map to remux with discardAudio, got %+v", ops.extra.lastRemux)
	}
	trimmed, handled, err := TryRecordingRemux(context.Background(), "video.mp4", recording.RemuxOptions{TrimStart: 0.5, TrimEnd: 1.5})
	if err != nil || !handled || trimmed == nil || ops.extra.lastRemux.TrimStart != 0.5 || ops.extra.lastRemux.TrimEnd != 1.5 || ops.extra.lastRemux.DiscardAudio {
		t.Fatalf("TryRecordingRemux handled=%v err=%v res=%+v opts=%+v", handled, err, trimmed, ops.extra.lastRemux)
	}
}

func TestTryExportDocKeepsInMemoryDocument(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	media := []byte("MP4DATA")
	ops := &fakeOps{exportOut: &timeline.ExportResult{
		Data: media, Mime: "video/mp4", Container: "mp4", Bytes: len(media), Duration: 1, Width: 64, Height: 64, FPS: 15,
	}}
	startFakeDaemon(t, ops, "tok-doc")
	doc := &timeline.Document{
		Width: 64, Height: 64, FPS: 15, Revision: 1,
		Tracks: []timeline.Track{{ID: "media", Kind: "video", Clips: []timeline.Clip{{ID: "source", Src: "C:/media/a.mp4", At: 0, For: 1}}}},
	}
	res, handled, err := TryExportDoc(context.Background(), timeline.ExportOptions{Doc: doc, DocumentPath: "C:/media/a.mp4", Container: "mp4", Settings: timeline.ExportSettings{Width: 32}})
	if err != nil || !handled || res == nil || !bytes.Equal(res.Data, media) {
		t.Fatalf("TryExportDoc handled=%v err=%v res=%+v", handled, err, res)
	}
	if ops.exportOpts.Doc == nil || len(ops.exportOpts.Doc.Tracks) != 1 || ops.exportOpts.Doc.Tracks[0].Clips[0].Src != "C:/media/a.mp4" || ops.exportOpts.Settings.Width != 32 {
		t.Fatalf("daemon received doc = %+v", ops.exportOpts.Doc)
	}
	if !filepath.IsAbs(ops.exportOpts.DocumentPath) {
		t.Fatalf("DocumentPath not absolute: %q", ops.exportOpts.DocumentPath)
	}
}

func TestInspectStates(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	if st := Inspect(true); st.State != "absent" {
		t.Fatalf("fresh home: %+v, want absent", st)
	}
	// Running daemon (fake).
	startFakeDaemon(t, &fakeOps{}, "tok-live")
	st := Inspect(true)
	if st.State != "running" || st.Port <= 0 || st.PID != os.Getpid() {
		t.Fatalf("running: %+v", st)
	}
	// Sidecar pointing at a dead port is stale and gets cleaned up.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	ident, err := currentIdentity()
	if err != nil {
		t.Fatal(err)
	}
	ident.Port = deadPort
	ident.Token = "dead-token"
	if err := writeSidecar(ident); err != nil {
		t.Fatal(err)
	}
	st = Inspect(true)
	if st.State != "stale" {
		t.Fatalf("dead daemon: %+v, want stale", st)
	}
	if _, ok := readSidecar(); ok {
		t.Fatal("Inspect(true) should remove a stale sidecar")
	}
}
