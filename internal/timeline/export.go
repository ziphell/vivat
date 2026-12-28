package timeline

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
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/render"
)

//go:embed pages/timeline-export-page.js
var exportPageBundle []byte

// MaxExportBytes bounds the muxed output a page may write.
const MaxExportBytes = 8 << 30

// ExportRange limits a render to [From, To] seconds of the timeline, placed
// from 0 in the output file.
type ExportRange struct {
	From float64 `json:"from"`
	To   float64 `json:"to"`
}

// ExportOptions selects what to render.
type ExportOptions struct {
	DocumentPath string
	Doc          *Document
	Container    string // mp4 (default) | webm | mp3 | gif | webp
	Quality      string // low | medium | high | very-high (legacy shorthand for Settings.Quality)
	VideoBitrate int    // bits per second (legacy shorthand for Settings.Bitrate)
	Settings     ExportSettings
	Range        *ExportRange
	AudioOnly    bool
	// Transparent keeps the alpha channel as WebM VP9/VP8 alpha side data (overlay material).
	// Only WebM carries alpha; other containers reject it.
	Transparent bool
	Timeout     time.Duration // whole render, default 10m
	// AllowFontFallback skips missing-font / bad-font / missing-glyph errors
	// (restricted or unknown font families are still refused).
	AllowFontFallback bool
	// OutFile, when set, receives the rendered file directly (the export's
	// temporary output is moved or streamed there) and ExportResult.Data stays
	// nil. Callers handling large videos use it so the whole file never sits in
	// memory. The path must be absolute and should not exist yet.
	OutFile string `json:"outFile,omitempty"`
	// ProgressFile, when set, receives the latest encode ratio (0..1) as a
	// decimal number, throttled. Cross-process callers (the warm render daemon
	// answering a CLI helper) poll it for progress updates.
	ProgressFile string `json:"progressFile,omitempty"`
	// Progress, when set, is called with the encode ratio (0..1), throttled.
	Progress func(ratio float64) `json:"-"`
}

// ExportResult is the finished media file. When ExportOptions.OutFile was set
// the bytes live at Path and Data is nil.
type ExportResult struct {
	Data      []byte
	Path      string `json:"path,omitempty"`
	Mime      string
	Container string
	Bytes     int
	Chunks    int
	Duration  float64
	Warnings  []string
	Width     int     `json:"width,omitempty"`
	Height    int     `json:"height,omitempty"`
	FPS       float64 `json:"fps,omitempty"`
	Bitrate   int     `json:"bitrate,omitempty"`
	Quality   string  `json:"quality,omitempty"`
	// Loudness is what the rendered sound came out as when ExportSettings.LoudnessTarget was set.
	Loudness *ExportLoudness `json:"loudness,omitempty"`
}

// ExportLoudness is the loudness measurement of the final rendered sound:
// integrated programme loudness (LUFS), inter-sample true peak (dBTP) and
// sample peak (dBFS). Target is set only when the export was given a loudness
// target; without one the fields still carry the measurement of what came out.
type ExportLoudness struct {
	Target         float64  `json:"target,omitempty"`
	IntegratedLufs *float64 `json:"integratedLufs"`
	TruePeakDbtp   *float64 `json:"truePeakDbtp,omitempty"`
	SamplePeakDbfs *float64 `json:"samplePeakDbfs"`
}

// ExportTruePeakWarnDbtp is the true-peak ceiling above which an export is
// reported as a clipping risk (streaming/delivery practice is -1 dBTP).
const ExportTruePeakWarnDbtp = -1.0

// measureExportedLoudness decodes the finished file and measures its BS.1770
// loudness and true peak (the same measurement `timeline loudness` reports).
func measureExportedLoudness(ctx context.Context, host *render.Host, path string) *ExportLoudness {
	if host == nil || strings.TrimSpace(path) == "" {
		return nil
	}
	mctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	levels, err := AudioLoudness(mctx, host, path, LoudnessOptions{})
	if err != nil || levels == nil || levels.Loudness == nil {
		return nil
	}
	return &ExportLoudness{
		IntegratedLufs: levels.Loudness.IntegratedLufs,
		TruePeakDbtp:   levels.Loudness.TruePeakDbtp,
		SamplePeakDbfs: levels.Loudness.SamplePeakDbfs,
	}
}

