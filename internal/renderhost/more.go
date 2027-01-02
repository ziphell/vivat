package renderhost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/asr"
	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/matting"
	"github.com/vivat-ai/vivat/internal/ocr"
	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// RenderCheckResult is the JSON result of the check_render op.
type RenderCheckResult struct {
	Issues []timeline.CheckIssue     `json:"issues"`
	Info   *timeline.CheckRenderInfo `json:"info,omitempty"`
}

type checkRenderReq struct {
	Path    string                      `json:"path"`
	Options timeline.RenderCheckOptions `json:"options,omitempty"`
}

type audioLevelsReq struct {
	Path          string  `json:"path"`
	BucketSeconds float64 `json:"bucketSeconds"`
}

type audioLoudnessReq struct {
	Path string `json:"path"`
}

type recordingLoudnessReq struct {
	Ref  string  `json:"ref"`
	From float64 `json:"from,omitempty"`
	To   float64 `json:"to,omitempty"`
}

type recordingFramesReq struct {
	Ref     string                  `json:"ref"`
	Options recording.FramesOptions `json:"options"`
}

type recordingSheetReq struct {
	Ref     string                 `json:"ref"`
	Options recording.SheetOptions `json:"options"`
}

type recordingAudioReq struct {
	Ref     string                 `json:"ref"`
	Options recording.AudioOptions `json:"options"`
}

type recordingBeatsReq struct {
	Ref           string  `json:"ref"`
	BucketSeconds float64 `json:"bucketSeconds"`
	Sensitivity   float64 `json:"sensitivity"`
}

type recordingAnalyzeReq struct {
	Ref     string                  `json:"ref"`
	Options recording.MotionOptions `json:"options"`
}

type timelineAnalyzeReq struct {
	Path    string                  `json:"path"`
	Options recording.MotionOptions `json:"options"`
}

// shotReq is the wire shape of the browser shot op (render.ShotOptions carries
// no JSON tags).
type shotReq struct {
	HTMLPath string        `json:"htmlPath,omitempty"`
	HTML     string        `json:"html,omitempty"`
	Width    int           `json:"width,omitempty"`
	Height   int           `json:"height,omitempty"`
	Format   string        `json:"format,omitempty"`
	WaitJS   string        `json:"waitJs,omitempty"`
	Timeout  time.Duration `json:"timeout,omitempty"`
}

func (r shotReq) toOptions() render.ShotOptions {
	return render.ShotOptions{
		HTMLPath: r.HTMLPath, HTML: r.HTML, Width: r.Width, Height: r.Height,
		Format: r.Format, WaitJS: r.WaitJS, Timeout: r.Timeout,
	}
}

// shotMime maps the screenshot format to its media type.
func shotMime(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "jpeg", "jpg":
		return "image/jpeg"
	default:
		return "image/png"
	}
}

type recordingMuteReq struct {
	Ref     string                `json:"ref"`
	Options recording.MuteOptions `json:"options"`
}

type recordingRemuxReq struct {
	Ref     string                 `json:"ref"`
	Options recording.RemuxOptions `json:"options"`
}

type cutoutLocalReq struct {
	Ref            string        `json:"ref"`
	LocalModel     string        `json:"localModel,omitempty"`
	Timeout        time.Duration `json:"timeout,omitempty"`
	Contour        bool          `json:"contour,omitempty"`
	ContourColor   string        `json:"contourColor,omitempty"`
	ContourSize    int           `json:"contourSize,omitempty"`
	CropBackground bool          `json:"cropBackground,omitempty"`
	Save           bool          `json:"save,omitempty"`
	OutPath        string        `json:"outPath,omitempty"`
}

type asrTranscribeReq struct {
	Ref      string        `json:"ref"`
	Language string        `json:"language,omitempty"`
	NoITN    bool          `json:"noItn,omitempty"`
	Timeout  time.Duration `json:"timeout,omitempty"`
	Model    string        `json:"model,omitempty"`
}

