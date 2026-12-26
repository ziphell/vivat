package ocr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/mediaref"
	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/subtitles"
)

// DaemonRunner, when set, runs OCR on the warm render daemon (registered by
// the CLI package, avoiding an ocr -> renderhost import cycle).
var DaemonRunner func(ctx context.Context, ref string, opts Options) (*Result, bool, error)

const (
	DefaultFPS         = 2.0
	DefaultMaxFrames   = 1200
	DefaultMinScore    = 0.5
	DefaultMinDuration = 0.4
	DefaultMaxEdge     = 960
	subtitleBandTop    = 0.56
	subtitleBandBottom = 0.88
)

// Options selects how local OCR runs.
type Options struct {
	Model       string
	Mode        string // subtitle (default) | detailed
	FPS         float64
	MaxFrames   int
	MinScore    float64
	MinDuration float64
	MaxEdge     int
	From        float64
	To          float64
	Timeout     time.Duration
}

// NormalizeMode validates the OCR mode ("" -> subtitle).
func NormalizeMode(mode string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		m = "subtitle"
	}
	switch m {
	case "subtitle", "detailed":
		return m, nil
	}
	return "", fmt.Errorf("unsupported OCR mode %q (use subtitle|detailed)", mode)
}

// NormalizeOptions fills defaults and validates options.
func NormalizeOptions(opts Options) (Options, string, error) {
	modelID := strings.TrimSpace(opts.Model)
	if modelID == "" {
		modelID = DefaultModel
	}
	spec, ok := LookupModel(modelID)
	if !ok {
		return opts, "", fmt.Errorf("unknown local OCR model %q (available: %s)", opts.Model, ModelIDs())
	}
	opts.Model = spec.ID
	mode, err := NormalizeMode(opts.Mode)
	if err != nil {
		return opts, "", err
	}
	opts.Mode = mode
	if opts.FPS == 0 {
		opts.FPS = DefaultFPS
	}
	if opts.FPS < 0.1 || opts.FPS > 10 {
		return opts, "", fmt.Errorf("fps must be between 0.1 and 10 (got %v)", opts.FPS)
	}
	if opts.MaxFrames == 0 {
		opts.MaxFrames = DefaultMaxFrames
	}
	if opts.MaxFrames < 0 {
		return opts, "", fmt.Errorf("max-frames must be >= 0")
	}
	if opts.MinScore == 0 {
		opts.MinScore = DefaultMinScore
	}
	if opts.MinScore < 0 || opts.MinScore > 1 {
		return opts, "", fmt.Errorf("min-score must be between 0 and 1 (got %v)", opts.MinScore)
	}
	if opts.MinDuration < 0 {
		return opts, "", fmt.Errorf("min-duration must be >= 0")
	}
	if opts.MinDuration == 0 {
		opts.MinDuration = DefaultMinDuration
	}
	if opts.MaxEdge == 0 {
		opts.MaxEdge = DefaultMaxEdge
	}
	if opts.MaxEdge < 0 {
		return opts, "", fmt.Errorf("max-edge must be >= 0")
	}
	if opts.From < 0 {
		return opts, "", fmt.Errorf("from must be >= 0")
	}
	if opts.To < 0 {
		return opts, "", fmt.Errorf("to must be >= 0")
	}
	if opts.To > 0 && opts.To <= opts.From {
		return opts, "", fmt.Errorf("to (%v) must be greater than from (%v)", opts.To, opts.From)
	}
	if opts.Timeout < 0 {
		return opts, "", fmt.Errorf("timeout must be >= 0")
	}
	if opts.Timeout == 0 {
		opts.Timeout = 10 * time.Minute
	}
	return opts, spec.ID, nil
}

