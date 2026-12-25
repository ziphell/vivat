// Package asr implements vivat's built-in local speech recognition:
// SenseVoice-Small (int8 ONNX) + Silero VAD, run inside the system Chromium
// render host via onnxruntime-web (WASM). Model files are downloaded from a
// pinned Hugging Face repo (with hf-mirror / aifasthub fallbacks) and finally
// from dl.vivat-ai.com.
package asr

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

// DefaultModel is the built-in local ASR model id.
const DefaultModel = "sensevoice-small"

const (
	hfRevision = "754815710017c3fd8909daf6b37e7180ee88b651"
	hfBase     = "https://huggingface.co/ziphell/sensevoice-small-zh-en-ja-ko-yue-onnx/resolve/" + hfRevision
	r2Base     = "https://dl.vivat-ai.com/models/sensevoice-small-zh-en-ja-ko-yue-2024-07-17"
)

// FileSpec is one model file: exact size and sha256, canonical URL plus the
// last-resort dl.vivat-ai.com mirror.
type FileSpec struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
	URL    string `json:"url"`
	// Fallback is appended after all Hugging Face mirrors (dl.vivat-ai.com).
	Fallback string `json:"-"`
}

// ModelSpec describes one installable local ASR model.
type ModelSpec struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Description string     `json:"description,omitempty"`
	License     string     `json:"license"`
	Files       []FileSpec `json:"files"`
}

// Models is the built-in local ASR model registry.
var Models = []ModelSpec{
	{
		ID:          DefaultModel,
		Title:       "SenseVoice-Small (int8 ONNX) + Silero VAD",
		Description: "Multilingual speech recognition (zh/en/ja/ko/yue) with ITN, punctuation, token timestamps and emotion/event tags. 228 MiB int8, runs in the render host via onnxruntime-web WASM.",
		License:     "FunASR Model Open Source License v1.1 (Silero VAD: MIT)",
		Files: []FileSpec{
			{Name: "model.int8.onnx", Bytes: 239233841, SHA256: "c71f0ce00bec95b07744e116345e33d8cbbe08cef896382cf907bf4b51a2cd51", URL: hfBase + "/model.int8.onnx", Fallback: r2Base + "/model.int8.onnx"},
			{Name: "tokens.txt", Bytes: 315894, SHA256: "f449eb28dc567533d7fa59be34e2abca8784f771850c78a47fb731a31429a1dc", URL: hfBase + "/tokens.txt", Fallback: r2Base + "/tokens.txt"},
			{Name: "silero_vad.onnx", Bytes: 643854, SHA256: "9e2449e1087496d8d4caba907f23e0bd3f78d91fa552479bb9c23ac09cbb1fd6", URL: hfBase + "/silero_vad.onnx", Fallback: r2Base + "/silero_vad.onnx"},
		},
	},
}

// RuntimeFile is one browser runtime file (onnxruntime-web WASM-only build).
type RuntimeFile struct {
	Name     string
	Bytes    int64
	SHA256   string
	URL      string
	Fallback string // dl.vivat-ai.com mirror, tried last
}

// RuntimeVersion is the onnxruntime-web version used by the local engines.
const RuntimeVersion = "1.31.1"

const runtimeCDN = "https://cdn.jsdelivr.net/npm/onnxruntime-web@" + RuntimeVersion + "/dist/"
const runtimeDl = "https://dl.vivat-ai.com/runtime/onnxruntime-web-" + RuntimeVersion + "/"

// RuntimeFiles is the minimal onnxruntime-web WASM-only asset set (~15 MB);
// same files and hashes as the local cutout engine. Each file is fetched from
// jsDelivr first and dl.vivat-ai.com (R2) last.
var RuntimeFiles = []RuntimeFile{
	{Name: "ort.wasm.min.js", Bytes: 53796, SHA256: "b8a78c408c40da65fdc8ba0846f7b2948e92a4c6d6b23cc8e4165e428ad95443", URL: runtimeCDN + "ort.wasm.min.js", Fallback: runtimeDl + "ort.wasm.min.js"},
	{Name: "ort-wasm-simd-threaded.mjs", Bytes: 24738, SHA256: "30ed0b5cd1182ede931fea448afb567d4dc705ec957af09f108a2be5f770dac3", URL: runtimeCDN + "ort-wasm-simd-threaded.mjs", Fallback: runtimeDl + "ort-wasm-simd-threaded.mjs"},
	{Name: "ort-wasm-simd-threaded.wasm", Bytes: 14848852, SHA256: "4b884c203b0fa48d057be3332c65513ff85aa3c5bddd6946acc0fab7ecda001d", URL: runtimeCDN + "ort-wasm-simd-threaded.wasm", Fallback: runtimeDl + "ort-wasm-simd-threaded.wasm"},
}

// Dir is the local ASR model directory ($VIVAT_HOME/models/asr).
func Dir(home string) string { return filepath.Join(home, "models", "asr") }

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
			p := filepath.Join(dir, f.Name)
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

// InstallRuntime downloads the onnxruntime-web WASM files (idempotent).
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

// InstallModel downloads and verifies one local ASR model (idempotent).
// The onnxruntime-web runtime is installed beforehand.
func InstallModel(ctx context.Context, home, id string, progress ProgressFunc) (ModelSpec, error) {
	spec, ok := LookupModel(id)
	if !ok {
		return ModelSpec{}, fmt.Errorf("unknown local ASR model %q (available: %s)", id, ModelIDs())
	}
	if err := InstallRuntime(ctx, home, progress); err != nil {
		return ModelSpec{}, err
	}
	dir := ModelDir(home, spec.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ModelSpec{}, err
	}
	for _, f := range spec.Files {
		dest := filepath.Join(dir, f.Name)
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

// RemoveModel deletes an installed local ASR model directory.
func RemoveModel(home, id string) error {
	spec, ok := LookupModel(id)
	if !ok {
		return fmt.Errorf("unknown local ASR model %q (available: %s)", id, ModelIDs())
	}
	dir := ModelDir(home, spec.ID)
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("local ASR model %q is not installed", id)
	}
	return os.RemoveAll(dir)
}

// HF mirror bases tried when a model URL points at huggingface.co. HF_ENDPOINT
// is inserted first when set. The dl.vivat-ai.com fallback is appended last.
var defaultHFMirrors = []string{"https://huggingface.co", "https://hf-mirror.com", "https://aifasthub.com"}

// candidateURLs expands a Hugging Face URL into the direct host plus mirrors,
// then appends the dl fallback. Non-Hugging-Face URLs are returned unchanged
// (plus fallback if any).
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

// downloadFileURLs tries each candidate URL (e.g. Hugging Face and its
// mirrors, then dl.vivat-ai.com) until one downloads and verifies, retrying
// the list once.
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
	req.Header.Set("User-Agent", "vivat/asr")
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