var exportMimes = map[string]string{
	"mp4":  "video/mp4",
	"webm": "video/webm",
	"mp3":  "audio/mpeg",
	"gif":  "image/gif",
	"webp": "image/webp",
}

type exportState struct {
	mu       sync.Mutex
	file     *os.File
	chunks   int
	end      int64
	writeErr error
	finished chan struct{}
	once     sync.Once
	finalMsg string
	progress float64

	// Progress reporting (throttled): callback for in-process callers and/or a
	// small file polled by a separate process.
	progressFn   func(float64)
	progressFile string
	lastReport   time.Time

	// loudness is what the page measured on the rendered sound (guarded by mu).
	loudness *ExportLoudness

	rangeMu sync.Mutex
	ranges  map[string]*os.File
}

// rangedFile returns a cached open handle for path (the page reads a source
// many times over the bridge; opening it per request is wasted syscalls).
func (s *exportState) rangedFile(path string) (*os.File, error) {
	s.rangeMu.Lock()
	defer s.rangeMu.Unlock()
	if f, ok := s.ranges[path]; ok {
		return f, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if s.ranges == nil {
		s.ranges = make(map[string]*os.File)
	}
	s.ranges[path] = f
	return f, nil
}

func (s *exportState) closeRanges() {
	s.rangeMu.Lock()
	defer s.rangeMu.Unlock()
	for _, f := range s.ranges {
		_ = f.Close()
	}
	s.ranges = nil
}

// noteProgress records the latest ratio and, at most ~4 times a second,
// reports it to the progress callback and/or progress file.
func (s *exportState) noteProgress(ratio float64) {
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	s.mu.Lock()
	s.progress = ratio
	if s.progressFn == nil && s.progressFile == "" {
		s.mu.Unlock()
		return
	}
	now := time.Now()
	if !s.lastReport.IsZero() && now.Sub(s.lastReport) < 250*time.Millisecond {
		s.mu.Unlock()
		return
	}
	s.lastReport = now
	fn, file := s.progressFn, s.progressFile
	s.mu.Unlock()
	if fn != nil {
		fn(ratio)
	}
	if file != "" {
		_ = os.WriteFile(file, []byte(strconv.FormatFloat(ratio, 'f', 4, 64)), 0o600)
	}
}

func (s *exportState) finish(msg string) {
	s.once.Do(func() {
		s.mu.Lock()
		s.finalMsg = msg
		s.mu.Unlock()
		close(s.finished)
	})
}

func (s *exportState) message() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.finalMsg
}

