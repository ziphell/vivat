// Package matting is vivat's dedicated background-removal (cutout) engine:
// an optional local ONNX model (BiRefNet-lite-512) runs inside the
// system Chromium render host via onnxruntime-web (WASM), with an online
// fallback through configured providers (`--action cutout`).
package matting

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ModelSpec describes one installable local cutout model.
type ModelSpec struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Kind        string `json:"kind"` // browser preprocessing profile: birefnet
	File        string `json:"file"`
	Bytes       int64  `json:"bytes"`
	SHA256      string `json:"sha256"`
	URL         string `json:"url"`
	InputSize   int    `json:"inputSize"`
	License     string `json:"license"`
	Quality     string `json:"quality,omitempty"` // fast | high
}

// Models is the local matting model registry (permissively licensed, MIT):
// a single BiRefNet-lite 512 mix model (45.7 MB, 4-bit MatMul + int8 Conv).
var Models = []ModelSpec{
	{
		ID:          "birefnet-lite",
		Title:       "BiRefNet-lite 512 mix",
		Description: "45.7 MB, ~3-7s/image in browser WASM. 512x512 alpha; 4-bit MatMul + int8 Conv mix quantization (IoU 0.993 vs fp32). Recommended default.",
		Kind:        "birefnet",
		File:        "birefnet-lite-512-mix.onnx",
		Bytes:       47956127,
		SHA256:      "e16b1f061113b25548dbacd12ed4b2e92c6256e93b3bb8ea43786db9051547bf",
		URL:         "https://huggingface.co/ziphell/birefnet-lite-512-mix/resolve/main/onnx/model_mix_matmul4_convint8.onnx",
		InputSize:   512,
		License:     "MIT",
		Quality:     "high",
	},
}

// RuntimeFile is one browser runtime file (onnxruntime-web WASM-only build)
// downloaded on first install and cached under $VIVAT_HOME/models/matting/ort.
type RuntimeFile struct {
	Name   string
	Bytes  int64
	SHA256 string
	URL    string
}

const RuntimeVersion = "1.31.1"

const runtimeCDN = "https://cdn.jsdelivr.net/npm/onnxruntime-web@" + RuntimeVersion + "/dist/"

// RuntimeFiles is the minimal onnxruntime-web WASM-only asset set (~15 MB):
// the wasm-only loader plus the shared SIMD/threaded WASM module.
var RuntimeFiles = []RuntimeFile{
	{Name: "ort.wasm.min.js", Bytes: 53796, SHA256: "b8a78c408c40da65fdc8ba0846f7b2948e92a4c6d6b23cc8e4165e428ad95443", URL: runtimeCDN + "ort.wasm.min.js"},
	{Name: "ort-wasm-simd-threaded.mjs", Bytes: 24738, SHA256: "30ed0b5cd1182ede931fea448afb567d4dc705ec957af09f108a2be5f770dac3", URL: runtimeCDN + "ort-wasm-simd-threaded.mjs"},
	{Name: "ort-wasm-simd-threaded.wasm", Bytes: 14848852, SHA256: "4b884c203b0fa48d057be3332c65513ff85aa3c5bddd6946acc0fab7ecda001d", URL: runtimeCDN + "ort-wasm-simd-threaded.wasm"},
}

// Dir is the local matting model directory ($VIVAT_HOME/models/matting).
func Dir(home string) string { return filepath.Join(home, "models", "matting") }

// RuntimeDir is the cached onnxruntime-web directory.
func RuntimeDir(home string) string { return filepath.Join(Dir(home), "ort") }

// ModelPath is the on-disk path of a registered model.
func ModelPath(home, id string) (string, error) {
	spec, ok := LookupModel(id)
	if !ok {
		return "", fmt.Errorf("unknown local cutout model %q (available: %s)", id, ModelIDs())
	}
	return filepath.Join(Dir(home), spec.File), nil
}

// ModelIDs lists registered model ids in preference order (best quality first).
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

// ModelStatus reports registry + installation state for one model.
type ModelStatus struct {
	ModelSpec
	Installed bool   `json:"installed"`
	Path      string `json:"path"`
	SizeOk    bool   `json:"sizeOk,omitempty"`
}