type ocrRunReq struct {
	Ref     string      `json:"ref"`
	Options ocr.Options `json:"options"`
}

type embedReq struct {
	Texts   []string      `json:"texts,omitempty"`
	Images  []string      `json:"images,omitempty"`
	Dim     int           `json:"dim,omitempty"`
	Timeout time.Duration `json:"timeout,omitempty"`
	Model   string        `json:"model,omitempty"`
}

// absRef resolves a relative local media reference against the caller's working
// directory (the daemon has its own); asset:/URL refs pass through unchanged.
func absRef(ref string) string {
	r := strings.TrimSpace(ref)
	if r == "" {
		return r
	}
	for _, prefix := range []string{"asset:", "http://", "https://", "data:"} {
		if strings.HasPrefix(r, prefix) {
			return r
		}
	}
	return absPath(r)
}

func tryJSON[T any](ctx context.Context, op string, req any, timeout time.Duration) (*T, bool, error) {
	if Disabled() {
		return nil, false, nil
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	resp, _, err := renderCall(callCtx, op, req)
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			// The caller gave up (Ctrl-C, canceled context): report it instead of
			// silently falling back to in-process rendering of the same work.
			return nil, true, cerr
		}
		return nil, false, nil
	}
	if !resp.OK {
		return nil, true, errors.New(resp.Error)
	}
	var out T
	if len(resp.Result) == 0 || json.Unmarshal(resp.Result, &out) != nil {
		return nil, false, nil
	}
	return &out, true, nil
}

// TryRenderCheck runs `timeline check --render` on the warm host with default sampling.
func TryRenderCheck(ctx context.Context, path string) (*RenderCheckResult, bool, error) {
	return TryRenderCheckWithOptions(ctx, path, timeline.RenderCheckOptions{})
}

// TryRenderCheckWithOptions runs `timeline check --render` with explicit sampling options.
func TryRenderCheckWithOptions(ctx context.Context, path string, opts timeline.RenderCheckOptions) (*RenderCheckResult, bool, error) {
	return tryJSON[RenderCheckResult](ctx, "check_render", checkRenderReq{Path: absPath(path), Options: opts}, 6*time.Minute)
}

// TryAudioLevels decodes a source's audio levels on the warm host (timeline beats).
func TryAudioLevels(ctx context.Context, path string, bucketSeconds float64) (*timeline.AudioLevelsResult, bool, error) {
	return tryJSON[timeline.AudioLevelsResult](ctx, "audio_levels", audioLevelsReq{Path: absPath(path), BucketSeconds: bucketSeconds}, 2*time.Minute)
}

// TryAudioLoudness measures a source's BS.1770 loudness on the warm host (timeline loudness).
func TryAudioLoudness(ctx context.Context, path string) (*timeline.AudioLevelsResult, bool, error) {
	return tryJSON[timeline.AudioLevelsResult](ctx, "audio_loudness", audioLoudnessReq{Path: absPath(path)}, 2*time.Minute)
}

// TryRecordingFrames extracts frames on the warm host (recording frames).
func TryRecordingFrames(ctx context.Context, ref string, opts recording.FramesOptions) ([]recording.Frame, bool, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	// The daemon may have another working directory: its OutDir must be absolute.
	if strings.TrimSpace(opts.OutDir) != "" {
		opts.OutDir = absPath(opts.OutDir)
	}
	out, handled, err := tryJSON[[]recording.Frame](ctx, "recording_frames", recordingFramesReq{Ref: absRef(ref), Options: opts}, timeout+time.Minute)
	if out == nil {
		return nil, handled, err
	}
	return *out, handled, err
}