func exportPageHTMLFor(styleTag, bootstrap string) string {
	return `<!doctype html>
<html><head><meta charset="utf-8"><style>html,body{margin:0;background:#000}</style>` + styleTag + `</head>
` + `<body>
<script>
window.editExport = (() => {
  const pending = [];
  // Coalesce contiguous chunk writes into bigger POSTs: the muxer emits many
  // small chunks and one loopback round-trip per chunk is wasted work.
  const CHUNK_BATCH = 2 << 20;
  let batch = null;
  let posting = Promise.resolve();
  const flushChunks = () => {
    if (!batch || batch.size === 0) { batch = null; return; }
    const b = batch;
    batch = null;
    const body = new Blob(b.parts);
    // Post batches one at a time so earlier chunks land before later ones
    // (e.g. the corrected moov atom must overwrite the original one).
    const p = posting.then(() => fetch('/bridge/chunk?pos=' + encodeURIComponent(b.pos), { method: 'POST', body })).catch(() => undefined);
    posting = p;
    pending.push(p);
  };
  let lastProgressAt = -1e9;
  return {
    job: async () => (await fetch('/bridge/job')).json(),
    readFile: async (path) => {
      const res = await fetch('/bridge/file?path=' + encodeURIComponent(path));
      if (!res.ok) throw new Error('readFile ' + res.status + ' ' + (await res.text()));
      return new Uint8Array(await res.arrayBuffer());
    },
    fileSize: async (path) => {
      const res = await fetch('/bridge/size?path=' + encodeURIComponent(path));
      if (!res.ok) throw new Error('fileSize ' + res.status + ' ' + (await res.text()));
      return (await res.json()).size;
    },
    readFileRange: async (path, start, end) => {
      const res = await fetch('/bridge/range?path=' + encodeURIComponent(path) + '&start=' + encodeURIComponent(start) + '&end=' + encodeURIComponent(end));
      if (!res.ok) throw new Error('readFileRange ' + res.status + ' ' + (await res.text()));
      return new Uint8Array(await res.arrayBuffer());
    },
    sendChunk: (data, position) => {
      const copy = data instanceof Uint8Array ? data.slice() : data instanceof ArrayBuffer ? new Uint8Array(data.slice(0)) : new Uint8Array(data);
      if (copy.length === 0) return;
      if (batch && batch.pos + batch.size === position) {
        batch.parts.push(copy);
        batch.size += copy.length;
        if (batch.size >= CHUNK_BATCH) flushChunks();
        return;
      }
      flushChunks();
      batch = { pos: position, parts: [copy], size: copy.length };
      if (batch.size >= CHUNK_BATCH) flushChunks();
    },
    progress: (ratio) => {
      // The render loop reports every frame; send at most ~10 updates/s and
      // always send 1 (done).
      const now = performance.now();
      const done = Number(ratio) >= 1;
      if (!done && now - lastProgressAt < 100) return;
      lastProgressAt = now;
      void fetch('/bridge/progress?ratio=' + encodeURIComponent(ratio), { method: 'POST' }).catch(() => undefined);
    },
    loudness: (info) => {
      // Queued with the chunks so finish only fires once the measurement has landed.
      const p = fetch('/bridge/loudness', { method: 'POST', body: JSON.stringify(info) }).catch(() => undefined);
      pending.push(p);
    },
    finish: (message) => {
      flushChunks();
      Promise.all(pending).then(() => fetch('/bridge/finish', { method: 'POST', body: message == null ? '' : String(message) }));
    },
  };
})();
</script>
` + bootstrap + `
</body></html>`
}

// exportSlotGate bounds concurrent exports inside one process: a running
// export holds a browser page, encoder and GPU/CPU time, so an unbounded set
// of exports (WebUI, MCP server, CLI warm daemon, batch fallback) can exhaust
// memory. Waiters queue in FIFO order on the channel and drop out when their
// context is canceled.
type exportSlotGate struct {
	mu    sync.Mutex
	limit int
	slots chan struct{}
}

var exportSlots exportSlotGate

// ExportParallelLimit is how many exports one process runs at once, read from
// VIVAT_EXPORT_PARALLEL (or the older VIVAT_RENDER_EXPORT_PARALLEL). Default 1;
// zero or a negative value disables the limit.
func ExportParallelLimit() int {
	for _, key := range []string{"VIVAT_EXPORT_PARALLEL", "VIVAT_RENDER_EXPORT_PARALLEL"} {
		raw := strings.TrimSpace(os.Getenv(key))
		if raw == "" {
			continue
		}
		n, err := strconv.Atoi(raw)
		if err != nil {
			return 1
		}
		return n
	}
	return 1
}