// Status lists every registered model with its install state.
func Status(home string) []ModelStatus {
	out := make([]ModelStatus, 0, len(Models))
	for _, m := range Models {
		p := filepath.Join(Dir(home), m.File)
		st, err := os.Stat(p)
		installed := err == nil && !st.IsDir()
		sizeOK := installed && st.Size() == m.Bytes
		out = append(out, ModelStatus{ModelSpec: m, Installed: installed && sizeOK, Path: p, SizeOk: sizeOK})
	}
	return out
}

// ModelInstalled reports whether id is fully installed (exists with expected size).
func ModelInstalled(home, id string) bool {
	for _, st := range Status(home) {
		if st.ID == id {
			return st.Installed
		}
	}
	return false
}

// RuntimeInstalled reports whether every runtime file exists with the expected size.
func RuntimeInstalled(home string) bool {
	dir := RuntimeDir(home)
	for _, rf := range RuntimeFiles {
		st, err := os.Stat(filepath.Join(dir, rf.Name))
		if err != nil || st.IsDir() || st.Size() != rf.Bytes {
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
		if st, err := os.Stat(dest); err == nil && !st.IsDir() && st.Size() == rf.Bytes {
			continue
		}
		if err := downloadFile(ctx, rf.URL, dest, rf.SHA256, rf.Bytes, func(done, total int64) {
			if progress != nil {
				progress("runtime/"+rf.Name, done, total)
			}
		}); err != nil {
			return fmt.Errorf("download onnxruntime-web %s: %w", rf.Name, err)
		}
	}
	return nil
}

// InstallModel downloads and verifies one local cutout model (idempotent).
// The onnxruntime-web runtime is installed beforehand.
func InstallModel(ctx context.Context, home, id string, progress ProgressFunc) (ModelSpec, error) {
	spec, ok := LookupModel(id)
	if !ok {
		return ModelSpec{}, fmt.Errorf("unknown local cutout model %q (available: %s)", id, ModelIDs())
	}
	if err := InstallRuntime(ctx, home, progress); err != nil {
		return ModelSpec{}, err
	}
	if err := os.MkdirAll(Dir(home), 0o755); err != nil {
		return ModelSpec{}, err
	}
	dest := filepath.Join(Dir(home), spec.File)
	if st, err := os.Stat(dest); err == nil && !st.IsDir() && st.Size() == spec.Bytes {
		return spec, nil
	}
	if err := downloadFile(ctx, spec.URL, dest, spec.SHA256, spec.Bytes, func(done, total int64) {
		if progress != nil {
			progress(spec.ID, done, total)
		}
	}); err != nil {
		return ModelSpec{}, fmt.Errorf("download model %s: %w", spec.ID, err)
	}
	return spec, nil
}

// RemoveModel deletes an installed local model file.
func RemoveModel(home, id string) error {
	path, err := ModelPath(home, id)
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(path); errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("local cutout model %q is not installed", id)
	}
	return os.Remove(path)
}

// downloadFile streams url into dest, verifying size and sha256, writing via a
// temp file so a failed/interrupted download never leaves a usable partial.
func downloadFile(ctx context.Context, url, dest, wantSHA string, wantSize int64, progress func(done, total int64)) error {
	client := &http.Client{Timeout: 0}
	var resp *http.Response
	var err error
	for attempt := 1; attempt <= 3; attempt++ {
		req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if rerr != nil {
			return rerr
		}
		req.Header.Set("User-Agent", "vivat/matting")
		resp, err = client.Do(req)
		if err == nil && resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
			break
		}
		if resp != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			resp = nil
		}
		if attempt == 3 {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt) * time.Second):
		}
	}
	if resp == nil {
		return fmt.Errorf("download %s failed", url)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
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

func copyWithProgress(ctx context.Context, dst io.Writer, src io.Reader, total int64, progress func(done, total int64)) (int64, error) {
	buf := make([]byte, 256*1024)
	var done int64
	last := time.Now()
	for {
		if cerr := ctx.Err(); cerr != nil {
			return done, cerr
		}
		n, rerr := src.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return done, werr
			}
			done += int64(n)
			if progress != nil && time.Since(last) > 150*time.Millisecond {
				progress(done, total)
				last = time.Now()
			}
		}
		if rerr == io.EOF {
			if progress != nil {
				progress(done, total)
			}
			return done, nil
		}
		if rerr != nil {
			return done, rerr
		}
	}
}
