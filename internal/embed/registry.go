// Package embed implements vivat's built-in local embedding engine:
// EmbeddingGemma 2 (q4 ONNX, text + vision towers) running inside the system
// Chromium render host via onnxruntime-web (WebGPU execution provider).
//
// Model files come from a pinned Hugging Face repo (with hf-mirror / aifasthub
// fallbacks, and dl.vivat-ai.com last); the onnxruntime-web WebGPU runtime
// files come from the jsDelivr CDN with dl.vivat-ai.com as fallback.
package embed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
)

// DefaultModel is the built-in local embedding model id.
const DefaultModel = "embeddinggemma-2-q4"

const (
	hfRevision = "e5e84baeee44a746f3687c0964cb57af91a1f419"
	hfBase     = "https://huggingface.co/ziphell/embeddinggemma-2-onnx-q4/resolve/" + hfRevision
	r2Base     = "https://dl.vivat-ai.com/models/embeddinggemma-2-q4-2026-10-06"
)

// FileSpec is one model file: relative path (subdirs allowed), exact size and
// sha256, canonical URL plus the last-resort dl.vivat-ai.com mirror.
type FileSpec struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
	URL    string `json:"url"`
	// Fallback is appended after all Hugging Face mirrors (dl.vivat-ai.com).
	Fallback string `json:"-"`
}

// ModelSpec describes one installable local embedding model.
type ModelSpec struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Description string     `json:"description,omitempty"`
	License     string     `json:"license"`
	Files       []FileSpec `json:"files"`
	// DimNative / DimDefault are the model's native output dimension and the
	// Matryoshka truncation kept in the index by default.
	DimNative  int   `json:"dimNative,omitempty"`
	DimDefault int   `json:"dimDefault,omitempty"`
	MaxTokens  int   `json:"maxTokens,omitempty"`
	TotalBytes int64 `json:"totalBytes,omitempty"`
}

// Models is the built-in local embedding model registry.
var Models = []ModelSpec{
	{
		ID:          DefaultModel,
		Title:       "EmbeddingGemma 2 (q4 ONNX, text + vision)",
		Description: "Multimodal embedding model (270M text + 170M vision encoders, 768d with MRL 256d). Runs on the native ONNX Runtime engine when libonnxruntime is available (Docker cpu/openvino/cuda variants), otherwise in the render host via onnxruntime-web WebGPU; 8K token shared context.",
		License:     "Apache-2.0 (Google DeepMind EmbeddingGemma 2; model card links the Gemma 4 license page)",
		DimNative:   768,
		DimDefault:  256,
		MaxTokens:   8192,
		TotalBytes:  315817142,
		Files: []FileSpec{
			{Name: "onnx/model_q4.onnx", Bytes: 490742, SHA256: "f9eeba97acddf139b8ee2ddf04bc30dceafa88de93fadf74d7644e0d61a477a9", URL: hfBase + "/onnx/model_q4.onnx", Fallback: r2Base + "/onnx/model_q4.onnx"},
			{Name: "onnx/model_q4.onnx_data", Bytes: 174028800, SHA256: "c3975f2d1ab7a1878ae31a7d7a9b7804a827aff3800b60dfceafce21cac3df49", URL: hfBase + "/onnx/model_q4.onnx_data", Fallback: r2Base + "/onnx/model_q4.onnx_data"},
			{Name: "onnx/vision_encoder_q4.onnx", Bytes: 159400, SHA256: "7ea284226d4938f0ad921ab091f1d80a9ca699aa802984ef5cd5eec4f4761d96", URL: hfBase + "/onnx/vision_encoder_q4.onnx", Fallback: r2Base + "/onnx/vision_encoder_q4.onnx"},
			{Name: "onnx/vision_encoder_q4.onnx_data", Bytes: 108957696, SHA256: "0a9d6c927334f152a33dd90874f65d6ea5228999abe6a450d3f7813677fa704c", URL: hfBase + "/onnx/vision_encoder_q4.onnx_data", Fallback: r2Base + "/onnx/vision_encoder_q4.onnx_data"},
			{Name: "tokenizer.json", Bytes: 32170510, SHA256: "4d777ef5bdc1aa36227abdfb77c3e49e7b9c892d16e1b6bda41c393504828be4", URL: hfBase + "/tokenizer.json", Fallback: r2Base + "/tokenizer.json"},
			{Name: "config.json", Bytes: 5031, SHA256: "8d011bfe08b5e345bbe0b81e5c6fd02c381920b345b986047bc2a33ce7b90d1d", URL: hfBase + "/config.json", Fallback: r2Base + "/config.json"},
			{Name: "tokenizer_config.json", Bytes: 1599, SHA256: "17bd5d6e9364ca49a534e1502076593317c298d4a663623091ed45388f004874", URL: hfBase + "/tokenizer_config.json", Fallback: r2Base + "/tokenizer_config.json"},
			{Name: "preprocessor_config.json", Bytes: 560, SHA256: "9344893f8d0573a46ebb2ca54c03f56d044cea194c8dcfb1f4d652240ac21daa", URL: hfBase + "/preprocessor_config.json", Fallback: r2Base + "/preprocessor_config.json"},
			{Name: "processor_config.json", Bytes: 1788, SHA256: "168f6a08522f3ce5dea596d94d003af2fd691742d4f41fe1f9d8cce76bfbf69c", URL: hfBase + "/processor_config.json", Fallback: r2Base + "/processor_config.json"},
			{Name: "chat_template.jinja", Bytes: 1016, SHA256: "4b852efc0b9960283e735363331e6f325b33bc74bdbaa076f595bc4e9b94d85e", URL: hfBase + "/chat_template.jinja", Fallback: r2Base + "/chat_template.jinja"},
		},
	},
}