func acquireExportSlot(ctx context.Context) (func(), error) {
	limit := ExportParallelLimit()
	if limit <= 0 {
		return func() {}, nil
	}
	exportSlots.mu.Lock()
	if exportSlots.slots == nil || exportSlots.limit != limit {
		exportSlots.limit = limit
		exportSlots.slots = make(chan struct{}, limit)
	}
	slots := exportSlots.slots
	exportSlots.mu.Unlock()
	select {
	case slots <- struct{}{}:
		return func() { <-slots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Export renders the whole timeline to MP4 / WebM / MP3 through the embedded export
// page bundle (WebCodecs + muxer) running in the system Chromium. The page
// never touches files directly: it asks the loopback bridge for the job,
// reads source ranges, and posts muxed chunks at their offsets, which are
// written into a temp file with WriteAt.
func Export(ctx context.Context, host *render.Host, opts ExportOptions) (*ExportResult, error) {
	if host == nil {
		return nil, errors.New("render host is required")
	}
	container := strings.ToLower(strings.TrimSpace(opts.Container))
	if container == "" {
		container = "mp4"
	}
	mime, ok := exportMimes[container]
	if !ok {
		return nil, fmt.Errorf("unknown container %q (mp4|webm|mp3|gif|webp)", container)
	}
	if opts.Transparent && container != "webm" {
		if container == "gif" || container == "webp" {
			return nil, fmt.Errorf("container %s is already transparent; drop transparent", container)
		}
		return nil, errors.New("transparent export needs container webm (VP9/VP8 alpha); MP4 has no alpha channel")
	}
	doc := opts.Doc
	baseDir := ""
	if doc == nil {
		if strings.TrimSpace(opts.DocumentPath) == "" {
			return nil, errors.New("DocumentPath or Doc is required")
		}
		loaded, _, err := Load(opts.DocumentPath)
		if err != nil {
			return nil, err
		}
		doc = loaded
		baseDir = SourceDir(opts.DocumentPath)
	} else if opts.DocumentPath != "" {
		baseDir = SourceDir(opts.DocumentPath)
	}
	if baseDir != "" {
		if abs, aerr := pathx.Abs(baseDir); aerr == nil {
			baseDir = abs
		}
	}
	fonts, fontFiles := collectProjectFonts(baseDir)
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	total := doc.Duration()
	if total <= 0 {
		return nil, errors.New("timeline has no duration to export")
	}
	if opts.Range != nil {
		from, to := opts.Range.From, opts.Range.To
		if !(from >= 0) || !(from < to) {
			return nil, errors.New("an export range needs 0 <= from < to (seconds)")
		}
		if from >= total {
			return nil, fmt.Errorf("--from %vs is past the end of this timeline (%ss)", trimFloat(from), trimFloat(total))
		}
		clippedTo := to
		if clippedTo > total {
			clippedTo = total
		}
		sliced := SliceDocument(doc, from, clippedTo)
		hasContent := false
		for _, tr := range sliced.Tracks {
			if len(tr.Clips) > 0 || len(tr.Overlays) > 0 {
				hasContent = true
				break
			}
		}
		if !hasContent {
			return nil, fmt.Errorf("that range (%ss–%ss) covers no clips or items", trimFloat(from), trimFloat(clippedTo))
		}
		doc = sliced
	}
	if err := FontPolicyError(doc, baseDir, opts.AllowFontFallback); err != nil {
		return nil, err
	}
	settings := opts.Settings
	if strings.TrimSpace(settings.Quality) == "" {
		settings.Quality = opts.Quality
	}
	if settings.Bitrate == 0 {
		settings.Bitrate = opts.VideoBitrate
	}
	settings.Quality = strings.ToLower(strings.TrimSpace(settings.Quality))
	if settings.Quality != "" {
		switch settings.Quality {
		case "low", "medium", "high", "very-high":
		default:
			return nil, fmt.Errorf("unknown quality %q (low|medium|high|very-high)", settings.Quality)
		}
	}
	resolved := ResolveExportSettings(doc, settings)
	docDuration := doc.Duration()
	motionSources := MotionSourcesForDocument(doc, baseDir)
	job := map[string]any{
		"clips":         doc.RenderClips(baseDir),
		"overlays":      doc.RenderOverlays(baseDir),
		"audioOverlays": doc.RenderAudioOverlays(baseDir),
		"width":         resolved.Width,
		"height":        resolved.Height,
		"fps":           resolved.FPS,
		// The document's own length: hidden tracks still occupy the timeline, so the film
		// keeps the duration the player shows (trailing black/silence) and matches this report.
		"duration":         docDuration,
		"container":        container,
		"motionComponents": motionSources,
	}
	if fd := ProjectFontDir(baseDir); fd != "" {
		job["fontDirectory"] = fd
	}
	if resolved.Quality != "" {
		job["quality"] = resolved.Quality
	}
	if resolved.Bitrate > 0 {
		job["videoBitrate"] = resolved.Bitrate
	}
	if resolved.LoudnessTarget != 0 {
		job["loudnessTarget"] = resolved.LoudnessTarget
	}
	if (container == "gif" || container == "webp") && opts.AudioOnly {
		return nil, fmt.Errorf("container %s renders a picture; drop audio-only", container)
	}
	if opts.AudioOnly || container == "mp3" {
		job["audioOnly"] = true
	}
	if opts.Transparent {
		job["transparent"] = true
	}
	if doc.MasterFade != nil && (doc.MasterFade.FadeIn > 0 || doc.MasterFade.FadeOut > 0) {
		job["masterFade"] = map[string]any{"fadeIn": doc.MasterFade.FadeIn, "fadeOut": doc.MasterFade.FadeOut}
	}
	var jobJSON []byte

	// The working file lives under $VIVAT_HOME/tmp so `vivat storage gc` cleans up
	// anything a crash leaves behind (a hard kill skips the defer below).
	tmpDir := filepath.Join(config.Home(), "tmp")
	if merr := os.MkdirAll(tmpDir, 0o700); merr != nil {
		return nil, merr
	}
	tmp, err := os.CreateTemp(tmpDir, "vivat-export-*.bin")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()
	progressFile := strings.TrimSpace(opts.ProgressFile)
	if progressFile != "" {
		if abs, aerr := pathx.Abs(progressFile); aerr == nil {
			progressFile = abs
		}
	}
	outFile := strings.TrimSpace(opts.OutFile)
	if outFile != "" {
		if abs, aerr := pathx.Abs(outFile); aerr == nil {
			outFile = abs
		}
	}
	state := &exportState{
		file: tmp, finished: make(chan struct{}),
		progressFn: opts.Progress, progressFile: progressFile,
	}
	defer state.closeRanges()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("start export bridge: %w", err)
	}
	base := "http://" + ln.Addr().String()
	AttachMotionAssetBases(motionSources, base)
	jobJSON, err = json.Marshal(job)
	if err != nil {
		return nil, err
	}
	srv := &http.Server{Handler: withRenderAssets(exportHandler(jobJSON, state, fonts, fontFiles), baseDir)}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if releaseSlot, gerr := acquireExportSlot(ctx); gerr != nil {
		return nil, fmt.Errorf("export wait: %w", gerr)
	} else {
		defer releaseSlot()
	}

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
	if err := page.WaitFor(ctx, `document.readyState === "complete" && typeof window.__render === "function"`); err != nil {
		return nil, err
	}
	renderErr := make(chan error, 1)
	go func() {
		_, err := page.Eval(ctx, "window.__render()")
		renderErr <- err
	}()
	select {
	case <-state.finished:
	case rerr := <-renderErr:
		// The page may have called finish right before returning; give the
		// finish POST a short grace period before treating it as a failure.
		select {
		case <-state.finished:
		case <-time.After(5 * time.Second):
			if rerr != nil {
				return nil, fmt.Errorf("export page: %w", rerr)
			}
			return nil, errors.New("export page returned without finishing")
		case <-ctx.Done():
			return nil, fmt.Errorf("export timed out: %w", ctx.Err())
		}
	case <-ctx.Done():
		return nil, fmt.Errorf("export timed out after %s: %w", timeout, ctx.Err())
	}
	if msg := state.message(); msg != "" {
		return nil, fmt.Errorf("export failed: %s", msg)
	}
	state.mu.Lock()
	werr := state.writeErr
	end := state.end
	chunks := state.chunks
	loudness := state.loudness
	state.mu.Unlock()
	if werr != nil {
		return nil, werr
	}
	if end <= 0 {
		return nil, errors.New("export produced no output")
	}
	// Measure what actually came out of the encoder (containers with sound):
	// a true peak above -1 dBTP is reported as a warning instead of shipping
	// a clipped mix silently.
	var warnings []string
	if container == "mp4" || container == "webm" || container == "mp3" {
		if measured := measureExportedLoudness(ctx, host, tmpPath); measured != nil {
			if loudness == nil {
				loudness = measured
			} else {
				loudness.IntegratedLufs = measured.IntegratedLufs
				loudness.TruePeakDbtp = measured.TruePeakDbtp
				loudness.SamplePeakDbfs = measured.SamplePeakDbfs
			}
		}
		if loudness != nil && loudness.TruePeakDbtp != nil && *loudness.TruePeakDbtp > ExportTruePeakWarnDbtp {
			msg := fmt.Sprintf("exported audio true peak %+.2f dBTP exceeds %.1f dBTP (clipping risk)", *loudness.TruePeakDbtp, ExportTruePeakWarnDbtp)
			if loudness.Target == 0 {
				msg += "; normalize with --loudness -14 (or -16) to peak-limit at -1 dBFS, or lower the mix"
			}
			warnings = append(warnings, msg)
		}
	}
	reportFinal := func() {
		if opts.Progress != nil {
			opts.Progress(1)
		}
		if progressFile != "" {
			_ = os.WriteFile(progressFile, []byte("1.0000"), 0o600)
		}
	}
	res := &ExportResult{
		Mime:      mime,
		Container: container,
		Bytes:     int(end),
		Chunks:    chunks,
		Duration:  doc.Duration(),
		Width:     resolved.Width,
		Height:    resolved.Height,
		FPS:       resolved.FPS,
		Bitrate:   resolved.Bitrate,
		Quality:   resolved.Quality,
		Warnings:  warnings,
		Loudness:  loudness,
	}
	if outFile != "" {
		// Large-export path: hand the temp file to the caller and keep the
		// bytes out of memory entirely.
		if cerr := tmp.Close(); cerr != nil {
			return nil, cerr
		}
		if merr := moveExportFile(tmpPath, outFile); merr != nil {
			return nil, merr
		}
		res.Path = outFile
		reportFinal()
		return res, nil
	}
	out := make([]byte, end)
	if _, err := tmp.ReadAt(out, 0); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	res.Data = out
	reportFinal()
	return res, nil
}

// NewExportTempPath reserves a unique, not-yet-existing path under dir for
// ExportOptions.OutFile (dir is created when missing).
func NewExportTempPath(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "export-*.bin")
	if err != nil {
		return "", err
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return name, nil
}

// moveExportFile puts the finished temp file at dst (rename when on the same
// volume, streamed copy otherwise).
func moveExportFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	_ = os.Remove(dst)
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := assets.CopyFile(src, dst); err != nil {
		return err
	}
	_ = os.Remove(src)
	return nil
}

// SaveExport stores a finished export in the asset library. In OutFile mode
// the file is streamed into the content-addressed blob store (no whole-file
// memory); otherwise res.Data is used. When outPath is set a streamed copy is
// written there too.
func SaveExport(res *ExportResult, outPath string, src assets.Source) (assets.Asset, error) {
	store := assets.NewStore(config.Home())
	var asset assets.Asset
	var err error
	if res.Path != "" {
		asset, err = store.PutFile(res.Path, res.Mime, src)
	} else {
		asset, err = store.PutBytes(res.Data, res.Mime, src)
	}
	if err != nil {
		return assets.Asset{}, err
	}
	if outPath = strings.TrimSpace(outPath); outPath != "" {
		blob, berr := store.BlobPath(asset.ID)
		if berr != nil {
			return assets.Asset{}, berr
		}
		if perr := copyExportAtomic(blob, outPath); perr != nil {
			return assets.Asset{}, perr
		}
	}
	return asset, nil
}

// copyExportAtomic copies src to outPath through a sibling .part and renames
// it onto outPath only when complete: an interrupted or failed copy leaves no
// half-written file under the final name and never truncates an existing one.
func copyExportAtomic(src, outPath string) error {
	part := outPath + ".part"
	if cerr := assets.CopyFile(src, part); cerr != nil {
		_ = os.Remove(part)
		return cerr
	}
	if rerr := os.Rename(part, outPath); rerr != nil {
		_ = os.Remove(part)
		return rerr
	}
	return nil
}

// PlaceExport writes a finished export to outPath without adding it to the
// asset library (timeline export --no-save). It is still atomic: the file is
// copied through outPath+".part" and renamed only when complete.
func PlaceExport(res *ExportResult, outPath string) error {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return errors.New("--out is required with --no-save")
	}
	if res == nil {
		return errors.New("no export result")
	}
	if res.Path != "" {
		return copyExportAtomic(res.Path, outPath)
	}
	part := outPath + ".part"
	if err := os.WriteFile(part, res.Data, 0o644); err != nil {
		_ = os.Remove(part)
		return err
	}
	if err := os.Rename(part, outPath); err != nil {
		_ = os.Remove(part)
		return err
	}
	return nil
}