// Timings reports where the local OCR page spent its time (milliseconds).
type Timings struct {
	LoadMs     int               `json:"loadMs,omitempty"`
	InferMs    int               `json:"inferMs,omitempty"`
	TotalMs    int               `json:"totalMs,omitempty"`
	FrameCount int               `json:"frameCount,omitempty"`
	Backend    map[string]string `json:"backend,omitempty"`
}

// Result is one finished local OCR run.
type Result struct {
	Engine        string          `json:"engine"` // local
	Model         string          `json:"model"`
	Mode          string          `json:"mode"`
	Source        string          `json:"source,omitempty"`
	SourceAssetID string          `json:"sourceAssetId,omitempty"`
	Cues          []subtitles.Cue `json:"cues"`
	Text          string          `json:"text"`
	Duration      float64         `json:"duration,omitempty"`
	Frames        int             `json:"frames"`
	Timings       Timings         `json:"timings"`
	QueuedMs      int             `json:"queuedMs,omitempty"`
}

type pageItem struct {
	Text     string  `json:"text"`
	Score    float64 `json:"score"`
	Box      []int   `json:"box"`
	DetScore float64 `json:"detScore,omitempty"`
}

type pageFrameResult struct {
	T      float64    `json:"t"`
	Width  int        `json:"width,omitempty"`
	Height int        `json:"height,omitempty"`
	Items  []pageItem `json:"items"`
	Ms     int        `json:"ms,omitempty"`
}

type pageResult struct {
	OK      bool              `json:"ok"`
	Frames  []pageFrameResult `json:"frames"`
	Timings Timings           `json:"timings"`
}

type pageFrameRef struct {
	T    float64 `json:"t"`
	URL  string  `json:"url"`
	Name string  `json:"name,omitempty"`
}

type pageJob struct {
	Mode   string         `json:"mode"`
	Band   []float64      `json:"band,omitempty"`
	Frames []pageFrameRef `json:"frames"`
}

type pageDetMeta struct {
	LimitSideLen int        `json:"limitSideLen"`
	LimitType    string     `json:"limitType"`
	MaxSideLimit int        `json:"maxSideLimit"`
	Thresh       float64    `json:"thresh"`
	BoxThresh    float64    `json:"boxThresh"`
	UnclipRatio  float64    `json:"unclipRatio"`
	Mean         [3]float64 `json:"mean"`
	Std          [3]float64 `json:"std"`
	Scale        float64    `json:"scale"`
}

type pageRecMeta struct {
	ImageShape []int    `json:"imageShape"`
	CharDict   []string `json:"charDict"`
}

type pageMeta struct {
	Det pageDetMeta `json:"det"`
	Rec pageRecMeta `json:"rec"`
}