// RuntimeFile is one browser runtime file (onnxruntime-web WebGPU build).
type RuntimeFile struct {
	Name     string
	Bytes    int64
	SHA256   string
	URL      string
	Fallback string
}

// RuntimeVersion is the onnxruntime-web version matching the bundled
// transformers.js used by the embedding page's JS bundle.
const RuntimeVersion = "1.31.0-dev.20260914-8d85527a0"

const runtimeCDN = "https://cdn.jsdelivr.net/npm/onnxruntime-web@" + RuntimeVersion + "/dist/"
const runtimeR2 = "https://dl.vivat-ai.com/runtime/onnxruntime-web-" + RuntimeVersion + "/"

// RuntimeFiles is the onnxruntime-web asset set the bundled transformers.js
// WebGPU build loads at runtime (the asyncify WASM pair, ~25.6 MB).
var RuntimeFiles = []RuntimeFile{
	{Name: "ort-wasm-simd-threaded.asyncify.mjs", Bytes: 53057, SHA256: "0966b6105cd936744498aa60df7a22cbd47af3374dbc64a9ab561c08a71e3611", URL: runtimeCDN + "ort-wasm-simd-threaded.asyncify.mjs", Fallback: runtimeR2 + "ort-wasm-simd-threaded.asyncify.mjs"},
	{Name: "ort-wasm-simd-threaded.asyncify.wasm", Bytes: 26861777, SHA256: "49871f5a4409519797e127440868a6d1923339d9185907f301a5b2a1d90af082", URL: runtimeCDN + "ort-wasm-simd-threaded.asyncify.wasm", Fallback: runtimeR2 + "ort-wasm-simd-threaded.asyncify.wasm"},
}

// Dir is the local embedding model root ($VIVAT_HOME/models/embed).
func Dir(home string) string { return filepath.Join(home, "models", "embed") }

// ModelDir is the on-disk directory of one installed model.
func ModelDir(home, id string) string { return filepath.Join(Dir(home), id) }

// RuntimeDir is the cached onnxruntime-web directory.
func RuntimeDir(home string) string { return filepath.Join(Dir(home), "ort") }

