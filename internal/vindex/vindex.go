// Package vindex builds and queries vivat's local semantic asset index.
//
// Sync scans the local asset library and job records (images, prompts, text
// assets, transcription segments), embeds whatever is new with the built-in
// EmbeddingGemma 2 engine and writes one flat vector index file
// ($VIVAT_HOME/vectors/assets.idx). Search embeds a query text with the same
// model and returns the top dot-product hits (vectors are L2-normalized).
package vindex

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/renderhost"
	"github.com/vivat-ai/vivat/internal/vector"
)

// Indexed record kinds.
const (
	KindImage      = "image"
	KindFrame      = "frame" // a frame sampled from a video (Parent = video asset id, AtSec)
	KindPrompt     = "prompt"
	KindText       = "text"
	KindTranscript = "transcript"
)

// AllKinds lists the record kinds Sync produces, in display order.
var AllKinds = []string{KindImage, KindFrame, KindPrompt, KindText, KindTranscript}

// IndexPath is the asset index file under home.
func IndexPath(home string) string { return filepath.Join(home, "vectors", "assets.idx") }

// EmbedFunc runs one embedding job. Sync and Search take it as a parameter so
// tests can use deterministic fakes.
type EmbedFunc func(ctx context.Context, job embed.Job, opts embed.Options) (*embed.Result, error)

// Embed runs an embedding job through the warm render daemon when available,
// otherwise through a throwaway in-process render host.
func Embed(ctx context.Context, job embed.Job, opts embed.Options) (*embed.Result, error) {
	if res, handled, err := embed.TryNative(ctx, job, opts); handled {
		return res, err
	}
	if res, handled, err := renderhost.TryEmbed(ctx, job, opts); handled {
		return res, err
	}
	host, err := render.New()
	if err != nil {
		return nil, fmt.Errorf("local embedding needs the system Chromium render host: %w", err)
	}
	defer host.Close()
	return embed.RunLocal(ctx, host, job, opts)
}

// SyncOptions controls one index sync.
type SyncOptions struct {
	// Kinds limits which missing records get embedded this run (empty = all).
	// Records of other kinds stay in the index (or stay missing until allowed).
	Kinds []string
	// Force re-embeds every desired record.
	Force bool
	// Dim is the MRL truncation dimension (0 = 256). A different dimension
	// (or model) than the existing index rebuilds it from scratch.
	Dim         int
	Timeout     time.Duration
	BatchTexts  int
	BatchImages int
	Progress    func(stage string, done, total int)
	// JobID optionally pre-assigns the task id used by RunJob.
	JobID string
	// Videos, when set, samples frames from video assets without frame records
	// yet (written to a scratch directory — never added to the asset library)
	// and indexes them as "frame" records tied to the video asset + timestamp.
	Videos       bool
	VideoFrames  int // fixed frames per video; 0 = adaptive 1 fps + tail capped at 12 frames
	VideoMaxEdge int // max frame edge in px (default 768)
	// VideoRefs limits --videos sampling to these videos (asset id or source
	// name; repeatable). Explicit refs are re-sampled even when frame records
	// already exist. Empty = every video without frame records.
	VideoRefs []string
	// VideoSampling selects the frame sampler for --videos: timeline (default)
	// | changes (motion-only frames) | auto.
	VideoSampling string
}

// SyncStats summarizes one sync run.
type SyncStats struct {
	Model          string   `json:"model"`
	Dim            int      `json:"dim"`
	Records        int      `json:"records"`
	Desired        int      `json:"desired"`
	Added          int      `json:"added"`
	Updated        int      `json:"updated"`
	Removed        int      `json:"removed"`
	Skipped        int      `json:"skipped"`
	EmbeddedTexts  int      `json:"embeddedTexts"`
	EmbeddedImages int      `json:"embeddedImages"`
	Kinds          []string `json:"kinds,omitempty"`
	DurationMs     int      `json:"durationMs"`
}

type item struct {
	id        string
	kind      string
	engine    string
	assetID   string
	parent    string
	jobID     string
	atSec     float64
	snippet   string
	textInput string // non-empty for text-based records
	imagePath string // non-empty for image records
}