// TryRecordingSheet renders a contact sheet on the warm host (recording sheet).
func TryRecordingSheet(ctx context.Context, ref string, opts recording.SheetOptions) (*recording.SheetResult, bool, error) {
	if Disabled() {
		return nil, false, nil
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout+time.Minute)
	defer cancel()
	resp, payload, err := renderCall(callCtx, "recording_sheet", recordingSheetReq{Ref: absRef(ref), Options: opts})
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return nil, true, cerr
		}
		return nil, false, nil
	}
	if !resp.OK {
		return nil, true, errors.New(resp.Error)
	}
	if resp.Sheet == nil {
		return nil, false, nil
	}
	res := *resp.Sheet
	res.Image = payload
	return &res, true, nil
}

// TryRecordingAudio extracts the soundtrack on the warm host (recording audio).
func TryRecordingAudio(ctx context.Context, ref string, opts recording.AudioOptions) (*recording.AudioResult, bool, error) {
	return tryJSON[recording.AudioResult](ctx, "recording_audio", recordingAudioReq{Ref: absRef(ref), Options: opts}, 15*time.Minute)
}

// TryRecordingBeats analyses beats on the warm host (recording beats).
func TryRecordingBeats(ctx context.Context, ref string, bucketSeconds, sensitivity float64) (*recording.BeatsResult, bool, error) {
	return tryJSON[recording.BeatsResult](ctx, "recording_beats", recordingBeatsReq{Ref: absRef(ref), BucketSeconds: bucketSeconds, Sensitivity: sensitivity}, 15*time.Minute)
}

// TryRecordingLoudness measures a recording's BS.1770 loudness on the warm host
// (recording loudness); from/to are seconds, 0 meaning the ends.
func TryRecordingLoudness(ctx context.Context, ref string, from, to float64) (*recording.LoudnessResult, bool, error) {
	return tryJSON[recording.LoudnessResult](ctx, "recording_loudness", recordingLoudnessReq{Ref: absRef(ref), From: from, To: to}, 15*time.Minute)
}

// TryRecordingAnalyze measures picture change on the warm host (recording analyze).
func TryRecordingAnalyze(ctx context.Context, ref string, opts recording.MotionOptions) (*recording.MotionAnalysis, bool, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	return tryJSON[recording.MotionAnalysis](ctx, "recording_analyze", recordingAnalyzeReq{Ref: absRef(ref), Options: opts}, timeout+time.Minute)
}

// TryTimelineAnalyze measures a timeline's picture change on the warm host
// (timeline analyze). handled=false means the daemon could not be used —
// analyze in-process instead.
func TryTimelineAnalyze(ctx context.Context, path string, opts recording.MotionOptions) (*recording.TimelineMotionResult, bool, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	return tryJSON[recording.TimelineMotionResult](ctx, "timeline_analyze", timelineAnalyzeReq{Path: absPath(path), Options: opts}, timeout+time.Minute)
}

// TryRecordingRemux losslessly remuxes (optionally trims/mutes) a video on the
// warm host (recording remux).
func TryRecordingRemux(ctx context.Context, ref string, opts recording.RemuxOptions) (*recording.RemuxResult, bool, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	return tryJSON[recording.RemuxResult](ctx, "recording_remux", recordingRemuxReq{Ref: absRef(ref), Options: opts}, timeout+time.Minute)
}

// TryRecordingMute mutes a video on the warm host (recording mute).
func TryRecordingMute(ctx context.Context, ref string, opts recording.MuteOptions) (*recording.MuteResult, bool, error) {
	return TryRecordingRemux(ctx, ref, recording.RemuxOptions{Container: opts.Container, DiscardAudio: true, Timeout: opts.Timeout, Save: opts.Save})
}

// TryCutoutLocal runs a local-model cutout on the warm render daemon. The
// daemon owns the browser and the single-concurrency cutout queue, so CLI and
// MCP callers simply send a request and wait; handled=false means the daemon is
// disabled or unreachable and the caller should run in-process instead.
func TryCutoutLocal(ctx context.Context, ref string, opts matting.Options) (*matting.Result, bool, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	return tryJSON[matting.Result](ctx, "cutout_local", cutoutLocalReq{
		Ref: absRef(ref), LocalModel: opts.LocalModel, Timeout: opts.Timeout,
		Contour: opts.Contour, ContourColor: opts.ContourColor, ContourSize: opts.ContourSize,
		CropBackground: opts.CropBackground, Save: opts.Save, OutPath: absPath(opts.OutPath),
	}, timeout+time.Minute)
}