// ModelIDs lists registered model ids.
func ModelIDs() string {
	ids := make([]string, 0, len(Models))
	for _, m := range Models {
		ids = append(ids, m.ID)
	}
	return strings.Join(ids, " | ")
}

// LookupModel finds a registered model by id (case-insensitive).
func LookupModel(id string) (ModelSpec, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, m := range Models {
		if strings.EqualFold(m.ID, id) {
			return m, true
		}
	}
	return ModelSpec{}, false
}

// FileStatus reports the install state of one model file.
type FileStatus struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Installed bool   `json:"installed"`
	SizeOk    bool   `json:"sizeOk"`
}

// ModelStatus reports registry + installation state for one model.
type ModelStatus struct {
	ModelSpec
	Installed bool         `json:"installed"`
	Path      string       `json:"path"`
	Size      int64        `json:"size"`
	Files     []FileStatus `json:"files"`
}

// Status lists every registered model with its install state.
func Status(home string) []ModelStatus {
	out := make([]ModelStatus, 0, len(Models))
	for _, m := range Models {
		dir := ModelDir(home, m.ID)
		st := ModelStatus{ModelSpec: m, Path: dir, Installed: true}
		for _, f := range m.Files {
			p := filepath.Join(dir, filepath.FromSlash(f.Name))
			st.Size += f.Bytes
			fs := FileStatus{Name: f.Name, Path: p}
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				fs.Installed = true
				fs.SizeOk = fi.Size() == f.Bytes
			}
			if !fs.Installed || !fs.SizeOk {
				st.Installed = false
			}
			st.Files = append(st.Files, fs)
		}
		out = append(out, st)
	}
	return out
}

// ModelInstalled reports whether id is fully installed (every file with the expected size).
func ModelInstalled(home, id string) bool {
	for _, st := range Status(home) {
		if st.ID == id {
			return st.Installed
		}
	}
	return false
}

// MissingFiles lists the files of model id that are absent or have the wrong size.
func MissingFiles(home, id string) []string {
	var missing []string
	for _, st := range Status(home) {
		if st.ID != id {
			continue
		}
		for _, f := range st.Files {
			if !f.Installed || !f.SizeOk {
				missing = append(missing, f.Name)
			}
		}
	}
	return missing
}

// RuntimeInstalled reports whether every runtime file exists with the expected size.
func RuntimeInstalled(home string) bool {
	dir := RuntimeDir(home)
	for _, rf := range RuntimeFiles {
		if fi, err := os.Stat(filepath.Join(dir, rf.Name)); err != nil || fi.IsDir() || fi.Size() != rf.Bytes {
			return false
		}
	}
	return true
}

// ProgressFunc receives (label, downloadedBytes, totalBytes); total may be 0.
type ProgressFunc func(label string, done, total int64)

// InstallRuntime downloads the onnxruntime-web WebGPU files (idempotent).
func InstallRuntime(ctx context.Context, home string, progress ProgressFunc) error {
	if RuntimeInstalled(home) {
		return nil
	}
	dir := RuntimeDir(home)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, rf := range RuntimeFiles {
		dest := filepath.Join(dir, rf.Name)
		if fi, err := os.Stat(dest); err == nil && !fi.IsDir() && fi.Size() == rf.Bytes {
			continue
		}
		if err := downloadFileURLs(ctx, candidateURLs(rf.URL, rf.Fallback), dest, rf.SHA256, rf.Bytes, func(done, total int64) {
			if progress != nil {
				progress("runtime/"+rf.Name, done, total)
			}
		}); err != nil {
			return fmt.Errorf("download onnxruntime-web %s: %w", rf.Name, err)
		}
	}
	return nil
}