// Collect lists every record the current library should have in the index.
func Collect(home string) ([]item, error) {
	store := assets.NewStore(home)
	assetList, err := store.List()
	if err != nil {
		return nil, err
	}
	jobList, err := jobs.NewStore(home).List()
	if err != nil {
		return nil, err
	}
	jobByID := make(map[string]jobs.Job, len(jobList))
	for _, j := range jobList {
		jobByID[j.ID] = j
	}
	seenPrompt := map[string]bool{}
	var items []item
	for _, a := range assetList {
		if a.MediaType == "image" {
			if p, perr := store.BlobPath(a.ID); perr == nil {
				if a.Source.Kind == "recording" && (a.Source.AtSec > 0 || a.Source.Parent != "") {
					// An explicitly saved frame from `recording frames --save`: a frame
					// record tied to its source video + timestamp, not a plain image.
					parent := a.Source.Parent
					ms := int(math.Round(a.Source.AtSec * 1000))
					id := "asset:" + a.ID + ":frame"
					if parent != "" {
						id = fmt.Sprintf("frame:%s:%d", parent, ms)
					}
					label := strings.TrimSpace(a.Source.Name)
					if label == "" {
						label = "frame"
					}
					items = append(items, item{
						id: id, kind: KindFrame, assetID: a.ID, parent: parent, atSec: a.Source.AtSec,
						snippet: snippet(fmt.Sprintf("%s @%.1fs", label, a.Source.AtSec)), imagePath: p,
					})
				} else {
					label := strings.TrimSpace(a.Source.Prompt)
					if label == "" {
						label = strings.TrimSpace(a.Source.Name)
					}
					items = append(items, item{
						id: "asset:" + a.ID + ":image", kind: KindImage, assetID: a.ID, jobID: a.Source.JobID,
						snippet: snippet(label), imagePath: p,
					})
				}
			}
		}
		if pr := strings.TrimSpace(a.Source.Prompt); pr != "" {
			id := "asset:" + a.ID + ":prompt"
			if a.Source.JobID != "" {
				id = "job:" + a.Source.JobID + ":prompt"
			}
			if !seenPrompt[id] {
				seenPrompt[id] = true
				title := strings.TrimSpace(a.Source.Model)
				if title == "" {
					title = a.Source.Provider
				}
				items = append(items, item{
					id: id, kind: KindPrompt, assetID: a.ID, jobID: a.Source.JobID,
					snippet: snippet(pr), textInput: embed.DocText(title, pr),
				})
			}
		}
		if a.MediaType == "text" {
			// Timed outputs (ASR transcripts and OCR subtitle SRTs) are indexed
			// from the job's timed segments instead of plain text chunks.
			if jid := a.Source.JobID; jid != "" {
				if j, ok := jobByID[jid]; ok {
					if segs, _ := timedTextOf(j); len(segs) > 0 {
						continue
					}
				}
			}
			data, rerr := store.Read(a.ID)
			if rerr != nil {
				continue
			}
			content := strings.TrimSpace(string(data))
			if content == "" {
				continue
			}
			title := strings.TrimSpace(a.Source.Name)
			if title == "" {
				title = strings.TrimSpace(a.Source.Model)
			}
			for i, chunk := range chunkRunes(content, 480, 60) {
				items = append(items, item{
					id: fmt.Sprintf("asset:%s:text:%d", a.ID, i), kind: KindText, assetID: a.ID, jobID: a.Source.JobID,
					snippet: snippet(chunk), textInput: embed.DocText(title, chunk),
				})
			}
		}
	}
	for _, j := range jobList {
		segs, engine := timedTextOf(j)
		if len(segs) == 0 {
			continue
		}
		// Internal evidence transcription (understand/ask run gen with
		// NoAssets): nothing in the library backs it, so it is not indexed.
		// OCR jobs tied to a library video are indexed even without a saved SRT.
		if len(j.Assets) == 0 && !(engine == "ocr" && len(j.InputAssets) > 0) {
			continue
		}
		assetID := ""
		if len(j.Assets) > 0 {
			assetID = j.Assets[0]
		}
		if len(j.InputAssets) > 0 {
			// Attribute transcript/OCR segments to the source media asset when
			// the input was a library asset; job.Assets[0] is only the output.
			inputID := j.InputAssets[0]
			if _, aerr := assets.NewStore(home).Get(inputID); aerr == nil {
				assetID = inputID
			}
		}
		for i, seg := range segs {
			txt := strings.TrimSpace(seg.Text)
			if txt == "" {
				continue
			}
			docKind := "transcript"
			if engine == "ocr" {
				docKind = "transcript:ocr"
			}
			items = append(items, item{
				id: fmt.Sprintf("job:%s:seg:%d", j.ID, i), kind: KindTranscript, engine: engine,
				assetID: assetID, jobID: j.ID,
				atSec: float64(seg.StartMs) / 1000, snippet: snippet(txt), textInput: embed.DocText(docKind, txt),
			})
		}
	}
	return items, nil
}