// RunLocal extracts frames and runs the installed local PP-OCRv6 model inside
// the render host browser, returning timed cues.
func RunLocal(ctx context.Context, host *render.Host, ref string, opts Options) (*Result, error) {
	if host == nil {
		return nil, errors.New("local OCR needs the system Chromium render host (run `vivat browser install` or set VIVAT_BROWSER_BIN)")
	}
	opts, modelID, err := NormalizeOptions(opts)
	if err != nil {
		return nil, err
	}
	spec, _ := LookupModel(modelID)
	home := config.Home()
	if !ModelInstalled(home, spec.ID) {
		return nil, fmt.Errorf("local OCR model %q is not installed (missing: %s) — run `vivat ocr install`", spec.ID, strings.Join(MissingFiles(home, spec.ID), ", "))
	}
	if !RuntimeInstalled(home) {
		return nil, fmt.Errorf("local OCR runtime (onnxruntime-web %s WebGPU) is missing — run `vivat ocr install`", RuntimeVersion)
	}
	local, err := mediaref.Resolve(ref)
	if err != nil {
		return nil, err
	}
	rctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	release, queued, qerr := acquireLocal(rctx, home)
	if qerr != nil {
		if errors.Is(rctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("local OCR timed out after %s while waiting in the OCR queue (model %s)", opts.Timeout, spec.ID)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("local OCR queue: %w", qerr)
	}
	defer release()

	isImage := local.MediaType == "image" || strings.HasPrefix(strings.ToLower(local.Mime), "image/")
	duration := 0.0
	var framePaths []string
	var frameTimes []float64
	var scratchDir string
	if isImage {
		framePaths = []string{local.Path}
		frameTimes = []float64{0}
	} else {
		probe, perr := recording.ProbeMedia(ref)
		if perr != nil {
			return nil, perr
		}
		if probe.MediaType == "audio" || (probe.Width == 0 && probe.Height == 0) {
			return nil, fmt.Errorf("%s is audio-only; OCR needs a video or image", local.Path)
		}
		if probe.Duration == nil || *probe.Duration <= 0 {
			return nil, fmt.Errorf("cannot determine duration of %s", local.Path)
		}
		duration = *probe.Duration
		start, end := opts.From, opts.To
		if end <= 0 || end > duration {
			end = duration
		}
		if start >= end {
			return nil, fmt.Errorf("empty OCR window: from %.3fs >= to %.3fs", start, end)
		}
		step := 1.0 / opts.FPS
		for t := start; t < end-1e-9; t += step {
			frameTimes = append(frameTimes, math.Round(t*1000)/1000)
		}
		if len(frameTimes) == 0 {
			frameTimes = []float64{start}
		}
		if len(frameTimes) > opts.MaxFrames {
			return nil, fmt.Errorf("sampling at %.2f fps over %.1fs needs %d frames (max %d) — lower --fps, narrow --from/--to, or raise --max-frames", opts.FPS, end-start, len(frameTimes), opts.MaxFrames)
		}
		scratchDir, err = config.NewScratchDir("ocr-frames")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(scratchDir)
		frames, ferr := recording.Frames(rctx, host, ref, recording.FramesOptions{
			Times: frameTimes, Sampling: "timeline", Timeout: 120 * time.Second,
			OutDir: filepath.Join(scratchDir, "frames"), MaxEdge: opts.MaxEdge,
		})
		if ferr != nil {
			return nil, fmt.Errorf("extract OCR frames: %w", ferr)
		}
		if len(frames) != len(frameTimes) {
			return nil, fmt.Errorf("extract OCR frames: got %d frames for %d timestamps", len(frames), len(frameTimes))
		}
		framePaths = make([]string, len(frames))
		for i, fr := range frames {
			framePaths[i] = fr.Path
			frameTimes[i] = fr.At
		}
	}

	// Load model configs from disk.
	dir := ModelDir(home, spec.ID)
	recYML, rerr := readConfigYAML(dir, "rec")
	if rerr != nil {
		return nil, fmt.Errorf("read OCR rec config: %w", rerr)
	}
	dict := parseCharacterDict(recYML)
	if len(dict) == 0 {
		return nil, errors.New("OCR rec config has no character_dict")
	}
	// PaddleOCR appends a space token after the dictionary; blank is class 0.
	dict = append(dict, " ")
	meta := pageMeta{
		Det: pageDetMeta{
			LimitSideLen: 960, LimitType: "max", MaxSideLimit: 4000,
			Thresh: 0.3, BoxThresh: 0.6, UnclipRatio: 2.0,
			Mean: [3]float64{0.485, 0.456, 0.406}, Std: [3]float64{0.229, 0.224, 0.225}, Scale: 1.0 / 255.0,
		},
		Rec: pageRecMeta{ImageShape: []int{3, 48, 320}, CharDict: dict},
	}
	metaJSON, _ := json.Marshal(meta)
	job := pageJob{Mode: opts.Mode, Frames: make([]pageFrameRef, len(framePaths))}
	if !isImage && opts.Mode == "subtitle" {
		job.Band = []float64{subtitleBandTop, subtitleBandBottom}
	}
	for i, p := range framePaths {
		job.Frames[i] = pageFrameRef{T: frameTimes[i], URL: fmt.Sprintf("/frame/%d", i), Name: filepath.Base(p)}
	}
	jobJSON, _ := json.Marshal(job)

	rtDir := RuntimeDir(home)
	allowedRuntime := make(map[string]bool, len(RuntimeFiles))
	for _, rf := range RuntimeFiles {
		allowedRuntime[rf.Name] = true
	}
	results := make(chan pageResult, 1)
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
		case r.Method == http.MethodGet && r.URL.Path == "/job":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(jobJSON)
		case r.Method == http.MethodGet && r.URL.Path == "/model/det.onnx":
			http.ServeFile(w, r, filepath.Join(dir, "det.onnx"))
		case r.Method == http.MethodGet && r.URL.Path == "/model/rec.onnx":
			http.ServeFile(w, r, filepath.Join(dir, "rec.onnx"))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/ort/"):
			name := strings.TrimPrefix(r.URL.Path, "/ort/")
			if !allowedRuntime[name] {
				http.NotFound(w, r)
				return
			}
			http.ServeFile(w, r, filepath.Join(rtDir, name))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/frame/"):
			idx := strings.TrimPrefix(r.URL.Path, "/frame/")
			n := -1
			_, _ = fmt.Sscanf(idx, "%d", &n)
			if n < 0 || n >= len(framePaths) {
				http.NotFound(w, r)
				return
			}
			http.ServeFile(w, r, framePaths[n])
		case r.Method == http.MethodPost && r.URL.Path == "/result":
			body, berr := io.ReadAll(io.LimitReader(r.Body, 256<<20))
			if berr != nil {
				http.Error(w, berr.Error(), http.StatusBadRequest)
				return
			}
			var p pageResult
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
			msg := strings.TrimSpace(string(body))
			var pe struct {
				Error string `json:"error"`
			}
			if json.Unmarshal(body, &pe) == nil && strings.TrimSpace(pe.Error) != "" {
				msg = pe.Error
			}
			select {
			case pageErrs <- msg:
			default:
			}
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	})
	ln, lerr := net.Listen("tcp", "127.0.0.1:0")
	if lerr != nil {
		return nil, lerr
	}
	srv := &http.Server{Handler: handler}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	sess, serr := host.Session(rctx)
	if serr != nil {
		return nil, serr
	}
	page, perr := sess.NewPage(rctx)
	if perr != nil {
		return nil, perr
	}
	defer page.Close()
	if err := page.Navigate(rctx, "http://"+ln.Addr().String()+"/"); err != nil {
		return nil, err
	}
	if err := page.WaitReady(rctx); err != nil {
		return nil, err
	}
	var pl pageResult
	select {
	case pl = <-results:
	case msg := <-pageErrs:
		return nil, fmt.Errorf("local OCR page failed: %s", msg)
	case <-rctx.Done():
		if errors.Is(rctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("local OCR timed out after %s (model %s)", opts.Timeout, spec.ID)
		}
		return nil, rctx.Err()
	}
	if !pl.OK {
		return nil, errors.New("local OCR page returned an invalid result")
	}
	step := 1.0 / opts.FPS
	if duration <= 0 {
		step = 1
	}
	cues := buildCues(pl.Frames, step, duration, opts.MinScore, opts.MinDuration, isImage, opts.From)
	if cues == nil {
		cues = []subtitles.Cue{}
	}
	res := &Result{
		Engine: "local", Model: spec.ID, Mode: opts.Mode, Source: local.Ref, SourceAssetID: local.AssetID,
		Cues: cues, Text: subtitles.PlainText(cues), Duration: duration, Frames: len(framePaths),
		Timings: pl.Timings, QueuedMs: int(queued / time.Millisecond),
	}
	return res, nil
}