// InstallModel downloads and verifies one local embedding model (idempotent).
// The onnxruntime-web runtime is installed beforehand.
func InstallModel(ctx context.Context, home, id string, progress ProgressFunc) (ModelSpec, error) {
	spec, ok := LookupModel(id)
	if !ok {
		return ModelSpec{}, fmt.Errorf("unknown local embedding model %q (available: %s)", id, ModelIDs())
	}
	// The browser (onnxruntime-web WebGPU) runtime is only needed when the
	// browser engine is the one that will run: builds with the native engine
	// and libonnxruntime present skip it (Docker images download the model only).
	if !nativeEngineActive() {
		if err := InstallRuntime(ctx, home, progress); err != nil {
			return ModelSpec{}, err
		}
	}
	dir := ModelDir(home, spec.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ModelSpec{}, err
	}
	for _, f := range spec.Files {
		dest := filepath.Join(dir, filepath.FromSlash(f.Name))
		if fi, err := os.Stat(dest); err == nil && !fi.IsDir() && fi.Size() == f.Bytes {
			continue
		}
		if err := downloadFileURLs(ctx, candidateURLs(f.URL, f.Fallback), dest, f.SHA256, f.Bytes, func(done, total int64) {
			if progress != nil {
				progress(spec.ID+"/"+f.Name, done, total)
			}
		}); err != nil {
			return ModelSpec{}, fmt.Errorf("download model %s file %s: %w", spec.ID, f.Name, err)
		}
	}
	return spec, nil
}

// RemoveModel deletes an installed local embedding model directory.
func RemoveModel(home, id string) error {
	spec, ok := LookupModel(id)
	if !ok {
		return fmt.Errorf("unknown local embedding model %q (available: %s)", id, ModelIDs())
	}
	dir := ModelDir(home, spec.ID)
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("local embedding model %q is not installed", id)
	}
	return os.RemoveAll(dir)
}

// HF mirror bases tried when a model URL points at huggingface.co. HF_ENDPOINT
// is inserted first when set. The dl.vivat-ai.com fallback is appended last.
var defaultHFMirrors = []string{"https://huggingface.co", "https://hf-mirror.com", "https://aifasthub.com"}

// candidateURLs expands a Hugging Face URL into the direct host plus mirrors,
// then appends the dl fallback. Non-Hugging-Face URLs are returned as-is plus
// the fallback (e.g. jsDelivr -> dl.vivat-ai.com).
func candidateURLs(raw, fallback string) []string {
	raw = strings.TrimSpace(raw)
	addFallback := func(out []string) []string {
		fb := strings.TrimSpace(fallback)
		if fb != "" {
			for _, x := range out {
				if x == fb {
					return out
				}
			}
			out = append(out, fb)
		}
		return out
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Host, "huggingface.co") {
		return addFallback([]string{raw})
	}
	bases := make([]string, 0, len(defaultHFMirrors)+1)
	if ep := strings.TrimSpace(os.Getenv("HF_ENDPOINT")); ep != "" {
		bases = append(bases, ep)
	}
	bases = append(bases, defaultHFMirrors...)
	seen := map[string]bool{}
	out := make([]string, 0, len(bases)+1)
	for _, base := range bases {
		base = strings.TrimSpace(base)
		if base == "" {
			continue
		}
		if !strings.Contains(base, "://") {
			base = "https://" + base
		}
		bu, berr := url.Parse(strings.TrimRight(base, "/"))
		if berr != nil || bu.Host == "" {
			continue
		}
		key := strings.ToLower(bu.Host + strings.TrimRight(bu.Path, "/"))
		if seen[key] {
			continue
		}
		seen[key] = true
		cp := *u
		if bu.Scheme != "" {
			cp.Scheme = bu.Scheme
		}
		cp.Host = bu.Host
		if bu.Path != "" && bu.Path != "/" {
			cp.Path = strings.TrimRight(bu.Path, "/") + u.Path
		}
		out = append(out, cp.String())
	}
	if len(out) == 0 {
		out = []string{raw}
	}
	return addFallback(out)
}

var downloadHTTPClient = &http.Client{
	Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	},
}

type httpStatusError struct {
	code int
	url  string
}

func (e *httpStatusError) Error() string { return fmt.Sprintf("HTTP %d from %s", e.code, e.url) }