// timedTextOf returns the timed segments of an ASR transcription or OCR job
// plus the engine label ("asr" | "ocr").
func timedTextOf(j jobs.Job) ([]protocol.TranscriptionSegment, string) {
	engine := ""
	switch j.Capability {
	case string(protocol.CapabilityTranscription):
		engine = "asr"
	case "ocr":
		engine = "ocr"
	default:
		return nil, ""
	}
	if len(j.Result) == 0 {
		return nil, engine
	}
	var res struct {
		Transcription *protocol.TranscriptionResult `json:"transcription"`
	}
	if json.Unmarshal(j.Result, &res) != nil || res.Transcription == nil {
		return nil, engine
	}
	return res.Transcription.Segments, engine
}

func transcriptionOf(j jobs.Job) *protocol.TranscriptionResult {
	if j.Capability != string(protocol.CapabilityTranscription) || len(j.Result) == 0 {
		return nil
	}
	var res struct {
		Transcription *protocol.TranscriptionResult `json:"transcription"`
	}
	if json.Unmarshal(j.Result, &res) != nil {
		return nil
	}
	return res.Transcription
}

// chunkRunes splits s into rune chunks of at most size with overlap runes.
func chunkRunes(s string, size, overlap int) []string {
	if size <= 0 {
		size = 480
	}
	if overlap < 0 || overlap >= size {
		overlap = 0
	}
	runes := []rune(s)
	if len(runes) <= size {
		if t := strings.TrimSpace(s); t != "" {
			return []string{t}
		}
		return nil
	}
	var out []string
	step := size - overlap
	for start := 0; start < len(runes); start += step {
		end := start + size
		if end > len(runes) {
			end = len(runes)
		}
		if t := strings.TrimSpace(string(runes[start:end])); t != "" {
			out = append(out, t)
		}
		if end == len(runes) {
			break
		}
	}
	return out
}

func snippet(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > 120 {
		return string(r[:120]) + "…"
	}
	return s
}