func exportHandler(jobJSON []byte, state *exportState, fonts []projectFontAsset, fontFiles map[string]string) http.Handler {
	mux := http.NewServeMux()
	page := exportPageHTMLFor(fontFaceStyle(fonts), fontLoadBootstrap("/export-page.js", fonts))
	mux.HandleFunc("/page.html", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})
	mux.HandleFunc("/fonts/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/fonts/")
		path, ok := fontFiles[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if strings.HasSuffix(strings.ToLower(name), ".otf") {
			w.Header().Set("Content-Type", "font/otf")
		} else {
			w.Header().Set("Content-Type", "font/ttf")
		}
		_, _ = w.Write(data)
	})
	mux.HandleFunc("/export-page.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		_, _ = w.Write(exportPageBundle)
	})
	mux.HandleFunc("/bridge/job", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jobJSON)
	})
	mux.HandleFunc("/bridge/file", func(w http.ResponseWriter, r *http.Request) {
		data, err := os.ReadFile(r.URL.Query().Get("path"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(data)
	})
	mux.HandleFunc("/bridge/size", func(w http.ResponseWriter, r *http.Request) {
		info, err := os.Stat(r.URL.Query().Get("path"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"size": info.Size()})
	})
	mux.HandleFunc("/bridge/range", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		path := q.Get("path")
		start, err1 := strconv.ParseInt(q.Get("start"), 10, 64)
		end, err2 := strconv.ParseInt(q.Get("end"), 10, 64)
		if err1 != nil || err2 != nil || start < 0 || end <= start {
			http.Error(w, "invalid range", http.StatusBadRequest)
			return
		}
		f, err := state.rangedFile(path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		buf := make([]byte, end-start)
		n, rerr := f.ReadAt(buf, start)
		if rerr != nil && !errors.Is(rerr, io.EOF) {
			http.Error(w, rerr.Error(), http.StatusInternalServerError)
			return
		}
		if int64(n) != end-start {
			http.Error(w, "range beyond end of file", http.StatusRequestedRangeNotSatisfiable)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(buf)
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
		data, err := io.ReadAll(io.LimitReader(r.Body, MaxExportBytes))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if pos+int64(len(data)) > MaxExportBytes {
			http.Error(w, "export is too large", http.StatusRequestEntityTooLarge)
			return
		}
		state.mu.Lock()
		if state.writeErr == nil && len(data) > 0 {
			if _, werr := state.file.WriteAt(data, pos); werr != nil {
				state.writeErr = fmt.Errorf("write export chunk: %w", werr)
			} else {
				if end := pos + int64(len(data)); end > state.end {
					state.end = end
				}
			}
		}
		state.chunks++
		state.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/bridge/progress", func(w http.ResponseWriter, r *http.Request) {
		if ratio, err := strconv.ParseFloat(r.URL.Query().Get("ratio"), 64); err == nil {
			state.noteProgress(ratio)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/bridge/loudness", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
		var info ExportLoudness
		if err := json.Unmarshal(body, &info); err == nil {
			state.mu.Lock()
			state.loudness = &info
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