// downloadFile streams url into dest, verifying size and sha256, writing via a
// temp file so a failed/interrupted download never leaves a usable partial.
func downloadFile(ctx context.Context, url, dest, wantSHA string, wantSize int64, progress func(done, total int64)) error {
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		err := downloadOne(ctx, url, dest, wantSHA, wantSize, progress)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		lastErr = err
		retryable := true
		if se, ok := err.(*httpStatusError); ok && se.code != http.StatusTooManyRequests && se.code < 500 {
			retryable = false
		}
		if !retryable || strings.Contains(err.Error(), "mismatch") {
			return err
		}
		if attempt < 3 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * time.Second):
			}
		}
	}
	return lastErr
}

// downloadFileURLs tries each candidate URL (Hugging Face + mirrors, then
// dl.vivat-ai.com) until one downloads and verifies, retrying the list once.
func downloadFileURLs(ctx context.Context, urls []string, dest, wantSHA string, wantSize int64, progress func(done, total int64)) error {
	if len(urls) == 1 {
		return downloadFile(ctx, urls[0], dest, wantSHA, wantSize, progress)
	}
	type failure struct{ host, msg string }
	var failures []failure
	record := func(u string, err error) {
		host := u
		if pu, perr := url.Parse(u); perr == nil && pu.Host != "" {
			host = pu.Host
		}
		for i := range failures {
			if failures[i].host == host {
				failures[i].msg = err.Error()
				return
			}
		}
		failures = append(failures, failure{host: host, msg: err.Error()})
	}
	for round := 1; round <= 2; round++ {
		for _, u := range urls {
			err := downloadOne(ctx, u, dest, wantSHA, wantSize, progress)
			if err == nil {
				return nil
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			record(u, err)
		}
		if round == 1 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
		}
	}
	parts := make([]string, 0, len(failures))
	for _, f := range failures {
		parts = append(parts, fmt.Sprintf("%s: %s", f.host, f.msg))
	}
	return fmt.Errorf("all mirrors failed: %s", strings.Join(parts, "; "))
}

// downloadOne performs one GET and verified write to dest.
func downloadOne(ctx context.Context, rawURL, dest, wantSHA string, wantSize int64, progress func(done, total int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "vivat/embed")
	resp, err := downloadHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return &httpStatusError{code: resp.StatusCode, url: rawURL}
	}
	total := resp.ContentLength
	if total <= 0 {
		total = wantSize
	}
	tmp := dest + ".part"
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	hash := sha256.New()
	written, copyErr := copyWithProgress(ctx, io.MultiWriter(f, hash), resp.Body, total, progress)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	if wantSize > 0 && written != wantSize {
		_ = os.Remove(tmp)
		return fmt.Errorf("size mismatch: got %d bytes, want %d", written, wantSize)
	}
	if got := hex.EncodeToString(hash.Sum(nil)); wantSHA != "" && !strings.EqualFold(got, wantSHA) {
		_ = os.Remove(tmp)
		return fmt.Errorf("sha256 mismatch: got %s, want %s", got, wantSHA)
	}
	return os.Rename(tmp, dest)
}

// copyWithProgress copies src to dst, reporting progress every ~200ms.
func copyWithProgress(ctx context.Context, dst io.Writer, src io.Reader, total int64, progress func(done, total int64)) (int64, error) {
	buf := make([]byte, 1<<20)
	var written int64
	last := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		n, rerr := src.Read(buf)
		if n > 0 {
			w, werr := dst.Write(buf[:n])
			written += int64(w)
			if werr != nil {
				return written, werr
			}
			if n != w {
				return written, io.ErrShortWrite
			}
			if progress != nil && time.Since(last) >= 200*time.Millisecond {
				last = time.Now()
				progress(written, total)
			}
		}
		if rerr == io.EOF {
			if progress != nil {
				progress(written, total)
			}
			return written, nil
		}
		if rerr != nil {
			return written, rerr
		}
	}
}