// Sync brings the asset index up to date with the local library: it embeds
// every desired record that is missing (or all of them with Force) and prunes
// records whose source asset/job no longer exists.
func Sync(ctx context.Context, home string, embedFn EmbedFunc, opts SyncOptions) (*vector.Index, *SyncStats, error) {
	t0 := time.Now()
	dim, err := embed.NormalizeDim(opts.Dim)
	if err != nil {
		return nil, nil, err
	}
	lock, lerr := acquireIndexLock(ctx, home)
	if lerr != nil {
		return nil, nil, fmt.Errorf("lock vector index: %w", lerr)
	}
	defer releaseIndexLock(lock)
	path := IndexPath(home)
	ix, err := vector.Load(path, embed.DefaultModel, dim)
	if err != nil {
		return nil, nil, err
	}
	if opts.Force || ix.Header.Model != embed.DefaultModel || ix.Header.Dim != dim {
		ix = vector.New(embed.DefaultModel, dim)
	}
	var extraItems []item
	if opts.Videos || len(opts.VideoRefs) > 0 {
		if !opts.Videos && len(opts.VideoRefs) > 0 {
			opts.Videos = true
		}
		vi, cleanup, verr := sampleVideoFrames(ctx, home, ix, opts.Force, opts.VideoFrames, opts.VideoMaxEdge, opts.VideoRefs, opts.VideoSampling)
		if verr != nil {
			return ix, &SyncStats{Model: embed.DefaultModel, Dim: dim}, verr
		}
		if cleanup != nil {
			defer cleanup()
		}
		extraItems = vi
	}
	items, err := Collect(home)
	if err != nil {
		return nil, nil, err
	}
	items = append(items, extraItems...)
	allowed := map[string]bool{}
	for _, k := range opts.Kinds {
		k = strings.ToLower(strings.TrimSpace(k))
		if k != "" && k != "all" {
			allowed[k] = true
		}
	}
	if allowed["all"] {
		allowed = map[string]bool{}
	}
	existing := ix.IndexByID()
	desired := make(map[string]bool, len(items))
	var textItems, imageItems []item
	skipped := 0
	for _, it := range items {
		desired[it.id] = true
		if _, ok := existing[it.id]; ok && !opts.Force {
			skipped++
			continue
		}
		if len(allowed) > 0 && !allowed[it.kind] {
			continue
		}
		if it.imagePath != "" {
			imageItems = append(imageItems, it)
		} else {
			textItems = append(textItems, it)
		}
	}
	// Preserve opt-in video frame records across normal syncs: they come from
	// `embed index --videos` sampling (not Collect), so keep them while their
	// parent video asset still exists. Saved-frame asset records are in items.
	store := assets.NewStore(home)
	for _, r := range ix.Records {
		if desired[r.ID] || r.Kind != KindFrame || r.Parent == "" || r.AssetID != r.Parent {
			continue
		}
		if a, aerr := store.Get(r.Parent); aerr == nil && a.MediaType == "video" {
			desired[r.ID] = true
		}
	}
	stats := &SyncStats{Model: embed.DefaultModel, Dim: dim, Desired: len(items), Skipped: skipped}
	for k := range allowed {
		stats.Kinds = append(stats.Kinds, k)
	}
	// Local embedding loads the model (~3s) once per embed function call; the
	// page then processes texts in its own 32-item chunks and images one at a
	// time (memory-safe), so larger job batches amortize the model load.
	batchTexts := opts.BatchTexts
	if batchTexts <= 0 {
		batchTexts = 256
	}
	batchImages := opts.BatchImages
	if batchImages <= 0 {
		batchImages = 32
	}
	embedOpts := embed.Options{Dim: dim, Timeout: opts.Timeout}
	progress := func(stage string, done, total int) {
		if opts.Progress != nil {
			opts.Progress(stage, done, total)
		}
	}

	// Embed text and image records in shared job batches. The local embed page
	// loads the WebGPU model (~3s) once per call and then handles texts and
	// images in the same job (texts chunked internally, images one at a time),
	// so pairing a text batch with an image batch avoids a second model load for
	// libraries that have both.
	totalToDo := len(textItems) + len(imageItems)
	overallDone := 0
	progress("start", 0, totalToDo)
	textIdx, imageIdx := 0, 0
	for textIdx < len(textItems) || imageIdx < len(imageItems) {
		if err := ctx.Err(); err != nil {
			return ix, stats, err
		}
		textEnd := textIdx + batchTexts
		if textEnd > len(textItems) {
			textEnd = len(textItems)
		}
		imageEnd := imageIdx + batchImages
		if imageEnd > len(imageItems) {
			imageEnd = len(imageItems)
		}
		var tItems, iItems []item
		var job embed.Job
		if textEnd > textIdx {
			tItems = textItems[textIdx:textEnd]
			job.Texts = make([]string, len(tItems))
			for i, it := range tItems {
				job.Texts[i] = it.textInput
			}
		}
		if imageEnd > imageIdx {
			iItems = imageItems[imageIdx:imageEnd]
			job.Images = make([]string, len(iItems))
			for i, it := range iItems {
				job.Images[i] = it.imagePath
			}
		}
		res, eerr := embedFn(ctx, job, embedOpts)
		if eerr != nil {
			if len(tItems) > 0 && len(iItems) > 0 {
				return ix, stats, fmt.Errorf("embed batch: %w", eerr)
			}
			if len(tItems) > 0 {
				return ix, stats, fmt.Errorf("embed texts: %w", eerr)
			}
			return ix, stats, fmt.Errorf("embed images: %w", eerr)
		}
		n := len(tItems) + len(iItems)
		if len(res.Vectors) < n {
			return ix, stats, fmt.Errorf("embed batch returned %d vectors for %d inputs", len(res.Vectors), n)
		}
		recs := make([]vector.Record, 0, n)
		vi := 0
		for _, it := range tItems {
			recs = append(recs, vector.Record{
				ID: it.id, Kind: it.kind, Engine: it.engine, AssetID: it.assetID, Parent: it.parent, JobID: it.jobID, AtSec: it.atSec, Text: it.snippet,
				Vector: res.Vectors[vi],
			})
			vi++
		}
		for _, it := range iItems {
			recs = append(recs, vector.Record{
				ID: it.id, Kind: it.kind, Engine: it.engine, AssetID: it.assetID, Parent: it.parent, JobID: it.jobID, AtSec: it.atSec, Text: it.snippet,
				Vector: res.Vectors[vi],
			})
			vi++
		}
		added, updated := ix.Upsert(recs)
		stats.Added += added
		stats.Updated += updated
		stats.EmbeddedTexts += len(tItems)
		stats.EmbeddedImages += len(iItems)
		overallDone += n
		stage := "embed"
		switch {
		case len(tItems) > 0 && len(iItems) == 0:
			stage = "texts"
		case len(iItems) > 0 && len(tItems) == 0:
			stage = "images"
		}
		progress(stage, overallDone, totalToDo)
		if err := ix.Save(path); err != nil {
			return ix, stats, err
		}
		textIdx, imageIdx = textEnd, imageEnd
	}
	stats.Removed = ix.Prune(desired)
	stats.Records = len(ix.Records)
	stats.DurationMs = int(time.Since(t0) / time.Millisecond)
	if err := ix.Save(path); err != nil {
		return ix, stats, err
	}
	return ix, stats, nil
}