// frameText filters OCR items by score and joins boxes into line-oriented text:
// boxes overlapping vertically are one line (joined with spaces); distinct
// lines are joined with newlines.
func frameText(items []pageItem, minScore float64) string {
	type box struct {
		text string
		y0   int
		y1   int
		h    int
	}
	kept := make([]box, 0, len(items))
	for _, it := range items {
		text := strings.Join(strings.Fields(it.Text), " ")
		if text == "" || it.Score < minScore || len(it.Box) < 4 {
			continue
		}
		y0, y1 := it.Box[1], it.Box[3]
		if y1 < y0 {
			y0, y1 = y1, y0
		}
		kept = append(kept, box{text: text, y0: y0, y1: y1, h: max(1, y1-y0)})
	}
	if len(kept) == 0 {
		return ""
	}
	sort.SliceStable(kept, func(i, j int) bool {
		if kept[i].y0 != kept[j].y0 {
			return kept[i].y0 < kept[j].y0
		}
		return kept[i].text < kept[j].text
	})
	type line struct {
		parts []string
		y0    int
		y1    int
	}
	lines := make([]line, 0, 2)
	for _, b := range kept {
		placed := false
		for li := range lines {
			l := &lines[li]
			overlap := min(l.y1, b.y1) - max(l.y0, b.y0)
			minH := min(l.y1-l.y0, b.h)
			if minH > 0 && overlap*2 >= minH {
				l.parts = append(l.parts, b.text)
				if b.y0 < l.y0 {
					l.y0 = b.y0
				}
				if b.y1 > l.y1 {
					l.y1 = b.y1
				}
				placed = true
				break
			}
		}
		if !placed {
			lines = append(lines, line{parts: []string{b.text}, y0: b.y0, y1: b.y1})
		}
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].y0 < lines[j].y0 })
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, strings.Join(l.parts, " "))
	}
	return strings.Join(out, "\n")
}