// TryASRTranscribe runs the built-in local SenseVoice model on the warm
// render daemon. handled=false means the daemon is disabled or unreachable
// and the caller should run asr.TranscribeLocal in-process instead.
func TryASRTranscribe(ctx context.Context, ref string, opts asr.Options) (*asr.Result, bool, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	return tryJSON[asr.Result](ctx, "asr_transcribe", asrTranscribeReq{
		Ref: absRef(ref), Language: opts.Language, NoITN: opts.NoITN, Timeout: opts.Timeout, Model: opts.Model,
	}, timeout+time.Minute)
}

// TryOCR runs the built-in local PP-OCRv6 model on the warm render daemon.
// handled=false means the daemon is disabled or unreachable and the caller
// should run ocr.RunLocal in-process instead.
func TryOCR(ctx context.Context, ref string, opts ocr.Options) (*ocr.Result, bool, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	return tryJSON[ocr.Result](ctx, "ocr_run", ocrRunReq{Ref: absRef(ref), Options: opts}, timeout+time.Minute)
}

// TryEmbed runs the built-in local embedding model on the warm render daemon.
// Image references are made absolute for the daemon's working directory.
// handled=false means the daemon is disabled or unreachable and the caller
// should run embed.RunLocal in-process instead.
func TryEmbed(ctx context.Context, job embed.Job, opts embed.Options) (*embed.Result, bool, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	imgs := make([]string, len(job.Images))
	for i, ref := range job.Images {
		imgs[i] = absRef(ref)
	}
	dim := job.Dim
	if dim == 0 {
		dim = opts.Dim
	}
	return tryJSON[embed.Result](ctx, "embed", embedReq{
		Texts: job.Texts, Images: imgs, Dim: dim, Timeout: opts.Timeout, Model: opts.Model,
	}, timeout+time.Minute)
}

// Status describes the render daemon for `vivat doctor`.
type Status struct {
	State   string `json:"state"` // absent | stale | running
	PID     int    `json:"pid,omitempty"`
	Port    int    `json:"port,omitempty"`
	Version string `json:"version,omitempty"`
	Detail  string `json:"detail"`
}

// Inspect reports the daemon's state. With cleanStale, a sidecar whose daemon
// no longer answers is removed.
func Inspect(cleanStale bool) Status {
	path := sidecarPath()
	raw, err := os.ReadFile(path)
	if err != nil {
		return Status{State: "absent", Detail: "not running (starts on demand)"}
	}
	var sc Sidecar
	if json.Unmarshal(raw, &sc) != nil || sc.Port <= 0 || sc.Token == "" {
		if cleanStale {
			_ = os.Remove(path)
		}
		return Status{State: "stale", Detail: "removed unreadable sidecar"}
	}
	if !healthOK(sc) {
		if cleanStale {
			removeSidecarIfOwner(sc.Token)
		}
		return Status{State: "stale", Detail: fmt.Sprintf("removed stale sidecar (pid %d port %d is not answering)", sc.PID, sc.Port)}
	}
	detail := fmt.Sprintf("pid %d, port %d, protocol %d, version %s", sc.PID, sc.Port, sc.Protocol, sc.Version)
	if want, werr := currentIdentity(); werr == nil && !sc.matches(want) {
		detail += " (different build — restarts on the next render)"
	}
	return Status{State: "running", PID: sc.PID, Port: sc.Port, Version: sc.Version, Detail: detail}
}

func healthOK(sc Sidecar) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/health", sc.Port), nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+sc.Token)
	resp, err := renderHTTPClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var body struct {
		OK bool `json:"ok"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body) != nil {
		return false
	}
	return body.OK
}