// videoSampleTimes is the default frame timeline for indexing one video:
// one sample per second (0s, 1s, 2s, …) plus the tail frame at duration-0.001s,
// capped at 12 frames (longer videos keep first + tail and even spacing across
// the full duration). The first frame and the tail frame are always present.
func videoSampleTimes(durationSec float64) []float64 {
	if durationSec <= 0 {
		return nil
	}
	endT := durationSec - videoIndexTailMargin
	if endT < 0 {
		endT = 0
	}
	endT = math.Round(endT*1000) / 1000
	times := make([]float64, 0, videoIndexMaxFrames+2)
	for sec := 0.0; sec < endT-1e-6; sec += 1.0 {
		times = append(times, math.Round(sec*1000)/1000)
	}
	if len(times) == 0 || endT-times[len(times)-1] > 0.001 {
		times = append(times, endT)
	}
	if len(times) > videoIndexMaxFrames {
		thinned := make([]float64, videoIndexMaxFrames)
		last := len(times) - 1
		for i := range thinned {
			idx := int(math.Round(float64(i) * float64(last) / float64(videoIndexMaxFrames-1)))
			thinned[i] = times[idx]
		}
		times = thinned
	}
	return times
}

// videoFrameBudget is the default count for sampler modes that take a frame
// count (changes/auto): the size of the default 1 fps + tail timeline.
func videoFrameBudget(durationSec float64) int {
	n := len(videoSampleTimes(durationSec))
	if n < 2 && durationSec > 0.05 {
		n = 2
	}
	return n
}

const (
	videoIndexMaxFrames  = 12
	videoIndexTailMargin = 0.001
)

