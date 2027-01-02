package embed

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/mediaref"
	"github.com/vivat-ai/vivat/internal/render"
)

// Task instruction prefixes for text inputs (EmbeddingGemma 2 convention).
// Queries use the query prefix and corpus items the document prefix
// ("title: none | text: …" when there is no title). Images take no prefix.
const (
	QueryPrefix = "task: search result | query: "
	DocPrefix   = "title: none | text: "
)

// QueryText prefixes a search query for the text tower.
func QueryText(q string) string { return QueryPrefix + q }

// DocText prefixes a corpus text for the text tower (title may be empty).
func DocText(title, text string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "none"
	}
	return "title: " + title + " | text: " + text
}

// AllowedDims are the Matryoshka truncation sizes the model supports.
var AllowedDims = []int{768, 512, 256, 128}

// NormalizeDim validates a truncation dimension: 0 selects the default 256.
func NormalizeDim(d int) (int, error) {
	if d == 0 {
		d = 256
	}
	for _, a := range AllowedDims {
		if d == a {
			return d, nil
		}
	}
	return 0, fmt.Errorf("unsupported embedding dimension %d (use 768|512|256|128)", d)
}

// Job is one embedding request: text inputs (already prefixed by the caller
// with QueryText / DocText) and/or local image references (path, asset:<id>).
type Job struct {
	Texts  []string `json:"texts,omitempty"`
	Images []string `json:"images,omitempty"`
	Dim    int      `json:"dim,omitempty"`
}

// Options selects how the local embedding runs.
type Options struct {
	// Dim is the Matryoshka truncation dimension (0 = 256; 768/512/256/128).
	// Job.Dim, when set, takes precedence.
	Dim int
	// Timeout bounds one embedding run (default 5m).
	Timeout time.Duration
	// Model names an installed local embedding model (default embeddinggemma-2-q4).
	Model string
}

// Timings reports where the local page spent its time (milliseconds).
type Timings struct {
	LoadMs  int `json:"loadMs,omitempty"`
	InferMs int `json:"inferMs,omitempty"`
	TotalMs int `json:"totalMs,omitempty"`
}

// Result is one finished local embedding run: one L2-normalized vector per
// input (texts first, then images), truncated to Dim.
type Result struct {
	Engine   string      `json:"engine"` // local
	Model    string      `json:"model"`
	Dim      int         `json:"dim"`
	Vectors  [][]float32 `json:"vectors"`
	Timings  Timings     `json:"timings"`
	QueuedMs int         `json:"queuedMs,omitempty"`
}

type pageResult struct {
	OK      bool        `json:"ok"`
	Dim     int         `json:"dim"`
	Vectors [][]float32 `json:"vectors"`
	Timings Timings     `json:"timings"`
}

type pageError struct {
	Error string `json:"error"`
}

type pageJob struct {
	Model  string   `json:"model"`
	Dim    int      `json:"dim"`
	Batch  int      `json:"batch"`
	Texts  []string `json:"texts,omitempty"`
	Images []string `json:"images,omitempty"`
}

// resolveImageRefs turns image references into absolute file paths.
func resolveImageRefs(refs []string) ([]string, error) {
	out := make([]string, 0, len(refs))
	for _, ref := range refs {
		local, err := mediaref.Resolve(ref)
		if err != nil {
			return nil, err
		}
		mime := strings.ToLower(strings.TrimSpace(local.Mime))
		if local.MediaType != "" && local.MediaType != "image" {
			return nil, fmt.Errorf("%s is %s, want an image reference", ref, local.MediaType)
		}
		if local.MediaType == "" && mime != "" && !strings.HasPrefix(mime, "image/") {
			return nil, fmt.Errorf("%s is %s, want an image reference", ref, mime)
		}
		abs, aerr := filepath.Abs(local.Path)
		if aerr != nil {
			abs = local.Path
		}
		out = append(out, abs)
	}
	return out, nil
}

// RunLocal runs the installed embedding model and returns one vector per
// input. When the resolved backend is the native ONNX Runtime engine
// (TryNative handled) the browser host is not used at all; otherwise it runs
// inside the render host browser (onnxruntime-web WebGPU).
func RunLocal(ctx context.Context, host *render.Host, job Job, opts Options) (*Result, error) {
	if res, handled, err := TryNative(ctx, job, opts); handled {
		return res, err
	}
	if host == nil {
		return nil, errors.New("local embedding needs the system Chromium render host (run `vivat browser install` or set VIVAT_BROWSER_BIN)")
	}
	home := config.Home()
	modelID := strings.TrimSpace(opts.Model)
	if modelID == "" {
		modelID = DefaultModel
	}
	spec, ok := LookupModel(modelID)
	if !ok {
		return nil, fmt.Errorf("unknown local embedding model %q (available: %s)", modelID, ModelIDs())
	}
	if !ModelInstalled(home, spec.ID) {
		return nil, fmt.Errorf("local embedding model %q is not installed (missing: %s) — run `vivat embed install`", spec.ID, strings.Join(MissingFiles(home, spec.ID), ", "))
	}
	if !RuntimeInstalled(home) {
		return nil, fmt.Errorf("local embedding runtime (onnxruntime-web %s WebGPU) is missing — run `vivat embed install`", RuntimeVersion)
	}
	dimReq := opts.Dim
	if job.Dim != 0 {
		dimReq = job.Dim
	}
	dim, err := NormalizeDim(dimReq)
	if err != nil {
		return nil, err
	}
	if len(job.Texts)+len(job.Images) == 0 {
		return nil, errors.New("embedding needs at least one text or image input")
	}
	images, err := resolveImageRefs(job.Images)
	if err != nil {
		return nil, err
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	release, queued, qerr := acquireLocal(rctx, home)
	if qerr != nil {
		if errors.Is(rctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("local embedding timed out after %s while waiting in the embedding queue (model %s)", timeout, spec.ID)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("local embedding queue: %w", qerr)
	}
	defer release()

	jobPage := pageJob{Model: spec.ID, Dim: dim, Batch: 32, Texts: job.Texts}
	worker := acquireWarmWorker(home, host, spec.ID)
	pr, prErr := worker.call(rctx, jobPage, images)
	if prErr != nil {
		if errors.Is(rctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("local embedding timed out after %s (model %s)", timeout, spec.ID)
		}
		if errors.Is(rctx.Err(), context.Canceled) {
			return nil, rctx.Err()
		}
		return nil, prErr
	}
	if !pr.OK {
		return nil, errors.New("local embedding page returned an invalid result")
	}
	want := len(job.Texts) + len(images)
	if len(pr.Vectors) != want {
		return nil, fmt.Errorf("local embedding returned %d vectors, want %d", len(pr.Vectors), want)
	}
	for i, v := range pr.Vectors {
		if len(v) != dim {
			return nil, fmt.Errorf("local embedding vector[%d] has dim %d, want %d", i, len(v), dim)
		}
	}
	return &Result{
		Engine:   "local",
		Model:    spec.ID,
		Dim:      dim,
		Vectors:  pr.Vectors,
		Timings:  pr.Timings,
		QueuedMs: int(queued / time.Millisecond),
	}, nil
}