// compareText normalizes text for adjacent OCR frame equality (ignores
// whitespace, punctuation and symbol differences introduced by frames).
func compareText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// buildCues merges consecutive frames with the same recognized text into timed
// cues. minDuration (seconds) drops brief transition/noise flashes.
func buildCues(frames []pageFrameResult, step, duration, minScore, minDuration float64, isImage bool, windowStart float64) []subtitles.Cue {
	if len(frames) == 0 {
		return nil
	}
	type curCue struct {
		start, end float64
		text       string
		norm       string
		score      float64
		frames     int
	}
	var cur *curCue
	out := make([]subtitles.Cue, 0, 8)
	flush := func() {
		if cur == nil {
			return
		}
		if isImage || cur.end-cur.start >= minDuration-1e-9 {
			startMs := int64(math.Round(cur.start * 1000))
			endMs := int64(math.Round(cur.end * 1000))
			if endMs <= startMs {
				endMs = startMs + 1
			}
			out = append(out, subtitles.Cue{StartMs: startMs, EndMs: endMs, Text: cur.text})
		}
		cur = nil
	}
	for _, f := range frames {
		text := frameText(f.Items, minScore)
		norm := compareText(text)
		end := f.T + step
		if duration > 0 && end > duration {
			end = duration
		}
		if isImage {
			end = f.T + 1
		}
		if end <= f.T {
			end = f.T + 0.001
		}
		bestScore := 0.0
		for _, it := range f.Items {
			if it.Score > bestScore {
				bestScore = it.Score
			}
		}
		if f.T < windowStart {
			f.T = windowStart
		}
		if norm == "" {
			flush()
			continue
		}
		if cur != nil && cur.norm == norm && f.T <= cur.end+step*0.5 {
			cur.end = end
			cur.frames++
			if bestScore > cur.score {
				cur.score = bestScore
			}
			if len(text) > len(cur.text) && compareText(cur.text) == norm {
				cur.text = text
			}
			continue
		}
		flush()
		cur = &curCue{start: f.T, end: end, text: text, norm: norm, score: bestScore, frames: 1}
	}
	flush()
	return out
}