// sampleVideoFrames samples frames from video assets that have no frame
// record in the index yet (or all videos when force is set). Frames go to a
// scratch directory under $VIVAT_HOME/tmp (recording.Frames NoSave) — they are
// never added to the asset library — and become "frame" records pointing at
// the video asset + timestamp. The returned cleanup removes the scratch files
// once embedding is done.
func sampleVideoFrames(ctx context.Context, home string, ix *vector.Index, force bool, count, maxEdge int, videoRefs []string, sampling string) ([]item, func(), error) {
	store := assets.NewStore(home)
	list, err := store.List()
	if err != nil {
		return nil, nil, err
	}
	have := map[string]bool{}
	for id := range ix.IndexByID() {
		if strings.HasPrefix(id, "frame:") {
			rest := strings.TrimPrefix(id, "frame:")
			if i := strings.LastIndex(rest, ":"); i > 0 {
				have[rest[:i]] = true
			}
		}
	}
	wanted := map[string]bool{}
	for _, raw := range videoRefs {
		ref := strings.TrimSpace(raw)
		if ref == "" {
			continue
		}
		id := strings.TrimPrefix(ref, "asset:")
		matched := false
		for _, a := range list {
			if a.MediaType != "video" {
				continue
			}
			name := strings.TrimSpace(a.Source.Name)
			if a.ID == id || (name != "" && (strings.EqualFold(name, ref) || strings.EqualFold(name, filepath.Base(ref)))) {
				wanted[a.ID] = true
				matched = true
			}
		}
		if !matched {
			return nil, nil, fmt.Errorf("video %q not found in the library", raw)
		}
	}
	var todo []assets.Asset
	for _, a := range list {
		if a.MediaType != "video" {
			continue
		}
		if len(wanted) > 0 {
			if !wanted[a.ID] {
				continue
			}
		} else if !force && have[a.ID] {
			continue
		}
		todo = append(todo, a)
	}
	if len(todo) == 0 {
		return nil, nil, nil
	}
	sampleMode := strings.ToLower(strings.TrimSpace(sampling))
	if sampleMode == "" {
		sampleMode = recording.SamplingTimeline
	}
	if sampleMode != recording.SamplingTimeline && sampleMode != recording.SamplingChanges && sampleMode != recording.SamplingAuto {
		return nil, nil, fmt.Errorf("unknown video sampling %q (timeline | changes | auto)", sampling)
	}
	if maxEdge <= 0 {
		maxEdge = 768
	}
	root := filepath.Join(home, "tmp")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, nil, err
	}
	scratch, err := os.MkdirTemp(root, "vindex-frames-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(scratch) }
	// Frame sampling prefers the warm render daemon; the in-process host is
	// only created when the daemon cannot be used.
	var host *render.Host
	getHost := func() (*render.Host, error) {
		if host != nil {
			return host, nil
		}
		h, herr := render.New()
		if herr != nil {
			return nil, fmt.Errorf("video frame indexing needs the system Chromium render host: %w", herr)
		}
		host = h
		return host, nil
	}
	defer func() {
		if host != nil {
			host.Close()
		}
	}()
	var out []item
	for _, v := range todo {
		if cerr := ctx.Err(); cerr != nil {
			cleanup()
			return nil, nil, cerr
		}
		fopts := recording.FramesOptions{
			Sampling: sampleMode, MaxEdge: maxEdge, IncludeEnds: true,
			OutDir: filepath.Join(scratch, v.ID),
		}
		if count > 0 {
			fopts.Count = count
		} else {
			probe, perr := recording.ProbeMedia("asset:" + v.ID)
			duration := 0.0
			if perr == nil && probe.Duration != nil {
				duration = *probe.Duration
			}
			if perr != nil || duration <= 0 {
				cleanup()
				return nil, nil, fmt.Errorf("sample frames from video %s: cannot determine duration (%v)", v.ID, perr)
			}
			if sampleMode == recording.SamplingTimeline {
				// Explicit timestamps give a literal 1 s grid plus the tail frame
				// instead of evenly stretching a frame count over the duration.
				fopts.Times = videoSampleTimes(duration)
			} else {
				fopts.Count = videoFrameBudget(duration)
			}
		}
		frames, handled, ferr := renderhost.TryRecordingFrames(ctx, "asset:"+v.ID, fopts)
		if !handled {
			var h *render.Host
			if h, ferr = getHost(); ferr == nil {
				frames, ferr = recording.Frames(ctx, h, "asset:"+v.ID, fopts)
			}
		}
		if ferr != nil {
			cleanup()
			return nil, nil, fmt.Errorf("sample frames from video %s: %w", v.ID, ferr)
		}
		label := strings.TrimSpace(v.Source.Name)
		if label == "" {
			label = strings.TrimSpace(v.Source.Prompt)
		}
		if label == "" {
			label = v.ID
		}
		seen := map[int]bool{}
		for _, fr := range frames {
			ms := int(math.Round(fr.At * 1000))
			if seen[ms] {
				continue
			}
			seen[ms] = true
			out = append(out, item{
				id: fmt.Sprintf("frame:%s:%d", v.ID, ms), kind: KindFrame, assetID: v.ID, parent: v.ID,
				atSec: fr.At, snippet: snippet(fmt.Sprintf("%s @%.1fs", label, fr.At)), imagePath: fr.Path,
			})
		}
	}
	return out, cleanup, nil
}

// PruneAll deletes the asset index file (if any).
func PruneAll(home string) error {
	lock, lerr := acquireIndexLockShort(home)
	if lerr != nil {
		return lerr
	}
	defer releaseIndexLock(lock)
	err := os.Remove(IndexPath(home))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
